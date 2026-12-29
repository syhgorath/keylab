package manifest

import (
	"fmt"
	"regexp"
	"strings"
)

// settings: bileşen ayarları (bkz. docs/ayar-semasi-taslak.md, P1). İsteğe bağlı ÜST DÜZEY alan; sshpocket_api artmaz.
// Yeni bir çalıştırma yolu açmaz: ayarı uygulamak = paketin tanımlı eylemini (apply_via) mevcut kapılarıyla çalıştırmak.
// `items[].settings` BİLEREK desteklenmez: eski sürümler öğelerdeki bilinmeyen alanı reddeder (paket kurulamaz); üst düzeyde yok sayarlar.

const (
	setMax       = 60
	setCardMax   = 12
	setCardDesc  = 200
	setLabelMax  = 60
	setSectMax   = 40
	setDescMax   = 300
	setNoteMax   = 160
	setKeysMax   = 20
	setPrefixMax = 5
	setApplyMax  = 5
	setFlowMax   = 8
	setIgnoreMax = 5
	setSumMax    = 6
	setSumLabel  = 30
	setSumUnit   = 8
	setValLabels = 20
	setIconMax   = 4 // tek emoji (birleşik emojiler birkaç kod noktasıdır)
)

var (
	setFields     = []string{"id", "label", "var", "description", "risk", "risk_note", "apply_via", "state", "card", "value_labels", "flow"}
	setCardFields = []string{"id", "label", "description", "summary", "secret", "flow", "catalog", "icon"}
	setSumFields  = []string{"action", "items"}
	setItemFields = []string{"key", "label", "ok", "max_abs", "unit"}
	setStateKeys  = []string{"action", "key", "keys", "compare", "source", "strip_prefix", "absent", "ignore", "not_applicable"}
	reResultValue = regexp.MustCompile(`^[A-Za-z0-9_.:+-]{1,64}$`)
	setRisks      = []string{"access-loss", "restarts-service", "time-jump", "data-loss"}
	setComparisns = []string{"exact", "set", "ordered", "present"}
)

// validateValueLabels: seçenekli (enum) değişkenin değerlerine kısa açıklama: {"<değer>": "<açıklama>"}. Yalnız arayüzde gösterilir.
func validateValueLabels(v *validator, w string, x any, spec varSpec, declared bool) {
	if !declared || spec.typ != "enum" {
		v.err("%s: value_labels yalnız seçenekli (enum) değişken için kullanılır", w)
		return
	}
	o, ok := asObj(x)
	if !ok || o.len() < 1 || o.len() > setValLabels {
		v.err("%s: value_labels 1-%d değer içeren nesne olmalı", w, setValLabels)
		return
	}
	values, _ := asList(spec.v.getDef("values", []any{}))
	for _, k := range o.keys {
		if !listHas(values, k) {
			v.err("%s.value_labels: '%s' değişkenin değerleri arasında yok", w, k)
			continue
		}
		if s, isStr := asStr(o.get(k)); !isStr || s == "" {
			v.err("%s.value_labels.%s: açıklama boş olamaz", w, k)
		} else {
			v.textOK(s, w+".value_labels."+k, setLabelMax)
		}
	}
}

// uniqueStrings, x 1-max öğeli, yinelenmeyen metin listesiyse onu döndürür.
func uniqueStrings(x any, max int) ([]string, bool) {
	l, ok := asList(x)
	if !ok || len(l) < 1 || len(l) > max {
		return nil, false
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(l))
	for _, e := range l {
		s, ok := asStr(e)
		if !ok || seen[s] {
			return nil, false
		}
		seen[s] = true
		out = append(out, s)
	}
	return out, true
}

// actionOutKeys: eylemin outputs.keys listesi.
func actionOutKeys(actions *obj, name string) []string {
	ao, ok := asObj(actions.get(name))
	if !ok {
		return nil
	}
	outs, ok := asObj(ao.get("outputs"))
	if !ok {
		return nil
	}
	l, _ := asList(outs.get("keys"))
	var out []string
	for _, k := range l {
		if s, ok := asStr(k); ok {
			out = append(out, s)
		}
	}
	return out
}

