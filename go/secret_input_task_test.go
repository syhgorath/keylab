//go:build !windows

package main

import (
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"keylab/internal/servers"
	"keylab/internal/sshsession"
)

const kanaryaDizi = "41733,52917,38461"

// secretTaskFx: misafir modda, kasası açık ve web1 için knock dizisi kayıtlı uygulama; görev yerine argümanlarını ve fd 3'ü dosyaya yazan betik koşar.
func secretTaskFx(t *testing.T) (*App, *vaultFx, string) {
	t.Helper()
	a, f := guestKnockApp(t)
	a.compDir, a.stateDir = t.TempDir(), t.TempDir()
	if a.jobs == nil {
		a.jobs = map[string]*Job{}
	}
	writePkg(t, a.compDir, "demo", "0.1.0", `{"id":"demo","version":"0.1.0","name":"Demo","description":"d","runner":"ansible",
	 "actions":{"durum":{"effects":[],"requires_sudo":false,"confirm":"none"},
	            "dizi":{"cmd":"scripts/dizi.sh","effects":["changes-config"],"requires_sudo":true,"confirm":"yes-no","secret_input":"knock_sequence"},
	            "kur":{"effects":["changes-config"],"requires_sudo":true,"confirm":"yes-no"},
	            "sade":{"effects":["changes-config"],"requires_sudo":true,"confirm":"yes-no"}},
	 "settings":[{"id":"k","card":"kart","label":"K","var":"v","apply_via":["kur"]},{"id":"s","card":"obur","label":"S","var":"v","apply_via":["sade"]}],
	 "setting_cards":[{"id":"kart","label":"Kart","flow":["dizi","kur"]},{"id":"obur","label":"Öbür"}],
	 "vars":[{"name":"v","type":"bool","default":false}]}`)
	if err := f.m.create("ana-parola-1"); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(a.serversDir, "web1", "server.env"), []byte("IP=127.0.0.1\nUSER=root\nPORT=22\nKNOCK=keychain\n"), 0o600)
	if err := a.knockSecrets().Set(servers.KnockAccount("WEB1"), kanaryaDizi); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "gorev.sh")
	os.WriteFile(script, []byte(`d=$(dirname "$0"); echo "$*" > "$d/argv"; env > "$d/env"; if [ "$1" = -knock-fd ]; then cat <&3 > "$d/fd3"; fi; echo tamam > "$d/bitti"`+"\n"), 0o755)
	old, oldProg := jobArgv, taskProgram
	jobArgv = func(exe, servers, comps, state, pkg, action, server, itemVar, item string) []string {
		return []string{"bash", script, pkg, action, server}
	}
	taskProgram = func(string) string { return "bash" }
	t.Cleanup(func() { jobArgv, taskProgram = old, oldProg })
	sessionDir(t)
	os.WriteFile(fakeControl(t), nil, 0o600) // knock açık sunucu ortak oturum ister: açık sayılsın
	ln, err := net.Listen("unix", sshsession.Path("root", "127.0.0.1", "22"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	return a, f, dir
}

func runTask(t *testing.T, a *App, dir string, chain bool, action string) (argv, env, fd3 string) {
	t.Helper()
	for _, n := range []string{"argv", "env", "fd3", "bitti"} {
		os.Remove(filepath.Join(dir, n))
	}
	ts, code, err := a.openTaskX(chain, "web1", "demo", action, "", "", 24, 80)
	if err != nil {
		t.Fatalf("%s: %d %v", action, code, err)
	}
	endTask(t, ts)
	waitDone(t, ts, 5*time.Second)
	read := func(n string) string { b, _ := os.ReadFile(filepath.Join(dir, n)); return string(b) }
	if read("bitti") == "" {
		t.Fatalf("%s: görev koşmadı: %s", action, taskOutput(ts))
	}
	return read("argv"), read("env"), read("fd3")
}

// Dizi görev sürecine yalnız boruyla (fd 3) gider: argümanda ve ortamda yoktur. İstemeyen eyleme hiç verilmez.
func TestSecretInputTaskGetsSequenceThroughPipe(t *testing.T) {
	a, _, dir := secretTaskFx(t)
	for _, c := range []struct {
		chain  bool
		action string
		given  bool
	}{{false, "dizi", true}, {true, "kur", true}, {false, "kur", false}, {true, "sade", false}} {
		argv, env, fd3 := runTask(t, a, dir, c.chain, c.action)
		if given := fd3 == kanaryaDizi+"\n"; given != c.given || strings.Contains(argv, "-knock-fd 3") != c.given {
			t.Errorf("%+v: argv=%q fd3=%q", c, argv, fd3)
		}
		if strings.Contains(argv+env, kanaryaDizi) {
			t.Errorf("%+v: dizi argümana ya da ortama sızdı", c)
		}
	}
	// arka plan işi olamaz (gizli değer verilemez)
	if _, code, err := a.startJob("web1", "demo", "dizi", "", true, "evet", false); err == nil || code != http.StatusConflict || !strings.Contains(err.Error(), "terminalde") {
		t.Fatalf("arka plan işi olmamalı: %d %v", code, err)
	}
}

// Zincir diziyi yalnız gerçekten koşacak adım isterse verir: koşullu adım kapalıyken istemez; yeni giriş adımı (knock açıkken) hep ister.
// Saklanan eski dizi varsa ikinci satırda gider.
func TestChainSequenceFollowsConditionAndFreshLogin(t *testing.T) {
	a, _, dir := secretTaskFx(t)
	writePkg(t, a.compDir, "demo", "0.1.0", `{"id":"demo","version":"0.1.0","name":"Demo","description":"d","runner":"ansible",
	 "actions":{"dizi":{"cmd":"scripts/dizi.sh","effects":["changes-config"],"requires_sudo":true,"confirm":"yes-no","secret_input":"knock_sequence","when_var":"v"},
	            "kur":{"effects":["changes-config"],"requires_sudo":true,"confirm":"yes-no"},
	            "onayla":{"effects":["changes-config"],"confirm":"yes-no","fresh_login":true},
	            "sade":{"effects":["changes-config"],"requires_sudo":true,"confirm":"yes-no"}},
	 "settings":[{"id":"k","card":"kart","label":"K","var":"v","apply_via":["kur"]},{"id":"s","card":"obur","label":"S","var":"v","apply_via":["sade"]}],
	 "setting_cards":[{"id":"kart","label":"Kart","flow":["dizi","kur"]},{"id":"obur","label":"Öbür","flow":["sade","onayla"]}],
	 "vars":[{"name":"v","type":"bool","default":false}]}`)
	vars := filepath.Join(a.serversDir, "web1", "demo.vars")
	if _, _, fd3 := runTask(t, a, dir, true, "kur"); fd3 != "" {
		t.Errorf("koşulu kapalı adım için dizi verilmemeli: %q", fd3)
	}
	os.WriteFile(vars, []byte("v=true\n"), 0o600)
	if _, _, fd3 := runTask(t, a, dir, true, "kur"); fd3 != kanaryaDizi+"\n" {
		t.Errorf("koşul açık: %q", fd3)
	}
	sdir := filepath.Join(a.serversDir, "web1")
	if err := servers.KnockPrevSave(a.knockSecrets(), sdir, "WEB1", servers.Knock{Seq: "1,2,3", Proto: "udp", DelayMS: 40}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		chain  bool
		action string
	}{{true, "sade"}, {false, "onayla"}} {
		if _, _, fd3 := runTask(t, a, dir, c.chain, c.action); fd3 != kanaryaDizi+"\nudp:40:1,2,3\n" {
			t.Errorf("%+v: yeni giriş için dizi gerekli: %q", c, fd3)
		}
	}
	env := filepath.Join(sdir, "server.env")
	os.WriteFile(env, []byte("IP=127.0.0.1\nUSER=root\nPORT=22\n"), 0o600)
	if _, _, fd3 := runTask(t, a, dir, false, "onayla"); fd3 != "" {
		t.Errorf("knock kapalıyken yeni giriş dizi istemez: %q", fd3)
	}
}

// Dizi alınamıyorsa görev hiç açılmaz ve gerçek neden söylenir.
func TestSecretInputTaskRefusedWithoutSequence(t *testing.T) {
	a, f, _ := secretTaskFx(t)
	refused := func(want string) {
		t.Helper()
		_, err := a.knockPipe("web1")
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%q bekleniyordu: %v", want, err)
		}
	}
	f.m.lock()
	refused("kilitli")
	env := filepath.Join(a.serversDir, "web1", "server.env")
	os.WriteFile(env, []byte("IP=127.0.0.1\nUSER=root\nPORT=22\n"), 0o600)
	refused("Port knocking bu sunucu için kapalı")
	if ts, code, err := a.openTaskX(false, "web1", "demo", "dizi", "", "", 24, 80); err == nil || code != http.StatusConflict {
		if ts != nil {
			endTask(t, ts)
		}
		t.Fatalf("görev açılmamalı: %d %v", code, err)
	}
}
