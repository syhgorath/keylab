package manifest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const secretPkg = `{"id":"demo","version":"0.1.0","sshpocket_api":1,"runner":"ansible","inventory_group":"demo","name":"Demo","description":"d",
 "profiles":[{"id":"ubuntu-26.04","status":"supported"}],
 "requires":{"control":{"python":">=3.12","packages":["ansible-core"]},"target":{"python":">=3.9"}},
 "actions":{"apply":{"cmd":"ansible-playbook playbooks/a.yml","effects":["changes-config"],"confirm":"yes-no","warnings":["w"]}},
 "vars":[{"name":"demo_x","type":"string","default":"","group":"G","description":"x"}],
 "setting_cards":[{"id":"db","label":"DB","secret":SECRET}],
 "settings":[{"id":"x","card":"db","label":"X","var":"demo_x","description":"d","apply_via":["apply"]}]}`

func TestCardSecretDeclaration(t *testing.T) {
	check := func(secret string) ([]string, []string) {
		p := filepath.Join(t.TempDir(), "component.json")
		os.WriteFile(p, []byte(strings.Replace(secretPkg, "SECRET", secret, 1)), 0o600)
		info, errs, code := ValidateFile(p, "demo", "0.1.0")
		if (code == 0) != (len(errs) == 0) {
			t.Fatalf("%s: kod %d %v", secret, code, errs)
		}
		return info, errs
	}
	info, errs := check(`{"label":"Parola","root_file":"/etc/demo/kok","file":"db/.env","key":"DB_PASSWORD"}`)
	for k, want := range map[string]string{"secret": "Parola", "secret_file": "db/.env", "secret_root": "/etc/demo/kok", "secret_key": "DB_PASSWORD"} {
		if got := InfoGet(info, "setting_card.db."+k); len(errs) > 0 || got != want {
			t.Errorf("%s=%q %v", k, got, errs)
		}
	}
	if _, errs := check(`{"label":"Parola","file":"/var/lib/demo/parola"}`); len(errs) > 0 {
		t.Errorf("mutlak yol: %v", errs)
	}
	for name, secret := range map[string]string{
		"etiket yok":        `{"file":"/a/b"}`,
		"dosya yok":         `{"label":"P"}`,
		"köksüz göreli yol": `{"label":"P","file":"db/.env"}`,
		"kökle mutlak yol":  `{"label":"P","root_file":"/etc/k","file":"/etc/shadow"}`,
		"göreli kök":        `{"label":"P","root_file":"etc/k","file":"db/.env"}`,
		"üst klasör":        `{"label":"P","file":"/a/../etc/shadow"}`,
		"göreli üst klasör": `{"label":"P","root_file":"/etc/k","file":"../shadow"}`,
		"çift eğik çizgi":   `{"label":"P","file":"/a//b"}`,
		"sonda eğik çizgi":  `{"label":"P","file":"/a/b/"}`,
		"tek tırnak":        `{"label":"P","file":"/a/b'c"}`,
		"boşluk":            `{"label":"P","file":"/a/b c"}`,
		"kabuk karakteri":   `{"label":"P","file":"/a/$(id)"}`,
		"kökte kabuk":       `{"label":"P","root_file":"/etc/k;id","file":"b"}`,
		"kötü anahtar":      `{"label":"P","file":"/a/b","key":"A.*"}`,
		"boş anahtar":       `{"label":"P","file":"/a/b","key":""}`,
		"boş kök":           `{"label":"P","file":"/a/b","root_file":""}`,
		"bilinmeyen alan":   `{"label":"P","file":"/a/b","komut":"id"}`,
		"nesne değil":       `"/a/b"`,
	} {
		info, errs := check(secret)
		if len(errs) == 0 || InfoGet(info, "setting_card.db.secret") != "" {
			t.Errorf("%s reddedilmeli: %v", name, errs)
		}
	}
}
