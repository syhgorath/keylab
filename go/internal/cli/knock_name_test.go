package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"keylab/internal/servers"
)

// noSecrets: dizi deposu; çağrılırsa test düşer (knock kapalıyken depoya hiç dokunulmamalı).
type noSecrets struct{ t *testing.T }

func (n noSecrets) Find(string) (string, bool) {
	n.t.Helper()
	n.t.Error("depo okundu")
	return "", false
}
func (n noSecrets) Has(string) bool          { return false }
func (n noSecrets) Delete(string) bool       { return false }
func (n noSecrets) Set(string, string) error { return nil }
func (n noSecrets) SetInteractive(string, io.Reader, io.Writer, io.Writer) error {
	return nil
}
func (n noSecrets) Available() bool { return true }

// emptySecrets: depo var ama dizi yok.
type emptySecrets struct{ noSecrets }

func (emptySecrets) Find(string) (string, bool) { return "", false }

func knockDir(t *testing.T, name, env string) string {
	t.Helper()
	root := t.TempDir()
	d := filepath.Join(root, name)
	if err := os.MkdirAll(d, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "server.env"), []byte("IP=127.0.0.1\nUSER=u\nPORT=22\n"+env), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

// Knock kapalıyken sunucu adı kuralı aranmaz: terminal/oturum açılışı tireli, büyük harfli ya da noktalı adlarda da çalışmalı.
func TestSendKnockWithDisabledKnockAcceptsAnySafeName(t *testing.T) {
	for _, name := range []string{"web1", "lima-ubuntu", "Web-1", "db.prod", "_x", strings.Repeat("a", 64)} {
		root := knockDir(t, name, "")
		if err := SendKnockWith(context.Background(), noSecrets{t}, root, name); err != nil {
			t.Errorf("%q: knock kapalıyken hata olmamalı: %v", name, err)
		}
	}
}

// Yol kaçışı ve geçersiz adlar knock kapalı da olsa reddedilir (servers/ dışına çıkılamaz).
func TestSendKnockWithRejectsUnsafeNames(t *testing.T) {
	root := knockDir(t, "web1", "")
	for _, name := range []string{"", ".", "..", "../web1", "a/b", "-x", ".gizli", "a b", "a\nb", strings.Repeat("a", 65)} {
		err := SendKnockWith(context.Background(), noSecrets{t}, root, name)
		if err == nil || !strings.Contains(err.Error(), "geçersiz sunucu adı") {
			t.Errorf("%q: reddedilmeli, dönen: %v", name, err)
		}
	}
	// servers/ dışındaki bir klasörün server.env'i (KNOCK=keychain) okunmamalı
	outside := t.TempDir()
	os.WriteFile(filepath.Join(outside, "server.env"), []byte("IP=127.0.0.1\nKNOCK=keychain\n"), 0o600)
	rel, _ := filepath.Rel(root, outside)
	if err := SendKnockWith(context.Background(), noSecrets{t}, root, rel); err == nil {
		t.Errorf("yol kaçışı (%s) kabul edildi", rel)
	}
}

// Knock açıkken ad, knock hesabının çakışmasız eşlenmesi için sıkı kurala uymalı; ileti nedeni açıkça söyler (kasa/Keychain demez).
func TestSendKnockWithEnabledKnockNeedsStrictName(t *testing.T) {
	root := knockDir(t, "lima-ubuntu", "KNOCK=keychain\n")
	err := SendKnockWith(context.Background(), noSecrets{t}, root, "lima-ubuntu")
	if err == nil || !strings.Contains(err.Error(), "küçük harf") || errors.Is(err, servers.ErrKnockSeqMissing) {
		t.Fatalf("ad kuralı iletisi beklenirdi, dönen: %v", err)
	}
	if strings.Contains(err.Error(), "Keychain") || strings.Contains(err.Error(), "kasa") {
		t.Errorf("ileti depoyu suçlamamalı: %v", err)
	}
	root = knockDir(t, "Web1", "KNOCK=keychain\n")
	if err := SendKnockWith(context.Background(), noSecrets{t}, root, "Web1"); err == nil {
		t.Error("büyük harfli ad knock açıkken kabul edildi (web1 ile aynı hesaba düşerdi)")
	}
}

// Dizi eksikse hata sentinel'dir (çağıran errors.Is ile ayırt eder) ve iletisi değişmedi.
func TestSendKnockWithMissingSequenceIsSentinel(t *testing.T) {
	root := knockDir(t, "web1", "KNOCK=keychain\n")
	err := SendKnockWith(context.Background(), emptySecrets{noSecrets{t}}, root, "web1")
	if !errors.Is(err, servers.ErrKnockSeqMissing) {
		t.Fatalf("ErrKnockSeqMissing beklenirdi: %v", err)
	}
	if err.Error() != "Knock dizisi Keychain'de yok; 'Knock ayarları'nı yapın" {
		t.Errorf("ileti değişti: %q", err)
	}
}
