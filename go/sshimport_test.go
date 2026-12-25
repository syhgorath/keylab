package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sshCfg = `Host web1 web-alias
    HostName 192.0.2.10
    User deploy
    Port 2222
    IdentityFile ~/.ssh/id_web

Host *
    ServerAliveInterval 30

Host kotu
    HostName bad host;rm -rf
    User x

Host db
    HostName db.example.test
`

func sshApp(t *testing.T) (*App, string) {
	t.Helper()
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config")
	if err := os.WriteFile(cfg, []byte(sshCfg), 0o600); err != nil {
		t.Fatal(err)
	}
	return &App{serversDir: filepath.Join(dir, "servers"), host: "127.0.0.1:9999", token: "j", jobs: map[string]*Job{}, up: map[string]bool{}}, cfg
}

func TestSSHConfigList(t *testing.T) {
	a, cfg := sshApp(t)
	ex, rows, err := a.sshConfigList(cfg)
	if err != nil || !ex {
		t.Fatalf("ex=%v err=%v", ex, err)
	}
	var names []string
	for _, r := range rows {
		names = append(names, r.Alias)
		if r.Added {
			t.Errorf("%s henüz eklenmemiş olmalı", r.Alias)
		}
	}
	if got := strings.Join(names, ","); got != "web1,web-alias,kotu,db" {
		t.Errorf("takma adlar: %s", got)
	}
	if ex, rows, err := a.sshConfigList(filepath.Join(t.TempDir(), "yok")); ex || err != nil || len(rows) != 0 {
		t.Errorf("dosya yokken: ex=%v err=%v", ex, err)
	}
}

func TestSSHConfigImport(t *testing.T) {
	a, cfg := sshApp(t)
	res, err := a.sshConfigImport(cfg, []string{"web1", "web1", "kotu", "db", "olmayan"})
	if err != nil {
		t.Fatal(err)
	}
	st := map[string]string{}
	for _, r := range res {
		st[r.Alias] = r.Status
	}
	if len(res) != 4 || st["web1"] != "imported" || st["db"] != "imported" || st["kotu"] != "error" || st["olmayan"] != "error" {
		t.Fatalf("sonuç: %+v", res)
	}
	b, _ := os.ReadFile(filepath.Join(a.serversDir, "web1", "server.env"))
	for _, w := range []string{"IP=192.0.2.10", "USER=deploy", "PORT=2222", "KEY=~/.ssh/id_web"} {
		if !strings.Contains(string(b), w) {
			t.Errorf("%q yok:\n%s", w, b)
		}
	}
	if _, err := os.Stat(filepath.Join(a.serversDir, "kotu")); err == nil {
		t.Error("geçersiz host için klasör oluşmamalıydı")
	}
	b, _ = os.ReadFile(filepath.Join(a.serversDir, "db", "server.env"))
	if !strings.Contains(string(b), "USER=root") || !strings.Contains(string(b), "PORT=22") {
		t.Errorf("varsayılanlar:\n%s", b)
	}
	// ikinci kez: var olan atlanır, üzerine yazılmaz
	os.WriteFile(filepath.Join(a.serversDir, "db", "server.env"), []byte("IP=198.51.100.1\nUSER=el\nPORT=22\n"), 0o600)
	res, _ = a.sshConfigImport(cfg, []string{"db"})
	if len(res) != 1 || res[0].Status != "skipped" {
		t.Fatalf("var olan atlanmalı: %+v", res)
	}
	if b, _ := os.ReadFile(filepath.Join(a.serversDir, "db", "server.env")); !strings.Contains(string(b), "USER=el") {
		t.Error("var olan sunucunun üzerine yazıldı")
	}
}

// ---- HTTP katmanı: istemciden yalnız takma ad alınır; yöntem/boyut/biçim sınırları

func sshHome(t *testing.T, content string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	if content != "" {
		if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, ".ssh", "config"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func sshPost(a *App, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	a.sshConfigImportHandler(rec, httptest.NewRequest(http.MethodPost, "/api/ssh-config/import", strings.NewReader(body)))
	return rec
}

func TestSSHConfigHostsHandler(t *testing.T) {
	a, _ := sshApp(t)
	sshHome(t, "") // dosya yok: hata değil, exists=false
	rec := httptest.NewRecorder()
	a.sshConfigHostsHandler(rec, httptest.NewRequest(http.MethodGet, "/api/ssh-config/hosts", nil))
	var got struct {
		Exists bool         `json:"exists"`
		Hosts  []sshHostRow `json:"hosts"`
	}
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil || got.Exists || got.Hosts == nil || len(got.Hosts) != 0 {
		t.Fatalf("dosya yokken: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"hosts":[]`) {
		t.Errorf("hosts null olmamalı (arayüz dizi bekler): %s", rec.Body.String())
	}

	sshHome(t, sshCfg)
	if _, err := a.createServer("db", "192.0.2.50", "admin", "22", ""); err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	a.sshConfigHostsHandler(rec, httptest.NewRequest(http.MethodGet, "/api/ssh-config/hosts", nil))
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &got) != nil || !got.Exists {
		t.Fatalf("dosya varken: %d %s", rec.Code, rec.Body.String())
	}
	by := map[string]sshHostRow{}
	for _, h := range got.Hosts {
		by[h.Alias] = h
	}
	if h := by["web1"]; h.Host != "192.0.2.10" || h.User != "deploy" || h.Port != "2222" || h.Added {
		t.Errorf("web1 satırı yanlış: %+v", h)
	}
	if !by["db"].Added {
		t.Errorf("zaten eklenmiş sunucu Added=true olmalı: %+v", by["db"])
	}
	if _, ok := by["*"]; ok {
		t.Error("joker (Host *) listelenmemeli")
	}

	// okunamayan dosya (dizin): sızıntısız genel hata
	home := t.TempDir()
	t.Setenv("HOME", home)
	os.MkdirAll(filepath.Join(home, ".ssh", "config"), 0o700)
	rec = httptest.NewRecorder()
	a.sshConfigHostsHandler(rec, httptest.NewRequest(http.MethodGet, "/api/ssh-config/hosts", nil))
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), home) {
		t.Errorf("okunamayan dosya: %d %q", rec.Code, rec.Body.String())
	}
}

