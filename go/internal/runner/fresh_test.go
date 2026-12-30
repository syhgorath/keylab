//go:build !windows

package runner

import (
	"bytes"
	"context"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"keylab/internal/manifest"
	"keylab/internal/servers"
	"keylab/internal/sshsession"
)

// freshSSH: sahte ssh. Giriş denemesinde soket dosyası kurar (ilk FRESH_FAILS deneme başarısız); -O check/stop/exit soket dosyasına bakar.
const freshSSH = `#!/bin/bash
echo "$*" >> "$FRESH_LOG"
path=""
for a in "$@"; do case "$a" in ControlPath=*) path=${a#ControlPath=} ;; esac; done
case " $* " in
*" -O check "*) [ -S "$path" ]; exit $? ;;
*" -O stop "*|*" -O exit "*) [ -n "$FRESH_KEEP" ] || unlink "$path"; exit 0 ;;
esac
case " $* " in *" PreferredAuthentications=none "*) [ -n "$FRESH_WARN" ] && printf '%s\n' "$FRESH_WARN" >&2; exit 255 ;; esac # değişmiş anahtar yoklaması
n=$(cat "$FRESH_COUNT" 2>/dev/null); n=$(( ${n:-0} + 1 )); echo $n > "$FRESH_COUNT"
[ "$n" -le "${FRESH_FAILS:-0}" ] && exit 255
exec python3 -c 'import socket,sys; socket.socket(socket.AF_UNIX).bind(sys.argv[1])' "$path"
`

type freshWorld struct {
	cli   *CLI
	out   *bytes.Buffer
	log   string
	count string
	dir   string
}

func newFresh(t *testing.T, fails int, stdin *os.File) freshWorld {
	t.Helper()
	tools := t.TempDir()
	os.WriteFile(filepath.Join(tools, "ssh"), []byte(freshSSH), 0o755)
	t.Setenv("PATH", tools+":"+os.Getenv("PATH"))
	w := freshWorld{log: filepath.Join(tools, "log"), count: filepath.Join(tools, "count"), out: &bytes.Buffer{}}
	t.Setenv("FRESH_LOG", w.log)
	t.Setenv("FRESH_COUNT", w.count)
	t.Setenv("FRESH_FAILS", strconv.Itoa(fails))
	d, err := os.MkdirTemp("/tmp", "kl-t")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(d) })
	w.dir = d
	t.Setenv(sshsession.EnvDir, d)
	old := freshWait
	freshWait = 10 * time.Millisecond
	t.Cleanup(func() { freshWait = old; sshsession.Discard("u", "h", "22") })
	w.cli = &CLI{Stderr: w.out, Ctx: context.Background()}
	if stdin != nil {
		w.cli.Stdin = stdin
	} else {
		w.cli.Stdin = strings.NewReader("")
	}
	return w
}

func (w freshWorld) calls() string { b, _ := os.ReadFile(w.log); return string(b) }
func (w freshWorld) tries() string {
	b, _ := os.ReadFile(w.count)
	return strings.TrimSpace(string(b))
}

func oldSocket(t *testing.T) string {
	t.Helper()
	p := sshsession.Path("u", "h", "22")
	l, err := net.Listen("unix", p)
	if err != nil {
		t.Fatal(err)
	}
	l.(*net.UnixListener).SetUnlinkOnClose(false)
	l.Close()
	return p
}

func isSocket(p string) bool {
	st, err := os.Lstat(p)
	return err == nil && st.Mode()&os.ModeSocket != 0
}

