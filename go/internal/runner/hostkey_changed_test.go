//go:build !windows

package runner

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"keylab/internal/sshsession"
	"keylab/internal/trust"
)

const yeniIz = "SHA256:YENIyeniYENIyeniYENIyeniYENIyeniYENIyeniYEN"

func degismisUyari(file string) string {
	return "@    WARNING: REMOTE HOST IDENTIFICATION HAS CHANGED!     @\nThe fingerprint for the ED25519 key sent by the remote host is\n" + yeniIz +
		".\nPlease contact your system administrator.\nOffending ED25519 key in " + file + ":1\nHost key verification failed."
}

// Yeni giriş: sebep değişmiş anahtarsa bekleyip yeniden denenmez; iki parmak izi gösterilir, kayıt ve eski bağlantı durur.
func TestFreshLoginChangedHostKeyStopsAtOnce(t *testing.T) {
	w := newFresh(t, 9, devNull(t))
	std := oldSocket(t)
	_, pub := realKey(t, t.TempDir())
	known := filepath.Join(t.TempDir(), "known_hosts")
	os.WriteFile(known, []byte("h "+pub+"\n"), 0o600)
	t.Setenv("SSHPOCKET_KNOWN_HOSTS", known)
	t.Setenv("FRESH_WARN", degismisUyari(known))
	knocks := 0
	_, err := w.cli.freshLogin("u", "h", "22", "/k", func() error { knocks++; return nil })
	if err == nil || !strings.Contains(err.Error(), "SSH anahtarı değişmiş") || w.tries() != "1" || knocks != 1 {
		t.Fatalf("ilk denemede bırakmalı: %v, deneme %s, vuruş %d", err, w.tries(), knocks)
	}
	old := sshsession.StoredFingerprints(known, "h")
	if out := w.out.String(); len(old) != 1 || !strings.Contains(out, old[0]) || !strings.Contains(out, yeniIz) || !strings.Contains(out, sshsession.HostKeyNextStep) {
		t.Fatalf("iki parmak izi ve sonraki adım görünmeli, kayıt durmalı: %v\n%s", old, out)
	}
	if sshsession.Path("u", "h", "22") != std || !isSocket(std) {
		t.Fatal("eski bağlantı kalmalı")
	}
}

// Paket eylemi (toplu işlem de bu yoldan geçer): eylem başlamaz, durum parmak izleriyle anlatılır.
func TestRunExplainsChangedHostKey(t *testing.T) {
	w := newWorld(t)
	root := t.TempDir()
	comps, srv := filepath.Join(root, "components"), filepath.Join(root, "servers", "srv")
	pkg := filepath.Join(comps, "demo", "0.1.0")
	os.MkdirAll(filepath.Join(pkg, "scripts"), 0o755)
	os.MkdirAll(srv, 0o700)
	os.WriteFile(filepath.Join(pkg, "component.json"), []byte(`{"id":"demo","version":"0.1.0","sshpocket_api":1,"runner":"script",
	 "profiles":[{"id":"ubuntu-26.04","status":"supported"}],
	 "actions":{"durum":{"cmd":"scripts/d.sh","effects":[],"requires_sudo":false,"confirm":"none"}},"vars":[]}`), 0o644)
	os.WriteFile(filepath.Join(pkg, "scripts", "d.sh"), []byte("echo x\n"), 0o755)
	os.WriteFile(filepath.Join(comps, "demo", "current"), []byte("0.1.0\n"), 0o644)
	files, err := trust.DigestTree(pkg)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(comps, "demo", "0.1.0.files"), []byte(strings.Join(files, "\n")+"\n"), 0o644)
	pub, _ := os.ReadFile(w.key + ".pub")
	f := strings.Fields(string(pub))
	os.WriteFile(filepath.Join(root, "components.lock"), []byte("[demo]\nrepo = o/demo\nversion = 0.1.0\nsha256 = "+strings.Repeat("a", 64)+
		"\nsigners = sshpocket-component namespaces=\"sshpocket-component\" "+f[0]+" "+f[1]+"\n"), 0o644)
	os.WriteFile(filepath.Join(srv, "server.env"), []byte("IP=10.0.0.5\nUSER=deploy\nKEY="+w.key+"\n"), 0o600)
	os.WriteFile(filepath.Join(w.shared, "tools", "ssh"), []byte("#!/bin/bash\nprintf '%s\\n' \"$HK_WARN\" >&2\nexit 255\n"), 0o755)
	run := func(file string) (int, string) {
		t.Setenv("HK_WARN", degismisUyari(file))
		var out bytes.Buffer
		c := &CLI{ComponentsDir: comps, LockPath: filepath.Join(root, "components.lock"), ServersDir: filepath.Join(root, "servers"), StateDir: t.TempDir(), KnownHosts: w.known,
			Ctx: context.Background(), Stdin: strings.NewReader(""), Stdout: &out, Stderr: &out}
		return c.Run("demo", "durum", "srv"), out.String()
	}
	rc, out := run(w.known)
	if rc != Refused || !strings.Contains(out, sshsession.HostKeyChangedTitle) || !strings.Contains(out, w.fp) || !strings.Contains(out, yeniIz) || !strings.Contains(out, sshsession.HostKeyNextStep) {
		t.Fatalf("rc=%d\n%s", rc, out)
	}
	// başka dosyayı gösteren uyarı: kısa ipucu
	if rc, out = run("/baska/known_hosts"); rc != Refused || strings.Contains(out, sshsession.HostKeyChangedTitle) || !strings.Contains(out, "DEĞİŞMİŞ") {
		t.Fatalf("rc=%d\n%s", rc, out)
	}
}
