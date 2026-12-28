package main

import (
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func TestTokensEBuscar(t *testing.T) {
	casos := []struct {
		entrada string
		quer    []string
	}{
		{"Luke Cage, Hero for Hire #1 (1972) batcave", []string{"luke", "cage", "hero", "for", "hire"}},
		{"Luke Cage, Hero for Hire (1972)", []string{"luke", "cage", "hero", "for", "hire"}},
		{"Hero for Hire #1", []string{"hero", "for", "hire"}},
		{"Hero for Hire 1972", []string{"hero", "for", "hire"}},
		{"  ", nil},
	}
	for _, c := range casos {
		if got := tokensPergunta(c.entrada); !reflect.DeepEqual(got, c.quer) {
			t.Errorf("tokensPergunta(%q) = %v, quero %v", c.entrada, got, c.quer)
		}
	}
	if got := tokensPergunta("2099"); !reflect.DeepEqual(got, []string{"2099"}) {
		t.Errorf("busca so de numero deveria virar token bruto, veio %v", got)
	}
	if got := tokensTitulo("The Amazing Spider-Man (2006)"); !reflect.DeepEqual(got, []string{"amazing", "spider", "man"}) {
		t.Errorf("tokensTitulo = %v", got)
	}
	if got := tokensTitulo("The Punisher (2014-2015)"); !reflect.DeepEqual(got, []string{"punisher"}) {
		t.Errorf("tokensTitulo com artigo e ano = %v", got)
	}
}

func TestAnoPergunta(t *testing.T) {
	casos := map[string]int{
		"Luke Cage, Hero for Hire #1 (1972) batcave": 1972,
		"The Punisher MAX #13 (2005)":                2005,
		"Avengers #19 (1999)":                        1999,
		"Hero for Hire #1":                           0,
		"Spider-Man 2099":                            0,
		"2099":                                       0,
	}
	for q, quer := range casos {
		if got := anoPergunta(q); got != quer {
			t.Errorf("anoPergunta(%q) = %d, quero %d", q, got, quer)
		}
	}
}

func TestPeriodoAnos(t *testing.T) {
	p := anosCard(Card{Titulo: "The Amazing Spider-Man (1963-2018)", Meta: "Marvel Comics · 1963"})
	if !p.tem || p.ini != 1963 || p.fim != 2018 || p.distancia(2010) != 0 || p.distancia(2020) != 2 || p.distancia(1960) != 3 {
		t.Errorf("periodo de intervalo errado: %+v", p)
	}
	aberta := anosCard(Card{Titulo: "Iron Man (2005)", Meta: "Marvel Comics · 2005"})
	if aberta.distancia(2007) != 2 || aberta.distancia(2005) != 0 {
		t.Errorf("periodo de ano unico errado: %+v", aberta)
	}
	if sem := anosCard(Card{Titulo: "Avengers by Jonathan Hickman Omnibus", Meta: "Marvel Comics ·"}); sem.tem {
		t.Errorf("card sem ano nao deveria ter periodo: %+v", sem)
	}
}

func TestPlanosBusca(t *testing.T) {
	planos := planosBusca([]string{"luke", "cage", "hero", "for", "hire"})
	var qs []string
	for _, p := range planos {
		qs = append(qs, strings.Join(p, " "))
	}
	esperado := []string{"luke cage hero for hire", "luke cage hero for", "cage hero for hire", "luke cage hero", "hero for hire", "luke cage", "for hire", "hire"}
	if !reflect.DeepEqual(qs, esperado) {
		t.Errorf("planos = %v\nquero  %v", qs, esperado)
	}
	// Titulo com subtitulo longo precisa chegar ao nome base "wonder man".
	got := planosBusca([]string{"wonder", "man", "my", "fair", "super", "hero"})
	found := false
	for _, p := range got {
		if strings.Join(p, " ") == "wonder man" {
			found = true
		}
	}
	if !found || len(got) > 8 {
		t.Errorf("planos de titulo longo = %v", got)
	}
	var curtos []string
	for _, p := range planosBusca([]string{"hero", "for", "hire"}) {
		curtos = append(curtos, strings.Join(p, " "))
	}
	esperadoCurto := []string{"hero for hire", "hero for", "for hire", "hire"}
	if !reflect.DeepEqual(curtos, esperadoCurto) {
		t.Errorf("plano curto inesperado: %v", curtos)
	}
}

func TestNumeroEdicao(t *testing.T) {
	casos := map[string]int{
		"Avengers #19 (1999)":             19,
		"The Punisher MAX #13 (2005)":     13,
		"Captain America: White #1":       1,
		"Iron Man Issue 21 (2007)":        21,
		"Avengers Vol. 3 (1998)":          0,
		"Luke Cage, Hero for Hire (1972)": 0,
	}
	for q, quer := range casos {
		if got := numeroEdicao(q); got != quer {
			t.Errorf("numeroEdicao(%q) = %d, quero %d", q, got, quer)
		}
	}
	if !capituloTemEdicao("Avengers #19", 19) || !capituloTemEdicao("Captain America - Man Out of Time Issue #2", 2) {
		t.Error("capitulo com edicao nao foi reconhecido")
	}
	if capituloTemEdicao("Avengers 1999 Full", 19) || capituloTemEdicao("Avengers #190", 19) {
		t.Error("capitulo sem edicao 19 foi aceito")
	}
}

func TestPlanosTentativa(t *testing.T) {
	base := [][]string{{"hero", "for", "hire"}, {"for", "hire"}}
	got := planosTentativa(base, 1972)
	var qs []string
	for _, p := range got {
		qs = append(qs, strings.Join(p, " "))
	}
	esperado := []string{"hero for hire 1972", "hero for hire", "for hire 1972", "for hire"}
	if !reflect.DeepEqual(qs, esperado) {
		t.Errorf("tentativas = %v\nquero       %v", qs, esperado)
	}
	if got := planosTentativa([][]string{{"1972"}}, 1972); len(got) != 1 || len(got[0]) != 1 {
		t.Errorf("ano sozinho nao deveria duplicar: %v", got)
	}
}

func TestOrdenarResultados(t *testing.T) {
	card := func(titulo, meta string) Card {
		return Card{Titulo: titulo, Meta: meta, Leitor: "https://batcave.biz/reader/1/" + titulo}
	}
	ordenar := func(cards []Card, pergunta string, tentativas map[string][]string) []string {
		qt := tokensTitulo(strings.Join(tokensPergunta(pergunta), " "))
		ano := anoPergunta(pergunta)
		lista := append([]Card(nil), cards...)
		sort.SliceStable(lista, func(i, j int) bool {
			ti := tentativas[lista[i].Titulo]
			tj := tentativas[lista[j].Titulo]
			return pontuarCard(lista[i], qt, ti, ano) > pontuarCard(lista[j], qt, tj, ano)
		})
		var out []string
		for _, c := range lista {
			out = append(out, c.Titulo)
		}
		return out
	}

	// Caso do usuario: Hero for Hire deve passar na frente do Masterworks e dos Heroes For Hire.
	hero := card("Heroes For Hire (2006)", "Marvel Comics · 2006")
	hfh := Card{Titulo: "Hero for Hire", Meta: "Marvel Comics · 1972", Descricao: "Luke Cage, a man with enhanced strength, now operates as a Hero for Hire.", Leitor: "https://batcave.biz/reader/1/hfh"}
	mw := card("Marvel Masterworks: Luke Cage, Hero For Hire", "Marvel Comics · 2015")
	got := ordenar([]Card{hero, hfh, mw}, "Luke Cage, Hero for Hire (1972)",
		map[string][]string{"Hero for Hire": {"hero", "for", "hire"}, "Heroes For Hire (2006)": {"hero", "for", "hire"}, "Marvel Masterworks: Luke Cage, Hero For Hire": {"luke", "cage", "hero", "for", "hire"}})
	if got[0] != "Hero for Hire" {
		t.Errorf("Luke Cage: esperava Hero for Hire em 1o, veio %v", got)
	}

	got = ordenar([]Card{hero, hfh, mw}, "Hero for Hire #1", nil)
	if got[0] != "Hero for Hire" {
		t.Errorf("#1: esperava Hero for Hire em 1o, veio %v", got)
	}

	// "The Amazing Spider-Man" nao pode perder para "Spider-Man" quando o usuario digita "Amazing Spider-Man".
	sp := card("Spider-Man", "Marvel Comics · 2024")
	asm := card("The Amazing Spider-Man", "Marvel Comics · 2025")
	got = ordenar([]Card{sp, asm}, "Amazing Spider-Man",
		map[string][]string{"Spider-Man": {"spider", "man"}, "The Amazing Spider-Man": {"amazing", "spider", "man"}})
	if got[0] != "The Amazing Spider-Man" {
		t.Errorf("Spider: esperava The Amazing Spider-Man em 1o, veio %v", got)
	}

	// O ano digitado separa volumes com o mesmo titulo.
	got = ordenar([]Card{
		card("Iron Man (2026-)", "Marvel Comics · 2026"),
		card("Iron Man (1968)", "Marvel Comics · 1968"),
		card("Iron Man (2005)", "Marvel Comics · 2005"),
		card("Iron Man (2013)", "Marvel Comics · 2013"),
	}, "Iron Man #21 (2007)", nil)
	if got[0] != "Iron Man (2005)" {
		t.Errorf("Iron Man 2007: esperava Iron Man (2005) em 1o, veio %v", got)
	}

	got = ordenar([]Card{
		card("She-Hulk (2005-2009)", "Marvel Comics · 2005"),
		card("She-Hulk (2022-)", "Marvel Comics · 2022"),
		card("She-Hulk (2004-2005)", "Marvel Comics · 2004"),
	}, "She-Hulk #1 (2022)", nil)
	if got[0] != "She-Hulk (2022-)" {
		t.Errorf("She-Hulk 2022: esperava She-Hulk (2022-) em 1o, veio %v", got)
	}

	// "#1 (2018)" e o #1 da serie que comecou em 2018, nao da que terminou em 2018.
	got = ordenar([]Card{
		card("The Amazing Spider-Man (1963-2018)", "Marvel Comics · 1963"),
		card("The Amazing Spider-Man (2018-2022)", "Marvel Comics · 2018"),
		card("The Amazing Spider-Man (2015-2018)", "Marvel Comics · 2015"),
	}, "The Amazing Spider-Man #1 (2018)", nil)
	if got[0] != "The Amazing Spider-Man (2018-2022)" {
		t.Errorf("Amazing Spider-Man 2018: esperava (2018-2022) em 1o, veio %v", got)
	}

	// Ano nao pode fazer um titulo fraco ganhar de um titulo bem mais parecido.
	got = ordenar([]Card{
		card("Supergirl and the Legion of Super-Heroes (2006-2008)", "DC Comics · 2006"),
		card("Wonder Man (2007)", "Marvel Comics · 2007"),
		card("Wonder Woman (2006-2010)", "DC Comics · 2006"),
	}, "Wonder Man: My Fair Super Hero #1 (2006)", nil)
	if got[0] != "Wonder Man (2007)" {
		t.Errorf("Wonder Man 2006: esperava Wonder Man (2007) em 1o, veio %v", got)
	}

	// "Captain America: White" (2008 no site) tem que ganhar de Captain America (2015) mesmo com o ano 2015 no pedido.
	got = ordenar([]Card{
		card("Captain America (2015-2017)", "Marvel Comics · 2015"),
		card("Captain America: White", "Marvel Comics · 2008"),
	}, "Captain America: White #1 (2015)", map[string][]string{"Captain America (2015-2017)": {"captain", "america"}})
	if got[0] != "Captain America: White" {
		t.Errorf("Captain America White: esperava Captain America: White em 1o, veio %v", got)
	}
}

func TestPaginasParaSeguir(t *testing.T) {
	// 19 respostas = 2 paginas: segue para a pagina 2.
	if got := paginasParaSeguir(map[int]string{2: "u2"}); !reflect.DeepEqual(got, []string{"u2"}) {
		t.Errorf("2 paginas: %v", got)
	}
	// 5 paginas (limite) ainda segue, em ordem.
	got := paginasParaSeguir(map[int]string{4: "u4", 2: "u2", 5: "u5", 3: "u3"})
	if !reflect.DeepEqual(got, []string{"u2", "u3", "u4", "u5"}) {
		t.Errorf("5 paginas: %v", got)
	}
	// Resultado amplo (pagina 10) ou primeira pagina apenas: nao pagina.
	if got := paginasParaSeguir(map[int]string{2: "u2", 10: "u10"}); got != nil {
		t.Errorf("resultado amplo nao deveria paginar: %v", got)
	}
	if got := paginasParaSeguir(nil); got != nil {
		t.Errorf("sem paginacao: %v", got)
	}
	if got := paginasParaSeguir(map[int]string{1: "u1"}); got != nil {
		t.Errorf("so pagina 1: %v", got)
	}
}

// Teste contra o site real: "What If? Spider-Man (2018)" fica na pagina 2 da
// busca do batcave (10 por pagina); o primeiro card do site e outro titulo.
func TestBuscaRedeWhatIfSpiderMan(t *testing.T) {
	if os.Getenv("BATCAVE_TEST_REDE") == "" {
		t.Skip("defina BATCAVE_TEST_REDE=1 para rodar contra o batcave.biz")
	}
	n, err := abrirNavegador()
	if err != nil {
		t.Fatal(err)
	}
	defer n.fechar()
	resp, err := buscar(n, "What If? Spider-Man (2018)")
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Cards) == 0 {
		t.Fatal("nenhum resultado")
	}
	if resp.Cards[0].Titulo != "What If? Spider-Man (2018)" {
		t.Fatalf("primeiro card = %q; esperava \"What If? Spider-Man (2018)\"", resp.Cards[0].Titulo)
	}
}

