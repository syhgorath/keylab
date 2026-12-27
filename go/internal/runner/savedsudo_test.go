//go:build !windows

package runner

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"keylab/internal/trust"
)

// savedSudoForTest: ortak test kurulumlarına (runTestChain, gizliKos, runSecret) kasadan gelmiş gibi verilen parola.
var savedSudoForTest string

// savedSudoCtx: parolayı stdin'den okuyup karşılaştıran sahte ssh; rc boş değilse parolaya bakmadan o kodla çıkar.
func savedSudoCtx(t *testing.T, typed, sudoPW, rc string) (*ExecCtx, *bytes.Buffer, string) {
	t.Helper()
	bin := t.TempDir()
	log := filepath.Join(bin, "calls")
	os.WriteFile(filepath.Join(bin, "ssh"), []byte("#!/bin/bash\necho \"$*\" >> \"$SAVED_LOG\"\n[ -z \"$SAVED_RC\" ] || exit \"$SAVED_RC\"\nIFS= read -r l; [ \"$l\" = \"$SAVED_PW\" ] && exit 0\necho \"$l\"; exit 1\n"), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("SAVED_LOG", log)
	t.Setenv("SAVED_PW", sudoPW)
	t.Setenv("SAVED_RC", rc)
	var out bytes.Buffer
	return &ExecCtx{Host: "10.0.0.5", User: "deploy", Port: "22", Key: "/yok", Stdin: strings.NewReader(typed), Stderr: &out, Ctx: context.Background()}, &out, log
}

// Kasadaki parola: sunucuda bir kez denenir. Kabul edilirse hiç sorulmaz; edilmezse ya da denenemezse terminalde sorulur, ikinci kez denenmez.
func TestSavedSudoIsTriedOnceThenAsked(t *testing.T) {
	const iyi, kotu = "KANARYA-IYI-1", "KANARYA-KOTU-2"
	for name, c := range map[string]struct {
		saved, typed, rc, want, says string
		asked                        bool
	}{
		"kabul":       {iyi, "", "", iyi, "şifreli kasadan alındı", false},
		"red":         {kotu, "elle\n", "", "elle", "kabul edilmedi", true},
		"bağlantısız": {iyi, "elle\n", "255", "elle", "denenemedi", true},
		"kasada yok":  {"", "elle\n", "", "elle", "Sunucudaki sudo parolası", true},
	} {
		t.Run(name, func(t *testing.T) {
			ec, out, log := savedSudoCtx(t, c.typed, iyi, c.rc)
			ec.savedSudo = c.saved
			pw, err := ec.becomePassword()
			if err != nil || pw != c.want || !strings.Contains(out.String(), c.says) || strings.Contains(out.String(), "Sunucudaki sudo parolası") != c.asked {
				t.Fatalf("%q %v\n%s", pw, err, out)
			}
			if ec.savedSudo != "" {
				t.Fatal("denenen parola yeniden denenmemeli")
			}
			if again, _ := ec.becomePassword(); again != c.want {
				t.Fatalf("ikinci istek aynı parolayı vermeli: %q", again)
			}
			calls, _ := os.ReadFile(log)
			if n := strings.Count(string(calls), "\n"); (c.saved != "") != (n == 1) {
				t.Fatalf("sunucuda %d deneme:\n%s", n, calls)
			}
			if s := out.String() + string(calls); strings.Contains(s, iyi) || strings.Contains(s, kotu) {
				t.Fatalf("parola sızdı:\n%s", s)
			}
		})
	}
}

// Zincir kasadaki parolayla hiç soru sormadan koşar; Ansible'a yine boruyla gider.
func TestSavedSudoChain(t *testing.T) {
	const pw = "KANARYA-ZINCIR-3"
	savedSudoForTest = pw
	t.Cleanup(func() { savedSudoForTest = "" })
	r := runTestChain(t, "apply", "", "")
	names, passwords := r.ran()
	if r.rc != 0 || len(names) != 5 || passwords[0] != pw || passwords[1] != pw || strings.Contains(r.out, "Sunucudaki sudo parolası") || strings.Contains(r.out, pw) {
		t.Fatalf("rc=%d %v %v\n%s", r.rc, names, passwords, r.out)
	}
}

// Zincir dışındaki tek eylemde de Ansible kendi parola istemini açmaz; kasada yoksa eskisi gibi kendisi sorar.
func TestSavedSudoSingleAction(t *testing.T) {
	const pw = "KANARYA-TEK-5"
	for saved, want := range map[string]string{pw: "preview|" + pw + "|", "": "preview|-|"} {
		w := newWorld(t)
		os.WriteFile(filepath.Join(w.bin, "ansible-playbook"), []byte(chainAnsible), 0o755)
		log := filepath.Join(t.TempDir(), "chain.log")
		t.Setenv("CHAIN_LOG", log)
		t.Setenv("CHAIN_FAIL", "")
		pkg, info := chainInfo(t)
		var out bytes.Buffer
		ec := &ExecCtx{PkgDir: pkg, BinDir: w.bin, Server: "srv", Host: "10.0.0.5", User: "deploy", Port: "22", Key: w.key, Prefix: "SRV", Profile: "ubuntu-26.04",
			Gates: &Gates{StateDir: t.TempDir()}, KnownHosts: w.known, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &out, Ctx: context.Background(), savedSudo: saved}
		res := ExecAction(ec, info, "demo", "0.1.0", "preview")
		b, _ := os.ReadFile(log)
		if res.RC != 0 || !strings.HasPrefix(string(b), want) || strings.Contains(string(b), "--ask-become-pass") != (saved == "") {
			t.Fatalf("kasada %q: rc=%d %s\n%s", saved, res.RC, b, out.String())
		}
	}
}

// Uçtan uca: uygulamanın verdiği parola CLI'dan eylemin bağlamına ulaşır.
func TestSavedSudoThroughCLI(t *testing.T) {
	w := newWorld(t)
	tools := filepath.Join(w.shared, "tools")
	os.Rename(filepath.Join(tools, "ssh"), filepath.Join(tools, "ssh-genel"))
	os.WriteFile(filepath.Join(tools, "ssh"), []byte(strings.TrimSuffix(gizliSSH, "exit 0\n")+"exec ssh-genel \"$@\"\n"), 0o755)
	for k, v := range map[string]string{"TERM_LOG": "calls", "TERM_UPLOAD": "upload", "SUDO_TRIES": "tries", "SECRET_GOT": "got"} {
		t.Setenv(k, filepath.Join(tools, v))
	}
	t.Setenv("SUDO_PW", kanaryaParola)
	root := t.TempDir()
	comps, srv := filepath.Join(root, "components"), filepath.Join(root, "servers", "srv")
	pkg := filepath.Join(comps, "demo", "0.1.0")
	os.MkdirAll(filepath.Join(pkg, "scripts"), 0o755)
	os.MkdirAll(srv, 0o700)
	os.WriteFile(filepath.Join(pkg, "component.json"), []byte(`{"id":"demo","version":"0.1.0","sshpocket_api":1,"runner":"script",
	 "profiles":[{"id":"ubuntu-26.04","status":"supported"}],
	 "actions":{"dizi":{"cmd":"scripts/dizi.sh","effects":["changes-config"],"requires_sudo":true,"confirm":"yes-no","secret_input":"knock_sequence"}},"vars":[]}`), 0o644)
	os.WriteFile(filepath.Join(pkg, "scripts", "dizi.sh"), []byte(yankiBetik), 0o755)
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
	os.WriteFile(filepath.Join(srv, "server.env"), []byte("IP=10.0.0.5\nUSER=deploy\nKNOCK=keychain\nKEY="+w.key+"\n"), 0o600)
	var out bytes.Buffer
	c := &CLI{ComponentsDir: comps, LockPath: filepath.Join(root, "components.lock"), ServersDir: filepath.Join(root, "servers"), StateDir: t.TempDir(), KnownHosts: w.known,
		Ctx: context.Background(), Stdin: strings.NewReader("e\n"), Stdout: &out, Stderr: &out, Secrets: pipedKnock{seq: kanaryaDizi}, Sudo: kanaryaParola}
	rc := c.Run("demo", "dizi", "srv")
	got, _ := os.ReadFile(filepath.Join(tools, "got"))
	if rc != 0 || !strings.Contains(string(got), kanaryaDizi) || !strings.Contains(out.String(), "şifreli kasadan alındı") || strings.Contains(out.String(), kanaryaParola) {
		t.Fatalf("rc=%d %q\n%s", rc, got, out.String())
	}
}

// Gizli dizi adımında kanıtlanmış parola ikinci kez denenmez.
func TestSavedSudoSecretInput(t *testing.T) {
	savedSudoForTest = kanaryaParola
	t.Cleanup(func() { savedSudoForTest = "" })
	r := gizliKos(t, "dizi", "", kanaryaParola, "0", okKnock)
	if r.res.RC != 0 || strings.Count(r.calls, " true\n") != 1 || !strings.Contains(r.got, kanaryaDizi) || strings.Contains(r.out+r.calls+r.state, kanaryaParola) {
		t.Fatalf("rc=%d\n%s\n%s", r.res.RC, r.calls, r.out)
	}
}

func TestCopySecretUsesSavedSudo(t *testing.T) {
	const pw = "KANARYA-KOPYA-4"
	savedSudoForTest = pw
	t.Cleanup(func() { savedSudoForTest = "" })
	r := runSecret(t, "db", "", "deger\n", "0", 20*time.Millisecond, nil)
	got, _ := os.ReadFile(r.log + ".pw")
	if r.rc != 0 || string(got) != pw || strings.Contains(r.out, pw) || strings.Contains(r.out, "Sunucudaki sudo parolası") {
		t.Fatalf("rc=%d %q\n%s", r.rc, got, r.out)
	}
}

func TestSudoFromPipe(t *testing.T) {
	if pw, err := SudoFromPipe(0); pw != "" || err != nil {
		t.Fatalf("verilmediyse boş: %q %v", pw, err)
	}
	give := func(s string) (string, error) {
		r, err := SecretPipe(s, "")
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		fd, err := syscall.Dup(int(r.Fd()))
		if err != nil {
			t.Fatal(err)
		}
		return SudoFromPipe(uintptr(fd))
	}
	for _, s := range []string{"a b'\"$", strings.Repeat("x", SudoMax)} {
		if pw, err := give(s); err != nil || pw != s {
			t.Errorf("%q → %q %v", s, pw, err)
		}
	}
	for _, s := range []string{"", strings.Repeat("x", SudoMax+1)} {
		if _, err := give(s); err == nil {
			t.Errorf("%d bayt reddedilmeli", len(s))
		}
	}
	if _, err := SudoFromPipe(987); err == nil {
		t.Error("olmayan tanıtıcı reddedilmeli")
	}
}
