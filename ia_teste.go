package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"
)

const (
	perguntaTesteIA    = "Qual é o nome do Vilão em Vingadores: Ultimato?"
	respostaTesteIA    = "Thanos"
	promptTesteIA      = "Responda em uma frase curta, sem usar ferramentas: " + perguntaTesteIA
	tempoLimiteTesteIA = 90 * time.Second
)

type ResultadoTesteIA struct {
	Respondeu bool   `json:"respondeu"`
	Correto   bool   `json:"correto"`
	Resposta  string `json:"resposta,omitempty"`
	Erro      string `json:"erro,omitempty"`
	DuracaoMs int64  `json:"duracaoMs"`
}

func respostaCorretaTesteIA(texto string) bool {
	return strings.Contains(strings.ToLower(texto), strings.ToLower(respostaTesteIA))
}

func ocultarChaveIA(texto, chave string) string {
	if chave == "" {
		return texto
	}
	return strings.ReplaceAll(texto, chave, "***")
}

func testarProvedorIA(ctx context.Context, p ProvedorIA) ResultadoTesteIA {
	inicio := time.Now()
	fim := func(r ResultadoTesteIA) ResultadoTesteIA {
		r.DuracaoMs = time.Since(inicio).Milliseconds()
		return r
	}
	ctx, cancel := context.WithTimeout(ctx, tempoLimiteTesteIA)
	defer cancel()

	var texto string
	var err error
	if p.Tipo == "api" {
		if err := validarProvedorAPI(p); err != nil {
			return fim(ResultadoTesteIA{Erro: err.Error()})
		}
		texto, err = gerarTextoAPI(ctx, p, promptTesteIA, nil)
	} else {
		texto, err = testarCLIIA(ctx, p)
	}
	if err != nil {
		return fim(ResultadoTesteIA{Erro: ocultarChaveIA(err.Error(), p.Chave)})
	}
	texto = strings.Join(strings.Fields(texto), " ")
	if texto == "" {
		return fim(ResultadoTesteIA{Erro: "a IA respondeu sem texto"})
	}
	texto = ocultarChaveIA(texto, p.Chave)
	return fim(ResultadoTesteIA{
		Respondeu: true,
		Correto:   respostaCorretaTesteIA(texto),
		Resposta:  truncarTexto(texto, 400),
	})
}

func testarCLIIA(ctx context.Context, p ProvedorIA) (string, error) {
	if !tiposProvedor[p.Tipo] || p.Tipo == "api" {
		return "", errors.New("tipo de provedor inválido para teste por CLI")
	}
	dir, err := os.MkdirTemp("", "batcave-teste-ia-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	bin, args, err := montarComandoIA(p, promptTesteIA, dir, dir, dir)
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.WaitDelay = 5 * time.Second
	cmd.Env = os.Environ()
	if p.ChaveEnv != "" && p.Chave != "" {
		cmd.Env = append(cmd.Env, p.ChaveEnv+"="+p.Chave)
	}
	saida, err := cmd.CombinedOutput()
	texto := strings.TrimSpace(string(saida))
	if ctx.Err() == context.DeadlineExceeded {
		return "", errors.New("tempo esgotado: a IA não respondeu a tempo")
	}
	if err != nil {
		if texto != "" {
			return "", errors.New(err.Error() + ": " + truncarTexto(strings.Join(strings.Fields(texto), " "), 240))
		}
		return "", err
	}
	return texto, nil
}
