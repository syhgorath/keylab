package manifest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSettingCardFlowRules(t *testing.T) {
	check := func(flow, applyVia string) (info, errs string, code int) {
		dir := t.TempDir()
		f := filepath.Join(dir, "component.json")
		os.WriteFile(f, []byte(`{"id":"demo","version":"0.1.0","sshpocket_api":1,"runner":"ansible","profiles":[{"id":"ubuntu-26.04","status":"supported"}],
		 "actions":{"a":{"cmd":"ansible-playbook a.yml","effects":["changes-config"]},"u":{"cmd":"ansible-playbook u.yml","effects":["changes-config"]},
		            "n":{"cmd":"ansible-playbook n.yml","effects":["changes-config"],"fresh_login":true},"m":{"cmd":"ansible-playbook m.yml","effects":[],"fresh_login":true},
		            "r":{"cmd":"ansible-playbook r.yml","effects":[],"outputs":{"format":"keyvalue-line","keys":["x"]}}},
		 "vars":[{"name":"demo_x","type":"string","default":"","group":"G","description":"x"}],
		 "setting_cards":[{"id":"k","label":"K","flow":`+flow+`}],
		 "settings":[{"id":"s","card":"k","label":"S","var":"demo_x","description":"d","apply_via":`+applyVia+`,"state":{"action":"r","key":"x"}}]}`), 0o600)
		i, e, c := ValidateFile(f, "demo", "0.1.0")
		return strings.Join(i, "\n"), strings.Join(e, "\n"), c
	}
	info, errs, code := check(`["a","u","n"]`, `["u"]`)
	if code != 0 || !strings.Contains(info, "setting_card.k.flow=a,u,n") {
		t.Fatalf("geçerli akış: %d %s\n%s", code, errs, info)
	}
	for name, c := range map[string][3]string{
		"tek adım":              {`["u"]`, `["u"]`, "2-8 tanımlı eylem"},
		"yinelenen":             {`["u","u"]`, `["u"]`, "2-8 tanımlı eylem"},
		"tanımsız":              {`["u","yok"]`, `["u"]`, "2-8 tanımlı eylem"},
		"liste değil":           {`"u"`, `["u"]`, "2-8 tanımlı eylem"},
		"uygulama eylemi yok":   {`["a","r"]`, `["u"]`, "uygulama eylemini"},
		"onay uygulamadan önce": {`["n","u"]`, `["u"]`, "uygulama eyleminden sonra"},
		"iki yeni giriş":        {`["u","n","m"]`, `["u"]`, "en çok bir yeni giriş"},
	} {
		if _, errs, code := check(c[0], c[1]); code == 0 || !strings.Contains(errs, c[2]) {
			t.Errorf("%s: %d %q", name, code, errs)
		}
	}
}

// when_var: tanımlı bool değişken olmalı; uygulama eylemi koşullu olamaz.
func TestWhenVarRules(t *testing.T) {
	check := func(aWhen, uWhen string) (string, string, int) {
		f := filepath.Join(t.TempDir(), "component.json")
		os.WriteFile(f, []byte(`{"id":"demo","version":"0.1.0","sshpocket_api":1,"runner":"ansible","profiles":[{"id":"ubuntu-26.04","status":"supported"}],
		 "actions":{"a":{"cmd":"ansible-playbook a.yml","effects":["changes-config"]`+aWhen+`},"u":{"cmd":"ansible-playbook u.yml","effects":["changes-config"]`+uWhen+`},
		            "r":{"cmd":"ansible-playbook r.yml","effects":[],"outputs":{"format":"keyvalue-line","keys":["x"]}}},
		 "vars":[{"name":"demo_x","type":"bool","default":false,"group":"G","description":"x"},{"name":"demo_s","type":"string","default":"","group":"G","description":"x"}],
		 "setting_cards":[{"id":"k","label":"K","flow":["a","u"]}],
		 "settings":[{"id":"s","card":"k","label":"S","var":"demo_x","description":"d","apply_via":["u"],"state":{"action":"r","key":"x"}}]}`), 0o600)
		i, e, c := ValidateFile(f, "demo", "0.1.0")
		return strings.Join(i, "\n"), strings.Join(e, "\n"), c
	}
	info, errs, code := check(`,"when_var":"demo_x"`, "")
	if code != 0 || !strings.Contains(info, "action.a.when_var=demo_x") || strings.Contains(info, "action.u.when_var") {
		t.Fatalf("geçerli koşul: %d %s", code, errs)
	}
	for name, c := range map[string][3]string{
		"tanımsız":        {`,"when_var":"demo_yok"`, "", "tanımlı bir değişken"},
		"bool değil":      {`,"when_var":"demo_s"`, "", "tür bool olmalı"},
		"metin değil":     {`,"when_var":true`, "", "tanımlı bir değişken"},
		"uygulama eylemi": {"", `,"when_var":"demo_x"`, "koşullu (when_var) olamaz"},
	} {
		if _, errs, code := check(c[0], c[1]); code == 0 || !strings.Contains(errs, c[2]) {
			t.Errorf("%s: %d %q", name, code, errs)
		}
	}
}

