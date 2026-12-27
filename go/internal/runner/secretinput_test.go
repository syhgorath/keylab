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

	"keylab/internal/manifest"
	"keylab/internal/platform"
	"keylab/internal/servers"
)

const (
	kanaryaDizi   = "41733,52917,38461"
	kanaryaParola = "KANARYA-PAROLA-7731"
)

// gizliSSH: sahte sunucu. sudo'yu taklit eder: parola istiyorsa stdin'den satır okur, yanlışsa (gerçek sudo gibi) bir SONRAKİ satırı dener ve her
// denemeyi kaydeder; parola istemiyorsa satıra dokunmaz. Sonra yüklenen betiği aynı stdin ile gerçekten koşar.
const gizliSSH = `#!/bin/bash
printf '%s\n' "$*" >> "$TERM_LOG"
sudo_ok() {
  [ -n "$SUDO_PW" ] || return 0
  for _ in 1 2 3; do
    IFS= read -r l || return 1
    printf '%s\n' "$l" >> "$SUDO_TRIES"
    [ "$l" = "$SUDO_PW" ] && return 0
    echo "Sorry, try again." >&2
  done
  return 1
}
case "$*" in
*mktemp\ /tmp/sshpocket-*) cat > "$TERM_UPLOAD"; printf /tmp/sshpocket-AbCdEfGh; exit 0 ;;
*"sudo"*" true") sudo_ok; exit ;;
*"sudo"*" bash -c "*) sudo_ok || exit 1; bash "$TERM_UPLOAD"; exit ;;
esac
exit 0
`

type gizliKosu struct {
	res                                   ExecResult
	out, state, calls, upload, got, tries string
}

// yankılayan betik: girdisini dosyaya yazar ve KASTEN ekrana da basar (KeyLab süzgeci sınanır)
const yankiBetik = `tee "$SECRET_GOT"; echo bitti; exit ${SCRIPT_RC:-0}` + "\n"

func gizliKos(t *testing.T, action, typed, sudoPW, scriptRC string, knock func() (servers.Knock, error)) gizliKosu {
	t.Helper()
	w := newWorld(t)
	tools := t.TempDir()
	os.WriteFile(filepath.Join(tools, "ssh"), []byte(gizliSSH), 0o755)
	t.Setenv("PATH", tools+":"+os.Getenv("PATH"))
	p := func(n string) string { return filepath.Join(tools, n) }
	for k, v := range map[string]string{"TERM_LOG": p("calls"), "TERM_UPLOAD": p("upload"), "SUDO_TRIES": p("tries"), "SECRET_GOT": p("got"), "SUDO_PW": sudoPW, "SCRIPT_RC": scriptRC} {
		t.Setenv(k, v)
	}
	pkg := t.TempDir()
	os.MkdirAll(filepath.Join(pkg, "scripts"), 0o755)
	os.WriteFile(filepath.Join(pkg, "component.json"), []byte(`{"id":"demo","version":"0.1.0","sshpocket_api":1,"runner":"ansible",
	 "profiles":[{"id":"ubuntu-26.04","status":"supported"}],
	 "actions":{"dizi":{"cmd":"scripts/dizi.sh","effects":["changes-config"],"requires_sudo":true,"confirm":"yes-no","secret_input":"knock_sequence"}},"vars":[]}`), 0o600)
	os.WriteFile(filepath.Join(pkg, "scripts", "dizi.sh"), []byte(yankiBetik), 0o755)
	info, errs, code := manifest.ValidateFile(filepath.Join(pkg, "component.json"), "demo", "0.1.0")
	if code != 0 {
		t.Fatalf("paket geçersiz: %v", errs)
	}
	state := t.TempDir()
	var buf bytes.Buffer
	ec := &ExecCtx{PkgDir: pkg, BinDir: w.bin, Server: "srv", Host: "10.0.0.5", User: "deploy", Port: "22", Key: w.key, Prefix: "SRV", Profile: "ubuntu-26.04",
		Gates: &Gates{StateDir: state}, KnownHosts: w.known, Stderr: &buf, Stdout: &buf, Ctx: context.Background(), Stdin: strings.NewReader(typed), Knock: knock, savedSudo: savedSudoForTest}
	ec.autoYes = true
	r := gizliKosu{res: ExecAction(ec, info, "demo", "0.1.0", action)}
	read := func(n string) string { b, _ := os.ReadFile(p(n)); return string(b) }
	r.out, r.state, r.calls, r.upload, r.got, r.tries = buf.String(), stateText(t, state), read("calls"), read("upload"), read("got"), read("tries")
	return r
}

