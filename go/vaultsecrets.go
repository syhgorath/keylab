package main

import (
	"errors"
	"fmt"
	"io"
	"keylab/internal/platform"
	"keylab/internal/servers"
	"keylab/internal/vault"
)

// vaultSecrets: platform.Secrets arayüzünü şifreli kasayla gerçekler. Misafir (USB) modda Keychain yoktur; knock dizisi gibi sırlar (KnockAccount)
// kasada tutulur ve mevcut knock kodu (cli.Servers, servers.PreConnect) değişmeden kasayı "gizli değer deposu" olarak kullanır. Yalnız KASA AÇIKKEN çalışır:
// kilitliyken Find/Has bulamaz, Set/Delete hata verir. Yalnız uygulama sürecinde kullanılır (alt süreçler kasaya erişemez; knock zaten süreç içinde gönderilir).
type vaultSecrets struct{ m *vaultMgr }

var errVaultNoInteractive = errors.New("kasa etkileşimli giriş desteklemez")

func (s vaultSecrets) Find(account string) (string, bool) {
	s.m.mu.Lock()
	defer s.m.mu.Unlock()
	if s.m.v == nil {
		return "", false
	}
	return s.m.v.Get(account)
}

func (s vaultSecrets) Has(account string) bool { _, ok := s.Find(account); return ok }

func (s vaultSecrets) Delete(account string) bool {
	s.m.mu.Lock()
	defer s.m.mu.Unlock()
	if s.m.v == nil {
		return false
	}
	ok, err := s.m.v.Delete(account)
	return ok && err == nil
}

func (s vaultSecrets) Set(account, value string) error {
	s.m.mu.Lock()
	defer s.m.mu.Unlock()
	if s.m.v == nil {
		return vault.ErrLocked
	}
	s.m.lastTouch = s.m.now()
	return s.m.v.Set(account, value)
}

func (s vaultSecrets) SetInteractive(string, io.Reader, io.Writer, io.Writer) error {
	return errVaultNoInteractive
}

func (s vaultSecrets) Available() bool {
	s.m.mu.Lock()
	defer s.m.mu.Unlock()
	return s.m.v != nil
}

var _ platform.Secrets = vaultSecrets{}

// vaultFirst: normal modda kasa varken knock deposu. Yazılan değer kasaya gider ve Keychain'deki eskisi silinir; kasada olmayan (kasadan önce
// kaydedilmiş) diziler Keychain'den okunmaya devam eder.
type vaultFirst struct {
	vaultSecrets
	kc platform.Secrets
}

func (s vaultFirst) Find(account string) (string, bool) {
	if v, ok := s.vaultSecrets.Find(account); ok {
		return v, true
	}
	return s.kc.Find(account)
}

func (s vaultFirst) Has(account string) bool { return s.vaultSecrets.Has(account) || s.kc.Has(account) }

func (s vaultFirst) Delete(account string) bool {
	a, b := s.vaultSecrets.Delete(account), s.kc.Delete(account)
	return a || b
}

func (s vaultFirst) Set(account, value string) error {
	if err := s.vaultSecrets.Set(account, value); err != nil {
		return err
	}
	s.kc.Delete(account)
	return nil
}

// knockSecrets: knock dizisinin saklandığı depo: misafir modda şifreli kasa; normal modda kasa oluşturulmuşsa kasa (eskiler için Keychain), yoksa Keychain.
func (a *App) knockSecrets() platform.Secrets {
	m := a.vaultM()
	if platform.GuestMode() {
		return vaultSecrets{m}
	}
	if m.inUse() {
		return vaultFirst{vaultSecrets{m}, m.keychain()}
	}
	return platform.Default()
}

// knockFail: vuruş adımının kullanıcıya gösterilen hatası. Vuruş gidip port açılmadıysa "gönderilemedi" denmez.
func (a *App) knockFail(err error) error {
	if errors.Is(err, servers.ErrKnockClosed) {
		return fmt.Errorf("Port knocking: %w", err)
	}
	return fmt.Errorf("knock gönderilemedi: %w", a.knockErr(err))
}

// knockErr: misafir modda "Keychain'de yok" yerine gerçek nedeni söyler (kasa yok / dizi kasada yok).
// YALNIZ dizi eksikliğini çevirir; başka hatalar (geçersiz ad, bozuk ayar...) olduğu gibi geçer, yoksa asıl neden gizlenir.
func (a *App) knockErr(err error) error {
	if err == nil || !platform.GuestMode() || !errors.Is(err, servers.ErrKnockSeqMissing) {
		return err
	}
	if !vault.Exists(a.vaultM().path) {
		return errors.New("misafir (USB) modda knock dizisi şifreli kasada tutulur: önce Ayarlar > Şifreli kasa'dan kasayı oluşturun")
	}
	if !(vaultSecrets{a.vaultM()}).Available() {
		return errors.New("şifreli kasa kilitli: knock dizisi okunamadı; önce kasayı açın")
	}
	return errors.New("knock dizisi şifreli kasada yok; sunucu sayfasındaki Port knocking ayarından kaydedin")
}
