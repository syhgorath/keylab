package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func srvPut(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func srvExists(p string) bool { _, err := os.Lstat(p); return err == nil }

// Yeniden adlandırma: her ret yolunun KESİN kodu, hedefte durum klasörü zaten varsa ezilmemesi, bellekteki ölçümlerin temizlenmesi.
func TestRenameServerCodesAndStateHandling(t *testing.T) {
	a := serverTestApp(t)
	a.stateDir = t.TempDir()
	for _, n := range []string{"eski_ad", "baska"} {
		if _, err := a.createServer(n, "192.0.2.10", "admin", "22", ""); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		old, new string
		code     int
	}{
		{"eski_ad", "eski_ad", http.StatusBadRequest}, // aynı ad
		{"eski_ad", "Büyük", http.StatusBadRequest},   // geçersiz yeni ad
		{"../x", "yeni_ad", http.StatusBadRequest},    // geçersiz eski ad
		{"eski_ad", "../x", http.StatusBadRequest},    // yol kaçışı
		{"yok_boyle", "yeni_ad", http.StatusNotFound}, // kaynak yok
		{"eski_ad", "baska", http.StatusConflict},     // hedef zaten var
	} {
		if code, err := a.renameServer(c.old, c.new); err == nil || code != c.code {
			t.Errorf("%s→%s: kod %d (beklenen %d), hata %v", c.old, c.new, code, c.code, err)
		}
	}
	long := strings.Repeat("a", 41)
	if code, err := a.renameServer("eski_ad", long); err == nil || code != http.StatusBadRequest {
		t.Errorf("41 karakterli ad reddedilmeli: kod %d, hata %v", code, err)
	}
	if !srvExists(filepath.Join(a.serversDir, "eski_ad", "server.env")) {
		t.Fatal("reddedilen istekler sunucuyu bozdu")
	}

	// durum klasörleri: kaynak taşınır; hedefte zaten bulunan ezilmez (kaynak yerinde kalır)
	srvPut(t, filepath.Join(a.stateDir, "utility", "eski_ad", "results"), "kaynak")
	srvPut(t, filepath.Join(a.stateDir, "kurulum", "eski_ad", "results"), "kaynak2")
	srvPut(t, filepath.Join(a.stateDir, "kurulum", "yeni_ad", "results"), "HEDEF-DOKUNULMAMALI")
	srvPut(t, filepath.Join(a.stateDir, ".gizli", "eski_ad", "results"), "adı geçersiz paket klasörü: taşınmaz")
	a.up = map[string]bool{"eski_ad": true, "baska": true}
	a.conn = map[string]string{"eski_ad": "up", "baska": "up"}
	if code, err := a.renameServer("eski_ad", "yeni_ad"); err != nil {
		t.Fatalf("yeniden adlandırılamadı (%d): %v", code, err)
	}
	if b, _ := os.ReadFile(filepath.Join(a.stateDir, "utility", "yeni_ad", "results")); string(b) != "kaynak" || srvExists(filepath.Join(a.stateDir, "utility", "eski_ad")) {
		t.Error("durum klasörü yeni ada taşınmadı")
	}
	if b, _ := os.ReadFile(filepath.Join(a.stateDir, "kurulum", "yeni_ad", "results")); string(b) != "HEDEF-DOKUNULMAMALI" {
		t.Errorf("hedefte var olan durum klasörü ezildi: %q", b)
	}
	if !srvExists(filepath.Join(a.stateDir, "kurulum", "eski_ad", "results")) {
		t.Error("hedef doluyken kaynak durum klasörü silindi/taşındı")
	}
	if !srvExists(filepath.Join(a.stateDir, ".gizli", "eski_ad", "results")) {
		t.Error("geçersiz adlı paket klasörüne dokunuldu")
	}
	if _, ok := a.up["eski_ad"]; ok || !a.up["baska"] {
		t.Errorf("up haritası yanlış temizlendi: %v", a.up)
	}
	if _, ok := a.conn["eski_ad"]; ok || a.conn["baska"] != "up" {
		t.Errorf("conn haritası yanlış temizlendi: %v", a.conn)
	}
}

// purgeServerState: yalnız sunucu klasörü artık yoksa; bağlantı izlenmez, geçersiz adlı klasöre dokunulmaz, diğer sunucuya dokunulmaz.
func TestPurgeServerState(t *testing.T) {
	a := serverTestApp(t)
	a.stateDir = t.TempDir()
	os.MkdirAll(a.serversDir, 0o700)
	if code, err := a.purgeServerState("../x"); err == nil || code != http.StatusBadRequest {
		t.Errorf("geçersiz ad: kod %d, hata %v", code, err)
	}
	srvPut(t, filepath.Join(a.stateDir, "utility", "hayalet", "results"), "x")
	srvPut(t, filepath.Join(a.stateDir, "kurulum", "hayalet", "results"), "y")
	srvPut(t, filepath.Join(a.stateDir, "utility", "baska", "results"), "dokunma")
	srvPut(t, filepath.Join(a.stateDir, ".gizli", "hayalet", "results"), "geçersiz paket adı")
	dis := t.TempDir()
	srvPut(t, filepath.Join(dis, "onemli"), "dışarıdaki veri")
	if err := os.MkdirAll(filepath.Join(a.stateDir, "linkli"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dis, filepath.Join(a.stateDir, "linkli", "hayalet")); err != nil {
		t.Fatal(err)
	}
	if code, err := a.purgeServerState("hayalet"); err != nil || code != 0 {
		t.Fatalf("temizlenemedi: kod %d, hata %v", code, err)
	}
	for _, gone := range []string{"utility/hayalet", "kurulum/hayalet"} {
		if srvExists(filepath.Join(a.stateDir, gone)) {
			t.Errorf("%s silinmedi", gone)
		}
	}
	for _, kept := range []string{"utility/baska/results", ".gizli/hayalet/results", "linkli/hayalet"} {
		if !srvExists(filepath.Join(a.stateDir, kept)) {
			t.Errorf("%s silinmemeliydi", kept)
		}
	}
	if !srvExists(filepath.Join(dis, "onemli")) {
		t.Fatal("bağlantı izlendi: dışarıdaki veri silindi")
	}
	// sunucu klasörü yeniden belirirse silinmez
	srvPut(t, filepath.Join(a.serversDir, "baska", "server.env"), "IP=1.1.1.1\n")
	if code, err := a.purgeServerState("baska"); err == nil || code != http.StatusConflict || !srvExists(filepath.Join(a.stateDir, "utility", "baska", "results")) {
		t.Errorf("var olan sunucunun durumu silinmemeli: kod %d, hata %v", code, err)
	}
}
