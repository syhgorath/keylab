//go:build !windows

package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"keylab/internal/sshsession"
)

func sessionDir(t *testing.T) string {
	t.Helper()
	d, err := os.MkdirTemp("/tmp", "kl-t")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(d) })
	t.Setenv(sshsession.EnvDir, d)
	return d
}

// fakeControl: `ssh -O check|exit` yerine geçer: FAKE_ALIVE dosyası varsa bağlantı açık sayılır, exit onu siler.
func fakeControl(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	alive := filepath.Join(t.TempDir(), "alive")
	os.WriteFile(filepath.Join(bin, "ssh"), []byte("#!/bin/sh\n[ -f \"$FAKE_ALIVE\" ] || exit 255\ncase \"$*\" in *'-O exit'*) rm -f \"$FAKE_ALIVE\" ;; esac\n"), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("FAKE_ALIVE", alive)
	return alive
}

func postTask(a *App, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	a.termTaskHandler(rec, httptest.NewRequest(http.MethodPost, "/api/term/task", strings.NewReader(body)))
	return rec
}

// 2FA ya da knock isteyen sunucuda oturumsuz eylem, okuma işi ve parola görevi 428 döner; diğer sunucular ve açık oturum etkilenmez.
func TestSessionRequired(t *testing.T) {
	a := batchApp(t)
	fakeJob(t, `echo calisti`)
	alive := fakeControl(t)
	os.WriteFile(filepath.Join(a.serversDir, "s1", "server.env"), []byte("IP=10.0.0.1\nUSER=root\nPORT=22\nTWOFA=yes\n"), 0o600)
	os.WriteFile(filepath.Join(a.serversDir, "s2", "server.env"), []byte("IP=10.0.0.2\nUSER=root\nPORT=22\nKNOCK=keychain\n"), 0o600)
	pkg := strings.Replace(setPkg, `{"id":"saat","label":"Saat","description":"d"}`,
		`{"id":"saat","label":"Saat","description":"d","secret":{"label":"Parola","file":"/var/lib/demo/p"}}`, 1)
	writePkg(t, a.compDir, "gizli", "0.2.0", strings.Replace(pkg, `"id":"demo"`, `"id":"gizli"`, 1))

	// ortak oturum yoksa (Windows, klasör kurulamadı) davranış eskisi gibi
	t.Setenv(sshsession.EnvDir, "")
	if st := a.sessionStateOf("s1"); st.Supported || st.Needed || !st.TwoFA {
		t.Fatalf("kapalıyken: %+v", st)
	}
	sessionDir(t)
	for _, name := range []string{"s1", "s2"} {
		if st := a.sessionStateOf(name); !st.Supported || !st.Needed || st.Active {
			t.Fatalf("%s: %+v", name, st)
		}
		if rec := postTask(a, `{"server":"`+name+`","package":"demo","action":"durum"}`); rec.Code != http.StatusPreconditionRequired || !strings.Contains(rec.Body.String(), "ortak oturum") {
			t.Fatalf("%s eylem: %d %s", name, rec.Code, rec.Body)
		}
		if _, code, err := a.startJob(name, "demo", "durum", "", false, "", false); err == nil || code != http.StatusPreconditionRequired {
			t.Fatalf("%s okuma işi: %d %v", name, code, err)
		}
	}
	if _, code, err := a.openSecret("s1", "gizli", "saat", 24, 80); err == nil || code != http.StatusPreconditionRequired {
		t.Fatalf("parola görevi: %d %v", code, err)
	}
	if st := a.sessionStateOf("s3"); st.Needed {
		t.Fatalf("sıradan sunucu: %+v", st)
	}
	if rec := postTask(a, `{"server":"s3","package":"demo","action":"durum"}`); rec.Code != http.StatusOK {
		t.Fatalf("sıradan sunucuda eylem: %d %s", rec.Code, rec.Body)
	}

	// oturum açık: soket var ve ssh -O check başarılı
	l, err := net.Listen("unix", sshsession.Path("root", "10.0.0.1", "22"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if st := a.sessionStateOf("s1"); st.Active {
		t.Fatalf("karşılığı olmayan soket açık sayıldı: %+v", st)
	}
	os.WriteFile(alive, nil, 0o600)
	if st := a.sessionStateOf("s1"); !st.Active {
		t.Fatalf("açık oturum: %+v", st)
	}
	rec := postTask(a, `{"server":"s1","package":"demo","action":"durum"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("açık oturumla eylem: %d %s", rec.Code, rec.Body)
	}
	a.tmu.Lock()
	var running []*TermSession
	for _, ts := range a.terms {
		running = append(running, ts)
	}
	a.tmu.Unlock()
	for _, ts := range running {
		endTask(t, ts)
		waitDone(t, ts, 5*time.Second)
	}
}

// Oturum görevi: sunucu bilgisi istekten değil server.env'den gelir; komut kendi ikilimizin session-open alt komutudur.
func TestSessionTask(t *testing.T) {
	a := batchApp(t)
	sessionDir(t)
	old := taskProgram
	taskProgram = func(string) string { return "echo" }
	t.Cleanup(func() { taskProgram = old })
	if rec := postTask(a, `{"server":"yok","task":"session"}`); rec.Code < 400 {
		t.Fatalf("olmayan sunucu: %d", rec.Code)
	}
	rec := postTask(a, `{"server":"s1","task":"session"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var ts *TermSession
	a.tmu.Lock()
	for _, x := range a.terms {
		ts = x
	}
	a.tmu.Unlock()
	endTask(t, ts)
	waitDone(t, ts, 5*time.Second)
	if got := strings.TrimSpace(taskOutput(ts)); got != "session-open "+a.serversDir+" s1 "+a.auditFile() || ts.Action != "session" || ts.Pkg != "" {
		t.Fatalf("komut: %q (%+v)", got, ts)
	}
	t.Setenv(sshsession.EnvDir, "")
	if rec := postTask(a, `{"server":"s1","task":"session"}`); rec.Code != http.StatusNotImplemented {
		t.Fatalf("ortak oturum yokken: %d %s", rec.Code, rec.Body)
	}
}

func TestSessionAPI(t *testing.T) {
	a := batchApp(t)
	a.host, a.token = "127.0.0.1:9999", "jeton"
	sessionDir(t)
	alive := fakeControl(t)
	post := func(body string, hdr map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/server-session", strings.NewReader(body))
		req.Host = a.host
		req.AddCookie(&http.Cookie{Name: cookieName, Value: a.newSession()})
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		a.guard(a.serverSessionHandler)(w, req)
		return w
	}
	if w := post(`{"name":"s1","action":"twofa","enabled":true}`, nil); w.Code != http.StatusForbidden {
		t.Fatalf("CSRF başlığı yokken: %d", w.Code)
	}
	if w := post(`{"name":"s1","action":"twofa","enabled":true}`, xhr); w.Code != 200 || !strings.Contains(w.Body.String(), `"twofa":true`) || !strings.Contains(w.Body.String(), `"needed":true`) {
		t.Fatalf("aç: %d %s", w.Code, w.Body)
	}
	b, _ := os.ReadFile(filepath.Join(a.serversDir, "s1", "server.env"))
	if !strings.Contains(string(b), "TWOFA=yes\n") || !strings.Contains(string(b), "IP=10.0.0.1\n") {
		t.Fatalf("server.env: %q", b)
	}
	l, err := net.Listen("unix", sshsession.Path("root", "10.0.0.1", "22"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	os.WriteFile(alive, nil, 0o600)
	if w := post(`{"name":"s1","action":"close"}`, xhr); w.Code != 200 || !strings.Contains(w.Body.String(), `"active":false`) {
		t.Fatalf("kapat: %d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(alive); !os.IsNotExist(err) {
		t.Fatal("ssh -O exit çağrılmalı")
	}
	if w := post(`{"name":"s1","action":"twofa","enabled":false}`, xhr); w.Code != 200 || !strings.Contains(w.Body.String(), `"twofa":false`) {
		t.Fatalf("kapat 2fa: %d %s", w.Code, w.Body)
	}
	for name, body := range map[string]string{"yol gezme": `{"name":"../s1","action":"close"}`, "yok": `{"name":"yok","action":"close"}`, "bilinmeyen": `{"name":"s1","action":"sil"}`, "bozuk": `{`} {
		if w := post(body, xhr); w.Code < 400 {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
}
