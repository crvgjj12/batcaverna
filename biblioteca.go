package main

import (
	"archive/tar"
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type ItemBiblioteca struct {
	Arquivo    string  `json:"arquivo"`
	Nome       string  `json:"nome"`
	Serie      string  `json:"serie"`
	Formato    string  `json:"formato"`
	TamanhoMB  float64 `json:"tamanhoMB"`
	Ptbr       bool    `json:"ptbr"`
	Modificado int64   `json:"modificado"`
}

type BibliotecaResp struct {
	Itens []ItemBiblioteca `json:"itens"`
	Pasta string           `json:"pasta"`
}

type EstadoResp struct {
	Pasta           string `json:"pasta"`
	PastaExibicao   string `json:"pastaExibicao"`
	LivreBytes      uint64 `json:"livreBytes"`
	TotalBytes      uint64 `json:"totalBytes"`
	ItensBiblioteca int    `json:"itensBiblioteca"`
}

var (
	rePtbr       = regexp.MustCompile(`(?i)\s*\[\s*pt[-\s]?br\s*\]\s*`)
	reFaixaNome  = regexp.MustCompile(`(?i)\s*\(p\.\s*\d+(?:\s*-\s*\d+)?\)\s*$`)
	reNumeroNome = regexp.MustCompile(`(?i)\s+(?:#\s*\d+|issue\s*#?\s*\d+|n[ºo°]\s*\d+)\b.*$`)
)

func extensaoSuportada(nome string) bool {
	switch strings.ToLower(filepath.Ext(nome)) {
	case ".pdf", ".cbz", ".cbr", ".epub", ".cbt":
		return true
	}
	return false
}

func ehImagem(nome string) bool {
	switch strings.ToLower(filepath.Ext(nome)) {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".bmp", ".avif":
		return true
	}
	return false
}

func limparNomePtbr(stem string) (string, bool) {
	ptbr := rePtbr.MatchString(stem)
	limpo := strings.TrimSpace(rePtbr.ReplaceAllString(stem, " "))
	limpo = strings.TrimSpace(reFaixaNome.ReplaceAllString(limpo, ""))
	if limpo == "" {
		limpo = strings.TrimSpace(stem)
	}
	return limpo, ptbr
}

func serieDoArquivo(nomeLimpo string) string {
	s := strings.TrimSpace(reNumeroNome.ReplaceAllString(nomeLimpo, ""))
	s = strings.TrimRight(s, " -–—:")
	if s == "" {
		return nomeLimpo
	}
	return s
}

func tamanhoPastaMB(dir string) (float64, int) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return 0, 0
	}
	var total int64
	n := 0
	for _, e := range ents {
		if e.IsDir() || !ehImagem(e.Name()) {
			continue
		}
		if info, err := e.Info(); err == nil {
			total += info.Size()
			n++
		}
	}
	return math.Round(float64(total)/(1<<20)*10) / 10, n
}

