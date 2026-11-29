//go:build !windows

package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// "Parolayı kopyala" görevi: yalnız sır bildiren kart için, dosya yolu istekten alınmadan açılır; arayüze yalnız düğme adı gider.
func TestSecretTask(t *testing.T) {
	a := batchApp(t)
	pkg := strings.Replace(setPkg, `{"id":"saat","label":"Saat","description":"d"}`,
		`{"id":"saat","label":"Saat","description":"d","secret":{"label":"Yönetici parolası","file":"/var/lib/demo/gizli-yol"}}`, 1)
	if pkg == setPkg {
		t.Fatal("paket değişmedi")
	}
	writePkg(t, a.compDir, "demo", "0.2.0", pkg)
	old := taskProgram
	taskProgram = func(string) string { return "echo" }
	t.Cleanup(func() { taskProgram = old })

	s, _ := a.findServerQuiet("s1")
	found := false
	for _, p := range a.packageInfosFor(s, "") {
		for _, c := range p.SettingCards {
			found = found || (c.ID == "saat" && c.Secret == "Yönetici parolası")
		}
	}
	if !found {
		t.Fatal("kart düğme adını taşımalı")
	}
	post := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		a.termTaskHandler(rec, httptest.NewRequest(http.MethodPost, "/api/term/task", strings.NewReader(body)))
		return rec
	}
	for name, body := range map[string]string{
		"sırsız kart":       `{"server":"s1","task":"secret","package":"demo","card":"zaman"}`,
		"olmayan paket":     `{"server":"s1","task":"secret","package":"yok","card":"saat"}`,
		"olmayan sunucu":    `{"server":"yok","task":"secret","package":"demo","card":"saat"}`,
		"kart yok":          `{"server":"s1","task":"secret","package":"demo"}`,
		"paket yok":         `{"server":"s1","task":"secret","card":"saat"}`,
		"eylemle birlikte":  `{"server":"s1","task":"secret","package":"demo","card":"saat","action":"apply"}`,
		"zincirle birlikte": `{"server":"s1","task":"secret","package":"demo","card":"saat","chain":true}`,
		"yol benzeri kart":  `{"server":"s1","task":"secret","package":"demo","card":"../saat"}`,
	} {
		if rec := post(body); rec.Code < 400 {
			t.Errorf("%s açılmamalı: %d %s", name, rec.Code, rec.Body)
		}
	}
	rec := post(`{"server":"s1","task":"secret","package":"demo","card":"saat","file":"/etc/shadow"}`)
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
	out := strings.TrimSpace(taskOutput(ts))
	if !strings.HasPrefix(out, "secret -servers ") || !strings.HasSuffix(out, "demo saat s1") || strings.Contains(out, "shadow") || strings.Contains(out, "gizli-yol") {
		t.Fatalf("komut: %q", out)
	}
	b, _ := os.ReadFile(filepath.Join(a.stateDir, "terminal-audit.log"))
	if !strings.Contains(string(b), "secret:demo.saat\ts1\t"+ts.ID) {
		t.Fatalf("denetim günlüğü: %q", b)
	}
}
