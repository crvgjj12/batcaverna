package main

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSalvarIAProvedorAPI(t *testing.T) {
	antigo := configIAOverride
	configIAOverride = filepath.Join(t.TempDir(), "ia.json")
	defer func() { configIAOverride = antigo }()
	ini := configIA()
	reqs := make([]ProvedorReq, 0, len(ini.Provedores)+1)
	for _, p := range ini.Provedores {
		reqs = append(reqs, ProvedorReq{ProvedorIA: p})
	}
	api := ProvedorIA{
		ID:        "acme-gateway",
		Nome:      "Acme",
		Tipo:      "api",
		Protocolo: protoOpenAIChat,
		BaseURL:   "https://gateway.example/v1/",
		Modelos:   []string{"m1", "m1", " m2 "},
		Modelo:    "m2",
		Chave:     "sk-teste",
	}
	reqs = append(reqs, ProvedorReq{ProvedorIA: api})
	salvo, err := salvarIA(SalvarIAReq{Padrao: ini.Padrao, Provedores: reqs})
	if err != nil {
		t.Fatalf("salvar provedor api falhou: %v", err)
	}
	var achado *ProvedorIA
	for i := range salvo.Provedores {
		if salvo.Provedores[i].ID == "acme-gateway" {
			achado = &salvo.Provedores[i]
		}
	}
	if achado == nil {
		t.Fatal("provedor api não foi salvo")
	}
	if achado.BaseURL != "https://gateway.example/v1" {
		t.Errorf("BaseURL não normalizada: %q", achado.BaseURL)
	}
	if strings.Join(achado.Modelos, ",") != "m1,m2" {
		t.Errorf("modelos deveriam ser deduplicados: %v", achado.Modelos)
	}
	if achado.Chave != "sk-teste" || achado.Modelo != "m2" {
		t.Errorf("chave/modelo perdidos: %+v", achado)
	}
	view := iaView(salvo)
	for _, p := range view.Provedores {
		if p.ID != "acme-gateway" {
			continue
		}
		if p.Chave != "" || !p.ChaveDefinida || !p.Disponivel || !p.Login.Conectado {
			t.Errorf("view do api incorreta: %+v", p)
		}
	}
	// Reenviar sem chave mantém a chave salva.
	for i := range reqs {
		if reqs[i].ID == "acme-gateway" {
			reqs[i].Chave = ""
		}
	}
	ressalvo, err := salvarIA(SalvarIAReq{Padrao: salvo.Padrao, Provedores: reqs})
	if err != nil {
		t.Fatalf("reenvio sem chave falhou: %v", err)
	}
	for _, p := range ressalvo.Provedores {
		if p.ID == "acme-gateway" && p.Chave != "sk-teste" {
			t.Errorf("chave salva deveria ser mantida, veio %q", p.Chave)
		}
	}
}

func TestSalvarIAProvedorAPIInvalido(t *testing.T) {
	antigo := configIAOverride
	configIAOverride = filepath.Join(t.TempDir(), "ia.json")
	defer func() { configIAOverride = antigo }()
	ini := configIA()
	baseReqs := func() []ProvedorReq {
		var reqs []ProvedorReq
		for _, p := range ini.Provedores {
			reqs = append(reqs, ProvedorReq{ProvedorIA: p})
		}
		return reqs
	}
	bom := ProvedorIA{
		ID:        "acme-gateway",
		Nome:      "Acme",
		Tipo:      "api",
		Protocolo: protoAnthropic,
		BaseURL:   "https://gateway.example",
		Modelos:   []string{"claude-x"},
	}
	casos := []struct {
		nome string
		mod  func(p *ProvedorIA)
	}{
		{"id inválido", func(p *ProvedorIA) { p.ID = "Acme_Gateway" }},
		{"protocolo inválido", func(p *ProvedorIA) { p.Protocolo = "grpc" }},
		{"base url inválida", func(p *ProvedorIA) { p.BaseURL = "ftp://gateway.example" }},
		{"sem modelos", func(p *ProvedorIA) { p.Modelos = []string{"", " "} }},
		{"modelo fora da lista", func(p *ProvedorIA) { p.Modelo = "outro" }},
		{"gemini sem chave", func(p *ProvedorIA) { p.Protocolo = protoGeminiAPI }},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			p := bom
			p.Modelos = append([]string(nil), bom.Modelos...)
			c.mod(&p)
			reqs := append(baseReqs(), ProvedorReq{ProvedorIA: p})
			if _, err := salvarIA(SalvarIAReq{Padrao: ini.Padrao, Provedores: reqs}); err == nil {
				t.Errorf("esperava erro para %s", c.nome)
			}
		})
	}
}

