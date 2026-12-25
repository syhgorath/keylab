package trust

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"keylab/internal/shellgold"
)

// repoRoot: depo kökü.
func repoRoot(t *testing.T) string {
	t.Helper()
	root, _ := filepath.Abs("../../..")
	return root
}

var (
	reTmp = regexp.MustCompile(`(?:/private)?(?:/var/folders/[^/\s]+/[^/\s]+/T|/tmp)/[^\s"']+`) // geçici yollar altın dosyaya girmesin
)

type gOut struct {
	Code           int
	Stdout, Stderr string
}

// runShellG: kabuk işlevinin kayıtlı sonucu (altın dosya). Anahtar: test adı + sıra.
var gold = shellgold.NewGold("shell")

func goldGet[T any](t *testing.T) T {
	t.Helper()
	return shellgold.GoldGet[T](gold, t)
}

func runShellG(t *testing.T) shOut {
	t.Helper()
	g := goldGet[gOut](t)
	return shOut{g.Code, g.Stdout, g.Stderr}
}

type shOut struct {
	code           int
	stdout, stderr string
}

const goodSigner = `sshpocket-component namespaces="sshpocket-component" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIKVJS3mGlCaOT/l8XfR0TxuKxqLUs6PpVDa9TYqm0fLn`
const sha1 = "a10e7c3d85ab14a1372ab94e2b2a7b0815613fa28f3d3cc64eb0dd9db8f3789d"

func block(id string, kv ...string) string {
	s := "[" + id + "]\n"
	for i := 0; i < len(kv); i += 2 {
		s += kv[i] + " = " + kv[i+1] + "\n"
	}
	return s
}

func full(id string) string {
	return block(id, "repo", "o/"+id, "version", "1.2.3", "sha256", sha1, "signers", goodSigner)
}

