package main

// MikroTik eklentisi: ayrı bir program (mikrotikmanager) olarak <kök>/plugins/mikrotik klasöründe durur; dosya yoksa menüde görünmez.
// Sayfası ilk kez açılınca başlatılır ve KeyLab'ın kendi adresinden (/mikrotik/) gösterilir. Program yalnız 127.0.0.1'i dinler ve her istekte,
// başlarken yalnız KeyLab'a (standart çıkıştan) verdiği anahtarı ister; anahtar tarayıcıya ve komut satırına hiç çıkmaz. KeyLab'ın oturum çerezi de
// eklentiye verilmez. KeyLab kapanınca (çökse bile) standart girişi kapanır ve eklenti durur.
// Eklenti dosyası İMZA DENETİMİNDEN GEÇMEZ: klasöre kullanıcı kendisi koyar; KeyLab indirmez ve güncellemez.

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"keylab/internal/platform"
	"net"
	"net/http"
	"net/http/httputil"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	pluginPath      = "/mikrotik/"
	pluginKeyHeader = "X-Plugin-Key"
	pluginStartWait = 15 * time.Second
)

// plugin: çalışan eklenti süreci.
type plugin struct {
	addr, key string
	stdin     io.Closer
	done      chan struct{} // süreç bitince kapanır
	kill      func()
}

type pluginHost struct {
	mu     sync.Mutex
	cur    *plugin
	closed bool                             // KeyLab çıkıyor: yeniden başlatma yok
	cmd    func(bin, data string) *exec.Cmd // nil: gerçek program (testte sahte)
}

// pluginFile: eklentinin bu bilgisayar için olan dosyası; yoksa "".
func (a *App) pluginFile() string {
	p := filepath.Join(filepath.Dir(filepath.Clean(a.compDir)), "plugins", "mikrotik", platform.PluginBinary("mikrotikmanager"))
	if st, err := os.Lstat(p); err != nil || !st.Mode().IsRegular() {
		return ""
	}
	return p
}

// pluginStart: çalışan eklentiyi verir; çalışmıyorsa başlatır.
func (a *App) pluginStart() (*plugin, error) {
	h := &a.plug
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return nil, errors.New("KeyLab kapanıyor")
	}
	if h.cur != nil {
		select {
		case <-h.cur.done:
		default:
			return h.cur, nil
		}
	}
	bin := a.pluginFile()
	if bin == "" {
		return nil, errors.New("MikroTik eklentisi bulunamadı")
	}
	mk := h.cmd
	if mk == nil {
		mk = func(bin, data string) *exec.Cmd { return exec.Command(bin, "-plugin", "-data", data) }
	}
	cmd := mk(bin, filepath.Dir(bin))
	setJobSysProcAttr(cmd) // kendi grubunda: terminaldeki Ctrl-C'yi KeyLab karşılar
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("MikroTik eklentisi başlatılamadı: %w", err)
	}
	p := &plugin{stdin: in, done: make(chan struct{}), kill: func() { _ = cmd.Process.Kill() }}
	hello := make(chan error, 1)
	go func() {
		defer close(p.done)
		br := bufio.NewReader(io.LimitReader(out, 4096))
		line, _ := br.ReadBytes('\n')
		hello <- p.parse(line)
		_, _ = io.Copy(io.Discard, out)
		_ = cmd.Wait()
	}()
	select {
	case err = <-hello:
	case <-time.After(pluginStartWait):
		err = errors.New("yanıt yok")
	}
	if err != nil {
		p.kill()
		return nil, fmt.Errorf("MikroTik eklentisi başlatılamadı: %w", err)
	}
	h.cur = p
	return p, nil
}

// parse: eklentinin ilk satırı. Adres yalnız bu bilgisayar olabilir.
func (p *plugin) parse(line []byte) error {
	var v struct {
		Plugin int    `json:"plugin"`
		Addr   string `json:"addr"`
		Key    string `json:"key"`
	}
	if json.Unmarshal(line, &v) != nil || v.Plugin != 1 || len(v.Key) < 16 {
		return errors.New("dosya bu KeyLab sürümüyle uyumlu değil")
	}
	if host, _, err := net.SplitHostPort(v.Addr); err != nil || host != "127.0.0.1" {
		return errors.New("geçersiz adres")
	}
	p.addr, p.key = v.Addr, v.Key
	return nil
}

// stopPlugin: eklentiyi kapatır ve bittiğini bekler (USB çıkarılmadan önce dosyası bırakılmış olmalı).
func (a *App) stopPlugin() {
	h := &a.plug
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	if h.cur == nil {
		return
	}
	_ = h.cur.stdin.Close()
	select {
	case <-h.cur.done:
	case <-time.After(3 * time.Second):
		h.cur.kill()
		<-h.cur.done
	}
	h.cur = nil
}

func (a *App) pluginHandler(w http.ResponseWriter, r *http.Request) {
	p, err := a.pluginStart()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	(&httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.URL.Scheme, pr.Out.URL.Host = "http", p.addr
			pr.Out.URL.Path, pr.Out.URL.RawPath = "/"+strings.TrimPrefix(pr.In.URL.Path, pluginPath), ""
			pr.Out.Host = pr.In.Host // eklentinin Origin denetimi KeyLab'ın adresine bakar
			pr.Out.Header.Del("Cookie")
			pr.Out.Header.Set(pluginKeyHeader, p.key)
		},
		Transport: pluginTransport,
		ModifyResponse: func(r *http.Response) error {
			r.Header.Del("Set-Cookie")
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, "MikroTik eklentisi yanıt vermedi; yeniden deneyin", http.StatusBadGateway)
		},
	}).ServeHTTP(w, r)
}

// pluginTransport: sistemdeki vekil sunucu ayarına bakmaz, doğrudan bağlanır.
var pluginTransport = &http.Transport{Proxy: nil, MaxIdleConnsPerHost: 8, IdleConnTimeout: time.Minute}
