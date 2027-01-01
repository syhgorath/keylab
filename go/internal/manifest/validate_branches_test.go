package manifest

import (
	"encoding/json"
	"strings"
	"testing"
)

// Üçüncü taraf paket bildiriminin doğrulayıcısı (Validate): kabul/ret dalları. Eski motorla karşılaştırmalı testler yalnız
// gerçek paketleri ve rastgele bozmaları kapsar; burada her kural için bilinçli bir ret ve (varsa) çıktı satırı sınanır.

const vbBase = `{
 "id":"demo","version":"0.1.0","sshpocket_api":1,"runner":"ansible","inventory_group":"demo","name":"Demo","description":"d",
 "profiles":[{"id":"ubuntu-26.04","status":"supported"}],
 "requires":{"control":{"python":">=3.12","packages":["ansible-core"]},"target":{"python":">=3.9"}},
 "actions":{
  "preview":{"cmd":"ansible-playbook playbooks/preview.yml","effects":[],"requires_sudo":false,"confirm":"none"},
  "apply":{"cmd":"ansible-playbook playbooks/apply.yml","effects":["changes-config"],"requires_sudo":true,"requires":["preview"],"confirm":"yes-no","warnings":["w"]}
 },
 "vars":[
  {"name":"demo_flag","type":"bool","default":false,"description":"x"},
  {"name":"demo_n","type":"int","min":1,"max":5,"default":2,"description":"x"},
  {"name":"demo_mode","type":"enum","values":["a","b"],"default":"a","description":"x"},
  {"name":"demo_s","type":"string","default":"","description":"x"},
  {"name":"demo_p","type":"path","default":"","description":"x"},
  {"name":"demo_risky","type":"bool","default":true,"warn_if":false,"description":"x"}
 ]}`

type mm = map[string]any

// vb: tabanı bozup Validate'ten geçirir.
func vb(t *testing.T, mut func(m mm)) (lines, errs []string, code int) {
	t.Helper()
	var m mm
	if err := json.Unmarshal([]byte(vbBase), &m); err != nil {
		t.Fatal(err)
	}
	if mut != nil {
		mut(m)
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return Validate(b, "demo", "0.1.0")
}

func vbAct(m mm, name string) mm { return m["actions"].(mm)[name].(mm) }

func vbAddVar(m mm, v mm) { m["vars"] = append(m["vars"].([]any), v) }

func TestValidateBaseIsAccepted(t *testing.T) {
	_, errs, code := vb(t, nil)
	if code != 0 {
		t.Fatalf("taban bildirim geçerli olmalı: %v", errs)
	}
}

// ok: bildirim kabul edilmeli ve çıktı satırlarını içermeli; bad: reddedilmeli ve hata iletisi parçasını içermeli.
type vbCase struct {
	name string
	mut  func(m mm)
	want []string // ok için: çıktıda geçmesi gereken satırlar; bad için: hata iletisi parçası (ilki)
}

func runVB(t *testing.T, ok bool, cases []vbCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			lines, errs, code := vb(t, c.mut)
			out, e := strings.Join(lines, "\n"), strings.Join(errs, "\n")
			if ok {
				if code != 0 {
					t.Fatalf("kabul edilmeliydi: %s", e)
				}
				for _, w := range c.want {
					if !strings.Contains(out, w) {
						t.Errorf("çıktıda %q yok:\n%s", w, out)
					}
				}
				return
			}
			if code == 0 {
				t.Fatalf("reddedilmeliydi; çıktı:\n%s", out)
			}
			if !strings.Contains(e, c.want[0]) {
				t.Errorf("hata iletisinde %q yok:\n%s", c.want[0], e)
			}
		})
	}
}

// --- action.set ---

