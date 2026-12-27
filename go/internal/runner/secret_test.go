//go:build !windows

package runner

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"keylab/internal/trust"
)

const secretDemo = `{"id":"demo","version":"0.1.0","sshpocket_api":1,"runner":"ansible","inventory_group":"demo","name":"Demo","description":"d",
 "profiles":[{"id":"ubuntu-26.04","status":"supported"}],
 "requires":{"control":{"python":">=3.12","packages":["ansible-core"]},"target":{"python":">=3.9"}},
 "actions":{"apply":{"cmd":"ansible-playbook playbooks/a.yml","effects":["changes-config"],"confirm":"yes-no","warnings":["w"]}},
 "vars":[{"name":"demo_x","type":"string","default":"","group":"G","description":"x"}],
 "setting_cards":[{"id":"db","label":"DB","secret":{"label":"Yönetici parolası","root_file":"/etc/demo/kok","file":"db/.env","key":"DB_PASSWORD"}},{"id":"bos","label":"Boş"}],
 "settings":[{"id":"x","card":"db","label":"X","var":"demo_x","description":"d","apply_via":["apply"]},{"id":"y","card":"bos","label":"Y","var":"demo_x","description":"d","apply_via":["apply"]}]}`

// sahte ssh: argümanları ve sudo parolasını (stdin) kaydeder; istenen çıktıyı ve çıkış kodunu verir
const secretSSH = `#!/bin/bash
printf '%s\n' "$@" > "$SECRET_LOG"
IFS= read -r pw; printf '%s' "$pw" > "$SECRET_LOG.pw"
printf '%b' "$SECRET_OUT"
exit "${SECRET_RC:-0}"
`

type fakeClip struct {
	mu      sync.Mutex
	value   string
	writes  []string
	onWrite func()
}

func (f *fakeClip) Write(s string) error {
	f.mu.Lock()
	f.value, f.writes = s, append(f.writes, s)
	f.mu.Unlock()
	if f.onWrite != nil && s != "" {
		f.onWrite()
	}
	return nil
}
func (f *fakeClip) Read() (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.value, nil
}

type secretRun struct {
	rc   int
	out  string
	clip *fakeClip
	log  string
}

func runSecret(t *testing.T, card, stdin, sshOut, sshRC string, hold time.Duration, setup func(*fakeClip, context.CancelFunc)) secretRun {
	t.Helper()
	w := newWorld(t)
	os.WriteFile(filepath.Join(w.shared, "tools", "ssh"), []byte(secretSSH), 0o755)
	root := t.TempDir()
	comps := filepath.Join(root, "components")
	pkg := filepath.Join(comps, "demo", "0.1.0")
	os.MkdirAll(pkg, 0o755)
	os.WriteFile(filepath.Join(pkg, "component.json"), []byte(secretDemo), 0o644)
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
	srv := filepath.Join(root, "servers", "srv")
	os.MkdirAll(srv, 0o700)
	os.WriteFile(filepath.Join(srv, "server.env"), []byte("IP=10.0.0.5\nUSER=deploy\nKEY="+w.key+"\n"), 0o600)
	log := filepath.Join(t.TempDir(), "ssh.log")
	t.Setenv("SECRET_LOG", log)
	t.Setenv("SECRET_OUT", sshOut)
	t.Setenv("SECRET_RC", sshRC)
	clip := &fakeClip{value: "eski"}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	if setup != nil {
		setup(clip, cancel)
	}
	old := newClipboard
	newClipboard = func() (clipboard, error) { return clip, nil }
	t.Cleanup(func() { newClipboard = old })
	var out bytes.Buffer
	var in io.Reader = strings.NewReader(stdin)
	c := &CLI{ComponentsDir: comps, LockPath: filepath.Join(root, "components.lock"), ServersDir: filepath.Join(root, "servers"), KnownHosts: w.known,
		Ctx: ctx, Stdin: in, Stdout: &out, Stderr: &out, Sudo: savedSudoForTest}
	r := secretRun{clip: clip, log: log}
	r.rc = c.CopySecret("demo", card, "srv", hold)
	r.out = out.String()
	return r
}

func TestCopySecretCopiesThenClears(t *testing.T) {
	const value, sudo = "Gizli-Deger_42!", "sudo-deneme"
	r := runSecret(t, "db", sudo+"\n", value+"\n", "0", 20*time.Millisecond, nil)
	if r.rc != 0 || len(r.clip.writes) != 2 || r.clip.writes[0] != value || r.clip.writes[1] != "" {
		t.Fatalf("rc=%d pano=%q\n%s", r.rc, r.clip.writes, r.out)
	}
	if strings.Contains(r.out, value) || strings.Contains(r.out, sudo) {
		t.Errorf("gizli değer çıktıda:\n%s", r.out)
	}
	args, _ := os.ReadFile(r.log)
	pw, _ := os.ReadFile(r.log + ".pw")
	if string(pw) != sudo || strings.Contains(string(args), sudo) {
		t.Errorf("sudo parolası yalnız standart girdiden gitmeli: %q\n%s", pw, args)
	}
	for _, want := range []string{"BatchMode=yes", "StrictHostKeyChecking=yes", "deploy@10.0.0.5", "sudo -S -p '' sh -c '", "keylab '/etc/demo/kok' 'db/.env' 'DB_PASSWORD'"} {
		if !strings.Contains(string(args), want) {
			t.Errorf("ssh komutunda yok: %q\n%s", want, args)
		}
	}
}

