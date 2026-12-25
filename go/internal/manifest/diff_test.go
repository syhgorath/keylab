package manifest

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"

	"keylab/internal/shellgold"
)

// Kabuk motorundaki Python doğrulayıcı referanstır: aynı girdide çıkış kodu, stdout ve stderr aynı olmalı.
// Bilinçli fark: Go, Python'un `$` ile kabul ettiği sondaki satır sonunu reddeder (TestTrailingNewlineStricter).

// goldRoot: altın dosyalı testler için kök; oynatmada kabuk/python gerekmez, yalnız kayıt modunda gerekir.
func goldRoot(t *testing.T) string {
	t.Helper()
	if os.Getenv("KEYLAB_KAYIT_KABUK") == "1" {
		return repoRoot(t)
	}
	root, _ := filepath.Abs("../../..")
	return root
}

var (
	reTmp = regexp.MustCompile(`(?:/private)?(?:/var/folders/[^/\s]+/[^/\s]+/T|/tmp)/[^\s"']+`) // geçici yollar altın dosyaya girmesin
)

var gold = shellgold.NewGold("shell")

func goldDo[T any](t *testing.T, f func() T) T {
	t.Helper()
	return shellgold.GoldDo(gold, t, f)
}

// pyGold: python/kabuk çalışmasının kaydedilen biçimi (anahtar: test adı + sıra).
type pyGold struct {
	Code           int
	Stdout, Stderr []string
}

func normSS(ss []string, extra string) []string {
	if len(ss) == 0 {
		return nil
	}
	out := make([]string, len(ss))
	for i, l := range ss {
		if extra != "" {
			l = strings.ReplaceAll(l, extra, "<A>")
		}
		out[i] = reTmp.ReplaceAllString(l, "<T>")
	}
	return out
}

func repoRoot(t *testing.T) string {
	t.Helper()
	root := shellgold.RequireEngine(t, "sistem/Helpers/component_manifest.py")
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 yok")
	}
	return root
}

type pyOut struct {
	code   int
	stdout []string
	stderr []string
}

// kvSt: eski motorun (Python/kabuk) tek çalışmalık sonuçları; anahtar çağıranın verdiği belirlenimli metnin özetidir
// (eşzamanlı testlerde sıra numarası kullanılamaz). Dosya: testdata/kv.json.
var (
	kvOnce sync.Once
	kvSt   *shellgold.Store
)

func kvKey(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:10])
}

// sampled: anahtara göre belirlenimli 1/n örnekleme (kayıt ve oynatma aynı alt kümeyi seçer).
func sampled(key string, n int) bool {
	b, _ := hex.DecodeString(key[:2])
	return int(b[0])%n == 0
}

// squash: uzun çıktıyı (kabul edilen bildirimin tam dökümü) tek satırlık özete indirir; kayıt dosyası şişmesin.
// Hem kaydedilen hem Go tarafı aynı işlemden geçer; kısa çıktılar olduğu gibi kalır.
func squash(ss []string) []string {
	n := 0
	for _, l := range ss {
		n += len(l) + 1
	}
	if n <= 600 {
		return ss
	}
	sum := sha256.Sum256([]byte(strings.Join(ss, "\n")))
	return []string{fmt.Sprintf("özet sha256=%x satır=%d", sum[:8], len(ss))}
}

// pyRec: run'ın sonucunu kayıttan oynatır; KEYLAB_KAYIT_KABUK=1 iken çalıştırıp yazar. Çıktıdaki geçici yollar <T> olur.
func pyRec(t *testing.T, key string, run func() pyOut) pyOut {
	t.Helper()
	kvOnce.Do(func() { kvSt = shellgold.Open(t, "kv") })
	g := shellgold.Do(t, kvSt, key, func() pyGold {
		o := run()
		return pyGold{o.code, squash(normSS(o.stdout, "")), squash(normSS(o.stderr, ""))}
	})
	return pyOut{g.Code, g.Stdout, g.Stderr}
}

