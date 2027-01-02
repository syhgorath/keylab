package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"keylab/internal/platform"
)

// TestPluginHelper: sahte eklenti süreci (test ikilisi kendini başlatır); kendi başına koşunca bir şey yapmaz.
func TestPluginHelper(t *testing.T) {
	mode := os.Getenv("KEYLAB_TEST_PLUGIN")
	if mode == "" {
		return
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		os.Exit(3)
	}
	addr, key := ln.Addr().String(), "sahte-eklenti-anahtari"
	if mode == "disari" {
		addr = "192.0.2.1:80"
	}
	b, _ := json.Marshal(map[string]any{"plugin": 1, "addr": addr, "key": key})
	fmt.Println(string(b))
	go func() { io.Copy(io.Discard, os.Stdin); os.Exit(0) }()
	http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(pluginKeyHeader) != key {
			w.WriteHeader(http.StatusTeapot)
			return
		}
		if r.URL.Path == "/dus" {
			os.Exit(0)
		}
		w.Header().Set("Set-Cookie", "kotu=1")
		fmt.Fprintf(w, "%s|%s|%s|%d", r.URL.Path, r.Host, r.Header.Get("Cookie"), os.Getpid())
	}))
}

func pluginApp(t *testing.T, mode string) (*App, http.Handler, *http.Cookie) {
	t.Helper()
	a, h, c := routeApp(t)
	dir := filepath.Join(filepath.Dir(a.compDir), "plugins", "mikrotik")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(filepath.Dir(dir)) })
	if a.pluginFile() != "" || a.aboutInfo()["mikrotik"] != false {
		t.Fatal("dosya yokken eklenti var göründü")
	}
	if rec := routeDo(h, "GET", pluginPath, "", c, nil); rec.Code != http.StatusBadGateway {
		t.Fatal("dosya yokken:", rec.Code)
	}
	if err := os.WriteFile(filepath.Join(dir, platform.PluginBinary("mikrotikmanager")), []byte("x"), 0o700); err != nil {
		t.Fatal(err)
	}
	a.plug.cmd = func(string, string) *exec.Cmd {
		cmd := exec.Command(os.Args[0], "-test.run=^TestPluginHelper$")
		cmd.Env = append(os.Environ(), "KEYLAB_TEST_PLUGIN="+mode)
		return cmd
	}
	t.Cleanup(a.stopPlugin)
	return a, h, c
}

func TestPluginProxy(t *testing.T) {
	a, h, c := pluginApp(t, "iyi")
	if a.aboutInfo()["mikrotik"] != true {
		t.Fatal("eklenti görülmedi")
	}
	for _, x := range []struct {
		method string
		cookie *http.Cookie
		hdr    map[string]string
		want   int
	}{
		{"GET", nil, nil, 401},
		{"GET", c, map[string]string{"Host": "kotu.example"}, 403},
		{"POST", c, nil, 403},
		{"POST", c, csrf, 403}, // KeyLab'ın kendi başlığı eklenti uçlarında geçmez
		{"POST", c, map[string]string{"X-Requested-With": "mtm", "Origin": "http://kotu.example"}, 403},
	} {
		if rec := routeDo(h, x.method, pluginPath+"api/x", "", x.cookie, x.hdr); rec.Code != x.want {
			t.Errorf("%+v: %d", x, rec.Code)
		}
	}
	if a.plug.cur != nil {
		t.Error("yetkisiz istek eklentiyi başlattı")
	}
	// KeyLab'ın öbür uçları eklentinin başlığını kabul etmez
	if rec := routeDo(h, "POST", "/api/quit", "{}", c, map[string]string{"X-Requested-With": "mtm"}); rec.Code != 403 {
		t.Error("quit:", rec.Code)
	}
	get := func(path string) []string {
		t.Helper()
		rec := routeDo(h, "POST", path, "", c, map[string]string{"X-Requested-With": "mtm", pluginKeyHeader: "uydurma"})
		if rec.Code != 200 || rec.Header().Get("Set-Cookie") != "" {
			t.Fatal(path, rec.Code, rec.Body, rec.Header())
		}
		return strings.Split(rec.Body.String(), "|")
	}
	v := get(pluginPath + "api/x")
	if v[0] != "/api/x" || v[1] != routeHost || v[2] != "" {
		t.Errorf("yol, Host ya da çerez yanlış: %v", v)
	}
	if w := get(pluginPath); w[0] != "/" || w[3] != v[3] {
		t.Errorf("süreç yeniden başlatıldı: %v %v", v, w)
	}
	routeDo(h, "GET", pluginPath+"dus", "", c, nil) // eklenti çöker
	select {
	case <-a.plug.cur.done:
	case <-time.After(5 * time.Second):
		t.Fatal("süreç bitmedi")
	}
	if w := get(pluginPath); w[3] == v[3] {
		t.Error("çöken eklenti yeniden başlamadı")
	}
	done := a.plug.cur.done
	a.stopPlugin()
	select {
	case <-done:
	default:
		t.Error("çıkışta eklenti kapanmadı")
	}
	if rec := routeDo(h, "GET", pluginPath, "", c, nil); rec.Code != http.StatusBadGateway {
		t.Error("çıkıştan sonra yeniden başladı:", rec.Code)
	}
}

func TestPluginRejectsOutsideAddress(t *testing.T) {
	_, h, c := pluginApp(t, "disari")
	if rec := routeDo(h, "GET", pluginPath, "", c, nil); rec.Code != http.StatusBadGateway {
		t.Error(rec.Code, rec.Body)
	}
}