// Kullanıcı bu arada başka bir şey kopyaladıysa pano silinmez; koşu iptal edilirse (terminal kapandı) pano hemen silinir.
func TestCopySecretClearRules(t *testing.T) {
	r := runSecret(t, "db", "x\n", "deger\n", "0", 20*time.Millisecond, func(c *fakeClip, _ context.CancelFunc) {
		c.onWrite = func() {
			go func() { c.mu.Lock(); c.value = "baska bir metin"; c.mu.Unlock() }()
			time.Sleep(5 * time.Millisecond)
		}
	})
	if r.rc != 0 || r.clip.value != "baska bir metin" || len(r.clip.writes) != 1 {
		t.Errorf("kullanıcının panosuna dokunulmamalı: %q %q\n%s", r.clip.value, r.clip.writes, r.out)
	}
	start := time.Now()
	r = runSecret(t, "db", "x\n", "deger\n", "0", time.Minute, func(c *fakeClip, cancel context.CancelFunc) { c.onWrite = cancel })
	if time.Since(start) > 20*time.Second || r.clip.value != "" {
		t.Errorf("iptalde pano hemen silinmeli: %q\n%s", r.clip.value, r.out)
	}
	start = time.Now()
	r = runSecret(t, "db", "x\n\n", "deger\n", "0", time.Minute, nil)
	if time.Since(start) > 20*time.Second || r.clip.value != "" || r.rc != 0 {
		t.Errorf("Enter panoyu hemen silmeli: %q rc=%d\n%s", r.clip.value, r.rc, r.out)
	}
}

func TestCopySecretRefusals(t *testing.T) {
	for name, c := range map[string]struct{ card, out, rc, want string }{
		"sırsız kart":   {"bos", "x\n", "0", "bildirilmemiş"},
		"olmayan kart":  {"yok", "x\n", "0", "bildirilmemiş"},
		"ssh başarısız": {"db", "yarim", "255", "okunamadı"},
		"dosya yok":     {"db", "", "23", "Parola dosyası sunucuda yok"},
		"kayıt yok":     {"db", "", "21", "klasör kaydı yok"},
		"kayıt bozuk":   {"db", "", "22", "beklenen biçimde değil"},
		"boş değer":     {"db", "\n", "0", "tek satırlık"},
		"çok satır":     {"db", "bir\niki\n", "0", "tek satırlık"},
		"denetim kodu":  {"db", "a\033[2Jb\n", "0", "tek satırlık"},
		"çok uzun":      {"db", strings.Repeat("u", 300) + "\n", "0", "tek satırlık"},
	} {
		r := runSecret(t, c.card, "x\n", c.out, c.rc, 20*time.Millisecond, nil)
		if r.rc == 0 || !strings.Contains(r.out, c.want) || len(r.clip.writes) != 0 {
			t.Errorf("%s: rc=%d pano=%q (beklenen %q)\n%s", name, r.rc, r.clip.writes, c.want, r.out)
		}
	}
}

// Sunucudaki sabit betik (sudo olmadan, yerel kabukta): doğru satırı verir, bozuk klasör kaydını ve olmayan dosyayı reddeder.
func TestSecretScript(t *testing.T) {
	if strings.Contains(secretScript, "'") {
		t.Fatal("betik tek tırnak içeremez")
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(dir, "ana")
	os.MkdirAll(filepath.Join(base, "db"), 0o700)
	os.WriteFile(filepath.Join(base, "db", ".env"), []byte("DB_HOST=h\nDB_PASSWORD=p=a ss$\nDB_PASSWORD=ikinci\n"), 0o600)
	os.WriteFile(filepath.Join(base, "db", "tek"), []byte("ilk-satir\nikinci\n"), 0o600)
	loc := filepath.Join(dir, "kok")
	os.WriteFile(loc, []byte(base+"\n"), 0o600)
	run := func(root, file, key string) (string, int) {
		out, err := exec.Command("sh", "-c", secretScript, "keylab", root, file, key).Output()
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return string(out), ee.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		return string(out), 0
	}
	if out, rc := run(loc, "db/.env", "DB_PASSWORD"); rc != 0 || out != "p=a ss$\n" {
		t.Errorf("anahtar: %q %d", out, rc)
	}
	if out, rc := run("", filepath.Join(base, "db", "tek"), ""); rc != 0 || out != "ilk-satir\n" {
		t.Errorf("ilk satır: %q %d", out, rc)
	}
	for name, c := range map[string]struct {
		content string
		rc      int
	}{"göreli": {"ana\n", 22}, "üst klasör": {base + "/../ana\n", 22}, "kabuk": {base + ";id\n", 22}, "boş": {"\n", 22}} {
		os.WriteFile(loc, []byte(c.content), 0o600)
		if out, rc := run(loc, "db/.env", "DB_PASSWORD"); rc != c.rc || out != "" {
			t.Errorf("%s: %q %d", name, out, rc)
		}
	}
	if _, rc := run(filepath.Join(dir, "yok"), "db/.env", ""); rc != 21 {
		t.Errorf("kayıt yok: %d", rc)
	}
	os.WriteFile(loc, []byte(base+"\n"), 0o600)
	if _, rc := run(loc, "db/yok", ""); rc != 23 {
		t.Errorf("dosya yok: %d", rc)
	}
}
