package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"unicode"
)

// ProvedorIA é um CLI de agente (com login ou chave de API) que executa a skill
// hq-traducao-ptbr. A tradução precisa de ferramentas (ler/editar arquivos e
// rodar Python), então APIs de chat cruas não servem: usamos CLIs de agente.
type ProvedorIA struct {
	ID         string   `json:"id"`
	Nome       string   `json:"nome"`
	Tipo       string   `json:"tipo"` // agy | claude | codex | personalizado | api
	Modelo     string   `json:"modelo,omitempty"`
	Comando    string   `json:"comando,omitempty"`
	Argumentos string   `json:"argumentos,omitempty"` // só personalizado
	ChaveEnv   string   `json:"chaveEnv,omitempty"`
	Chave      string   `json:"chave,omitempty"`
	Protocolo  string   `json:"protocolo,omitempty"` // só api
	BaseURL    string   `json:"baseUrl,omitempty"`   // só api
	Modelos    []string `json:"modelos,omitempty"`   // só api
}

type ProvedorView struct {
	ProvedorIA
	ChaveDefinida bool      `json:"chaveDefinida"`
	Disponivel    bool      `json:"disponivel"`
	Login         LoginInfo `json:"login"`
}

type ConfigIA struct {
	Padrao     string       `json:"padrao"`
	Provedores []ProvedorIA `json:"provedores"`
}

type IAView struct {
	Padrao     string         `json:"padrao"`
	Provedores []ProvedorView `json:"provedores"`
}

type ProvedorReq struct {
	ProvedorIA
	RemoverChave bool `json:"removerChave,omitempty"`
}

type SalvarIAReq struct {
	Padrao     string        `json:"padrao"`
	Provedores []ProvedorReq `json:"provedores"`
}

var (
	iaMu             sync.Mutex
	tiposProvedor    = map[string]bool{"agy": true, "claude": true, "codex": true, "personalizado": true, "api": true}
	configIAOverride string // testes
)

func configIAPath() string {
	if configIAOverride != "" {
		return configIAOverride
	}
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir = filepath.Join(os.Getenv("APPDATA"), "batcave")
		return filepath.Join(dir, "ia.json")
	}
	return filepath.Join(dir, "batcave", "ia.json")
}

func configIADefault() ConfigIA {
	return ConfigIA{
		Padrao: "google-ai-pro",
		Provedores: []ProvedorIA{
			{ID: "google-ai-pro", Nome: "Google AI Pro (agy)", Tipo: "agy"},
			{ID: "claude-code", Nome: "Claude Code (login Pro/Max)", Tipo: "claude"},
			{ID: "codex-cli", Nome: "OpenAI Codex CLI", Tipo: "codex", ChaveEnv: "OPENAI_API_KEY"},
		},
	}
}

func carregarIALocked() ConfigIA {
	b, err := os.ReadFile(configIAPath())
	if err != nil {
		return configIADefault()
	}
	var cfg ConfigIA
	if err := json.Unmarshal(b, &cfg); err != nil || len(cfg.Provedores) == 0 {
		return configIADefault()
	}
	return cfg
}

func configIA() ConfigIA {
	iaMu.Lock()
	defer iaMu.Unlock()
	return carregarIALocked()
}

