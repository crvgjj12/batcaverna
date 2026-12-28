package main

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"math"

	"github.com/disintegration/imaging"
	"golang.org/x/image/webp"
)

const (
	larguraPagina = 1988
	alturaPagina  = 3056
)

func tomCinza(r, g, b uint8) uint8 {
	return uint8((299*int(r) + 587*int(g) + 114*int(b) + 500) / 1000)
}

// prepararPagina recebe o arquivo original (webp/jpg/png), limpa banner e
// margens, monta a página em 1988x3056 e entrega na qualidade pedida:
// alta = PNG sem perdas; media/baixa = JPEG em resolução menor.
func prepararPagina(corpo []byte, qualidade string) (paginaProcessada, error) {
	q, err := especificacaoQualidade(qualidade)
	if err != nil {
		return paginaProcessada{}, err
	}
	img, err := decodificar(corpo)
	if err != nil {
		return paginaProcessada{}, err
	}
	img = removerBanner(img)
	img = apararMargens(img)
	out := nitidez(montarPagina(img))

	if q.Largura != larguraPagina || q.Altura != alturaPagina {
		out = imaging.Resize(out, q.Largura, q.Altura, imaging.Lanczos)
	}

	var buf bytes.Buffer
	if q.JPEGQualidade == 0 {
		enc := png.Encoder{CompressionLevel: png.DefaultCompression}
		if err := enc.Encode(&buf, out); err != nil {
			return paginaProcessada{}, err
		}
		return paginaProcessada{Bytes: buf.Bytes(), Ext: "png", Tipo: "image/png", FpdfTipo: "PNG", Largura: q.Largura, Altura: q.Altura}, nil
	}
	if err := jpeg.Encode(&buf, out, &jpeg.Options{Quality: q.JPEGQualidade}); err != nil {
		return paginaProcessada{}, err
	}
	return paginaProcessada{Bytes: buf.Bytes(), Ext: "jpg", Tipo: "image/jpeg", FpdfTipo: "JPG", Largura: q.Largura, Altura: q.Altura}, nil
}

// prepararPNG é o atalho de alta qualidade (o mesmo PNG 1988x3056 de antes).
func prepararPNG(corpo []byte) ([]byte, error) {
	p, err := prepararPagina(corpo, qualidadeAlta)
	if err != nil {
		return nil, err
	}
	return p.Bytes, nil
}

// decodificar usa o decoder WebP da x/image e converte o YCbCr "studio swing"
// (Y 16..235) que ele devolve para RGB de verdade. O image.Decode/imaging
// tratam esse YCbCr como full-range e deixam o branco cinza (235), o que
// quebrava a detecção de margem branca. JPEG/PNG seguem pelo imaging.Decode.
func decodificar(corpo []byte) (image.Image, error) {
	if len(corpo) >= 12 && string(corpo[:4]) == "RIFF" && string(corpo[8:12]) == "WEBP" {
		im, err := webp.Decode(bytes.NewReader(corpo))
		if err != nil {
			return nil, err
		}
		if out := webpParaRGB(im); out != nil {
			return out, nil
		}
		return im, nil
	}
	return imaging.Decode(bytes.NewReader(corpo))
}

func yuvParaRGB(y, cb, cr uint8) (uint8, uint8, uint8) {
	luma := max(0, int(y)-16)
	cbi := int(cb) - 128
	cri := int(cr) - 128
	clamp := func(v int) uint8 { return uint8(min(max(v, 0), 255)) }
	r := (298*luma + 409*cri + 128) >> 8
	g := (298*luma - 100*cbi - 208*cri + 128) >> 8
	b := (298*luma + 516*cbi + 128) >> 8
	return clamp(r), clamp(g), clamp(b)
}

func webpParaRGB(im image.Image) *image.NRGBA {
	var ycc *image.YCbCr
	var alpha *image.NYCbCrA
	switch m := im.(type) {
	case *image.YCbCr:
		ycc = m
	case *image.NYCbCrA:
		ycc = &m.YCbCr
		alpha = m
	default:
		return nil
	}
	w, h := ycc.Rect.Dx(), ycc.Rect.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		sy := ycc.Rect.Min.Y + y
		for x := 0; x < w; x++ {
			sx := ycc.Rect.Min.X + x
			yi := ycc.YOffset(sx, sy)
			ci := ycc.COffset(sx, sy)
			r, g, b := yuvParaRGB(ycc.Y[yi], ycc.Cb[ci], ycc.Cr[ci])
			i := dst.PixOffset(x, y)
			dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2], dst.Pix[i+3] = r, g, b, 255
			if alpha != nil {
				dst.Pix[i+3] = alpha.A[alpha.AOffset(sx, sy)]
			}
		}
	}
	return dst
}

