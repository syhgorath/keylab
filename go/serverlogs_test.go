//go:build !windows

package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServerLogsHandler(t *testing.T) {
	a := termServerApp(t, "kvm")
	get := func(q string) (int, string) {
		w := httptest.NewRecorder()
		a.serverLogsHandler(w, httptest.NewRequest("GET", "/api/server-logs?server="+q, nil))
		return w.Code, w.Body.String()
	}
	if code, _ := get("../x"); code != 400 {
		t.Errorf("kötü ad: %d", code)
	}
	if code, _ := get("yok"); code != 404 {
		t.Errorf("olmayan sunucu: %d", code)
	}
	if code, body := get("kvm"); code != 200 || !strings.Contains(body, `"logs":null`) || !strings.Contains(body, `"action":"missing"`) {
		t.Errorf("okuma yokken: %d %s", code, body)
	}
	if a.logSummary("kvm") != nil {
		t.Error("özet yokken satır")
	}
	d := filepath.Join(a.stateDir, "linux-hardening", "kvm", "out", "kvm")
	_ = os.MkdirAll(d, 0o700)
	f := filepath.Join(d, "sunucu-loglari.tsv")
	_ = os.WriteFile(f, []byte("son\tilk\ttur\tsayi\tozne\tkaynak\tayrinti\n5\t4\tred\t2\troot\t192.0.2.7\t\n"), 0o600)
	if _, body := get("kvm"); !strings.Contains(body, `"source":"192.0.2.7"`) || !strings.Contains(body, `"counts":{"red":2}`) {
		t.Errorf("özet: %s", body)
	}
	if l := a.logSummary("kvm"); l == nil || l.Rows != nil || l.Counts["red"] != 2 {
		t.Errorf("Özet sekmesi: %+v", l)
	}
	_ = os.WriteFile(f, []byte("baska\n"), 0o600)
	if code, body := get("kvm"); code != 200 || !strings.Contains(body, `"error":"log özeti`) || a.logSummary("kvm") != nil {
		t.Errorf("bozuk dosya: %d %s", code, body)
	}
}
