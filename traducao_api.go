package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

type registroAPI struct {
	ID            string   `json:"id,omitempty"`
	Pagina        int      `json:"pagina"`
	Tipo          string   `json:"tipo"`
	Personagem    string   `json:"personagem,omitempty"`
	Original      string   `json:"original,omitempty"`
	Traducao      string   `json:"traducao"`
	TraducaoCurta string   `json:"traducao_curta,omitempty"`
	Tom           string   `json:"tom,omitempty"`
	Enfase        []string `json:"enfase,omitempty"`
	Caixa         [4]int   `json:"caixa"`
}

const promptPaginaAPI = `Você traduz HQs em inglês para português brasileiro e devolve coordenadas de balões para renderização automática.

Você recebe duas imagens da página %d:
1) A página original em resolução nativa (%dx%d px).
2) A mesma página com uma grade verde de 200 px; os números nas linhas mostram as coordenadas em pixels da imagem ORIGINAL.

Tarefa: encontre TODOS os textos lidos na página (balões de fala, narração/legendas, caixas de pensamento, gritos, letreiros e placas que fazem parte do diálogo) e traduza para PT-BR.

Responda SOMENTE com um array JSON, sem explicações e sem markdown. Cada item:
{
  "id": "p%02d_b01",
  "pagina": %d,
  "tipo": "fala" | "narracao" | "grito" | "pensamento" | "letreiro" | "outro",
  "personagem": "quem fala (se souber)",
  "original": "texto original em inglês",
  "traducao": "tradução natural em PT-BR, caixa alta, sem quebras de linha",
  "traducao_curta": "versão bem mais curta para caber em balões pequenos (opcional se já for curta)",
  "tom": "emoção breve",
  "enfase": ["PALAVRAS", "EM DESTAQUE"],
  "caixa": [x1, y1, x2, y2]
}

Regras:
- "caixa" é o retângulo que envolve SOMENTE o texto original na página (em pixels da imagem original, topo-esquerdo x1,y1 e base-direita x2,y2). Ajuste bem justo ao texto, sem incluir o contorno do balão inteiro.
- Use a grade para medir as coordenadas com precisão.
- "tipo" só é renderizado automaticamente se for "fala" ou "narracao"; para letreiros/placas use "letreiro" e para gritos "grito".
- Se a página não tiver texto, responda [].
- Não repita textos que não aparecem na página.`

func mimeDaImagem(caminho string) string {
	switch strings.ToLower(filepath.Ext(caminho)) {
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	default:
		return "image/jpeg"
	}
}

func lerImagemAPI(caminho string) (imagemAPI, error) {
	b, err := os.ReadFile(caminho)
	if err != nil {
		return imagemAPI{}, err
	}
	return imagemAPI{Mime: mimeDaImagem(caminho), Data: base64.StdEncoding.EncodeToString(b)}, nil
}

func dimensoesImagem(caminho string) (int, int) {
	f, err := os.Open(caminho)
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return 0, 0
	}
	return cfg.Width, cfg.Height
}

// extrairRegistrosAPI aceita array ou objeto {registros:[...]}, com ou sem cerca
// de código markdown e texto ao redor.
func extrairRegistrosAPI(texto string) ([]map[string]any, error) {
	t := strings.TrimSpace(texto)
	if i := strings.Index(t, "```"); i >= 0 {
		resto := t[i+3:]
		if j := strings.IndexByte(resto, '\n'); j >= 0 {
			resto = resto[j+1:]
		}
		if k := strings.Index(resto, "```"); k >= 0 {
			t = strings.TrimSpace(resto[:k])
		}
	}
	// Tenta array direto.
	if ini := strings.IndexByte(t, '['); ini >= 0 {
		if fim := strings.LastIndexByte(t, ']'); fim > ini {
			var arr []map[string]any
			if err := json.Unmarshal([]byte(t[ini:fim+1]), &arr); err == nil {
				return arr, nil
			}
		}
	}
	// Tenta objeto com campo registros (ou qualquer objeto que contenha o array).
	if ini := strings.IndexByte(t, '{'); ini >= 0 {
		if fim := strings.LastIndexByte(t, '}'); fim > ini {
			var obj struct {
				Registros []map[string]any `json:"registros"`
			}
			if err := json.Unmarshal([]byte(t[ini:fim+1]), &obj); err == nil && obj.Registros != nil {
				return obj.Registros, nil
			}
		}
	}
	return nil, errors.New("a API não devolveu um JSON de registros válido")
}

func anosAPI(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case string:
		var f float64
		fmt.Sscanf(n, "%f", &f)
		return f
	}
	return 0
}