func listarBiblioteca() ([]ItemBiblioteca, error) {
	base := pastaHqs()
	ents, err := os.ReadDir(base)
	if err != nil {
		if os.IsNotExist(err) {
			return []ItemBiblioteca{}, nil
		}
		return nil, err
	}
	itens := []ItemBiblioteca{}
	addArquivo := func(rel, serie, nome, ext string, info os.FileInfo) {
		limpo, ptbr := limparNomePtbr(nome)
		if serie == "" {
			serie = serieDoArquivo(limpo)
		}
		itens = append(itens, ItemBiblioteca{
			Arquivo:    filepath.ToSlash(rel),
			Nome:       limpo,
			Serie:      serie,
			Formato:    strings.ToUpper(strings.TrimPrefix(ext, ".")),
			TamanhoMB:  math.Round(float64(info.Size())/(1<<20)*10) / 10,
			Ptbr:       ptbr,
			Modificado: info.ModTime().Unix(),
		})
	}
	for _, e := range ents {
		nome := e.Name()
		if strings.HasPrefix(nome, ".") || strings.HasPrefix(nome, "~$") {
			continue
		}
		full := filepath.Join(base, nome)
		if !e.IsDir() {
			if extensaoSuportada(nome) {
				if info, err := e.Info(); err == nil {
					addArquivo(nome, "", strings.TrimSuffix(nome, filepath.Ext(nome)), filepath.Ext(nome), info)
				}
			}
			continue
		}
		serie := strings.TrimSpace(nome)
		sub, err := os.ReadDir(full)
		if err != nil {
			continue
		}
		if mb, n := tamanhoPastaMB(full); n > 0 {
			if info, err := e.Info(); err == nil {
				itens = append(itens, ItemBiblioteca{
					Arquivo:    filepath.ToSlash(nome),
					Nome:       serie,
					Serie:      serie,
					Formato:    "PASTA",
					TamanhoMB:  mb,
					Modificado: info.ModTime().Unix(),
				})
				_ = sub
				continue
			}
		}
		for _, se := range sub {
			if se.IsDir() || !extensaoSuportada(se.Name()) || strings.HasPrefix(se.Name(), ".") {
				continue
			}
			if info, err := se.Info(); err == nil {
				rel := filepath.Join(nome, se.Name())
				addArquivo(rel, serie, strings.TrimSuffix(se.Name(), filepath.Ext(se.Name())), filepath.Ext(se.Name()), info)
			}
		}
	}
	sort.SliceStable(itens, func(i, j int) bool {
		a, b := strings.ToLower(itens[i].Serie), strings.ToLower(itens[j].Serie)
		if a != b {
			return compararNatural(a, b) < 0
		}
		if itens[i].Nome != itens[j].Nome {
			return compararNatural(strings.ToLower(itens[i].Nome), strings.ToLower(itens[j].Nome)) < 0
		}
		if itens[i].Ptbr != itens[j].Ptbr {
			return !itens[i].Ptbr
		}
		return itens[i].Arquivo < itens[j].Arquivo
	})
	return itens, nil
}

// compararNatural ordena "pagina2" antes de "pagina10".
func compararNatural(a, b string) int {
	ia, ib := 0, 0
	for ia < len(a) && ib < len(b) {
		da, db := a[ia] >= '0' && a[ia] <= '9', b[ib] >= '0' && b[ib] <= '9'
		if da && db {
			ja, jb := ia, ib
			for ja < len(a) && a[ja] == '0' {
				ja++
			}
			for jb < len(b) && b[jb] == '0' {
				jb++
			}
			fa, fb := ja, jb
			for fa < len(a) && a[fa] >= '0' && a[fa] <= '9' {
				fa++
			}
			for fb < len(b) && b[fb] >= '0' && b[fb] <= '9' {
				fb++
			}
			if fa-ja != fb-jb {
				if fa-ja < fb-jb {
					return -1
				}
				return 1
			}
			if a[ja:fa] != b[jb:fb] {
				if a[ja:fa] < b[jb:fb] {
					return -1
				}
				return 1
			}
			for ia < len(a) && a[ia] >= '0' && a[ia] <= '9' {
				ia++
			}
			for ib < len(b) && b[ib] >= '0' && b[ib] <= '9' {
				ib++
			}
			continue
		}
		if a[ia] != b[ib] {
			if a[ia] < b[ib] {
				return -1
			}
			return 1
		}
		ia++
		ib++
	}
	if len(a)-ia != len(b)-ib {
		if len(a)-ia < len(b)-ib {
			return -1
		}
		return 1
	}
	return 0
}

func pastaHqsExibicao(pasta string) string {
	home, err := os.UserHomeDir()
	if err == nil && home != "" {
		if rel, err := filepath.Rel(home, pasta); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			if rel == "." {
				return "~"
			}
			return "~" + string(os.PathSeparator) + rel
		}
	}
	return pasta
}

func handleEstado(w http.ResponseWriter, r *http.Request) {
	pasta := pastaHqs()
	livre, total := espacoLivre(pasta)
	n := 0
	if itens, err := listarBiblioteca(); err == nil {
		n = len(itens)
	}
	escreverJSON(w, http.StatusOK, EstadoResp{
		Pasta:           pasta,
		PastaExibicao:   pastaHqsExibicao(pasta),
		LivreBytes:      livre,
		TotalBytes:      total,
		ItensBiblioteca: n,
	})
}

