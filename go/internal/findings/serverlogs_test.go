package findings

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeLogs(t *testing.T, body string) string {
	t.Helper()
	state := t.TempDir()
	d := filepath.Join(state, "linux-hardening", "web1", "out", "web1")
	if err := os.MkdirAll(d, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, LogsFile), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return state
}

func TestLoadServerLogs(t *testing.T) {
	state := writeLogs(t, logsHeader+"\n"+
		"9\t9\tmeta\t1\tgun\t\t7\n9\t9\tmeta\t1\teski\t\t5\n9\t9\tmeta\t1\tkesildi\t\t0\n9\t9\tmeta\t1\tgun\t\t-1\n"+
		"200\t100\tred\t12\troot, admin\t198.51.100.7\t\r\n"+
		"200\t100\tred\t3\troot\t198.51.100.8\t\n"+
		"150\t150\thata\t1\tnginx\t\ta\x1b[31mb "+strings.Repeat("x", 500)+"\n"+
		"1\t1\tyeni_tur\t1\ta\tb\tc\n-1\t1\tred\t1\ta\tb\tc\n1\t1\tred\tcok\ta\tb\tc\n1\t1\tred\t1\ta\tb\n1\t1\tred\t1\ta\tb\tc\td\n999999999999\t1\tred\t1\ta\tb\tc\n")
	l, err := LoadServerLogs(state, "linux-hardening", "web1")
	if err != nil || l == nil {
		t.Fatal(l, err)
	}
	if l.Days != 7 || l.Oldest != 5 || l.Cut || l.Read == 0 || l.Counts["red"] != 15 || l.Counts["hata"] != 1 || len(l.Counts) != 2 || len(l.Rows) != 3 {
		t.Fatalf("özet: %+v", l)
	}
	if r := l.Rows[0]; r != (LogRow{Last: 200, First: 100, Kind: "red", Count: 12, Subject: "root, admin", Source: "198.51.100.7"}) {
		t.Errorf("satır: %+v", r)
	}
	if d := l.Rows[2].Detail; strings.Contains(d, "\x1b") || len([]rune(d)) != maxField {
		t.Errorf("ayrıntı temizlenmedi: %q", d)
	}
}

func TestLoadServerLogsEdges(t *testing.T) {
	if l, err := LoadServerLogs(t.TempDir(), "linux-hardening", "web1"); l != nil || err != nil {
		t.Errorf("dosya yok: %v %v", l, err)
	}
	if _, err := LoadServerLogs(t.TempDir(), "linux-hardening", "../x"); !errors.Is(err, ErrBadArgs) {
		t.Errorf("kötü ad: %v", err)
	}
	for _, body := range []string{"", "kimlik\trisk\n", logsHeader + "\tyeni\n"} {
		if _, err := LoadServerLogs(writeLogs(t, body), "linux-hardening", "web1"); !errors.Is(err, ErrLogHeader) {
			t.Errorf("%q: %v", body, err)
		}
	}
	l, err := LoadServerLogs(writeLogs(t, logsHeader+"\n"+strings.Repeat("1\t1\tred\t1\ta\tb\tc\n", maxLogRows+5)), "linux-hardening", "web1")
	if err != nil || len(l.Rows) != maxLogRows || !l.Cut {
		t.Errorf("sınır: %v", err)
	}
}