func devNull(t *testing.T) *os.File {
	t.Helper()
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func TestFreshLoginSuccessReplacesOld(t *testing.T) {
	w := newFresh(t, 0, devNull(t))
	std := oldSocket(t)
	finish, err := w.cli.freshLogin("u", "h", "22", "/k", nil)
	if err != nil {
		t.Fatalf("%v %s", err, w.out)
	}
	fresh := sshsession.Path("u", "h", "22")
	if fresh == std || !isSocket(fresh) || !isSocket(std) {
		t.Fatalf("yeni soket ayrı olmalı, eskisi durmalı: %s %s", std, fresh)
	}
	if got := strings.Join(SSHOptionsFor("u", "h", "22"), " "); !strings.Contains(got, "ControlPath="+fresh+" ") {
		t.Fatalf("motor yeni girişi kullanmalı: %s", got)
	}
	c := w.calls()
	if !strings.Contains(c, "NumberOfPasswordPrompts=1") || !strings.Contains(c, "ControlPath="+fresh) || strings.Contains(c, "-O stop") || strings.Contains(c, "-O exit") {
		t.Fatalf("eski bağlantıya dokunulmamalı: %s", c)
	}
	finish(true)
	if sshsession.Path("u", "h", "22") != std || !isSocket(std) || isSocket(fresh) {
		t.Fatalf("yeni bağlantı asıl yola geçmeli: %s", w.out)
	}
	if !strings.Contains(w.calls(), "ControlPath="+std+" -O stop") {
		t.Fatalf("eski bağlantı yeni iş almayı bırakmalı: %s", w.calls())
	}
}

// Her yeni giriş ayrı adla açılır ve kapatılan bağlantının dosyası kalmaz.
func TestFreshLoginPathsAreUniqueAndCloseRemovesSocket(t *testing.T) {
	w := newFresh(t, 0, devNull(t))
	std := sshsession.Path("u", "h", "22")
	seen := map[string]bool{}
	for range 3 {
		finish, err := w.cli.freshLogin("u", "h", "22", "/k", nil)
		if err != nil {
			t.Fatal(err)
		}
		p := sshsession.Path("u", "h", "22")
		if seen[p] || p == std || len(p)+17 >= 104 {
			t.Fatalf("yol her seferinde yeni ve kısa olmalı: %s", p)
		}
		seen[p] = true
		finish(true)
	}
	// taşınmış bağlantı `-O exit` alınca asıl yolu silmez (kurulduğu adı siler): kapatma dosyayı yine de kaldırmalı
	t.Setenv("FRESH_KEEP", "1")
	if err := sshsession.Close("u", "h", "22"); err != nil || isSocket(std) {
		t.Fatalf("kapatınca soket kalmamalı: %v", err)
	}
}

func TestFreshLoginFailureKeepsOld(t *testing.T) {
	w := newFresh(t, 0, devNull(t))
	std := oldSocket(t)
	finish, err := w.cli.freshLogin("u", "h", "22", "/k", nil)
	if err != nil {
		t.Fatal(err)
	}
	fresh := sshsession.Path("u", "h", "22")
	finish(false)
	if sshsession.Path("u", "h", "22") != std || !isSocket(std) || isSocket(fresh) || strings.Contains(w.calls(), "-O stop") {
		t.Fatalf("eski kalmalı, yeni kapanmalı: %s", w.calls())
	}
	if !strings.Contains(w.calls(), "ControlPath="+fresh+" -O exit") {
		t.Fatalf("yeni giriş kapatılmalı: %s", w.calls())
	}
}

func TestFreshLoginRetries(t *testing.T) {
	w := newFresh(t, 2, devNull(t))
	finish, err := w.cli.freshLogin("u", "h", "22", "/k", nil)
	if err != nil || w.tries() != "3" || !strings.Contains(w.out.String(), "deneme 3/3") {
		t.Fatalf("üçüncü denemede geçmeli: %v %s %s", err, w.tries(), w.out)
	}
	finish(false)

	w = newFresh(t, 9, devNull(t))
	std := oldSocket(t)
	if _, err := w.cli.freshLogin("u", "h", "22", "/k", nil); err == nil || w.tries() != "3" {
		t.Fatalf("üç denemede bırakmalı: %v %s", err, w.tries())
	}
	if sshsession.Path("u", "h", "22") != std || !isSocket(std) {
		t.Fatal("eski bağlantı kalmalı")
	}
}

func TestFreshLoginNeedsTerminalAndWorksWithoutApp(t *testing.T) {
	w := newFresh(t, 0, nil)
	if _, err := w.cli.freshLogin("u", "h", "22", "/k", nil); err == nil || w.calls() != "" {
		t.Fatalf("terminalsiz hiç bağlanmamalı: %v %s", err, w.calls())
	}
	w = newFresh(t, 0, devNull(t))
	t.Setenv(sshsession.EnvDir, "") // uygulama dışından
	finish, err := w.cli.freshLogin("u", "h", "22", "/k", nil)
	if err != nil {
		t.Fatalf("%v %s", err, w.out)
	}
	d := sshsession.Dir()
	if d == "" || d == w.dir {
		t.Fatalf("geçici klasör: %q", d)
	}
	finish(true)
	if _, err := os.Stat(d); !os.IsNotExist(err) {
		t.Fatalf("koşuya özel klasör silinmeli: %v", err)
	}
}

func TestChainRefusesFreshLoginStep(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "component.json"), []byte(`{"id":"demo","version":"0.1.0","sshpocket_api":1,"runner":"ansible",
	 "profiles":[{"id":"ubuntu-26.04","status":"supported"}],
	 "actions":{"onizle":{"cmd":"ansible-playbook a.yml","effects":[]},
	            "onayla":{"cmd":"ansible-playbook o.yml","effects":["changes-config"],"requires":["onizle"],"confirm":"yes-no","fresh_login":true}},"vars":[]}`), 0o600)
	info, errs, code := manifest.ValidateFile(filepath.Join(dir, "component.json"), "demo", "0.1.0")
	if code != 0 {
		t.Fatalf("paket geçersiz: %v", errs)
	}
	if _, err := ChainPlan(info, "onayla", "", ""); err == nil || !strings.Contains(err.Error(), "yeni giriş ister") {
		t.Fatalf("zincirlenmemeli: %v", err)
	}
}

