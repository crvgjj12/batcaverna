package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// faixa é um intervalo de páginas 1-based, inclusivo. Ini==0 significa o
// capítulo inteiro (campo de páginas vazio).
type faixa struct{ Ini, Fim int }

// interpretarFaixas aceita "3-24, 25-47", "7" ou vazio (capítulo inteiro).
func interpretarFaixas(expr string) ([]faixa, error) {
	expr = strings.ReplaceAll(expr, "–", "-")
	expr = strings.ReplaceAll(expr, "—", "-")
	campos := strings.FieldsFunc(expr, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '|'
	})
	if len(campos) == 0 {
		return nil, nil
	}
	var out []faixa
	for _, c := range campos {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		partes := strings.Split(c, "-")
		if len(partes) == 1 {
			n, err := strconv.Atoi(partes[0])
			if err != nil || n < 1 {
				return nil, faixaInvalida(c)
			}
			out = append(out, faixa{n, n})
			continue
		}
		if len(partes) != 2 {
			return nil, faixaInvalida(c)
		}
		a, e1 := strconv.Atoi(partes[0])
		b, e2 := strconv.Atoi(partes[1])
		if e1 != nil || e2 != nil || a < 1 || b < a {
			return nil, faixaInvalida(c)
		}
		out = append(out, faixa{a, b})
	}
	if len(out) > 60 {
		return nil, errors.New("no máximo 60 faixas por capítulo")
	}
	return out, nil
}

func faixaInvalida(c string) error {
	return fmt.Errorf("faixa inválida: %q (use 3-24, 25-47 ou 7)", c)
}

// recortarPaginas devolve as URLs das páginas escolhidas. Faixa vazia (Ini==0)
// devolve o capítulo inteiro.
func recortarPaginas(imagens []string, f faixa) ([]string, error) {
	if f.Ini == 0 {
		return append([]string(nil), imagens...), nil
	}
	if f.Ini > len(imagens) {
		return nil, fmt.Errorf("página %d não existe no capítulo (%d páginas)", f.Ini, len(imagens))
	}
	if f.Fim > len(imagens) {
		return nil, fmt.Errorf("página %d não existe no capítulo (%d páginas)", f.Fim, len(imagens))
	}
	return append([]string(nil), imagens[f.Ini-1:f.Fim]...), nil
}

func rotuloFaixa(titulo string, f faixa) string {
	if f.Ini == 0 {
		return titulo
	}
	if f.Ini == f.Fim {
		return fmt.Sprintf("%s (p. %d)", titulo, f.Ini)
	}
	return fmt.Sprintf("%s (p. %d-%d)", titulo, f.Ini, f.Fim)
}

// contagemFaixas é usada na validação do pedido: quantos PDFs um capítulo gera.
func contagemFaixas(expr string) (int, error) {
	fs, err := interpretarFaixas(expr)
	if err != nil {
		return 0, err
	}
	if len(fs) == 0 {
		return 1, nil
	}
	return len(fs), nil
}
