//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"keylab/internal/runner"
	"keylab/internal/trust"
)

// `run -chain -setting <ayar>` ayarı yürütücüye taşır: eylemin ayarı olmayan ad kapıda durur, doğru ad bu kapıdan geçer (sonraki eksikte durur).
func TestRunPassesSettingToChain(t *testing.T) {
	root := t.TempDir()
	comps := filepath.Join(root, "components")
	writePkg(t, comps, "demo", "0.1.0", `{"id":"demo","version":"0.1.0","sshpocket_api":1,"runner":"ansible","profiles":[{"id":"ubuntu-26.04","status":"supported"}],
	 "actions":{"a":{"cmd":"ansible-playbook a.yml","effects":["changes-config"]},"u":{"cmd":"ansible-playbook u.yml","effects":["changes-config"]},
	            "r":{"cmd":"ansible-playbook r.yml","effects":[],"outputs":{"format":"keyvalue-line","keys":["x"]}}},
	 "vars":[{"name":"demo_x","type":"string","default":"","group":"G","description":"x"}],
	 "setting_cards":[{"id":"k","label":"K","flow":["a","u"]}],
	 "settings":[{"id":"s","card":"k","label":"S","var":"demo_x","description":"d","apply_via":["u"],"state":{"action":"r","key":"x"}}]}`)
	files, err := trust.DigestTree(filepath.Join(comps, "demo", "0.1.0"))
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(comps, "demo", "0.1.0.files"), []byte(strings.Join(files, "\n")+"\n"), 0o644)
	os.WriteFile(filepath.Join(root, "components.lock"), []byte("[demo]\nrepo = o/demo\nversion = 0.1.0\nsha256 = "+strings.Repeat("a", 64)+
		"\nsigners = sshpocket-component namespaces=\"sshpocket-component\" ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA\n"), 0o644)
	srv := filepath.Join(root, "servers")
	os.MkdirAll(filepath.Join(srv, "srv"), 0o700)
	for setting, want := range map[string]string{"yok": "'yok' bu eylemle (u) uygulanan bir ayar değil", "s": "Sunucu bilgisi eksik/geçersiz"} {
		code, _, _, errOut := sub(t, "run", "-chain", "-setting", setting, "-servers", srv, "-components", comps, "-state", t.TempDir(), "demo", "u", "srv")
		if code != runner.Refused || !strings.Contains(errOut, want) {
			t.Errorf("%s: %d %q", setting, code, errOut)
		}
	}
}
