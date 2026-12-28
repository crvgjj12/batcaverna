package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func paginaTeste(t *testing.T, ext string) paginaProcessada {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 120, 180))
	for y := 0; y < 180; y++ {
		for x := 0; x < 120; x++ {
			img.SetNRGBA(x, y, color.NRGBA{uint8(x * 2), uint8(y), 90, 255})
		}
	}
	var buf bytes.Buffer
	if ext == "jpg" {
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 82}); err != nil {
			t.Fatal(err)
		}
		return paginaProcessada{Bytes: buf.Bytes(), Ext: "jpg", Tipo: "image/jpeg", FpdfTipo: "JPG", Largura: 120, Altura: 180}
	}
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return paginaProcessada{Bytes: buf.Bytes(), Ext: "png", Tipo: "image/png", FpdfTipo: "PNG", Largura: 120, Altura: 180}
}

func TestNormalizarFormatoQualidade(t *testing.T) {
	for entrada, esperado := range map[string]string{"": formatoPDF, "PDF": formatoPDF, " Cbz ": formatoCBZ, "cbr": formatoCBR, "epub": formatoEPUB, "cbt": formatoCBT, "pasta": formatoPasta} {
		if got, err := normalizarFormato(entrada); err != nil || got != esperado {
			t.Errorf("formato %q: got %q, err %v", entrada, got, err)
		}
	}
	for _, ruim := range []string{"cb7", "cba", "docx"} {
		if _, err := normalizarFormato(ruim); err == nil {
			t.Errorf("formato %q devia falhar", ruim)
		}
	}
	for entrada, esperado := range map[string]string{"": qualidadeAlta, "alta": qualidadeAlta, "MEDIA": qualidadeMedia, "baixa": qualidadeBaixa} {
		if got, err := normalizarQualidade(entrada); err != nil || got != esperado {
			t.Errorf("qualidade %q: got %q, err %v", entrada, got, err)
		}
	}
	if _, err := normalizarQualidade("ultra"); err == nil {
		t.Error("qualidade inválida devia falhar")
	}
}

func TestPrepararPaginaQualidades(t *testing.T) {
	paginas := paginasBaixadas(t)
	if len(paginas) == 0 {
		t.Skip("sem páginas baixadas para testar qualidades")
	}
	origem, err := os.ReadFile(paginas[0])
	if err != nil {
		t.Fatal(err)
	}
	tamanhos := map[string]int{}
	for q, esperado := range map[string]struct {
		ext  string
		w, h int
	}{
		qualidadeAlta:  {"png", larguraPagina, alturaPagina},
		qualidadeMedia: {"jpg", 1400, 2152},
		qualidadeBaixa: {"jpg", 1000, 1538},
	} {
		p, err := prepararPagina(origem, q)
		if err != nil {
			t.Fatalf("qualidade %s: %v", q, err)
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(p.Bytes))
		if err != nil {
			t.Fatalf("qualidade %s: imagem inválida: %v", q, err)
		}
		if p.Ext != esperado.ext || cfg.Width != esperado.w || cfg.Height != esperado.h {
			t.Errorf("qualidade %s: obtido %s %dx%d, esperado %s %dx%d", q, p.Ext, cfg.Width, cfg.Height, esperado.ext, esperado.w, esperado.h)
		}
		tamanhos[q] = len(p.Bytes)
	}
	if !(tamanhos[qualidadeAlta] > tamanhos[qualidadeMedia] && tamanhos[qualidadeMedia] > tamanhos[qualidadeBaixa]) {
		t.Errorf("tamanhos fora de ordem (alta > média > baixa): %v", tamanhos)
	}
}

