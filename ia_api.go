package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	protoOpenAIChat  = "openai-completions"
	protoOpenAIResp  = "openai-responses"
	protoAnthropic   = "anthropic-messages"
	protoGeminiAPI   = "google-generative-ai"
	anthropicVersion = "2023-06-01"
)

var (
	// Mesmos identificadores e nomes de exibição da "Custom model API" do DeepSeek Harness.
	protocolosAPI = map[string]string{
		protoOpenAIChat: "OpenAI Chat Completions",
		protoOpenAIResp: "OpenAI Responses",
		protoAnthropic:  "Anthropic Messages",
		protoGeminiAPI:  "Gemini API",
	}
	idProvedorAPIRe = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	httpClientIA    = &http.Client{Timeout: 6 * time.Minute}
)

type imagemAPI struct {
	Mime string
	Data string // base64
}

func validarBaseURLAPI(s string) error {
	if strings.ContainsAny(s, " \t\r\n") {
		return errors.New("informe uma Base URL HTTP ou HTTPS válida")
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("informe uma Base URL HTTP ou HTTPS válida")
	}
	return nil
}

func normalizarProvedorAPI(p *ProvedorIA) error {
	rotulo := p.Nome
	if rotulo == "" {
		rotulo = p.ID
	}
	if !idProvedorAPIRe.MatchString(p.ID) {
		return fmt.Errorf("%s: o Provider ID deve começar com letra minúscula e usar só letras minúsculas, números e hífens", rotulo)
	}
	if protocolosAPI[p.Protocolo] == "" {
		return fmt.Errorf("%s: escolha um protocolo de API válido", rotulo)
	}
	p.BaseURL = strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
	if err := validarBaseURLAPI(p.BaseURL); err != nil {
		return fmt.Errorf("%s: %v", rotulo, err)
	}
	vistos := map[string]bool{}
	var modelos []string
	for _, m := range p.Modelos {
		m = strings.TrimSpace(m)
		if m == "" || vistos[m] {
			continue
		}
		vistos[m] = true
		modelos = append(modelos, m)
	}
	if len(modelos) == 0 {
		return fmt.Errorf("%s: uma API personalizada precisa de ao menos um modelo", rotulo)
	}
	p.Modelos = modelos
	p.Modelo = strings.TrimSpace(p.Modelo)
	if p.Modelo == "" {
		p.Modelo = modelos[0]
	}
	if !vistos[p.Modelo] {
		return fmt.Errorf("%s: o modelo escolhido não está na lista de modelos", rotulo)
	}
	if p.Protocolo == protoGeminiAPI && p.Chave == "" {
		return fmt.Errorf("%s: informe a chave de API para o Gemini API", rotulo)
	}
	p.Comando, p.Argumentos, p.ChaveEnv = "", "", ""
	return nil
}

func validarProvedorAPI(p ProvedorIA) error {
	copia := p
	return normalizarProvedorAPI(&copia)
}

