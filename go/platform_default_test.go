package main

import (
	"os"
	"path/filepath"
	"testing"

	"keylab/internal/manifest"
)

const platPkg = `{"id":"demo","version":"0.2.0","sshpocket_api":1,"name":"Demo","description":"d","runner":"ansible","profiles":[{"id":"ubuntu-26.04","status":"supported"}],"platform_var":"demo_platform",
 "platform_choices":[{"id":"generic","label":"Ubuntu / Debian","defaults":{}},{"id":"proxmox-host","label":"Proxmox VE hostu","defaults":{}}],
 "actions":{
  "genel":{"cmd":"x","effects":[]},
  "kur":{"cmd":"x","effects":[],"platforms":["generic"]},
  "pve":{"cmd":"x","effects":[],"platforms":["proxmox-host"]},
  "onizle":{"cmd":"x","effects":[],"platforms":["generic"],"requires_sudo":true},
  "uygula":{"cmd":"x","effects":["changes-config"],"platforms":["generic"],"requires":["onizle"],"confirm":"yes-no"}
 },
 "vars":[{"name":"demo_platform","type":"string","default":"generic","group":"g","description":"p"}]}`

func TestPlatformDefaultInUI(t *testing.T) {
	for name, tc := range map[string]struct {
		vars, os, pkgFrom, pkgTo string
		kur, pve, review         bool
		def                      string
		sameAsRunner             bool
	}{
		"yazılmamış: varsayılan":        {kur: true, review: true, def: "Ubuntu / Debian", sameAsRunner: true},
		"boş yazılmış: varsayılan":      {vars: "demo_platform=\n", kur: true, review: true, def: "Ubuntu / Debian", sameAsRunner: true},
		"generic yazılmış":              {vars: "demo_platform=generic\n", kur: true, review: true, sameAsRunner: true},
		"proxmox yazılmış":              {vars: "demo_platform=proxmox-host\n", pve: true, sameAsRunner: true},
		"Proxmox görünen, yazılmamış":   {os: "proxmox"},
		"Proxmox görünen, elle generic": {vars: "demo_platform=generic\n", os: "proxmox", kur: true, review: true, sameAsRunner: true},
	} {
		t.Run(name, func(t *testing.T) {
			a := batchApp(t)
			writePkg(t, a.compDir, "demo", "0.2.0", platPkg)
			vf := filepath.Join(a.serversDir, "s1", "demo.vars")
			if tc.vars != "" {
				if err := os.WriteFile(vf, []byte(tc.vars), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			s, ok := a.findServerQuiet("s1")
			if !ok {
				t.Fatal("sunucu yok")
			}
			if tc.os != "" {
				s.OS = tc.os
			}
			var info PackageInfo
			for _, p := range a.packageInfosFor(s, "") {
				if p.ID == "demo" {
					info = p
				}
			}
			got := map[string]ActionInfo{}
			for _, x := range info.Actions {
				got[x.ID] = x
			}
			if len(got) != 5 {
				t.Fatalf("eylemler: %v", got)
			}
			if !got["genel"].Applicable || got["kur"].Applicable != tc.kur || got["pve"].Applicable != tc.pve || got["uygula"].Review != tc.review {
				t.Errorf("genel=%v kur=%v pve=%v review=%v", got["genel"].Applicable, got["kur"].Applicable, got["pve"].Applicable, got["uygula"].Review)
			}
			if info.PlatformDefault != tc.def {
				t.Errorf("varsayılan adı %q, beklenen %q", info.PlatformDefault, tc.def)
			}
			if !tc.sameAsRunner {
				return
			}
			// arayüz ile yürütücü aynı kararı vermeli
			mf := filepath.Join(a.compDir, "demo", "0.2.0", "component.json")
			lines, errs, code := manifest.ValidateFile(mf, "demo", "0.2.0")
			if code != 0 {
				t.Fatalf("paket geçersiz: %v", errs)
			}
			plat, _, _ := manifest.Platform(mf, vf)
			for id, x := range got {
				if want := manifest.ActionOnPlatform(lines, id, plat); x.Applicable != want {
					t.Errorf("%s: arayüz=%v yürütücü=%v (platform %q)", id, x.Applicable, want, plat)
				}
			}
		})
	}
}
