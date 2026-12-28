package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
)

const (
	formatoPDF   = "pdf"
	formatoCBZ   = "cbz"
	formatoCBR   = "cbr"
	formatoEPUB  = "epub"
	formatoCBT   = "cbt"
	formatoPasta = "pasta"

	qualidadeAlta  = "alta"
	qualidadeMedia = "media"
	qualidadeBaixa = "baixa"
)

func normalizarFormato(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", formatoPDF:
		return formatoPDF, nil
	case formatoCBZ:
		return formatoCBZ, nil
	case formatoCBR:
		return formatoCBR, nil
	case formatoEPUB:
		return formatoEPUB, nil
	case formatoCBT:
		return formatoCBT, nil
	case formatoPasta:
		return formatoPasta, nil
	default:
		return "", fmt.Errorf("formato inválido: %q (use pdf, cbz, cbr, epub, cbt ou pasta)", s)
	}
}

func normalizarQualidade(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", qualidadeAlta:
		return qualidadeAlta, nil
	case qualidadeMedia:
		return qualidadeMedia, nil
	case qualidadeBaixa:
		return qualidadeBaixa, nil
	default:
		return "", fmt.Errorf("qualidade inválida: %q (use alta, media ou baixa)", s)
	}
}

type especQualidade struct {
	Largura       int
	Altura        int
	JPEGQualidade int // 0 = PNG sem perdas
}

func especificacaoQualidade(q string) (especQualidade, error) {
	switch q {
	case "", qualidadeAlta:
		return especQualidade{Largura: larguraPagina, Altura: alturaPagina}, nil
	case qualidadeMedia:
		return especQualidade{Largura: 1400, Altura: 2152, JPEGQualidade: 88}, nil
	case qualidadeBaixa:
		return especQualidade{Largura: 1000, Altura: 1538, JPEGQualidade: 75}, nil
	default:
		return especQualidade{}, fmt.Errorf("qualidade inválida: %q", q)
	}
}

// paginaProcessada é uma página pronta para entrar em qualquer formato de saída.
type paginaProcessada struct {
	Bytes    []byte
	Ext      string // png | jpg
	Tipo     string // image/png | image/jpeg
	FpdfTipo string // PNG | JPG
	Largura  int
	Altura   int
}

type escritorSaida interface {
	adicionar(p paginaProcessada) error
	finalizar() (string, error)
	abortar()
}

func extensaoFormato(formato string) string {
	switch formato {
	case formatoPDF:
		return ".pdf"
	case formatoCBZ:
		return ".cbz"
	case formatoCBR:
		return ".cbr"
	case formatoEPUB:
		return ".epub"
	case formatoCBT:
		return ".cbt"
	default:
		return ""
	}
}