// removerBanner acha, no rodapé, a faixa preta do banner com o texto branco
// centralizado ("Read more FREE comics on ReadComicOnline") e corta a faixa
// inteira (padding de 14px acima do texto + texto + padding inferior). Nas
// paginas do teste o corte devolve a proporção original da pagina (1008x1550).
func removerBanner(img image.Image) image.Image {
	n := imaging.Clone(img)
	w, h := n.Bounds().Dx(), n.Bounds().Dy()
	banda := min(h/7, 220)
	if banda < 40 || w < 100 {
		return n
	}
	topo := h - banda
	escuros := make([]float64, banda)
	claros := make([]float64, banda)
	for y := topo; y < h; y++ {
		dk, br := 0, 0
		for x := 0; x < w; x++ {
			i := n.PixOffset(x, y)
			v := tomCinza(n.Pix[i], n.Pix[i+1], n.Pix[i+2])
			if v < 80 {
				dk++
			}
			if v > 170 {
				br++
			}
		}
		escuros[y-topo] = float64(dk) / float64(w)
		claros[y-topo] = float64(br) / float64(w)
	}
	frac := func(y int) (float64, float64) {
		if y < topo || y >= h {
			return 0, 0
		}
		return escuros[y-topo], claros[y-topo]
	}
	ePreto := func(y int) bool {
		dk, br := frac(y)
		return dk >= 0.995 && br <= 0.004
	}
	y := h - 1
	for y >= topo && ePreto(y) {
		y--
	}
	b0 := y + 1
	if h-b0 < 8 {
		return n
	}
	t1 := b0 - 1
	y = t1
	for y >= topo && t1-y < 40 {
		dk, br := frac(y)
		if ePreto(y) || dk < 0.45 || br > 0.5 {
			break
		}
		y--
	}
	t0 := y + 1
	th := t1 - t0 + 1
	if th < 10 || th > 30 {
		return n
	}
	x0, x1, clarosTotal := w, -1, 0
	for yy := t0; yy <= t1; yy++ {
		for xx := 0; xx < w; xx++ {
			i := n.PixOffset(xx, yy)
			if tomCinza(n.Pix[i], n.Pix[i+1], n.Pix[i+2]) > 170 {
				clarosTotal++
				if xx < x0 {
					x0 = xx
				}
				if xx > x1 {
					x1 = xx
				}
			}
		}
	}
	if x1 < 0 {
		return n
	}
	bw := float64(x1 - x0 + 1)
	centro := float64(x0+x1) / 2
	if bw < 0.5*float64(w) || bw > 0.9*float64(w) || math.Abs(centro-float64(w)/2) > 0.03*float64(w) {
		return n
	}
	densidade := float64(clarosTotal) / float64(w*th)
	if densidade < 0.03 || densidade > 0.35 {
		return n
	}
	run := 0
	for yy := t0 - 1; yy >= topo && run < 14 && ePreto(yy); yy-- {
		run++
	}
	if run < 10 {
		return n
	}
	cortar := t0 - min(14, run)
	return imaging.Crop(n, image.Rect(0, 0, w, cortar))
}