// validateSettings, "settings" alanını denetler ve çıktı satırlarını üretir:
// setting.<id>=<etiket>, setting.<id>.var|apply|risk|described|read|keys|compare=...
func validateSettings(v *validator, d *obj, actions *obj, varSpecs map[string]varSpec) []string {
	if !d.has("settings") {
		if d.has("setting_cards") {
			v.err("setting_cards yalnızca settings ile birlikte kullanılır")
		}
		validateVarCards(v, d, nil)
		return nil
	}
	cards, cardOrder, out := validateSettingCards(v, d, actions)
	validateVarCards(v, d, cards)
	sc := &settingsCheck{v: v, actions: actions, varSpecs: varSpecs, cards: cards, used: map[string]bool{}, seen: map[string]bool{}}
	list, ok := asList(d.get("settings"))
	if !ok || len(list) < 1 || len(list) > setMax {
		v.err("settings 1-%d öğeli liste olmalı", setMax)
		return nil
	}
	for i, x := range list {
		out = append(out, sc.checkSetting(i, x)...)
	}
	for _, c := range cardOrder {
		if !sc.used[c] {
			v.err("setting_cards: '%s' kartını kullanan ayar yok", c)
		}
	}
	checkFlows(v, out, actions)
	return out
}

// validateVarCards: değişkenin arayüzdeki yeri (hepsi isteğe bağlı). "card": ayar penceresinin "Gelişmiş" bölümünde gösterilir; "section": oradaki
// alt başlık; "label": okunur ad. Aynı değişken "settings" içinde de varsa o kazanır (değişken iki kez gösterilmez).
func validateVarCards(v *validator, d *obj, cards map[string]bool) {
	list, _ := asList(d.get("vars"))
	for _, x := range list {
		vo, ok := asObj(x)
		if !ok {
			continue
		}
		n, _ := asStr(vo.get("name"))
		if vo.has("label") {
			v.textOK(vo.get("label"), n+": label", setLabelMax)
		}
		if vo.has("section") {
			v.textOK(vo.get("section"), n+": section", setSectMax)
			if !vo.has("card") {
				v.err("%s: section yalnız card ile kullanılır", n)
			}
		}
		if vo.has("card") {
			if c, ok := asStr(vo.get("card")); !ok || !cards[c] {
				v.err("%s: card, setting_cards içinde tanımlı bir kimlik olmalı", n)
			}
		}
	}
}

// settingsCheck: "settings" öğeleri arasında paylaşılan durum.
type settingsCheck struct {
	v          *validator
	actions    *obj
	varSpecs   map[string]varSpec
	cards      map[string]bool // tanımlı kart kimlikleri
	used, seen map[string]bool // kullanılan kartlar, görülen ayar kimlikleri
}

// checkSetting: tek ayar öğesini denetler; çıktı satırlarını döndürür (kimlik geçersiz/yinelenmişse boş).
func (sc *settingsCheck) checkSetting(i int, x any) []string {
	v := sc.v
	w := fmt.Sprintf("settings[%d]", i)
	so, ok := asObj(x)
	if !ok {
		v.err("%s nesne olmalı", w)
		return nil
	}
	for _, k := range so.keys {
		if !inStrs(k, setFields) {
			v.err("%s: bilinmeyen alan: %s", w, k)
		}
	}
	id, idOK := asStr(so.get("id"))
	if !idOK || !reItem.MatchString(id) {
		v.err("%s: id küçük harfle başlayan, 1-32 karakterlik kimlik olmalı", w)
		return nil
	}
	if sc.seen[id] {
		v.err("%s: yinelenen id: %s", w, id)
		return nil
	}
	sc.seen[id] = true
	var lines []string
	if v.textOK(so.get("label"), w+".label", setLabelMax) {
		lines = append(lines, "setting."+id+"="+so.get("label").(string))
	}
	vn, vnOK := asStr(so.get("var"))
	spec, declared := sc.varSpecs[vn]
	if !vnOK || !declared {
		v.err("%s: var, vars[] içinde tanımlı bir değişkenin adı olmalı", w)
	} else {
		lines = append(lines, "setting."+id+".var="+vn)
	}
	described := false
	if so.has("description") {
		described = v.textOK(so.get("description"), w+".description", setDescMax)
	} else if declared {
		s, ok := asStr(spec.v.get("description"))
		described = ok && s != ""
	}
	lines = append(lines, "setting."+id+".described="+yesNo(described))
	lines = append(lines, sc.settingRisk(w, id, so)...)
	if so.has("value_labels") {
		validateValueLabels(v, w, so.get("value_labels"), spec, declared)
	}
	lines = append(lines, sc.settingApply(w, id, so)...)
	if so.has("state") {
		lines = append(lines, validateSettingState(v, w, id, so.get("state"), sc.actions)...)
	}
	if so.has("flow") {
		lines = append(lines, validateFlow(v, w+".flow", "setting."+id, so.get("flow"), sc.actions)...)
	}
	if so.has("card") {
		c, ok := asStr(so.get("card"))
		if !ok || !sc.cards[c] {
			v.err("%s: card, setting_cards içinde tanımlı bir kimlik olmalı", w)
		} else {
			sc.used[c] = true
			lines = append(lines, "setting."+id+".card="+c)
		}
	}
	return lines
}