func TestAvisoBusca(t *testing.T) {
	if a := avisoBusca("Capitain America", "captain america", true, 0); a != "" {
		t.Errorf("primeira tentativa com resultado nao deveria ter aviso: %q", a)
	}
	if a := avisoBusca("Luke Cage, Hero for Hire (1972)", "hero for hire 1972", false, 1972); a != `Não achei "Luke Cage, Hero for Hire (1972)". Mostrando resultados para "hero for hire 1972".` {
		t.Errorf("aviso inesperado: %q", a)
	}
	if a := avisoBusca("Avengers #19 (1999)", "avengers", false, 1999); !strings.Contains(a, `"avengers" (priorizando o ano 1999)`) {
		t.Errorf("aviso sem nota de ano: %q", a)
	}
	if a := avisoBusca("xyzzy", "", false, 0); a != "" {
		t.Errorf("sem resultados nao deveria ter aviso: %q", a)
	}
	// Titulo exato que cobre o ano nao precisa de aviso; "Captain America:
	// White" (card de 2008) com ano 2015 mantem o aviso.
	agente := Card{Titulo: "Agent Carter: S.H.I.E.L.D. 50th Anniversary", Meta: "Marvel Comics · 2015"}
	if !tituloExatoCobreAno(agente, tokensTitulo("agent carter s h i e l d 50th anniversary"), 2015) {
		t.Error("Agent Carter 2015 deveria suprimir o aviso")
	}
	branco := Card{Titulo: "Captain America: White", Meta: "Marvel Comics · 2008"}
	if tituloExatoCobreAno(branco, tokensTitulo("captain america white"), 2015) {
		t.Error("Captain America: White 2008 nao deveria suprimir o aviso de 2015")
	}
}