func TestSSHConfigImportHandler(t *testing.T) {
	a, _ := sshApp(t)
	sshHome(t, sshCfg)

	rec := httptest.NewRecorder()
	a.sshConfigImportHandler(rec, httptest.NewRequest(http.MethodGet, "/api/ssh-config/import", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET reddedilmeli: %d", rec.Code)
	}
	many := `{"aliases":[` + strings.TrimSuffix(strings.Repeat(`"a",`, 501), ",") + `]}`
	for name, body := range map[string]string{
		"bozuk JSON":   `{`,
		"boş liste":    `{"aliases":[]}`,
		"alan yok":     `{}`,
		"501 takma ad": many,
		"çok büyük":    `{"aliases":["` + strings.Repeat("x", 70000) + `"]}`,
		"yanlış tür":   `{"aliases":"web1"}`,
		"boş gövde":    ``,
		"sayı listesi": `{"aliases":[1,2]}`,
	} {
		rec := sshPost(a, body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: kod %d, beklenen 400 (%s)", name, rec.Code, rec.Body.String())
		}
	}
	if _, err := os.Stat(filepath.Join(a.serversDir, "kotu")); err == nil {
		t.Error("reddedilen istekler sunucu oluşturdu")
	}
	// sınır: tam 500 takma ad kabul edilir (hepsi bilinmeyen: satır başına hata, ama istek geçerli)
	at500 := `{"aliases":[` + strings.TrimSuffix(func() string {
		var b strings.Builder
		for i := 0; i < 500; i++ {
			fmt.Fprintf(&b, `"x%d",`, i)
		}
		return b.String()
	}(), ",") + `]}`
	if rec := sshPost(a, at500); rec.Code != 200 {
		t.Errorf("500 takma ad kabul edilmeli: %d %s", rec.Code, rec.Body.String()[:min(80, rec.Body.Len())])
	}

	// başarılı içe aktarma: istemciden gelen ek alanlar (host/user) YOK SAYILIR; değerler dosyadan gelir
	os.RemoveAll(a.serversDir)
	rec = sshPost(a, `{"aliases":["web1","web1","olmayan","kotu"],"host":"evil.example","user":"evil","key":"/etc/passwd"}`)
	var res struct {
		OK      bool           `json:"ok"`
		Results []sshImportRow `json:"results"`
	}
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &res) != nil || !res.OK || len(res.Results) != 3 {
		t.Fatalf("içe aktarma: %d %s", rec.Code, rec.Body.String())
	}
	st := map[string]string{}
	for _, r := range res.Results {
		st[r.Alias] = r.Status
	}
	if st["web1"] != "imported" || st["olmayan"] != "error" || st["kotu"] != "error" {
		t.Errorf("durumlar: %v", st)
	}
	for _, r := range res.Results {
		if r.Alias == "olmayan" && !strings.Contains(r.Error, "takma ad yok") {
			t.Errorf("bilinmeyen takma ad iletisi: %q", r.Error)
		}
		if r.Alias == "kotu" && r.Error == "" {
			t.Error("geçersiz kayıt için hata iletisi boş")
		}
	}
	env, _ := os.ReadFile(filepath.Join(a.serversDir, "web1", "server.env"))
	for _, want := range []string{"IP=192.0.2.10", "USER=deploy", "PORT=2222"} {
		if !strings.Contains(string(env), want) {
			t.Errorf("server.env'de %q yok: %q", want, env)
		}
	}
	if strings.Contains(string(env), "evil") || strings.Contains(string(env), "/etc/passwd") {
		t.Errorf("istemci değerleri sızdı: %q", env)
	}
	if _, err := os.Stat(filepath.Join(a.serversDir, "kotu")); err == nil {
		t.Error("geçersiz ana makineli kayıt oluşturuldu")
	}
	// ikinci kez: zaten var → atlanır, üzerine yazılmaz
	rec = sshPost(a, `{"aliases":["web1"]}`)
	json.Unmarshal(rec.Body.Bytes(), &res)
	if len(res.Results) != 1 || res.Results[0].Status != "skipped" {
		t.Errorf("var olan sunucu atlanmalı: %+v", res.Results)
	}
	// dosya okunamazsa genel hata (yol sızdırmaz)
	home := t.TempDir()
	t.Setenv("HOME", home)
	os.MkdirAll(filepath.Join(home, ".ssh", "config"), 0o700)
	rec = sshPost(a, `{"aliases":["web1"]}`)
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), home) {
		t.Errorf("okunamayan dosya: %d %q", rec.Code, rec.Body.String())
	}
}