// settingRisk: risk etiketleri ve risk_note.
func (sc *settingsCheck) settingRisk(w, id string, so *obj) []string {
	var lines []string
	if so.has("risk") {
		rs, ok := uniqueStrings(so.get("risk"), len(setRisks))
		for _, r := range rs {
			ok = ok && inStrs(r, setRisks)
		}
		if !ok {
			sc.v.err("%s: risk şunlardan oluşan, yinelenmeyen liste olmalı: %s", w, strings.Join(setRisks, ", "))
		} else {
			lines = append(lines, "setting."+id+".risk="+strings.Join(rs, ","))
		}
	}
	if so.has("risk_note") {
		sc.v.textOK(so.get("risk_note"), w+".risk_note", setNoteMax)
	}
	return lines
}

// settingApply: apply_via (tanımlı eylemler).
func (sc *settingsCheck) settingApply(w, id string, so *obj) []string {
	apply, aok := uniqueStrings(so.get("apply_via"), setApplyMax)
	for _, a := range apply {
		aok = aok && sc.actions.has(a)
	}
	if !aok {
		sc.v.err("%s: apply_via 1-%d tanımlı eylem adından oluşan, yinelenmeyen liste olmalı", w, setApplyMax)
		return nil
	}
	return []string{"setting." + id + ".apply=" + strings.Join(apply, ",")}
}

// validateSettingCards: isteğe bağlı "setting_cards" (arayüz kartları; ayar "card" alanıyla bağlanır).
// Kart sırrı (uygulama parolası): sunucudaki dosyadan okunup YALNIZ panoya kopyalanır. Yol sunucu kabuğuna argüman olarak gider; karakter
// kümesi dardır. root_file doluysa içeriği temel klasördür ve file ona göredir.
var (
	setSecretFields = []string{"label", "file", "root_file", "key"}
	reSecretAbs     = regexp.MustCompile(`^/[A-Za-z0-9_./-]{1,200}$`)
	reSecretRel     = regexp.MustCompile(`^[A-Za-z0-9_.-][A-Za-z0-9_./-]{0,200}$`)
	reSecretKey     = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)
)

// SecretPathOK: sır yolunun kuralı (motor da çalışmadan önce yeniden denetler).
func SecretPathOK(root, file string) bool {
	clean := func(p string) bool {
		return !strings.Contains(p, "..") && !strings.Contains(p, "//") && !strings.HasSuffix(p, "/")
	}
	if root == "" {
		return reSecretAbs.MatchString(file) && clean(file)
	}
	return reSecretAbs.MatchString(root) && clean(root) && reSecretRel.MatchString(file) && clean(file)
}

// SecretKeyOK: dosyadaki "AD=değer" satırının adı (boş = dosyanın ilk satırı).
func SecretKeyOK(key string) bool { return key == "" || reSecretKey.MatchString(key) }

func validateCardSecret(v *validator, w, id string, x any) []string {
	o, ok := asObj(x)
	if !ok {
		v.err("%s nesne olmalı", w)
		return nil
	}
	for _, k := range o.keys {
		if !inStrs(k, setSecretFields) {
			v.err("%s: bilinmeyen alan: %s", w, k)
		}
	}
	label, lok := asStr(o.get("label"))
	if !v.textOK(o.get("label"), w+".label", setLabelMax) || !lok || label == "" {
		return nil
	}
	str := func(k string) (string, bool) {
		if !o.has(k) {
			return "", true
		}
		s, ok := asStr(o.get(k))
		return s, ok && s != ""
	}
	file, fok := str("file")
	root, rok := str("root_file")
	key, kok := str("key")
	if !fok || !rok || file == "" || !SecretPathOK(root, file) {
		v.err("%s: file (root_file yoksa mutlak, varsa ona göre) ve root_file (mutlak) yalnız harf, rakam, . _ - / içerebilir; '..' olmaz", w)
		return nil
	}
	if !kok || !SecretKeyOK(key) {
		v.err("%s: key, dosyadaki AD=değer satırının adı olmalı", w)
		return nil
	}
	p := "setting_card." + id + ".secret"
	return []string{p + "=" + label, p + "_file=" + file, p + "_root=" + root, p + "_key=" + key}
}