// shRec: kabuk çalışmasının ham sonucu (geçici yol normalleştirmesi YOK: çıktıda /tmp/... yolları anlamlıdır); anahtar çağırandan.
func shRec(t *testing.T, key string, run func() shOut) shOut {
	t.Helper()
	kvOnce.Do(func() { kvSt = shellgold.Open(t, "kv") })
	type shGold struct {
		Code           int
		Stdout, Stderr string
	}
	g := shellgold.Do(t, kvSt, key, func() shGold {
		o := run()
		return shGold{o.code, o.stdout, o.stderr}
	})
	return shOut{g.Code, g.Stdout, g.Stderr}
}

// pyRecF: pyRec + Python'un yazdığı dosyanın içeriği (ör. vars.json); oynatmada dosya yazılmaz, içerik kayıttan gelir.
func pyRecF(t *testing.T, key string, run func() (pyOut, string)) (pyOut, string) {
	t.Helper()
	kvOnce.Do(func() { kvSt = shellgold.Open(t, "kv") })
	type fileGold struct {
		pyGold
		File string
	}
	g := shellgold.Do(t, kvSt, key, func() fileGold {
		o, f := run()
		return fileGold{pyGold{o.code, squash(normSS(o.stdout, "")), squash(normSS(o.stderr, ""))}, f}
	})
	return pyOut{g.Code, g.Stdout, g.Stderr}, g.File
}

func runPy(t *testing.T, root string, data []byte, args ...string) pyOut {
	t.Helper()
	return pyRec(t, kvKey(append([]string{"py", string(data)}, args...)...), func() pyOut { return runPyLive(t, root, data, args...) })
}

func runPyLive(t *testing.T, root string, data []byte, args ...string) pyOut {
	t.Helper()
	f, err := os.CreateTemp("", "cm-*.json")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(f.Name())
	f.Write(data)
	f.Close()
	cmd := exec.Command("python3", append([]string{"-I", filepath.Join(root, "referans/kabuk/sistem/Helpers/component_manifest.py"), f.Name()}, args...)...)
	var so, se bytes.Buffer
	cmd.Stdout, cmd.Stderr = &so, &se
	err = cmd.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	// Python şartnamesi terminal eylemini bilmez (#370'te Go iletisi genişletildi); yalnız bu ileti farkı kabul edilir.
	errOut := strings.ReplaceAll(se.String(), "script runner için cmd", "script runner ve terminal eylemi için cmd")
	return pyOut{code, splitLines(so.String()), splitLines(errOut)}
}

func splitLines(s string) []string {
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func compare(t *testing.T, label string, root string, data []byte) {
	t.Helper()
	py := runPy(t, root, data)
	lines, errs, code := Validate(data, "", "")
	if code != py.code || !reflect.DeepEqual(squash(lines), py.stdout) || !reflect.DeepEqual(squash(errs), py.stderr) {
		t.Errorf("%s: fark\n  python: kod=%d out=%q err=%q\n  go:     kod=%d out=%q err=%q", label, py.code, py.stdout, py.stderr, code, squash(lines), squash(errs))
	}
}

// realManifests: testdata/manifests altındaki gerçek paket bildirimleri (linux-hardening 0.2.0, 0.3.0, 0.8.0).
// Yollar paket klasörüne göredir: kayıt anahtarları ve çıktılar her makinede aynıdır. root yalnız kayıt modunda anlamlıdır.
func realManifests(t *testing.T, root string) []string {
	m, _ := filepath.Glob("testdata/manifests/*/*/component.json")
	sort.Strings(m)
	if len(m) == 0 {
		t.Skip("örnek bildirim yok")
	}
	return m
}

// manifestRel: "testdata/manifests/<kimlik>/<sürüm>/component.json" → "<kimlik>/<sürüm>".
func manifestRel(p string) string {
	r, _ := filepath.Rel("testdata/manifests", filepath.Dir(p))
	return r
}

func TestRealManifestsMatchPython(t *testing.T) {
	root := goldRoot(t)
	for _, p := range realManifests(t, root) {
		data, _ := os.ReadFile(p)
		rel := manifestRel(p)
		compare(t, rel, root, data)
		// beklenen kimlik/sürüm eşleşmesi
		lines, _, code := Validate(data, "yok", "")
		py := runPy(t, root, data, "yok")
		if code != py.code || !reflect.DeepEqual(squash(lines), py.stdout) {
			t.Errorf("%s: id uyuşmazlığı farkı", rel)
		}
	}
}

// --- mutasyon: her yolda değeri bozup Python ile karşılaştır ---

type mut struct {
	path []any // string anahtar ya da int dizin
	del  bool
	val  any
}

func walk(v any, path []any, depth int, out *[][]any) {
	*out = append(*out, append([]any(nil), path...))
	if depth >= 6 {
		return
	}
	switch t := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			walk(t[k], append(path, k), depth+1, out)
		}
	case []any:
		for i, e := range t {
			if i >= 3 {
				break
			}
			walk(e, append(path, i), depth+1, out)
		}
	}
}

