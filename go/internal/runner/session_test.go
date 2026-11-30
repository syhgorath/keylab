//go:build !windows

package runner

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"keylab/internal/sshsession"
)

// Açık ortak oturum varsa motorun ssh'ı ve Ansible aynı soketten geçer; yoksa seçenekler eskisiyle aynıdır.
func TestSharedSessionReachesEngineAndAnsible(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "kl-t")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	t.Setenv(sshsession.EnvDir, dir)
	t.Setenv("ANSIBLE_SSH_ARGS", "")
	ec := &ExecCtx{User: "u", Host: "h", Port: "22", Key: "/k", PkgDir: t.TempDir(), BinDir: "/b"}
	has := func(env []string) string {
		for _, e := range env {
			if strings.HasPrefix(e, "ANSIBLE_SSH_ARGS=") && e != "ANSIBLE_SSH_ARGS=" {
				return e
			}
		}
		return ""
	}
	if strings.Contains(strings.Join(sshBase(ec), " "), "Control") || has(ec.ansibleEnv("30")) != "" {
		t.Fatal("oturum yokken ssh ve Ansible değişmemeli")
	}
	p := sshsession.Path("u", "h", "22")
	l, err := net.Listen("unix", p)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if got := strings.Join(sshBase(ec), " "); !strings.HasPrefix(got, "-o ControlPath="+p+" -o ControlMaster=no -o BatchMode=yes") {
		t.Fatalf("motor: %s", got)
	}
	if got := has(ec.ansibleEnv("30")); got != "ANSIBLE_SSH_ARGS=-C -o ControlMaster=no -o ControlPath="+p {
		t.Fatalf("Ansible: %q", got)
	}
	if got := strings.Join(SSHOptionsFor("u", "baska", "22"), " "); strings.Contains(got, "Control") {
		t.Fatalf("başka sunucu: %s", got)
	}
}

func TestSSHHintTwoFactor(t *testing.T) {
	if h := SSHHint([]byte("u@h: Permission denied (keyboard-interactive).")); !strings.Contains(h, "iki adımlı giriş") {
		t.Fatalf("ipucu: %q", h)
	}
	if h := SSHHint([]byte("u@h: Permission denied (publickey).")); !strings.Contains(h, "Anahtar reddedildi") {
		t.Fatalf("ipucu: %q", h)
	}
}

func TestServerTarget(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "s1"), 0o700)
	os.WriteFile(filepath.Join(root, "s1", "server.env"), []byte("IP=10.0.0.9\nUSER=ali\n"), 0o600)
	u, h, p, k, err := ServerTarget(root, "s1")
	if err != nil || u != "ali" || h != "10.0.0.9" || p != "22" || k != filepath.Join(root, "s1", "id_ed25519_s1") {
		t.Fatalf("%s %s %s %s %v", u, h, p, k, err)
	}
	for _, bad := range []string{"yok", "../s1", ""} {
		if _, _, _, _, err := ServerTarget(root, bad); err == nil {
			t.Errorf("%q kabul edildi", bad)
		}
	}
}
