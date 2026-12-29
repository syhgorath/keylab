package findings

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeBans(t *testing.T, body string) string {
	t.Helper()
	state := t.TempDir()
	d := filepath.Join(state, "linux-hardening", "web1", "out", "web1")
	if err := os.MkdirAll(d, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, BansFile), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return state
}

func TestLoadBans(t *testing.T) {
	state := writeBans(t, bansHeader+"\n"+
		"meta\tkurulu\t\t1\t0\t0\r\nmeta\tcalisiyor\t\t1\t0\t0\nmeta\tkesildi\t\t0\t0\t0\n"+
		"jail\tsshd\t2\t5\t600\t-1\njail\tkötü;ad\t1\t5\t600\t600\njail\teksi\t-2\t5\t600\t600\n"+
		"engel\tsshd\t198.51.100.7\t100\t700\t0\nengel\tsshd\t2001:db8::1\t100\t0\t0\nengel\tnginx\t203.0.113.0/24\t1\t2\t0\n"+
		"engel\tsshd\t1.2.3.4;id\t1\t2\t0\nengel\tsshd\tfe80::1%eth0\t1\t2\t0\nengel\tsshd\t<b>\t1\t2\t0\nengel\tsshd\t1.2.3.4\tx\t2\t0\nengel\tsshd\t1.2.3.4\t1\t2\nengel\tsshd\t1.2.3.4\t1\t2\t0\tx\n"+
		"servis\tnginx\t\t1\t0\t0\nservis\tapache\t\t0\t0\t0\nyeni\ta\tb\t1\t1\t1\n")
	b, err := LoadBans(state, "linux-hardening", "web1")
	if err != nil || b == nil {
		t.Fatal(b, err)
	}
	if !b.Installed || !b.Running || b.Cut || b.Read == 0 || len(b.Services) != 2 || !b.Services["nginx"] || b.Services["apache"] {
		t.Errorf("durum: %+v", b)
	}
	if len(b.Jails) != 1 || b.Jails[0] != (Jail{Name: "sshd", Banned: 2, MaxRetry: 5, FindTime: 600, BanTime: -1}) {
		t.Errorf("jail: %+v", b.Jails)
	}
	want := []Ban{{"sshd", "198.51.100.7", 100, 700}, {"sshd", "2001:db8::1", 100, 0}, {"nginx", "203.0.113.0/24", 1, 2}}
	if len(b.Bans) != len(want) {
		t.Fatalf("engeller: %+v", b.Bans)
	}
	for i := range want {
		if b.Bans[i] != want[i] {
			t.Errorf("%d: %+v", i, b.Bans[i])
		}
	}
}

func TestLoadBansLimits(t *testing.T) {
	b, err := LoadBans(writeBans(t, bansHeader+"\n"+strings.Repeat("engel\tsshd\t192.0.2.1\t1\t2\t0\n", maxBanRows+5)), "linux-hardening", "web1")
	if err != nil || len(b.Bans) != maxBanRows || !b.Cut {
		t.Errorf("sınır: %v %v", len(b.Bans), err)
	}
	if b, err := LoadBans(writeBans(t, bansHeader+"\nmeta\tkesildi\t\t1\t0\t0\n"), "linux-hardening", "web1"); err != nil || !b.Cut {
		t.Errorf("sunucuda kesildi: %+v %v", b, err)
	}
	if _, err := LoadBans(writeBans(t, "baska\n"), "linux-hardening", "web1"); !errors.Is(err, ErrBansHeader) {
		t.Errorf("başlık: %v", err)
	}
	if _, err := LoadBans(t.TempDir(), "linux-hardening", "../x"); !errors.Is(err, ErrBadArgs) {
		t.Errorf("kötü ad: %v", err)
	}
	if b, err := LoadBans(t.TempDir(), "linux-hardening", "web1"); b != nil || err != nil {
		t.Errorf("dosya yok: %+v %v", b, err)
	}
}
