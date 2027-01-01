//go:build !windows

package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func consoleApp(t *testing.T) *App {
	t.Helper()
	a := termServerApp(t, "kvm")
	_ = os.WriteFile(filepath.Join(a.serversDir, "kvm", "server.env"), []byte("IP=192.0.2.10\nUSER=admin\nPORT=22\nOS=proxmox\n"), 0o600)
	d := filepath.Join(a.stateDir, proxmoxPkg, "kvm", "out", "kvm")
	_ = os.MkdirAll(d, 0o700)
	_ = os.WriteFile(filepath.Join(d, "proxmox.json"), []byte(`{"schema":1,"guests":[{"kind":"vm","id":"105","name":"web1","running":true},{"kind":"ct","id":"102","name":"dns","running":true}]}`), 0o600)
	return a
}

func TestGuestOf(t *testing.T) {
	a := consoleApp(t)
	if _, g, _, err := a.guestOf("kvm", "vm", "105"); err != nil || g.Name != "web1" {
		t.Fatalf("%+v %v", g, err)
	}
	for _, c := range [][3]string{{"kvm", "ct", "105"}, {"kvm", "vm", "102"}, {"kvm", "vm", "106"}, {"kvm", "vm", "105;id"}, {"yok", "vm", "105"}, {"../kvm", "vm", "105"}} {
		if _, _, code, err := a.guestOf(c[0], c[1], c[2]); err == nil || code < 400 {
			t.Errorf("%v kabul edildi", c)
		}
	}
	_ = os.WriteFile(filepath.Join(a.serversDir, "kvm", "server.env"), []byte("IP=192.0.2.10\nUSER=admin\nPORT=22\nOS=ubuntu\n"), 0o600)
	if _, _, _, err := a.guestOf("kvm", "vm", "105"); err == nil {
		t.Error("Proxmox olmayan sunucu kabul edildi")
	}
}

func TestOpenCT(t *testing.T) {
	bin := t.TempDir()
	_ = os.WriteFile(filepath.Join(bin, "ssh"), []byte("#!/bin/bash\nsleep 0.1\n"), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	a := consoleApp(t)
	w := httptest.NewRecorder()
	a.termOpenHandler(w, httptest.NewRequest("POST", "/api/term/open", strings.NewReader(`{"server":"kvm","ct":"102"}`)))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"title":"CT dns"`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	for _, ts := range a.terms {
		waitDone(t, ts, 5*time.Second)
		if got := ts.cmd.Args[len(ts.cmd.Args)-2:]; got[0] != "admin@192.0.2.10" || got[1] != "sudo pct console 102" {
			t.Errorf("komut: %q", got)
		}
	}
	w = httptest.NewRecorder()
	a.termOpenHandler(w, httptest.NewRequest("POST", "/api/term/open", strings.NewReader(`{"server":"kvm","ct":"105"}`)))
	if w.Code != 409 {
		t.Errorf("VM numarasıyla CT konsolu: %d", w.Code)
	}
}

// Görev yerine koşan betik: ilk satırdaki anahtarı atar, selam verir, gelen veriyi geri yollar.
func fakeConsole(t *testing.T, script string) (*App, *TermSession, *httptest.Server) {
	t.Helper()
	a := consoleApp(t)
	p := filepath.Join(t.TempDir(), "sahte")
	_ = os.WriteFile(p, []byte("#!/bin/bash\n"+script), 0o755)
	old := taskProgram
	taskProgram = func(string) string { return p }
	t.Cleanup(func() { taskProgram = old })
	ts, code, err := a.openVMConsole("kvm", "105", 24, 80)
	if err != nil {
		t.Fatal(code, err)
	}
	t.Cleanup(ts.kill)
	mux := http.NewServeMux()
	mux.HandleFunc("/s", a.consoleStreamHandler)
	mux.HandleFunc("/i", a.consoleInputHandler)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return a, ts, srv
}

func TestVMConsoleStream(t *testing.T) {
	a, ts, srv := fakeConsole(t, "IFS= read -r k <&3\nprintf 'RFB\\n' >&4\nexec cat <&3 >&4\n")
	if args := strings.Join(ts.cmd.Args[1:], " "); args != "vm-console -servers "+a.serversDir+" -in-fd 3 -out-fd 4 kvm 105" {
		t.Errorf("argümanlar: %s", args)
	}
	post := func(path, body string) *http.Response {
		r, err := http.Post(srv.URL+path+"?id="+ts.ID, "application/octet-stream", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	res := post("/s", "")
	defer res.Body.Close()
	if key := res.Header.Get(consoleKeyHdr); res.StatusCode != 200 || len(key) != 8 || key != ts.con.key || strings.Contains(taskOutput(ts), key) {
		t.Fatalf("%d anahtar=%q", res.StatusCode, key)
	}
	if r := post("/s", ""); r.StatusCode != 404 {
		t.Errorf("ikinci istemci: %d", r.StatusCode)
	}
	if r := post("/i", "\x00\xff\x01son"); r.StatusCode != 204 {
		t.Errorf("girdi: %d", r.StatusCode)
	}
	got := make([]byte, 10)
	if _, err := io.ReadFull(res.Body, got); err != nil || string(got) != "RFB\n\x00\xff\x01son" {
		t.Errorf("akış: %q %v", got, err)
	}
	// ekran açıkken aynı sunucuda başka görev başlayabilir
	if t2, code, err := a.startTask("kvm", "", "x", "x", "x", "true", nil, t.TempDir(), 24, 80); err != nil {
		t.Errorf("ekran başka görevi engelledi: %d %v", code, err)
	} else {
		waitDone(t, t2, 5*time.Second)
	}
	res.Body.Close() // sayfa kapandı: görev sonlanır
	waitDone(t, ts, 5*time.Second)
	if r := post("/i", "x"); r.StatusCode != 409 {
		t.Errorf("kapalı ekrana girdi: %d", r.StatusCode)
	}
}

// Ekran hiç veri vermeden biterse istemci hata görür; VM kapanınca akış düzgün biter ve görev öldürülmez.
func TestVMConsoleEnds(t *testing.T) {
	_, ts, srv := fakeConsole(t, "exit 7\n")
	r, err := http.Post(srv.URL+"/s?id="+ts.ID, "", nil)
	if err != nil || r.StatusCode != 502 {
		t.Errorf("açılmayan ekran: %v %v", r, err)
	}
	_, ts, srv = fakeConsole(t, "printf 'son' >&4\nexec 4>&-\nsleep 0.3\nexit 0\n")
	r, err = http.Post(srv.URL+"/s?id="+ts.ID, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := io.ReadAll(r.Body); string(b) != "son" || err != nil {
		t.Errorf("%q %v", b, err)
	}
	waitDone(t, ts, 5*time.Second)
	if ts.exit != 0 {
		t.Errorf("düzgün biten ekran: kod %d", ts.exit)
	}
}