// settings[].flow: ayarın kendi akışı; kurallar kart akışıyla aynıdır ama uygulama eylemi O ayarın olmalıdır.
func TestSettingOwnFlowRules(t *testing.T) {
	check := func(flow string) (string, string, int) {
		f := filepath.Join(t.TempDir(), "component.json")
		os.WriteFile(f, []byte(`{"id":"demo","version":"0.1.0","sshpocket_api":1,"runner":"ansible","profiles":[{"id":"ubuntu-26.04","status":"supported"}],
		 "actions":{"a":{"cmd":"ansible-playbook a.yml","effects":["changes-config"]},"u":{"cmd":"ansible-playbook u.yml","effects":["changes-config"]},
		            "b":{"cmd":"ansible-playbook b.yml","effects":["changes-config"]},"n":{"cmd":"ansible-playbook n.yml","effects":["changes-config"],"fresh_login":true},
		            "r":{"cmd":"ansible-playbook r.yml","effects":[],"outputs":{"format":"keyvalue-line","keys":["x"]}}},
		 "vars":[{"name":"demo_x","type":"string","default":"","group":"G","description":"x"},{"name":"demo_y","type":"string","default":"","group":"G","description":"x"}],
		 "setting_cards":[{"id":"k","label":"K","flow":["a","u","n"]}],
		 "settings":[{"id":"s","card":"k","label":"S","var":"demo_x","description":"d","apply_via":["u"],"state":{"action":"r","key":"x"},"flow":`+flow+`},
		             {"id":"d","card":"k","label":"D","var":"demo_y","description":"d","apply_via":["b"],"state":{"action":"r","key":"x"}}]}`), 0o600)
		i, e, c := ValidateFile(f, "demo", "0.1.0")
		return strings.Join(i, "\n"), strings.Join(e, "\n"), c
	}
	info, errs, code := check(`["u","n"]`)
	if code != 0 || !strings.Contains(info, "setting.s.flow=u,n") || !strings.Contains(info, "setting_card.k.flow=a,u,n") {
		t.Fatalf("geçerli akış: %d %s\n%s", code, errs, info)
	}
	for flow, want := range map[string]string{
		`["u"]`:       "settings[0].flow 2-8 tanımlı eylem",
		`["u","yok"]`: "settings[0].flow 2-8 tanımlı eylem",
		`["a","b"]`:   "settings (s).flow bir uygulama eylemini", // b kartın başka ayarının eylemi
		`["n","u"]`:   "settings (s).flow: yeni giriş isteyen adım (n)",
	} {
		if _, errs, code := check(flow); code == 0 || !strings.Contains(errs, want) {
			t.Errorf("%s: %d %q", flow, code, errs)
		}
	}
}

// setting_cards[].catalog: kart başka paketin kurulum listesinde de görünür; yalnız true/false. icon: kısa metin (tek emoji).
func TestSettingCardCatalog(t *testing.T) {
	for val, ok := range map[string]bool{`"catalog":true`: true, `"catalog":false`: true, `"catalog":"evet"`: false, `"catalog":1`: false, `"icon":"🔑"`: true, `"icon":"🗄️"`: true, `"icon":""`: false, `"icon":"abcde"`: false} {
		f := filepath.Join(t.TempDir(), "component.json")
		os.WriteFile(f, []byte(`{"id":"demo","version":"0.1.0","sshpocket_api":1,"runner":"ansible","profiles":[{"id":"ubuntu-26.04","status":"supported"}],
		 "actions":{"u":{"cmd":"ansible-playbook u.yml","effects":["changes-config"]},"r":{"cmd":"ansible-playbook r.yml","effects":[],"outputs":{"format":"keyvalue-line","keys":["x"]}}},
		 "vars":[{"name":"demo_x","type":"string","default":"","group":"G","description":"x"}],
		 "setting_cards":[{"id":"k","label":"K",`+val+`}],
		 "settings":[{"id":"s","card":"k","label":"S","var":"demo_x","description":"d","apply_via":["u"],"state":{"action":"r","key":"x"}}]}`), 0o600)
		_, errs, code := ValidateFile(f, "demo", "0.1.0")
		if (code == 0) != ok || !ok && !strings.Contains(strings.Join(errs, "\n"), map[bool]string{true: "icon geçersiz metin", false: "catalog true ya da false olmalı"}[strings.HasPrefix(val, `"icon`)]) {
			t.Errorf("%s: %d %v", val, code, errs)
		}
	}
}