func TestValidateActionSet(t *testing.T) {
	set := func(s mm) func(m mm) { return func(m mm) { vbAct(m, "apply")["set"] = s } }
	runVB(t, true, []vbCase{
		{"geçerli: bool, int, enum, string, path", set(mm{"demo_flag": true, "demo_n": 3, "demo_mode": "b", "demo_s": "x", "demo_p": "/srv/x"}),
			[]string{"action.apply.set=demo_flag=", "action.apply.set=demo_n=3", "action.apply.set=demo_mode=b", "action.apply.set=demo_s=x", "action.apply.set=demo_p=/srv/x"}},
		{"int sınırda (min ve max)", set(mm{"demo_n": 5}), []string{"action.apply.set=demo_n=5"}},
		{"int alt sınırda", set(mm{"demo_n": 1}), []string{"action.apply.set=demo_n=1"}},
	})
	runVB(t, false, []vbCase{
		{"boş nesne", set(mm{}), []string{"set boş olmayan"}},
		{"nesne değil", func(m mm) { vbAct(m, "apply")["set"] = "x" }, []string{"set boş olmayan"}},
		{"9 anahtar", set(mm{"a1": 1, "a2": 1, "a3": 1, "a4": 1, "a5": 1, "a6": 1, "a7": 1, "a8": 1, "a9": 1}), []string{"set boş olmayan"}},
		{"bilinmeyen değişken", set(mm{"yok_boyle": true}), []string{"set bilinmeyen değişken: yok_boyle"}},
		{"outputs.dir_var ezilemez", func(m mm) {
			a := vbAct(m, "apply")
			a["outputs"] = mm{"dir_var": "demo_p", "summary": "<dir>/summary.json"}
			a["set"] = mm{"demo_p": "/x"}
		}, []string{"ezemez"}},
		{"int üst sınırın üstü", set(mm{"demo_n": 6}), []string{"geçersiz değer/tür"}},
		{"int alt sınırın altı", set(mm{"demo_n": 0}), []string{"geçersiz değer/tür"}},
		{"int yerine metin", set(mm{"demo_n": "3"}), []string{"geçersiz değer/tür"}},
		{"enum değerlerinde yok", set(mm{"demo_mode": "c"}), []string{"geçersiz değer/tür"}},
		{"enum yerine sayı", set(mm{"demo_mode": 1}), []string{"geçersiz değer/tür"}},
		{"bool yerine metin", set(mm{"demo_flag": "true"}), []string{"geçersiz değer/tür"}},
		{"string yerine liste", set(mm{"demo_s": []any{"a"}}), []string{"geçersiz değer/tür"}},
	})
}

// --- requires_vars, onboarding_vars, platform_var ---

