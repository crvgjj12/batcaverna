package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const baseURL = "https://batcave.biz"

type Card struct {
	Titulo    string `json:"titulo"`
	Link      string `json:"link"`
	Leitor    string `json:"leitor"`
	Capa      string `json:"capa"`
	Descricao string `json:"descricao"`
	Meta      string `json:"meta"`
}

type Capitulo struct {
	ID       int    `json:"id"`
	Titulo   string `json:"titulo"`
	Leitor   string `json:"leitor,omitempty"`   // permite juntar séries diferentes no carrinho
	Serie    string `json:"serie,omitempty"`    // nome da série; vira subpasta quando há mais de um PDF dela
	Paginas  string `json:"paginas,omitempty"`  // "" = todas; "3-24, 25-47" = uma faixa por PDF
	Traduzir *bool  `json:"traduzir,omitempty"` // sobrescreve o Traduzir do pedido
}

type Serie struct {
	Titulo    string     `json:"titulo"`
	Poster    string     `json:"poster"`
	Capitulos []Capitulo `json:"capitulos"`
}

func hostBatcave(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return u.Scheme == "https" && (h == "batcave.biz" || h == "img.batcave.biz")
}

func serie(n *navegador, leitor string) (*Serie, error) {
	if !hostBatcave(leitor) {
		return nil, errors.New("endereço do reader inválido")
	}
	a := n.novaAba()
	defer a.cancel()
	if err := a.preparar(); err != nil {
		return nil, err
	}
	if err := a.navegar(leitor); err != nil {
		return nil, err
	}
	expr := `(()=>{const d=window.__DATA__;if(!d||!d.chapters)return '';return JSON.stringify({titulo:d.post_title||'',poster:d.post_poster||'',capitulos:d.chapters.map(c=>({id:c.id,titulo:(c.title||'').trim()}))})})()`
	s, err := a.esperar(expr, 45*time.Second)
	if err != nil {
		return nil, fmt.Errorf("reader não carregou: %w", err)
	}
	var sr Serie
	if err := json.Unmarshal([]byte(s), &sr); err != nil {
		return nil, err
	}
	if strings.HasPrefix(sr.Poster, "/") {
		sr.Poster = baseURL + sr.Poster
	}
	return &sr, nil
}

// dadosCapitulo abre o reader do capitulo e devolve as URLs das paginas.
func dadosCapitulo(n *navegador, readerURL string) (titulo string, imagens []string, err error) {
	a := n.novaAba()
	defer a.cancel()
	if err := a.preparar(); err != nil {
		return "", nil, err
	}
	if err := a.navegar(readerURL); err != nil {
		return "", nil, err
	}
	expr := `(()=>{const d=window.__DATA__;if(!d||!d.images)return '';return JSON.stringify({titulo:d.post_title||'',pages:Number(d.pages||0),images:d.images})})()`
	s, err := a.esperar(expr, 45*time.Second)
	if err != nil {
		return "", nil, fmt.Errorf("reader não carregou: %w", err)
	}
	var d struct {
		Titulo string   `json:"titulo"`
		Pages  int      `json:"pages"`
		Images []string `json:"images"`
	}
	if err := json.Unmarshal([]byte(s), &d); err != nil {
		return "", nil, err
	}
	if d.Pages > 0 && d.Pages < len(d.Images) {
		d.Images = d.Images[:d.Pages]
	}
	if len(d.Images) == 0 {
		return "", nil, errors.New("nenhuma imagem no reader")
	}
	return d.Titulo, d.Images, nil
}
