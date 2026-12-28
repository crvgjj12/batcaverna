package main

import (
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
)

// Passo é uma etapa visível do job (baixar uma edição/faixa, traduzir uma).
type Passo struct {
	Nome    string `json:"nome"`
	Estado  string `json:"estado"` // pendente | ativo | feito | erro | pulado
	Detalhe string `json:"detalhe,omitempty"`
}

type Job struct {
	mu        sync.Mutex
	ID        string
	Titulo    string
	Status    string // rodando | traduzindo | concluido | concluido_com_falhas | erro
	Etapa     string // baixando | traduzindo | fim
	Erro      string
	Detalhe   string
	Atividade string
	Progresso int
	Passos    []Passo
	Log       []string
	Arquivos  []string
	Inicio    time.Time

	passoAtual int
	fracao     float64
}

type JobView struct {
	ID         string   `json:"id"`
	Titulo     string   `json:"titulo"`
	Status     string   `json:"status"`
	Etapa      string   `json:"etapa"`
	Erro       string   `json:"erro"`
	Detalhe    string   `json:"detalhe"`
	Atividade  string   `json:"atividade"`
	Progresso  int      `json:"progresso"`
	Passos     []Passo  `json:"passos"`
	Log        []string `json:"log"`
	Arquivos   []string `json:"arquivos"`
	Inicio     string   `json:"inicio"`
	DuracaoSeg int64    `json:"duracaoSeg"`
}

func (j *Job) logf(format string, args ...any) {
	msg := strings.TrimRight(fmt.Sprintf(format, args...), "\r\n")
	j.mu.Lock()
	j.Log = append(j.Log, msg)
	if len(j.Log) > 1500 {
		j.Log = j.Log[len(j.Log)-1500:]
	}
	j.mu.Unlock()
	log.Printf("[%s] %s", j.ID, msg)
}

func (j *Job) estado(s string) {
	j.mu.Lock()
	j.Status = s
	j.mu.Unlock()
}

func (j *Job) atividade(linha string) {
	linha = strings.TrimSpace(linha)
	if linha == "" {
		return
	}
	j.mu.Lock()
	j.Atividade = truncarTexto(linha, 280)
	j.mu.Unlock()
}

func (j *Job) definirPassos(passos []Passo) {
	j.mu.Lock()
	j.Passos = passos
	j.passoAtual = 0
	j.fracao = 0
	j.mu.Unlock()
}

func (j *Job) iniciarPasso(i int, etapa string) {
	j.mu.Lock()
	j.passoAtual = i
	j.fracao = 0
	j.Etapa = etapa
	j.Atividade = ""
	if i >= 0 && i < len(j.Passos) {
		j.Passos[i].Estado = "ativo"
		j.Detalhe = j.Passos[i].Nome
	}
	j.recalcLocked()
	j.mu.Unlock()
}

func (j *Job) progresso(frac float64, detalhe string) {
	j.mu.Lock()
	j.fracao = frac
	if detalhe != "" {
		j.Detalhe = detalhe
	}
	j.recalcLocked()
	j.mu.Unlock()
}

func (j *Job) concluirPasso(i int) {
	j.mu.Lock()
	if i >= 0 && i < len(j.Passos) {
		j.Passos[i].Estado = "feito"
		j.Passos[i].Detalhe = ""
	}
	j.passoAtual = i + 1
	j.fracao = 0
	j.Atividade = ""
	j.recalcLocked()
	j.mu.Unlock()
}

func (j *Job) falharPasso(i int, motivo string) {
	j.mu.Lock()
	if i >= 0 && i < len(j.Passos) {
		j.Passos[i].Estado = "erro"
		j.Passos[i].Detalhe = truncarTexto(motivo, 200)
	}
	if i >= j.passoAtual {
		j.passoAtual = i + 1
	}
	j.fracao = 0
	j.Atividade = ""
	j.recalcLocked()
	j.mu.Unlock()
}

func (j *Job) pularPasso(i int, motivo string) {
	j.mu.Lock()
	if i >= 0 && i < len(j.Passos) && j.Passos[i].Estado == "pendente" {
		j.Passos[i].Estado = "pulado"
		j.Passos[i].Detalhe = truncarTexto(motivo, 200)
	}
	j.mu.Unlock()
}

func (j *Job) recalcLocked() {
	total := len(j.Passos)
	if total == 0 {
		return
	}
	soma := 0.0
	for _, p := range j.Passos {
		if p.Estado == "feito" {
			soma++
		}
	}
	if j.fracao > 0 && j.fracao <= 1 && j.passoAtual >= 0 && j.passoAtual < total {
		soma += j.fracao
	}
	prog := int(soma / float64(total) * 100)
	if prog < 0 {
		prog = 0
	}
	if prog > 100 {
		prog = 100
	}
	j.Progresso = prog
}

func (j *Job) qtdArquivos() int {
	j.mu.Lock()
	defer j.mu.Unlock()
	return len(j.Arquivos)
}

func (j *Job) arquivo(p string) {
	j.mu.Lock()
	j.Arquivos = append(j.Arquivos, p)
	j.mu.Unlock()
}

func (j *Job) falhar(err error) {
	j.mu.Lock()
	j.Status = "erro"
	j.Erro = err.Error()
	j.Etapa = "fim"
	j.Atividade = ""
	if j.passoAtual >= 0 && j.passoAtual < len(j.Passos) && j.Passos[j.passoAtual].Estado == "ativo" {
		j.Passos[j.passoAtual].Estado = "erro"
		j.Passos[j.passoAtual].Detalhe = truncarTexto(err.Error(), 200)
	}
	j.mu.Unlock()
	j.logf("Erro: %v", err)
}

func (j *Job) finalizar(status string, erros []string) {
	j.mu.Lock()
	j.Erro = strings.Join(erros, "; ")
	j.Status = status
	j.Etapa = "fim"
	j.Atividade = ""
	if status != "erro" {
		j.Progresso = 100
	}
	j.passoAtual = len(j.Passos)
	j.fracao = 0
	j.mu.Unlock()
	if len(erros) > 0 {
		log.Printf("[%s] terminou com %d falha(s): %s", j.ID, len(erros), j.Erro)
	}
}

func (j *Job) view() JobView {
	j.mu.Lock()
	defer j.mu.Unlock()
	var dur int64
	if !j.Inicio.IsZero() {
		dur = int64(time.Since(j.Inicio).Seconds())
	}
	inicio := ""
	if !j.Inicio.IsZero() {
		inicio = j.Inicio.Format(time.RFC3339)
	}
	return JobView{
		ID:         j.ID,
		Titulo:     j.Titulo,
		Status:     j.Status,
		Etapa:      j.Etapa,
		Erro:       j.Erro,
		Detalhe:    j.Detalhe,
		Atividade:  j.Atividade,
		Progresso:  j.Progresso,
		Passos:     append([]Passo{}, j.Passos...),
		Log:        append([]string{}, j.Log...),
		Arquivos:   append([]string{}, j.Arquivos...),
		Inicio:     inicio,
		DuracaoSeg: dur,
	}
}

func truncarTexto(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max < 2 {
		return string(r[:max])
	}
	return string(r[:max-1]) + "…"
}
