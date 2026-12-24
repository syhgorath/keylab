package main

// Evidence adaptörü: arayüzdeki "Hata bildir" KeyLab'ın içeriden bağlamını (açık ekran, sunucu adı, sekme, son
// konsol hataları ve başarısız istekler, KeyLab sürümü) Evidence'a iletir. Evidence (ayrı uygulama, isteğe
// bağlı) bölge seçtirir, kendi dışarıdan x-ray'iyle birleştirir ve yeni bulgu formunu açar.
//
// Protokol: Evidence açıkken <Evidence depo kökü>/api.json {url, token} yazar; istek arka uçtan gider (anahtar
// tarayıcıya verilmez). Gizlilik: sunucu adresi/kullanıcı adı gönderilmez (yalnız sunucu ADI); istek
// adreslerinden sorgu dizesi atılır; satır ve sayı sınırları uygulanır. Evidence yoksa düğme görünmez.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	evidenceMaxLines = 30
	evidenceMaxLine  = 300
)

// evidenceAPI: api.json içeriği.
type evidenceAPI struct {
	URL     string `json:"url"`
	Token   string `json:"token"`
	Version string `json:"version"`
}

// evidenceAPIPath: EVIDENCE_HOME/api.json, yoksa <kullanıcı yapılandırma klasörü>/evidence/api.json.
func evidenceAPIPath() string {
	if v := strings.TrimSpace(os.Getenv("EVIDENCE_HOME")); v != "" {
		return filepath.Join(v, "api.json")
	}
	d, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "evidence", "api.json")
}

// loadEvidenceAPI: api.json okunur ve adres yalnız 127.0.0.1 olmalı (yerel uygulama); dinlemiyorsa hata.
func loadEvidenceAPI() (evidenceAPI, error) {
	var e evidenceAPI
	p := evidenceAPIPath()
	b, err := os.ReadFile(p)
	if err != nil {
		return e, errors.New("Evidence açık değil")
	}
	if json.Unmarshal(b, &e) != nil || e.Token == "" {
		return e, errors.New("Evidence bağlantı bilgisi okunamadı")
	}
	u, err := url.Parse(e.URL)
	if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" {
		return e, errors.New("Evidence adresi yerel değil; reddedildi")
	}
	c, err := net.DialTimeout("tcp", u.Host, 300*time.Millisecond)
	if err != nil {
		return e, errors.New("Evidence açık değil")
	}
	c.Close()
	return e, nil
}

// evidenceHandler: GET /api/evidence → {available, version}. Arayüz düğmeyi buna göre gösterir.
func (a *App) evidenceHandler(w http.ResponseWriter, r *http.Request) {
	e, err := loadEvidenceAPI()
	writeJSON(w, map[string]any{"available": err == nil, "version": e.Version})
}

// evidenceReport: arayüzün topladığı bağlam.
type evidenceReport struct {
	View     string   `json:"view"`
	Server   string   `json:"server"`
	Tab      string   `json:"tab"`
	URL      string   `json:"url"`
	Viewport string   `json:"viewport"`
	Console  []string `json:"console"`
	Requests []string `json:"requests"`
}

// evidenceReportHandler: POST /api/evidence/report → Evidence'a iletir. 202: Evidence'ta bölge seçimi başladı.
func (a *App) evidenceReportHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST gerekli", http.StatusMethodNotAllowed)
		return
	}
	var rep evidenceReport
	if err := json.NewDecoder(io.LimitReader(r.Body, 256<<10)).Decode(&rep); err != nil {
		http.Error(w, "geçersiz istek", http.StatusBadRequest)
		return
	}
	e, err := loadEvidenceAPI()
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	body, _ := json.Marshal(a.evidencePayload(rep))
	req, _ := http.NewRequest(http.MethodPost, strings.TrimRight(e.URL, "/")+"/api/ingest", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+e.Token)
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		http.Error(w, "Evidence'a ulaşılamadı: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
	if resp.StatusCode != http.StatusAccepted {
		http.Error(w, fmt.Sprintf("Evidence reddetti (%d): %s", resp.StatusCode, strings.TrimSpace(string(msg))), http.StatusBadGateway)
		return
	}
	writeJSON(w, map[string]any{"ok": true})
}

// evidencePayload: Evidence /api/ingest gövdesi (docs/adapters.md, Evidence reposu).
func (a *App) evidencePayload(rep evidenceReport) map[string]any {
	ver, _ := a.aboutInfo()["version"].(string)
	ctx := map[string]string{"app": "KeyLab"}
	add := func(k, v string) {
		if v = evidenceLine(v); v != "" {
			ctx[k] = v
		}
	}
	add("surum", ver)
	add("ekran", rep.View)
	add("sunucu", rep.Server)
	add("sekme", rep.Tab)
	add("pencere", rep.Viewport)
	info := []string{}
	for _, k := range []string{"surum", "ekran", "sunucu", "sekme", "pencere"} {
		if v, ok := ctx[k]; ok {
			info = append(info, k+": "+v)
		}
	}
	extra := []map[string]any{{"title": "KeyLab", "lines": info}}
	if l := evidenceLines(rep.Console); len(l) > 0 {
		extra = append(extra, map[string]any{"title": "Konsol hataları (son)", "lines": l})
	}
	if l := evidenceLines(rep.Requests); len(l) > 0 {
		extra = append(extra, map[string]any{"title": "Başarısız istekler (son)", "lines": l})
	}
	xray := map[string]any{"extra": extra}
	if u := stripQuery(rep.URL); u != "" {
		xray["url"] = u
	}
	return map[string]any{"project": "keylab", "source": "keylab", "capture": "region", "context": ctx, "xray": xray}
}

// evidenceLines: son evidenceMaxLines satır, her biri tek satır ve kısaltılmış; sorgu dizeleri atılır.
func evidenceLines(in []string) []string {
	if len(in) > evidenceMaxLines {
		in = in[len(in)-evidenceMaxLines:]
	}
	var out []string
	for _, l := range in {
		if l = evidenceLine(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

func evidenceLine(s string) string {
	s = strings.Join(strings.Fields(strings.ToValidUTF8(s, "")), " ")
	if r := []rune(s); len(r) > evidenceMaxLine {
		s = string(r[:evidenceMaxLine]) + "…"
	}
	return s
}

// stripQuery: adresten sorgu dizesi ve oturum jetonu atılır (ör. ?t=…); parça (#/server/web1) kalır.
func stripQuery(s string) string {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || u.Host == "" {
		return ""
	}
	u.RawQuery, u.User = "", nil
	return u.String()
}