func apply(root any, m mut) any {
	var rec func(v any, p []any) any
	rec = func(v any, p []any) any {
		if len(p) == 0 {
			return m.val
		}
		switch t := v.(type) {
		case map[string]any:
			k := p[0].(string)
			if len(p) == 1 && m.del {
				delete(t, k)
				return t
			}
			t[k] = rec(t[k], p[1:])
			return t
		case []any:
			i := p[0].(int)
			if len(p) == 1 && m.del {
				return append(t[:i:i], t[i+1:]...)
			}
			t[i] = rec(t[i], p[1:])
			return t
		}
		return v
	}
	return rec(root, m.path)
}

func deepCopy(v any) any {
	b, _ := json.Marshal(v)
	var o any
	json.Unmarshal(b, &o)
	return o
}

var junk = []any{nil, true, false, 0, 1, -1, 1000, 1.5, "", "x", "UPPER", "a b", "yes-no", "destructive", "path", "bool", "enum", "list[string]", "ansible", "script",
	[]any{}, []any{"x"}, []any{"x", "x"}, []any{1}, map[string]any{}, map[string]any{"a": "b"}, strings.Repeat("a", 300)}

// mutSample: mutasyonların belirlenimli 1/n'i kaydedilir ve oynatılır (tamamı onbinlerce çalışma; testdata'yı şişirirdi).
const mutSample = 6

func TestMutationsMatchPython(t *testing.T) {
	root := goldRoot(t)
	all := realManifests(t, root)
	pick := map[string]bool{"linux-hardening/0.2.0": true, "linux-hardening/0.3.0": true}
	type job struct {
		label string
		data  []byte
	}
	var jobs []job
	for _, p := range all {
		rel := manifestRel(p)
		if !pick[rel] {
			continue
		}
		data, _ := os.ReadFile(p)
		var base any
		if err := json.Unmarshal(data, &base); err != nil {
			t.Fatal(err)
		}
		var paths [][]any
		walk(base, nil, 0, &paths)
		for _, path := range paths {
			if len(path) == 0 {
				continue
			}
			ms := []mut{{path: path, del: true}}
			for _, j := range junk {
				ms = append(ms, mut{path: path, val: j})
			}
			for mi, m := range ms {
				b, _ := json.Marshal(apply(deepCopy(base), m))
				if !sampled(kvKey("py", string(b)), mutSample) {
					continue
				}
				jobs = append(jobs, job{fmt.Sprintf("%s %v #%d", rel, path, mi), b})
			}
		}
	}
	t.Logf("%d mutasyon", len(jobs))
	var wg sync.WaitGroup
	ch := make(chan job)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range ch {
				compare(t, j.label, root, j.data)
			}
		}()
	}
	for _, j := range jobs {
		ch <- j
	}
	close(ch)
	wg.Wait()
}

func TestTrailingNewlineStricter(t *testing.T) {
	data, _ := os.ReadFile("testdata/manifests/linux-hardening/0.8.0/component.json")
	mod := bytes.Replace(data, []byte(`"id": "linux-hardening"`), []byte(`"id": "linux-hardening\n"`), 1)
	if bytes.Equal(mod, data) {
		t.Skip("id satırı biçimi farklı")
	}
	_, _, code := Validate(mod, "", "")
	if code == 0 {
		t.Fatal("sondaki satır sonu kabul edildi")
	}
}
