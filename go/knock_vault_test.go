package main

import (
	"context"
	"errors"
	"fmt"
	"keylab/internal/cli"
	"keylab/internal/platform"
	"keylab/internal/servers"
	"keylab/internal/vault"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func guestKnockApp(t *testing.T) (*App, *vaultFx) {
	t.Helper()
	platform.SetGuestMode(true)
	t.Cleanup(func() { platform.SetGuestMode(false) })
	f := newVaultFx(t)
	os.WriteFile(filepath.Join(f.a.serversDir, "web1", "server.env"), []byte("IP=127.0.0.1\nUSER=root\nPORT=22\n"), 0o600)
	f.a.host, f.a.token = "127.0.0.1:9999", "jeton"
	return f.a, f
}

// vaultSecrets: yalnız kasa AÇIKKEN çalışır; kilitliyken bulamaz, yazamaz.
func TestVaultSecretsOnlyWorkWhileUnlocked(t *testing.T) {
	f := newVaultFx(t)
	s := vaultSecrets{f.m}
	if s.Available() || s.Has("x") || s.Set("x", "y") == nil {
		t.Fatal("kasa yokken/kilitliyken depo çalışmamalı")
	}
	f.m.create("ana-parola-1")
	if !s.Available() || s.Set("USBMonitor_WEB1_Knock", "7001,7002") != nil {
		t.Fatal("açıkken yazılamadı")
	}
	if v, ok := s.Find("USBMonitor_WEB1_Knock"); !ok || v != "7001,7002" || !s.Has("USBMonitor_WEB1_Knock") {
		t.Fatalf("Find: %q %v", v, ok)
	}
	if s.SetInteractive("a", nil, nil, nil) == nil {
		t.Fatal("etkileşimli giriş desteklenmemeli")
	}
	f.m.lock()
	if _, ok := s.Find("USBMonitor_WEB1_Knock"); ok || s.Delete("USBMonitor_WEB1_Knock") || !errors.Is(s.Set("a", "b"), vault.ErrLocked) {
		t.Fatal("kilitliyken depo erişilebilir")
	}
}

// Misafir modda knock: kasa yokken kayıt 409 (nedenli), kasayla kaydedilir/okunur/gönderilir/kapatılır; dizi kasada (Keychain'de değil) durur.
func TestGuestKnockLivesInTheVault(t *testing.T) {
	a, f := guestKnockApp(t)
	ssh, err := net.Listen("tcp", "127.0.0.1:0") // vuruştan sonra bakılan SSH portu
	if err != nil {
		t.Skip(err)
	}
	defer ssh.Close()
	_, port, _ := net.SplitHostPort(ssh.Addr().String())
	os.WriteFile(filepath.Join(a.serversDir, "web1", "server.env"), []byte("IP=127.0.0.1\nUSER=root\nPORT="+port+"\n"), 0o600)
	w := call(a, "POST", "/api/knock", `{"name":"web1","action":"save","proto":"tcp","delay":"0","seq":"7001,7002,7003"}`, map[string]string{"X-Requested-With": "sshpocket", "Origin": "http://127.0.0.1:9999"})
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "şifreli kasa") {
		t.Fatalf("kasa yokken: %d %s", w.Code, w.Body)
	}
	if err := f.m.create("ana-parola-1"); err != nil {
		t.Fatal(err)
	}
	xh := map[string]string{"X-Requested-With": "sshpocket", "Origin": "http://127.0.0.1:9999"}
	if w := call(a, "POST", "/api/knock", `{"name":"web1","action":"save","proto":"tcp","delay":"0","seq":"7001,7002,7003"}`, xh); w.Code != 200 {
		t.Fatalf("kayıt: %d %s", w.Code, w.Body)
	}
	if v, ok := f.m.v.Get(servers.KnockAccount("WEB1")); !ok || v != "7001,7002,7003" {
		t.Fatalf("dizi kasada değil: %q %v", v, ok)
	}
	if env, _ := os.ReadFile(filepath.Join(a.serversDir, "web1", "server.env")); !strings.Contains(string(env), "KNOCK=keychain") {
		t.Fatalf("server.env: %s", env)
	}
	if w := call(a, "GET", "/api/knock?name=web1", "", nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"hasSeq":true`) || strings.Contains(w.Body.String(), "7001,7002,7003") {
		t.Fatalf("durum (dizi asla geri verilmez): %d %s", w.Code, w.Body)
	}
	if st := f.m.status(); len(st.Knock) != 1 || st.Knock[0] != "web1" {
		t.Fatalf("kasa durumu knock listesi: %+v", st.Knock)
	}
	if w := call(a, "POST", "/api/knock", `{"name":"web1","action":"send"}`, xh); w.Code != 200 {
		t.Fatalf("gönder: %d %s", w.Code, w.Body)
	}
	if w := call(a, "POST", "/api/knock", `{"name":"web1","action":"disable"}`, xh); w.Code != 200 {
		t.Fatalf("kapat: %d %s", w.Code, w.Body)
	}
	if _, ok := f.m.v.Get(servers.KnockAccount("WEB1")); ok {
		t.Fatal("kapatınca dizi kasadan silinmedi")
	}
}

// Kilitliyken knock uçları 423 (guard); kasada dizi yokken "gönder" gerçek nedeni söyler (Keychain demez).
func TestGuestKnockErrorsNameTheVaultNotTheKeychain(t *testing.T) {
	a, f := guestKnockApp(t)
	xh := map[string]string{"X-Requested-With": "sshpocket", "Origin": "http://127.0.0.1:9999"}
	os.WriteFile(filepath.Join(a.serversDir, "web1", "server.env"), []byte("IP=127.0.0.1\nUSER=root\nPORT=22\nKNOCK=keychain\n"), 0o600)
	if w := call(a, "POST", "/api/knock", `{"name":"web1","action":"send"}`, xh); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "şifreli kasa") || strings.Contains(w.Body.String(), "Keychain'de yok") {
		t.Fatalf("kasa yokken gönder: %d %s", w.Code, w.Body)
	}
	f.m.create("ana-parola-1")
	if w := call(a, "POST", "/api/knock", `{"name":"web1","action":"send"}`, xh); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "kasada yok") {
		t.Fatalf("dizi kasada yokken gönder: %d %s", w.Code, w.Body)
	}
	f.m.lock()
	if w := call(a, "GET", "/api/knock?name=web1", "", nil); w.Code != http.StatusLocked {
		t.Fatalf("kasa kilitliyken 423 beklenirdi: %d", w.Code)
	}
}

// Misafir değilken eski yol aynen: knockSecrets Keychain deposudur (kasa değil).
func TestNonGuestKnockStillUsesKeychainStore(t *testing.T) {
	platform.SetGuestMode(false)
	a := testApp()
	if _, isVault := a.knockSecrets().(vaultSecrets); isVault {
		t.Fatal("misafir değilken kasa kullanılmamalı")
	}
}

// knockErr yalnız "dizi yok" hatasını kasa iletisine çevirir; başka hatalar (örn. geçersiz ad) olduğu gibi geçer
// (eskiden hepsi "kasayı oluşturun" oluyordu ve asıl neden gizleniyordu).
func TestKnockErrOnlyRewritesMissingSequence(t *testing.T) {
	a, f := guestKnockApp(t)
	other := errors.New("geçersiz sunucu adı")
	if got := a.knockErr(other); got != other {
		t.Fatalf("ilgisiz hata değişmemeli: %v", got)
	}
	bad := errors.New("Keychain'deki knock dizisi geçersiz")
	if got := a.knockErr(bad); got != bad {
		t.Errorf("geçersiz dizi iletisi korunmalı: %v", got)
	}
	if got := a.knockErr(nil); got != nil {
		t.Fatalf("nil nil kalmalı: %v", got)
	}
	// kasa yok: dizi eksikliği kasayı oluşturmayı söyler (sarılmış hata da tanınır)
	for _, e := range []error{servers.ErrKnockSeqMissing, fmt.Errorf("sarılı: %w", servers.ErrKnockSeqMissing)} {
		if got := a.knockErr(e); got == nil || !strings.Contains(got.Error(), "şifreli kasada tutulur") || strings.Contains(got.Error(), "Keychain'de yok") {
			t.Errorf("kasa yokken: %v", got)
		}
	}
	// kasa var, dizi yok
	f.m.create("ana-parola-1")
	if got := a.knockErr(servers.ErrKnockSeqMissing); got == nil || !strings.Contains(got.Error(), "kasada yok") {
		t.Errorf("kasa varken: %v", got)
	}
	// misafir mod değil: hata olduğu gibi (Keychain iletisi)
	platform.SetGuestMode(false)
	if got := a.knockErr(servers.ErrKnockSeqMissing); got != servers.ErrKnockSeqMissing {
		t.Errorf("misafir değilken değişmemeli: %v", got)
	}
}

// Knock kapalıyken tireli sunucu adıyla bile terminal öncesi knock adımı hata vermez (uçtan uca: /api/knock send).
func TestKnockSendDisabledHyphenNameIsNoop(t *testing.T) {
	a, _ := guestKnockApp(t)
	d := filepath.Join(a.serversDir, "lima-ubuntu")
	os.MkdirAll(d, 0o700)
	os.WriteFile(filepath.Join(d, "server.env"), []byte("IP=127.0.0.1\nUSER=u\nPORT=22\n"), 0o600)
	if err := cli.SendKnockWith(context.Background(), a.knockSecrets(), a.serversDir, "lima-ubuntu"); err != nil {
		t.Fatalf("knock kapalıyken tireli ad hata vermemeli: %v", err)
	}
}

// Vuruş gidip SSH portu açılmazsa oturum, terminal ve anahtar görevi hiç başlamaz; ileti asıl nedeni söyler ("gönderilemedi" ya da "kodu kontrol edin" değil).
func TestClosedGateStopsBeforeSSH(t *testing.T) {
	sessionDir(t)
	a, f := guestKnockApp(t)
	if err := f.m.create("ana-parola-1"); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	_, port, _ := net.SplitHostPort(l.Addr().String())
	l.Close() // kapalı port
	os.WriteFile(filepath.Join(a.serversDir, "web1", "server.env"), []byte("IP=127.0.0.1\nUSER=root\nPORT="+port+"\nKNOCK=keychain\nKNOCK_PROTO=tcp\nKNOCK_DELAY_MS=0\n"), 0o600)
	if err := (vaultSecrets{f.m}).Set("USBMonitor_WEB1_Knock", "7001,7002"); err != nil {
		t.Fatal(err)
	}
	for name, open := range map[string]func() (*TermSession, int, error){
		"oturum":   func() (*TermSession, int, error) { return a.openSession("web1", 24, 80) },
		"terminal": func() (*TermSession, int, error) { return a.openTerm("web1", 24, 80) },
	} {
		ts, code, err := open()
		if ts != nil || code != http.StatusBadGateway || !errors.Is(err, servers.ErrKnockClosed) || strings.Contains(err.Error(), "gönderilemedi") {
			t.Errorf("%s: %v %d %v", name, ts, code, err)
		}
	}
	if err := a.knockFail(servers.ErrKnockSeqMissing); !strings.Contains(err.Error(), "knock gönderilemedi") {
		t.Errorf("dizi yoksa ileti değişmemeli: %v", err)
	}
}
