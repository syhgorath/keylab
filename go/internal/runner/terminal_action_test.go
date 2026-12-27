//go:build !windows

package runner

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"keylab/internal/manifest"
)

// termSSH: sahte sunucu. Betik yazılınca saklar, -tt ile "gizli" bir çıktı basar; silmeyi ve argümanları kaydeder.
const termSSH = `#!/bin/bash
printf '%s\n' "$*" >> "$TERM_LOG"
case "$*" in
*mktemp\ /tmp/sshpocket-*) cat > "$TERM_UPLOAD"; printf /tmp/sshpocket-AbCdEfGh; exit 0 ;;
*" -tt "*) echo "GIZLI-QR-7319"; echo "GIZLI-HATA-7319" >&2; exit "${TERM_RC:-0}" ;;
*"rm -f "*) exit 0 ;;
*os-release*) printf 'ID=ubuntu\nVERSION_ID="26.04"\n'; exit 0 ;;
esac
exit 0
`

func terminalPkg(t *testing.T) (string, []string) {
	t.Helper()
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "scripts"), 0o755)
	os.WriteFile(filepath.Join(dir, "component.json"), []byte(`{"id":"demo","version":"0.1.0","sshpocket_api":1,"runner":"ansible",
	 "profiles":[{"id":"ubuntu-26.04","status":"supported"}],
	 "actions":{"kayit":{"cmd":"scripts/kayit.sh ilk","effects":["changes-config"],"requires_sudo":false,"confirm":"yes-no","terminal":true}},"vars":[]}`), 0o600)
	os.WriteFile(filepath.Join(dir, "scripts", "kayit.sh"), []byte("echo kayit-betigi\n"), 0o755)
	info, errs, code := manifest.ValidateFile(filepath.Join(dir, "component.json"), "demo", "0.1.0")
	if code != 0 {
		t.Fatalf("paket geçersiz: %v", errs)
	}
	return dir, info
}

func runTerminal(t *testing.T, stdin *os.File, rc string) (res ExecResult, out string, state, calls, upload string) {
	t.Helper()
	w := newWorld(t)
	tools := t.TempDir()
	os.WriteFile(filepath.Join(tools, "ssh"), []byte(termSSH), 0o755)
	t.Setenv("PATH", tools+":"+os.Getenv("PATH"))
	log, up := filepath.Join(tools, "calls"), filepath.Join(tools, "upload")
	t.Setenv("TERM_LOG", log)
	t.Setenv("TERM_UPLOAD", up)
	t.Setenv("TERM_RC", rc)
	pkg, info := terminalPkg(t)
	state = t.TempDir()
	var buf bytes.Buffer
	ec := &ExecCtx{PkgDir: pkg, BinDir: w.bin, Server: "srv", Host: "10.0.0.5", User: "deploy", Port: "22", Key: w.key, Prefix: "SRV", Profile: "ubuntu-26.04",
		Gates: &Gates{StateDir: state}, KnownHosts: w.known, Stderr: &buf, Stdout: &buf, Ctx: context.Background()}
	if stdin != nil {
		ec.Stdin = stdin
	} else {
		ec.Stdin = strings.NewReader("e\n")
	}
	ec.autoYes = true // e/h onayı burada sınanmıyor
	res = ExecAction(ec, info, "demo", "0.1.0", "kayit")
	b, _ := os.ReadFile(log)
	u, _ := os.ReadFile(up)
	return res, buf.String(), state, string(b), string(u)
}

func stateText(t *testing.T, dir string) string {
	t.Helper()
	var all strings.Builder
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := os.ReadFile(p)
			all.WriteString(p + "\n" + string(b) + "\n")
		}
		return nil
	})
	return all.String()
}