func substituirArquivo(tmp, alvo string) error {
	_ = os.Remove(alvo)
	if err := os.Rename(tmp, alvo); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func arquivosZipAdicionar(zw *zip.Writer, nome string, metodo uint16, dados []byte) error {
	h := &zip.FileHeader{Name: nome, Method: metodo, Modified: time.Now()}
	w, err := zw.CreateHeader(h)
	if err != nil {
		return err
	}
	_, err = w.Write(dados)
	return err
}

// ---- PDF ----

type escritorPDF struct {
	pdf  *fpdf.Fpdf
	tmp  string
	alvo string
	n    int
}

func novoEscritorPDF(base, titulo string) *escritorPDF {
	alvo := base + ".pdf"
	pdf := fpdf.New("P", "pt", "A4", "")
	pdf.SetMargins(0, 0, 0)
	pdf.SetAutoPageBreak(false, 0)
	pdf.SetTitle(titulo, true)
	pdf.SetCreator("downloader_batcave", true)
	return &escritorPDF{pdf: pdf, tmp: alvo + ".tmp", alvo: alvo}
}

func (w *escritorPDF) adicionar(p paginaProcessada) error {
	w.n++
	nome := fmt.Sprintf("p%03d.%s", w.n, p.Ext)
	opt := fpdf.ImageOptions{ImageType: p.FpdfTipo}
	w.pdf.RegisterImageOptionsReader(nome, opt, bytes.NewReader(p.Bytes))
	if err := w.pdf.Error(); err != nil {
		return err
	}
	w.pdf.AddPageFormat("P", fpdf.SizeType{Wd: float64(p.Largura), Ht: float64(p.Altura)})
	w.pdf.ImageOptions(nome, 0, 0, float64(p.Largura), float64(p.Altura), false, opt, 0, "")
	return w.pdf.Error()
}

func (w *escritorPDF) finalizar() (string, error) {
	if err := w.pdf.OutputFileAndClose(w.tmp); err != nil {
		_ = os.Remove(w.tmp)
		return "", err
	}
	if err := substituirArquivo(w.tmp, w.alvo); err != nil {
		return "", err
	}
	return w.alvo, nil
}

func (w *escritorPDF) abortar() { _ = os.Remove(w.tmp) }

// ---- CBZ (ZIP de imagens) ----

type escritorZip struct {
	f    *os.File
	zw   *zip.Writer
	tmp  string
	alvo string
	n    int
}

func novoEscritorZip(base, ext string) (*escritorZip, error) {
	alvo := base + ext
	tmp := alvo + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return nil, err
	}
	return &escritorZip{f: f, zw: zip.NewWriter(f), tmp: tmp, alvo: alvo}, nil
}

func (w *escritorZip) adicionar(p paginaProcessada) error {
	w.n++
	nome := fmt.Sprintf("p%03d.%s", w.n, p.Ext)
	return arquivosZipAdicionar(w.zw, nome, zip.Store, p.Bytes)
}

func (w *escritorZip) finalizar() (string, error) {
	if err := w.zw.Close(); err != nil {
		_ = w.f.Close()
		_ = os.Remove(w.tmp)
		return "", err
	}
	if err := w.f.Close(); err != nil {
		_ = os.Remove(w.tmp)
		return "", err
	}
	if err := substituirArquivo(w.tmp, w.alvo); err != nil {
		return "", err
	}
	return w.alvo, nil
}

func (w *escritorZip) abortar() {
	_ = w.zw.Close()
	_ = w.f.Close()
	_ = os.Remove(w.tmp)
}

// ---- CBT (TAR de imagens) ----

type escritorTar struct {
	f    *os.File
	tw   *tar.Writer
	tmp  string
	alvo string
	n    int
}

func novoEscritorTar(base string) (*escritorTar, error) {
	alvo := base + ".cbt"
	tmp := alvo + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return nil, err
	}
	return &escritorTar{f: f, tw: tar.NewWriter(f), tmp: tmp, alvo: alvo}, nil
}

func (w *escritorTar) adicionar(p paginaProcessada) error {
	w.n++
	nome := fmt.Sprintf("p%03d.%s", w.n, p.Ext)
	h := &tar.Header{Name: nome, Mode: 0o644, Size: int64(len(p.Bytes)), ModTime: time.Now()}
	if err := w.tw.WriteHeader(h); err != nil {
		return err
	}
	_, err := w.tw.Write(p.Bytes)
	return err
}

func (w *escritorTar) finalizar() (string, error) {
	if err := w.tw.Close(); err != nil {
		_ = w.f.Close()
		_ = os.Remove(w.tmp)
		return "", err
	}
	if err := w.f.Close(); err != nil {
		_ = os.Remove(w.tmp)
		return "", err
	}
	if err := substituirArquivo(w.tmp, w.alvo); err != nil {
		return "", err
	}
	return w.alvo, nil
}

func (w *escritorTar) abortar() {
	_ = w.tw.Close()
	_ = w.f.Close()
	_ = os.Remove(w.tmp)
}

// ---- CBR (RAR via WinRAR) ----

