//go:build !windows

package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newKey(t *testing.T, path string) string {
	t.Helper()
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "deneme", "-f", path).CombinedOutput(); err != nil {
		t.Skipf("ssh-keygen: %v %s", err, out)
	}
	return describeKey(t.Context(), path).FP
}

// keyApp: "kvm" sunucusu, boş ev klasörü ve KNOWN'daki parmak izlerini tanıyan sahte ssh. Sahte ssh -i ile verilen anahtarın izini günlüğe yazar;
// uzak komut "exec sh -c" ise genel anahtarı KNOWN'a ekler. SSH_MODE: down (bağlantı yok), otherkey (config'teki başka anahtarla girdi), badpass.
func keyApp(t *testing.T) (a *App, dir, known string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("KEYLAB_KNOWN_HOSTS", filepath.Join(home, "known_hosts"))
	a = termServerApp(t, "kvm")
	bin := t.TempDir()
	known = filepath.Join(bin, "known")
	script := `#!/bin/bash
echo "$*" >> "$KNOWN.calls"
log=/dev/null; key=; all="$*"
while [ $# -gt 0 ]; do case "$1" in -E) log="$2"; shift;; -i) key="$2"; shift;; esac; shift; done
[ "$SSH_MODE" = down ] && { echo "ssh: connect to host x port 22: Connection refused" > "$log"; exit 255; }
case "$all" in *"exec sh -c"*) cat > "$KNOWN.pub"; ssh-keygen -lf "$KNOWN.pub" | cut -d' ' -f2 >> "$KNOWN"; exit 0;; esac
fp=$(ssh-keygen -lf "$key" | cut -d' ' -f2)
[ "$SSH_MODE" = otherkey ] && { echo "debug1: Server accepts key: /x ED25519 SHA256:baska explicit" > "$log"; exit 0; }
if grep -qxF "$fp" "$KNOWN" 2>/dev/null; then echo "debug1: Server accepts key: $key ED25519 $fp explicit" > "$log"; [ "$SSH_MODE" = badpass ] && exit 255; exit 0; fi
echo "admin@x: Permission denied (publickey)." > "$log"; exit 255
`
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KNOWN", known)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	return a, filepath.Join(a.serversDir, "kvm"), known
}

func (a *App) testKeyTask(t *testing.T) (*keyTask, *bytes.Buffer) {
	t.Helper()
	s, ok := a.findServerQuiet("kvm")
	if !ok {
		t.Fatal("sunucu yok")
	}
	out := &bytes.Buffer{}
	return &keyTask{serversDir: a.serversDir, name: "kvm", dir: filepath.Join(a.serversDir, "kvm"), audit: filepath.Join(a.stateDir, "audit.log"),
		user: "admin", host: "192.0.2.10", port: "22", cur: s.keyPath, out: out}, out
}

func readKeyState(t *testing.T, a *App) keyState {
	t.Helper()
	w := httptest.NewRecorder()
	a.serverKeyHandler(w, httptest.NewRequest("GET", "/api/server-key?name=kvm", nil))
	if strings.Contains(w.Body.String(), "PRIVATE") {
		t.Fatal("özel anahtar içeriği yanıtta")
	}
	var st keyState
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	return st
}

// server.env'deki KEY arayüzde de geçerlidir (ssh config'ten alınan sunucular "anahtar yok" görünüyordu)
func TestServerKeyPathFollowsEnv(t *testing.T) {
	a, dir, _ := keyApp(t)
	home, _ := os.UserHomeDir()
	_ = os.MkdirAll(filepath.Join(home, ".ssh"), 0o700)
	fp := newKey(t, filepath.Join(home, ".ssh", "benim"))
	newKey(t, filepath.Join(home, ".ssh", "sshpocket_release")) // imza anahtarı listelenmez
	if st := readKeyState(t, a); st.Exists || len(st.Keys) != 1 || st.Keys[0].Path != "~/.ssh/benim" || st.Keys[0].Type != "ED25519" {
		t.Fatalf("anahtarsız durum: %+v", st)
	}
	f, _ := os.OpenFile(filepath.Join(dir, "server.env"), os.O_APPEND|os.O_WRONLY, 0o600)
	_, _ = f.WriteString("KEY=~/.ssh/benim\n")
	_ = f.Close()
	s, _ := a.findServerQuiet("kvm")
	if !s.HasKey || !strings.Contains(s.sshCmd(), "benim") {
		t.Fatalf("KEY arayüzde yok sayıldı: %+v", s)
	}
	if st := readKeyState(t, a); !st.Exists || !st.External || st.Tested || st.Current.FP != fp || len(st.Keys) != 0 {
		t.Fatalf("durum: %+v", st)
	}
}