func okKnock() (servers.Knock, error) {
	return servers.Knock{Seq: kanaryaDizi, Proto: "udp", DelayMS: 250}, nil
}

// Dizi betiğe yalnız stdin'den ulaşır; ekranda, günlükte, komut satırında ve yüklenen betikte ne dizi ne parola bulunur.
func TestSecretInputReachesOnlyStdin(t *testing.T) {
	want := "KNOCK_PORTS=" + kanaryaDizi + "\nKNOCK_PROTO=udp\nKNOCK_DELAY_MS=250\n"
	for name, c := range map[string]struct{ typed, sudoPW, got string }{
		"parolalı sudo":            {kanaryaParola + "\n", kanaryaParola, want},
		"NOPASSWD, parola yazıldı": {kanaryaParola + "\n", "", kanaryaParola + "\n" + want},
		"NOPASSWD, boş Enter":      {"\n", "", "\n" + want},
	} {
		t.Run(name, func(t *testing.T) {
			r := gizliKos(t, "dizi", c.typed, c.sudoPW, "0", okKnock)
			if r.res.RC != 0 || r.got != c.got {
				t.Fatalf("rc=%d betiğin gördüğü %q\n%s", r.res.RC, r.got, r.out)
			}
			for where, text := range map[string]string{"ekran": r.out, "kayıt": r.state, "komutlar": r.calls, "betik": r.upload} {
				if strings.Contains(text, kanaryaDizi) || strings.Contains(text, kanaryaParola) {
					t.Errorf("%s: gizli değer sızdı:\n%s", where, text)
				}
			}
			if !strings.Contains(r.out, "bitti") || !strings.Contains(r.state, "bitti") || !strings.Contains(r.state, "KAYDEDİLMEZ") || r.res.LogFile == "" {
				t.Fatalf("betiğin gizli olmayan çıktısı gösterilmeli ve kaydedilmeli:\n%s\n%s", r.out, r.state)
			}
			if strings.Contains(r.calls, " -t ") || strings.Contains(r.calls, " -tt ") || !strings.Contains(r.calls, " -T ") || !strings.Contains(r.calls, "sudo -S -k -p ''") ||
				!strings.Contains(r.calls, "rm -f /tmp/sshpocket-AbCdEfGh") {
				t.Fatalf("terminalsiz koşmalı ve betik silinmeli:\n%s", r.calls)
			}
		})
	}
}

// Yanlış parolada sudo yeniden sorar: dizi satırları parola denemesi olarak HARCANMAMALI ve betik yüklenmemeli.
func TestSecretInputWrongPasswordSendsNothing(t *testing.T) {
	r := gizliKos(t, "dizi", "yanlis\n", kanaryaParola, "0", okKnock)
	if r.res.RC != Refused || !strings.Contains(r.out, "Sudo parolası doğrulanamadı") {
		t.Fatalf("rc=%d %s", r.res.RC, r.out)
	}
	if r.tries != "yanlis\n" || r.upload != "" || r.got != "" {
		t.Fatalf("sudo'ya giden satırlar %q, yüklenen %q, betik %q", r.tries, r.upload, r.got)
	}
}

