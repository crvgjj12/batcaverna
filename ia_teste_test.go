package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestAjudanteTesteIA é executado como CLI falso: o próprio binário de teste
// responde à pergunta de teste conforme as variáveis de ambiente.
func TestAjudanteTesteIA(t *testing.T) {
	if os.Getenv("BATCAVE_AJUDANTE_TESTE_IA") != "1" {
		return
	}
	if ms := os.Getenv("BATCAVE_AJUDANTE_DORMIR_MS"); ms != "" {
		d, _ := time.ParseDuration(ms + "ms")
		time.Sleep(d)
	}
	if os.Getenv("BATCAVE_AJUDANTE_ERRO") == "1" {
		fmt.Fprint(os.Stderr, "falha simulada do cli")
		os.Exit(3)
	}
	fmt.Print(os.Getenv("BATCAVE_AJUDANTE_RESPOSTA"))
	if os.Getenv("BATCAVE_AJUDANTE_INCLUIR_CHAVE") == "1" {
		fmt.Print(" " + os.Getenv("MINHA_CHAVE"))
	}
}

func cliAjudanteTesteIA() ProvedorIA {
	return ProvedorIA{
		ID:         "fake-cli",
		Nome:       "CLI falso",
		Tipo:       "personalizado",
		Comando:    os.Args[0],
		Argumentos: "-test.run=^TestAjudanteTesteIA$ {prompt}",
	}
}

func TestRespostaCorretaTesteIA(t *testing.T) {
	for _, ok := range []string{"Thanos", "O vilão é THANOS.", "thanos, o titã louco"} {
		if !respostaCorretaTesteIA(ok) {
			t.Errorf("%q deveria ser considerada correta", ok)
		}
	}
	for _, ruim := range []string{"Loki", "Ultron", "não sei", ""} {
		if respostaCorretaTesteIA(ruim) {
			t.Errorf("%q não deveria ser considerada correta", ruim)
		}
	}
}

func TestTestarProvedorIAAPI(t *testing.T) {
	casos := []struct {
		nome       string
		resposta   string
		correto    bool
		status     int
		erroContem string
	}{
		{"resposta certa", `{"choices":[{"message":{"content":"Thanos"}}]}`, true, http.StatusOK, ""},
		{"resposta errada", `{"choices":[{"message":{"content":"Loki"}}]}`, false, http.StatusOK, ""},
		{"erro http", `{"error":{"message":"sem permissão"}}`, false, http.StatusUnauthorized, "API HTTP 401"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" {
					t.Errorf("pedido inesperado: %s %s", r.Method, r.URL.Path)
				}
				if r.Header.Get("Authorization") != "Bearer chave-api" {
					t.Errorf("chave errada no header: %q", r.Header.Get("Authorization"))
				}
				corpo, _ := io.ReadAll(r.Body)
				if !strings.Contains(string(corpo), perguntaTesteIA) {
					t.Errorf("pergunta de teste ausente no corpo: %s", corpo)
				}
				if c.status != http.StatusOK {
					w.WriteHeader(c.status)
				}
				_, _ = w.Write([]byte(c.resposta))
			}))
			defer srv.Close()
			p := ProvedorIA{
				ID:        "gateway-teste",
				Tipo:      "api",
				Protocolo: protoOpenAIChat,
				BaseURL:   srv.URL + "/v1",
				Modelo:    "modelo-x",
				Modelos:   []string{"modelo-x"},
				Chave:     "chave-api",
			}
			res := testarProvedorIA(context.Background(), p)
			if c.erroContem != "" {
				if res.Respondeu || !strings.Contains(res.Erro, c.erroContem) {
					t.Errorf("resultado = %+v, esperava erro com %q", res, c.erroContem)
				}
				return
			}
			if !res.Respondeu || res.Correto != c.correto || res.Erro != "" {
				t.Errorf("resultado = %+v", res)
			}
		})
	}
}

func TestTestarProvedorIAAPIIncompleta(t *testing.T) {
	res := testarProvedorIA(context.Background(), ProvedorIA{ID: "api-x", Tipo: "api", Protocolo: protoOpenAIChat})
	if res.Respondeu || res.Correto || !strings.Contains(res.Erro, "Base URL") {
		t.Errorf("API incompleta deveria falhar com erro claro: %+v", res)
	}
}