func TestServerKeyListsEd25519First(t *testing.T) {
	a, _, _ := keyApp(t)
	home, _ := os.UserHomeDir()
	_ = os.MkdirAll(filepath.Join(home, ".ssh"), 0o700)
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "rsa", "-b", "2048", "-N", "", "-f", filepath.Join(home, ".ssh", "a_rsa")).CombinedOutput(); err != nil {
		t.Skipf("%v %s", err, out)
	}
	newKey(t, filepath.Join(home, ".ssh", "z_ed"))
	if st := readKeyState(t, a); len(st.Keys) != 2 || st.Keys[0].Path != "~/.ssh/z_ed" || st.Keys[1].Type != "RSA 2048" || st.Keys[1].Weak {
		t.Fatalf("sıra: %+v", st.Keys)
	}
}

func TestChosenKey(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	newKey(t, filepath.Join(home, "k"))
	_ = os.WriteFile(filepath.Join(home, "not"), []byte("merhaba\n"), 0o600)
	srv, out := t.TempDir(), t.TempDir()
	newKey(t, filepath.Join(srv, "s"))
	newKey(t, filepath.Join(out, "d"))
	newKey(t, home+"x") // ev klasörünün adıyla başlayan komşu
	t.Cleanup(func() { _ = os.Remove(home + "x"); _ = os.Remove(home + "x.pub") })
	if p, err := chosenKey(srv, filepath.Join(srv, "s")); err != nil || p != filepath.Join(srv, "s") {
		t.Errorf("sunucu klasöründeki anahtar: %q %v", p, err)
	}
	if p, err := chosenKey(srv, " ~/k "); err != nil || p != filepath.Join(home, "k") {
		t.Errorf("geçerli yol: %q %v", p, err)
	}
	for _, bad := range []string{"", "k", "~/k.pub", "~/yok", "~/not", "~", home, "~/k\nIP=1", "~/k#x",
		filepath.Join(out, "d"), home + "x", "~/../" + filepath.Base(home) + "x", srv + "/../" + filepath.Base(out) + "/d", "/etc/passwd"} {
		if p, err := chosenKey(srv, bad); err == nil {
			t.Errorf("%q kabul edildi: %q", bad, p)
		}
	}
}

func TestParseLogin(t *testing.T) {
	acc := "debug1: Server accepts key: /k ED25519 SHA256:aaa explicit\n"
	for _, c := range []struct {
		name, log string
		ok        bool
		want      loginResult
	}{
		{"girdi", acc, true, loginOK},
		{"başka anahtarla girdi", strings.Replace(acc, "aaa", "bbb", 1), true, loginRejected},
		{"önce bizimki, sonra başkası", acc + strings.Replace(acc, "aaa", "bbb", 1), true, loginRejected},
		{"kanıtsız başarı", "", true, loginRejected},
		{"passphrase yanlış", acc + "Permission denied (publickey).", false, loginStopped},
		{"tanımıyor", "Permission denied (publickey).", false, loginRejected},
		{"ulaşılamadı", "Connection refused", false, loginNoReach},
	} {
		if got := parseLogin(c.log, "SHA256:aaa", c.ok); got != c.want {
			t.Errorf("%s: %v, beklenen %v", c.name, got, c.want)
		}
	}
}

// Giriş çalışmadan server.env ve dosyalar değişmez
func TestServerKeyNoSwitchWithoutLogin(t *testing.T) {
	for _, mode := range []string{"down", "otherkey", "badpass"} {
		t.Run(mode, func(t *testing.T) {
			a, dir, known := keyApp(t)
			newKey(t, filepath.Join(dir, "id_ed25519_kvm"))
			other := filepath.Join(t.TempDir(), "k")
			fp := newKey(t, other)
			if mode == "badpass" {
				_ = os.WriteFile(known, []byte(fp+"\n"), 0o600)
			}
			t.Setenv("SSH_MODE", mode)
			before, _ := os.ReadFile(filepath.Join(dir, "server.env"))
			k, out := a.testKeyTask(t)
			if code := k.run("use", other); code == 0 {
				t.Fatalf("geçildi: %s", out)
			}
			newKey(t, filepath.Join(dir, "id_ed25519_kvm.new"))
			k, out = a.testKeyTask(t)
			if mode != "badpass" && k.run("new", "") == 0 {
				t.Fatalf("yeni anahtara geçildi: %s", out)
			}
			if after, _ := os.ReadFile(filepath.Join(dir, "server.env")); string(after) != string(before) {
				t.Errorf("server.env değişti: %s", after)
			}
			if old, _ := filepath.Glob(filepath.Join(dir, "*.old-*")); len(old) != 0 {
				t.Errorf("anahtar taşındı: %v", old)
			}
		})
	}
}

