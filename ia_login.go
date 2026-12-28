package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// LoginInfo resume, sem expor tokens, se o provedor tem login/chave utilizável.
type LoginInfo struct {
	Conectado bool   `json:"conectado"`
	Texto     string `json:"texto"`
}

func rodarStatus(bin string, args ...string) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err == nil
}

func statusLogin(p ProvedorIA) LoginInfo {
	if p.Tipo == "api" {
		if err := validarProvedorAPI(p); err != nil {
			return LoginInfo{Conectado: false, Texto: "API incompleta: " + err.Error() + "."}
		}
		return LoginInfo{Conectado: true, Texto: fmt.Sprintf("Pronta: %s em %s (modelo %s).", protocolosAPI[p.Protocolo], p.BaseURL, p.Modelo)}
	}
	if p.Chave != "" {
		return LoginInfo{Conectado: true, Texto: "Chave de API salva neste computador (cobrança por uso)."}
	}
	if p.ChaveEnv != "" && strings.TrimSpace(os.Getenv(p.ChaveEnv)) != "" {
		return LoginInfo{Conectado: true, Texto: "Chave de API na variável " + p.ChaveEnv + " (cobrança por uso)."}
	}
	switch p.Tipo {
	case "claude":
		return statusClaude(p)
	case "codex":
		return statusCodex(p)
	case "agy":
		return statusAgy(p)
	default:
		return LoginInfo{Conectado: false, Texto: "O login depende do CLI personalizado informado."}
	}
}

func statusClaude(p ProvedorIA) LoginInfo {
	bin, err := comandoDoProvedor(p)
	if err != nil {
		return LoginInfo{Conectado: false, Texto: "CLI claude não encontrado no PATH."}
	}
	// O token de assinatura e a chave de API do ambiente não aparecem no auth status.
	if strings.TrimSpace(os.Getenv("CLAUDE_CODE_OAUTH_TOKEN")) != "" {
		return LoginInfo{Conectado: true, Texto: "Token de assinatura no ambiente (CLAUDE_CODE_OAUTH_TOKEN)."}
	}
	if strings.TrimSpace(os.Getenv("ANTHROPIC_API_KEY")) != "" {
		return LoginInfo{Conectado: true, Texto: "Chave de API no ambiente (ANTHROPIC_API_KEY) — cobrança por uso."}
	}
	if out, ok := rodarStatus(bin, "auth", "status", "--json"); ok {
		if info, valido := interpretarStatusClaude(out); valido {
			return info
		}
	}
	if credencialClaude() {
		return LoginInfo{Conectado: true, Texto: "Login do Claude Code detectado no arquivo de credenciais."}
	}
	return LoginInfo{Conectado: false, Texto: "Sem login do Claude Code. Clique em \"Entrar com Claude\"."}
}

func interpretarStatusClaude(out string) (LoginInfo, bool) {
	var v struct {
		LoggedIn   bool   `json:"loggedIn"`
		AuthMethod string `json:"authMethod"`
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		return LoginInfo{}, false
	}
	if v.LoggedIn {
		return LoginInfo{Conectado: true, Texto: "Conectado pelo login do Claude Code (assinatura Pro/Max)."}, true
	}
	return LoginInfo{Conectado: false, Texto: "Sem login do Claude Code. Clique em \"Entrar com Claude\"."}, true
}

func credencialClaude() bool {
	dir := strings.TrimSpace(os.Getenv("CLAUDE_CONFIG_DIR"))
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return false
		}
		dir = filepath.Join(home, ".claude")
	}
	b, err := os.ReadFile(filepath.Join(dir, ".credentials.json"))
	if err != nil {
		return false
	}
	var v struct {
		OAuth struct {
			AccessToken string `json:"accessToken"`
			ExpiresAt   int64  `json:"expiresAt"`
		} `json:"claudeAiOauth"`
	}
	if json.Unmarshal(b, &v) != nil || v.OAuth.AccessToken == "" {
		return false
	}
	if v.OAuth.ExpiresAt > 0 && v.OAuth.ExpiresAt < time.Now().UnixMilli() {
		return false
	}
	return true
}

func statusCodex(p ProvedorIA) LoginInfo {
	bin, err := comandoDoProvedor(p)
	if err != nil {
		return LoginInfo{Conectado: false, Texto: "CLI codex não encontrado no PATH."}
	}
	if strings.TrimSpace(os.Getenv("OPENAI_API_KEY")) != "" {
		return LoginInfo{Conectado: true, Texto: "Chave de API no ambiente (OPENAI_API_KEY) — cobrança por uso."}
	}
	if _, ok := rodarStatus(bin, "login", "status"); ok {
		return LoginInfo{Conectado: true, Texto: "Conectado pelo login do Codex CLI (ChatGPT Plus/Pro)."}
	}
	if credencialCodex() {
		return LoginInfo{Conectado: true, Texto: "Login do Codex detectado no arquivo de credenciais."}
	}
	return LoginInfo{Conectado: false, Texto: "Sem login do Codex CLI. Clique em \"Entrar com OpenAI\"."}
}

