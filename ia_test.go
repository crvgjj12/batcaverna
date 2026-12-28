package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestDividirArgumentos(t *testing.T) {
	got, err := dividirArgumentos(`exec --full-auto -C "C:\pasta com espaço" -p '{prompt}'`)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"exec", "--full-auto", "-C", `C:\pasta com espaço`, "-p", "{prompt}"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, quero %q", got, want)
	}
	if _, err := dividirArgumentos(`-p "sem fechar`); err == nil {
		t.Error("esperava erro de aspas abertas")
	}
}

func TestMontarComandoIA(t *testing.T) {
	dir := t.TempDir()
	fake := filepath.Join(dir, "cli.exe")
	if err := os.WriteFile(fake, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	const (
		prompt   = "faça a tradução"
		trabalho = `C:\trabalho`
		skill    = `C:\skill`
		hqs      = `C:\hqs`
	)

	bin, args, err := montarComandoIA(ProvedorIA{Nome: "agy", Tipo: "agy", Comando: fake, Modelo: "gemini-3-pro"}, prompt, trabalho, skill, hqs)
	if err != nil || bin != fake {
		t.Fatalf("agy: %v %q", err, bin)
	}
	for _, q := range []string{"--dangerously-skip-permissions", trabalho, skill, hqs, "--model", "gemini-3-pro", "-p", prompt} {
		if !contem(args, q) {
			t.Errorf("agy args sem %q: %q", q, args)
		}
	}
	if args[len(args)-1] != prompt {
		t.Errorf("agy: prompt deveria ser o último arg: %q", args)
	}

	_, args, err = montarComandoIA(ProvedorIA{Nome: "claude", Tipo: "claude", Comando: fake}, prompt, trabalho, skill, hqs)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"--dangerously-skip-permissions", "--add-dir", trabalho, skill, hqs, "-p", prompt} {
		if !contem(args, q) {
			t.Errorf("claude args sem %q: %q", q, args)
		}
	}
	if contem(args, "--model") {
		t.Errorf("claude sem modelo não deveria passar --model: %q", args)
	}

	_, args, err = montarComandoIA(ProvedorIA{Nome: "codex", Tipo: "codex", Comando: fake, Modelo: "gpt-5"}, prompt, trabalho, skill, hqs)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(args, []string{"exec", "--dangerously-bypass-approvals-and-sandbox", "--skip-git-repo-check", "-m", "gpt-5", "-C", trabalho, prompt}) {
		t.Errorf("codex args = %q", args)
	}

	_, args, err = montarComandoIA(ProvedorIA{
		Nome: "meu", Tipo: "personalizado", Comando: fake,
		Argumentos: `run --dir "{trabalho}" --skill {skill} --out {hqs} --model {modelo} --prompt {prompt}`,
	}, prompt, trabalho, skill, hqs)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"run", "--dir", trabalho, "--skill", skill, "--out", hqs, "--prompt", prompt}
	if !reflect.DeepEqual(args, want) {
		t.Errorf("personalizado args = %q, quero %q", args, want)
	}

	// Sem {prompt} no template, o prompt é acrescentado no fim.
	_, args, err = montarComandoIA(ProvedorIA{Nome: "meu", Tipo: "personalizado", Comando: fake, Argumentos: "run --fast"}, prompt, trabalho, skill, hqs)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(args, []string{"run", "--fast", prompt}) {
		t.Errorf("personalizado sem placeholder = %q", args)
	}

	if _, _, err := montarComandoIA(ProvedorIA{Nome: "x", Tipo: "personalizado"}, prompt, trabalho, skill, hqs); err == nil {
		t.Error("esperava erro sem comando")
	}
	if _, _, err := montarComandoIA(ProvedorIA{Nome: "x", Tipo: "personalizado", Comando: filepath.Join(dir, "nao-existe")}, prompt, trabalho, skill, hqs); err == nil {
		t.Error("esperava erro para comando inexistente")
	}
}

func contem(xs []string, alvo string) bool {
	for _, x := range xs {
		if x == alvo {
			return true
		}
	}
	return false
}

func TestSalvarIAConfigPadrao(t *testing.T) {
	antigo := configIAOverride
	configIAOverride = filepath.Join(t.TempDir(), "ia.json")
	defer func() { configIAOverride = antigo }()
	ini := configIA()
	if len(ini.Provedores) != 3 {
		t.Fatalf("config inicial deveria ter 3 provedores, tem %d: %+v", len(ini.Provedores), ini)
	}
	provedores := make([]ProvedorReq, 0, len(ini.Provedores))
	for _, p := range ini.Provedores {
		req := ProvedorReq{ProvedorIA: p}
		if p.ID == "claude-code" {
			req.Modelo = "sonnet"
		}
		provedores = append(provedores, req)
	}
	salvo, err := salvarIA(SalvarIAReq{Padrao: ini.Padrao, Provedores: provedores})
	if err != nil {
		t.Fatalf("salvar config padrão com alteração falhou: %v", err)
	}
	if _, err := os.Stat(configIAOverride); err != nil {
		t.Fatalf("config não foi gravada: %v", err)
	}
	for _, p := range salvo.Provedores {
		if p.ID == "claude-code" && p.Modelo != "sonnet" {
			t.Errorf("modelo não salvo: %+v", p)
		}
	}
}

