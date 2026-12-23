package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// writeJSON'a taşınan uç noktaların başlık ve gövde sözleşmesi: 200, Content-Type: application/json, tek satır JSON + "\n".
func jsonCall(h http.HandlerFunc, method, url, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(method, url, strings.NewReader(body)))
	return rec
}

func wantJSON(t *testing.T, name string, rec *httptest.ResponseRecorder, wantCode int) map[string]any {
	t.Helper()
	if rec.Code != wantCode {
		t.Fatalf("%s: kod %d, beklenen %d (%s)", name, rec.Code, wantCode, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("%s: Content-Type %q", name, ct)
	}
	if !strings.HasSuffix(rec.Body.String(), "\n") || strings.Count(rec.Body.String(), "\n") != 1 {
		t.Errorf("%s: gövde tek satır + \\n olmalı: %q", name, rec.Body.String())
	}
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("%s: JSON değil: %v %q", name, err, rec.Body.String())
	}
	return m
}

func TestWriteJSONSitesKeepContract(t *testing.T) {
	a := serverTestApp(t)
	a.stateDir = t.TempDir()
	a.host, a.token = "127.0.0.1:9999", "j"
	if _, err := a.createServer("web1", "192.0.2.10", "admin", "22", ""); err != nil {
		t.Fatal(err)
	}

	// /api/batch GET: {"batch": null} (toplu işlem yokken)
	if m := wantJSON(t, "batch GET", jsonCall(a.batchHandler, http.MethodGet, "/api/batch", ""), 200); m["batch"] != nil {
		t.Errorf("batch null olmalı: %v", m)
	}

	// /api/status: eski biçim {ad: bool}, ayrıntılı biçim {ad: {up, conn}}
	old := wantJSON(t, "status", jsonCall(a.statusHandler, http.MethodGet, "/api/status", ""), 200)
	if _, ok := old["web1"].(bool); !ok {
		t.Errorf("eski biçim bool olmalı: %v", old)
	}
	det := wantJSON(t, "status detail", jsonCall(a.statusHandler, http.MethodGet, "/api/status?detail=1", ""), 200)
	d, ok := det["web1"].(map[string]any)
	if !ok || d["conn"] == nil {
		t.Errorf("ayrıntılı biçim {up, conn} olmalı: %v", det)
	}

	// /api/server
	srv := wantJSON(t, "server", jsonCall(a.serverHandler, http.MethodGet, "/api/server?name=web1", ""), 200)
	for _, k := range []string{"server", "packages", "knock", "prep", "session"} {
		if _, ok := srv[k]; !ok {
			t.Errorf("server yanıtında %q yok: %v", k, srv)
		}
	}
	if rec := jsonCall(a.serverHandler, http.MethodGet, "/api/server?name=yok", ""); rec.Code != 404 || strings.Contains(rec.Header().Get("Content-Type"), "json") {
		t.Errorf("olmayan sunucu: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}

	// /api/action {cmd}
	cmd := wantJSON(t, "action cmd", jsonCall(a.actionHandler, http.MethodPost, "/api/action", `{"name":"web1","action":"cmd"}`), 200)
	if s, _ := cmd["cmd"].(string); !strings.Contains(s, "ssh") || !strings.Contains(s, "192.0.2.10") {
		t.Errorf("kopya komutu: %v", cmd)
	}
	if rec := jsonCall(a.actionHandler, http.MethodPost, "/api/action", `{"name":"web1","action":"yok"}`); rec.Code != 400 || strings.Contains(rec.Header().Get("Content-Type"), "json") {
		t.Errorf("bilinmeyen eylem hata gövdesi JSON olmamalı: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
}