func TestValidateRequiresAndOnboardingVars(t *testing.T) {
	ask := func(v any, confirm string, req []any) func(m mm) {
		return func(m mm) {
			a := vbAct(m, "apply")
			a["ask_after_preview"], a["confirm"], a["requires"] = v, confirm, req
		}
	}
	app := func(v any, confirm, effect string) func(m mm) {
		return func(m mm) {
			a := vbAct(m, "apply")
			a["confirm_in_app"], a["confirm"], a["effects"] = v, confirm, []any{effect}
		}
	}
	rk := func(v any) func(m mm) { return func(m mm) { vbAct(m, "apply")["risk_vars"] = v } }
	rv := func(v any) func(m mm) { return func(m mm) { vbAct(m, "apply")["requires_vars"] = v } }
	ob := func(v any) func(m mm) { return func(m mm) { m["onboarding_vars"] = v } }
	runVB(t, true, []vbCase{
		{"ask_after_preview", ask(true, "yes-no", []any{"preview"}), []string{"action.apply.ask_after_preview=yes"}},
		{"confirm_in_app", app(true, "yes-no", "changes-config"), []string{"action.apply.confirm_in_app=yes"}},
		{"risk_vars geçerli", rk([]any{"demo_s", "demo_n"}), []string{"action.apply.risk_vars=demo_s,demo_n"}},
		{"risk_vars boş liste de bildirilir", rk([]any{}), []string{"action.apply.risk_vars="}},
		{"requires_vars geçerli", rv([]any{"demo_s", "demo_n"}), []string{"action.apply.requires_vars=demo_s,demo_n"}},
		{"onboarding_vars geçerli", ob([]any{"demo_s", "demo_mode"}), []string{"onboarding_var=demo_s", "onboarding_var=demo_mode"}},
		{"platform_var enum", func(m mm) { m["platform_var"] = "demo_mode" }, []string{"platform_var=demo_mode"}},
		{"platform_var string", func(m mm) { m["platform_var"] = "demo_s" }, []string{"platform_var=demo_s"}},
	})
	runVB(t, false, []vbCase{
		{"confirm_in_app metin", app("evet", "yes-no", "changes-config"), []string{"confirm_in_app true ya da false olmalı"}},
		{"confirm_in_app sunucu adıyla", app(true, "type-server-name", "changes-config"), []string{"confirm_in_app için confirm: yes-no gerekir"}},
		{"confirm_in_app onaysız", app(true, "none", "changes-config"), []string{"confirm_in_app için confirm: yes-no gerekir"}},
		{"confirm_in_app yıkıcı eylemde", app(true, "yes-no", "destructive"), []string{"confirm_in_app"}},
		{"ask_after_preview metin", ask("evet", "yes-no", []any{"preview"}), []string{"ask_after_preview true ya da false olmalı"}},
		{"ask_after_preview önizlemesiz", ask(true, "yes-no", nil), []string{"ask_after_preview için confirm: yes-no ve önizleme"}},
		{"ask_after_preview sunucu adıyla", ask(true, "type-server-name", []any{"preview"}), []string{"ask_after_preview için confirm: yes-no ve önizleme"}},
		{"risk_vars liste değil", rk("demo_s"), []string{"risk_vars en çok 32"}},
		{"risk_vars yinelenen", rk([]any{"demo_s", "demo_s"}), []string{"risk_vars en çok 32"}},
		{"risk_vars tanımsız", rk([]any{"demo_s", "yok_boyle"}), []string{"tanımlı bir değişken adı olmalı (yok_boyle)"}},
		{"requires_vars boş", rv([]any{}), []string{"requires_vars 1-8"}},
		{"requires_vars liste değil", rv("demo_s"), []string{"requires_vars 1-8"}},
		{"requires_vars yinelenen", rv([]any{"demo_s", "demo_s"}), []string{"requires_vars 1-8"}},
		{"requires_vars 9 öğe", rv([]any{"a1", "a2", "a3", "a4", "a5", "a6", "a7", "a8", "a9"}), []string{"requires_vars 1-8"}},
		{"requires_vars tanımsız", rv([]any{"demo_s", "yok_boyle"}), []string{"tanımlı bir değişken adı olmalı (yok_boyle)"}},
		{"requires_vars ad değil", rv([]any{5}), []string{"tanımlı bir değişken adı olmalı (?)"}},
		{"onboarding_vars liste değil", ob("demo_s"), []string{"onboarding_vars en çok 8"}},
		{"onboarding_vars yinelenen", ob([]any{"demo_s", "demo_s"}), []string{"onboarding_vars en çok 8"}},
		{"onboarding_vars 9 öğe", ob([]any{"a1", "a2", "a3", "a4", "a5", "a6", "a7", "a8", "a9"}), []string{"onboarding_vars en çok 8"}},
		{"onboarding_vars tanımsız", ob([]any{"yok_boyle"}), []string{"onboarding_vars: tanımlı bir değişken adı"}},
		{"onboarding_vars warn_if taşıyan", ob([]any{"demo_risky"}), []string{"riskli değer (warn_if)"}},
		{"platform_var tanımsız", func(m mm) { m["platform_var"] = "yok_boyle" }, []string{"platform_var tanımlı bir string/enum"}},
		{"platform_var bool", func(m mm) { m["platform_var"] = "demo_flag" }, []string{"platform_var tanımlı bir string/enum"}},
		{"platform_var int", func(m mm) { m["platform_var"] = "demo_n" }, []string{"platform_var tanımlı bir string/enum"}},
	})
}

// --- platform_choices ---

