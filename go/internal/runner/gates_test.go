package runner

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"keylab/internal/manifest"
	"keylab/internal/shellgold"
)

// goldRoot: altın dosyalı testler için kök; oynatmada kabuk motoru gerekmez, yalnız kayıt modunda gerekir.
func goldRoot(t *testing.T) string {
	t.Helper()
	if os.Getenv("KEYLAB_KAYIT_KABUK") == "1" {
		return engineRoot(t)
	}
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

// runShell: kabuk çalışmasının altın dosyalı hali (yan etkisiz testler için; anahtar = test adı + sıra).
// Kabuğun dosya sistemine yazdığı sonucu okuyan testler runShellLive kullanır (kabuk motoru gerekir).
var gold = shellgold.NewGold("shell")

func goldDo[T any](t *testing.T, f func() T) T {
	t.Helper()
	return shellgold.GoldDo(gold, t, f)
}

// liveRoot: kabuk motoru varsa kökü döndürür (makineye/OS'a bağlı, altın dosyaya girmeyen denetimler için).
func liveRoot() (string, bool) {
	root, _ := filepath.Abs("../../..")
	_, err := os.Stat(filepath.Join(root, "referans/kabuk/sistem/Helpers/ComponentsGates.sh"))
	return root, err == nil
}

func runShell(t *testing.T, root string, env []string, stdin, prelude, fn string, args ...string) shOut {
	t.Helper()
	g := goldDo(t, func() gOut {
		r := runShellLive(t, root, env, stdin, prelude, fn, args...)
		return gOut{r.code, reTmp.ReplaceAllString(r.stdout, "<T>"), reTmp.ReplaceAllString(r.stderr, "<T>")}
	})
	return shOut{g.Code, g.Stdout, g.Stderr}
}

// repoRoot: depo kökü (eski motor GEREKMEZ; gerçek paket yoksa testler kendileri atlar).
func repoRoot(t *testing.T) string {
	t.Helper()
	root, _ := filepath.Abs("../../..")
	return root
}

// engineRoot: yalnız kayıt modu için eski motor gerekir.
func engineRoot(t *testing.T) string {
	t.Helper()
	return shellgold.RequireEngine(t, "sistem/Helpers/ComponentsGates.sh")
}

type shOut struct {
	code           int
	stdout, stderr string
}

var gateLibs = []string{"Components.sh", "ComponentsInstall.sh", "ComponentsManifest.sh", "ComponentsRun.sh", "ComponentsVars.sh", "ComponentsGates.sh", "ComponentsExec.sh", "ComponentsRunCLI.sh", "ComponentsVenv.sh", "Validate.sh", "ModuleFiles.sh", "SSHModule.sh", "Servers.sh"}

// runShellLive: kütüphaneleri yükler, PRELUDE'u çalıştırır, işlevi çağırır; stdin verilebilir (gerçek kabuk).
func runShellLive(t *testing.T, root string, env []string, stdin, prelude, fn string, args ...string) shOut {
	t.Helper()
	script := `export SISTEM_PATH="$1"; shift; for l in $LIBS; do . "$SISTEM_PATH/Helpers/$l" || exit 99; done; eval "$PRELUDE"; "$@"`
	cmd := exec.Command("bash", append([]string{"-c", script, "_", filepath.Join(root, "referans/kabuk/sistem"), fn}, args...)...)
	cmd.Env = append(os.Environ(), append(env, "LIBS="+strings.Join(gateLibs, " "), "PRELUDE="+prelude)...)
	cmd.Stdin = strings.NewReader(stdin)
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	err := cmd.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return shOut{code, so.String(), se.String()}
}

func infoOf(t *testing.T, p string) []string {
	if _, err := os.Stat(p); err != nil {
		t.Skipf("gerçek paket yok (components/ eşitlenmemiş; bu test USB paketleriyle yerelde koşar): %s", p)
	}
	lines, errs, code := manifest.ValidateFile(p, "", "")
	if code != 0 {
		t.Fatalf("%s: %v", p, errs)
	}
	return lines
}

// readLine, bash `read -r` gibi: satır sonuna kadar okur; hiç bayt yoksa ya da satır sonsuz kalan parça varsa hata (EOF).
func readLine(r *strings.Reader) (string, error) {
	var sb strings.Builder
	for {
		b, err := r.ReadByte()
		if err != nil {
			return sb.String(), fmt.Errorf("eof")
		}
		if b == '\n' {
			return sb.String(), nil
		}
		sb.WriteByte(b)
	}
}

func TestWarnVarsMatchesShell(t *testing.T) {
	root := goldRoot(t)
	for _, in := range []string{"", "e\n", "h\n", "e\ne\n", "e\nh\n"} {
		for _, names := range [][]string{nil, {"a"}, {"a", "b"}} {
			sh := runShell(t, root, nil, in, "", "comp_gate_warn_vars", names...)
			var out bytes.Buffer
			rd := strings.NewReader(in)
			err := WarnVars(names, func(p string) (string, bool) {
				out.WriteString(p)
				l, e := readLine(rd)
				if e != nil {
					out.WriteString("\n")
					return "", false
				}
				return l, true
			})
			got := out.String()
			if err != nil {
				got += err.Error() + "\n"
			}
			if (sh.code == 0) != (err == nil) || sh.stderr != got {
				t.Errorf("%q %v: kabuk(%d)=%q go(%v)=%q", in, names, sh.code, sh.stderr, err == nil, got)
			}
		}
	}
}