// normalizarRegistrosAPI garante pagina, caixa válida dentro da imagem e tradução.
func normalizarRegistrosAPI(brutos []map[string]any, pagina, largura, altura int) []registroAPI {
	var out []registroAPI
	for i, b := range brutos {
		tr, _ := b["traducao"].(string)
		tr = strings.Join(strings.Fields(strings.ToUpper(tr)), " ")
		if tr == "" {
			continue
		}
		cx, ok := b["caixa"].([]any)
		if !ok || len(cx) != 4 {
			continue
		}
		vals := [4]float64{anosAPI(cx[0]), anosAPI(cx[1]), anosAPI(cx[2]), anosAPI(cx[3])}
		if vals[2] <= vals[0] || vals[3] <= vals[1] {
			continue
		}
		x1, y1, x2, y2 := int(vals[0]), int(vals[1]), int(vals[2]), int(vals[3])
		if largura > 0 && altura > 0 {
			if x1 < 0 {
				x1 = 0
			}
			if y1 < 0 {
				y1 = 0
			}
			if x2 > largura {
				x2 = largura
			}
			if y2 > altura {
				y2 = altura
			}
			if x2-x1 < 4 || y2-y1 < 4 {
				continue
			}
		}
		tipo, _ := b["tipo"].(string)
		tipo = strings.ToLower(strings.TrimSpace(tipo))
		switch tipo {
		case "", "grito", "pensamento":
			tipo = "fala" // o render_hq só desenha fala e narracao
		}
		r := registroAPI{
			Pagina: pagina,
			Tipo:   tipo,
			Caixa:  [4]int{x1, y1, x2, y2},
		}
		if s, ok := b["id"].(string); ok && s != "" {
			r.ID = s
		} else {
			r.ID = fmt.Sprintf("p%02d_b%02d", pagina, i+1)
		}
		r.Personagem, _ = b["personagem"].(string)
		r.Original, _ = b["original"].(string)
		r.Traducao = tr
		if s, ok := b["traducao_curta"].(string); ok {
			r.TraducaoCurta = strings.Join(strings.Fields(strings.ToUpper(s)), " ")
		}
		r.Tom, _ = b["tom"].(string)
		if arr, ok := b["enfase"].([]any); ok {
			for _, e := range arr {
				if s, ok := e.(string); ok && strings.TrimSpace(s) != "" {
					r.Enfase = append(r.Enfase, strings.ToUpper(strings.TrimSpace(s)))
				}
			}
		}
		out = append(out, r)
	}
	return out
}

func executarScriptPy(j *Job, py, script, dir string, args ...string) error {
	if abs, err := filepath.Abs(script); err == nil {
		script = abs
	}
	cmd := exec.Command(py, append([]string{script}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PYTHONIOENCODING=utf-8", "PYTHONUTF8=1")
	w := &escritorLog{job: j}
	cmd.Stdout = w
	cmd.Stderr = w
	err := cmd.Run()
	w.flush()
	return err
}

// executarTraducaoAPI faz o fluxo da skill sem CLI de agente: extrai páginas,
// pede a cada página os balões + tradução ao modelo de visão e renderiza o PDF.
func executarTraducaoAPI(j *Job, prov ProvedorIA, pdfPath, trabalho, saida, skillDir string) (string, error) {
	py := pythonPath()
	j.logf("Tradução PT-BR via API iniciada: %s (%s, modelo %s, protocolo %s)...", prov.Nome, prov.BaseURL, prov.Modelo, prov.Protocolo)
	extrator := filepath.Join(skillDir, "scripts", "extract_pages.py")
	if err := executarScriptPy(j, py, extrator, trabalho, "--pdf", pdfPath, "--out", trabalho); err != nil {
		return "", fmt.Errorf("extract_pages.py falhou: %v", err)
	}
	origDir := filepath.Join(trabalho, "orig_pages")
	entradas, err := os.ReadDir(origDir)
	if err != nil {
		return "", fmt.Errorf("pasta orig_pages não criada: %v", err)
	}
	var paginas []string
	for _, e := range entradas {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext == ".jpg" || ext == ".jpeg" || ext == ".png" || ext == ".webp" {
			paginas = append(paginas, e.Name())
		}
	}
	sort.Strings(paginas)
	if len(paginas) == 0 {
		return "", errors.New("extract_pages.py não gerou páginas em orig_pages")
	}
	ctx := context.Background()
	var todos []registroAPI
	for idx, nome := range paginas {
		pagina := idx + 1
		origPath := filepath.Join(origDir, nome)
		var imgs []imagemAPI
		imgOrig, err := lerImagemAPI(origPath)
		if err != nil {
			return "", fmt.Errorf("falha ao ler página %s: %v", nome, err)
		}
		imgs = append(imgs, imgOrig)
		gridPath := filepath.Join(trabalho, "grids", fmt.Sprintf("p%02d_grid.jpg", pagina))
		if fileExists(gridPath) {
			if im, err := lerImagemAPI(gridPath); err == nil {
				imgs = append(imgs, im)
			}
		}
		largura, altura := dimensoesImagem(origPath)
		prompt := fmt.Sprintf(promptPaginaAPI, pagina, largura, altura, pagina, pagina)
		j.logf("API| Página %d/%d: pedindo tradução ao modelo...", pagina, len(paginas))
		texto, err := gerarTextoAPI(ctx, prov, prompt, imgs)
		if err != nil {
			return "", fmt.Errorf("página %d: %v", pagina, err)
		}
		brutos, err := extrairRegistrosAPI(texto)
		if err != nil {
			return "", fmt.Errorf("página %d: %v", pagina, err)
		}
		regs := normalizarRegistrosAPI(brutos, pagina, largura, altura)
		todos = append(todos, regs...)
		j.logf("API| Página %d/%d: %d registros", pagina, len(paginas), len(regs))
	}
	if len(todos) == 0 {
		return "", errors.New("o modelo não retornou nenhum balão traduzível")
	}
	jsonPath := filepath.Join(trabalho, "hq.json")
	dados, _ := json.MarshalIndent(map[string]any{
		"obra":      strings.TrimSuffix(filepath.Base(pdfPath), ".pdf"),
		"registros": todos,
	}, "", "  ")
	if err := os.WriteFile(jsonPath, dados, 0o644); err != nil {
		return "", fmt.Errorf("falha ao gravar hq.json: %v", err)
	}
	render := filepath.Join(skillDir, "scripts", "render_hq.py")
	if err := executarScriptPy(j, py, render, trabalho, "--json", jsonPath, "--pages", origDir, "--out", saida); err != nil {
		return "", fmt.Errorf("render_hq.py falhou: %v", err)
	}
	if !fileExists(saida) {
		return "", errors.New("render_hq.py terminou sem gerar o PDF [PT-BR]")
	}
	return saida, nil
}