// Terminal eylemi: çıktı yalnız terminale gider; günlük ve sonuç dosyalarında yalnız komut satırı ve çıkış kodu bulunur.
func TestTerminalActionOutputIsNeverStored(t *testing.T) {
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	res, out, state, calls, upload := runTerminal(t, null, "0")
	if res.RC != 0 {
		t.Fatalf("rc=%d %s", res.RC, out)
	}
	if !strings.Contains(out, "GIZLI-QR-7319") || !strings.Contains(out, "GIZLI-HATA-7319") {
		t.Fatalf("çıktı terminale gelmeli: %q", out)
	}
	stored := stateText(t, state)
	if strings.Contains(stored, "GIZLI") {
		t.Fatalf("gizli çıktı diske yazıldı:\n%s", stored)
	}
	if !strings.Contains(stored, "çıktı KAYDEDİLMEZ") || res.LogFile == "" || !strings.Contains(stored, "kayit") {
		t.Fatalf("koşu kaydı olmalı: %q\n%s", res.LogFile, stored)
	}
	tt := ""
	for _, l := range strings.Split(calls, "\n") {
		if strings.Contains(l, " -tt ") {
			tt = l
		}
	}
	for _, want := range []string{"BatchMode=yes", "LogLevel=ERROR", "deploy@10.0.0.5", "bash /tmp/sshpocket-AbCdEfGh ", " 'ilk'"} {
		if !strings.Contains(tt, want) && !(want == " 'ilk'" && strings.HasSuffix(tt, " ilk")) {
			t.Errorf("ssh komutunda %q yok: %s", want, tt)
		}
	}
	if strings.Contains(tt, "sudo") || !strings.Contains(calls, "rm -f /tmp/sshpocket-AbCdEfGh") || !strings.Contains(upload, "kayit-betigi") || !strings.Contains(upload, "SSHPOCKET_ACTION=kayit") {
		t.Fatalf("sudo'suz koşmalı, betik yazılıp silinmeli: %s\n%s", calls, upload)
	}
}

func TestTerminalActionFailureAndNoTerminal(t *testing.T) {
	null, _ := os.Open(os.DevNull)
	defer null.Close()
	res, _, state, _, _ := runTerminal(t, null, "5")
	if res.RC != 5 || !strings.Contains(stateText(t, state), "fail") {
		t.Fatalf("başarısız adım kaydedilmeli: %d", res.RC)
	}
	// terminal olmayan girdiyle (boru, metin) hiç bağlanılmaz
	res, out, _, calls, _ := runTerminal(t, nil, "0")
	if res.RC != Refused || !strings.Contains(out, "yalnız terminalde") || strings.Contains(calls, "mktemp") {
		t.Fatalf("terminalsiz reddedilmeli: %d %q %s", res.RC, out, calls)
	}
	f, _ := os.Create(filepath.Join(t.TempDir(), "girdi"))
	defer f.Close()
	if res, _, _, calls, _ = runTerminal(t, f, "0"); res.RC != Refused || strings.Contains(calls, "mktemp") {
		t.Fatalf("dosya girdisiyle reddedilmeli: %d", res.RC)
	}
}

// Terminal adımı tek tık zincirine giremez (zincirde alt süreçlerin girdisi kapalıdır).
func TestChainRefusesTerminalStep(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "component.json"), []byte(`{"id":"demo","version":"0.1.0","sshpocket_api":1,"runner":"ansible",
	 "profiles":[{"id":"ubuntu-26.04","status":"supported"}],
	 "actions":{"onizle":{"cmd":"ansible-playbook a.yml","effects":[]},
	            "bak":{"cmd":"scripts/b.sh","effects":[],"terminal":true},
	            "kayit":{"cmd":"scripts/k.sh","effects":["changes-config"],"requires":["onizle"],"confirm":"yes-no","terminal":true},
	            "uygula":{"cmd":"ansible-playbook u.yml","effects":["changes-config"],"requires":["bak"],"confirm":"yes-no"}},"vars":[]}`), 0o600)
	info, errs, code := manifest.ValidateFile(filepath.Join(dir, "component.json"), "demo", "0.1.0")
	if code != 0 {
		t.Fatalf("paket geçersiz: %v", errs)
	}
	for _, action := range []string{"kayit", "uygula"} { // terminal adımı eylem ya da önkoşul olarak zincire giremez
		if _, err := ChainPlan(info, action, "", ""); err == nil || !strings.Contains(err.Error(), "terminal adımı") {
			t.Errorf("%s zincirlenmemeli: %v", action, err)
		}
	}
}