func resolverBiblioteca(rel string) (string, error) {
	rel = strings.TrimSpace(rel)
	if rel == "" || strings.ContainsRune(rel, '\x00') {
		return "", errors.New("arquivo inválido")
	}
	rel = strings.ReplaceAll(rel, "\\", "/")
	if strings.HasPrefix(rel, "/") || filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" {
		return "", errors.New("arquivo inválido")
	}
	base := filepath.Clean(pastaHqs())
	full := filepath.Join(base, filepath.FromSlash(rel))
	volta, err := filepath.Rel(base, full)
	if err != nil || volta == ".." || strings.HasPrefix(volta, ".."+string(os.PathSeparator)) || filepath.IsAbs(volta) {
		return "", errors.New("arquivo fora da pasta de HQs")
	}
	return full, nil
}

func paginasTar(full string) ([]string, map[string][]byte, error) {
	f, err := os.Open(full)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	tr := tar.NewReader(f)
	nomes := []string{}
	conteudo := map[string][]byte{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, err
		}
		if h.Typeflag != tar.TypeReg || !ehImagem(h.Name) || h.Size > 64<<20 {
			continue
		}
		b, err := io.ReadAll(io.LimitReader(tr, 64<<20))
		if err != nil {
			return nil, nil, err
		}
		nomes = append(nomes, h.Name)
		conteudo[h.Name] = b
	}
	sort.SliceStable(nomes, func(i, j int) bool { return compararNatural(strings.ToLower(nomes[i]), strings.ToLower(nomes[j])) < 0 })
	return nomes, conteudo, nil
}

type paginasBiblioteca struct {
	Formato string
	Total   int
	Ler     func(n int) ([]byte, error)
}

func abrirPaginasBiblioteca(full, rel string) (paginasBiblioteca, error) {
	info, err := os.Stat(full)
	if err != nil {
		if os.IsNotExist(err) {
			return paginasBiblioteca{}, errors.New("arquivo não encontrado")
		}
		return paginasBiblioteca{}, err
	}
	if info.IsDir() {
		ents, err := os.ReadDir(full)
		if err != nil {
			return paginasBiblioteca{}, err
		}
		var nomes []string
		for _, e := range ents {
			if !e.IsDir() && ehImagem(e.Name()) {
				nomes = append(nomes, e.Name())
			}
		}
		sort.SliceStable(nomes, func(i, j int) bool { return compararNatural(strings.ToLower(nomes[i]), strings.ToLower(nomes[j])) < 0 })
		return paginasBiblioteca{Formato: "PASTA", Total: len(nomes), Ler: func(n int) ([]byte, error) {
			if n < 1 || n > len(nomes) {
				return nil, errors.New("página fora do capítulo")
			}
			return os.ReadFile(filepath.Join(full, nomes[n-1]))
		}}, nil
	}
	switch strings.ToLower(filepath.Ext(full)) {
	case ".pdf":
		return paginasBiblioteca{Formato: "PDF"}, nil
	case ".cbz":
		zr, err := zip.OpenReader(full)
		if err != nil {
			return paginasBiblioteca{}, err
		}
		var paginas []*zip.File
		for _, f := range zr.File {
			if !f.FileInfo().IsDir() && ehImagem(f.Name) {
				paginas = append(paginas, f)
			}
		}
		zr.Close()
		sort.SliceStable(paginas, func(i, j int) bool {
			return compararNatural(strings.ToLower(paginas[i].Name), strings.ToLower(paginas[j].Name)) < 0
		})
		return paginasBiblioteca{Formato: "CBZ", Total: len(paginas), Ler: func(n int) ([]byte, error) {
			if n < 1 || n > len(paginas) {
				return nil, errors.New("página fora do capítulo")
			}
			zr, err := zip.OpenReader(full)
			if err != nil {
				return nil, err
			}
			defer zr.Close()
			nome := paginas[n-1].Name
			for _, f := range zr.File {
				if f.Name != nome {
					continue
				}
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				defer rc.Close()
				return io.ReadAll(io.LimitReader(rc, 64<<20))
			}
			return nil, errors.New("página não encontrada")
		}}, nil
	case ".cbt":
		nomes, conteudo, err := paginasTar(full)
		if err != nil {
			return paginasBiblioteca{}, err
		}
		return paginasBiblioteca{Formato: "CBT", Total: len(nomes), Ler: func(n int) ([]byte, error) {
			if n < 1 || n > len(nomes) {
				return nil, errors.New("página fora do capítulo")
			}
			return conteudo[nomes[n-1]], nil
		}}, nil
	case ".cbr", ".epub":
		formato := strings.ToUpper(strings.TrimPrefix(filepath.Ext(full), "."))
		return paginasBiblioteca{Formato: formato}, nil
	default:
		return paginasBiblioteca{}, errors.New("formato sem prévia")
	}
}

