package main

import (
	"crypto/sha1"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	ttlBusca      = 10 * time.Minute
	maxCacheBusca = 120
)

type cacheBusca struct {
	resp   BuscaResposta
	expira time.Time
}

var (
	buscaMu     sync.Mutex
	buscaCache  = map[string]cacheBusca{}
	capaDiscoMu sync.Mutex
)

func chaveBusca(consulta string) string {
	return strings.ToLower(strings.Join(strings.Fields(consulta), " "))
}

func lerCacheBusca(consulta string) (BuscaResposta, bool) {
	chave := chaveBusca(consulta)
	buscaMu.Lock()
	defer buscaMu.Unlock()
	item, ok := buscaCache[chave]
	if !ok || time.Now().After(item.expira) {
		if ok {
			delete(buscaCache, chave)
		}
		return BuscaResposta{}, false
	}
	return item.resp, true
}

func guardarCacheBusca(consulta string, resp BuscaResposta) {
	chave := chaveBusca(consulta)
	if chave == "" {
		return
	}
	buscaMu.Lock()
	defer buscaMu.Unlock()
	if len(buscaCache) >= maxCacheBusca {
		agora := time.Now()
		for k, v := range buscaCache {
			if agora.After(v.expira) {
				delete(buscaCache, k)
			}
		}
		if len(buscaCache) >= maxCacheBusca {
			buscaCache = map[string]cacheBusca{}
		}
	}
	buscaCache[chave] = cacheBusca{resp: resp, expira: time.Now().Add(ttlBusca)}
}

func limparCacheBusca() {
	buscaMu.Lock()
	buscaCache = map[string]cacheBusca{}
	buscaMu.Unlock()
}

func dirCacheCapas() string {
	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "batcave", "capas")
}

func arquivoCapaDisco(u string) string {
	h := sha1.Sum([]byte(u))
	return filepath.Join(dirCacheCapas(), hex.EncodeToString(h[:])+".img")
}

func lerCapaDisco(u string) (capaGuardada, bool) {
	p := arquivoCapaDisco(u)
	b, err := os.ReadFile(p)
	if err != nil || len(b) == 0 {
		return capaGuardada{}, false
	}
	return capaGuardada{bytes: b, tipo: detectarTipoImagem(b)}, true
}

func gravarCapaDisco(u string, g capaGuardada) {
	if len(g.bytes) == 0 || len(g.bytes) > 8<<20 {
		return
	}
	capaDiscoMu.Lock()
	defer capaDiscoMu.Unlock()
	dir := dirCacheCapas()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	p := arquivoCapaDisco(u)
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, g.bytes, 0o644); err != nil {
		return
	}
	_ = os.Rename(tmp, p)
}

func detectarTipoImagem(b []byte) string {
	tipo := detectarConteudo(b)
	if tipo == "" {
		return "application/octet-stream"
	}
	return tipo
}

// Separado para facilitar teste sem depender de net/http.
func detectarConteudo(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	// JPEG, PNG, GIF e WebP cobrem as capas do site.
	switch {
	case len(b) >= 3 && b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF:
		return "image/jpeg"
	case len(b) >= 8 && string(b[:8]) == "\x89PNG\r\n\x1a\n":
		return "image/png"
	case len(b) >= 6 && (string(b[:6]) == "GIF87a" || string(b[:6]) == "GIF89a"):
		return "image/gif"
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "image/webp"
	}
	return "application/octet-stream"
}