func TestValidatePlatformChoices(t *testing.T) {
	choice := func(extra mm) mm {
		c := mm{"id": "nas", "label": "NAS", "description": "Depolama sunucusu"}
		for k, v := range extra {
			c[k] = v
		}
		return c
	}
	pc := func(cs ...mm) func(m mm) {
		return func(m mm) {
			var l []any
			for _, c := range cs {
				l = append(l, c)
			}
			m["platform_choices"] = l
		}
	}
	runVB(t, true, []vbCase{
		{"yalın seçenek", pc(choice(nil)), []string{"platform_choice=nas", "platform_choice.nas.label=NAS", "platform_choice.nas.description=Depolama sunucusu", "platform_choice.nas.auto_detect="}},
		{"defaults + apply_vars + uyarı", pc(choice(mm{"defaults": mm{"demo_s": "x", "demo_mode": "b"}, "apply_vars": mm{"demo_flag": true, "demo_mode": "a"}, "apply_warnings": []any{"Dikkat: değişir"}})),
			[]string{"platform_choice.nas.default=demo_s=x", "platform_choice.nas.default=demo_mode=b", "platform_choice.nas.apply_var=demo_flag=", "platform_choice.nas.apply_var=demo_mode=a", "platform_choice.nas.apply_warning=Dikkat: değişir"}},
		{"auto_detect false", pc(choice(mm{"auto_detect": false})), []string{"platform_choice.nas.auto_detect="}},
		{"boş defaults kabul", pc(choice(mm{"defaults": mm{}})), []string{"platform_choice=nas"}},
	})
	nine := mm{}
	for _, k := range []string{"a1", "a2", "a3", "a4", "a5", "a6", "a7", "a8", "a9"} {
		nine[k] = "x"
	}
	eleven := make([]mm, 11)
	for i := range eleven {
		eleven[i] = mm{"id": "c" + string(rune('a'+i)), "label": "L"}
	}
	runVB(t, false, []vbCase{
		{"boş liste", func(m mm) { m["platform_choices"] = []any{} }, []string{"platform_choices 1-10"}},
		{"liste değil", func(m mm) { m["platform_choices"] = "x" }, []string{"platform_choices 1-10"}},
		{"11 öğe", pc(eleven...), []string{"platform_choices 1-10"}},
		{"nesne değil", func(m mm) { m["platform_choices"] = []any{"x"} }, []string{"platform_choices[0]: id"}},
		{"id büyük harf", pc(choice(mm{"id": "NAS"})), []string{"id benzersiz, küçük harfli"}},
		{"id yinelenen", pc(choice(nil), choice(nil)), []string{"platform_choices[1]: id benzersiz"}},
		{"label boş", pc(choice(mm{"label": "  "})), []string{"label 1-60"}},
		{"label 61 karakter", pc(choice(mm{"label": strings.Repeat("a", 61)})), []string{"label 1-60"}},
		{"label kontrol karakteri", pc(choice(mm{"label": "a\x01b"})), []string{"label 1-60"}},
		{"auto_detect bool değil", pc(choice(mm{"auto_detect": "evet"})), []string{"auto_detect bool"}},
		{"defaults nesne değil", pc(choice(mm{"defaults": []any{"x"}})), []string{"defaults en çok 8"}},
		{"defaults 9 değişken", pc(choice(mm{"defaults": nine})), []string{"defaults en çok 8"}},
		{"defaults tanımsız değişken", pc(choice(mm{"defaults": mm{"yok_boyle": "x"}})), []string{"defaults: tanımlı bir değişken adı"}},
		{"defaults warn_if değişkeni", pc(choice(mm{"defaults": mm{"demo_risky": true}})), []string{"defaults demo_risky riskli değer"}},
		{"defaults geçersiz değer", pc(choice(mm{"defaults": mm{"demo_mode": "zzz"}})), []string{"defaults demo_mode için geçersiz değer/tür"}},
		{"defaults int desteklenmez", pc(choice(mm{"defaults": mm{"demo_n": 3}})), []string{"defaults demo_n için geçersiz değer/tür"}},
		{"apply_vars string olamaz", pc(choice(mm{"apply_vars": mm{"demo_s": "x"}, "apply_warnings": []any{"w"}})), []string{"apply_vars demo_s için tür bool/enum"}},
		{"apply_vars geçersiz bool", pc(choice(mm{"apply_vars": mm{"demo_flag": "x"}, "apply_warnings": []any{"w"}})), []string{"apply_vars demo_flag için geçersiz"}},
		{"apply_vars varken uyarı yok", pc(choice(mm{"apply_vars": mm{"demo_flag": true}})), []string{"apply_warnings (1-10 metin) zorunlu"}},
		{"apply_vars varken boş uyarı", pc(choice(mm{"apply_vars": mm{"demo_flag": true}, "apply_warnings": []any{}})), []string{"apply_warnings (1-10 metin) zorunlu"}},
		{"apply_warnings 11 öğe", pc(choice(mm{"apply_warnings": []any{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11"}})), []string{"apply_warnings liste olmalı"}},
		{"apply_vars varken 11 uyarı", pc(choice(mm{"apply_vars": mm{"demo_flag": true}, "apply_warnings": []any{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11"}})), []string{"apply_warnings (1-10 metin) zorunlu"}},
		{"apply_warnings liste değil", pc(choice(mm{"apply_warnings": "x"})), []string{"apply_warnings liste olmalı"}},
	})
}

// --- items ---

func TestValidateItems(t *testing.T) {
	item := func(extra mm) mm {
		c := mm{"id": "redis", "label": "Redis"}
		for k, v := range extra {
			c[k] = v
		}
		return c
	}
	with := func(mut func(m mm), items ...mm) func(m mm) {
		return func(m mm) {
			var l []any
			for _, it := range items {
				l = append(l, it)
			}
			m["items"], m["item_var"], m["mode_var"] = l, "demo_s", "demo_mode"
			if mut != nil {
				mut(m)
			}
		}
	}
	runVB(t, true, []vbCase{
		{"yalın öğe", with(nil, item(nil)), []string{"item_var=demo_s", "mode_var=demo_mode", "item=redis|Redis"}},
		{"tam öğe", with(nil, item(mm{"description": "Bellek içi", "modes": []any{"a", "b"}, "actions": []any{"preview", "apply"}, "params": []any{"demo_n", "demo_s"}})),
			[]string{"item.redis.description=Bellek içi", "item.redis.modes=a,b", "item.redis.actions=preview,apply", "item.redis.params=demo_n,demo_s"}},
		{"item_var enum ise öğe kimliği değerlerde", with(func(m mm) { m["item_var"] = "demo_mode"; m["mode_var"] = "demo_s" }, item(mm{"id": "a"})), []string{"item=a|Redis"}},
	})
	runVB(t, false, []vbCase{
		{"items boş", func(m mm) { with(nil)(m); m["items"] = []any{} }, []string{"items 1-30"}},
		{"items 31 öğe", func(m mm) {
			var l []any
			for i := 0; i < 31; i++ {
				l = append(l, item(mm{"id": "x" + strings.Repeat("a", i%20) + string(rune('a'+i%26)) + strings.Repeat("b", i/26)}))
			}
			m["items"], m["item_var"] = l, "demo_s"
		}, []string{"items 1-30"}},
		{"item_var yok", func(m mm) { m["items"] = []any{item(nil)} }, []string{"items için item_var"}},
		{"item_var bool", with(func(m mm) { m["item_var"] = "demo_flag" }, item(nil)), []string{"items için item_var"}},
		{"mode_var item_var ile aynı", with(func(m mm) { m["mode_var"] = "demo_s" }, item(nil)), []string{"mode_var tanımlı, item_var'dan farklı"}},
		{"mode_var tanımsız", with(func(m mm) { m["mode_var"] = "yok_boyle" }, item(nil)), []string{"mode_var tanımlı"}},
		{"item_var items'sız", func(m mm) { m["item_var"] = "demo_s" }, []string{"yalnızca items ile birlikte"}},
		{"mode_var items'sız", func(m mm) { m["mode_var"] = "demo_mode" }, []string{"yalnızca items ile birlikte"}},
		{"öğe nesne değil", func(m mm) { with(nil)(m); m["items"] = []any{"x"} }, []string{"items[0] nesne olmalı"}},
		{"öğede bilinmeyen alan", with(nil, item(mm{"renk": "kirmizi"})), []string{"items[0]: bilinmeyen alan: renk"}},
		{"öğe id büyük harf", with(nil, item(mm{"id": "Redis"})), []string{"id geçersiz ya da yinelenmiş"}},
		{"öğe id yinelenen", with(nil, item(nil), item(nil)), []string{"items[1]: id geçersiz ya da yinelenmiş"}},
		{"öğe id enum değerinde yok", with(func(m mm) { m["item_var"] = "demo_mode"; m["mode_var"] = "demo_s" }, item(mm{"id": "zzz"})), []string{"item_var enum değerlerinde yok"}},
		{"öğe label yok", with(nil, mm{"id": "redis"}), []string{"items[0].label"}},
		{"öğe label 61 karakter", with(nil, item(mm{"label": strings.Repeat("a", 61)})), []string{"items[0].label"}},
		{"öğe description çok uzun", with(nil, item(mm{"description": strings.Repeat("a", 501)})), []string{"items[0].description"}},
		{"modes boş", with(nil, item(mm{"modes": []any{}})), []string{"modes 1-5"}},
		{"modes 6 öğe", with(nil, item(mm{"modes": []any{"a", "b", "c", "d", "e", "f"}})), []string{"modes 1-5"}},
		{"modes yinelenen", with(nil, item(mm{"modes": []any{"a", "a"}})), []string{"modes 1-5"}},
		{"modes büyük harf", with(nil, item(mm{"modes": []any{"A"}})), []string{"modes 1-5"}},
		{"modes metin değil", with(nil, item(mm{"modes": []any{1}})), []string{"modes 1-5"}},
		{"modes için mode_var yok", with(func(m mm) { delete(m, "mode_var") }, item(mm{"modes": []any{"a"}})), []string{"modes için mode_var gerekir"}},
		{"mod enum değerinde yok", with(nil, item(mm{"modes": []any{"zzz"}})), []string{"mod zzz, mode_var enum değerlerinde yok"}},
		{"actions boş", with(nil, item(mm{"actions": []any{}})), []string{"actions boş olmayan"}},
		{"actions tanımsız eylem", with(nil, item(mm{"actions": []any{"yok_boyle"}})), []string{"actions boş olmayan"}},
		{"actions metin değil", with(nil, item(mm{"actions": []any{3}})), []string{"actions boş olmayan"}},
		{"actions ön koşul eksik", with(nil, item(mm{"actions": []any{"apply"}})), []string{"apply eyleminin ön koşulu preview da actions içinde olmalı"}},
		{"params 13 öğe", with(func(m mm) {
			var ps []any
			for i := 0; i < 13; i++ {
				ps = append(ps, "demo_s")
			}
			vbAct(m, "apply") // taban sağlam
			m["items"].([]any)[0].(mm)["params"] = ps
		}, item(nil)), []string{"params en çok 12"}},
		{"params tanımsız değişken", with(nil, item(mm{"params": []any{"yok_boyle"}})), []string{"params en çok 12"}},
		{"params metin değil", with(nil, item(mm{"params": []any{7}})), []string{"params en çok 12"}},
	})
}

// --- menu ---

func TestValidateMenu(t *testing.T) {
	menu := func(v any) func(m mm) { return func(m mm) { m["menu"] = v } }
	runVB(t, true, []vbCase{
		{"hepsi", menu(mm{"category": "hardening", "title": "Sertleştirme", "order": 10}), []string{"menu.category=hardening", "menu.title=Sertleştirme", "menu.order=10"}},
		{"yalnız kategori", menu(mm{"category": "kurulum"}), []string{"menu.category=kurulum"}},
		{"varsayılan kategori paketler", menu(mm{"title": "X"}), []string{"menu.category=paketler", "menu.title=X"}},
		{"order sınırları", menu(mm{"order": 999}), []string{"menu.order=999"}},
		{"order sıfır", menu(mm{"order": 0}), []string{"menu.order=0"}},
	})
	runVB(t, false, []vbCase{
		{"nesne değil", menu("x"), []string{"menu nesne olmalı"}},
		{"bilinmeyen alan", menu(mm{"ikon": "x"}), []string{"menu: bilinmeyen alan: ikon"}},
		{"kategori geçersiz", menu(mm{"category": "oyun"}), []string{"menu.category şunlardan biri olmalı"}},
		{"title çok uzun", menu(mm{"title": strings.Repeat("a", 61)}), []string{"menu.title"}},
		{"order negatif", menu(mm{"order": -1}), []string{"menu.order 0-999"}},
		{"order 1000", menu(mm{"order": 1000}), []string{"menu.order 0-999"}},
		{"order metin", menu(mm{"order": "5"}), []string{"menu.order 0-999"}},
		{"order kesirli", menu(mm{"order": 1.5}), []string{"menu.order 0-999"}},
	})
}

// --- değişken türü kuralları ve requires/platforms ---

func TestValidateVarTypeRules(t *testing.T) {
	add := func(v mm) func(m mm) { return func(m mm) { vbAddVar(m, v) } }
	runVB(t, false, []vbCase{
		{"enum values yok", add(mm{"name": "x_e", "type": "enum", "description": "x"}), []string{"x_e: enum için values gerekir"}},
		{"enum values boş", add(mm{"name": "x_e", "type": "enum", "values": []any{}, "description": "x"}), []string{"enum için values gerekir"}},
		{"enum değer kontrol karakteri", add(mm{"name": "x_e", "type": "enum", "values": []any{"a\x01"}, "description": "x"}), []string{"enum için values gerekir"}},
		{"int min metin", add(mm{"name": "x_i", "type": "int", "min": "1", "description": "x"}), []string{"min tamsayı olmalı"}},
		{"int max kesirli", add(mm{"name": "x_i", "type": "int", "max": 1.5, "description": "x"}), []string{"max tamsayı olmalı"}},
		{"int min > max", add(mm{"name": "x_i", "type": "int", "min": 5, "max": 1, "description": "x"}), []string{"min > max"}},
		{"int default aralık dışı", add(mm{"name": "x_i", "type": "int", "min": 1, "max": 5, "default": 9, "description": "x"}), []string{"default türü/aralığı geçersiz"}},
		{"int default metin", add(mm{"name": "x_i", "type": "int", "default": "a", "description": "x"}), []string{"default türü/aralığı geçersiz"}},
		{"bool default metin", add(mm{"name": "x_b", "type": "bool", "default": "evet", "description": "x"}), []string{"bool default geçersiz"}},
		{"bool warn_if metin", add(mm{"name": "x_b", "type": "bool", "warn_if": "x", "description": "x"}), []string{"warn_if bool olmalı"}},
		{"yinelenen değişken", add(mm{"name": "demo_s", "type": "string", "description": "x"}), []string{"yinelenen değişken: demo_s"}},
		{"geçersiz tür", add(mm{"name": "x_t", "type": "liste", "description": "x"}), []string{"değişken türü geçersiz"}},
		{"geçersiz ad", add(mm{"name": "Büyük Ad", "type": "string", "description": "x"}), []string{"değişken adı geçersiz"}},
		{"required bool değil", add(mm{"name": "x_r", "type": "string", "required": "evet", "description": "x"}), []string{"required bool olmalı"}},
		{"group boş", add(mm{"name": "x_g", "type": "string", "group": " ", "description": "x"}), []string{"group 1-40"}},
		{"platforms geçersiz", add(mm{"name": "x_p", "type": "string", "platforms": []any{"BÜYÜK"}, "description": "x"}), []string{"platforms 1-10"}},
	})
}

func TestValidateRequiresPlatforms(t *testing.T) {
	plat := func(pre, app any) func(m mm) {
		return func(m mm) {
			if pre != nil {
				vbAct(m, "preview")["platforms"] = pre
			}
			if app != nil {
				vbAct(m, "apply")["platforms"] = app
			}
		}
	}
	runVB(t, true, []vbCase{
		{"ön koşul platformu kapsar", plat([]any{"ubuntu-26.04", "debian-13"}, []any{"ubuntu-26.04"}), []string{"action.apply.requires=preview"}},
		{"ön koşul platformsuz (her yerde)", plat(nil, []any{"ubuntu-26.04"}), []string{"action.apply.requires=preview"}},
	})
	runVB(t, false, []vbCase{
		{"eylem platformu ön koşulda yok", plat([]any{"debian-13"}, []any{"ubuntu-26.04"}), []string{"requires preview, ama preview bu eylemin platformlarının hepsinde yok"}},
		{"ön koşul kısıtlı, eylem kısıtsız", plat([]any{"ubuntu-26.04"}, nil), []string{"requires preview, ama preview bu eylemin platformlarının hepsinde yok"}},
	})
}