func TestSecretInputScriptFailureAndMissingSequence(t *testing.T) {
	r := gizliKos(t, "dizi", "\n", "", "3", okKnock)
	if r.res.RC != 3 || !strings.Contains(r.state, "fail") {
		t.Fatalf("betiğin kodu dönmeli ve kaydedilmeli: %d", r.res.RC)
	}
	r = gizliKos(t, "dizi", "\n", "", "0", func() (servers.Knock, error) { return servers.Knock{}, ErrKnockOff })
	if r.res.RC != Refused || strings.Contains(r.calls, "sudo") || !strings.Contains(r.out, "Port knocking bu sunucu için kapalı") {
		t.Fatalf("dizi yokken sunucuya dokunulmamalı: %d %s\n%s", r.res.RC, r.out, r.calls)
	}
}

func TestKnockForAction(t *testing.T) {
	dir := t.TempDir()
	env := func(s string) { os.WriteFile(filepath.Join(dir, "server.env"), []byte(s), 0o600) }
	env("IP=10.0.0.1\n")
	if _, err := KnockForAction(pipedKnock{seq: "1,2,3"}, dir, "SRV"); err != ErrKnockOff {
		t.Fatalf("knock kapalı: %v", err)
	}
	env("KNOCK=keychain\nKNOCK_PROTO=udp\nKNOCK_DELAY_MS=40\n")
	if k, err := KnockForAction(pipedKnock{seq: "1,2,3"}, dir, "SRV"); err != nil || k != (servers.Knock{Seq: "1,2,3", Proto: "udp", DelayMS: 40}) {
		t.Fatalf("%+v %v", k, err)
	}
	if _, err := KnockForAction(platform.NoSecrets{}, dir, "SRV"); err != servers.ErrKnockSeqMissing {
		t.Fatalf("dizi yok: %v", err)
	}
	if _, err := KnockForAction(pipedKnock{seq: "1;2"}, dir, "SRV"); err == nil {
		t.Fatal("bozuk dizi reddedilmeli")
	}
}

// Boru okununca tanıtıcı kapanır (sonraki ssh/ansible süreçlerine miras kalmaz); boru olmayan tanıtıcı reddedilir.
func TestKnockFromPipeReadsOnceAndCloses(t *testing.T) {
	r, err := SecretPipe(kanaryaDizi, "")
	if err != nil {
		t.Fatal(err)
	}
	fd, err := syscall.Dup(int(r.Fd()))
	r.Close()
	if err != nil {
		t.Fatal(err)
	}
	kc, err := KnockFromPipe(uintptr(fd))
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := kc.Find("herhangi"); !ok || v != kanaryaDizi || !kc.Has("x") {
		t.Fatalf("%q %v", v, ok)
	}
	var st syscall.Stat_t
	if syscall.Fstat(fd, &st) == nil {
		t.Fatal("tanıtıcı kapanmalı")
	}
	if kc.Has(servers.KnockPrevAccount("SRV")) {
		t.Fatal("verilmeyen eski dizi varmış gibi görünmemeli")
	}
	// saklanan eski ayar ikinci satırdadır; hesaplar karışmaz
	r, _ = SecretPipe("1,2", "udp:40:3,4")
	fd, _ = syscall.Dup(int(r.Fd()))
	r.Close()
	kc, err = KnockFromPipe(uintptr(fd))
	cur, _ := kc.Find(servers.KnockAccount("SRV"))
	prev, _ := kc.Find(servers.KnockPrevAccount("SRV"))
	if err != nil || cur != "1,2" || prev != "udp:40:3,4" {
		t.Fatalf("%q %q %v", cur, prev, err)
	}
	f, _ := os.Create(filepath.Join(t.TempDir(), "duz"))
	fd2, _ := syscall.Dup(int(f.Fd()))
	f.Close()
	if _, err := KnockFromPipe(uintptr(fd2)); err == nil {
		t.Fatal("düz dosya kabul edilmemeli")
	}
	if _, err := KnockFromPipe(987); err == nil {
		t.Fatal("olmayan tanıtıcı kabul edilmemeli")
	}
}
