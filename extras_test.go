package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTraduzirConsulta(t *testing.T) {
	casos := []struct{ in, quer string }{
		{"homem aranha", "spider man"},
		{"Homem de Ferro", "iron man"},
		{"Capitão América", "captain america"},
		{"O Justiceiro", "punisher"},
		{"X-Men", "x men"},
		{"spider man", "spider man"},
		{"", ""},
	}
	for _, c := range casos {
		got, _ := traduzirConsulta(c.in)
		if got != c.quer {
			t.Errorf("traduzirConsulta(%q) = %q, quero %q", c.in, got, c.quer)
		}
	}
	if consultaValida("ç ã é") {
		t.Error("acentos soltos não deveriam ser consulta válida")
	}
	if !consultaValida("spider man") {
		t.Error("spider man deveria ser consulta válida")
	}
	if strings.Contains(avisoIdioma("abc"), "inglês") == false {
		t.Error("avisoIdioma deveria citar inglês")
	}
}

func TestLimparMeta(t *testing.T) {
	casos := map[string]string{
		"Marvel · 2005 ·":      "Marvel · 2005",
		" · Marvel ·  · 2005 ": "Marvel · 2005",
		"":                     "",
	}
	for in, quer := range casos {
		if got := limparMeta(in); got != quer {
			t.Errorf("limparMeta(%q) = %q, quero %q", in, got, quer)
		}
	}
}

func TestCacheBusca(t *testing.T) {
	limparCacheBusca()
	guardarCacheBusca("Spider Man", BuscaResposta{Consulta: "spider man", Cards: []Card{{Titulo: "A"}}})
	resp, ok := lerCacheBusca("  spider   man ")
	if !ok || len(resp.Cards) != 1 || resp.Cards[0].Titulo != "A" {
		t.Fatalf("cache não devolveu o esperado: ok=%v resp=%+v", ok, resp)
	}
	buscaMu.Lock()
	item := buscaCache["spider man"]
	item.expira = time.Now().Add(-time.Second)
	buscaCache["spider man"] = item
	buscaMu.Unlock()
	if _, ok := lerCacheBusca("spider man"); ok {
		t.Error("cache expirado não deveria ser devolvido")
	}
	limparCacheBusca()
}

func TestBiblioteca(t *testing.T) {
	base := t.TempDir()
	t.Setenv("BATCAVE_PASTA_HQS", base)

	// CBZ dentro de pasta de série, com um arquivo comum solto.
	serieDir := filepath.Join(base, "Iron Man")
	if err := os.MkdirAll(serieDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cbz := filepath.Join(serieDir, "Iron Man #1 [PT-BR].cbz")
	zf, err := os.Create(cbz)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(zf)
	w, _ := zw.Create("pagina2.png")
	_, _ = w.Write([]byte("dois"))
	w, _ = zw.Create("pagina10.png")
	_, _ = w.Write([]byte("dez"))
	w, _ = zw.Create("pagina1.png")
	_, _ = w.Write([]byte("um"))
	_ = zw.Close()
	_ = zf.Close()

	if err := os.WriteFile(filepath.Join(base, "Loose (2010).pdf"), []byte("%PDF-1.4"), 0o644); err != nil {
		t.Fatal(err)
	}
	pasta := filepath.Join(base, "Pasta Solta")
	if err := os.MkdirAll(pasta, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(pasta, "01.png"), []byte("a"), 0o644)

	itens, err := listarBiblioteca()
	if err != nil {
		t.Fatal(err)
	}
	if len(itens) != 3 {
		t.Fatalf("esperava 3 itens, veio %d: %+v", len(itens), itens)
	}
	porNome := map[string]ItemBiblioteca{}
	for _, it := range itens {
		porNome[it.Nome] = it
	}
	if it, ok := porNome["Iron Man #1"]; !ok || !it.Ptbr || it.Serie != "Iron Man" || it.Formato != "CBZ" {
		t.Errorf("item CBZ errado: %+v", it)
	}
	if it, ok := porNome["Pasta Solta"]; !ok || it.Formato != "PASTA" {
		t.Errorf("item de pasta errado: %+v", it)
	}
	if it, ok := porNome["Loose (2010)"]; !ok || it.Formato != "PDF" {
		t.Errorf("item solto errado: %+v", it)
	}

	// Páginas do CBZ em ordem natural.
	p, err := abrirPaginasBiblioteca(filepath.Join(serieDir, "Iron Man #1 [PT-BR].cbz"), "")
	if err != nil || p.Total != 3 {
		t.Fatalf("abrir CBZ: total=%d err=%v", p.Total, err)
	}
	for i, quer := range []string{"um", "dois", "dez"} {
		b, err := p.Ler(i + 1)
		if err != nil || string(b) != quer {
			t.Errorf("página %d = %q, quero %q (err %v)", i+1, b, quer, err)
		}
	}

	// Travessia de caminho é recusada.
	for _, ruim := range []string{"../segredo.pdf", "..\\segredo.pdf", "C:/Windows/win.ini", "/etc/passwd", ""} {
		if _, err := resolverBiblioteca(ruim); err == nil {
			t.Errorf("resolverBiblioteca(%q) deveria falhar", ruim)
		}
	}
	if _, err := resolverBiblioteca("Iron Man/Iron Man #1 [PT-BR].cbz"); err != nil {
		t.Errorf("caminho válido recusado: %v", err)
	}

	if livre, total := espacoLivre(base); total == 0 {
		t.Log("aviso: espaço em disco indisponível neste ambiente")
	} else if livre == 0 {
		t.Log("aviso: livre=0")
	}
}
