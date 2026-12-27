//go:build !windows

package sshsession

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// shortDir: unix soket yolu kısa kalsın diye /tmp altında.
func shortDir(t *testing.T) string {
	t.Helper()
	d, err := os.MkdirTemp("/tmp", "kl-t")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(d) })
	return d
}

// staleSocket: karşısında ssh olmayan bir soket dosyası.
func staleSocket(t *testing.T, p string) {
	t.Helper()
	l, err := net.Listen("unix", p)
	if err != nil {
		t.Fatal(err)
	}
	l.(*net.UnixListener).SetUnlinkOnClose(false)
	l.Close()
}

func TestOffWithoutEnv(t *testing.T) {
	t.Setenv(EnvDir, "")
	if Dir() != "" || Path("u", "h", "22") != "" || Active("u", "h", "22") || Options("u", "h", "22") != nil {
		t.Fatal("ortam değişkeni yokken ortak bağlantı kapalı olmalı")
	}
	if _, ok := AnsibleArgs("u", "h", "22", ""); ok {
		t.Fatal("Ansible'a seçenek eklenmemeli")
	}
}

func TestDirRejectsUnsafe(t *testing.T) {
	good := shortDir(t)
	open := shortDir(t)
	os.Chmod(open, 0o755)
	long := filepath.Join(shortDir(t), strings.Repeat("a", 60))
	os.Mkdir(long, 0o700)
	spaced := filepath.Join(shortDir(t), "a b")
	os.Mkdir(spaced, 0o700)
	link := filepath.Join(shortDir(t), "l")
	os.Symlink(good, link)
	file := filepath.Join(shortDir(t), "f")
	os.WriteFile(file, nil, 0o600)
	for name, d := range map[string]string{"göreli": "x", "herkese açık": open, "çok uzun": long, "boşluklu": spaced, "sembolik bağ": link, "dosya": file, "yok": "/tmp/kl-yok-boyle"} {
		t.Setenv(EnvDir, d)
		if got := Dir(); got != "" {
			t.Errorf("%s reddedilmeli: %q", name, got)
		}
	}
	t.Setenv(EnvDir, good)
	if Dir() != good {
		t.Fatal("uygun klasör kabul edilmeli")
	}
}

func TestOptionsOnlyForActiveTarget(t *testing.T) {
	d := shortDir(t)
	t.Setenv(EnvDir, d)
	p := Path("u", "h", "22")
	if filepath.Dir(p) != d || p == Path("u", "h", "23") || p == Path("v", "h", "22") || p == Path("u", "i", "22") {
		t.Fatalf("yol hedefe özgü olmalı: %s", p)
	}
	if len(p)+17 >= 104 {
		t.Fatalf("soket yolu macOS sınırını aşar: %d", len(p))
	}
	os.WriteFile(p, nil, 0o600)
	if Active("u", "h", "22") {
		t.Fatal("düz dosya soket sayılmamalı")
	}
	os.Remove(p)
	staleSocket(t, p)
	if got := strings.Join(Options("u", "h", "22"), " "); got != "-o ControlPath="+p+" -o ControlMaster=no" {
		t.Fatalf("seçenekler: %q", got)
	}
	if Options("u", "h", "23") != nil {
		t.Fatal("başka hedefe seçenek eklenmemeli")
	}
	if v, ok := AnsibleArgs("u", "h", "22", " -o X=1 "); !ok || v != "-C -o ControlMaster=no -o ControlPath="+p+" -o X=1" {
		t.Fatalf("Ansible: %q", v)
	}
	// dinleyeni olan ama yanıt vermeyen soket silinmez; dinleyeni olmayan (bayat) soket silinir
	os.Remove(p)
	l, err := net.Listen("unix", p)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	if Alive("u", "h", "22") || !Active("u", "h", "22") {
		t.Fatal("yanıt vermeyen soket canlı sayılmamalı ama silinmemeli")
	}
	l.(*net.UnixListener).SetUnlinkOnClose(false)
	l.Close()
	if Alive("u", "h", "22") || Active("u", "h", "22") {
		t.Fatal("bayat soket canlı sayılmamalı ve silinmeli")
	}
	staleSocket(t, p)
	if err := Close("u", "h", "22"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(p); !os.IsNotExist(err) {
		t.Fatal("bayat soket silinmeli")
	}
}

// Kasa kilidi: her bağlantı `stop` alır (açık terminaller kopmaz), `exit` almaz ve yolu kaybolur; durdurulamayan canlı bağlantı kapatılır.
func TestStopAll(t *testing.T) {
	bin, log := t.TempDir(), filepath.Join(t.TempDir(), "log")
	os.WriteFile(filepath.Join(bin, "ssh"), []byte("#!/bin/sh\necho \"$*\" >> \"$STOP_LOG\"\ncase \"$*\" in *'-O stop'*) exit \"$STOP_RC\" ;; esac\n"), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("STOP_LOG", log)
	for rc, want := range map[string]int{"0": 0, "1": 2} {
		t.Setenv("STOP_RC", rc)
		t.Setenv(EnvDir, shortDir(t))
		os.Remove(log)
		staleSocket(t, Path("u", "h", "22"))
		staleSocket(t, Path("u", "h2", "22"))
		StopAll()
		b, _ := os.ReadFile(log)
		if strings.Count(string(b), "-O stop") != 2 || strings.Count(string(b), "-O exit") != want || Active("u", "h", "22") || Active("u", "h2", "22") {
			t.Errorf("stop=%s:\n%s", rc, b)
		}
	}
}

func TestInitAndCleanup(t *testing.T) {
	t.Setenv(EnvDir, "")
	done, err := Init()
	if err != nil {
		t.Fatal(err)
	}
	d := Dir()
	st, serr := os.Stat(d)
	if d == "" || serr != nil || st.Mode().Perm() != 0o700 {
		t.Fatalf("klasör: %q %v", d, serr)
	}
	staleSocket(t, Path("u", "h", "22"))
	done()
	if _, err := os.Stat(d); !os.IsNotExist(err) {
		t.Fatal("klasör silinmeli")
	}
}

func TestIdleAndOpenArgs(t *testing.T) {
	for in, want := range map[string]int{"": 15, "0": 15, "721": 15, "x": 15, "1": 1, "60": 60} {
		t.Setenv(EnvIdle, in)
		if got := IdleMinutes(); got != want {
			t.Errorf("%q → %d (beklenen %d)", in, got, want)
		}
	}
	t.Setenv(EnvIdle, "2")
	t.Setenv(EnvDir, shortDir(t))
	a := OpenArgs("u", "h", "2200", "/k/id", []string{"-o", "UserKnownHostsFile=/kh"})
	s := " " + strings.Join(a, " ") + " "
	for _, want := range []string{"ControlMaster=yes", "ControlPath=" + Path("u", "h", "2200"), "ControlPersist=120", "PasswordAuthentication=no",
		"PreferredAuthentications=publickey,keyboard-interactive", "StrictHostKeyChecking=ask", "IdentitiesOnly=yes", "ForwardAgent=no", "ClearAllForwardings=yes",
		"UserKnownHostsFile=/kh", " -i /k/id -p 2200 u@h true "} {
		if !strings.Contains(s, want) {
			t.Errorf("eksik: %q (%s)", want, s)
		}
	}
	if strings.Contains(s, "BatchMode") {
		t.Error("giriş soruları terminalde sorulabilmeli")
	}
}