func salvarIA(req SalvarIAReq) (ConfigIA, error) {
	iaMu.Lock()
	defer iaMu.Unlock()
	antigos := map[string]ProvedorIA{}
	for _, p := range carregarIALocked().Provedores {
		antigos[p.ID] = p
	}
	var novo ConfigIA
	novo.Padrao = strings.TrimSpace(req.Padrao)
	vistos := map[string]bool{}
	for _, p := range req.Provedores {
		p.ID = strings.TrimSpace(p.ID)
		p.Nome = strings.TrimSpace(p.Nome)
		p.Tipo = strings.TrimSpace(p.Tipo)
		p.Modelo = strings.TrimSpace(p.Modelo)
		p.Comando = strings.TrimSpace(p.Comando)
		p.Argumentos = strings.TrimSpace(p.Argumentos)
		p.ChaveEnv = strings.TrimSpace(p.ChaveEnv)
		p.Chave = strings.TrimSpace(p.Chave)
		if p.ID == "" || vistos[p.ID] {
			return ConfigIA{}, errors.New("provedor sem id ou com id repetido")
		}
		vistos[p.ID] = true
		if !tiposProvedor[p.Tipo] {
			return ConfigIA{}, fmt.Errorf("tipo de provedor inválido: %q", p.Tipo)
		}
		if p.Nome == "" {
			p.Nome = p.ID
		}
		if p.Chave == "" && !p.RemoverChave {
			if a, ok := antigos[p.ID]; ok {
				p.Chave = a.Chave
			}
		}
		switch p.Tipo {
		case "personalizado":
			if p.Comando == "" {
				return ConfigIA{}, fmt.Errorf("%s: informe o comando do CLI", p.Nome)
			}
			if _, err := dividirArgumentos(p.Argumentos); err != nil {
				return ConfigIA{}, fmt.Errorf("%s: %v", p.Nome, err)
			}
		case "api":
			if err := normalizarProvedorAPI(&p.ProvedorIA); err != nil {
				return ConfigIA{}, err
			}
		default:
			p.Protocolo, p.BaseURL, p.Modelos = "", "", nil
		}
		novo.Provedores = append(novo.Provedores, p.ProvedorIA)
	}
	if len(novo.Provedores) == 0 || len(novo.Provedores) > 12 {
		return ConfigIA{}, errors.New("mantenha entre 1 e 12 provedores")
	}
	if !vistos[novo.Padrao] {
		novo.Padrao = novo.Provedores[0].ID
	}
	if err := os.MkdirAll(filepath.Dir(configIAPath()), 0o700); err != nil {
		return ConfigIA{}, err
	}
	b, err := json.MarshalIndent(novo, "", "  ")
	if err != nil {
		return ConfigIA{}, err
	}
	if err := os.WriteFile(configIAPath(), b, 0o600); err != nil {
		return ConfigIA{}, err
	}
	return novo, nil
}

func comandoDoProvedor(p ProvedorIA) (string, error) {
	if c := strings.TrimSpace(p.Comando); c != "" {
		if fileExists(c) {
			return c, nil
		}
		if path, err := exec.LookPath(c); err == nil {
			return path, nil
		}
		return "", fmt.Errorf("comando não encontrado: %s", c)
	}
	switch p.Tipo {
	case "agy":
		if path := agyPath(); path != "" {
			return path, nil
		}
		return "", errors.New("agy não encontrado (instale/autentique o Google AI Pro)")
	case "claude":
		if path, err := exec.LookPath("claude"); err == nil {
			return path, nil
		}
		return "", errors.New("claude não encontrado (instale o Claude Code)")
	case "codex":
		if path, err := exec.LookPath("codex"); err == nil {
			return path, nil
		}
		return "", errors.New("codex não encontrado (instale o Codex CLI)")
	case "api":
		return "", errors.New("API personalizada não usa CLI; configure protocolo, Base URL, chave e modelos")
	default:
		return "", errors.New("informe o comando do CLI")
	}
}

func provedorDisponivel(p ProvedorIA) bool {
	if p.Tipo == "api" {
		return validarProvedorAPI(p) == nil
	}
	_, err := comandoDoProvedor(p)
	return err == nil
}

func resolverProvedor(id string) (ProvedorIA, error) {
	cfg := configIA()
	id = strings.TrimSpace(id)
	if id == "" {
		id = cfg.Padrao
	}
	for _, p := range cfg.Provedores {
		if p.ID == id {
			return p, nil
		}
	}
	return ProvedorIA{}, fmt.Errorf("provedor de IA não encontrado: %q", id)
}

