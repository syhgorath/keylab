package manifest

import (
	"strings"
	"testing"
)

// Kaldırılan `sections` alanı artık denetlenmez ve çıktı üretmez; bildirimde bulunan eski paket bozulmaz (bilinmeyen üst düzey alan yok sayılır).
func TestRemovedSectionsFieldIsIgnored(t *testing.T) {
	base := `{
 "id":"demo","version":"0.1.0","sshpocket_api":1,"runner":"ansible","inventory_group":"demo",
 "name":"Demo","description":"d",
 "profiles":[{"id":"ubuntu-26.04","status":"supported"}],
 "requires":{"control":{"python":">=3.12","packages":["ansible-core"]},"target":{"python":">=3.9"}},
 "actions":{"apply":{"cmd":"ansible-playbook playbooks/apply.yml","effects":["changes-config"],"requires_sudo":true,"confirm":"yes-no","warnings":["w"]}},
 "vars":[{"name":"demo_ntp","type":"string","default":"","group":"NTP","description":"x"}]%s}`
	with := strings.Replace(base, "%s", `,"sections":[{"id":"ntp","title":"NTP","summary":"Saati senkron tutar."}, 5, "bozuk"]`, 1)
	without := strings.Replace(base, "%s", "", 1)
	l1, errs, code := Validate([]byte(with), "demo", "0.1.0")
	if code != 0 {
		t.Fatalf("eski sections alanı geçerli bir paketi bozmamalı: %v", errs)
	}
	l2, _, _ := Validate([]byte(without), "demo", "0.1.0")
	if strings.Join(l1, "\n") != strings.Join(l2, "\n") {
		t.Errorf("sections alanı çıktıyı değiştirmemeli:\n--- ile ---\n%s\n--- olmadan ---\n%s", strings.Join(l1, "\n"), strings.Join(l2, "\n"))
	}
	if strings.Contains(strings.Join(l1, "\n"), "section.") {
		t.Errorf("section.* satırı üretilmemeli: %v", l1)
	}
}
