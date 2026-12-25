package manifest

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"keylab/internal/shellgold"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// component_validate.py ile karşılaştırmalı testler. Python'un os.walk sırası belirsiz olduğundan
// güvenlik ihlali içeren denemelerde tek ihlal kullanılır.

func runValidatePy(t *testing.T) pyOut {
	t.Helper()
	g := goldGet[pyGold](t)
	return pyOut{g.Code, g.Stdout, g.Stderr}
}

func cmpValidate(t *testing.T, label, arg string, strict, unsigned bool) {
	t.Helper()
	py := runValidatePy(t)
	lines, code := ValidatePackage(arg, strict, unsigned)
	lines = normSS(lines, arg)
	// Python çıktısı "...\n\nSonuç" biçimindedir; yalnızca sondaki boş satırı kırpar
	if code != py.code || !reflect.DeepEqual(lines, py.stdout) {
		t.Errorf("%s: fark\n--- python (kod %d)\n%s\n--- go (kod %d)\n%s", label, py.code, strings.Join(py.stdout, "\n"), code, strings.Join(lines, "\n"))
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
		cmpValidate(t, "arşiv "+name, arc, false, true)
	}
	// olmayan yol
	cmpValidate(t, "olmayan", filepath.Join(tmp, "yok-1.0.0.tar.gz"), false, false)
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
