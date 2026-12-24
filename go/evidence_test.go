package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeEvidence: /api/ingest'i taklit eden yerel sunucu; gelen gövdeyi ve anahtarı yakalar.
func fakeEvidence(t *testing.T, status int) (got *map[string]any, auth *string) {
	t.Helper()
	var body map[string]any
	var a string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &body)
		w.WriteHeader(status)
		fmt.Fprint(w, `{"status":"ok"}`)
	}))
	t.Cleanup(srv.Close)
	home := t.TempDir()
	t.Setenv("EVIDENCE_HOME", home)
	os.WriteFile(filepath.Join(home, "api.json"), []byte(fmt.Sprintf(`{"url":%q,"token":"gizli-anahtar","version":"0.2.0"}`, srv.URL)), 0o600)
	return &body, &a
}

func evidenceApp(t *testing.T) *App {
	root := t.TempDir()
	old := buildVersion
	t.Cleanup(func() { buildVersion = old })
	buildVersion = "4.0.16"
	return &App{compDir: filepath.Join(root, "components"), serversDir: filepath.Join(root, "servers"), stateDir: filepath.Join(root, "state")}
}

func TestEvidenceReportForwards(t *testing.T) {
	body, auth := fakeEvidence(t, http.StatusAccepted)
	app := evidenceApp(t)

	rec := httptest.NewRecorder()
	app.evidenceHandler(rec, httptest.NewRequest("GET", "/api/evidence", nil))
	if !strings.Contains(rec.Body.String(), `"available":true`) {
		t.Fatalf("durum: %s", rec.Body.String())
	}

	console := make([]string, 40)
	for i := range console {
		console[i] = fmt.Sprintf("TypeError %d\n  at server.js:%d", i, i)
	}
	rep := `{"view":"server","server":"web1","tab":"hardening","url":"http://127.0.0.1:8080/?t=oturumjetonu#/server/web1",` +
		`"viewport":"1280×800","console":` + evidenceJSON(console) + `,"requests":["POST /api/run?x=1 → 500 (812 ms)"]}`
	rec = httptest.NewRecorder()
	app.evidenceReportHandler(rec, httptest.NewRequest("POST", "/api/evidence/report", strings.NewReader(rep)))
	if rec.Code != 200 {
		t.Fatalf("iletim: %d %s", rec.Code, rec.Body.String())
	}
	if *auth != "Bearer gizli-anahtar" {
		t.Fatalf("anahtar: %q", *auth)
	}
	b := *body
	ctx := b["context"].(map[string]any)
	if b["project"] != "keylab" || b["source"] != "keylab" || b["capture"] != "region" || ctx["surum"] != "4.0.16" || ctx["sunucu"] != "web1" || ctx["ekran"] != "server" {
		t.Fatalf("gövde: %v", b)
	}
	xr := b["xray"].(map[string]any)
	if xr["url"] != "http://127.0.0.1:8080/#/server/web1" {
		t.Fatalf("sorgu dizesi (oturum jetonu) atılmalı: %v", xr["url"])
	}
	extra := xr["extra"].([]any)
	cons := extra[1].(map[string]any)["lines"].([]any)
	if len(cons) != evidenceMaxLines || !strings.HasPrefix(cons[0].(string), "TypeError 10 at server.js:10") {
		t.Fatalf("son %d satır, tek satıra: %v", evidenceMaxLines, cons[:2])
	}
	if title := extra[2].(map[string]any)["title"]; title != "Başarısız istekler (son)" {
		t.Fatalf("istekler bölümü: %v", extra[2])
	}
}

func TestEvidenceUnavailable(t *testing.T) {
	t.Setenv("EVIDENCE_HOME", t.TempDir()) // api.json yok
	app := evidenceApp(t)
	rec := httptest.NewRecorder()
	app.evidenceHandler(rec, httptest.NewRequest("GET", "/api/evidence", nil))
	if !strings.Contains(rec.Body.String(), `"available":false`) {
		t.Fatalf("durum: %s", rec.Body.String())
	}
	rec = httptest.NewRecorder()
	app.evidenceReportHandler(rec, httptest.NewRequest("POST", "/api/evidence/report", strings.NewReader(`{}`)))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "Evidence açık değil") {
		t.Fatalf("kapalı: %d %s", rec.Code, rec.Body.String())
	}
	// yerel olmayan adres reddedilir (api.json başka bir makineyi göstermesin)
	home := t.TempDir()
	t.Setenv("EVIDENCE_HOME", home)
	os.WriteFile(filepath.Join(home, "api.json"), []byte(`{"url":"http://evil.example:80","token":"x"}`), 0o600)
	if _, err := loadEvidenceAPI(); err == nil || !strings.Contains(err.Error(), "yerel değil") {
		t.Fatalf("yerel olmayan adres: %v", err)
	}
	rec = httptest.NewRecorder()
	app.evidenceReportHandler(rec, httptest.NewRequest("GET", "/api/evidence/report", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET: %d", rec.Code)
	}
}

func TestEvidenceRejected(t *testing.T) {
	fakeEvidence(t, http.StatusServiceUnavailable)
	app := evidenceApp(t)
	rec := httptest.NewRecorder()
	app.evidenceReportHandler(rec, httptest.NewRequest("POST", "/api/evidence/report", strings.NewReader(`{"view":"dash"}`)))
	if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "Evidence reddetti (503)") {
		t.Fatalf("red: %d %s", rec.Code, rec.Body.String())
	}
}

func evidenceJSON(v any) string { b, _ := json.Marshal(v); return string(b) }