// validateFlow: "Kur" düğmesinin sırayla koşacağı adımlar (kartın ya da tek ayarın). Uygulama eylemini içermesi settings okunduktan sonra denetlenir.
func validateFlow(v *validator, w, owner string, x any, actions *obj) []string {
	steps, ok := uniqueStrings(x, setFlowMax)
	ok = ok && len(steps) >= 2
	for _, s := range steps {
		ok = ok && actions.has(s)
	}
	if !ok {
		v.err("%s 2-%d tanımlı eylem adından oluşan, yinelenmeyen liste olmalı", w, setFlowMax)
		return nil
	}
	return []string{owner + ".flow=" + strings.Join(steps, ",")}
}

// checkFlows: her akış kartının (ayar akışı o ayarın) bir uygulama eylemini içerir; yeni giriş isteyen en çok bir adım olur ve uygulamadan SONRA gelir.
func checkFlows(v *validator, lines []string, actions *obj) {
	val := map[string]string{}
	for _, l := range lines {
		k, x, _ := strings.Cut(l, "=")
		val[k] = x
	}
	for _, l := range lines {
		key, list, _ := strings.Cut(l, "=")
		owner, ok := strings.CutSuffix(key, ".flow")
		if !ok {
			continue
		}
		card, isCard := strings.CutPrefix(owner, "setting_card.")
		w := "setting_cards (" + card + ").flow"
		if !isCard {
			w = "settings (" + strings.TrimPrefix(owner, "setting.") + ").flow"
		}
		applies := map[string]bool{}
		for k, x := range val {
			s, ok := strings.CutSuffix(k, ".apply")
			if ok && (s == owner || isCard && val[s+".card"] == card) {
				for _, a := range strings.Split(x, ",") {
					applies[a] = true
				}
			}
		}
		applied, fresh := false, 0
		for _, step := range strings.Split(list, ",") {
			applied = applied || applies[step]
			ao, ok := asObj(actions.get(step))
			if ok && applies[step] && ao.has("when_var") {
				v.err("%s: uygulama eylemi (%s) koşullu (when_var) olamaz", w, step)
			}
			if ok && ao.get("fresh_login") == true {
				fresh++
				if !applied {
					v.err("%s: yeni giriş isteyen adım (%s) uygulama eyleminden sonra gelmeli", w, step)
				}
			}
		}
		if !applied {
			v.err("%s bir uygulama eylemini (apply_via) içermeli", w)
		}
		if fresh > 1 {
			v.err("%s en çok bir yeni giriş adımı içerebilir", w)
		}
	}
}

func validateSettingCards(v *validator, d *obj, actions *obj) (map[string]bool, []string, []string) {
	ids := map[string]bool{}
	if !d.has("setting_cards") {
		return ids, nil, nil
	}
	list, ok := asList(d.get("setting_cards"))
	if !ok || len(list) < 1 || len(list) > setCardMax {
		v.err("setting_cards 1-%d öğeli liste olmalı", setCardMax)
		return ids, nil, nil
	}
	var order, out []string
	for i, x := range list {
		w := fmt.Sprintf("setting_cards[%d]", i)
		co, ok := asObj(x)
		if !ok {
			v.err("%s nesne olmalı", w)
			continue
		}
		for _, k := range co.keys {
			if !inStrs(k, setCardFields) {
				v.err("%s: bilinmeyen alan: %s", w, k)
			}
		}
		id, idOK := asStr(co.get("id"))
		if !idOK || !reItem.MatchString(id) || ids[id] {
			v.err("%s: id geçersiz ya da yinelenmiş", w)
			continue
		}
		ids[id] = true
		order = append(order, id)
		if v.textOK(co.get("label"), w+".label", setLabelMax) {
			out = append(out, "setting_card."+id+"="+co.get("label").(string))
		}
		if co.has("description") {
			v.textOK(co.get("description"), w+".description", setCardDesc)
		}
		if co.has("summary") {
			out = append(out, validateCardSummary(v, w+".summary", id, co.get("summary"), actions)...)
		}
		if co.has("icon") {
			v.textOK(co.get("icon"), w+".icon", setIconMax)
		}
		if co.has("catalog") {
			if _, ok := co.get("catalog").(bool); !ok {
				v.err("%s.catalog true ya da false olmalı", w)
			}
		}
		if co.has("secret") {
			out = append(out, validateCardSecret(v, w+".secret", id, co.get("secret"))...)
		}
		if co.has("flow") {
			out = append(out, validateFlow(v, w+".flow", "setting_card."+id, co.get("flow"), actions)...)
		}
	}
	return ids, order, out
}