func TestTestarProvedorIACLI(t *testing.T) {
	t.Setenv("BATCAVE_AJUDANTE_TESTE_IA", "1")
	t.Setenv("BATCAVE_AJUDANTE_RESPOSTA", "O vilão é Thanos.")
	res := testarProvedorIA(context.Background(), cliAjudanteTesteIA())
	if !res.Respondeu || !res.Correto || res.Erro != "" || !strings.Contains(res.Resposta, "Thanos") {
		t.Errorf("CLI com resposta certa: %+v", res)
	}

	t.Setenv("BATCAVE_AJUDANTE_RESPOSTA", "Loki")
	res = testarProvedorIA(context.Background(), cliAjudanteTesteIA())
	if !res.Respondeu || res.Correto || res.Erro != "" {
		t.Errorf("CLI com resposta errada: %+v", res)
	}

	t.Setenv("BATCAVE_AJUDANTE_RESPOSTA", "Thanos")
	t.Setenv("BATCAVE_AJUDANTE_INCLUIR_CHAVE", "1")
	t.Setenv("MINHA_CHAVE", "nao-vaza")
	p := cliAjudanteTesteIA()
	p.ChaveEnv = "MINHA_CHAVE"
	p.Chave = "segredo-cli"
	res = testarProvedorIA(context.Background(), p)
	if !res.Correto || strings.Contains(res.Resposta, "segredo-cli") || !strings.Contains(res.Resposta, "***") {
		t.Errorf("chave deveria ser passada ao CLI e ocultada na resposta: %+v", res)
	}

	t.Setenv("BATCAVE_AJUDANTE_ERRO", "1")
	res = testarProvedorIA(context.Background(), cliAjudanteTesteIA())
	if res.Respondeu || res.Correto || !strings.Contains(res.Erro, "falha simulada") {
		t.Errorf("erro do CLI deveria aparecer no resultado: %+v", res)
	}
}

func TestTestarCLIIATimeout(t *testing.T) {
	t.Setenv("BATCAVE_AJUDANTE_TESTE_IA", "1")
	t.Setenv("BATCAVE_AJUDANTE_RESPOSTA", "Thanos")
	t.Setenv("BATCAVE_AJUDANTE_DORMIR_MS", "5000")
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	texto, err := testarCLIIA(ctx, cliAjudanteTesteIA())
	if err == nil || !strings.Contains(err.Error(), "tempo esgotado") {
		t.Errorf("esperava erro de tempo esgotado, veio %q (%q)", err, texto)
	}
}

func TestHandleTesteIAUsaChaveSalva(t *testing.T) {
	antigo := configIAOverride
	configIAOverride = filepath.Join(t.TempDir(), "ia.json")
	defer func() { configIAOverride = antigo }()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer segredo-salvo" {
			t.Errorf("chave salva não foi usada: %q", r.Header.Get("Authorization"))
		}
		corpo, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(corpo), perguntaTesteIA) {
			t.Errorf("pergunta de teste não foi enviada: %s", corpo)
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"Thanos"}}]}`))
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
		Modelo:    "modelo-x",
		Chave:     "segredo-salvo",
	}})
	if _, err := salvarIA(SalvarIAReq{Padrao: ini.Padrao, Provedores: reqs}); err != nil {
		t.Fatalf("salvarIA falhou: %v", err)
	}
	corpo := `{"id":"gateway-teste","tipo":"api","protocolo":"openai-completions","baseUrl":"` + srv.URL + `/v1","modelos":["modelo-x"],"modelo":"modelo-x"}`
	r := httptest.NewRequest(http.MethodPost, "/api/ia/teste", strings.NewReader(corpo))
	w := httptest.NewRecorder()
	handleTesteIA(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, corpo = %s", w.Code, w.Body.String())
	}
	var res ResultadoTesteIA
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if !res.Respondeu || !res.Correto || res.Resposta != "Thanos" {
		t.Errorf("resultado inesperado: %+v", res)
	}
}
