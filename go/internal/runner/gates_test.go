package runner

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"keylab/internal/manifest"
	"keylab/internal/shellgold"
)

var (
	reTmp = regexp.MustCompile(`(?:/private)?(?:/var/folders/[^/\s]+/[^/\s]+/T|/tmp)/[^\s"']+`) // geçici yollar altın dosyaya girmesin
)

type gOut struct {
	Code           int
	Stdout, Stderr string
}

var gold = shellgold.NewGold("shell")

func goldGet[T any](t *testing.T) T {
	t.Helper()
	return shellgold.GoldGet[T](gold, t)
}

// runShell: kabuk çalışmasının kayıtlı sonucu (altın dosya; anahtar = test adı + sıra).
func runShell(t *testing.T) shOut {
	t.Helper()
	g := goldGet[gOut](t)
	return shOut{g.Code, g.Stdout, g.Stderr}
}

// repoRoot: depo kökü (gerçek paket yoksa testler kendileri atlar).
func repoRoot(t *testing.T) string {
	t.Helper()
	root, _ := filepath.Abs("../../..")
	return root
}

type shOut struct {
	code           int
	stdout, stderr string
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
	for _, in := range []string{"", "e\n", "h\n", "e\ne\n", "e\nh\n"} {
		for _, names := range [][]string{nil, {"a"}, {"a", "b"}} {
			sh := runShell(t)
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
