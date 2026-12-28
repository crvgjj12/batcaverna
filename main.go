package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed all:web/dist
var webDist embed.FS

var dirProjeto string

// versao é injetada no build de release: -ldflags "-X main.versao=v0.1.0".
var versao = "dev"

func pastaHqs() string {
	if v := os.Getenv("BATCAVE_PASTA_HQS"); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		home = "."
	}
	return filepath.Join(home, "Downloads", "Hqs")
}

var (
	reDoisPontos = regexp.MustCompile(`\s*:\s*`)
	reInvalidos  = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)
)

func nomeArquivo(titulo string) string {
	nome := reDoisPontos.ReplaceAllString(titulo, " - ")
	nome = reInvalidos.ReplaceAllString(nome, "")
	nome = strings.Join(strings.Fields(nome), " ")
	nome = strings.Trim(nome, " .")
	if nome == "" {
		nome = "HQ"
	}
	return nome
}

var (
	jobsMu  sync.Mutex
	jobs    = map[string]*Job{}
	navegMu sync.Mutex
	naveg   *navegador

	capaMu    sync.Mutex
	capaCache = map[string]capaGuardada{}
)

type capaGuardada struct {
	bytes []byte
	tipo  string
}

type DownloadReq struct {
	Leitor    string     `json:"leitor"`
	Titulo    string     `json:"titulo"`
	Capitulos []Capitulo `json:"capitulos"`
	Traduzir  bool       `json:"traduzir"`
	Provedor  string     `json:"provedor,omitempty"`
	Formato   string     `json:"formato,omitempty"`
	Qualidade string     `json:"qualidade,omitempty"`
}

func extrairNewsID(leitor string) string {
	u, err := url.Parse(leitor)
	if err != nil {
		return ""
	}
	partes := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(partes) >= 2 && partes[0] == "reader" {
		if _, err := strconv.Atoi(partes[1]); err == nil {
			return partes[1]
		}
	}
	return ""
}

func tamanhoMB(p string) float64 {
	st, err := os.Stat(p)
	if err != nil {
		return 0
	}
	var total int64
	if !st.IsDir() {
		total = st.Size()
	} else {
		_ = filepath.WalkDir(p, func(_ string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				if info, e := d.Info(); e == nil {
					total += info.Size()
				}
			}
			return nil
		})
	}
	return float64(total) / (1024 * 1024)
}

func readerDoCapitulo(leitor string, id int) (string, error) {
	if !hostBatcave(leitor) {
		return "", errors.New("link do reader inválido")
	}
	newsID := extrairNewsID(leitor)
	if newsID == "" || id <= 0 {
		return "", errors.New("link do reader inválido")
	}
	return fmt.Sprintf("%s/reader/%s/%d", baseURL, newsID, id), nil
}

// unidade é um PDF a gerar: uma edição inteira ou uma faixa de páginas dela.
type unidade struct {
	titulo    string
	readerURL string
	faixa     faixa
	traduzir  bool
	subpasta  string // "" = pasta Hqs; senão, subpasta com o nome da série
}

func montarUnidades(req DownloadReq) ([]unidade, error) {
	var out []unidade
	// Grupo = série (mesmo leitor). Série com mais de um PDF (várias edições ou faixas) ganha subpasta própria.
	type grupo struct {
		serie string
		total int
	}
	grupos := map[string]*grupo{}
	var ordem []*grupo
	var grupoDe []*grupo
	for _, ch := range req.Capitulos {
		leitor := ch.Leitor
		if leitor == "" {
			leitor = req.Leitor
		}
		if !hostBatcave(leitor) || extrairNewsID(leitor) == "" {
			return nil, errors.New("link do reader inválido")
		}
		if ch.ID <= 0 {
			return nil, errors.New("edição inválida")
		}
		readerURL, err := readerDoCapitulo(leitor, ch.ID)
		if err != nil {
			return nil, err
		}
		base := strings.TrimSpace(ch.Titulo)
		if base == "" {
			base = strings.TrimSpace(req.Titulo)
		}
		if base == "" {
			base = fmt.Sprintf("HQ #%d", ch.ID)
		}
		fs, err := interpretarFaixas(ch.Paginas)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", base, err)
		}
		if len(fs) == 0 {
			fs = []faixa{{}}
		}
		traduzir := req.Traduzir
		if ch.Traduzir != nil {
			traduzir = *ch.Traduzir
		}
		g := grupos[leitor]
		if g == nil {
			g = &grupo{}
			grupos[leitor] = g
			ordem = append(ordem, g)
		}
		if s := strings.TrimSpace(ch.Serie); s != "" && g.serie == "" {
			g.serie = s
		}
		for _, f := range fs {
			out = append(out, unidade{
				titulo:    rotuloFaixa(base, f),
				readerURL: readerURL,
				faixa:     f,
				traduzir:  traduzir,
			})
			grupoDe = append(grupoDe, g)
			g.total++
		}
		if len(out) > 120 {
			return nil, errors.New("no máximo 120 PDFs por vez")
		}
	}
	if len(ordem) == 1 && ordem[0].serie == "" {
		ordem[0].serie = strings.TrimSpace(req.Titulo)
	}
	for i, g := range grupoDe {
		if g.total > 1 {
			nome := strings.TrimSpace(g.serie)
			if nome == "" {
				nome = "HQ"
			}
			out[i].subpasta = nomeArquivo(nome)
		}
	}
	return out, nil
}

