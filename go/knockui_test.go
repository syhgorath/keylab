package main

import (
	"encoding/json"
	"keylab/internal/platform"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func knockServer(t *testing.T, knock bool) (*App, string) {
	t.Helper()
	srv := filepath.Join(t.TempDir(), "servers")
	d := filepath.Join(srv, "kn")
	if err := os.MkdirAll(d, 0o700); err != nil {
		t.Fatal(err)
	}
	env := "IP=192.0.2.9\nUSER=u\nPORT=22\n"
	if knock {
		env += "KNOCK=keychain\n"
	}
	if err := os.WriteFile(filepath.Join(d, "server.env"), []byte(env), 0o600); err != nil {
		t.Fatal(err)
	}
	return &App{serversDir: srv, jobs: map[string]*Job{}, up: map[string]bool{}}, d
}

func TestServerKnockFlag(t *testing.T) {
	for _, knock := range []bool{false, true} {
		a, _ := knockServer(t, knock)
		s, ok := a.findServer("kn")
		if !ok {
			t.Fatal("sunucu bulunamadı")
		}
		if s.Knock != knock {
			t.Errorf("Knock = %v, istenen %v", s.Knock, knock)
		}
	}
}

func TestCopyCmd(t *testing.T) {
	a, _ := knockServer(t, false)
	s, _ := a.findServer("kn")
	if got := a.copyCmd(s); got != s.sshCmd() || strings.Contains(got, "knock-send") {
		t.Errorf("knock yokken yalnız ssh olmalı: %q", got)
	}

	a, _ = knockServer(t, true)
	s, _ = a.findServer("kn")
	got := a.copyCmd(s)
	if !strings.Contains(got, "knock-send 'kn' && ssh ") {
		t.Errorf("knock etkinken önce knock-send, sonra ssh olmalı: %q", got)
	}
	if !strings.Contains(got, "-servers '"+a.serversDir+"'") {
		t.Errorf("sunucu klasörü komutta olmalı: %q", got)
	}
	if !strings.HasSuffix(got, s.sshCmd()) {
		t.Errorf("komut ssh komutuyla bitmeli: %q", got)
	}
}

// Misafir modda dizi kasadadır: kopyalanan komut knock-send içermez, vuruşu arayüzün göndermesi istenir (knock: true).
func TestCopyCmdGuestLeavesKnockToTheApp(t *testing.T) {
	for _, c := range []struct{ guest, knock, app bool }{{true, true, true}, {true, false, false}, {false, true, false}} {
		platform.SetGuestMode(c.guest)
		t.Cleanup(func() { platform.SetGuestMode(false) })
		a, _ := knockServer(t, c.knock)
		w := httptest.NewRecorder()
		a.actionHandler(w, httptest.NewRequest("POST", "/api/action", strings.NewReader(`{"name":"kn","action":"cmd"}`)))
		var r struct {
			Cmd   string
			Knock bool
		}
		if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil {
			t.Fatalf("%v: %s", err, w.Body)
		}
		if r.Knock != c.app || strings.Contains(r.Cmd, "knock-send") != (c.knock && !c.guest) || !strings.HasSuffix(r.Cmd, "u@192.0.2.9") {
			t.Errorf("%+v: %+v", c, r)
		}
	}
}
