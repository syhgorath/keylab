package main

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"keylab/internal/platform"
	"keylab/internal/servers"
	"keylab/internal/vault"
)

const kanaryaSudo = "KANARYA-SUDO-9921"

// kcFake: bellekte Keychain. "bozuk" adlı kayıt varsa yazma başarısız olur.
type kcFake map[string]string

func (k kcFake) Find(a string) (string, bool) { v, ok := k[a]; return v, ok }
func (k kcFake) Has(a string) bool            { _, ok := k[a]; return ok }
func (k kcFake) Available() bool              { return !k.Has("yok") }
func (k kcFake) Delete(a string) bool         { ok := k.Has(a); delete(k, a); return ok }
func (k kcFake) Set(a, v string) error {
	if k.Has("bozuk") {
		return errors.New("yazılamadı")
	}
	k[a] = v
	return nil
}
func (k kcFake) SetInteractive(string, io.Reader, io.Writer, io.Writer) error { return nil }

func openVaultFx(t *testing.T) *vaultFx {
	t.Helper()
	f := newVaultFx(t)
	if err := f.m.create("ana-parola-1"); err != nil {
		t.Fatal(err)
	}
	return f
}

// Kilitlenince ortak oturumlar kapanır; görev sürüyorsa görev bitene kadar beklenir, bu arada kasa yeniden açılırsa vazgeçilir.
func TestVaultLockClosesSessionsAfterRunningTasks(t *testing.T) {
	f := openVaultFx(t)
	f.m.lock()
	if f.closed != 1 {
		t.Fatalf("kilitlenince oturumlar kapanmalı: %d", f.closed)
	}
	f.m.idleTick()
	f.m.lock()
	if f.closed != 1 {
		t.Fatalf("zaten kapatılmış oturumlar yeniden kapatılmamalı: %d", f.closed)
	}
	f.m.unlock("ana-parola-1")
	f.busy = true
	f.clock = f.clock.Add(time.Hour)
	if !f.m.idleTick() || f.closed != 1 {
		t.Fatalf("boşta kilit görev sürerken de kilitler ama bağlantıyı kesmez: %d", f.closed)
	}
	f.m.idleTick()
	if f.closed != 1 {
		t.Fatal("görev sürüyor: bağlantı kesilmemeli")
	}
	f.busy = false
	f.m.idleTick()
	if f.closed != 2 {
		t.Fatalf("görev bitince kapanmalı: %d", f.closed)
	}
	f.m.unlock("ana-parola-1")
	f.busy = true
	f.m.lock()
	f.m.unlock("ana-parola-1")
	f.busy = false
	f.m.idleTick()
	if f.closed != 2 {
		t.Fatalf("kasa yeniden açıldı: oturum kapatılmamalı: %d", f.closed)
	}
}

// Normal modda ajan kullanıcınındır: yalnız kasanın yüklediği anahtarlar çıkar, `ssh-add -D` asla koşmaz.
func TestVaultLockInNormalModeTouchesOnlyItsKeys(t *testing.T) {
	f := openVaultFx(t)
	f.private = false
	f.added["/baska/anahtar"] = "x"
	if err := f.m.setPassphrase("web1", "p-web1"); err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		f.m.lock()
		if len(f.added) != 1 || f.added["/baska/anahtar"] == "" || f.cleared != 0 {
			t.Fatalf("ajanda kalanlar %v, -D %d kez", f.added, f.cleared)
		}
	}
	check()
	f.m.unlock("ana-parola-1")
	if len(f.added) != 2 {
		t.Fatalf("açılınca anahtar yüklenmeli: %v", f.added)
	}
	check()
}

