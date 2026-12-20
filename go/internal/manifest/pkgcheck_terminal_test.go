package manifest

import (
	"path/filepath"
	"strings"
	"testing"
)

// terminal: true eylemi, paket runner'ı ansible olsa da scripts/<ad>.sh olmalı (manifest.go ile aynı kural).
func TestValidatePackageTerminalActionInAnsiblePackage(t *testing.T) {
	mk := func(cmd string) string {
		return `{"id":"abc","version":"1.0.0","sshpocket_api":1,"runner":"ansible","profiles":[{"id":"ubuntu-26.04","status":"supported"}],"actions":{"durum":{"cmd":"ansible-playbook playbooks/x.yml","effects":[]},"kayit":{"cmd":"` + cmd + `","effects":[],"terminal":true}}}`
	}
	base := func(man string, extra map[string]string) map[string]string {
		f := map[string]string{"abc-1.0.0/component.json": man, "abc-1.0.0/VERSION": "1.0.0\n", "abc-1.0.0/requirements.txt": "a==1 --hash=sha256:aa\n", "abc-1.0.0/playbooks/x.yml": "- hosts: all\n"}
		for k, v := range extra {
			f[k] = v
		}
		return f
	}
	run := func(name string, files map[string]string) (string, int) {
		arc := filepath.Join(t.TempDir(), "abc-1.0.0.tar.gz")
		makeArchive(t, arc, files, nil)
		lines, code := ValidatePackage(arc, false, true)
		_ = name
		return strings.Join(lines, "\n"), code
	}
	out, _ := run("geçerli", base(mk("scripts/kayit.sh --x"), map[string]string{"abc-1.0.0/scripts/kayit.sh": "#!/bin/bash\n"}))
	if strings.Contains(out, "ansible-playbook' ile başlamalı") || strings.Contains(out, "❌") {
		t.Errorf("terminal eylemi reddedildi:\n%s", out)
	}
	out, code := run("betik yok", base(mk("scripts/kayit.sh"), nil))
	if code == 0 || !strings.Contains(out, "betik yok: scripts/kayit.sh") {
		t.Errorf("eksik betik yakalanmadı (kod %d):\n%s", code, out)
	}
}
