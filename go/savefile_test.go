package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func postSave(t *testing.T, name, text string) *httptest.ResponseRecorder {
	t.Helper()
	b, _ := json.Marshal(map[string]string{"name": name, "text": text})
	w := httptest.NewRecorder()
	(&App{}).saveFileHandler(w, httptest.NewRequest(http.MethodPost, "/api/save-file", strings.NewReader(string(b))))
	return w
}

func TestSaveFileWritesToDownloadsWithoutOverwriting(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dl := filepath.Join(home, "Downloads")
	if err := os.Mkdir(dl, 0o700); err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"keylab-rapor-2026-12-31.md", "keylab-rapor-2026-12-31-2.md", "keylab-rapor-2026-12-31-3.md"} {
		text := strings.Repeat("ş", i+1)
		w := postSave(t, "keylab-rapor-2026-12-31.md", text)
		var r struct{ Path, Name string }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &r) != nil || r.Name != want || r.Path != filepath.Join(dl, want) {
			t.Fatalf("%d. yazma: %d %s", i+1, w.Code, w.Body)
		}
		if b, err := os.ReadFile(r.Path); err != nil || string(b) != text {
			t.Fatalf("içerik: %q %v", b, err)
		}
		if st, _ := os.Stat(r.Path); st.Mode().Perm() != 0o600 {
			t.Errorf("izin %v (0600 beklenirdi)", st.Mode().Perm())
		}
	}
	if b, _ := os.ReadFile(filepath.Join(dl, "keylab-rapor-2026-12-31.md")); string(b) != "ş" {
		t.Errorf("ilk dosyanın üstüne yazıldı: %q", b)
	}
}

func TestSaveFileRejects(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if w := postSave(t, "keylab-a.json", "x"); w.Code != 500 || !strings.Contains(w.Body.String(), "İndirilenler klasörü bulunamadı") {
		t.Errorf("klasör yokken: %d %s", w.Code, w.Body)
	}
	dl := filepath.Join(home, "Downloads")
	_ = os.Mkdir(dl, 0o700)
	for _, n := range []string{"", "x.json", "../keylab-a.json", "keylab-../a.json", "keylab-a/b.json", "keylab-a.sh", "keylab-a.json\n", ".keylab-a.json", "keylab-A.json"} {
		if w := postSave(t, n, "x"); w.Code != 400 {
			t.Errorf("%q kabul edildi: %d", n, w.Code)
		}
	}
	if w := postSave(t, "keylab-a.json", strings.Repeat("a", saveFileMax)); w.Code != 400 {
		t.Errorf("büyük dosya: %d", w.Code)
	}
	w := httptest.NewRecorder()
	(&App{}).saveFileHandler(w, httptest.NewRequest(http.MethodGet, "/api/save-file", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET: %d", w.Code)
	}
	if es, _ := os.ReadDir(dl); len(es) != 0 {
		t.Errorf("reddedilen istek dosya bıraktı: %v", es)
	}
	if os.Getuid() != 0 {
		_ = os.Chmod(dl, 0o500)
		defer os.Chmod(dl, 0o700)
		if w := postSave(t, "keylab-a.json", "x"); w.Code != 500 || !strings.Contains(w.Body.String(), "yazma izni yok") {
			t.Errorf("izin yokken: %d %s", w.Code, w.Body)
		}
	}
}

func TestUSBNotUsed(t *testing.T) {
	const tr = "/private/var/folders/x/T/AppTranslocation/ID/d/KeyLab.app/Contents/MacOS/KeyLab"
	from := func(s string) func(string) string { return func(string) string { return s } }
	for _, c := range []struct{ name, exe, servers, origin, want string }{
		{"USB'den, geçici yerde", tr, "/Users/a/.keylab/servers", "/Volumes/NO NAME/KeyLab.app", "NO NAME"},
		{"veri zaten o USB'de", tr, "/Volumes/NO NAME/servers", "/Volumes/NO NAME/KeyLab.app", ""},
		{"veri başka diskte", tr, "/Volumes/baska/servers", "/Volumes/NO NAME/KeyLab.app", "NO NAME"},
		{"İndirilenler'den, geçici yerde", tr, "/Users/a/.keylab/servers", "/Users/a/Downloads/KeyLab.app", ""},
		{"kaynak bilinmiyor", tr, "/Users/a/.keylab/servers", "", ""},
		{"USB'den düzgün açılmış", "/Volumes/NO NAME/KeyLab.app/Contents/MacOS/KeyLab", "/Users/a/.keylab/servers", "/Volumes/NO NAME", ""},
		{"paketsiz ikili", "/Users/a/keylab", "/Users/a/.keylab/servers", "/Volumes/NO NAME", ""},
	} {
		if got := usbNotUsed(c.exe, c.servers, from(c.origin)); got != c.want {
			t.Errorf("%s: %q (beklenen %q)", c.name, got, c.want)
		}
	}
	if _, ok := (&App{serversDir: "/x/servers", compDir: t.TempDir()}).aboutInfo()["usbNotUsed"]; !ok {
		t.Error("/api/about usbNotUsed bildirmeli")
	}
}