func TestSalvarIAPersisteChave(t *testing.T) {
	antigo := configIAOverride
	configIAOverride = filepath.Join(t.TempDir(), "sub", "ia.json")
	defer func() { configIAOverride = antigo }()

	ini := configIA()
	if len(ini.Provedores) != 3 || ini.Padrao != "google-ai-pro" {
		t.Fatalf("config inicial inesperada: %+v", ini)
	}

	salvo, err := salvarIA(SalvarIAReq{
		Padrao: "meu-cli",
		Provedores: []ProvedorReq{
			{ProvedorIA: ProvedorIA{ID: "claude-code", Nome: "Claude", Tipo: "claude", Chave: "sk-segredo"}},
			{ProvedorIA: ProvedorIA{ID: "meu-cli", Nome: "Meu CLI", Tipo: "personalizado", Comando: "meucli.exe", Argumentos: `run "{prompt}"`, ChaveEnv: "MINHA_CHAVE", Chave: "abc"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if salvo.Padrao != "meu-cli" {
		t.Errorf("padrão = %q", salvo.Padrao)
	}

	// Chave vazia mantém a chave antiga; GET nunca devolve a chave.
	salvo, err = salvarIA(SalvarIAReq{
		Padrao: "claude-code",
		Provedores: []ProvedorReq{
			{ProvedorIA: ProvedorIA{ID: "claude-code", Nome: "Claude", Tipo: "claude"}},
			{ProvedorIA: ProvedorIA{ID: "meu-cli", Nome: "Meu CLI", Tipo: "personalizado", Comando: "meucli.exe", Argumentos: ""}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if salvo.Provedores[0].Chave != "sk-segredo" || salvo.Provedores[1].Chave != "abc" {
		t.Errorf("chaves não preservadas: %+v", salvo.Provedores)
	}
	v := iaView(salvo)
	for _, p := range v.Provedores {
		if p.Chave != "" {
			t.Errorf("view vazou a chave de %s", p.ID)
		}
	}
	if !v.Provedores[0].ChaveDefinida || !v.Provedores[1].ChaveDefinida {
		t.Errorf("chaveDefinida errado: %+v", v.Provedores)
	}

	// Remover chave limpa de verdade.
	salvo, err = salvarIA(SalvarIAReq{
		Provedores: []ProvedorReq{
			{ProvedorIA: ProvedorIA{ID: "claude-code", Nome: "Claude", Tipo: "claude"}, RemoverChave: true},
			{ProvedorIA: ProvedorIA{ID: "meu-cli", Nome: "Meu CLI", Tipo: "personalizado", Comando: "meucli.exe"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if salvo.Provedores[0].Chave != "" {
		t.Errorf("chave deveria ter sido removida: %+v", salvo.Provedores[0])
	}
	if salvo.Padrao != "claude-code" {
		t.Errorf("padrão deveria cair no primeiro provedor: %q", salvo.Padrao)
	}

	// Padrão inexistente cai no primeiro; tipo inválido e personalizado sem comando falham.
	if _, err := salvarIA(SalvarIAReq{Padrao: "sumiu", Provedores: []ProvedorReq{{ProvedorIA: ProvedorIA{ID: "a", Tipo: "claude"}}}}); err != nil {
		t.Fatal(err)
	}
	if cfg := configIA(); cfg.Padrao != "a" {
		t.Errorf("padrão deveria ser 'a': %q", cfg.Padrao)
	}
	if _, err := salvarIA(SalvarIAReq{Provedores: []ProvedorReq{{ProvedorIA: ProvedorIA{ID: "a", Tipo: "magia"}}}}); err == nil {
		t.Error("esperava erro para tipo inválido")
	}
	if _, err := salvarIA(SalvarIAReq{Provedores: []ProvedorReq{{ProvedorIA: ProvedorIA{ID: "a", Tipo: "personalizado"}}}}); err == nil || !strings.Contains(err.Error(), "comando") {
		t.Errorf("esperava erro de comando ausente, veio %v", err)
	}
	if p, err := resolverProvedor("a"); err != nil || p.ID != "a" {
		t.Errorf("resolverProvedor falhou: %v %+v", err, p)
	}
}