func TestGerarTextoAPIProtocolos(t *testing.T) {
	casos := []struct {
		protocolo     string
		caminho       string
		baseURL       string
		chave         string
		headerChave   string
		valorChave    string
		resposta      string
		textoEsperado string
		marcaImagem   string
	}{
		{
			protoOpenAIChat, "/v1/chat/completions", "/v1", "sk-1", "Authorization", "Bearer sk-1",
			`{"choices":[{"message":{"content":"OLÁ CHAT"}}]}`, "OLÁ CHAT", "data:image/png;base64,AAA",
		},
		{
			protoOpenAIResp, "/v1/responses", "/v1", "sk-2", "Authorization", "Bearer sk-2",
			`{"output":[{"content":[{"type":"output_text","text":"OLÁ RESP"}]}]}`, "OLÁ RESP", "input_image",
		},
		{
			protoAnthropic, "/v1/messages", "", "sk-3", "x-api-key", "sk-3",
			`{"content":[{"type":"text","text":"OLÁ ANT"}]}`, "OLÁ ANT", `"media_type":"image/png"`,
		},
		{
			protoGeminiAPI, "/v1beta/models/gemini-teste:generateContent", "/v1beta", "sk-4", "x-goog-api-key", "sk-4",
			`{"candidates":[{"content":{"parts":[{"text":"pensando","thought":true},{"text":"OLÁ GEM"}]}}]}`, "OLÁ GEM", `"mime_type":"image/png"`,
		},
	}
	for _, c := range casos {
		t.Run(c.protocolo, func(t *testing.T) {
			var srv *httptest.Server
			srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != c.caminho {
					t.Errorf("pedido errado: %s %s", r.Method, r.URL.Path)
				}
				if got := r.Header.Get(c.headerChave); got != c.valorChave {
					t.Errorf("header %s = %q, esperado %q", c.headerChave, got, c.valorChave)
				}
				if c.protocolo == protoAnthropic && r.Header.Get("anthropic-version") == "" {
					t.Errorf("faltou anthropic-version")
				}
				corpo, _ := io.ReadAll(r.Body)
				if !strings.Contains(string(corpo), c.marcaImagem) {
					t.Errorf("corpo sem imagem (%s): %s", c.marcaImagem, corpo)
				}
				if !strings.Contains(string(corpo), "gemini-teste") && c.protocolo != protoGeminiAPI {
					t.Errorf("corpo sem modelo: %s", corpo)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(c.resposta))
			}))
			defer srv.Close()
			prov := ProvedorIA{
				ID:        "teste",
				Tipo:      "api",
				Protocolo: c.protocolo,
				BaseURL:   srv.URL + c.baseURL,
				Modelo:    "gemini-teste",
				Chave:     c.chave,
				Modelos:   []string{"gemini-teste"},
			}
			texto, err := gerarTextoAPI(context.Background(), prov, "prompt de teste", []imagemAPI{{Mime: "image/png", Data: "AAA"}})
			if err != nil {
				t.Fatalf("gerarTextoAPI falhou: %v", err)
			}
			if texto != c.textoEsperado {
				t.Errorf("texto = %q, esperado %q", texto, c.textoEsperado)
			}
		})
	}
}

func TestGerarTextoAPIErroHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":{"message":"chave inválida"}}`, http.StatusUnauthorized)
	}))
	defer srv.Close()
	prov := ProvedorIA{Protocolo: protoOpenAIChat, BaseURL: srv.URL + "/v1", Modelo: "m", Chave: "x"}
	_, err := gerarTextoAPI(context.Background(), prov, "oi", nil)
	if err == nil || !strings.Contains(err.Error(), "401") || !strings.Contains(err.Error(), "chave inválida") {
		t.Fatalf("erro HTTP deveria citar status e mensagem: %v", err)
	}
}

func TestListarModelosAPIFormatos(t *testing.T) {
	casos := []struct {
		protocolo string
		caminho   string
		baseURL   string
		resposta  string
		esperados string
		header    string
		valor     string
	}{
		{protoOpenAIChat, "/v1/models", "/v1", `{"data":[{"id":"gpt-a"},{"id":"gpt-b"}]}`, "gpt-a,gpt-b", "Authorization", "Bearer k1"},
		{protoAnthropic, "/v1/models", "", `{"data":[{"id":"claude-a","type":"model"}],"has_more":false}`, "claude-a", "x-api-key", "k1"},
		{protoGeminiAPI, "/v1beta/models", "/v1beta", `{"models":[{"name":"models/gemini-a"},{"name":"models/gemini-b"}]}`, "gemini-a,gemini-b", "x-goog-api-key", "k1"},
	}
	for _, c := range casos {
		t.Run(c.protocolo, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != c.caminho {
					t.Errorf("pedido errado: %s %s", r.Method, r.URL.Path)
				}
				if got := r.Header.Get(c.header); got != c.valor {
					t.Errorf("header %s = %q, esperado %q", c.header, got, c.valor)
				}
				_, _ = w.Write([]byte(c.resposta))
			}))
			defer srv.Close()
			modelos, err := listarModelosAPI(context.Background(), c.protocolo, srv.URL+c.baseURL, "k1")
			if err != nil {
				t.Fatalf("listarModelosAPI falhou: %v", err)
			}
			if strings.Join(modelos, ",") != c.esperados {
				t.Errorf("modelos = %v, esperado %s", modelos, c.esperados)
			}
		})
	}
}