func rodarJob(j *Job, req DownloadReq) {
	n, err := garantirNavegador()
	if err != nil {
		j.falhar(err)
		return
	}
	formato, err := normalizarFormato(req.Formato)
	if err != nil {
		j.falhar(err)
		return
	}
	qualidade, err := normalizarQualidade(req.Qualidade)
	if err != nil {
		j.falhar(err)
		return
	}
	unidades, err := montarUnidades(req)
	if err != nil {
		j.falhar(err)
		return
	}
	if err := os.MkdirAll(pastaHqs(), 0o755); err != nil {
		j.falhar(err)
		return
	}
	var passos []Passo
	indiceBaixa := make([]int, len(unidades))
	indiceTrad := make([]int, len(unidades))
	for i, u := range unidades {
		indiceBaixa[i] = len(passos)
		passos = append(passos, Passo{Nome: "Baixar " + u.titulo, Estado: "pendente"})
		indiceTrad[i] = -1
		if u.traduzir {
			indiceTrad[i] = len(passos)
			passos = append(passos, Passo{Nome: "Traduzir " + u.titulo, Estado: "pendente"})
		}
	}
	j.definirPassos(passos)

	type listaCache struct {
		imagens []string
		err     error
	}
	// A lista de páginas de cada edição é buscada uma vez só, mesmo com várias faixas.
	cache := map[string]listaCache{}
	var erros []string

	for i, u := range unidades {
		ib, it := indiceBaixa[i], indiceTrad[i]
		j.estado("baixando")
		j.iniciarPasso(ib, "baixando")
		j.logf("Capítulo: %s", u.titulo)
		lc, ok := cache[u.readerURL]
		if !ok {
			_, imagens, err := dadosCapitulo(n, u.readerURL)
			lc = listaCache{imagens: imagens, err: err}
			cache[u.readerURL] = lc
		}
		if lc.err != nil {
			j.logf("  reader falhou: %v", lc.err)
			j.falharPasso(ib, lc.err.Error())
			if it >= 0 {
				j.pularPasso(it, "download falhou")
			}
			erros = append(erros, u.titulo+": "+lc.err.Error())
			continue
		}
		urls, err := recortarPaginas(lc.imagens, u.faixa)
		if err != nil {
			j.logf("  %v", err)
			j.falharPasso(ib, err.Error())
			if it >= 0 {
				j.pularPasso(it, "download falhou")
			}
			erros = append(erros, u.titulo+": "+err.Error())
			continue
		}
		j.logf("  %d páginas encontradas; baixando e montando o arquivo (%s, %s)...", len(urls), formato, qualidade)
		dirSaida := pastaHqs()
		if u.subpasta != "" {
			dirSaida = filepath.Join(dirSaida, u.subpasta)
			if err := os.MkdirAll(dirSaida, 0o755); err != nil {
				j.logf("  pasta de saída falhou: %v", err)
				j.falharPasso(ib, err.Error())
				if it >= 0 {
					j.pularPasso(it, "download falhou")
				}
				erros = append(erros, u.titulo+": "+err.Error())
				continue
			}
		}
		saidaBase := filepath.Join(dirSaida, nomeArquivo(u.titulo))
		pags, saida, err := gerarArquivo(j, n, u.titulo, u.readerURL, saidaBase, urls, formato, qualidade)
		if err != nil {
			j.logf("  arquivo não gerado: %v", err)
			j.falharPasso(ib, err.Error())
			if it >= 0 {
				j.pularPasso(it, "download falhou")
			}
			erros = append(erros, u.titulo+": "+err.Error())
			continue
		}
		j.arquivo(saida)
		j.concluirPasso(ib)
		j.logf("  arquivo salvo: %s (%d páginas, %.1f MB)", saida, pags, tamanhoMB(saida))
		if it >= 0 {
			j.estado("traduzindo")
			j.iniciarPasso(it, "traduzindo")
			trad, err := executarTraducao(j, saida, req.Provedor)
			if err != nil {
				j.logf("  tradução falhou: %v", err)
				j.falharPasso(it, err.Error())
				erros = append(erros, "tradução de "+u.titulo+": "+err.Error())
				continue
			}
			j.arquivo(trad)
			j.concluirPasso(it)
			j.logf("  arquivo traduzido salvo: %s (%.1f MB)", trad, tamanhoMB(trad))
		}
	}
	status := "concluido"
	if len(erros) > 0 {
		if j.qtdArquivos() == 0 {
			status = "erro"
		} else {
			status = "concluido_com_falhas"
		}
	}
	j.finalizar(status, erros)
}

func escreverJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func escreverErro(w http.ResponseWriter, code int, err error) {
	escreverJSON(w, code, map[string]string{"erro": err.Error()})
}

func garantirNavegador() (*navegador, error) {
	navegMu.Lock()
	defer navegMu.Unlock()
	if naveg != nil && naveg.vivo() {
		return naveg, nil
	}
	if naveg != nil {
		antigo := naveg
		naveg = nil
		go antigo.fechar()
	}
	n, err := abrirNavegador()
	if err != nil {
		return nil, fmt.Errorf("Chrome não está disponível (%v); feche e abra o programa se persistir", err)
	}
	naveg = n
	return n, nil
}

func exigirNavegador(w http.ResponseWriter) (*navegador, bool) {
	n, err := garantirNavegador()
	if err != nil {
		escreverErro(w, http.StatusServiceUnavailable, err)
		return nil, false
	}
	return n, true
}

func handleSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	consulta, _ := traduzirConsulta(q)
	if strings.TrimSpace(q) != "" && !consultaValida(consulta) {
		escreverJSON(w, http.StatusOK, BuscaResposta{Cards: []Card{}, Consulta: strings.TrimSpace(q), Aviso: avisoIdioma(q)})
		return
	}
	if strings.TrimSpace(q) != "" {
		if resp, ok := lerCacheBusca(consulta); ok {
			if resp.Cards == nil {
				resp.Cards = []Card{}
			}
			escreverJSON(w, http.StatusOK, resp)
			return
		}
	}
	n, ok := exigirNavegador(w)
	if !ok {
		return
	}
	resp, err := buscar(n, q)
	if err != nil {
		escreverErro(w, http.StatusBadGateway, err)
		return
	}
	if resp.Cards == nil {
		resp.Cards = []Card{}
	}
	guardarCacheBusca(resp.Consulta, resp)
	escreverJSON(w, http.StatusOK, resp)
}

func handleSerie(w http.ResponseWriter, r *http.Request) {
	n, ok := exigirNavegador(w)
	if !ok {
		return
	}
	sr, err := serie(n, r.URL.Query().Get("leitor"))
	if err != nil {
		escreverErro(w, http.StatusBadGateway, err)
		return
	}
	escreverJSON(w, http.StatusOK, sr)
}

func handleCapa(w http.ResponseWriter, r *http.Request) {
	u := r.URL.Query().Get("url")
	if !hostBatcave(u) {
		escreverErro(w, http.StatusBadRequest, errors.New("endereço de imagem inválido"))
		return
	}
	capaMu.Lock()
	g, ok := capaCache[u]
	capaMu.Unlock()
	if !ok {
		if g, ok = lerCapaDisco(u); ok {
			capaMu.Lock()
			capaCache[u] = g
			capaMu.Unlock()
		}
	}
	if !ok {
		n, okNav := exigirNavegador(w)
		if !okNav {
			return
		}
		a := n.novaAba()
		defer a.cancel()
		if err := a.preparar(); err != nil {
			escreverErro(w, http.StatusBadGateway, err)
			return
		}
		b, err := a.baixarBytes(u, "")
		if err != nil {
			escreverErro(w, http.StatusBadGateway, err)
			return
		}
		g = capaGuardada{bytes: b, tipo: http.DetectContentType(b)}
		gravarCapaDisco(u, g)
		capaMu.Lock()
		if len(capaCache) > 120 {
			capaCache = map[string]capaGuardada{}
		}
		capaCache[u] = g
		capaMu.Unlock()
	}
	w.Header().Set("Content-Type", g.tipo)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(g.bytes)
}