// readOnlyAction: tanımlı ve effects'i boş eylem.
func readOnlyAction(actions *obj, name string) bool {
	ao, ok := asObj(actions.get(name))
	if !ok {
		return false
	}
	eff, ok := asList(ao.get("effects"))
	return ok && len(eff) == 0
}

// validateCardSummary: kartın sağlık özeti (salt okunur eylemin sonuç anahtarları; beklenen değer ya da mutlak sınır).
func validateCardSummary(v *validator, w, id string, x any, actions *obj) []string {
	so, ok := asObj(x)
	if !ok {
		v.err("%s nesne olmalı", w)
		return nil
	}
	for _, k := range so.keys {
		if !inStrs(k, setSumFields) {
			v.err("%s: bilinmeyen alan: %s", w, k)
		}
	}
	action, ok := asStr(so.get("action"))
	if !ok || !readOnlyAction(actions, action) {
		v.err("%s.action tanımlı, salt okunur (effects boş) bir eylem olmalı", w)
		return nil
	}
	items, ok := asList(so.get("items"))
	if !ok || len(items) < 1 || len(items) > setSumMax {
		v.err("%s.items 1-%d öğeli liste olmalı", w, setSumMax)
		return nil
	}
	declared := actionOutKeys(actions, action)
	seen := map[string]bool{}
	var keys []string
	for i, x := range items {
		iw := fmt.Sprintf("%s.items[%d]", w, i)
		it, ok := asObj(x)
		if !ok {
			v.err("%s nesne olmalı", iw)
			continue
		}
		for _, k := range it.keys {
			if !inStrs(k, setItemFields) {
				v.err("%s: bilinmeyen alan: %s", iw, k)
			}
		}
		key, ok := asStr(it.get("key"))
		switch {
		case !ok || idx(declared, key) < 0:
			v.err("%s.key, %s eyleminin outputs.keys listesinde olmalı", iw, action)
		case seen[key]:
			v.err("%s.key yinelenmiş: %s", iw, key)
		default:
			seen[key] = true
			keys = append(keys, key)
		}
		v.textOK(it.get("label"), iw+".label", setSumLabel)
		if it.has("ok") && it.has("max_abs") {
			v.err("%s: 'ok' ile 'max_abs' birlikte verilemez", iw)
		}
		if it.has("ok") {
			v.textOK(it.get("ok"), iw+".ok", 64)
		}
		if it.has("max_abs") {
			if n, ok := asInt(it.get("max_abs")); !ok || n < 0 {
				v.err("%s.max_abs sıfır ya da pozitif tamsayı olmalı", iw)
			}
		}
		if it.has("unit") {
			v.textOK(it.get("unit"), iw+".unit", setSumUnit)
		}
	}
	return []string{"setting_card." + id + ".read=" + action, "setting_card." + id + ".keys=" + strings.Join(keys, ",")}
}

// validateSettingState: sunucudaki gerçek değerin kaynağı (salt okunur eylem + sonuç satırı anahtarları).
func validateSettingState(v *validator, w, id string, x any, actions *obj) []string {
	st, ok := asObj(x)
	if !ok {
		v.err("%s: state nesne olmalı", w)
		return nil
	}
	for _, k := range st.keys {
		if !inStrs(k, setStateKeys) {
			v.err("%s.state: bilinmeyen alan: %s", w, k)
		}
	}
	if st.has("source") && st.get("source") != "result" {
		v.err("%s.state: source yalnızca 'result' olabilir (bu sürümde 'summary' yok)", w)
	}
	action, ok := stateAction(v, w, st, actions)
	if !ok {
		return nil
	}
	keys, ok := stateKeys(v, w, st)
	if !ok {
		return nil
	}
	declared := actionOutKeys(actions, action)
	for _, k := range keys {
		if idx(declared, k) < 0 {
			v.err("%s.state: '%s' anahtarı %s eyleminin outputs.keys listesinde yok", w, k, action)
		}
	}
	compare := stateCompare(v, w, st)
	if st.has("keys") && compare == "exact" {
		v.err("%s.state: keys ile compare 'set', 'ordered' ya da 'present' olmalı", w)
	}
	stateValueLists(v, w, st)
	return []string{"setting." + id + ".read=" + action, "setting." + id + ".keys=" + strings.Join(keys, ","), "setting." + id + ".compare=" + compare}
}

