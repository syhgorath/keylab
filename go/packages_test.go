package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestCmpVer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"0.13.0", "0.13.0", 0},
		{"0.9.0", "0.13.0", -1}, // sayısal: 9 < 13 (sözlük sırası 9 > 13 derdi)
		{"0.13.0", "0.9.0", 1},
		{"1.0", "1.0.0", 0}, // eksik parça 0 sayılır
		{"1.0.1", "1.0", 1},
		{"2.0.0", "10.0.0", -1},
		{"1.2.3", "1.2.4", -1},
		{"", "0", 0},
		{"abc", "0", 0}, // sayı olmayan parça 0 sayılır (çökmez)
	} {
		if got := cmpVer(c.a, c.b); got != c.want {
			t.Errorf("cmpVer(%q, %q) = %d, beklenen %d", c.a, c.b, got, c.want)
		}
	}
}

func TestReadLockKeepsOnlyRepoAndVersion(t *testing.T) {
	root := t.TempDir()
	a := &App{compDir: filepath.Join(root, "components")}
	lock := "# yorum\n[linux-hardening]\nrepo = https://example.invalid/h\nversion = 0.13.0\nsigner = SECRET-KEY\nsha256 = deadbeef\n\n" +
		"[../kaçış]\nrepo = kotu\nversion = 9.9.9\n\n[utility]\n# bu satır yorum\nversion=0.7.1\n"
	if err := os.WriteFile(filepath.Join(root, "components.lock"), []byte(lock), 0o644); err != nil {
		t.Fatal(err)
	}
	got := a.readLock()
	want := map[string]map[string]string{
		"linux-hardening": {"repo": "https://example.invalid/h", "version": "0.13.0"},
		"utility":         {"version": "0.7.1"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("readLock = %v, beklenen %v (imza anahtarı/özet gösterilmez, geçersiz ad atlanır)", got, want)
	}
	// dosya yoksa boş harita, çökme yok
	if m := (&App{compDir: filepath.Join(t.TempDir(), "components")}).readLock(); len(m) != 0 {
		t.Errorf("kilit yokken boş olmalı: %v", m)
	}
}

func TestPackageOverview(t *testing.T) {
	root := t.TempDir()
	comp, srvs := filepath.Join(root, "components"), filepath.Join(root, "servers")
	writePkg(t, comp, "demo", "0.9.0", `{"id":"demo","version":"0.9.0","name":"Demo","description":"eski","actions":{},"vars":[]}`)
	writePkg(t, comp, "demo", "0.13.0", `{"id":"demo","version":"0.13.0","name":"Demo","description":"yeni","actions":{},"vars":[]}`)
	os.WriteFile(filepath.Join(comp, "demo", "current"), []byte("0.13.0\n"), 0o644)
	os.MkdirAll(filepath.Join(comp, "demo", "0.13.0.files"), 0o755) // .files klasörü sürüm sayılmaz
	os.MkdirAll(filepath.Join(comp, "demo", ".gizli"), 0o755)
	os.WriteFile(filepath.Join(root, "components.lock"), []byte("[demo]\nrepo = https://example.invalid/demo\nversion = 0.9.0\n"), 0o644)
	os.MkdirAll(filepath.Join(srvs, "vm1"), 0o700)
	os.WriteFile(filepath.Join(srvs, "vm1", "server.env"), []byte("IP=127.0.0.1\nUSER=u\nPORT=1\n"), 0o600)
	os.WriteFile(filepath.Join(srvs, "vm1", "components.log"),
		[]byte("2026-12-01T10:00:00Z|demo|0.9.0|durum|ok\n2026-12-02T10:00:00Z|demo|0.13.0|apply|ok\nbozuk satır\n"), 0o600)
	a := &App{compDir: comp, serversDir: srvs, stateDir: filepath.Join(root, "state"), up: map[string]bool{}, conn: map[string]string{}}

	ov := a.packageOverview()
	if len(ov) != 1 {
		t.Fatalf("1 paket beklenirdi: %+v", ov)
	}
	o := ov[0]
	if o.ID != "demo" || o.Current != "0.13.0" || o.Name != "Demo" || o.Description != "yeni" {
		t.Errorf("kimlik/ad: %+v", o)
	}
	if !reflect.DeepEqual(o.Versions, []string{"0.13.0", "0.9.0"}) {
		t.Errorf("sürümler yeni → eski sıralı, .files ve gizli klasör olmadan: %v", o.Versions)
	}
	if o.Floor != "0.9.0" || o.Repo != "https://example.invalid/demo" {
		t.Errorf("kilit tabanı: %+v", o)
	}
	if len(o.Uses) != 1 || o.Uses[0].Server != "vm1" || o.Uses[0].Action != "apply" || o.Uses[0].Version != "0.13.0" {
		t.Errorf("sunucu başına EN SON kullanım beklenirdi: %+v", o.Uses)
	}
}

func TestReadActionsNewestFirstAndLimit(t *testing.T) {
	p := filepath.Join(t.TempDir(), "components.log")
	os.WriteFile(p, []byte(strings.Join([]string{"t1|a|1|x|ok", "bozuk", "t2|a|1|y|fail", "t3|b|2|z|ok"}, "\n")+"\n"), 0o600)
	got := readActions(p, 2)
	if len(got) != 2 || got[0].Time != "t3" || got[1].Time != "t2" {
		t.Errorf("en yeni önce, sınır 2: %+v", got)
	}
	if all := readActions(p, 100); len(all) != 3 { // bozuk satır atlanır
		t.Errorf("bozuk satır atlanmalı: %+v", all)
	}
	if readActions(filepath.Join(t.TempDir(), "yok"), 5) != nil {
		t.Error("dosya yoksa nil beklenirdi")
	}
}

func TestReVerRejectsPathLikeAndHiddenNames(t *testing.T) {
	for _, ok := range []string{"0.13.0", "1", "v1.2", "0.1.0-rc.1", "2026.11.0"} {
		if !reVer.MatchString(ok) {
			t.Errorf("geçerli sürüm reddedildi: %q", ok)
		}
	}
	for _, bad := range []string{"", ".", "..", ".gizli", "-x", "_x", "a/b", "a b", strings.Repeat("1", 33)} {
		if reVer.MatchString(bad) {
			t.Errorf("geçersiz sürüm kabul edildi: %q", bad)
		}
	}
}