func TestHandleModelosIAUsaChaveSalva(t *testing.T) {
	antigo := configIAOverride
	configIAOverride = filepath.Join(t.TempDir(), "ia.json")
	defer func() { configIAOverride = antigo }()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer segredo-salvo" {
			t.Errorf("chave salva não foi usada: %q", r.Header.Get("Authorization"))
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"modelo-x"}]}`))
	}))
	defer srv.Close()
	ini := configIA()
	reqs := make([]ProvedorReq, 0, len(ini.Provedores)+1)
	for _, p := range ini.Provedores {
		reqs = append(reqs, ProvedorReq{ProvedorIA: p})
	}
	reqs = append(reqs, ProvedorReq{ProvedorIA: ProvedorIA{
		ID:        "gateway-teste",
		Tipo:      "api",
		Protocolo: protoOpenAIChat,
		BaseURL:   srv.URL + "/v1",
		Modelos:   []string{"modelo-x"},
		Chave:     "segredo-salvo",
	}})
	if _, err := salvarIA(SalvarIAReq{Padrao: ini.Padrao, Provedores: reqs}); err != nil {
		t.Fatalf("salvarIA falhou: %v", err)
	}
	corpo := `{"id":"gateway-teste","protocolo":"openai-completions","baseUrl":"` + srv.URL + `/v1"}`
	r := httptest.NewRequest(http.MethodPost, "/api/ia/modelos", strings.NewReader(corpo))
	w := httptest.NewRecorder()
	handleModelosIA(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, corpo = %s", w.Code, w.Body.String())
	}
	var resp struct {
		Modelos []string `json:"modelos"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil || len(resp.Modelos) != 1 || resp.Modelos[0] != "modelo-x" {
		t.Fatalf("resposta inesperada: %s (%v)", w.Body.String(), err)
	}
}

func TestExtrairENormalizarRegistrosAPI(t *testing.T) {
	texto := "Aqui está o resultado:\n```json\n[{\"id\":\"x1\",\"tipo\":\"grito\",\"original\":\"HEY\",\"traducao\":\" oi  galera \",\"enfase\":[\"oi\"],\"caixa\":[10,10,150,120]},{\"tipo\":\"fala\",\"traducao\":\"SEM CAIXA\",\"caixa\":\"errada\"}]\n```\nFim."
	brutos, err := extrairRegistrosAPI(texto)
	if err != nil {
		t.Fatalf("extração falhou: %v", err)
	}
	regs := normalizarRegistrosAPI(brutos, 3, 100, 100)
	if len(regs) != 1 {
		t.Fatalf("esperava 1 registro válido, veio %d: %+v", len(regs), regs)
	}
	r := regs[0]
	if r.Pagina != 3 || r.Tipo != "fala" || r.Traducao != "OI GALERA" {
		t.Errorf("registro normalizado errado: %+v", r)
	}
	if r.Caixa != [4]int{10, 10, 100, 100} {
		t.Errorf("caixa deveria ser limitada à imagem: %v", r.Caixa)
	}
	if len(r.Enfase) != 1 || r.Enfase[0] != "OI" {
		t.Errorf("ênfase errada: %v", r.Enfase)
	}
	// Objeto {registros:[...]} com texto ao redor.
	obj := `Resposta: {"registros":[{"tipo":"narracao","traducao":"era uma vez","caixa":[1,2,50,60]}]} valeu`
	brutos2, err := extrairRegistrosAPI(obj)
	if err != nil || len(brutos2) != 1 {
		t.Fatalf("objeto registros falhou: %v %v", brutos2, err)
	}
	regs2 := normalizarRegistrosAPI(brutos2, 1, 0, 0)
	if len(regs2) != 1 || regs2[0].Tipo != "narracao" || regs2[0].Traducao != "ERA UMA VEZ" || regs2[0].ID == "" {
		t.Errorf("registro objeto errado: %+v", regs2)
	}
	// Caixa invertida é descartada.
	if got := normalizarRegistrosAPI([]map[string]any{{"tipo": "fala", "traducao": "x", "caixa": []any{50.0, 60.0, 10.0, 20.0}}}, 1, 0, 0); len(got) != 0 {
		t.Errorf("caixa invertida deveria ser descartada: %+v", got)
	}
	if _, err := extrairRegistrosAPI("não tem json aqui"); err == nil {
		t.Errorf("texto sem JSON deveria dar erro")
	}
}

