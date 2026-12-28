package main

import (
	"testing"
)

func TestGarantirNavegadorReabreChromeFechado(t *testing.T) {
	if acharChrome() == "" {
		t.Skip("Chrome não instalado")
	}
	n1, err := abrirNavegador()
	if err != nil {
		t.Fatalf("abrirNavegador: %v", err)
	}
	navegMu.Lock()
	naveg = n1
	navegMu.Unlock()
	defer func() {
		navegMu.Lock()
		n := naveg
		naveg = nil
		navegMu.Unlock()
		if n != nil {
			n.fechar()
		}
	}()

	// Reprodução: com o Chrome fechado, a conexão antiga falha com o erro
	// "dial tcp 127.0.0.1:... connectex" que chegava cru na tela de busca.
	n1.fechar()
	if n1.vivo() {
		t.Fatal("navegador fechado ainda consta como vivo")
	}
	if a := n1.novaAba(); a.preparar() == nil {
		t.Fatal("esperava falha de conexão no navegador fechado")
	} else {
		a.cancel()
	}

	n2, err := garantirNavegador()
	if err != nil {
		t.Fatalf("garantirNavegador devia relançar o Chrome: %v", err)
	}
	if n2 == n1 || !n2.vivo() {
		t.Fatal("garantirNavegador não abriu um Chrome novo")
	}
}