func requisitarIA(ctx context.Context, cliente *http.Client, metodo, endpoint string, cabecalhos map[string]string, corpo any) ([]byte, error) {
	var leitor io.Reader
	if corpo != nil {
		b, err := json.Marshal(corpo)
		if err != nil {
			return nil, err
		}
		leitor = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, metodo, endpoint, leitor)
	if err != nil {
		return nil, err
	}
	if corpo != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	for k, v := range cabecalhos {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	resp, err := cliente.Do(req)
	if err != nil {
		return nil, fmt.Errorf("falha ao conectar em %s: %v", endpoint, err)
	}
	defer resp.Body.Close()
	corpoResp, err := io.ReadAll(io.LimitReader(resp.Body, 12<<20))
	if err != nil {
		return nil, fmt.Errorf("falha ao ler resposta de %s: %v", endpoint, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, erroHTTPAPI(resp.StatusCode, corpoResp)
	}
	return corpoResp, nil
}

func erroHTTPAPI(status int, corpo []byte) error {
	var e struct {
		Error   any    `json:"error"`
		Erro    string `json:"erro"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(corpo, &e)
	msg := ""
	switch v := e.Error.(type) {
	case string:
		msg = v
	case map[string]any:
		if m, ok := v["message"].(string); ok {
			msg = m
		} else {
			msg = fmt.Sprintf("%v", v)
		}
	}
	if msg == "" {
		msg = e.Erro
	}
	if msg == "" {
		msg = e.Message
	}
	if msg == "" {
		msg = strings.TrimSpace(string(corpo))
	}
	msg = strings.Join(strings.Fields(msg), " ")
	if len(msg) > 320 {
		msg = msg[:320] + "..."
	}
	if msg == "" {
		return fmt.Errorf("a API respondeu HTTP %d", status)
	}
	return fmt.Errorf("API HTTP %d: %s", status, msg)
}

func cabecalhosAPI(protocolo, chave string) map[string]string {
	h := map[string]string{}
	switch protocolo {
	case protoOpenAIChat, protoOpenAIResp:
		if chave != "" {
			h["Authorization"] = "Bearer " + chave
		}
	case protoAnthropic:
		if chave != "" {
			h["x-api-key"] = chave
		}
		h["anthropic-version"] = anthropicVersion
	case protoGeminiAPI:
		if chave != "" {
			h["x-goog-api-key"] = chave
		}
	}
	return h
}

func baseAnthropicComV1(s string) string {
	b := strings.TrimRight(s, "/")
	if strings.HasSuffix(b, "/v1") {
		return b
	}
	return b + "/v1"
}

func endpointGeracaoAPI(p ProvedorIA) string {
	b := strings.TrimRight(p.BaseURL, "/")
	switch p.Protocolo {
	case protoOpenAIChat:
		return b + "/chat/completions"
	case protoOpenAIResp:
		return b + "/responses"
	case protoAnthropic:
		return baseAnthropicComV1(b) + "/messages"
	case protoGeminiAPI:
		return b + "/models/" + url.PathEscape(strings.TrimPrefix(p.Modelo, "models/")) + ":generateContent"
	}
	return b
}

func endpointModelosAPI(p ProvedorIA) string {
	b := strings.TrimRight(p.BaseURL, "/")
	switch p.Protocolo {
	case protoOpenAIChat, protoOpenAIResp:
		return b + "/models"
	case protoAnthropic:
		return baseAnthropicComV1(b) + "/models"
	case protoGeminiAPI:
		return b + "/models"
	}
	return b
}

func gerarTextoAPI(ctx context.Context, p ProvedorIA, prompt string, imagens []imagemAPI) (string, error) {
	var corpo any
	switch p.Protocolo {
	case protoOpenAIChat:
		partes := []any{map[string]any{"type": "text", "text": prompt}}
		for _, im := range imagens {
			partes = append(partes, map[string]any{
				"type":      "image_url",
				"image_url": map[string]any{"url": "data:" + im.Mime + ";base64," + im.Data},
			})
		}
		corpo = map[string]any{
			"model":    p.Modelo,
			"messages": []any{map[string]any{"role": "user", "content": partes}},
		}
	case protoOpenAIResp:
		partes := []any{map[string]any{"type": "input_text", "text": prompt}}
		for _, im := range imagens {
			partes = append(partes, map[string]any{
				"type":      "input_image",
				"image_url": "data:" + im.Mime + ";base64," + im.Data,
			})
		}
		corpo = map[string]any{
			"model": p.Modelo,
			"input": []any{map[string]any{"role": "user", "content": partes}},
		}
	case protoAnthropic:
		partes := make([]any, 0, len(imagens)+1)
		for _, im := range imagens {
			partes = append(partes, map[string]any{
				"type":   "image",
				"source": map[string]any{"type": "base64", "media_type": im.Mime, "data": im.Data},
			})
		}
		partes = append(partes, map[string]any{"type": "text", "text": prompt})
		corpo = map[string]any{
			"model":      p.Modelo,
			"max_tokens": 8192,
			"messages":   []any{map[string]any{"role": "user", "content": partes}},
		}
	case protoGeminiAPI:
		partes := []any{map[string]any{"text": prompt}}
		for _, im := range imagens {
			partes = append(partes, map[string]any{
				"inline_data": map[string]any{"mime_type": im.Mime, "data": im.Data},
			})
		}
		corpo = map[string]any{
			"contents": []any{map[string]any{"role": "user", "parts": partes}},
		}
	default:
		return "", fmt.Errorf("protocolo de API desconhecido: %s", p.Protocolo)
	}
	raw, err := requisitarIA(ctx, httpClientIA, http.MethodPost, endpointGeracaoAPI(p), cabecalhosAPI(p.Protocolo, p.Chave), corpo)
	if err != nil {
		return "", err
	}
	texto, err := extrairTextoAPI(p.Protocolo, raw)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(texto) == "" {
		return "", errors.New("a API retornou resposta vazia")
	}
	return texto, nil
}

func extrairTextoAPI(protocolo string, raw []byte) (string, error) {
	switch protocolo {
	case protoOpenAIChat:
		var r struct {
			Choices []struct {
				Message struct {
					Content json.RawMessage `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		}
		if err := json.Unmarshal(raw, &r); err != nil {
			return "", fmt.Errorf("resposta inválida da API: %v", err)
		}
		if len(r.Choices) == 0 {
			return "", errors.New("a API respondeu sem escolhas")
		}
		var texto string
		if err := json.Unmarshal(r.Choices[0].Message.Content, &texto); err == nil {
			return texto, nil
		}
		var partes []struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal(r.Choices[0].Message.Content, &partes); err == nil {
			var b strings.Builder
			for _, p := range partes {
				b.WriteString(p.Text)
			}
			return b.String(), nil
		}
		return "", errors.New("não entendi o conteúdo retornado pela API")
	case protoOpenAIResp:
		var r struct {
			OutputText string `json:"output_text"`
			Output     []struct {
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
			} `json:"output"`
		}
		if err := json.Unmarshal(raw, &r); err != nil {
			return "", fmt.Errorf("resposta inválida da API: %v", err)
		}
		if r.OutputText != "" {
			return r.OutputText, nil
		}
		var b strings.Builder
		for _, o := range r.Output {
			for _, c := range o.Content {
				if c.Type == "output_text" || c.Type == "text" {
					b.WriteString(c.Text)
				}
			}
		}
		return b.String(), nil
	case protoAnthropic:
		var r struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		}
		if err := json.Unmarshal(raw, &r); err != nil {
			return "", fmt.Errorf("resposta inválida da API: %v", err)
		}
		var b strings.Builder
		for _, c := range r.Content {
			if c.Type == "text" || c.Type == "" {
				b.WriteString(c.Text)
			}
		}
		return b.String(), nil
	case protoGeminiAPI:
		var r struct {
			Candidates []struct {
				Content struct {
					Parts []struct {
						Text    string `json:"text"`
						Thought bool   `json:"thought"`
					} `json:"parts"`
				} `json:"content"`
			} `json:"candidates"`
			PromptFeedback struct {
				BlockReason string `json:"blockReason"`
			} `json:"promptFeedback"`
		}
		if err := json.Unmarshal(raw, &r); err != nil {
			return "", fmt.Errorf("resposta inválida da API: %v", err)
		}
		if len(r.Candidates) == 0 {
			if r.PromptFeedback.BlockReason != "" {
				return "", fmt.Errorf("a API bloqueou a resposta: %s", r.PromptFeedback.BlockReason)
			}
			return "", errors.New("a API respondeu sem candidatos")
		}
		var b strings.Builder
		for _, p := range r.Candidates[0].Content.Parts {
			if !p.Thought {
				b.WriteString(p.Text)
			}
		}
		return b.String(), nil
	}
	return "", fmt.Errorf("protocolo de API desconhecido: %s", protocolo)
}