func TestExecutarTraducaoAPIFluxo(t *testing.T) {
	skillDir := filepath.Join("skills", "hq-traducao-ptbr")
	if !fileExists(filepath.Join(skillDir, "scripts", "extract_pages.py")) || !fileExists(filepath.Join(skillDir, "scripts", "render_hq.py")) {
		t.Skip("skill hq-traducao-ptbr não está presente")
	}
	py := pythonPath()
	if exec.Command(py, "-c", "import cv2, fitz, PIL, numpy").Run() != nil {
		t.Skip("interpretador Python sem cv2/fitz/PIL/numpy")
	}
	// Página sintética 800x1200 com uma "caixa" de texto no centro.
	img := image.NewNRGBA(image.Rect(0, 0, 800, 1200))
	for y := 0; y < 1200; y++ {
		for x := 0; x < 800; x++ {
			img.SetNRGBA(x, y, color.NRGBA{255, 255, 255, 255})
		}
	}
	for x := 200; x <= 600; x++ {
		for _, y := range []int{400, 401, 402, 500, 501, 502} {
			img.SetNRGBA(x, y, color.NRGBA{0, 0, 0, 255})
		}
	}
	for y := 400; y <= 502; y++ {
		for _, x := range []int{200, 201, 202, 600, 601, 602} {
			img.SetNRGBA(x, y, color.NRGBA{0, 0, 0, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	pw := novoEscritorPDF(dir, "Teste API")
	for i := 0; i < 2; i++ {
		if err := pw.adicionar(paginaProcessada{Bytes: buf.Bytes(), Ext: "png", Tipo: "image/png", FpdfTipo: "PNG", Largura: 800, Altura: 1200}); err != nil {
			t.Fatal(err)
		}
	}
	pdf, err := pw.finalizar()
	if err != nil {
		t.Fatal(err)
	}
	saida := filepath.Join(dir, "Teste API [PT-BR].pdf")
	trabalho := filepath.Join(dir, "trabalho")
	if err := os.MkdirAll(trabalho, 0o755); err != nil {
		t.Fatal(err)
	}
	var chamadas int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		n := atomic.AddInt32(&chamadas, 1)
		// Cada página válida: registro dentro da página.
		resp := `{"choices":[{"message":{"content":"[{\"id\":\"p01_b01\",\"tipo\":\"fala\",\"original\":\"HELLO\",\"traducao\":\"OLÁ MUNDO\",\"enfase\":[\"OLÁ\"],\"caixa\":[250,420,550,480]}]"}}]}`
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(resp))
		_ = n
	}))
	defer srv.Close()
	prov := ProvedorIA{
		ID:        "teste",
		Nome:      "API Teste",
		Tipo:      "api",
		Protocolo: protoOpenAIChat,
		BaseURL:   srv.URL + "/v1",
		Modelo:    "visao-teste",
		Modelos:   []string{"visao-teste"},
		Chave:     "k",
	}
	j := &Job{ID: "jobteste", Titulo: "Teste"}
	got, err := executarTraducaoAPI(j, prov, pdf, trabalho, saida, skillDir)
	if err != nil {
		t.Fatalf("executarTraducaoAPI falhou: %v\nlog: %s", err, strings.Join(j.Log, "\n"))
	}
	if got != saida || !fileExists(saida) {
		t.Fatalf("PDF [PT-BR] não gerado em %s", saida)
	}
	b, err := os.ReadFile(saida)
	if err != nil || !bytes.HasPrefix(b, []byte("%PDF-")) || len(b) < 500 {
		t.Fatalf("PDF final inválido: %v (%d bytes)", err, len(b))
	}
	if atomic.LoadInt32(&chamadas) != 2 {
		t.Errorf("esperava 2 chamadas à API (uma por página), houve %d", chamadas)
	}
	jsonBytes, err := os.ReadFile(filepath.Join(trabalho, "hq.json"))
	if err != nil {
		t.Fatal(err)
	}
	var hq struct {
		Registros []registroAPI `json:"registros"`
	}
	if err := json.Unmarshal(jsonBytes, &hq); err != nil || len(hq.Registros) != 2 {
		t.Fatalf("hq.json inesperado: %v %s", err, jsonBytes)
	}
	if hq.Registros[0].Pagina != 1 || hq.Registros[1].Pagina != 2 || hq.Registros[0].Traducao != "OLÁ MUNDO" {
		t.Errorf("registros errados: %+v", hq.Registros)
	}
}