func handleCriarJob(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req DownloadReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		escreverErro(w, http.StatusBadRequest, errors.New("pedido inválido"))
		return
	}
	if len(req.Capitulos) == 0 || len(req.Capitulos) > 60 {
		escreverErro(w, http.StatusBadRequest, errors.New("escolha entre 1 e 60 edições"))
		return
	}
	formato, err := normalizarFormato(req.Formato)
	if err != nil {
		escreverErro(w, http.StatusBadRequest, err)
		return
	}
	if _, err := normalizarQualidade(req.Qualidade); err != nil {
		escreverErro(w, http.StatusBadRequest, err)
		return
	}
	req.Formato = formato
	unidades, err := montarUnidades(req)
	if err != nil {
		escreverErro(w, http.StatusBadRequest, err)
		return
	}
	precisaTraduzir := false
	for _, u := range unidades {
		if u.traduzir {
			precisaTraduzir = true
			break
		}
	}
	if precisaTraduzir {
		if formato != formatoPDF {
			escreverErro(w, http.StatusBadRequest, errors.New("tradução PT-BR só está disponível para PDF"))
			return
		}
		if _, err := resolverProvedor(req.Provedor); err != nil {
			escreverErro(w, http.StatusBadRequest, err)
			return
		}
	}
	titulo := truncarTexto(strings.TrimSpace(req.Titulo), 160)
	if titulo == "" {
		if len(req.Capitulos) == 1 && strings.TrimSpace(req.Capitulos[0].Titulo) != "" {
			titulo = truncarTexto(strings.TrimSpace(req.Capitulos[0].Titulo), 160)
		} else {
			titulo = fmt.Sprintf("%d arquivo(s)", len(unidades))
		}
	}
	buf := make([]byte, 6)
	_, _ = rand.Read(buf)
	id := hex.EncodeToString(buf)
	j := &Job{ID: id, Titulo: titulo, Status: "baixando", Inicio: time.Now()}
	jobsMu.Lock()
	jobs[id] = j
	jobsMu.Unlock()
	go rodarJob(j, req)
	escreverJSON(w, http.StatusOK, j.view())
}

func handleJob(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	jobsMu.Lock()
	j := jobs[id]
	jobsMu.Unlock()
	if j == nil {
		escreverErro(w, http.StatusNotFound, errors.New("trabalho não encontrado"))
		return
	}
	escreverJSON(w, http.StatusOK, j.view())
}

func handleIA(w http.ResponseWriter, r *http.Request) {
	escreverJSON(w, http.StatusOK, iaView(configIA()))
}

func handleSalvarIA(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	var req SalvarIAReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		escreverErro(w, http.StatusBadRequest, errors.New("pedido inválido"))
		return
	}
	cfg, err := salvarIA(req)
	if err != nil {
		escreverErro(w, http.StatusBadRequest, err)
		return
	}
	escreverJSON(w, http.StatusOK, iaView(cfg))
}

func handleLoginIA(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		escreverErro(w, http.StatusBadRequest, errors.New("pedido inválido"))
		return
	}
	p, err := resolverProvedor(req.ID)
	if err != nil {
		escreverErro(w, http.StatusBadRequest, err)
		return
	}
	msg, err := iniciarLoginIA(p)
	if err != nil {
		escreverErro(w, http.StatusBadRequest, err)
		return
	}
	escreverJSON(w, http.StatusOK, map[string]string{"mensagem": msg})
}

