package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type BuscaResposta struct {
	Cards    []Card `json:"cards"`
	Consulta string `json:"consulta"`
	Aviso    string `json:"aviso"`
}

// O buscador do batcave exige que TODAS as palavras estejam no titulo. Por
// isso "Luke Cage, Hero for Hire (1972)" nao acha nada (o titulo do site e so
// "Hero for Hire"), enquanto "Hero for Hire" acha. Limpamos ruido (site, ano,
// numero da edicao) e tentamos a consulta completa e depois pedacos dela,
// juntando e ordenando os resultados por parecenca com o que o usuario digitou.

var ruidoBusca = map[string]bool{
	"batcave": true, "biz": true, "www": true, "com": true,
	"readcomiconline": true, "readcomicsonline": true, "readcomic": true,
	"online": true, "pdf": true, "download": true, "baixar": true,
	"issue": true, "edicao": true, "edição": true, "vol": true, "volume": true,
	"hq": true, "hqs": true, "quadrinhos": true,
}

var artigosTitulo = map[string]bool{"the": true, "a": true, "an": true, "o": true, "os": true, "as": true, "um": true, "uma": true}

func tokenizar(s string) []string {
	var ts []string
	var atual []rune
	soltar := func() {
		if len(atual) > 0 {
			ts = append(ts, strings.ToLower(string(atual)))
			atual = atual[:0]
		}
	}
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			atual = append(atual, r)
		} else {
			soltar()
		}
	}
	soltar()
	return ts
}

