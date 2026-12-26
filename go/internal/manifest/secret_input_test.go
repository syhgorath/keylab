package manifest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSecretInputActionRules(t *testing.T) {
	check := func(action string) (info, errs string, code int) {
		f := filepath.Join(t.TempDir(), "component.json")
		os.WriteFile(f, []byte(`{"id":"demo","version":"0.1.0","sshpocket_api":1,"runner":"ansible","profiles":[{"id":"ubuntu-26.04","status":"supported"}],
		 "actions":{"dizi":`+action+`},"vars":[]}`), 0o600)
		i, e, c := ValidateFile(f, "demo", "0.1.0")
		return strings.Join(i, "\n"), strings.Join(e, "\n"), c
	}
	info, errs, code := check(`{"cmd":"scripts/dizi.sh","effects":["changes-config"],"requires_sudo":true,"confirm":"yes-no","secret_input":"knock_sequence"}`)
	if code != 0 || !strings.Contains(info, "action.dizi.secret_input=knock_sequence") {
		t.Fatalf("geçerli olmalı: %d %s\n%s", code, errs, info)
	}
	if info, _, code := check(`{"cmd":"ansible-playbook a.yml","effects":[]}`); code != 0 || strings.Contains(info, "secret_input") {
		t.Fatalf("bildirilmemişken satır yazılmamalı: %d %s", code, info)
	}
	for name, c := range map[string][2]string{
		"tanınmayan tür": {`{"cmd":"scripts/a.sh","effects":[],"requires_sudo":true,"secret_input":"parola"}`, "secret_input geçersiz"},
		"metin değil":    {`{"cmd":"scripts/a.sh","effects":[],"requires_sudo":true,"secret_input":true}`, "secret_input geçersiz"},
		"sudo'suz":       {`{"cmd":"scripts/a.sh","effects":[],"secret_input":"knock_sequence"}`, "requires_sudo: true olmalı"},
		"ansible komutu": {`{"cmd":"ansible-playbook a.yml","effects":[],"requires_sudo":true,"secret_input":"knock_sequence"}`, "scripts/<ad>.sh"},
		"terminal ile":   {`{"cmd":"scripts/a.sh","effects":[],"requires_sudo":true,"terminal":true,"secret_input":"knock_sequence"}`, "birlikte olamaz"},
		"yeni giriş ile": {`{"cmd":"scripts/a.sh","effects":[],"requires_sudo":true,"fresh_login":true,"secret_input":"knock_sequence"}`, "birlikte olamaz"},
		"etkileşimli":    {`{"cmd":"scripts/a.sh","effects":[],"requires_sudo":true,"interactive":true,"secret_input":"knock_sequence"}`, "birlikte olamaz"},
	} {
		if _, errs, code := check(c[0]); code == 0 || !strings.Contains(errs, c[1]) {
			t.Errorf("%s: %d %q", name, code, errs)
		}
	}
}
