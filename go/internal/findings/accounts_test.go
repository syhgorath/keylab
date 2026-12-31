package findings

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func accState(t *testing.T, body string) string {
	t.Helper()
	d := t.TempDir()
	p := filepath.Join(d, "linux-hardening", "web", "out", "web")
	if err := os.MkdirAll(p, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p, AccountsFile), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestLoadAccounts(t *testing.T) {
	row := func(c ...string) string { return strings.Join(append(c, make([]string, 11-len(c))...), "\t") + "\n" }
	fp := "SHA256:" + strings.Repeat("a", 43)
	acc := func(name, uid, kind, sudo, from, pw, lock, last, mark, home string) string {
		return row("hesap", name, uid, kind, sudo, from, pw, lock, last, mark, home)
	}
	body := accountsHeader + "\n" + row("meta", "sudo_kurulu", "1") + row("meta", "ssh_sinirli", "1") + row("meta", "iki_adim", "0") +
		acc("ben", "1000", "kisi", "tam", "grup", "kapali", "0", "1700000000", "ben,son_yonetici", "/home/ben") +
		acc("ayse", "1001", "kisi", "", "", "var", "1", "", "anahtar_okunamadi", strings.Repeat("ş", 250)) +
		row("anahtar", "ben", fp, "ssh-ed25519", "", "", "", "", "", "korumali,secenekli", "<b>mac</b>") +
		// bozuk satırlar
		acc("ben", "1000", "kisi", "", "", "var", "0", "", "", "/iki") + acc("a;id", "1", "kisi", "", "", "var", "0", "", "", "/") + acc("-r", "1", "kisi", "", "", "var", "0", "", "", "/") +
		acc("x", "-1", "kisi", "", "", "var", "0", "", "", "/") + acc("x", "1", "baska", "", "", "var", "0", "", "", "/") + acc("x", "1", "kisi", "hepsi", "", "var", "0", "", "", "/") +
		acc("x", "1", "kisi", "", "nereden", "var", "0", "", "", "/") + acc("x", "1", "kisi", "", "", "$6$ozet", "0", "", "", "/") + "hesap\tkisa\n" +
		row("anahtar", "yok", fp, "ssh-ed25519") + row("anahtar", "ben", fp+"x", "ssh-ed25519") + row("anahtar", "ben", fp, "<b>")
	w, err := LoadAccounts(accState(t, body), "linux-hardening", "web")
	if err != nil || w == nil {
		t.Fatal(w, err)
	}
	if !w.Sudo || !w.Limited || w.TwoStep || w.Cut || w.Read == 0 || len(w.Accounts) != 2 {
		t.Fatalf("üst bilgi: %+v", w)
	}
	a, b := w.Accounts[0], w.Accounts[1]
	if a.Name != "ben" || !a.Me || !a.LastAdmin || a.Sudo != "tam" || a.SudoFrom != "grup" || a.Locked || a.Last != 1700000000 || len(a.Keys) != 1 || a.Keys[0] != (AccountKey{fp, "ssh-ed25519", "<b>mac</b>", true, true}) {
		t.Errorf("ben: %+v", a)
	}
	if !b.Locked || !b.KeysHidden || b.Last != 0 || b.Me || len(b.Keys) != 0 || len([]rune(b.Home)) != 201 {
		t.Errorf("ayse: %+v", b)
	}
}

func TestLoadAccountsEdges(t *testing.T) {
	if w, err := LoadAccounts(t.TempDir(), "linux-hardening", "web"); w != nil || err != nil {
		t.Error("dosya yokken nil beklenir", w, err)
	}
	if _, err := LoadAccounts(t.TempDir(), "linux-hardening", "../x"); !errors.Is(err, ErrBadArgs) {
		t.Error(err)
	}
	if _, err := LoadAccounts(accState(t, "baska\n"), "linux-hardening", "web"); !errors.Is(err, ErrAccountsHeader) {
		t.Error(err)
	}
	var b strings.Builder
	b.WriteString(accountsHeader + "\n")
	for i := 0; i <= maxAccounts; i++ {
		fmt.Fprintf(&b, "hesap\tu%d\t%d\tkisi\t\t\tvar\t0\t\t\t/\n", i, 1000+i)
	}
	if w, _ := LoadAccounts(accState(t, b.String()), "linux-hardening", "web"); w == nil || len(w.Accounts) != maxAccounts || !w.Cut {
		t.Error("sınır aşımı söylenmeli")
	}
}