func caminhoAuthCodex() string {
	if d := strings.TrimSpace(os.Getenv("CODEX_HOME")); d != "" {
		return filepath.Join(d, "auth.json")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".codex", "auth.json")
}

func credencialCodex() bool {
	p := caminhoAuthCodex()
	if p == "" {
		return false
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return false
	}
	return interpretarCredencialCodex(b)
}

func interpretarCredencialCodex(b []byte) bool {
	var v struct {
		OpenAIAPIKey string `json:"OPENAI_API_KEY"`
		Tokens       *struct {
			AccessToken string `json:"access_token"`
			IDToken     string `json:"id_token"`
		} `json:"tokens"`
	}
	if json.Unmarshal(b, &v) != nil {
		return false
	}
	if strings.TrimSpace(v.OpenAIAPIKey) != "" {
		return true
	}
	return v.Tokens != nil && (strings.TrimSpace(v.Tokens.AccessToken) != "" || strings.TrimSpace(v.Tokens.IDToken) != "")
}

func statusAgy(p ProvedorIA) LoginInfo {
	bin, err := comandoDoProvedor(p)
	if err != nil {
		return LoginInfo{Conectado: false, Texto: "CLI agy não encontrado (instale o agy em %LOCALAPPDATA%\\agy\\bin ou no PATH)."}
	}
	if strings.TrimSpace(os.Getenv("GEMINI_API_KEY")) != "" || strings.TrimSpace(os.Getenv("GOOGLE_API_KEY")) != "" {
		return LoginInfo{Conectado: true, Texto: "Chave de API no ambiente (GEMINI_API_KEY/GOOGLE_API_KEY) — cobrança por uso."}
	}
	if _, ok := rodarStatus(bin, "login", "--status"); ok {
		return LoginInfo{Conectado: true, Texto: "Conectado pelo login do agy (Google AI Pro)."}
	}
	return LoginInfo{Conectado: false, Texto: "Sem login do agy. Clique em \"Entrar com Google\"."}
}

// comandoLogin devolve o comando oficial de login de cada CLI (o próprio CLI
// guarda e renova o token; o Batcaverna só dispara e lê o status).
func comandoLogin(p ProvedorIA) (bin string, args []string, rotulo string, err error) {
	switch p.Tipo {
	case "claude":
		args, rotulo = []string{"auth", "login"}, "Entrar com Claude"
	case "codex":
		args, rotulo = []string{"login"}, "Entrar com OpenAI"
	case "agy":
		args, rotulo = []string{"login"}, "Entrar com Google"
	default:
		return "", nil, "", errors.New("login pelo plano só existe para agy, Claude e Codex; para CLI personalizado ou API use uma chave de API")
	}
	bin, err = comandoDoProvedor(p)
	if err != nil {
		return "", nil, "", err
	}
	return bin, args, rotulo, nil
}

func escreverScriptLogin(rotulo, bin string, args []string) (string, error) {
	dir := filepath.Join(filepath.Dir(configIAPath()), "login")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	script := filepath.Join(dir, fmt.Sprintf("login-%d-%d.cmd", time.Now().UnixNano(), os.Getpid()))
	linha := `"` + bin + `" ` + strings.Join(args, " ")
	conteudo := "@echo off\r\n" +
		"chcp 65001 >nul\r\n" +
		"title Batcaverna - " + rotulo + "\r\n" +
		linha + "\r\n" +
		"echo.\r\n" +
		"echo Conclua o login no navegador. Quando esta janela mostrar sucesso, feche-a e volte ao Batcaverna.\r\n" +
		"pause\r\n"
	if err := os.WriteFile(script, []byte(conteudo), 0o600); err != nil {
		return "", err
	}
	return script, nil
}

// iniciarLoginIA abre uma janela de terminal com o login oficial do CLI. O
// navegador é aberto pelo próprio CLI (fluxo OAuth PKCE com callback local).
func iniciarLoginIA(p ProvedorIA) (string, error) {
	bin, args, rotulo, err := comandoLogin(p)
	if err != nil {
		return "", err
	}
	if runtime.GOOS != "windows" {
		return "", fmt.Errorf("abra um terminal e rode: %s %s", bin, strings.Join(args, " "))
	}
	script, err := escreverScriptLogin(rotulo, bin, args)
	if err != nil {
		return "", err
	}
	cmd := exec.Command("cmd", "/C", "start", "", script)
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("não consegui abrir a janela de login: %v", err)
	}
	go cmd.Wait() // libera o processo do cmd; a janela do terminal segue por conta própria
	return rotulo + ": janela de login aberta. Conclua no navegador — o status é verificado automaticamente.", nil
}
