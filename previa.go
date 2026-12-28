package main

import (
	"errors"
	"net/http"
	"strconv"
	"sync"
	"time"
)

type listaPrevia struct {
	titulo  string
	imagens []string
	expira  time.Time
}

var (
	previaMu      sync.Mutex
	previaListas  = map[string]listaPrevia{}
	previaPaginas = map[string]capaGuardada{}
)

func readerDaPrevia(r *http.Request) (string, error) {
	q := r.URL.Query()
	id, err := strconv.Atoi(q.Get("capitulo"))
	if err != nil || id <= 0 {
		return "", errors.New("edição inválida para prévia")
	}
	return readerDoCapitulo(q.Get("leitor"), id)
}

func imagensDaPrevia(n *navegador, leitorURL string) (string, []string, error) {
	previaMu.Lock()
	item, ok := previaListas[leitorURL]
	previaMu.Unlock()
	if ok && time.Now().Before(item.expira) {
		return item.titulo, item.imagens, nil
	}
	titulo, imagens, err := dadosCapitulo(n, leitorURL)
	if err != nil {
		return "", nil, err
	}
	previaMu.Lock()
	if len(previaListas) >= 40 {
		previaListas = map[string]listaPrevia{}
	}
	previaListas[leitorURL] = listaPrevia{titulo: titulo, imagens: imagens, expira: time.Now().Add(10 * time.Minute)}
	previaMu.Unlock()
	return titulo, imagens, nil
}

func handlePreviewMeta(w http.ResponseWriter, r *http.Request) {
	n, ok := exigirNavegador(w)
	if !ok {
		return
	}
	leitorURL, err := readerDaPrevia(r)
	if err != nil {
		escreverErro(w, http.StatusBadRequest, err)
		return
	}
	titulo, imagens, err := imagensDaPrevia(n, leitorURL)
	if err != nil {
		escreverErro(w, http.StatusBadGateway, err)
		return
	}
	escreverJSON(w, http.StatusOK, map[string]any{
		"titulo":       titulo,
		"totalPaginas": len(imagens),
	})
}

func handlePreviewPagina(w http.ResponseWriter, r *http.Request) {
	n, ok := exigirNavegador(w)
	if !ok {
		return
	}
	leitorURL, err := readerDaPrevia(r)
	if err != nil {
		escreverErro(w, http.StatusBadRequest, err)
		return
	}
	pagina, err := strconv.Atoi(r.URL.Query().Get("pagina"))
	if err != nil || pagina <= 0 {
		escreverErro(w, http.StatusBadRequest, errors.New("página inválida para prévia"))
		return
	}
	_, imagens, err := imagensDaPrevia(n, leitorURL)
	if err != nil {
		escreverErro(w, http.StatusBadGateway, err)
		return
	}
	if pagina > len(imagens) {
		escreverErro(w, http.StatusNotFound, errors.New("página fora do capítulo"))
		return
	}
	chave := leitorURL + "#" + strconv.Itoa(pagina)
	previaMu.Lock()
	img, ok := previaPaginas[chave]
	previaMu.Unlock()
	if !ok {
		a := n.novaAba()
		defer a.cancel()
		if err := a.preparar(); err != nil {
			escreverErro(w, http.StatusBadGateway, err)
			return
		}
		corpo, err := a.baixarBytes(imagens[pagina-1], leitorURL)
		if err != nil {
			escreverErro(w, http.StatusBadGateway, err)
			return
		}
		img = capaGuardada{bytes: corpo, tipo: http.DetectContentType(corpo)}
		previaMu.Lock()
		if len(previaPaginas) >= 160 {
			previaPaginas = map[string]capaGuardada{}
		}
		previaPaginas[chave] = img
		previaMu.Unlock()
	}
	w.Header().Set("Content-Type", img.tipo)
	w.Header().Set("Cache-Control", "private, max-age=600")
	_, _ = w.Write(img.bytes)
}
