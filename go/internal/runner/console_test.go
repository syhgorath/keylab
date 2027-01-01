package runner

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Sahte ssh: uzak komutu yerelde koşar; sahte sudo parolayı denetler, sahte qm gelen parolayı ve veriyi yansıtır.
const (
	consoleSSH  = "#!/bin/bash\nprintf '%s\\n' \"$@\" >> \"$CON_LOG\"\nexec sh -c \"${@: -1}\"\n"
	consoleSudo = "#!/bin/bash\nwhile [[ $1 == -* ]]; do [[ $1 == -p ]] && shift; shift; done\nif [[ -z $CON_NOPASS ]]; then IFS= read -r pw; [[ $pw == dogru ]] || { echo 'sudo: olmaz' >&2; exit 1; }; fi\nexec \"$@\"\n"
	consoleQM   = "#!/bin/bash\necho \"qm $* $LC_PVE_TICKET\"\n[[ -n $CON_RC ]] && exit \"$CON_RC\"\nIFS= read -r l; echo \"geldi:$l\"\n"
)

func runConsole(t *testing.T, vmid, first, stdin string) (rc int, screen, term, args string) {
	t.Helper()
	w := newWorld(t)
	for n, b := range map[string]string{"ssh": consoleSSH, "sudo": consoleSudo, "qm": consoleQM} {
		os.WriteFile(filepath.Join(w.shared, "tools", n), []byte(b), 0o755)
	}
	log := filepath.Join(t.TempDir(), "log")
	t.Setenv("CON_LOG", log)
	srv := filepath.Join(t.TempDir(), "srv")
	os.MkdirAll(srv, 0o700)
	os.WriteFile(filepath.Join(srv, "server.env"), []byte("IP=10.0.0.5\nUSER=deploy\nKEY="+w.key+"\n"), 0o600)
	in, toChild, _ := os.Pipe()
	fromChild, out, _ := os.Pipe()
	t.Cleanup(func() { in.Close(); toChild.Close(); fromChild.Close() })
	io.WriteString(toChild, first+"merhaba\n") // boru açık kalır: VM kapanınca yine de bitmeli
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var tty bytes.Buffer
	c := &CLI{ServersDir: filepath.Dir(srv), KnownHosts: w.known, Ctx: ctx, Stdin: strings.NewReader(stdin), Stdout: &tty, Stderr: &tty, Sudo: savedSudoForTest}
	rc = c.VMConsole("srv", vmid, in, out)
	if ctx.Err() != nil {
		t.Fatal("konsol bitmedi")
	}
	out.Close()
	b, _ := io.ReadAll(fromChild)
	a, _ := os.ReadFile(log)
	return rc, string(b), tty.String(), string(a)
}

func TestVMConsole(t *testing.T) {
	for _, nopass := range []string{"", "1"} {
		t.Setenv("CON_NOPASS", nopass)
		rc, screen, term, args := runConsole(t, "105", "Ab3dEf9h\n", "dogru\n")
		if rc != 0 || screen != "qm vncproxy 105 Ab3dEf9h\ngeldi:merhaba\n" {
			t.Errorf("parolasız sudo=%q: rc=%d ekran=%q\n%s", nopass, rc, screen, term)
		}
		if strings.Contains(args+term, "dogru") || strings.Contains(args+term, "Ab3dEf9h") {
			t.Errorf("parola komut satırında ya da terminalde:\n%s\n%s", args, term)
		}
		if !strings.Contains(term, "srv sunucusundaki deploy") {
			t.Errorf("istem hangi sunucunun parolası olduğunu yazmalı:\n%s", term)
		}
		if !strings.Contains(args, "StrictHostKeyChecking=yes") {
			t.Errorf("ssh seçenekleri eksik:\n%s", args)
		}
	}
}

func TestVMConsoleRefusals(t *testing.T) {
	for name, c := range map[string]struct {
		vmid, first, stdin, qm string
		rc                     int
	}{
		"kötü numara":   {"105;id", "Ab3dEf9h\n", "dogru\n", "", 2},
		"kötü anahtar":  {"105", "Ab3dEf9\"\n", "dogru\n", "", 2},
		"yanlış parola": {"105", "Ab3dEf9h\n", "yanlis\n", "", Refused},
		"qm hatası":     {"105", "Ab3dEf9h\n", "dogru\n", "7", 7},
	} {
		t.Setenv("CON_RC", c.qm)
		rc, screen, term, _ := runConsole(t, c.vmid, c.first, c.stdin)
		if rc != c.rc || c.qm == "" && screen != "" {
			t.Errorf("%s: rc=%d ekran=%q\n%s", name, rc, screen, term)
		}
	}
}
