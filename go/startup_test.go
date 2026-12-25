package main

import (
	"bytes"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Başlatma yolu (main'in çağırdığı yardımcılar): bayraklar, veri klasörleri, taşınabilir kip, uygulama durumu.

func TestParseStartArgs(t *testing.T) {
	t.Run("varsayılanlar", func(t *testing.T) {
		var errb bytes.Buffer
		o, code := parseStartArgs(nil, &errb)
		if code != -1 || errb.Len() != 0 {
			t.Fatalf("kod %d, çıktı %q", code, errb.String())
		}
		if o.servers != "" || o.comps != "" || o.state != "" || o.noOpen || o.browserMode != "auto" {
			t.Errorf("varsayılanlar beklenmedik: %+v", o)
		}
	})
	t.Run("bayraklar okunur", func(t *testing.T) {
		o, code := parseStartArgs([]string{"-servers", "/s", "-components", "/c", "-state", "/st", "-no-open", "-browser", "default"}, new(bytes.Buffer))
		if code != -1 || o.servers != "/s" || o.comps != "/c" || o.state != "/st" || !o.noOpen || o.browserMode != "default" {
			t.Errorf("kod %d, %+v", code, o)
		}
	})
	for _, c := range []struct {
		name string
		args []string
		code int
		msg  string
	}{
		{"geçersiz kip", []string{"-browser", "firefox"}, 2, "-browser auto, default ya da window olmalı"},
		{"pencere kabuğu yok", []string{"-browser", "window"}, 2, "pencere kabuğu yok"},
		{"bilinmeyen bayrak", []string{"-yok"}, 2, "flag provided but not defined"},
		{"eksik değer", []string{"-servers"}, 2, "flag needs an argument"},
		{"yardım", []string{"-h"}, 0, "-servers"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.name == "pencere kabuğu yok" && windowSupported() {
				t.Skip("bu derlemede pencere kabuğu var")
			}
			var errb bytes.Buffer
			_, code := parseStartArgs(c.args, &errb)
			if code != c.code || !strings.Contains(errb.String(), c.msg) {
				t.Errorf("kod %d (beklenen %d), çıktı:\n%s", code, c.code, errb.String())
			}
		})
	}
}

func TestResolveDataDirsUsesGivenFolders(t *testing.T) {
	dir := t.TempDir()
	srv, st := filepath.Join(dir, "servers"), filepath.Join(dir, "durum")
	if err := os.MkdirAll(srv, 0o700); err != nil {
		t.Fatal(err)
	}
	sd, cd, gotSt := resolveDataDirs(startOpts{servers: srv, state: st})
	if sd != srv {
		t.Errorf("sunucular klasörü: %q", sd)
	}
	if cd != filepath.Join(dir, "components") {
		t.Errorf("components, sunucular klasörünün yanında olmalı: %q", cd)
	}
	if gotSt != st {
		t.Errorf("-state verilince aynen kullanılmalı: %q", gotSt)
	}
	// -components verilirse o kullanılır; -state yoksa varsayılan boş olmaz
	sd, cd, gotSt = resolveDataDirs(startOpts{servers: srv, comps: filepath.Join(dir, "baska")})
	if cd != filepath.Join(dir, "baska") || sd != srv || gotSt == "" {
		t.Errorf("sd=%q cd=%q st=%q", sd, cd, gotSt)
	}
}

func TestSetupPortableModeOutsidePortableLayout(t *testing.T) {
	// sunucular klasörü uygulamanın yanında değil: taşınabilir kip kapalı, geçici klasör/ajan yok
	prof, cleanup, stop := setupPortableMode(t.TempDir(), t.TempDir())
	if prof != "" || cleanup != nil || stop != nil {
		t.Errorf("taşınabilir değilken boş dönmeli: %q %v %v", prof, cleanup != nil, stop != nil)
	}
}

// Taşınabilir düzen: servers/ ikilinin yanında. KEYLAB_GUEST=0 ile özel ssh-agent başlatılmaz; yine de iz klasörü geçici alana alınır.
func TestSetupPortableModeCreatesTraceDir(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Skip(err)
	}
	sd := filepath.Join(filepath.Dir(exe), "servers")
	if _, err := os.Stat(sd); err == nil {
		t.Skip("test ikilisinin yanında servers/ zaten var")
	}
	if err := os.Mkdir(sd, 0o700); err != nil {
		t.Skip("test ikilisinin klasörüne yazılamadı:", err)
	}
	t.Cleanup(func() { os.Remove(sd) })
	t.Setenv("KEYLAB_GUEST", "0")
	if !isPortableLayout(sd, selfExe()) {
		t.Skip("bu ortamda servers/ taşınabilir düzen sayılmadı")
	}
	prof, cleanup, stop := setupPortableMode(sd, t.TempDir())
	if stop != nil {
		stop()
		t.Error("KEYLAB_GUEST=0 iken özel ssh-agent başlatılmamalı")
	}
	if prof == "" || cleanup == nil {
		t.Fatalf("iz klasörü kurulmalı: %q cleanup=%v", prof, cleanup != nil)
	}
	if st, err := os.Stat(prof); err != nil || !st.IsDir() {
		t.Errorf("tarayıcı profili kökü yok: %v", err)
	}
	cleanup()
	if _, err := os.Stat(prof); !os.IsNotExist(err) {
		t.Errorf("temizlik geçici klasörü silmeli: %v", err)
	}
}

func TestNewAppBindsListenerAndMintsTokens(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip("yerel dinleme kurulamadı:", err)
	}
	defer ln.Close()
	var order []string
	a := newApp(ln, "/s", "/c", "/st", staleReport{}, func() { order = append(order, "tmp") }, func() { order = append(order, "agent") })
	if a.host != ln.Addr().String() || a.serversDir != "/s" || a.compDir != "/c" || a.stateDir != "/st" {
		t.Errorf("alanlar: host=%q %q %q %q", a.host, a.serversDir, a.compDir, a.stateDir)
	}
	hex48 := regexp.MustCompile(`^[0-9a-f]{48}$`)
	if !hex48.MatchString(a.token) || !hex48.MatchString(a.bootTok) || a.token == a.bootTok {
		t.Errorf("jetonlar 24 baytlık, farklı onaltılık metin olmalı: %q %q", a.token, a.bootTok)
	}
	b := newApp(ln, "/s", "/c", "/st", staleReport{}, nil, nil)
	if b.token == a.token || b.bootTok == a.bootTok {
		t.Error("her uygulama kendi rastgele jetonlarını almalı")
	}
	if a.jobs == nil || a.up == nil || a.conn == nil {
		t.Error("haritalar başlatılmalı")
	}
	a.runCleanups()
	// önce özel ajan, sonra geçici klasör (ajan geçici klasörde soket tutar)
	if strings.Join(order, ",") != "agent,tmp" {
		t.Errorf("temizlik sırası: %v", order)
	}
}