// Kapı kısa süre açık kalır: her giriş denemesinden hemen önce yeniden vurulur; vuruş gönderilemiyorsa giriş hiç denenmez.
func TestFreshLoginKnocksBeforeEveryAttempt(t *testing.T) {
	w := newFresh(t, 2, devNull(t))
	seen := []string{}
	finish, err := w.cli.freshLogin("u", "h", "22", "/k", func() error { seen = append(seen, w.tries()); return nil })
	if err != nil || strings.Join(seen, ",") != ",1,2" {
		t.Fatalf("vuruş sırası: %q %v", seen, err)
	}
	finish(true)
	w = newFresh(t, 0, devNull(t))
	if _, err := w.cli.freshLogin("u", "h", "22", "/k", func() error { return servers.ErrKnockSeqMissing }); err == nil || w.tries() != "" || !strings.Contains(err.Error(), "Keychain'de yok") {
		t.Fatalf("vuruşsuz giriş denenmemeli: %v %q", err, w.tries())
	}
}

// Vuruş gidip port açılmadıysa ssh zaman aşımına bırakılmaz; deneme hakkı sürer ve sonraki vuruş tutarsa giriş yapılır.
func TestFreshLoginSkipsSSHWhenGateStaysClosed(t *testing.T) {
	w := newFresh(t, 0, devNull(t))
	n := 0
	finish, err := w.cli.freshLogin("u", "h", "22", "/k", func() error {
		if n++; n == 1 {
			return servers.ErrKnockClosed
		}
		return nil
	})
	if err != nil || n != 2 || w.tries() != "1" || !strings.Contains(w.out.String(), "SSH portu açılmadı") {
		t.Fatalf("vuruş=%d ssh=%q hata=%v\n%s", n, w.tries(), err, w.out)
	}
	finish(true)
	w, n = newFresh(t, 0, devNull(t)), 0
	if _, err := w.cli.freshLogin("u", "h", "22", "/k", func() error { n++; return servers.ErrKnockClosed }); err == nil || n != freshAttempts || w.tries() != "" {
		t.Fatalf("kapı hiç açılmazsa ssh çalışmamalı: vuruş=%d ssh=%q hata=%v", n, w.tries(), err)
	}
}