func TestVaultSudoPerServerAndOffByDefault(t *testing.T) {
	f := openVaultFx(t)
	if st := f.m.status(); len(st.Sudo) != 0 || !slices.Equal(st.NoTwoFA, []string{"db1", "web1"}) || f.m.sudoFor("web1") != "" {
		t.Fatalf("varsayılan kapalı olmalı: %+v", st)
	}
	for _, bad := range []string{"", "a\nb", "a\rb", "a\x00b", strings.Repeat("x", 257)} {
		if err := f.m.setSudo("web1", bad); !errors.Is(err, errVaultSudo) {
			t.Errorf("%q kabul edilmemeli: %v", bad, err)
		}
	}
	for _, bad := range []string{"yok", "../web1", ""} {
		if f.m.setSudo(bad, "x") == nil {
			t.Errorf("%q sunucusu kabul edilmemeli", bad)
		}
	}
	os.WriteFile(filepath.Join(f.a.serversDir, "web1", "server.env"), []byte("IP=10.0.0.1\nUSER=root\nPORT=22\nTWOFA=yes\n"), 0o600)
	if err := f.m.setSudo("web1", kanaryaSudo); err != nil {
		t.Fatal(err)
	}
	if st := f.m.status(); !slices.Equal(st.Sudo, []string{"web1"}) || !slices.Equal(st.NoTwoFA, []string{"db1"}) {
		t.Fatalf("durum: %+v", st)
	}
	if f.m.sudoFor("web1") != kanaryaSudo || f.m.sudoFor("db1") != "" {
		t.Fatal("parola yalnız kendi sunucusunda")
	}
	f.m.lock()
	if st := f.m.status(); f.m.sudoFor("web1") != "" || st.Sudo != nil || st.NoTwoFA != nil || !errors.Is(f.m.setSudo("web1", "x"), vault.ErrLocked) {
		t.Fatalf("kilitliyken hiçbir şey görünmemeli: %+v", st)
	}
	f.m.unlock("ana-parola-1")
	if ok, err := f.m.removeSudo("web1"); !ok || err != nil || f.m.sudoFor("web1") != "" {
		t.Fatalf("silinmeli: %v %v", ok, err)
	}
}

// API parolayı hiçbir yanıtta geri vermez.
func TestVaultSudoAPI(t *testing.T) {
	f := openVaultFx(t)
	post := func(act, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		f.a.vaultActionHandler(w, httptest.NewRequest(http.MethodPost, "/api/vault/"+act, strings.NewReader(body)))
		return w
	}
	w := post("sudo", `{"server":"web1","sudo":"`+kanaryaSudo+`"}`)
	st := httptest.NewRecorder()
	f.a.vaultStatusHandler(st, httptest.NewRequest(http.MethodGet, "/api/vault", nil))
	if w.Code != 200 || !strings.Contains(st.Body.String(), `"sudo":["web1"]`) || strings.Contains(w.Body.String()+st.Body.String(), kanaryaSudo) {
		t.Fatalf("%d %s %s", w.Code, w.Body, st.Body)
	}
	if w := post("sudo", `{"server":"web1","sudo":""}`); w.Code != http.StatusBadRequest {
		t.Fatalf("boş parola: %d", w.Code)
	}
	if w := post("sudo/delete", `{"server":"web1"}`); w.Code != 200 || f.m.sudoFor("web1") != "" {
		t.Fatalf("silme: %d", w.Code)
	}
	if w := post("destroy", `{"password":"yanlış-parola"}`); w.Code != http.StatusUnauthorized || !vault.Exists(f.m.path) {
		t.Fatalf("yanlış parolayla kasa silinmemeli: %d", w.Code)
	}
}

// Silinen sunucunun kayıtları kasada kalmaz; aynı adla açılan yeni sunucuya eski sudo parolası gitmez.
func TestVaultForgetsRemovedServer(t *testing.T) {
	f := openVaultFx(t)
	for _, acc := range []string{servers.SudoAccount("WEB1"), servers.KnockAccount("WEB1"), servers.KnockPrevAccount("WEB1"), servers.PassphraseAccount("WEB1"), servers.SudoAccount("DB1")} {
		f.m.v.Set(acc, "x")
	}
	run := func(action string) {
		ts, _, err := f.a.startTask("web1", "", action, action, "server:"+action, "true", nil, t.TempDir(), 24, 80)
		if err != nil {
			t.Fatal(err)
		}
		endTask(t, ts)
		waitDone(t, ts, 5*time.Second)
		<-ts.exited
	}
	run("remove") // kullanıcı vazgeçti: klasör duruyor
	if f.m.sudoFor("web1") == "" {
		t.Fatal("silinmeyen sunucunun kaydı durmalı")
	}
	os.RemoveAll(filepath.Join(f.a.serversDir, "web1"))
	run("remove")
	if n := f.m.v.Names(); !slices.Equal(n, []string{servers.SudoAccount("DB1")}) {
		t.Fatalf("kalan kayıtlar: %v", n)
	}
	f.m.v.Set(servers.SudoAccount("WEB1"), "eski") // klasör elle silinmişti
	if code, err := f.a.createServer("web1", "10.0.0.9", "root", "22", ""); err != nil {
		t.Fatalf("%d %v", code, err)
	}
	if f.m.sudoFor("web1") != "" {
		t.Fatal("yeni sunucu eski parolayı devralmamalı")
	}
}