func TestServerKeySwitch(t *testing.T) {
	a, dir, known := keyApp(t)
	def := filepath.Join(dir, "id_ed25519_kvm")
	oldFP := newKey(t, def)
	_ = os.WriteFile(known, []byte(oldFP+"\n"), 0o600)
	// yeni: sunucuya eklenir, denenir, asıl ada geçer; eskisi kalır
	newFP := newKey(t, def+".new")
	k, out := a.testKeyTask(t)
	if code := k.run("new", ""); code != 0 {
		t.Fatalf("yeni: %s", out)
	}
	st := readKeyState(t, a)
	if st.Current.FP != newFP || !st.Tested || st.External || len(st.Keys) != 1 || st.Keys[0].FP != oldFP {
		t.Fatalf("yeni anahtardan sonra: %+v", st)
	}
	if b, _ := os.ReadFile(k.audit); !strings.Contains(string(b), oldFP+" -> "+newFP) {
		t.Errorf("denetim kaydı: %s", b)
	}
	calls, _ := os.ReadFile(known + ".calls")
	for _, l := range strings.Split(strings.TrimSpace(string(calls)), "\n") {
		if strings.Contains(l, "StrictHostKeyChecking=no") || !strings.Contains(l, "IdentitiesOnly=yes") {
			t.Errorf("ssh seçenekleri: %s", l)
		}
	}
	// klasörde duran eskiye dönüş: yine asıl ada taşınır, server.env'ye mutlak yol yazılmaz
	time.Sleep(1100 * time.Millisecond) // arşiv adındaki saniye değişsin
	archived, _ := filepath.Glob(def + ".old-*[0-9]")
	k, out = a.testKeyTask(t)
	if code := k.run("use", archived[0]); code != 0 {
		t.Fatalf("eskiye dönüş: %s", out)
	}
	if env := parseEnv(filepath.Join(dir, "server.env")); env["KEY"] != "" || env["KEY_TESTED"] != oldFP {
		t.Errorf("server.env: %v", env)
	}
	if st := readKeyState(t, a); st.Current.FP != oldFP || !st.Tested {
		t.Errorf("eskiye dönüşten sonra: %+v", st)
	}
	// dışarıdaki anahtar: kopyalanmaz, yalnız yeri yazılır
	home, _ := os.UserHomeDir()
	extFP := newKey(t, filepath.Join(home, "dis"))
	k, out = a.testKeyTask(t)
	if code := k.run("use", filepath.Join(home, "dis")); code != 0 {
		t.Fatalf("dış anahtar: %s", out)
	}
	if env := parseEnv(filepath.Join(dir, "server.env")); env["KEY"] != "~/dis" || env["KEY_TESTED"] != extFP {
		t.Errorf("server.env: %v", env)
	}
	// anahtar dosyası sonradan değişirse "denendi" sayılmaz
	_ = os.Remove(filepath.Join(home, "dis"))
	newKey(t, filepath.Join(home, "dis"))
	if st := readKeyState(t, a); st.Tested {
		t.Error("değişen anahtar denenmiş görünüyor")
	}
}

func TestServerKeyRefusesOpenPermissions(t *testing.T) {
	a, _, _ := keyApp(t)
	p := filepath.Join(t.TempDir(), "k")
	newKey(t, p)
	_ = os.Chmod(p, 0o644)
	k, out := a.testKeyTask(t)
	if k.run("use", p) == 0 || !strings.Contains(out.String(), "chmod 600") {
		t.Errorf("açık izinli anahtar: %s", out)
	}
}

// authorized_keys'e ekleme betiği: yarım son satırı bozmaz, aynı anahtarı ikinci kez eklemez
func TestAddKeyScript(t *testing.T) {
	home := t.TempDir()
	f := filepath.Join(home, ".ssh", "authorized_keys")
	_ = os.MkdirAll(filepath.Dir(f), 0o700)
	_ = os.WriteFile(f, []byte("ssh-rsa AAA eski"), 0o600)
	for range 2 {
		cmd := exec.Command("sh", "-c", addKeyScript)
		cmd.Env = append(os.Environ(), "HOME="+home)
		cmd.Stdin = strings.NewReader("ssh-ed25519 BBB yeni 100%s\n")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	if b, _ := os.ReadFile(f); string(b) != "ssh-rsa AAA eski\nssh-ed25519 BBB yeni 100%s\n" {
		t.Errorf("authorized_keys: %q", b)
	}
}

func TestOpenKeyTaskRejects(t *testing.T) {
	a, _, _ := keyApp(t)
	for _, c := range []struct {
		task, server, key string
		code              int
	}{{"key_test", "kvm", "", 409}, {"key_use", "kvm", "~/yok", 400}, {"key_use", "kvm", "", 400}, {"key_new", "yok", "", 404}} {
		if _, code, err := a.openKeyTask(c.task, c.server, c.key, 24, 80); err == nil || code != c.code {
			t.Errorf("%+v: kod %d %v", c, code, err)
		}
	}
}
