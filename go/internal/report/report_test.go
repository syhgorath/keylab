package report

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Sabit bildirimler (linux-hardening 0.2.0, 0.3.0, 0.8.0) manifest paketinin testdata klasöründedir.
const fixtures = "../manifest/testdata/manifests/linux-hardening/"

// install: bildirimleri geçici components klasörüne koyar; current etkin sürümdür.
func install(t *testing.T, versions map[string]string, current string) string {
	t.Helper()
	comps := t.TempDir()
	for v, src := range versions {
		b, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		d := filepath.Join(comps, "linux-hardening", v)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(d, "component.json"), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(comps, "linux-hardening", "current"), []byte(current+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return comps
}

func run(t *testing.T, comps string, max int, old string) (int, string, string) {
	t.Helper()
	var so, se bytes.Buffer
	c := Pkg(&so, &se, Options{ComponentsDir: comps, ServersDir: t.TempDir(), Max: max}, "linux-hardening", old)
	return c, so.String(), se.String()
}

func TestPkgListsNewVariablesAndCaps(t *testing.T) {
	comps := install(t, map[string]string{"0.2.0": fixtures + "0.2.0/component.json", "0.3.0": fixtures + "0.3.0/component.json"}, "0.3.0")
	c, out, errs := run(t, comps, 0, "")
	if c != 0 || errs != "" {
		t.Fatalf("kod=%d err=%q", c, errs)
	}
	for _, want := range []string{
		"📋 linux-hardening 0.2.0 → 0.3.0: ne değişti?",
		"yeni değişken: hardening_time_report (bool, varsayılan true)",
		"yeni değişken: hardening_ufw_extra_allow (list[string], varsayılan [])",
		"… ve 11 tane daha", // 12 satır sınırı
		"(Bu rapor yalnızca okur; hiçbir şey değiştirilmedi.)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("çıktıda yok: %q\n%s", want, out)
		}
	}
	if strings.Contains(out, "Değişken ve kural farkı yok.") {
		t.Errorf("fark varken 'fark yok' yazıldı:\n%s", out)
	}
	// sınırı büyütünce hepsi görünür
	_, big, _ := run(t, comps, 100, "")
	if strings.Contains(big, "tane daha") {
		t.Errorf("Max=100 iken kesildi:\n%s", big)
	}
	if n := strings.Count(big, "yeni değişken:"); n != 23 {
		t.Errorf("yeni değişken sayısı = %d, beklenen 23", n)
	}
}

func TestPkgSameManifestHasNoDiff(t *testing.T) {
	// aynı içerik, yalnız sürüm numarası farklı: değişken/kural farkı olmamalı
	b, err := os.ReadFile(fixtures + "0.3.0/component.json")
	if err != nil {
		t.Fatal(err)
	}
	next := filepath.Join(t.TempDir(), "component.json")
	if err := os.WriteFile(next, bytes.Replace(b, []byte(`"version": "0.3.0"`), []byte(`"version": "0.3.1"`), 1), 0o644); err != nil {
		t.Fatal(err)
	}
	comps := install(t, map[string]string{"0.3.0": fixtures + "0.3.0/component.json", "0.3.1": next}, "0.3.1")
	c, out, _ := run(t, comps, 0, "")
	if c != 0 || !strings.Contains(out, "Değişken ve kural farkı yok.") {
		t.Errorf("kod=%d çıktı:\n%s", c, out)
	}
}

func TestPrevVersion(t *testing.T) {
	comps := install(t, map[string]string{"0.2.0": fixtures + "0.2.0/component.json", "0.3.0": fixtures + "0.3.0/component.json", "0.8.0": fixtures + "0.8.0/component.json"}, "0.8.0")
	if got := PrevVersion(Options{ComponentsDir: comps}, "linux-hardening"); got != "0.3.0" {
		t.Errorf("PrevVersion = %q, beklenen 0.3.0", got)
	}
	if got := PrevVersion(Options{ComponentsDir: comps}, "yok"); got != "" {
		t.Errorf("olmayan paket: %q", got)
	}
}