func TestVaultDestroyMovesKnockToKeychain(t *testing.T) {
	seq, acc := "7000,8000", servers.KnockAccount("WEB1")
	f := openVaultFx(t)
	f.m.v.Set(acc, seq)
	if err := f.m.destroy("ana-parola-1"); !errors.Is(err, errVaultKnock) || !vault.Exists(f.m.path) {
		t.Fatalf("misafir modda dizi kaybolurdu: %v", err)
	}
	f.private = false
	f.kc["bozuk"] = "1"
	if err := f.m.destroy("ana-parola-1"); err == nil || !vault.Exists(f.m.path) || f.m.v == nil {
		t.Fatalf("Keychain'e yazılamadıysa kasa durmalı: %v", err)
	}
	delete(f.kc, "bozuk")
	if err := f.m.destroy("yanlış-parola"); !errors.Is(err, vault.ErrWrongPassword) || len(f.kc) != 0 {
		t.Fatalf("yanlış parola: %v %v", err, f.kc)
	}
	if err := f.m.destroy("ana-parola-1"); !errors.Is(err, errVaultThrottled) {
		t.Fatalf("yanlış denemeden sonra beklenmeli: %v", err)
	}
	f.clock = f.clock.Add(time.Minute)
	f.m.setSudo("web1", kanaryaSudo)
	if err := f.m.destroy("ana-parola-1"); err != nil {
		t.Fatal(err)
	}
	if vault.Exists(f.m.path) || f.m.v != nil || len(f.kc) != 1 || f.kc[acc] != seq || f.closed != 1 {
		t.Fatalf("yalnız dizi taşınmalı, kasa silinip kilitlenmeli: %v", f.kc)
	}
}

// Normal modda kasa varsa knock dizisi oraya yazılır; kasadan önce Keychain'e kaydedilmiş dizi okunmaya devam eder.
func TestKnockStoreInNormalModeWithVault(t *testing.T) {
	platform.SetGuestMode(false)
	f := newVaultFx(t)
	acc := servers.KnockAccount("WEB1")
	if _, ok := f.a.knockSecrets().(vaultFirst); ok || f.a.copyKnocks(Server{Knock: true}) {
		t.Fatal("kasa yokken Keychain kullanılmalı")
	}
	f.m.create("ana-parola-1")
	f.kc[acc] = "1,2,3"
	kc := f.a.knockSecrets()
	if v, ok := kc.Find(acc); !ok || v != "1,2,3" || !kc.Has(acc) {
		t.Fatalf("eski kayıt okunmalı: %q", v)
	}
	if err := kc.Set(acc, "4,5,6"); err != nil {
		t.Fatal(err)
	}
	if v, _ := kc.Find(acc); v != "4,5,6" || f.kc.Has(acc) {
		t.Fatalf("yeni dizi kasada, eskisi Keychain'den silinmiş olmalı: %q %v", v, f.kc)
	}
	f.kc[acc] = "9"
	if !kc.Delete(acc) || kc.Has(acc) {
		t.Fatal("iki yerden de silinmeli")
	}
	if !f.a.copyKnocks(Server{Knock: true}) || f.a.copyKnocks(Server{}) {
		t.Fatal("kopyalanan komut kasayı okuyamaz: vuruşu uygulama göndermeli")
	}
	f.kc[acc] = "9"
	f.m.lock()
	if err := kc.Set(acc, "7"); !errors.Is(err, vault.ErrLocked) || f.kc[acc] != "9" {
		t.Fatalf("kilitliyken yazılamaz ve eskisi silinmez: %v", err)
	}
}

// Misafir mod elle açılmış ama özel ajan yoksa (KEYLAB_GUEST=1) ajan kullanıcınındır: kilit ve kapanış onu boşaltmaz.
func TestVaultLockNeverClearsForeignAgent(t *testing.T) {
	platform.SetGuestMode(true)
	t.Cleanup(func() { platform.SetGuestMode(false) })
	for _, own := range []bool{false, true} {
		a := testApp()
		a.ownAgent = own
		n := 0
		a.vaultM().clearAgent = func() { n++ }
		a.vaultM().lock()
		if (n == 1) != own {
			t.Errorf("özel ajan=%v: -D %d kez", own, n)
		}
	}
}
