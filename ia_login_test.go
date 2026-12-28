package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestInterpretarStatusClaude(t *testing.T) {
	info, ok := interpretarStatusClaude(`{"loggedIn":true,"authMethod":"oauth_token"}`)
	if !ok || !info.Conectado {
		t.Errorf("login true deveria conectar: %+v %v", info, ok)
	}
	info, ok = interpretarStatusClaude(`{"loggedIn":false,"authMethod":"none"}`)
	if !ok || info.Conectado {
		t.Errorf("login false deveria desconectar: %+v %v", info, ok)
	}
	if _, ok := interpretarStatusClaude("texto qualquer"); ok {
		t.Error("saída não-JSON não deveria ser interpretada")
	}
}

func TestCredencialClaude(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	futuro := time.Now().Add(time.Hour).UnixMilli()
	if credencialClaude() {
		t.Error("sem arquivo não deveria conectar")
	}
	os.WriteFile(filepath.Join(dir, ".credentials.json"), []byte(`{"claudeAiOauth":{"accessToken":"tok","expiresAt":`+itoa(futuro)+`}}`), 0o600)
	if !credencialClaude() {
		t.Error("token futuro deveria conectar")
	}
	passado := time.Now().Add(-time.Hour).UnixMilli()
	os.WriteFile(filepath.Join(dir, ".credentials.json"), []byte(`{"claudeAiOauth":{"accessToken":"tok","expiresAt":`+itoa(passado)+`}}`), 0o600)
	if credencialClaude() {
		t.Error("token expirado não deveria conectar")
	}
	os.WriteFile(filepath.Join(dir, ".credentials.json"), []byte(`{"claudeAiOauth":{"accessToken":"tok"}}`), 0o600)
	if !credencialClaude() {
		t.Error("token sem expiração deveria conectar")
	}
}

func itoa(n int64) string {
	return strconv.FormatInt(n, 10)
}

func TestInterpretarCredencialCodex(t *testing.T) {
	casos := []struct {
		json string
		want bool
	}{
		{`{"tokens":{"access_token":"abc","id_token":"xyz"}}`, true},
		{`{"OPENAI_API_KEY":"sk-1"}`, true},
		{`{"tokens":{}}`, false},
		{`{"tokens":null}`, false},
		{`{}`, false},
		{`não é json`, false},
	}
	for _, c := range casos {
		if got := interpretarCredencialCodex([]byte(c.json)); got != c.want {
			t.Errorf("%s => %v, quero %v", c.json, got, c.want)
		}
	}
}

func TestComandoLogin(t *testing.T) {
	dir := t.TempDir()
	fake := filepath.Join(dir, "cli.exe")
	if err := os.WriteFile(fake, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	casos := map[string]string{
		"claude": "auth",
		"codex":  "login",
		"agy":    "login",
	}
	for tipo, primeiroArg := range casos {
		bin, args, rotulo, err := comandoLogin(ProvedorIA{Tipo: tipo, Comando: fake})
		if err != nil {
			t.Fatalf("%s: %v", tipo, err)
		}
		if bin != fake || len(args) == 0 || args[0] != primeiroArg || rotulo == "" {
			t.Errorf("%s: bin=%q args=%q rotulo=%q", tipo, bin, args, rotulo)
		}
	}
	if _, _, _, err := comandoLogin(ProvedorIA{Tipo: "personalizado", Comando: fake}); err == nil {
		t.Error("personalizado não deveria ter login de plano")
	}
	if _, _, _, err := comandoLogin(ProvedorIA{Tipo: "claude", Comando: filepath.Join(dir, "nao-existe.exe")}); err == nil {
		t.Error("esperava erro sem CLI")
	}
}

func TestStatusLoginComChaveSalva(t *testing.T) {
	info := statusLogin(ProvedorIA{Tipo: "claude", Chave: "sk-teste"})
	if !info.Conectado {
		t.Errorf("chave salva deveria conectar: %+v", info)
	}
	if !strings.Contains(info.Texto, "Chave") {
		t.Errorf("texto deveria citar a chave: %q", info.Texto)
	}
}