// stateAction: okuma eylemi tanımlı ve salt okunur olmalı. ok=false: eylem tanımsız (denetim burada biter).
func stateAction(v *validator, w string, st *obj, actions *obj) (action string, ok bool) {
	action, ok = asStr(st.get("action"))
	if !ok || !actions.has(action) {
		v.err("%s.state: action tanımlı bir eylem olmalı", w)
		return "", false
	}
	ao, _ := asObj(actions.get(action))
	readOnly := false
	if ao != nil {
		eff, ok := asList(ao.get("effects"))
		readOnly = ok && len(eff) == 0
	}
	if !readOnly {
		v.err("%s.state: action salt okunur olmalı (effects boş): %s", w, action)
	}
	return action, true
}

// stateKeys: 'key' ya da 'keys' (tam biri). ok=false: geçersiz (denetim burada biter).
func stateKeys(v *validator, w string, st *obj) (keys []string, ok bool) {
	if st.has("key") == st.has("keys") {
		v.err("%s.state: 'key' ya da 'keys' alanlarından tam biri gerekir", w)
		return nil, false
	}
	if st.has("key") {
		k, ok := asStr(st.get("key"))
		if !ok || k == "" {
			v.err("%s.state: key metin olmalı", w)
			return nil, false
		}
		return []string{k}, true
	}
	ks, ok := uniqueStrings(st.get("keys"), setKeysMax)
	if !ok {
		v.err("%s.state: keys 1-%d yinelenmeyen anahtar adından oluşmalı", w, setKeysMax)
		return nil, false
	}
	return ks, true
}

// stateCompare: karşılaştırma kipi (varsayılan exact).
func stateCompare(v *validator, w string, st *obj) string {
	compare := "exact"
	if st.has("compare") {
		c, ok := asStr(st.get("compare"))
		if !ok || !inStrs(c, setComparisns) {
			v.err("%s.state: compare şunlardan biri olmalı: %s", w, strings.Join(setComparisns, ", "))
		} else {
			compare = c
		}
	}
	return compare
}

// stateValueLists: strip_prefix, absent, not_applicable, ignore.
func stateValueLists(v *validator, w string, st *obj) {
	if st.has("strip_prefix") {
		ps, ok := uniqueStrings(st.get("strip_prefix"), setPrefixMax)
		for _, p := range ps {
			ok = ok && p != "" && pyLen(p) <= 20 && !reTextBad.MatchString(p)
		}
		if !ok {
			v.err("%s.state: strip_prefix en çok %d kısa metin olmalı", w, setPrefixMax)
		}
	}
	if st.has("absent") {
		a, ok := asStr(st.get("absent"))
		switch {
		case !ok || !reResultValue.MatchString(a):
			v.err("%s.state: absent sonuç satırı değeri olmalı (1-64 karakter; harf, rakam, _ . : + -)", w)
		case !st.has("key"):
			v.err("%s.state: absent yalnızca 'key' ile kullanılır", w)
		}
	}
	if st.has("not_applicable") {
		absent, _ := asStr(st.get("absent"))
		vals, ok := uniqueStrings(st.get("not_applicable"), setIgnoreMax)
		for _, s := range vals {
			ok = ok && reResultValue.MatchString(s) && s != absent && s != "unknown"
		}
		switch {
		case !ok:
			v.err("%s.state: not_applicable en çok %d sonuç satırı değeri olmalı ('unknown' ve absent değeri olamaz)", w, setIgnoreMax)
		case !st.has("key"):
			v.err("%s.state: not_applicable yalnızca 'key' ile kullanılır", w)
		}
	}
	if st.has("ignore") {
		vals, ok := uniqueStrings(st.get("ignore"), setIgnoreMax)
		for _, s := range vals {
			ok = ok && s != "" && pyLen(s) <= 64 && !reTextBad.MatchString(s)
		}
		if !ok {
			v.err("%s.state: ignore en çok %d kısa metin olmalı", w, setIgnoreMax)
		}
	}
}