// handleModelosIA lista os modelos de uma API compatível usando a chave informada
// ou a já salva para o provedor (sem devolvê-la ao navegador).
func handleModelosIA(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var req struct {
		ID           string `json:"id"`
		Protocolo    string `json:"protocolo"`
		BaseURL      string `json:"baseUrl"`
		Chave        string `json:"chave"`
		RemoverChave bool   `json:"removerChave"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		escreverErro(w, http.StatusBadRequest, errors.New("pedido inválido"))
		return
	}
	chave := strings.TrimSpace(req.Chave)
	if chave == "" && req.ID != "" && !req.RemoverChave {
		if p, err := resolverProvedor(req.ID); err == nil && p.Tipo == "api" {
			chave = p.Chave
		}
	}
	modelos, err := listarModelosAPI(r.Context(), strings.TrimSpace(req.Protocolo), strings.TrimSpace(req.BaseURL), chave)
	if err != nil {
		escreverErro(w, http.StatusBadGateway, err)
		return
	}
	escreverJSON(w, http.StatusOK, map[string]any{"modelos": modelos})
}

// handleTesteIA testa o provedor com uma pergunta simples. Usa a chave enviada
// ou a já salva para o id (sem devolvê-la ao navegador).
func handleTesteIA(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var req ProvedorReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		escreverErro(w, http.StatusBadRequest, errors.New("pedido inválido"))
		return
	}
	p := req.ProvedorIA
	p.ID = strings.TrimSpace(p.ID)
	p.Nome = strings.TrimSpace(p.Nome)
	p.Tipo = strings.TrimSpace(p.Tipo)
	p.Modelo = strings.TrimSpace(p.Modelo)
	p.Comando = strings.TrimSpace(p.Comando)
	p.Argumentos = strings.TrimSpace(p.Argumentos)
	p.ChaveEnv = strings.TrimSpace(p.ChaveEnv)
	p.Chave = strings.TrimSpace(p.Chave)
	p.Protocolo = strings.TrimSpace(p.Protocolo)
	p.BaseURL = strings.TrimSpace(p.BaseURL)
	if p.Chave == "" && !req.RemoverChave && p.ID != "" {
		if salvo, err := resolverProvedor(p.ID); err == nil {
			p.Chave = salvo.Chave
		}
	}
	escreverJSON(w, http.StatusOK, testarProvedorIA(r.Context(), p))
}

var arquivosEstaticos http.Handler

func servirEstatico(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if p == "" {
		p = "index.html"
	}
	sub, err := fs.Sub(webDist, "web/dist")
	if err != nil {
		http.Error(w, "frontend não embutido", http.StatusInternalServerError)
		return
	}
	if st, err := fs.Stat(sub, p); err == nil && !st.IsDir() && p != "index.html" {
		arquivosEstaticos.ServeHTTP(w, r)
		return
	}
	// "/" e rotas do SPA recebem o index.html direto; passar por FileServer
	// com path index.html faria ele redirecionar para "./".
	b, err := fs.ReadFile(sub, "index.html")
	if err != nil {
		http.Error(w, "frontend não embutido", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(b)
}

func abrirURLExterna(u string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", u)
	case "darwin":
		cmd = exec.Command("open", u)
	default:
		cmd = exec.Command("xdg-open", u)
	}
	if cmd.Start() == nil {
		go cmd.Wait()
	}
}

func main() {
	wd, err := os.Getwd()
	if err != nil {
		log.Fatal(err)
	}
	// No executável distribuído (fora da pasta do código) skills/ e work/ ficam ao lado do .exe.
	dirProjeto = wd
	if _, err := os.Stat(filepath.Join(wd, "go.mod")); err != nil {
		if exe, err := os.Executable(); err == nil {
			dirProjeto = filepath.Dir(exe)
		}
	}
	sub, err := fs.Sub(webDist, "web/dist")
	if err != nil {
		log.Fatal(err)
	}
	arquivosEstaticos = http.FileServer(http.FS(sub))

	porta := os.Getenv("BATCAVE_PORT")
	if porta == "" {
		porta = "8787"
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/search", handleSearch)
	mux.HandleFunc("GET /api/serie", handleSerie)
	mux.HandleFunc("GET /api/capa", handleCapa)
	mux.HandleFunc("GET /api/preview/meta", handlePreviewMeta)
	mux.HandleFunc("GET /api/preview", handlePreviewPagina)
	mux.HandleFunc("POST /api/jobs", handleCriarJob)
	mux.HandleFunc("GET /api/jobs/{id}", handleJob)
	mux.HandleFunc("GET /api/ia", handleIA)
	mux.HandleFunc("PUT /api/ia", handleSalvarIA)
	mux.HandleFunc("POST /api/ia/login", handleLoginIA)
	mux.HandleFunc("POST /api/ia/modelos", handleModelosIA)
	mux.HandleFunc("POST /api/ia/teste", handleTesteIA)
	mux.HandleFunc("GET /api/estado", handleEstado)
	mux.HandleFunc("GET /api/biblioteca", handleBiblioteca)
	mux.HandleFunc("GET /api/biblioteca/meta", handleBibliotecaMeta)
	mux.HandleFunc("GET /api/biblioteca/pagina", handleBibliotecaPagina)
	mux.HandleFunc("GET /api/biblioteca/arquivo", handleBibliotecaArquivo)
	mux.HandleFunc("/", servirEstatico)

	srv := &http.Server{Addr: "127.0.0.1:" + porta, Handler: mux}
	go func() {
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, os.Interrupt)
		<-ch
		navegMu.Lock()
		n := naveg
		navegMu.Unlock()
		if n != nil {
			n.fechar()
		}
		os.Exit(0)
	}()
	ln, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		log.Fatal(err)
	}
	urlApp := "http://" + srv.Addr
	if os.Getenv("BATCAVE_NAO_ABRIR") == "" {
		abrirURLExterna(urlApp)
	}
	log.Printf("Batcaverna %s — abra %s no navegador (Ctrl+C encerra)", versao, urlApp)
	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