func responderPagina(w http.ResponseWriter, b []byte) {
	if len(b) == 0 {
		escreverErro(w, http.StatusNotFound, errors.New("página vazia"))
		return
	}
	w.Header().Set("Content-Type", detectarTipoImagem(b))
	w.Header().Set("Cache-Control", "private, max-age=600")
	_, _ = w.Write(b)
}

func handleBiblioteca(w http.ResponseWriter, r *http.Request) {
	itens, err := listarBiblioteca()
	if err != nil {
		escreverErro(w, http.StatusInternalServerError, err)
		return
	}
	escreverJSON(w, http.StatusOK, BibliotecaResp{Itens: itens, Pasta: pastaHqs()})
}

func handleBibliotecaMeta(w http.ResponseWriter, r *http.Request) {
	full, err := resolverBiblioteca(r.URL.Query().Get("arquivo"))
	if err != nil {
		escreverErro(w, http.StatusBadRequest, err)
		return
	}
	p, err := abrirPaginasBiblioteca(full, r.URL.Query().Get("arquivo"))
	if err != nil {
		escreverErro(w, http.StatusBadRequest, err)
		return
	}
	escreverJSON(w, http.StatusOK, map[string]any{"formato": p.Formato, "paginas": p.Total})
}

func handleBibliotecaPagina(w http.ResponseWriter, r *http.Request) {
	rel := r.URL.Query().Get("arquivo")
	full, err := resolverBiblioteca(rel)
	if err != nil {
		escreverErro(w, http.StatusBadRequest, err)
		return
	}
	n, err := strconv.Atoi(r.URL.Query().Get("pagina"))
	if err != nil || n <= 0 {
		escreverErro(w, http.StatusBadRequest, errors.New("página inválida"))
		return
	}
	p, err := abrirPaginasBiblioteca(full, rel)
	if err != nil {
		escreverErro(w, http.StatusBadRequest, err)
		return
	}
	if p.Ler == nil {
		escreverErro(w, http.StatusUnsupportedMediaType, fmt.Errorf("prévia não disponível para %s", p.Formato))
		return
	}
	b, err := p.Ler(n)
	if err != nil {
		escreverErro(w, http.StatusNotFound, err)
		return
	}
	responderPagina(w, b)
}

func handleBibliotecaArquivo(w http.ResponseWriter, r *http.Request) {
	rel := r.URL.Query().Get("arquivo")
	full, err := resolverBiblioteca(rel)
	if err != nil {
		escreverErro(w, http.StatusBadRequest, err)
		return
	}
	if !strings.EqualFold(filepath.Ext(full), ".pdf") {
		escreverErro(w, http.StatusBadRequest, errors.New("apenas PDFs podem ser servidos aqui"))
		return
	}
	f, err := os.Open(full)
	if err != nil {
		escreverErro(w, http.StatusNotFound, errors.New("arquivo não encontrado"))
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		escreverErro(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Cache-Control", "private, max-age=600")
	http.ServeContent(w, r, filepath.Base(full), info.ModTime(), f)
}
