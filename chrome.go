package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/remote"
)

// navegador e um Chrome real controlado via CDP. O challenge anti-bot do batcave
// so passa em Chrome de verdade; por isso o processo e iniciado aqui e anexado
// com o remote allocator do chromedp.
type navegador struct {
	allocCtx context.Context
	cancel   context.CancelFunc
	prof     string
	cmd      *exec.Cmd
	done     chan struct{}
}

func acharChrome() string {
	cands := []string{
		filepath.Join(os.Getenv("PROGRAMFILES"), `Google\Chrome\Application\chrome.exe`),
		filepath.Join(os.Getenv("PROGRAMFILES(X86)"), `Google\Chrome\Application\chrome.exe`),
		filepath.Join(os.Getenv("LOCALAPPDATA"), `Google\Chrome\Application\chrome.exe`),
	}
	for _, c := range cands {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return ""
}

func abrirNavegador() (*navegador, error) {
	chrome := acharChrome()
	if chrome == "" {
		return nil, errors.New("Chrome não encontrado no caminho padrão")
	}
	prof, err := os.MkdirTemp("", "batcave_chrome_")
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(chrome,
		"--remote-debugging-port=0",
		"--user-data-dir="+prof,
		"--no-first-run",
		"--no-default-browser-check",
		"--window-size=1100,900",
		"about:blank",
	)
	if err := cmd.Start(); err != nil {
		os.RemoveAll(prof)
		return nil, err
	}
	ws := ""
	for i := 0; i < 150; i++ {
		b, err := os.ReadFile(filepath.Join(prof, "DevToolsActivePort"))
		if err == nil {
			parts := strings.Split(strings.TrimSpace(string(b)), "\n")
			if len(parts) >= 2 {
				ws = "ws://127.0.0.1:" + strings.TrimSpace(parts[0]) + strings.TrimSpace(parts[1])
				break
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	if ws == "" {
		exec.Command("taskkill", "/T", "/F", "/PID", fmt.Sprint(cmd.Process.Pid)).Run()
		_ = cmd.Wait()
		os.RemoveAll(prof)
		return nil, errors.New("Chrome não abriu a porta de depuração")
	}
	allocCtx, cancel := remote.NewAllocator(context.Background(), ws)
	n := &navegador{allocCtx: allocCtx, cancel: cancel, prof: prof, cmd: cmd, done: make(chan struct{})}
	// Sem Wait o processo vira zumbi e não dá para saber que o Chrome fechou.
	go func() {
		_ = cmd.Wait()
		close(n.done)
	}()
	return n, nil
}

func (n *navegador) vivo() bool {
	select {
	case <-n.done:
		return false
	default:
		return true
	}
}

func (n *navegador) fechar() {
	n.cancel()
	exec.Command("taskkill", "/T", "/F", "/PID", fmt.Sprint(n.cmd.Process.Pid)).Run()
	select {
	case <-n.done:
	case <-time.After(3 * time.Second):
	}
	for i := 0; i < 20; i++ {
		if err := os.RemoveAll(n.prof); err == nil || os.IsNotExist(err) {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
}

type aba struct {
	ctx    context.Context
	cancel context.CancelFunc
}

// novaAba abre uma aba nova (uma janela no allocator remoto). O chamador deve
// chamar cancel() ao terminar.
func (n *navegador) novaAba() *aba {
	ctx, cancel := chromedp.NewContext(n.allocCtx)
	return &aba{ctx: ctx, cancel: cancel}
}

// preparar faz a aba parecer focada e esconde navigator.webdriver; sem isso o
// challenge do batcave fica parado (document.hidden === true) ou rejeita o POST /_v.
func (a *aba) preparar() error {
	if _, err := chromedp.Call[emulation.SetFocusEmulationEnabledParams, cdp.Empty](a.ctx, emulation.SetFocusEmulationEnabled, emulation.SetFocusEmulationEnabledParams{Enabled: true}); err != nil {
		return err
	}
	_, err := chromedp.Call[page.AddScriptToEvaluateOnNewDocumentParams, page.AddScriptToEvaluateOnNewDocumentResult](a.ctx, page.AddScriptToEvaluateOnNewDocument, page.AddScriptToEvaluateOnNewDocumentParams{
		Source: `Object.defineProperty(Navigator.prototype,'webdriver',{get:function(){return false},configurable:true});`,
	})
	return err
}

func (a *aba) navegar(url string) error {
	ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
	defer cancel()
	_, err := chromedp.Run(ctx, chromedp.Navigate(url))
	return err
}

// navegarComReferer manda o Referer combinado com a URL. A CDN de imagens do
// batcave recusa (403) paginas seguintes quando o Referer vira a propria
// imagem anterior; o playwright do script antigo mandava o reader como Referer.
func (a *aba) navegarComReferer(url, referer string) error {
	ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
	defer cancel()
	_, err := chromedp.Call[page.NavigateParams, page.NavigateResult](ctx, page.Navigate, page.NavigateParams{URL: url, Referrer: referer})
	return err
}

// esperar avalia expr ate ela devolver uma string nao vazia (diferente de null/false).
func (a *aba) esperar(expr string, limite time.Duration) (string, error) {
	fim := time.Now().Add(limite)
	var ultErr error
	for time.Now().Before(fim) {
		ctx, cancel := context.WithTimeout(a.ctx, 5*time.Second)
		s, err := chromedp.Run(ctx, chromedp.Evaluate[string](expr, chromedp.EvalAsValue))
		cancel()
		if err == nil && s != "" && s != "null" && s != "false" {
			return s, nil
		}
		if err != nil {
			ultErr = err
		}
		time.Sleep(400 * time.Millisecond)
	}
	if ultErr != nil {
		return "", fmt.Errorf("tempo esgotado (%v)", ultErr)
	}
	return "", errors.New("tempo esgotado")
}

// baixarBytes navega a aba ate url e le o corpo via fetch same-origin. A CDN
// devolve 403 para requisicoes diretas; pela aba do Chrome (com cookies e
// referer natural) o arquivo vem.
func (a *aba) baixarBytes(url, referer string) ([]byte, error) {
	expr := `(async()=>{try{const r=await fetch(location.href,{credentials:'include'});if(!r.ok)return 'HTTP '+r.status;const t=r.headers.get('content-type')||'';if(!t.startsWith('image/'))return 'TIPO '+t;const b=await r.blob();return await new Promise(res=>{const f=new FileReader();f.onload=()=>res(f.result);f.readAsDataURL(b)})}catch(e){return 'ERR '+e}})()`
	var ultimo string
	for tentativa := 0; tentativa < 3; tentativa++ {
		var err error
		if referer != "" {
			err = a.navegarComReferer(url, referer)
		} else {
			err = a.navegar(url)
		}
		if err != nil {
			ultimo = err.Error()
			time.Sleep(500 * time.Millisecond)
			continue
		}
		time.Sleep(400 * time.Millisecond)
		ctx, cancel := context.WithTimeout(a.ctx, 40*time.Second)
		s, err := chromedp.Run(ctx, chromedp.Evaluate[string](expr, chromedp.EvalAwaitPromise))
		cancel()
		if err != nil {
			ultimo = err.Error()
			continue
		}
		if !strings.HasPrefix(s, "data:image/") {
			ultimo = s
			time.Sleep(500 * time.Millisecond)
			continue
		}
		virgula := strings.IndexByte(s, ',')
		if virgula < 0 {
			ultimo = "data URL inválida"
			continue
		}
		b, err := base64.StdEncoding.DecodeString(s[virgula+1:])
		if err != nil {
			ultimo = err.Error()
			continue
		}
		return b, nil
	}
	return nil, errors.New(ultimo)
}
