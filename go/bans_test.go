//go:build !windows

package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBansHandler(t *testing.T) {
	a := termServerApp(t, "kvm")
	get := func(q string) (int, string) {
		w := httptest.NewRecorder()
		a.bansHandler(w, httptest.NewRequest("GET", "/api/bans?server="+q, nil))
		return w.Code, w.Body.String()
	}
	if code, _ := get("../x"); code != 400 {
		t.Errorf("kötü ad: %d", code)
	}
	if code, _ := get("yok"); code != 404 {
		t.Errorf("olmayan sunucu: %d", code)
	}
	if code, body := get("kvm"); code != 200 || !strings.Contains(body, `"bans":null`) || !strings.Contains(body, `"action":"missing"`) {
		t.Errorf("okuma yokken: %d %s", code, body)
	}
	d := filepath.Join(a.stateDir, "linux-hardening", "kvm", "out", "kvm")
	_ = os.MkdirAll(d, 0o700)
	f := filepath.Join(d, "fail2ban.tsv")
	_ = os.WriteFile(f, []byte("tur\tad\tdeger\ts1\ts2\ts3\nengel\tsshd\t192.0.2.7\t5\t9\t0\n"), 0o600)
	if _, body := get("kvm"); !strings.Contains(body, `"ip":"192.0.2.7"`) {
		t.Errorf("durum: %s", body)
	}
	_ = os.WriteFile(f, []byte("baska\n"), 0o600)
	if code, body := get("kvm"); code != 200 || !strings.Contains(body, `"error":"fail2ban durumu`) {
		t.Errorf("bozuk dosya: %d %s", code, body)
	}
}