func caminhoRar() string {
	if v := strings.TrimSpace(os.Getenv("BATCAVE_RAR")); v != "" && fileExists(v) {
		return v
	}
	if p, err := exec.LookPath("Rar.exe"); err == nil {
		return p
	}
	for _, dir := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")} {
		if dir == "" {
			continue
		}
		p := filepath.Join(dir, "WinRAR", "Rar.exe")
		if fileExists(p) {
			return p
		}
	}
	return ""
}

type escritorCBR struct {
	tmpDir   string
	alvo     string
	arquivos []string
	n        int
}

func novoEscritorCBR(base string) (*escritorCBR, error) {
	if caminhoRar() == "" {
		return nil, fmt.Errorf("CBR precisa do WinRAR (Rar.exe) instalado; use CBZ ou outro formato")
	}
	tmpDir, err := os.MkdirTemp(filepath.Dir(base), ".batcave-cbr-*")
	if err != nil {
		return nil, err
	}
	return &escritorCBR{tmpDir: tmpDir, alvo: base + ".cbr"}, nil
}

func (w *escritorCBR) adicionar(p paginaProcessada) error {
	w.n++
	nome := fmt.Sprintf("p%03d.%s", w.n, p.Ext)
	if err := os.WriteFile(filepath.Join(w.tmpDir, nome), p.Bytes, 0o644); err != nil {
		return err
	}
	w.arquivos = append(w.arquivos, nome)
	return nil
}

func (w *escritorCBR) finalizar() (string, error) {
	rar := caminhoRar()
	if rar == "" {
		return "", fmt.Errorf("WinRAR (Rar.exe) não encontrado")
	}
	args := append([]string{"a", "-m3", "-ep1", "-idq", "-y", "volume.rar"}, w.arquivos...)
	cmd := exec.Command(rar, args...)
	cmd.Dir = w.tmpDir
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("Rar falhou: %v (%s)", err, strings.TrimSpace(string(out)))
	}
	tmpRar := filepath.Join(w.tmpDir, "volume.rar")
	if err := substituirArquivo(tmpRar, w.alvo); err != nil {
		return "", err
	}
	_ = os.RemoveAll(w.tmpDir)
	return w.alvo, nil
}

func (w *escritorCBR) abortar() { _ = os.RemoveAll(w.tmpDir) }

// ---- Pasta de imagens soltas ----

type escritorPasta struct {
	tmp  string
	alvo string
	n    int
}

func novoEscritorPasta(base string) (*escritorPasta, error) {
	tmp := base + ".tmp"
	_ = os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return nil, err
	}
	return &escritorPasta{tmp: tmp, alvo: base}, nil
}

func (w *escritorPasta) adicionar(p paginaProcessada) error {
	w.n++
	nome := fmt.Sprintf("p%03d.%s", w.n, p.Ext)
	return os.WriteFile(filepath.Join(w.tmp, nome), p.Bytes, 0o644)
}

func (w *escritorPasta) finalizar() (string, error) {
	if err := os.RemoveAll(w.alvo); err != nil {
		return "", err
	}
	if err := os.Rename(w.tmp, w.alvo); err != nil {
		return "", err
	}
	return w.alvo + string(os.PathSeparator), nil
}

func (w *escritorPasta) abortar() { _ = os.RemoveAll(w.tmp) }

// ---- EPUB de layout fixo ----

type paginaEPUB struct {
	base  string
	ext   string
	media string
}

type escritorEPUB struct {
	f       *os.File
	zw      *zip.Writer
	tmp     string
	alvo    string
	titulo  string
	q       especQualidade
	paginas []paginaEPUB
	n       int
}

const cssEPUB = `html,body{margin:0;padding:0;width:100%;height:100%;overflow:hidden;background:#000}
img{display:block;width:100%;height:100%;object-fit:contain}
`

