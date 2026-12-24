package manifest

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"keylab/internal/shellgold"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// component_validate.py ile karşılaştırmalı testler. Python'un os.walk sırası belirsiz olduğundan
// güvenlik ihlali içeren denemelerde tek ihlal kullanılır.

func runValidatePy(t *testing.T, root string, args ...string) pyOut {
	t.Helper()
	g := goldDo(t, func() pyGold {
		o := runValidatePyLive(t, root, args...)
		return pyGold{o.code, normSS(o.stdout, args[0]), normSS(o.stderr, args[0])}
	})
	return pyOut{g.Code, g.Stdout, g.Stderr}
}

func runValidatePyLive(t *testing.T, root string, args ...string) pyOut {
	t.Helper()
	cmd := exec.Command("python3", append([]string{"-I", filepath.Join(root, "referans/kabuk/sistem/Helpers/component_validate.py")}, args...)...)
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	err := cmd.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return pyOut{code, strings.Split(strings.TrimRight(so.String(), "\n"), "\n"), splitLines(se.String())}
}

func cmpValidate(t *testing.T, label, root, arg string, strict, unsigned bool) {
	t.Helper()
	args := []string{arg}
	if strict {
		args = append(args, "--strict")
	}
	if unsigned {
		args = append(args, "--unsigned")
	}
	py := runValidatePy(t, root, args...)
	lines, code := ValidatePackage(arg, strict, unsigned)
	lines = normSS(lines, arg)
	// Python çıktısı "...\n\nSonuç" biçimindedir; yalnızca sondaki boş satırı kırpar
	if code != py.code || !reflect.DeepEqual(lines, py.stdout) {
		t.Errorf("%s: fark\n--- python (kod %d)\n%s\n--- go (kod %d)\n%s", label, py.code, strings.Join(py.stdout, "\n"), code, strings.Join(lines, "\n"))
	}
}

func cmpValidateLive(t *testing.T, label, root, arg string, strict, unsigned bool) {
	t.Helper()
	args := []string{arg}
	if strict {
		args = append(args, "--strict")
	}
	if unsigned {
		args = append(args, "--unsigned")
	}
	py := runValidatePyLive(t, root, args...)
	lines, code := ValidatePackage(arg, strict, unsigned)
	// Python çıktısı "...\n\nSonuç" biçimindedir; yalnızca sondaki boş satırı kırpar
	if code != py.code || !reflect.DeepEqual(lines, py.stdout) {
		t.Errorf("%s: fark\n--- python (kod %d)\n%s\n--- go (kod %d)\n%s", label, py.code, strings.Join(py.stdout, "\n"), code, strings.Join(lines, "\n"))
	}
}

func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	if out, err := exec.Command("cp", "-R", src, dst).CombinedOutput(); err != nil {
		t.Fatalf("cp: %v %s", err, out)
	}
}

func makeArchive(t *testing.T, path string, files map[string]string, extra func(tw *tar.Writer)) {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		tw.WriteHeader(&tar.Header{Name: n, Mode: 0o644, Size: int64(len(files[n])), Typeflag: tar.TypeReg})
		tw.Write([]byte(files[n]))
	}
	if extra != nil {
		extra(tw)
	}
	tw.Close()
	gz.Close()
	os.WriteFile(path, buf.Bytes(), 0o644)
}

func TestValidatePackageArchives(t *testing.T) {
	root := goldRoot(t)
	// gerçek paket → <id>-<sürüm>.tar.gz
	for _, src := range []string{"components/utility/0.1.0", "components/kurulum/0.1.0"} {
		if _, err := os.Stat(filepath.Join(root, src)); err != nil {
			t.Logf("atlandı (paket yok; components/ eşitlenmemiş): %s", src)
			continue
		}
		// gerçek paketler makineye bağlıdır (tar'ın ek dosyaları, yerel paket içeriği): altın dosyaya girmez, yalnız kabuk/python varsa canlı
		if _, err := os.Stat(filepath.Join(root, "referans/kabuk/sistem/Helpers/component_validate.py")); err != nil {
			continue
		}
		parts := strings.Split(src, "/")
		id, ver := parts[1], parts[2]
		tmp := t.TempDir()
		pk := filepath.Join(tmp, id+"-"+ver)
		copyTree(t, filepath.Join(root, src), pk)
		arc := filepath.Join(tmp, id+"-"+ver+".tar.gz")
		if out, err := exec.Command("tar", "czf", arc, "-C", tmp, id+"-"+ver).CombinedOutput(); err != nil {
			t.Fatalf("tar: %v %s", err, out)
		}
		cmpValidateLive(t, id+" arşiv imzasız", root, arc, false, false)
		cmpValidateLive(t, id+" arşiv --unsigned", root, arc, false, true)
		os.WriteFile(arc+".sig", []byte("sig"), 0o644)
		cmpValidateLive(t, id+" arşiv .sig", root, arc, false, false)
	}
	man := `{"id":"abc","version":"1.0.0","sshpocket_api":1,"runner":"ansible","profiles":[{"id":"ubuntu-26.04","status":"supported"}],"actions":{"durum":{"cmd":"ansible-playbook playbooks/x.yml","effects":[]}}}`
	tmp := t.TempDir()
	cases := map[string]struct {
		name  string
		files map[string]string
		extra func(*tar.Writer)
		exact bool // iletinin tamamı Python ile aynı olmalı (özel durumlar)
	}{
		"kök yanlış":      {"abc-1.0.0.tar.gz", map[string]string{"baska/component.json": man}, nil, true},
		"iki kök":         {"abc-1.0.0.tar.gz", map[string]string{"abc-1.0.0/component.json": man, "x/y": "1"}, nil, true},
		"boş ad":          {"kotu.tar.gz", map[string]string{"abc-1.0.0/component.json": man}, nil, true},
		"geçerli minimal": {"abc-1.0.0.tar.gz", map[string]string{"abc-1.0.0/component.json": man, "abc-1.0.0/VERSION": "1.0.0\n", "abc-1.0.0/requirements.txt": "a==1 --hash=sha256:aa\n", "abc-1.0.0/playbooks/x.yml": "- hosts: all\n"}, nil, true},
		"geçişli yol":     {"abc-1.0.0.tar.gz", map[string]string{"abc-1.0.0/../x": "1"}, nil, true},
		"mutlak yol":      {"abc-1.0.0.tar.gz", map[string]string{"/etc/x": "1"}, nil, true},
		"sembolik üye": {"abc-1.0.0.tar.gz", map[string]string{"abc-1.0.0/component.json": man}, func(tw *tar.Writer) {
			tw.WriteHeader(&tar.Header{Name: "abc-1.0.0/bag", Linkname: "/etc/passwd", Typeflag: tar.TypeSymlink, Mode: 0o777})
		}, true},
	}
	for _, p := range shellgold.Ordered(cases) {
		name, c := p.K, p.V
		arc := filepath.Join(tmp, c.name)
		makeArchive(t, arc, c.files, c.extra)
		cmpValidate(t, "arşiv "+name, root, arc, false, true)
	}
	// olmayan yol
	cmpValidate(t, "olmayan", root, filepath.Join(tmp, "yok-1.0.0.tar.gz"), false, false)
}

func TestSplitExt(t *testing.T) {
	for name, want := range map[string]string{".env": "", "a.yml": ".yml", "a.b.c": ".c", "README": "", "..x": "", ".a.b": ".b", "x.": ".", "dir/f.SH": ".SH"} {
		if got := splitExt(name); got != want {
			t.Errorf("splitExt(%q)=%q want %q", name, got, want)
		}
	}
	_ = json.Marshal
	_ = fmt.Sprint
}