func TestLockMatchesRecording(t *testing.T) {
	cases := map[string]string{
		"geçerli":            full("utility") + "\n" + full("kurulum"),
		"yorumlu":            "# başlık\n\n" + full("a") + "# son\n",
		"crlf":               strings.ReplaceAll(full("a"), "\n", "\r\n"),
		"son satır yok":      strings.TrimSuffix(full("a"), "\n"),
		"boş dosya":          "",
		"yalnız yorum":       "# x\n",
		"başlıksız":          "repo = a/b\n",
		"yinelenen paket":    full("a") + full("a"),
		"yinelenen anahtar":  block("a", "repo", "o/a", "repo", "o/b", "version", "1.2.3", "sha256", sha1, "signers", goodSigner),
		"bilinmeyen anahtar": block("a", "repo", "o/a", "version", "1.2.3", "sha256", sha1, "signers", goodSigner, "extra", "x"),
		"anlaşılmayan satır": full("a") + "çöp satır\n",
		"geçersiz kimlik":    full("A"),
		"boş kimlik":         full(""),
		"repo ..":            block("a", "repo", "o/a..b", "version", "1.2.3", "sha256", sha1, "signers", goodSigner),
		"repo kötü":          block("a", "repo", "oa", "version", "1.2.3", "sha256", sha1, "signers", goodSigner),
		"sürüm kötü":         block("a", "repo", "o/a", "version", "1.2", "sha256", sha1, "signers", goodSigner),
		"özet kısa":          block("a", "repo", "o/a", "version", "1.2.3", "sha256", "abc", "signers", goodSigner),
		"özet büyük harf":    block("a", "repo", "o/a", "version", "1.2.3", "sha256", strings.ToUpper(sha1), "signers", goodSigner),
		"signers kötü":       block("a", "repo", "o/a", "version", "1.2.3", "sha256", sha1, "signers", "ssh-rsa AAAA"),
		"signers yorumlu":    block("a", "repo", "o/a", "version", "1.2.3", "sha256", sha1, "signers", goodSigner+" bir yorum"),
		"signers ctrl":       block("a", "repo", "o/a", "version", "1.2.3", "sha256", sha1, "signers", goodSigner+" y\x01z"),
		"alan eksik":         block("a", "repo", "o/a", "version", "1.2.3", "sha256", sha1),
		"sondaki boşluk":     "[a]\nrepo = o/a   \nversion = 1.2.3\nsha256 = " + sha1 + "\nsigners = " + goodSigner + "\n",
		"= çevresi yok":      "[a]\nrepo=o/a\nversion=1.2.3\nsha256=" + sha1 + "\nsigners=" + goodSigner + "\n",
		"girintili":          "[a]\n  repo = o/a\n",
		"başlık boşluklu":    "[a ]\n",
		"büyük anahtar":      "[a]\nRepo = o/a\n",
		"başlıkta yorum":     "[a] # x\n",
		"çok paket":          full("a") + full("b") + full("c"),
	}
	names := make([]string, 0, len(cases))
	for n := range cases {
		names = append(names, n)
	}
	sort.Strings(names) // sıralı anahtar için deterministik sıra
	for _, name := range names {
		text := cases[name]
		dir := t.TempDir()
		lf := filepath.Join(dir, "components.lock")
		os.WriteFile(lf, []byte(text), 0o600)
		sh := runShellG(t)
		lock, err := LoadLock(lf)
		gcode := 0
		if err != nil {
			gcode = 1
		}
		if sh.code != gcode {
			t.Errorf("%s: kayıt=%d (%q) go=%d (%v)", name, sh.code, sh.stderr, gcode, err)
			continue
		}
		if err != nil {
			if strings.TrimSpace(sh.stderr) != err.Error() {
				t.Errorf("%s: ileti kayıt=%q go=%q", name, strings.TrimSpace(sh.stderr), err)
			}
			continue
		}
		ids := runShellG(t)
		want := strings.Fields(ids.stdout)
		got := append([]string(nil), lock.IDs()...)
		sort.Strings(got)
		if strings.Join(want, ",") != strings.Join(got, ",") {
			t.Errorf("%s: kimlikler kayıt=%v go=%v", name, want, got)
		}
		for _, id := range want {
			e, _ := lock.Get(id)
			fields := map[string]string{"repo": e.Repo, "version": e.Version, "sha256": e.SHA256, "signers": e.Signers}
			for _, k := range []string{"repo", "sha256", "signers", "version"} { // sabit sıra: altın dosya anahtarı sıraya bağlı
				v := fields[k]
				g := runShellG(t)
				if strings.TrimSuffix(g.stdout, "\n") != v {
					t.Errorf("%s: %s.%s kayıt=%q go=%q", name, id, k, g.stdout, v)
				}
			}
		}
	}
	// olmayan dosya: boş kilit
	l, err := LoadLock(filepath.Join(t.TempDir(), "yok"))
	if err != nil || len(l.Entries) != 0 {
		t.Errorf("olmayan dosya: %v %v", l, err)
	}
}

func TestRealLockParses(t *testing.T) {
	root := repoRoot(t)
	l, err := LoadLock(filepath.Join(root, "components.lock"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := l.Get("linux-hardening"); !ok {
		t.Fatal("gerçek kilitte linux-hardening yok")
	}
}

func TestVersionCmpMatchesRecording(t *testing.T) {
	vs := []string{"0.0.0", "0.1.0", "0.1.2", "0.10.0", "0.9.9", "1.0.0", "1.0.01", "01.0.0", "10.0.0", "2.2.0", "3.7.0", "0.13.0", "0.12.1", "99999999.0.0"}
	for _, a := range vs {
		for _, b := range vs {
			sh := runShellG(t)
			want := strings.TrimSpace(sh.stdout)
			got := map[int]string{1: "1", 0: "0", -1: "-1"}[VersionCmp(a, b)]
			if want != got {
				t.Errorf("%s %s: kayıt=%s go=%s", a, b, want, got)
			}
		}
	}
}
