package envx

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestKnownHostsOption(t *testing.T) {
	t.Setenv("KEYLAB_KNOWN_HOSTS", "")
	t.Setenv("SSHPOCKET_KNOWN_HOSTS", "")
	if got := KnownHostsOption(); got != nil {
		t.Fatalf("ayarsız: %v", got)
	}
	t.Setenv("SSHPOCKET_KNOWN_HOSTS", "/eski/kh") // eski ad geriye uyumlu
	if got := strings.Join(KnownHostsOption(), " "); got != "-o UserKnownHostsFile=/eski/kh" {
		t.Fatalf("eski ad: %q", got)
	}
	t.Setenv("KEYLAB_KNOWN_HOSTS", "/yeni/kh") // yeni ad kazanır
	if got := strings.Join(KnownHostsOption(), " "); got != "-o UserKnownHostsFile=/yeni/kh" {
		t.Fatalf("yeni ad: %q", got)
	}
}

// ssh, UserKnownHostsFile değerini boşluktan bölüp birden çok dosya sayar: boşluklu yol ("USB DISK") değerin İÇİNDE çift tırnaklı olmalı.
func TestKnownHostsOptionQuotesSpaces(t *testing.T) {
	for path, want := range map[string]string{
		"/Volumes/USB DISK/state/known_hosts": `UserKnownHostsFile="/Volumes/USB DISK/state/known_hosts"`,
		"/a\tb/kh":                            "UserKnownHostsFile=\"/a\tb/kh\"",
		`/a "b" \c/kh`:                        `UserKnownHostsFile="/a \"b\" \\c/kh"`,
		"/bosluksuz/kh":                       "UserKnownHostsFile=/bosluksuz/kh",
		`/bosluksuz"tirnak\kh`:                `UserKnownHostsFile=/bosluksuz"tirnak\kh`, // boşluksuz yol olduğu gibi kalır
	} {
		t.Setenv("KEYLAB_KNOWN_HOSTS", path)
		opt := KnownHostsOption()
		if len(opt) != 2 || opt[0] != "-o" || opt[1] != want {
			t.Errorf("%q: %q, beklenen %q", path, opt, want)
			continue
		}
		if got, ok := KnownHostsPath(opt[1]); !ok || got != path {
			t.Errorf("geri okuma %q: %q %v", path, got, ok)
		}
	}
	if _, ok := KnownHostsPath("ServerAliveInterval=30"); ok {
		t.Error("başka seçenek known_hosts sayıldı")
	}
}

// Gerçek ssh ile: sshd ağda dinlemeden (ProxyCommand, inetd kipi) çalışır; ~/.ssh okunmaz. Anahtar doğrulanırsa sonuç "Permission denied"
// (kimlik doğrulama denenmez), doğrulanmazsa "Host key verification failed" olur.
func TestKnownHostsOptionWithRealSSH(t *testing.T) {
	sshd, err := exec.LookPath("sshd")
	if err != nil {
		sshd = "/usr/sbin/sshd"
	}
	for _, bin := range []string{sshd, "ssh", "ssh-keygen"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skip(bin + " yok")
		}
	}
	dir := t.TempDir()
	hostKey, cfg := filepath.Join(dir, "host"), filepath.Join(dir, "sshd_config")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", hostKey).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v %s", err, out)
	}
	pub, err := os.ReadFile(hostKey + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, []byte("HostKey "+hostKey+"\nPidFile none\nUsePAM no\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	try := func(sub string) string {
		kh := filepath.Join(dir, sub, "known_hosts")
		if err := os.MkdirAll(filepath.Dir(kh), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(kh, []byte("keylab-test "+string(pub)), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("KEYLAB_KNOWN_HOSTS", kh)
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		args := append([]string{"-F", "none", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes", "-o", "GlobalKnownHostsFile=none",
			"-o", "PreferredAuthentications=none", "-o", "ProxyCommand=" + sshd + " -i -f " + cfg}, KnownHostsOption()...)
		out, _ := exec.CommandContext(ctx, "ssh", append(args, "deneme@keylab-test", "true")...).CombinedOutput()
		return string(out)
	}
	if out := try("bosluksuz"); !strings.Contains(out, "Permission denied") {
		t.Skipf("yerel sshd bu ortamda çalışmıyor: %s", out)
	}
	if out := try("USB DISK"); !strings.Contains(out, "Permission denied") {
		t.Fatalf("boşluklu known_hosts yolunda anahtar doğrulanmadı: %s", out)
	}
}