func iaView(cfg ConfigIA) IAView {
	v := IAView{Padrao: cfg.Padrao, Provedores: make([]ProvedorView, len(cfg.Provedores))}
	// Status de login roda subprocessos (claude/codex/agy); em paralelo o GET fica rápido.
	var wg sync.WaitGroup
	for i, p := range cfg.Provedores {
		wg.Add(1)
		go func(i int, p ProvedorIA) {
			defer wg.Done()
			pv := ProvedorView{ProvedorIA: p, ChaveDefinida: p.Chave != "", Disponivel: provedorDisponivel(p)}
			pv.Chave = ""
			pv.Login = statusLogin(p)
			v.Provedores[i] = pv
		}(i, p)
	}
	wg.Wait()
	return v
}

// dividirArgumentos quebra uma linha de argumentos respeitando aspas simples/duplas.
func dividirArgumentos(s string) ([]string, error) {
	var out []string
	var cur strings.Builder
	var quote rune
	tem := false
	for _, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote = r
			tem = true
		case unicode.IsSpace(r):
			if tem {
				out = append(out, cur.String())
				cur.Reset()
				tem = false
			}
		default:
			cur.WriteRune(r)
			tem = true
		}
	}
	if quote != 0 {
		return nil, errors.New("aspas sem fechar nos argumentos")
	}
	if tem {
		out = append(out, cur.String())
	}
	return out, nil
}

// montarComandoIA monta o comando do CLI escolhido. Placeholders disponíveis no
// CLI personalizado: {prompt} {trabalho} {skill} {hqs} {modelo}.
func montarComandoIA(p ProvedorIA, prompt, trabalho, skill, hqs string) (string, []string, error) {
	bin, err := comandoDoProvedor(p)
	if err != nil {
		return "", nil, err
	}
	modelo := strings.TrimSpace(p.Modelo)
	switch p.Tipo {
	case "agy":
		args := []string{"--dangerously-skip-permissions", "--add-dir", trabalho, "--add-dir", skill, "--add-dir", hqs}
		if modelo != "" {
			args = append(args, "--model", modelo)
		}
		return bin, append(args, "-p", prompt), nil
	case "claude":
		args := []string{"--dangerously-skip-permissions", "--add-dir", trabalho, skill, hqs}
		if modelo != "" {
			args = append(args, "--model", modelo)
		}
		return bin, append(args, "-p", prompt), nil
	case "codex":
		args := []string{"exec", "--dangerously-bypass-approvals-and-sandbox", "--skip-git-repo-check"}
		if modelo != "" {
			args = append(args, "-m", modelo)
		}
		return bin, append(args, "-C", trabalho, prompt), nil
	case "personalizado":
		tpl, err := dividirArgumentos(p.Argumentos)
		if err != nil {
			return "", nil, err
		}
		var args []string
		temPrompt := false
		rep := func(s string) string {
			s = strings.ReplaceAll(s, "{trabalho}", trabalho)
			s = strings.ReplaceAll(s, "{skill}", skill)
			s = strings.ReplaceAll(s, "{hqs}", hqs)
			s = strings.ReplaceAll(s, "{modelo}", modelo)
			return s
		}
		for _, a := range tpl {
			if modelo == "" {
				if a == "{modelo}" {
					if n := len(args); n > 0 && (args[n-1] == "--model" || args[n-1] == "-m") {
						args = args[:n-1]
					}
					continue
				}
				if a == "--model={modelo}" || a == "-m={modelo}" {
					continue
				}
			}
			if strings.Contains(a, "{prompt}") {
				temPrompt = true
				a = strings.ReplaceAll(a, "{prompt}", prompt)
			}
			args = append(args, rep(a))
		}
		if !temPrompt {
			args = append(args, prompt)
		}
		return bin, args, nil
	}
	return "", nil, fmt.Errorf("tipo de provedor desconhecido: %s", p.Tipo)
}