func TestEscritoresDeFormato(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "HQ Teste")
	paginas := []paginaProcessada{paginaTeste(t, "png"), paginaTeste(t, "jpg")}

	// CBZ
	z, err := novoEscritorZip(base, ".cbz")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paginas {
		if err := z.adicionar(p); err != nil {
			t.Fatal(err)
		}
	}
	cbz, err := z.finalizar()
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(cbz)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	if len(zr.File) != 2 || zr.File[0].Name != "p001.png" || zr.File[1].Name != "p002.jpg" {
		t.Fatalf("entradas CBZ inesperadas: %+v", zr.File)
	}
	for i, f := range zr.File {
		if f.Method != zip.Store {
			t.Errorf("CBZ %s devia ficar sem compressão", f.Name)
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		got, _ := io.ReadAll(rc)
		rc.Close()
		if !bytes.Equal(got, paginas[i].Bytes) {
			t.Errorf("CBZ %s com bytes diferentes", f.Name)
		}
	}

	// CBT (TAR)
	tw, err := novoEscritorTar(base)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paginas {
		if err := tw.adicionar(p); err != nil {
			t.Fatal(err)
		}
	}
	cbt, err := tw.finalizar()
	if err != nil {
		t.Fatal(err)
	}
	tf, err := os.Open(cbt)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(tf)
	var nomes []string
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		nomes = append(nomes, h.Name)
	}
	tf.Close()
	if strings.Join(nomes, ",") != "p001.png,p002.jpg" {
		t.Errorf("entradas CBT inesperadas: %v", nomes)
	}

	// EPUB de layout fixo
	q, _ := especificacaoQualidade(qualidadeAlta)
	ep, err := novoEscritorEPUB(base, "HQ & <Teste>", q)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paginas {
		if err := ep.adicionar(p); err != nil {
			t.Fatal(err)
		}
	}
	epub, err := ep.finalizar()
	if err != nil {
		t.Fatal(err)
	}
	er, err := zip.OpenReader(epub)
	if err != nil {
		t.Fatal(err)
	}
	defer er.Close()
	if len(er.File) == 0 || er.File[0].Name != "mimetype" || er.File[0].Method != zip.Store {
		t.Fatalf("EPUB devia começar com mimetype sem compressão: %+v", er.File)
	}
	conteudo := map[string]string{}
	for _, f := range er.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		conteudo[f.Name] = string(b)
	}
	if conteudo["mimetype"] != "application/epub+zip" {
		t.Errorf("mimetype errado: %q", conteudo["mimetype"])
	}
	opf := conteudo["OEBPS/content.opf"]
	if !strings.Contains(opf, "rendition:layout\">pre-paginated") || !strings.Contains(opf, "HQ &amp; &lt;Teste&gt;") || !strings.Contains(opf, "page-p001") {
		t.Errorf("OPF inesperado: %s", opf)
	}
	if _, ok := conteudo["OEBPS/pages/p001.xhtml"]; !ok {
		t.Error("EPUB sem página p001.xhtml")
	}
	if _, ok := conteudo["OEBPS/images/p001.png"]; !ok {
		t.Error("EPUB sem imagem p001.png")
	}

	// PDF
	pw := novoEscritorPDF(base, "HQ Teste")
	for _, p := range paginas {
		if err := pw.adicionar(p); err != nil {
			t.Fatal(err)
		}
	}
	pdf, err := pw.finalizar()
	if err != nil {
		t.Fatal(err)
	}
	pdfBytes, err := os.ReadFile(pdf)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(pdfBytes, []byte("%PDF-")) || len(pdfBytes) < 500 {
		t.Errorf("PDF inválido (%d bytes)", len(pdfBytes))
	}

	// Pasta de imagens soltas
	sp, err := novoEscritorPasta(base)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paginas {
		if err := sp.adicionar(p); err != nil {
			t.Fatal(err)
		}
	}
	pasta, err := sp.finalizar()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(pasta, string(os.PathSeparator)) {
		t.Errorf("pasta devia terminar com separador: %q", pasta)
	}
	for _, nome := range []string{"p001.png", "p002.jpg"} {
		if _, err := os.Stat(filepath.Join(pasta, nome)); err != nil {
			t.Errorf("pasta sem %s: %v", nome, err)
		}
	}

	// CBR (RAR) só quando o WinRAR está instalado
	if caminhoRar() == "" {
		t.Log("WinRAR ausente; CBR não testado")
	} else {
		cw, err := novoEscritorCBR(base)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range paginas {
			if err := cw.adicionar(p); err != nil {
				t.Fatal(err)
			}
		}
		cbr, err := cw.finalizar()
		if err != nil {
			t.Fatalf("CBR falhou: %v", err)
		}
		cbrBytes, err := os.ReadFile(cbr)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.HasPrefix(cbrBytes, []byte("Rar!")) {
			t.Error("CBR gerado não tem assinatura RAR")
		}
	}
}