// apararMargens e o porte fiel de aparar_margens() do baixar_reader.py:
// faixa clara = quase toda clara (tolerados <= 3% de pixels escuros), limite 1/8
// por lado, e nao apara se o resultado ficar menor que 60% nas duas dimensoes.
func apararMargens(img image.Image) image.Image {
	n := imaging.Clone(img)
	w, h := n.Bounds().Dx(), n.Bounds().Dy()
	cinza := make([]uint8, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := n.PixOffset(x, y)
			cinza[y*w+x] = tomCinza(n.Pix[i], n.Pix[i+1], n.Pix[i+2])
		}
	}
	limitePixels := func(comprimento int) int {
		l := int(math.Round(float64(comprimento) * 0.03))
		if l < 2 {
			l = 2
		}
		return l
	}
	linhaClara := func(y, x0, x1 int) bool {
		escuros := 0
		for x := x0; x < x1; x++ {
			if cinza[y*w+x] < 235 {
				escuros++
			}
		}
		return escuros <= limitePixels(x1-x0)
	}
	colunaClara := func(x, y0, y1 int) bool {
		escuros := 0
		for y := y0; y < y1; y++ {
			if cinza[y*w+x] < 235 {
				escuros++
			}
		}
		return escuros <= limitePixels(y1-y0)
	}
	limiteY, limiteX := h/8, w/8
	topo := 0
	for topo < limiteY && linhaClara(topo, 0, w) {
		topo++
	}
	base := h
	for h-base < limiteY && linhaClara(base-1, 0, w) {
		base--
	}
	esq := 0
	for esq < limiteX && colunaClara(esq, 0, h) {
		esq++
	}
	dir := w
	for w-dir < limiteX && colunaClara(dir-1, 0, h) {
		dir--
	}
	if float64(dir-esq) < float64(w)*0.6 || float64(base-topo) < float64(h)*0.6 {
		return n
	}
	if esq == 0 && topo == 0 && dir == w && base == h {
		return n
	}
	return imaging.Crop(n, image.Rect(esq, topo, dir, base))
}

// montarPagina: retrato -> Lanczos direto para 1988x3056; paisagem -> fundo
// desfocado/escurecido (Gaussian 40, brilho 0.55) + frente ajustada na largura.
func montarPagina(img image.Image) *image.NRGBA {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if w > h {
		escala := math.Max(float64(larguraPagina)/float64(w), float64(alturaPagina)/float64(h))
		bw := int(math.Round(float64(w) * escala))
		bh := int(math.Round(float64(h) * escala))
		tela := imaging.Resize(img, bw, bh, imaging.Lanczos)
		x := (bw - larguraPagina) / 2
		yy := (bh - alturaPagina) / 2
		tela = imaging.Crop(tela, image.Rect(x, yy, x+larguraPagina, yy+alturaPagina))
		tela = multiplicarBrilho(imaging.Blur(tela, 40), 0.55)
		altura := int(math.Round(float64(h) * float64(larguraPagina) / float64(w)))
		frente := imaging.Resize(img, larguraPagina, altura, imaging.Lanczos)
		return imaging.Paste(tela, frente, image.Pt(0, (alturaPagina-altura)/2))
	}
	return imaging.Resize(img, larguraPagina, alturaPagina, imaging.Lanczos)
}

// multiplicarBrilho escurece proporcionalmente (como ImageEnhance.Brightness);
// o AdjustBrightness do imaging soma um deslocamento e deixava o fundo preto.
func multiplicarBrilho(img *image.NRGBA, fator float64) *image.NRGBA {
	out := imaging.Clone(img)
	for y := 0; y < out.Bounds().Dy(); y++ {
		for x := 0; x < out.Bounds().Dx(); x++ {
			i := out.PixOffset(x, y)
			for c := 0; c < 3; c++ {
				out.Pix[i+c] = uint8(min(max(int(math.Round(float64(out.Pix[i+c])*fator)), 0), 255))
			}
		}
	}
	return out
}

// nitidez aplica UnsharpMask(radius=1.5, percent=70, threshold=2) como o PIL.
func nitidez(img *image.NRGBA) *image.NRGBA {
	borrada := imaging.Blur(img, 1.5)
	src := imaging.Clone(img)
	b := src.Bounds()
	out := image.NewNRGBA(b)
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			i := src.PixOffset(x, y)
			j := borrada.PixOffset(x, y)
			for c := 0; c < 3; c++ {
				o := int(src.Pix[i+c])
				bl := int(borrada.Pix[j+c])
				d := o - bl
				v := o
				if d > 2 || d < -2 {
					v = o + int(math.Round(0.70*float64(d)))
				}
				out.Pix[i+c] = uint8(min(max(v, 0), 255))
			}
			out.Pix[i+3] = 255
		}
	}
	return out
}

var errSemPaginas = errors.New("nenhuma pagina baixada")
