package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

const repoSkill = "https://github.com/crvgjj12/hq-traducao-ptbr"

func pythonPath() string {
	var candidatos []string
	if p := strings.TrimSpace(os.Getenv("BATCAVE_PYTHON")); p != "" {
		candidatos = append(candidatos, p)
	}
	for _, c := range []string{"python", "python3", "py"} {
		if p, err := exec.LookPath(c); err == nil {
			candidatos = append(candidatos, p)
		}
	}
	// Prefere um interpretador que já tenha as bibliotecas da skill (cv2 + pymupdf).
	// shortcut: só testa os candidatos do PATH; para apontar outro use BATCAVE_PYTHON.
	for _, c := range candidatos {
		if exec.Command(c, "-c", "import cv2, fitz").Run() == nil {
			return c
		}
	}
	if len(candidatos) > 0 {
		return candidatos[0]
	}
	return "python"
}

func agyPath() string {
	if p := filepath.Join(os.Getenv("LOCALAPPDATA"), "agy", "bin", "agy.exe"); fileExists(p) {
		return p
	}
	if p, err := exec.LookPath("agy"); err == nil {
		return p
	}
	return ""
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func garantirSkill(j *Job) (string, error) {
	dir := filepath.Join(dirProjeto, "skills", "hq-traducao-ptbr")
	if fileExists(filepath.Join(dir, "SKILL.md")) {
		return dir, nil
	}
	j.logf("Baixando a skill hq-traducao-ptbr do GitHub...")
	os.MkdirAll(filepath.Join(dirProjeto, "skills"), 0o755)
	cmd := exec.Command("git", "clone", "--depth", "1", repoSkill, dir)
	saida, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git clone da skill falhou: %v %s", err, strings.TrimSpace(string(saida)))
	}
	return dir, nil
}

// executarTraducao chama o CLI de agente escolhido em modo headless para
// seguir a skill hq-traducao-ptbr sobre o PDF gerado e salvar a versao PT-BR.
func executarTraducao(j *Job, pdfPath, provedorID string) (string, error) {
	prov, err := resolverProvedor(provedorID)
	if err != nil {
		return "", err
	}
	skillDir, err := garantirSkill(j)
	if err != nil {
		return "", err
	}
	base := strings.TrimSuffix(filepath.Base(pdfPath), ".pdf")
	trabalho := filepath.Join(dirProjeto, "work", "traducao", base)
	os.RemoveAll(trabalho)
	if err := os.MkdirAll(trabalho, 0o755); err != nil {
		return "", err
	}
	saida := strings.TrimSuffix(pdfPath, ".pdf") + " [PT-BR].pdf"
	os.Remove(saida)
	py := pythonPath()

	if prov.Tipo == "api" {
		return executarTraducaoAPI(j, prov, pdfPath, trabalho, saida, skillDir)
	}
	prompt := fmt.Sprintf(`Você é um agente tradutor de HQs. Siga RIGOROSAMENTE a skill em %s (leia SKILL.md e as referências em references/; use os scripts em scripts/).

Tarefa: traduzir a HQ em PDF "%s" para português brasileiro e gerar o PDF final em "%s" (resolução nativa, sem margens brancas, texto PT-BR renderizado nos balões).

Regras desta execução:
- Trabalhe na pasta "%s" (use-a para páginas extraídas, grades, ficha.md, JSON e renderizações).
- Python com pip disponível em: %s . Instale o que faltar (opencv-python-headless, numpy, rapidocr-onnxruntime etc.) com "python.exe -m pip install ..." antes de rodar os scripts.
- Não espere aprovação humana: o gate de 3 páginas está pré-aprovado; siga direto até a edição completa e o PDF final.
- Não altere o PDF original. O PDF final deve ficar exatamente em "%s".
- Fontes comicbd.ttf/comicz.ttf estão em C:\Windows\Fonts caso o render precise.
- Ao terminar, responda em uma linha o caminho do PDF final e quantas páginas foram traduzidas.`,
		skillDir, pdfPath, saida, trabalho, py, saida)

	bin, args, err := montarComandoIA(prov, prompt, trabalho, skillDir, pastaHqs())
	if err != nil {
		return "", err
	}
	ctx := context.Background()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = trabalho
	cmd.Env = os.Environ()
	if prov.ChaveEnv != "" && prov.Chave != "" {
		cmd.Env = append(cmd.Env, prov.ChaveEnv+"="+prov.Chave)
	}
	w := &escritorLog{job: j}
	cmd.Stdout = w
	cmd.Stderr = w
	j.logf("Tradução PT-BR iniciada via %s (%s; skill hq-traducao-ptbr)...", prov.Nome, prov.Tipo)
	err = cmd.Run()
	w.flush()
	if err != nil {
		if fileExists(saida) {
			j.logf("%s terminou com erro (%v), mas o PDF PT-BR foi gerado.", prov.Tipo, err)
			return saida, nil
		}
		return "", fmt.Errorf("%s falhou: %v", prov.Tipo, err)
	}
	if !fileExists(saida) {
		return "", fmt.Errorf("%s terminou sem gerar o PDF [PT-BR]", prov.Tipo)
	}
	return saida, nil
}

type escritorLog struct {
	job *Job
	mu  sync.Mutex
	buf []byte
}

func (w *escritorLog) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			break
		}
		linha := strings.TrimRight(string(w.buf[:i]), "\r")
		w.buf = w.buf[i+1:]
		if s := strings.TrimSpace(linha); s != "" {
			if len(linha) > 600 {
				linha = linha[:600] + "..."
			}
			w.job.logf("IA| %s", linha)
			w.job.atividade(linha)
		}
	}
	if len(w.buf) > 1<<20 {
		w.buf = w.buf[:0]
	}
	return len(p), nil
}

func (w *escritorLog) flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if s := strings.TrimSpace(string(w.buf)); s != "" {
		w.job.logf("IA| %s", s)
		w.job.atividade(s)
	}
	w.buf = nil
}
