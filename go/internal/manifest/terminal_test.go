package manifest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTerminalActionRules(t *testing.T) {
	check := func(action string) (info, errs string, code int) {
		dir := t.TempDir()
		f := filepath.Join(dir, "component.json")
		os.WriteFile(f, []byte(`{"id":"demo","version":"0.1.0","sshpocket_api":1,"runner":"ansible","profiles":[{"id":"ubuntu-26.04","status":"supported"}],
		 "actions":{"kayit":`+action+`},"vars":[]}`), 0o600)
		i, e, c := ValidateFile(f, "demo", "0.1.0")
		return strings.Join(i, "\n"), strings.Join(e, "\n"), c
	}
	info, errs, code := check(`{"cmd":"scripts/kayit.sh a","effects":["changes-config"],"confirm":"yes-no","terminal":true}`)
	if code != 0 || !strings.Contains(info, "action.kayit.terminal=yes") {
		t.Fatalf("geçerli olmalı: %d %s", code, errs)
	}
	info, errs, code = check(`{"cmd":"ansible-playbook playbooks/a.yml","effects":[],"terminal":false}`)
	if code != 0 || strings.Contains(info, "terminal=") {
		t.Fatalf("terminal olmayan eylem değişmemeli: %d %s %s", code, errs, info)
	}
	for name, c := range map[string][2]string{
		"ansible komutu":    {`{"cmd":"ansible-playbook playbooks/a.yml","effects":[],"terminal":true}`, "scripts/<ad>.sh"},
		"klasör dışı betik": {`{"cmd":"scripts/../a.sh","effects":[],"terminal":true}`, "scripts/<ad>.sh"},
		"tuhaf argüman":     {`{"cmd":"scripts/a.sh *","effects":[],"terminal":true}`, "düz sözcük"},
		"sudo":              {`{"cmd":"scripts/a.sh","effects":[],"terminal":true,"requires_sudo":true}`, "requires_sudo true olamaz"},
		"sonuç anahtarı":    {`{"cmd":"scripts/a.sh","effects":[],"terminal":true,"outputs":{"format":"keyvalue-line","keys":["ok"]}}`, "outputs olamaz"},
		"bool değil":        {`{"cmd":"scripts/a.sh","effects":[],"terminal":"evet"}`, "terminal bool olmalı"},
	} {
		if _, errs, code := check(c[0]); code == 0 || !strings.Contains(errs, c[1]) {
			t.Errorf("%s: %d %q", name, code, errs)
		}
	}
}

func TestFreshLoginActionRules(t *testing.T) {
	check := func(action string) (info, errs string, code int) {
		dir := t.TempDir()
		f := filepath.Join(dir, "component.json")
		os.WriteFile(f, []byte(`{"id":"demo","version":"0.1.0","sshpocket_api":1,"runner":"ansible","profiles":[{"id":"ubuntu-26.04","status":"supported"}],
		 "actions":{"onayla":`+action+`},"vars":[]}`), 0o600)
		i, e, c := ValidateFile(f, "demo", "0.1.0")
		return strings.Join(i, "\n"), strings.Join(e, "\n"), c
	}
	info, errs, code := check(`{"cmd":"ansible-playbook a.yml","effects":["changes-config"],"confirm":"yes-no","fresh_login":true}`)
	if code != 0 || !strings.Contains(info, "action.onayla.fresh_login=yes") {
		t.Fatalf("geçerli olmalı: %d %s", code, errs)
	}
	if info, _, code := check(`{"cmd":"ansible-playbook a.yml","effects":[],"fresh_login":false}`); code != 0 || strings.Contains(info, "fresh_login=") {
		t.Fatalf("kapalıyken satır yazılmamalı: %d %s", code, info)
	}
	for name, c := range map[string][2]string{
		"terminal ile": {`{"cmd":"scripts/a.sh","effects":[],"terminal":true,"fresh_login":true}`, "birlikte olamaz"},
		"bool değil":   {`{"cmd":"ansible-playbook a.yml","effects":[],"fresh_login":"evet"}`, "fresh_login bool olmalı"},
	} {
		if _, errs, code := check(c[0]); code == 0 || !strings.Contains(errs, c[1]) {
			t.Errorf("%s: %d %q", name, code, errs)
		}
	}
}