func novoEscritorEPUB(base, titulo string, q especQualidade) (*escritorEPUB, error) {
	alvo := base + ".epub"
	tmp := alvo + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return nil, err
	}
	zw := zip.NewWriter(f)
	// O mimetype precisa ser a primeira entrada e ficar sem compressão.
	if err := arquivosZipAdicionar(zw, "mimetype", zip.Store, []byte("application/epub+zip")); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return nil, err
	}
	container := `<?xml version="1.0" encoding="utf-8"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`
	if err := arquivosZipAdicionar(zw, "META-INF/container.xml", zip.Deflate, []byte(container)); err != nil {
		_ = zw.Close()
		_ = f.Close()
		_ = os.Remove(tmp)
		return nil, err
	}
	return &escritorEPUB{f: f, zw: zw, tmp: tmp, alvo: alvo, titulo: titulo, q: q}, nil
}

func (w *escritorEPUB) adicionar(p paginaProcessada) error {
	w.n++
	base := fmt.Sprintf("p%03d", w.n)
	media := "image/png"
	if p.Ext == "jpg" {
		media = "image/jpeg"
	}
	if err := arquivosZipAdicionar(w.zw, "OEBPS/images/"+base+"."+p.Ext, zip.Store, p.Bytes); err != nil {
		return err
	}
	page := fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml" xml:lang="pt-BR" lang="pt-BR">
<head>
<meta charset="utf-8"/>
<meta name="viewport" content="width=%d, height=%d"/>
<title>Página %d</title>
<link rel="stylesheet" type="text/css" href="../styles.css"/>
</head>
<body>
<img src="../images/%s.%s" alt="Página %d"/>
</body>
</html>`, w.q.Largura, w.q.Altura, w.n, base, p.Ext, w.n)
	if err := arquivosZipAdicionar(w.zw, "OEBPS/pages/"+base+".xhtml", zip.Deflate, []byte(page)); err != nil {
		return err
	}
	w.paginas = append(w.paginas, paginaEPUB{base: base, ext: p.Ext, media: media})
	return nil
}

func (w *escritorEPUB) finalizar() (string, error) {
	if err := arquivosZipAdicionar(w.zw, "OEBPS/styles.css", zip.Deflate, []byte(cssEPUB)); err != nil {
		return "", err
	}
	var nav, manifest, spine strings.Builder
	for i, p := range w.paginas {
		href := "pages/" + p.base + ".xhtml"
		fmt.Fprintf(&nav, "<li><a href=\"%s\">Página %d</a></li>\n", href, i+1)
		fmt.Fprintf(&manifest, "    <item id=\"page-%s\" href=\"%s\" media-type=\"application/xhtml+xml\"/>\n", p.base, href)
		fmt.Fprintf(&manifest, "    <item id=\"img-%s\" href=\"images/%s.%s\" media-type=\"%s\"/>\n", p.base, p.base, p.ext, p.media)
		fmt.Fprintf(&spine, "    <itemref idref=\"page-%s\"/>\n", p.base)
	}
	navXHTML := fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<!DOCTYPE html>
<html xmlns="http://www.w3.org/1999/xhtml" xmlns:epub="http://www.idpf.org/2007/ops" xml:lang="pt-BR" lang="pt-BR">
<head><meta charset="utf-8"/><title>Sumário</title></head>
<body>
<nav epub:type="toc" id="toc">
<h1>Sumário</h1>
<ol>
%s</ol>
</nav>
</body>
</html>`, nav.String())
	if err := arquivosZipAdicionar(w.zw, "OEBPS/nav.xhtml", zip.Deflate, []byte(navXHTML)); err != nil {
		return "", err
	}
	identificador := fmt.Sprintf("urn:batcave:%d", time.Now().UnixNano())
	modificado := time.Now().UTC().Format("2006-01-02T15:04:05Z")
	opf := fmt.Sprintf(`<?xml version="1.0" encoding="utf-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="pub-id" prefix="rendition: http://www.idpf.org/vocab/rendition/#">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:identifier id="pub-id">%s</dc:identifier>
    <dc:title>%s</dc:title>
    <dc:language>pt-BR</dc:language>
    <meta property="dcterms:modified">%s</meta>
    <meta property="rendition:layout">pre-paginated</meta>
    <meta property="rendition:spread">none</meta>
  </metadata>
  <manifest>
    <item id="nav" href="nav.xhtml" media-type="application/xhtml+xml" properties="nav"/>
    <item id="css" href="styles.css" media-type="text/css"/>
%s  </manifest>
  <spine page-progression-direction="ltr">
%s  </spine>
</package>`, identificador, html.EscapeString(w.titulo), modificado, manifest.String(), spine.String())
	if err := arquivosZipAdicionar(w.zw, "OEBPS/content.opf", zip.Deflate, []byte(opf)); err != nil {
		return "", err
	}
	if err := w.zw.Close(); err != nil {
		_ = w.f.Close()
		_ = os.Remove(w.tmp)
		return "", err
	}
	if err := w.f.Close(); err != nil {
		_ = os.Remove(w.tmp)
		return "", err
	}
	if err := substituirArquivo(w.tmp, w.alvo); err != nil {
		return "", err
	}
	return w.alvo, nil
}