func soDigitos(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// ehAno: 4 digitos entre 1930 e o ano que vem. "2099" e "1602" sao nomes de
// serie (ou titulo), nao ano de publicacao; "#1" e numero de edicao.
func ehAno(t string) bool {
	if len(t) != 4 || !soDigitos(t) {
		return false
	}
	a, _ := strconv.Atoi(t)
	return a >= 1930 && a <= time.Now().Year()+2
}

func tokensPergunta(s string) []string {
	brutos := tokenizar(s)
	var limpos []string
	for _, t := range brutos {
		if ruidoBusca[t] || soDigitos(t) && (len(t) <= 3 || ehAno(t)) {
			continue
		}
		limpos = append(limpos, t)
	}
	if len(limpos) == 0 {
		return brutos
	}
	return limpos
}

func tokensTitulo(s string) []string {
	ts := tokenizar(s)
	for len(ts) >= 2 && artigosTitulo[ts[0]] {
		ts = ts[1:]
	}
	var sem []string
	for _, t := range ts {
		if !ehAno(t) {
			sem = append(sem, t)
		}
	}
	if len(sem) > 0 {
		ts = sem
	}
	return ts
}

func iguaisTokens(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// planosBusca devolve a consulta completa e depois alterna tirar palavras do
// fim (ex.: "Wonder Man: My Fair Super Hero" -> "Wonder Man") e do comeco
// (ex.: "Luke Cage, Hero for Hire" -> "Hero for Hire"), terminando na palavra
// mais longa. No maximo 8 planos.
func planosBusca(qt []string) [][]string {
	var out [][]string
	vistos := map[string]bool{}
	add := func(ts []string) {
		if len(ts) == 0 || len(out) >= 8 {
			return
		}
		k := strings.Join(ts, " ")
		if vistos[k] {
			return
		}
		vistos[k] = true
		out = append(out, append([]string(nil), ts...))
	}
	add(qt)
	n := len(qt)
	i := 1
	for k := n - 1; k >= 2; k-- {
		add(qt[:k])
		if i <= n-2 {
			add(qt[i:])
			i++
		}
	}
	if n >= 2 {
		longo := ""
		for _, t := range qt {
			if len(t) >= len(longo) {
				longo = t
			}
		}
		if len(longo) >= 4 {
			add([]string{longo})
		}
	}
	return out
}

// anoPergunta acha o ano de publicacao digitado pelo usuario (ex.: "(1972)").
// 2099 fica de fora: e nome de serie, nao ano.
func anoPergunta(s string) int {
	for _, t := range tokenizar(s) {
		if ehAno(t) {
			a, _ := strconv.Atoi(t)
			return a
		}
	}
	return 0
}

var reAno = regexp.MustCompile(`(?:19|20)[0-9]{2}`)

// periodo e o intervalo de anos de uma serie; cards como "Iron Man (2005)"
// so trazem o ano de inicio, entao anos depois disso contam como distancia.
type periodo struct {
	ini, fim int
	tem      bool
}

func anosCard(c Card) periodo {
	limite := time.Now().Year() + 2
	p := periodo{}
	for _, m := range reAno.FindAllString(c.Titulo+" "+c.Meta, -1) {
		a, err := strconv.Atoi(m)
		if err != nil || a < 1930 || a > limite {
			continue
		}
		if !p.tem || a < p.ini {
			p.ini = a
		}
		if !p.tem || a > p.fim {
			p.fim = a
		}
		p.tem = true
	}
	return p
}

func (p periodo) distancia(ano int) int {
	if ano < p.ini {
		return p.ini - ano
	}
	if ano > p.fim {
		return ano - p.fim
	}
	return 0
}

func cobreAno(c Card, ano int) bool {
	if ano == 0 {
		return true
	}
	p := anosCard(c)
	return p.tem && p.distancia(ano) == 0
}

// planosTentativa testa cada pedaco da consulta com o ano junto (o site usa o
// ano para separar volumes, ex.: "The Punisher 2014") e depois sem o ano.
func planosTentativa(base [][]string, ano int) [][]string {
	maxTentativas := 16
	var out [][]string
	anoTxt := ""
	if ano > 0 {
		anoTxt = strconv.Itoa(ano)
	}
	for _, p := range base {
		if anoTxt != "" && len(p) >= 2 && !contemToken(p, anoTxt) {
			cp := append(append([]string{}, p...), anoTxt)
			out = append(out, cp)
		}
		out = append(out, p)
	}
	if len(out) > maxTentativas {
		out = out[:maxTentativas]
	}
	return out
}

var reEdicao = regexp.MustCompile(`(?i)(?:#|issue\s+|n[ºo°]\s*)(\d{1,4})\b`)

// numeroEdicao acha o numero da edicao digitado (ex.: "#19"). "Vol. 3" nao
// conta; virgula/numero solto tambem nao.
func numeroEdicao(s string) int {
	m := reEdicao.FindStringSubmatch(s)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

func capituloTemEdicao(titulo string, numero int) bool {
	for _, m := range reEdicao.FindAllStringSubmatch(titulo, -1) {
		if n, err := strconv.Atoi(m[1]); err == nil && n == numero {
			return true
		}
	}
	return false
}

func notaPalavra(a, b string) float64 {
	if a == b {
		return 1
	}
	la, lb := len(a), len(b)
	diff := la - lb
	if diff < 0 {
		diff = -diff
	}
	if la >= 3 && lb >= 3 && diff <= 3 && (strings.HasPrefix(a, b) || strings.HasPrefix(b, a)) {
		return 0.6
	}
	return 0
}

func melhorNota(p string, alvo []string) float64 {
	m := 0.0
	for _, t := range alvo {
		if n := notaPalavra(p, t); n > m {
			m = n
		}
	}
	return m
}

func contemToken(ts []string, p string) bool {
	for _, t := range ts {
		if t == p {
			return true
		}
	}
	return false
}

func f1Titulo(qt, tt []string) float64 {
	if len(qt) == 0 || len(tt) == 0 {
		return 0
	}
	var cob float64
	for _, q := range qt {
		cob += melhorNota(q, tt)
	}
	cob /= float64(len(qt))
	var prec float64
	for _, t := range tt {
		prec += melhorNota(t, qt)
	}
	prec /= float64(len(tt))
	if cob+prec == 0 {
		return 0
	}
	return 2 * cob * prec / (cob + prec)
}

func pontuarCard(c Card, qt, tentativa []string, ano int) float64 {
	tt := tokensTitulo(c.Titulo)
	f1 := f1Titulo(qt, tt)
	score := f1
	if iguaisTokens(tt, qt) {
		score += 2
	} else if len(tentativa) > 0 && iguaisTokens(tt, tentativa) {
		score += 0.08
	}
	texto := append(tokenizar(c.Descricao), tokenizar(c.Meta)...)
	extra := 0
	for _, q := range qt {
		if melhorNota(q, tt) == 0 && contemToken(texto, q) {
			extra++
		}
	}
	if extra > 4 {
		extra = 4
	}
	score += 0.03 * float64(extra)
	// O ano so desempata entre titulos parecidos: um card de 2006 sem quase
	// nada a ver com o texto nao pode passar na frente de um parecido.
	if ano > 0 {
		if p := anosCard(c); p.tem {
			peso := 0.35 + 0.65*f1
			score += 3.0 * peso / (1 + 0.35*float64(p.distancia(ano)))
			// "Title #1 (2018)" costuma ser o #1 da serie que comecou em 2018,
			// nao a serie antiga que terminou em 2018.
			if p.ini == ano {
				score += 0.2
			}
		}
	}
	return score
}

// resultadoBusca e o que uma pagina de resultados do site traz: os cards e os
// links das paginas seguintes (a busca do batcave mostra 10 por pagina).
type resultadoBusca struct {
	Cards   []Card         `json:"cards"`
	Paginas map[int]string `json:"paginas"`
}

// lerResultadosNaAba espera os cards da pagina de busca atual (ou a pagina de
// busca vazia) e devolve os cards junto com as paginas seguintes.
func lerResultadosNaAba(a *aba) (resultadoBusca, error) {
	expr := `(()=>{const c=document.querySelectorAll('.readed');if(c.length){const paginas={};document.querySelectorAll('.pagination a[href]').forEach(x=>{const m=(x.getAttribute('href')||'').match(/\/page\/(\d+)\//);if(m){try{paginas[m[1]]=new URL(x.getAttribute('href'),location.href).href}catch(_){}}});return JSON.stringify({cards:[...c].map(e=>{const im=e.querySelector('a.readed__img img');let capa=im?(im.getAttribute('data-src')||im.getAttribute('data-original')||im.src||''):'';if(capa&&!capa.startsWith('data:')){try{capa=new URL(capa,location.href).href}catch(_){}}else{capa=''}return {titulo:(e.querySelector('h2.readed__title a')?.innerText||'').trim(),link:e.querySelector('h2.readed__title a')?.href||'',leitor:e.querySelector('a[href*="/reader/"]')?.href||'',capa,descricao:[...e.querySelectorAll('ul.readed__info li')].map(x=>x.innerText.trim()).join(' · '),meta:[...e.querySelectorAll('.readed__meta-item')].map(x=>x.innerText.trim()).join(' · ')}}),paginas})}if(location.pathname.startsWith('/search/')&&document.readyState==='complete'){return JSON.stringify({cards:[],paginas:{}})}return ''})()`
	s, err := a.esperar(expr, 45*time.Second)
	if err != nil {
		return resultadoBusca{}, fmt.Errorf("busca não carregou: %w", err)
	}
	var r resultadoBusca
	if err := json.Unmarshal([]byte(s), &r); err != nil {
		return resultadoBusca{}, err
	}
	return r, nil
}

// limparMeta tira separadores soltos nas pontas ("Editora ·" vira "Editora").
func limparMeta(s string) string {
	partes := strings.Split(s, "·")
	limpas := make([]string, 0, len(partes))
	for _, p := range partes {
		if p = strings.TrimSpace(p); p != "" {
			limpas = append(limpas, p)
		}
	}
	return strings.Join(limpas, " · ")
}

func buscarCardsNaURL(a *aba, href string) (resultadoBusca, error) {
	if err := a.navegar(href); err != nil {
		return resultadoBusca{}, err
	}
	return lerResultadosNaAba(a)
}

func buscarCardsNaAba(a *aba, consulta string) (resultadoBusca, error) {
	u := baseURL + "/index.php?do=search&subaction=search&story=" + url.QueryEscape(consulta)
	return buscarCardsNaURL(a, u)
}

const maxPaginasPlano = 5

// paginasParaSeguir devolve os links das paginas 2..N, em ordem, quando o
// resultado e estreito (poucas paginas); resultados amplos (dezenas de
// paginas) nao compensam a espera. Ex.: 19 respostas = 2 paginas -> segue.
func paginasParaSeguir(paginas map[int]string) []string {
	max := 0
	for n := range paginas {
		if n > max {
			max = n
		}
	}
	if max < 2 || max > maxPaginasPlano {
		return nil
	}
	var out []string
	for n := 2; n <= max; n++ {
		if h := paginas[n]; h != "" {
			out = append(out, h)
		}
	}
	return out
}

func avisoBusca(original, consultaTopo string, primeiraComResultado bool, ano int) string {
	if primeiraComResultado || consultaTopo == "" {
		return ""
	}
	if ano > 0 && !contemToken(tokenizar(consultaTopo), strconv.Itoa(ano)) {
		return fmt.Sprintf("Não achei \"%s\". Mostrando resultados para \"%s\" (priorizando o ano %d).", original, consultaTopo, ano)
	}
	return fmt.Sprintf("Não achei \"%s\". Mostrando resultados para \"%s\".", original, consultaTopo)
}

// tituloExatoCobreAno diz que o primeiro card e exatamente o titulo pedido e
// tambem bate no ano (ou o pedido nao tem ano): ai o aviso de "nao achei" so
// confundiria.
func tituloExatoCobreAno(c Card, qtNota []string, ano int) bool {
	return len(qtNota) > 0 && iguaisTokens(tokensTitulo(c.Titulo), qtNota) && cobreAno(c, ano)
}

func buscar(n *navegador, entrada string) (BuscaResposta, error) {
	original := strings.TrimSpace(entrada)
	if original == "" {
		return BuscaResposta{Consulta: original}, errors.New("digite o nome da HQ")
	}
	consultaFinal, traduzida := traduzirConsulta(original)
	resp := BuscaResposta{Consulta: consultaFinal}
	if !consultaValida(consultaFinal) {
		resp.Aviso = avisoIdioma(original)
		return resp, nil
	}
	qt := tokensPergunta(resp.Consulta)
	if len(qt) == 0 {
		return resp, errors.New("digite o nome da HQ")
	}
	ano := anoPergunta(resp.Consulta)
	edicao := numeroEdicao(resp.Consulta)
	planos := planosTentativa(planosBusca(qt), ano)
	a := n.novaAba()
	defer a.cancel()
	if err := a.preparar(); err != nil {
		return resp, err
	}

	// Com "#19" no pedido, conferimos na pagina da serie se a edicao existe:
	// assim um one-shot tipo "Avengers 1999" nao passa na frente de
	// "Avengers (1998)" (que tem a #19).
	edicaoStatus := map[string]bool{}
	confereEdicao := func(c Card) bool {
		if edicao == 0 || c.Leitor == "" {
			return false
		}
		if ok, visto := edicaoStatus[c.Leitor]; visto {
			return ok
		}
		sr, err := serie(n, c.Leitor)
		if err != nil {
			return false
		}
		ok := false
		for _, cap := range sr.Capitulos {
			if capituloTemEdicao(cap.Titulo, edicao) {
				ok = true
				break
			}
		}
		// One-shot sem numero no titulo ("... Full") conta como edicao #1, mas
		// nao como #19: o one-shot "Avengers 1999" nao tem a #19.
		if !ok && edicao == 1 && len(sr.Capitulos) == 1 && !reEdicao.MatchString(sr.Capitulos[0].Titulo) {
			ok = true
		}
		edicaoStatus[c.Leitor] = ok
		return ok
	}

	type achado struct {
		card      Card
		tentativa []string
		consulta  string
		nota      float64
	}
	achados := map[string]*achado{}
	var ordem []string
	var ultimoErro error
	algumOk := false
	primeiraComResultado := false
	// "The Amazing Spider-Man" e "Amazing Spider-Man" contam como o mesmo
	// titulo; usamos a mesma normalizacao nos dois lados da comparacao.
	qtNota := tokensTitulo(strings.Join(qt, " "))
	if len(qtNota) == 0 {
		qtNota = qt
	}

	absorver := func(cards []Card, consulta string, planoNota []string) bool {
		exato := false
		for _, c := range cards {
			chave := c.Leitor
			if chave == "" {
				chave = c.Link
			}
			if chave == "" {
				chave = c.Titulo
			}
			if _, ok := achados[chave]; !ok {
				achados[chave] = &achado{card: c, tentativa: planoNota, consulta: consulta}
				ordem = append(ordem, chave)
			}
			// So para cedo quando o titulo bate, o ano tambem e (se houver
			// edicao no pedido) a serie tem aquela edicao.
			if !iguaisTokens(tokensTitulo(c.Titulo), planoNota) || !cobreAno(c, ano) {
				continue
			}
			if edicao == 0 || confereEdicao(c) {
				exato = true
			}
		}
		return exato
	}
	anoTxt := ""
	if ano > 0 {
		anoTxt = strconv.Itoa(ano)
	}
	algumAcerto := false
	for i, plano := range planos {
		// Depois que algum pedaco ja trouxe resultados, tentar de novo com o
		// ano junto so gasta tempo: o ano ja entra na pontuacao.
		if algumAcerto && anoTxt != "" && contemToken(plano, anoTxt) {
			continue
		}
		consulta := strings.Join(plano, " ")
		pg, err := buscarCardsNaAba(a, consulta)
		if err != nil {
			ultimoErro = err
			continue
		}
		algumOk = true
		if len(pg.Cards) == 0 {
			continue
		}
		algumAcerto = true
		if i == 0 {
			primeiraComResultado = true
		}
		planoNota := tokensTitulo(consulta)
		achouExato := absorver(pg.Cards, consulta, planoNota)
		// O site pagina de 10 em 10; quando o resultado e estreito, percorre as
		// paginas seguintes atras do titulo exato (ex.: "What If? Spider-Man
		// (2018)" fica na pagina 2 de 2).
		for _, href := range paginasParaSeguir(pg.Paginas) {
			if achouExato {
				break
			}
			seg, err := buscarCardsNaURL(a, href)
			if err != nil {
				ultimoErro = err
				break
			}
			if len(seg.Cards) == 0 {
				break
			}
			achouExato = absorver(seg.Cards, consulta, planoNota)
		}
		if achouExato {
			break
		}
	}
	if !algumOk && ultimoErro != nil {
		return resp, ultimoErro
	}

	lista := make([]achado, 0, len(ordem))
	for _, k := range ordem {
		item := *achados[k]
		item.nota = pontuarCard(item.card, qtNota, item.tentativa, ano)
		lista = append(lista, item)
	}
	sort.SliceStable(lista, func(i, j int) bool {
		return lista[i].nota > lista[j].nota
	})
	// Cards sem nenhuma relacao com a consulta (o site as vezes devolve
	// resultados aleatorios quando nao entende a palavra) nao entram na lista.
	relevantes := lista[:0]
	for _, item := range lista {
		if item.nota > 0.02 {
			relevantes = append(relevantes, item)
		}
	}
	lista = relevantes
	if edicao > 0 {
		for i := 0; i < len(lista) && i < 4; i++ {
			if confereEdicao(lista[i].card) {
				lista[i].nota += 2
			}
		}
		sort.SliceStable(lista, func(i, j int) bool {
			return lista[i].nota > lista[j].nota
		})
	}
	if len(lista) > 40 {
		lista = lista[:40]
	}
	resp.Cards = make([]Card, 0, len(lista))
	for _, item := range lista {
		item.card.Meta = limparMeta(item.card.Meta)
		resp.Cards = append(resp.Cards, item.card)
	}
	if len(lista) > 0 && !tituloExatoCobreAno(lista[0].card, qtNota, ano) {
		resp.Aviso = avisoBusca(original, lista[0].consulta, primeiraComResultado, ano)
	}
	if traduzida && resp.Aviso == "" && len(lista) > 0 {
		resp.Aviso = fmt.Sprintf("Busquei por “%s” (em inglês).", consultaFinal)
	}
	return resp, nil
}
