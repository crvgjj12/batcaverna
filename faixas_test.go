package main

import (
	"reflect"
	"testing"
)

func TestInterpretarFaixas(t *testing.T) {
	casos := []struct {
		expr string
		want []faixa
		erro bool
	}{
		{"", nil, false},
		{"   ", nil, false},
		{"3-24, 25-47", []faixa{{3, 24}, {25, 47}}, false},
		{"7", []faixa{{7, 7}}, false},
		{"3–24; 30-31", []faixa{{3, 24}, {30, 31}}, false},
		{"1-2,1-2", []faixa{{1, 2}, {1, 2}}, false},
		{"5-3", nil, true},
		{"0", nil, true},
		{"3-", nil, true},
		{"-3", nil, true},
		{"a-b", nil, true},
		{"1-2-3", nil, true},
	}
	for _, c := range casos {
		got, err := interpretarFaixas(c.expr)
		if c.erro {
			if err == nil {
				t.Errorf("interpretarFaixas(%q): esperava erro, veio %v", c.expr, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("interpretarFaixas(%q): erro inesperado %v", c.expr, err)
			continue
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("interpretarFaixas(%q) = %v, quero %v", c.expr, got, c.want)
		}
	}
	if n, err := contagemFaixas(""); err != nil || n != 1 {
		t.Errorf("contagemFaixas vazio = %d, %v", n, err)
	}
	if n, err := contagemFaixas("1-2, 3, 4-5"); err != nil || n != 3 {
		t.Errorf("contagemFaixas = %d, %v", n, err)
	}
}

func TestRecortarPaginas(t *testing.T) {
	imgs := make([]string, 30)
	for i := range imgs {
		imgs[i] = string(rune('A' + i))
	}
	todas, err := recortarPaginas(imgs, faixa{})
	if err != nil || len(todas) != 30 || todas[0] != "A" {
		t.Fatalf("capítulo inteiro: %d %v", len(todas), err)
	}
	got, err := recortarPaginas(imgs, faixa{3, 24})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 22 || got[0] != imgs[2] || got[21] != imgs[23] {
		t.Errorf("faixa 3-24 errada: len=%d ini=%q fim=%q", len(got), got[0], got[len(got)-1])
	}
	if _, err := recortarPaginas(imgs, faixa{30, 31}); err == nil {
		t.Error("esperava erro para página 31 de 30")
	}
	if _, err := recortarPaginas(imgs, faixa{31, 31}); err == nil {
		t.Error("esperava erro para página 31 de 30")
	}
}

func TestMontarUnidades(t *testing.T) {
	nao := false
	req := DownloadReq{
		Leitor:   "https://batcave.biz/reader/23024/operation-s-i-n-2015",
		Titulo:   "Operation: S.I.N. (2015-)",
		Traduzir: true,
		Capitulos: []Capitulo{
			{ID: 158381, Titulo: "Operation: S.I.N. #1", Paginas: "3-24, 25-47"},
			{ID: 999, Titulo: "Outra série #1", Leitor: "https://batcave.biz/reader/17352/iron-man-2005", Traduzir: &nao},
		},
	}
	us, err := montarUnidades(req)
	if err != nil {
		t.Fatal(err)
	}
	if len(us) != 3 {
		t.Fatalf("esperava 3 unidades, veio %d: %+v", len(us), us)
	}
	if us[0].titulo != "Operation: S.I.N. #1 (p. 3-24)" || us[0].readerURL != baseURL+"/reader/23024/158381" || !us[0].traduzir {
		t.Errorf("unidade 0 errada: %+v", us[0])
	}
	if us[1].titulo != "Operation: S.I.N. #1 (p. 25-47)" || us[1].faixa != (faixa{25, 47}) {
		t.Errorf("unidade 1 errada: %+v", us[1])
	}
	if us[2].readerURL != baseURL+"/reader/17352/999" || us[2].traduzir || us[2].faixa != (faixa{}) {
		t.Errorf("unidade 2 errada: %+v", us[2])
	}

	if _, err := montarUnidades(DownloadReq{Capitulos: []Capitulo{{ID: 1, Titulo: "X", Leitor: "https://evil.example/reader/1/x"}}}); err == nil {
		t.Error("esperava erro para reader fora do batcave")
	}
	if _, err := montarUnidades(DownloadReq{Leitor: "https://batcave.biz/reader/1/x", Capitulos: []Capitulo{{ID: 1, Titulo: "X", Paginas: "5-2"}}}); err == nil {
		t.Error("esperava erro para faixa invertida")
	}
	if _, err := montarUnidades(DownloadReq{Leitor: "https://batcave.biz/reader/1/x", Capitulos: []Capitulo{{ID: 0, Titulo: "X"}}}); err == nil {
		t.Error("esperava erro para edição inválida")
	}
}

func TestMontarUnidadesSubpasta(t *testing.T) {
	const (
		leitorA = "https://batcave.biz/reader/23024/operation-s-i-n-2015"
		leitorB = "https://batcave.biz/reader/17352/iron-man-2005"
		leitorC = "https://batcave.biz/reader/100/hulk-1968"
	)
	// Carrinho com 3 séries: só as que geram mais de um PDF ganham subpasta.
	us, err := montarUnidades(DownloadReq{
		Titulo: "Carrinho (3 edições)",
		Capitulos: []Capitulo{
			{ID: 1, Titulo: "Série A #1", Leitor: leitorA, Serie: "Série: A"},
			{ID: 2, Titulo: "Série A #2", Leitor: leitorA, Serie: "Série: A"},
			{ID: 3, Titulo: "Série B #1", Leitor: leitorB, Serie: "Série B", Paginas: "1-10, 11-20"},
			{ID: 4, Titulo: "Série C #1", Leitor: leitorC, Serie: "Série C"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	esperado := []string{"Série - A", "Série - A", "Série B", "Série B", ""}
	if len(us) != len(esperado) {
		t.Fatalf("esperava %d unidades, veio %d: %+v", len(esperado), len(us), us)
	}
	for i, w := range esperado {
		if us[i].subpasta != w {
			t.Errorf("unidade %d (%s): subpasta = %q; esperava %q", i, us[i].titulo, us[i].subpasta, w)
		}
	}

	// Sem nome de série e um só leitor: usa o título do pedido; faixas da mesma edição também vão para a subpasta.
	us, err = montarUnidades(DownloadReq{
		Titulo:    "Operation: S.I.N. (2015-)",
		Leitor:    leitorA,
		Capitulos: []Capitulo{{ID: 158381, Titulo: "TPB", Paginas: "3-24, 25-47"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if us[0].subpasta != "Operation - S.I.N. (2015-)" || us[1].subpasta != us[0].subpasta {
		t.Errorf("subpasta pelo título do pedido errada: %q / %q", us[0].subpasta, us[1].subpasta)
	}

	// Várias séries sem nome: cai em "HQ" em vez de subpasta vazia.
	us, err = montarUnidades(DownloadReq{Capitulos: []Capitulo{
		{ID: 1, Titulo: "A #1", Leitor: leitorA},
		{ID: 2, Titulo: "A #2", Leitor: leitorA},
	}})
	if err != nil || len(us) != 2 || us[0].subpasta != "HQ" || us[1].subpasta != "HQ" {
		t.Errorf("esperava subpasta HQ: %+v, err=%v", us, err)
	}
}