func (w *escritorEPUB) abortar() {
	_ = w.zw.Close()
	_ = w.f.Close()
	_ = os.Remove(w.tmp)
}

func novoEscritor(formato, base, titulo string, q especQualidade) (escritorSaida, error) {
	switch formato {
	case formatoPDF:
		return novoEscritorPDF(base, titulo), nil
	case formatoCBZ:
		return novoEscritorZip(base, ".cbz")
	case formatoCBR:
		return novoEscritorCBR(base)
	case formatoEPUB:
		return novoEscritorEPUB(base, titulo, q)
	case formatoCBT:
		return novoEscritorTar(base)
	case formatoPasta:
		return novoEscritorPasta(base)
	default:
		return nil, fmt.Errorf("formato inválido: %q", formato)
	}
}

// gerarArquivo baixa cada imagem do capítulo pela aba do Chrome, prepara a
// página na qualidade escolhida e grava no formato pedido.
func gerarArquivo(j *Job, n *navegador, titulo, readerURL, caminhoBase string, imagens []string, formato, qualidade string) (int, string, error) {
	q, err := especificacaoQualidade(qualidade)
	if err != nil {
		return 0, "", err
	}
	w, err := novoEscritor(formato, caminhoBase, titulo, q)
	if err != nil {
		return 0, "", err
	}
	concluido := false
	defer func() {
		if !concluido {
			w.abortar()
		}
	}()

	imgAba := n.novaAba()
	defer imgAba.cancel()
	if err := imgAba.preparar(); err != nil {
		return 0, "", err
	}

	ok, falhas := 0, 0
	total := len(imagens)
	for i, u := range imagens {
		j.progresso(float64(i)/float64(total), fmt.Sprintf("página %d de %d", i+1, total))
		var corpo []byte
		var err error
		for tentativa := 0; tentativa < 2; tentativa++ {
			corpo, err = imgAba.baixarBytes(u, readerURL)
			if err == nil {
				break
			}
		}
		if err != nil {
			falhas++
			j.logf("[%d/%d] ignorada: %v", i+1, len(imagens), err)
			continue
		}
		p, err := prepararPagina(corpo, qualidade)
		if err != nil {
			falhas++
			j.logf("[%d/%d] ignorada: imagem inválida (%v)", i+1, len(imagens), err)
			continue
		}
		if err := w.adicionar(p); err != nil {
			return 0, "", err
		}
		ok++
		j.progresso(float64(i+1)/float64(total), fmt.Sprintf("página %d de %d", i+1, total))
		j.logf("[%d/%d] página %d pronta (%d KB)", i+1, total, ok, len(corpo)/1024)
	}
	if falhas > 0 {
		j.logf("%d imagem(ns) ignorada(s) neste capítulo", falhas)
	}
	if ok == 0 {
		return 0, "", errSemPaginas
	}
	saida, err := w.finalizar()
	if err != nil {
		return 0, "", err
	}
	concluido = true
	return ok, saida, nil
}