func listarModelosAPI(ctx context.Context, protocolo, baseURL, chave string) ([]string, error) {
	if protocolosAPI[protocolo] == "" {
		return nil, errors.New("protocolo de API inválido")
	}
	p := ProvedorIA{Protocolo: protocolo, BaseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"), Chave: strings.TrimSpace(chave)}
	if err := validarBaseURLAPI(p.BaseURL); err != nil {
		return nil, err
	}
	cliente := &http.Client{Timeout: 30 * time.Second}
	raw, err := requisitarIA(ctx, cliente, http.MethodGet, endpointModelosAPI(p), cabecalhosAPI(protocolo, chave), nil)
	if err != nil {
		return nil, err
	}
	return extrairModelosAPI(raw)
}

// extrairModelosAPI lê os formatos comuns de listagem (data[] ou models[]).
// shortcut: só a primeira página do endpoint; se faltar modelo, adicione o id à mão.
func extrairModelosAPI(raw []byte) ([]string, error) {
	var raiz any
	if err := json.Unmarshal(raw, &raiz); err != nil {
		return nil, errors.New("resposta inválida ao listar modelos")
	}
	var lista []any
	switch v := raiz.(type) {
	case []any:
		lista = v
	case map[string]any:
		for _, chave := range []string{"data", "models"} {
			if arr, ok := v[chave].([]any); ok {
				lista = arr
				break
			}
		}
	}
	vistos := map[string]bool{}
	var out []string
	for _, item := range lista {
		nome := ""
		switch it := item.(type) {
		case string:
			nome = it
		case map[string]any:
			for _, k := range []string{"id", "name", "model"} {
				if s, ok := it[k].(string); ok && s != "" {
					nome = s
					break
				}
			}
		}
		nome = strings.TrimSpace(strings.TrimPrefix(nome, "models/"))
		if nome == "" || vistos[nome] {
			continue
		}
		vistos[nome] = true
		out = append(out, nome)
	}
	if len(out) == 0 {
		return nil, errors.New("o endpoint não listou nenhum modelo; adicione o id do modelo manualmente")
	}
	return out, nil
}
