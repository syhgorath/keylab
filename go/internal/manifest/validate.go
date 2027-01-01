package manifest

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// Validate, ham component.json baytlarını doğrular.
//
// Doğrulama aşamalara bölünmüştür; her aşama vctx üzerinde bir yöntemdir. Aşamaların SIRASI
// davranışın parçasıdır: hata iletileri ve çıktı satırları bu sırayla üretilir (kabuk/Python
// şartnamesiyle bire bir eşlik; bkz. shell_diff_test.go). Sırayı değiştirmeyin.
func Validate(raw []byte, wantID, wantVer string) (lines, errs []string, code int) {
	root, derr := decode(raw)
	if derr != nil {
		return nil, []string{"bildirim geçerli JSON değil"}, 1
	}
	d, ok := asObj(root)
	if !ok {
		return nil, []string{"bildirim bir nesne olmalı"}, 1
	}
	c := &vctx{v: &validator{}, d: d}

	pid, ver, apiN := c.checkIdentity(wantID, wantVer)
	group := c.checkRunnerAndMeta()
	reqPy := c.checkControlRequirement()
	c.checkProfiles()
	c.checkActions()
	c.checkActionRequires()
	c.checkVars()
	c.checkPlatformVar()
	c.checkActionSet()
	c.checkPlatformSelection()
	c.checkInvoke()
	c.checkItems()
	c.checkMenu()
	// settings: isteğe bağlı, yalnız Go (ayar kartları; bkz. docs/ayar-semasi-taslak.md)
	setLines := validateSettings(c.v, d, c.actions, c.varSpecs)

	if len(c.v.errs) > 0 {
		return nil, c.v.errs, 1
	}
	out := []string{"id=" + pid.(string), "version=" + ver.(string), fmt.Sprintf("sshpocket_api=%d", apiN), "runner=" + c.runner}
	if gs, ok := asStr(group); ok && gs != "" {
		out = append(out, "inventory_group="+gs)
	}
	if reqPy != "" {
		out = append(out, "requires.python="+reqPy)
	}
	for _, part := range [][]string{c.profLines, c.actLines, c.varLines, c.platLines, c.invLines, c.itemLines, c.menuLines, setLines} {
		out = append(out, part...)
	}
	return out, nil, 0
}

// vctx, bir Validate çağrısının aşamalar arası paylaştığı durumdur.
type vctx struct {
	v *validator
	d *obj

	runner   string
	actions  *obj
	decl     map[string]any // vars: ad -> tür (outputs.dir_var denetimi için)
	varSpecs map[string]varSpec
	seenVars map[string]bool

	profLines, actLines, varLines, platLines, invLines, itemLines, menuLines []string
}

// --- kimlik, sürüm, sözleşme sürümü ---

func (c *vctx) checkIdentity(wantID, wantVer string) (pid, ver any, apiN int64) {
	v, d := c.v, c.d
	pid, ver, api := d.get("id"), d.get("version"), d.get("sshpocket_api")
	if s, ok := asStr(pid); !ok || !reID.MatchString(s) {
		v.err("id geçersiz")
	}
	if s, ok := asStr(ver); !ok || !reVersion.MatchString(s) {
		v.err("version geçersiz")
	}
	if wantID != "" && pyStr(pid) != wantID {
		v.err("id paketle uyuşmuyor")
	}
	if wantVer != "" && pyStr(ver) != wantVer {
		v.err("version paketle uyuşmuyor")
	}
	n, isInt := asInt(api)
	if !isInt {
		v.err("sshpocket_api tamsayı olmalı")
	} else if n != 1 {
		v.err("sshpocket_api %d desteklenmiyor (bu KeyLab: %s); daha yeni bir KeyLab gerekebilir", n, "1")
	}
	if rf := d.get("required_features"); rf != nil {
		if l, ok := asList(rf); !ok || len(l) > 0 {
			v.err("bilinmeyen zorunlu özellik (required_features): bu KeyLab sürümü desteklemiyor")
		}
	}
	return pid, ver, n
}

// checkRunnerAndMeta: runner, name/description, inventory_group. Dönüş: inventory_group ham değeri.
func (c *vctx) checkRunnerAndMeta() (group any) {
	v, d := c.v, c.d
	runner := d.get("runner")
	if !inStrs(runner, runnersList) {
		v.err("runner 'ansible' ya da 'script' olmalı")
	}
	c.runner, _ = asStr(runner)
	for _, k := range []string{"name", "description"} {
		if d.has(k) {
			v.textOK(d.get(k), k, 500)
		}
	}
	group = d.get("inventory_group")
	if group != nil {
		if s, ok := asStr(group); !ok || !reGroup.MatchString(s) {
			v.err("inventory_group geçersiz")
		}
	}
	return group
}

// checkControlRequirement: kontrol makinesi gereksinimi (requires.control.python). Dönüş: aralık ya da "".
func (c *vctx) checkControlRequirement() (reqPy string) {
	v, d := c.v, c.d
	reqV := d.getDef("requires", newObj())
	req, ok := asObj(reqV)
	if !ok {
		v.err("requires nesne olmalı")
		return ""
	}
	ctrlV := req.getDef("control", newObj())
	ctrl, ok := asObj(ctrlV)
	if !ok {
		v.err("requires.control nesne olmalı")
	} else if ctrl.has("python") {
		if s, ok := asStr(ctrl.get("python")); ok && rePyRange.MatchString(s) {
			reqPy = s
		} else {
			v.err("requires.control.python geçersiz (örn. \">=3.12\" veya \">=3.12,<4.0\")")
		}
	}
	return reqPy
}

// --- profiller ---

func (c *vctx) checkProfiles() {
	v := c.v
	pl, ok := asList(c.d.get("profiles"))
	if !ok || len(pl) == 0 {
		v.err("profiles boş olamaz")
		return
	}
	seen := map[string]bool{}
	for _, p := range pl {
		po, ok := asObj(p)
		if !ok {
			v.err("profil geçersiz (id, status: supported|planned)")
			continue
		}
		id, idOK := asStr(po.get("id"))
		if !idOK || !reProfile.MatchString(id) || !inStrs(po.get("status"), statusesList) {
			v.err("profil geçersiz (id, status: supported|planned)")
			continue
		}
		if seen[id] {
			v.err("yinelenen profil: %s", id)
		}
		seen[id] = true
		st, _ := asStr(po.get("status"))
		c.profLines = append(c.profLines, "profile="+id+":"+st)
	}
}

// --- eylemler ---

func (c *vctx) checkActions() {
	v, d := c.v, c.d
	actions, ok := asObj(d.get("actions"))
	if !ok || actions.len() == 0 {
		v.err("actions boş olamaz")
		actions = newObj()
	}
	c.actions = actions
	// değişken bildirimleri (outputs.dir_var denetimi için)
	c.decl = map[string]any{}
	if vl, ok := asList(d.getDef("vars", []any{})); ok {
		for _, vv := range vl {
			if vo, ok := asObj(vv); ok {
				if n, ok := asStr(vo.get("name")); ok {
					c.decl[n] = vo.getDef("type", "string")
				}
			}
		}
	}
	for _, name := range actions.keys {
		if !reName.MatchString(name) {
			v.err("eylem adı geçersiz: %s", pyRepr(name))
			continue
		}
		ao, ok := asObj(actions.get(name))
		if !ok {
			v.err("eylem nesne olmalı: %s", name)
			continue
		}
		c.checkAction(name, ao)
	}
}

// SecretKnockSequence: `secret_input` için tanınan tek tür: sunucunun kayıtlı port knocking dizisi.
const SecretKnockSequence = "knock_sequence"

func (c *vctx) checkAction(name string, ao *obj) {
	v := c.v
	// terminal: true — betik sunucuda gerçek terminalde koşar ve çıktısı hiçbir yere kaydedilmez (paket runner'ı ne olursa olsun betik eylemi)
	live := ao.get("terminal") == true
	secret := ao.has("secret_input")
	cmd := c.actionCmd(name, ao, live || secret)
	effects := c.actionEffects(name, ao)
	if live && ao.get("requires_sudo") == true {
		v.err("%s: terminal eylemi giriş kullanıcısıyla koşar; requires_sudo true olamaz", name)
	}
	if live && ao.get("outputs") != nil {
		v.err("%s: terminal eyleminde outputs olamaz (çıktı kaydedilmez)", name)
	}
	if live && ao.get("fresh_login") == true {
		v.err("%s: terminal ve fresh_login birlikte olamaz", name)
	}
	if secret { // betik sunucuda root olarak koşar; değeri KeyLab standart girdiden verir (terminal bağlı değildir)
		if ao.get("secret_input") != SecretKnockSequence {
			v.err("%s: secret_input geçersiz (%s)", name, SecretKnockSequence)
		}
		if ao.get("requires_sudo") != true {
			v.err("%s: secret_input eylemi requires_sudo: true olmalı", name)
		}
		if live || ao.get("fresh_login") == true || ao.get("interactive") == true {
			v.err("%s: secret_input; terminal, fresh_login ve interactive ile birlikte olamaz", name)
		}
	}
	for _, k := range []string{"requires_sudo", "interactive", "terminal", "fresh_login"} {
		if ao.has(k) && !isBoolV(ao.get(k)) {
			v.err("%s: %s bool olmalı", name, k)
		}
	}
	if ao.has("platforms") {
		if !platformListOK(ao.get("platforms"), true) {
			v.err("%s: platforms 1-10 benzersiz, küçük harfli kimlikten oluşan liste olmalı", name)
		}
	}
	confirm, effective := c.actionConfirm(name, ao, effects)
	warns := c.actionWarnings(name, ao)
	c.actionLines(name, ao, cmd, effects, live, confirm, effective, warns)
	c.actionOutputs(name, ao) // outputs (§8)
}

// actionCmd: cmd kuralları; geçersizse "" döner (çıktı satırı boş cmd ile yazılır). script: eylem paketin runner'ından bağımsız betik eylemi.
func (c *vctx) actionCmd(name string, ao *obj, script bool) string {
	v := c.v
	cmd, cmdOK := asStr(ao.get("cmd"))
	if !cmdOK || strings.TrimSpace(cmd) == "" || pyLen(cmd) > 400 || reCmdBad.MatchString(cmd) {
		v.err("%s: cmd geçersiz (kabuk meta karakteri/satır sonu yok, boş olamaz)", name)
		cmd = ""
	}
	if (c.runner == "script" || script) && cmd != "" {
		sw := strings.Fields(cmd)
		if !reScript.MatchString(sw[0]) || strings.Contains(sw[0], "..") {
			v.err("%s: script runner, terminal ve secret_input eylemi için cmd 'scripts/<ad>.sh [argümanlar]' ile başlamalı", name)
			cmd = ""
		} else {
			bad := false
			for _, w := range sw[1:] {
				if !reScriptArg.MatchString(w) {
					bad = true
				}
			}
			if bad || len(sw) > 9 {
				v.err("%s: script argümanları düz sözcük olmalı (en çok 8; harf/rakam ve . _ = : / + , -)", name)
				cmd = ""
			}
		}
	}
	return cmd
}

// actionEffects: effects listesi (geçerli, benzersiz); geçersizse hata verip nil döner.
func (c *vctx) actionEffects(name string, ao *obj) []string {
	var effects []string
	effOK := false
	if el, ok := asList(ao.get("effects")); ok {
		effOK = true
		seenE := map[string]bool{}
		for _, e := range el {
			es, ok := asStr(e)
			if !ok || !inStrs(es, effectsList) {
				effOK = false
				break
			}
			seenE[es] = true
		}
		if effOK && len(seenE) != len(el) {
			effOK = false
		}
		if effOK {
			for _, e := range el {
				effects = append(effects, e.(string))
			}
		}
	}
	if !effOK {
		c.v.err("%s: effects geçersiz (%s)", name, strings.Join(effectsList, "|"))
		effects = nil
	}
	return effects
}

// actionConfirm: bildirilen onay düzeyi ve etkilere göre yükseltilmiş (etkin) düzey.
func (c *vctx) actionConfirm(name string, ao *obj, effects []string) (confirm, effective string) {
	confirm = "none"
	confV := ao.getDef("confirm", "none")
	if !inStrs(confV, confirmsList) {
		c.v.err("%s: confirm geçersiz (%s)", name, strings.Join(confirmsList, "|"))
	} else {
		confirm = confV.(string)
	}
	minimum := "none"
	hasDestr := false
	for _, e := range effects {
		if e == "destructive" {
			hasDestr = true
		}
	}
	if hasDestr {
		minimum = "type-server-name"
	} else if len(effects) > 0 {
		minimum = "yes-no"
	}
	effective = confirm
	if idx(confirmsList, minimum) > idx(confirmsList, confirm) {
		effective = minimum
	}
	return confirm, effective
}

func (c *vctx) actionWarnings(name string, ao *obj) []any {
	var warns []any
	if wl, ok := asList(ao.getDef("warnings", []any{})); !ok || len(wl) > 20 {
		c.v.err("%s: warnings liste olmalı", name)
	} else {
		warns = wl
	}
	for _, w := range warns {
		c.v.textOK(w, name+": warning", 500)
	}
	return warns
}

// actionLines: eylemin düz satır çıktısı (hata üretmez).
func (c *vctx) actionLines(name string, ao *obj, cmd string, effects []string, live bool, confirm, effective string, warns []any) {
	add := func(s string) { c.actLines = append(c.actLines, s) }
	add("action=" + name)
	add("action." + name + ".cmd=" + cmd)
	add("action." + name + ".effects=" + strings.Join(effects, ","))
	add("action." + name + ".sudo=" + yesNo(ao.get("requires_sudo") == true))
	add("action." + name + ".interactive=" + yesNo(ao.get("interactive") == true))
	if live { // yalnız bildirilmişse: eski bildirimlerin çıktısı değişmez
		add("action." + name + ".terminal=yes")
	}
	if ao.get("fresh_login") == true {
		add("action." + name + ".fresh_login=yes")
	}
	if s, ok := asStr(ao.get("secret_input")); ok {
		add("action." + name + ".secret_input=" + s)
	}
	add("action." + name + ".confirm=" + effective)
	add("action." + name + ".confirm_raised=" + yesNo(effective != confirm))
	add(fmt.Sprintf("action.%s.warnings=%d", name, len(warns)))
	if pl, ok := asList(ao.get("platforms")); ok && len(pl) > 0 {
		allStr := true
		var ps []string
		for _, x := range pl {
			s, ok := asStr(x)
			if !ok {
				allStr = false
				break
			}
			ps = append(ps, s)
		}
		if allStr {
			add("action." + name + ".platforms=" + strings.Join(ps, ","))
		}
	}
	for _, w := range warns {
		if s, ok := asStr(w); ok {
			add("action." + name + ".warning=" + s)
		}
	}
}

// actionOutputs: outputs bloğu (dir_var, format/keys/prefix, summary, findings).
func (c *vctx) actionOutputs(name string, ao *obj) {
	v := c.v
	if ao.get("outputs") == nil {
		return
	}
	outs, ok := asObj(ao.get("outputs"))
	if !ok {
		v.err("%s: outputs nesne olmalı", name)
		return
	}
	dv := outs.get("dir_var")
	if dv != nil && c.runner == "script" {
		v.err("%s: outputs.dir_var script runner'da desteklenmez (betik sunucuda çalışır; sonuç SSHPOCKET_RESULT satırıyla gelir)", name)
	} else if dv != nil {
		dvs, isS := asStr(dv)
		if !isS || c.decl[dvs] != "path" {
			v.err("%s: outputs.dir_var 'path' türünde bildirilmiş bir değişken olmalı", name)
		} else {
			c.actLines = append(c.actLines, "action."+name+".outputs.dir_var="+dvs)
		}
	}
	if fmtV := outs.get("format"); fmtV != nil {
		c.outputsFormat(name, outs, fmtV)
	} else if outs.has("keys") || outs.has("prefix") {
		v.err("%s: outputs.keys/prefix için outputs.format gerekir", name)
	}
	if outs.has("summary") {
		v.textOK(outs.get("summary"), name+": outputs.summary", 500)
	}
	if outs.has("findings") {
		fs, ok := asStr(outs.get("findings"))
		if !(ok && reFindings.MatchString(fs) && !strings.Contains(fs, "..")) {
			v.err("%s: outputs.findings düz dosya adı olmalı (.tsv; '/' yok; en çok 64 karakter)", name)
		} else {
			c.actLines = append(c.actLines, "action."+name+".outputs.findings="+fs)
		}
	}
}

// outputsFormat: outputs.format (yalnız keyvalue-line), keys ve prefix.
func (c *vctx) outputsFormat(name string, outs *obj, fmtV any) {
	v := c.v
	if fmtV != "keyvalue-line" {
		v.err("%s: outputs.format yalnızca 'keyvalue-line' olabilir", name)
		return
	}
	okeys, ok := asList(outs.get("keys"))
	keysOK := ok && len(okeys) > 0 && len(okeys) <= 20
	seenK := map[string]bool{}
	var ks []string
	if keysOK {
		for _, k := range okeys {
			s, ok := asStr(k)
			if !ok || !reOutKey.MatchString(s) {
				keysOK = false
				break
			}
			seenK[s] = true
			ks = append(ks, s)
		}
		if keysOK && len(seenK) != len(okeys) {
			keysOK = false
		}
	}
	if !keysOK {
		v.err("%s: outputs.keys geçersiz (küçük harf/rakam/_ ; en çok 20, yinelenmez)", name)
	} else {
		c.actLines = append(c.actLines, "action."+name+".outputs.keys="+strings.Join(ks, ","))
	}
	want := "SSHPOCKET_RESULT " + pyStr(c.d.get("id")) + "." + name
	if outs.has("prefix") && outs.get("prefix") != want {
		v.err("%s: outputs.prefix '%s' olmalı (KeyLab türetir; paketteki farklıysa reddedilir)", name, want)
	}
	c.actLines = append(c.actLines, "action."+name+".outputs.format=keyvalue-line")
}

// checkActionRequires: requires var olan eylemlere, kendine ve döngüsüz; platform uyumu.
func (c *vctx) checkActionRequires() {
	v, actions := c.v, c.actions
	graph := map[string][]string{}
	var graphOrder []string
	for _, name := range actions.keys {
		ao, ok := asObj(actions.get(name))
		if !ok {
			continue
		}
		reqL, ok := asList(ao.getDef("requires", []any{}))
		allStr := ok
		if ok {
			for _, r := range reqL {
				if !isStr(r) {
					allStr = false
				}
			}
		}
		if !ok || !allStr {
			v.err("%s: requires liste olmalı", name)
			continue
		}
		var known []string
		for _, r := range reqL {
			rs := r.(string)
			if !actions.has(rs) {
				v.err("%s: requires bilinmeyen eylem: %s", name, rs)
			}
			if rs == name {
				v.err("%s: requires kendini gösteremez", name)
			}
			if actions.has(rs) {
				known = append(known, rs)
			}
		}
		graph[name] = known
		graphOrder = append(graphOrder, name)
		c.checkRequiresPlatforms(name, ao, known)
		c.actLines = append(c.actLines, "action."+name+".requires="+strings.Join(known, ","))
	}
	if hasCycle(graph, graphOrder) {
		v.err("requires döngüsü var")
	}
}

// checkRequiresPlatforms: ön koşul eylemi, bu eylemin platformlarının hepsinde bulunmalı.
func (c *vctx) checkRequiresPlatforms(name string, ao *obj, known []string) {
	mine := ao.get("platforms")
	for _, r := range known {
		ro, rok := asObj(c.actions.get(r))
		var theirs any
		if rok {
			theirs = ro.get("platforms")
		}
		tl, ok := asList(theirs)
		if !ok {
			continue
		}
		ml, mok := asList(mine)
		bad := !mok
		if mok {
			for _, x := range ml {
				if !listHas(tl, x) {
					bad = true
				}
			}
		}
		if bad {
			c.v.err("%s: requires %s, ama %s bu eylemin platformlarının hepsinde yok", name, r, r)
		}
	}
}

// --- değişkenler ---

func (c *vctx) checkVars() {
	v := c.v
	c.seenVars = map[string]bool{}
	c.varSpecs = map[string]varSpec{}
	varsL, ok := asList(c.d.getDef("vars", []any{}))
	if !ok {
		v.err("vars liste olmalı")
		varsL = nil
	}
	for _, vv := range varsL {
		c.checkVar(vv)
	}
}

func (c *vctx) checkVar(vv any) {
	v := c.v
	typed := 1
	var vo *obj
	if s, ok := asStr(vv); ok { // eski biçim: yalnızca ad
		vo = newObj()
		vo.set("name", s)
		vo.set("type", "string")
		typed = 0
	} else if o, ok := asObj(vv); ok {
		vo = o
	}
	var n string
	nameOK := false
	if vo != nil {
		if s, ok := asStr(vo.get("name")); ok && reName.MatchString(s) {
			n = s
			nameOK = true
		}
	}
	if !nameOK {
		v.err("vars: değişken adı geçersiz")
		return
	}
	if c.seenVars[n] {
		v.err("vars: yinelenen değişken: %s", n)
	}
	c.seenVars[n] = true
	tV := vo.getDef("type", "string")
	if !varTypeOK(tV) {
		v.err("%s: değişken türü geçersiz", n)
		return
	}
	t := tV.(string)
	if vo.has("required") && !isBoolV(vo.get("required")) {
		v.err("%s: required bool olmalı", n)
	}
	if vo.has("group") {
		g, ok := asStr(vo.get("group"))
		if !ok || strings.TrimSpace(g) == "" || pyLen(g) > 40 || reTextBad.MatchString(g) {
			v.err("%s: group 1-40 karakterlik düz metin olmalı", n)
		}
	}
	if vo.has("platforms") {
		if !platformListOK(vo.get("platforms"), false) {
			v.err("%s: platforms 1-10 küçük harfli kimlikten oluşan liste olmalı", n)
		}
	}
	if vo.has("description") {
		v.textOK(vo.get("description"), n+": description", varDescMax)
	}
	switch t {
	case "enum":
		c.checkEnumVar(n, vo)
	case "int":
		c.checkIntVar(n, vo)
	case "bool":
		c.checkBoolVar(n, vo)
	}
	c.varSpecs[n] = varSpec{t, vo}
	c.varLines = append(c.varLines, fmt.Sprintf("var=%s:%s:%s:%d", n, t, yesNo(vo.get("required") == true), typed))
}

func (c *vctx) checkEnumVar(n string, vo *obj) {
	vals, ok := asList(vo.get("values"))
	bad := !ok || len(vals) == 0
	if !bad {
		for _, x := range vals {
			s, ok := asStr(x)
			if !ok || reTextBad.MatchString(s) {
				bad = true
			}
		}
	}
	if bad {
		c.v.err("%s: enum için values gerekir", n)
	}
}

func (c *vctx) checkIntVar(n string, vo *obj) {
	v := c.v
	lo, hi := vo.get("min"), vo.get("max")
	if lo != nil && !isInt(lo) {
		v.err("%s: min tamsayı olmalı", n)
	}
	if hi != nil && !isInt(hi) {
		v.err("%s: max tamsayı olmalı", n)
	}
	loN, loOK := asInt(lo)
	hiN, hiOK := asInt(hi)
	if loOK && hiOK && loN > hiN {
		v.err("%s: min > max", n)
	}
	if dv := vo.get("default"); dv != nil {
		dn, dok := asInt(dv)
		if !dok || (loOK && dn < loN) || (hiOK && dn > hiN) {
			v.err("%s: default türü/aralığı geçersiz", n)
		}
	}
}

func (c *vctx) checkBoolVar(n string, vo *obj) {
	if vo.has("default") && !isBoolV(vo.get("default")) {
		c.v.err("%s: bool default geçersiz", n)
	}
	if vo.has("warn_if") && !isBoolV(vo.get("warn_if")) {
		c.v.err("%s: warn_if bool olmalı", n)
	}
}

// --- platform_var ---

func (c *vctx) checkPlatformVar() {
	if !c.d.has("platform_var") {
		return
	}
	pv, ok := asStr(c.d.get("platform_var"))
	sp, found := c.varSpecs[pv]
	if !ok || !found || (sp.typ != "string" && sp.typ != "enum") {
		c.v.err("platform_var tanımlı bir string/enum değişkenin adı olmalı")
	}
}

// --- eylem düzeyi sabit değişkenler (action.set) ---

func (c *vctx) checkActionSet() {
	v, actions := c.v, c.actions
	for _, name := range actions.keys {
		ao, ok := asObj(actions.get(name))
		if !ok || !ao.has("set") {
			continue
		}
		sv, ok := asObj(ao.get("set"))
		if !ok || sv.len() == 0 || sv.len() > 8 {
			v.err("%s: set boş olmayan (en çok 8) nesne olmalı", name)
			continue
		}
		var dirVar any
		if oo, ok := asObj(ao.get("outputs")); ok {
			dirVar = oo.get("dir_var")
		}
		keys := append([]string(nil), sv.keys...)
		sort.Strings(keys)
		for _, k := range keys {
			val := sv.get(k)
			sp, found := c.varSpecs[k]
			if !found {
				v.err("%s: set bilinmeyen değişken: %s", name, k)
				continue
			}
			if ds, ok := asStr(dirVar); ok && k == ds {
				v.err("%s: set, outputs.dir_var değişkenini (%s) ezemez", name, k)
				continue
			}
			if !setValueOK(sp, val) {
				v.err("%s: set %s için geçersiz değer/tür (yalnızca bool, int, enum, string, path; liste yok)", name, k)
				continue
			}
			c.actLines = append(c.actLines, "action."+name+".set="+k+"="+valText(val))
		}
	}
}

// setValueOK: set değerinin değişken türüne (ve int aralığına / enum değerlerine) uyup uymadığı.
func setValueOK(sp varSpec, val any) bool {
	switch sp.typ {
	case "bool":
		return isBoolV(val)
	case "int":
		n, ok := asInt(val)
		if !ok {
			return false
		}
		if lo, ok := asInt(sp.v.get("min")); ok && n < lo {
			return false
		}
		if hi, ok := asInt(sp.v.get("max")); ok && n > hi {
			return false
		}
		return true
	case "enum":
		if s, ok := asStr(val); ok {
			if vl, ok := asList(sp.v.getDef("values", []any{})); ok && listHas(vl, s) {
				return true
			}
		}
		return false
	case "string", "path":
		return scalarStrOK(val)
	}
	return false
}

// --- platform seçimi ve eylem düzeyi zorunlu değişkenler ---

func (c *vctx) checkPlatformSelection() {
	if s, ok := asStr(c.d.get("platform_var")); ok {
		if _, found := c.varSpecs[s]; found {
			c.platLines = append(c.platLines, "platform_var="+s)
		}
	}
	c.checkRequiresVars()
	c.checkWhenVars()
	c.checkRiskVars()
	c.checkAskAfterPreview()
	c.checkConfirmInApp()
	c.checkOnboardingVars()
	c.checkPlatformChoices()
}

// declared: n, tanımlı bir değişken adı mı (ve want verilmişse türü uygun mu).
func (c *vctx) declared(n any, what string, want ...string) bool {
	s, ok := asStr(n)
	sp, found := c.varSpecs[s]
	if !ok || !found {
		nm := "?"
		if ok {
			nm = s
		}
		c.v.err("%s: tanımlı bir değişken adı olmalı (%s)", what, nm)
		return false
	}
	if len(want) > 0 && idx(want, sp.typ) < 0 {
		c.v.err("%s: %s için tür %s olmalı", what, s, strings.Join(want, "/"))
		return false
	}
	return true
}

func (c *vctx) scalarOK(n string, val any) bool {
	sp := c.varSpecs[n]
	switch sp.typ {
	case "bool":
		return isBoolV(val)
	case "enum":
		if s, ok := asStr(val); ok {
			if vl, ok := asList(sp.v.getDef("values", []any{})); ok {
				return listHas(vl, s)
			}
		}
		return false
	case "string", "path":
		return scalarStrOK(val)
	}
	return false
}

func (c *vctx) checkRequiresVars() {
	v, actions := c.v, c.actions
	for _, name := range actions.keys {
		ao, ok := asObj(actions.get(name))
		if !ok || !ao.has("requires_vars") {
			continue
		}
		rv, ok := asList(ao.get("requires_vars"))
		if !ok || len(rv) == 0 || len(rv) > 8 || len(uniqStr(rv)) != len(rv) {
			v.err("%s: requires_vars 1-8 benzersiz değişken adından oluşan liste olmalı", name)
			continue
		}
		allOK := true
		for _, n := range rv { // Python all(): ilk başarısızlıkta durur
			if !c.declared(n, name+": requires_vars") {
				allOK = false
				break
			}
		}
		if allOK {
			var ns []string
			for _, n := range rv {
				ns = append(ns, n.(string))
			}
			c.actLines = append(c.actLines, "action."+name+".requires_vars="+strings.Join(ns, ","))
		}
	}
}

// checkWhenVars: when_var, eylemi kart akışında koşula bağlayan bool değişkendir (akış dışında etkisi yoktur).
func (c *vctx) checkWhenVars() {
	for _, name := range c.actions.keys {
		if ao, ok := asObj(c.actions.get(name)); ok && ao.has("when_var") && c.declared(ao.get("when_var"), name+": when_var", "bool") {
			c.actLines = append(c.actLines, "action."+name+".when_var="+ao.get("when_var").(string))
		}
	}
}

// checkRiskVars: risk_vars, eylemde riskli değeri (warn_if) ayrıca sorulacak değişkenlerdir. Boş liste: hiçbiri. Alan yoksa paketin hepsi sorulur;
// bu yüzden bildirildiği boş listede de satırdan anlaşılır.
func (c *vctx) checkRiskVars() {
	for _, name := range c.actions.keys {
		ao, ok := asObj(c.actions.get(name))
		if !ok || !ao.has("risk_vars") {
			continue
		}
		rv, ok := asList(ao.get("risk_vars"))
		if !ok || len(rv) > 32 || len(uniqStr(rv)) != len(rv) {
			c.v.err("%s: risk_vars en çok 32 benzersiz değişken adından oluşan liste olmalı", name)
			continue
		}
		names, valid := []string{}, true
		for _, n := range rv {
			if valid = c.declared(n, name+": risk_vars"); !valid {
				break
			}
			names = append(names, n.(string))
		}
		if valid {
			c.actLines = append(c.actLines, "action."+name+".risk_vars="+strings.Join(names, ","))
		}
	}
}

// checkAskAfterPreview: ask_after_preview, bir ayar kartının düğmesinden koşulsa bile önizlemeden sonra e/h sorulan eylemdir (ör. kartın
// kendi ayarından fazlasını uygulayan eylem).
func (c *vctx) checkAskAfterPreview() {
	for _, name := range c.actions.keys {
		ao, ok := asObj(c.actions.get(name))
		if !ok || !ao.has("ask_after_preview") {
			continue
		}
		on, ok := ao.get("ask_after_preview").(bool)
		req, _ := asList(ao.get("requires"))
		switch {
		case !ok:
			c.v.err("%s: ask_after_preview true ya da false olmalı", name)
		case on && (ao.get("confirm") != "yes-no" || len(req) == 0):
			c.v.err("%s: ask_after_preview için confirm: yes-no ve önizleme (requires) gerekir", name)
		case on:
			c.actLines = append(c.actLines, "action."+name+".ask_after_preview=yes")
		}
	}
}

// checkConfirmInApp: confirm_in_app, e/h onayı KeyLab arayüzündeki düğmeyle verilebilen eylemdir (`keylab run -approved`). Yıkıcı eylemin onayı
// type-server-name olduğundan burada reddedilir.
func (c *vctx) checkConfirmInApp() {
	for _, name := range c.actions.keys {
		ao, ok := asObj(c.actions.get(name))
		if !ok || !ao.has("confirm_in_app") {
			continue
		}
		on, ok := ao.get("confirm_in_app").(bool)
		switch {
		case !ok:
			c.v.err("%s: confirm_in_app true ya da false olmalı", name)
		case on && destructive(ao):
			c.v.err("%s: confirm_in_app yıkıcı eylemde kullanılamaz", name)
		case on && ao.get("confirm") != "yes-no":
			c.v.err("%s: confirm_in_app için confirm: yes-no gerekir", name)
		case on:
			c.actLines = append(c.actLines, "action."+name+".confirm_in_app=yes")
		}
	}
}

func destructive(action *obj) bool {
	effects, _ := action.get("effects").([]any)
	return slices.Contains(effects, any("destructive"))
}

func (c *vctx) checkOnboardingVars() {
	d, v := c.d, c.v
	if d.get("onboarding_vars") == nil {
		return
	}
	ob, ok := asList(d.get("onboarding_vars"))
	if !ok || len(ob) > 8 || len(uniqStr(ob)) != len(ob) {
		v.err("onboarding_vars en çok 8 benzersiz değişken adından oluşan liste olmalı")
		return
	}
	for _, n := range ob {
		if c.declared(n, "onboarding_vars") {
			s := n.(string)
			if c.varSpecs[s].v.has("warn_if") {
				v.err("onboarding_vars: %s riskli değer (warn_if) taşıyor; sunucu eklerken sorulamaz", s)
			} else {
				c.platLines = append(c.platLines, "onboarding_var="+s)
			}
		}
	}
}

func (c *vctx) checkPlatformChoices() {
	d, v := c.d, c.v
	if d.get("platform_choices") == nil {
		return
	}
	pc, ok := asList(d.get("platform_choices"))
	if !ok || len(pc) == 0 || len(pc) > 10 {
		v.err("platform_choices 1-10 öğeli liste olmalı")
		pc = nil
	}
	seenIDs := map[string]bool{}
	for i, cv := range pc {
		c.checkPlatformChoice(i, cv, seenIDs)
	}
}

func (c *vctx) checkPlatformChoice(i int, cv any, seenIDs map[string]bool) {
	v := c.v
	w := fmt.Sprintf("platform_choices[%d]", i)
	ch, ok := asObj(cv)
	var cid string
	idOK := false
	if ok {
		if s, ok := asStr(ch.get("id")); ok && rePlatform.MatchString(s) && !seenIDs[s] {
			cid, idOK = s, true
		}
	}
	if !idOK {
		v.err("%s: id benzersiz, küçük harfli kimlik olmalı", w)
		return
	}
	seenIDs[cid] = true
	label, lok := asStr(ch.get("label"))
	if !lok || strings.TrimSpace(label) == "" || pyLen(label) > 60 || reTextBad.MatchString(label) {
		v.err("%s: label 1-60 karakterlik düz metin olmalı", w)
		return
	}
	if ch.has("description") {
		v.textOK(ch.get("description"), w+": description", varDescMax)
	}
	if ch.has("auto_detect") && !isBoolV(ch.get("auto_detect")) {
		v.err("%s: auto_detect bool olmalı", w)
	}
	c.platLines = append(c.platLines, "platform_choice="+cid)
	c.platLines = append(c.platLines, "platform_choice."+cid+".label="+label)
	if ds, ok := asStr(ch.get("description")); ok && ds != "" {
		c.platLines = append(c.platLines, "platform_choice."+cid+".description="+ds)
	}
	c.platLines = append(c.platLines, "platform_choice."+cid+".auto_detect="+yesNo(ch.get("auto_detect") != false))
	for _, kt := range [][2]string{{"defaults", "default"}, {"apply_vars", "apply_var"}} {
		c.checkChoiceVars(w, cid, ch, kt[0], kt[1])
	}
	c.checkChoiceWarnings(w, cid, ch)
}

// checkChoiceVars: bir platform seçeneğinin defaults/apply_vars sözlüğü.
func (c *vctx) checkChoiceVars(w, cid string, ch *obj, key, tag string) {
	v := c.v
	dvv := ch.get(key)
	if dvv == nil {
		return
	}
	dv, ok := asObj(dvv)
	if !ok || dv.len() > 8 {
		v.err("%s: %s en çok 8 değişkenli nesne olmalı (boş nesne kabul edilir)", w, key)
		return
	}
	keys := append([]string(nil), dv.keys...)
	sort.Strings(keys)
	for _, k := range keys {
		if !c.declared(k, w+": "+key) {
			continue
		}
		sp := c.varSpecs[k]
		if sp.v.has("warn_if") && key == "defaults" {
			v.err("%s: defaults %s riskli değer (warn_if) taşıyan değişkeni yazamaz", w, k)
		} else if key == "apply_vars" && sp.typ != "bool" && sp.typ != "enum" {
			v.err("%s: apply_vars %s için tür bool/enum olmalı", w, k)
		} else if !c.scalarOK(k, dv.get(k)) {
			v.err("%s: %s %s için geçersiz değer/tür", w, key, k)
		} else {
			c.platLines = append(c.platLines, "platform_choice."+cid+"."+tag+"="+k+"="+valText(dv.get(k)))
		}
	}
}

func (c *vctx) checkChoiceWarnings(w, cid string, ch *obj) {
	v := c.v
	aw := ch.get("apply_warnings")
	if truthy(ch.get("apply_vars")) && (!isListV(aw) || len(aw.([]any)) == 0 || len(aw.([]any)) > 10) {
		v.err("%s: apply_vars doluysa apply_warnings (1-10 metin) zorunlu", w)
	} else if aw != nil {
		al, ok := asList(aw)
		if !ok || len(al) > 10 {
			v.err("%s: apply_warnings liste olmalı", w)
			return
		}
		for _, t := range al {
			if v.textOK(t, w+": apply_warnings", 500) {
				c.platLines = append(c.platLines, "platform_choice."+cid+".apply_warning="+t.(string))
			}
		}
	}
}

// --- invoke.append ---

func (c *vctx) checkInvoke() {
	v, d := c.v, c.d
	invV := d.getDef("invoke", newObj())
	if c.runner == "script" && (truthy(invV) || d.get("inventory_group") != nil) {
		v.err("invoke ve inventory_group yalnızca ansible runner içindir")
		invV = newObj()
	}
	var app []any
	if io, ok := asObj(invV); ok {
		if al, ok := asList(io.getDef("append", []any{})); ok {
			app = al
		} else {
			v.err("invoke.append liste olmalı")
		}
	} else {
		v.err("invoke.append liste olmalı")
	}
	for i, ev := range app {
		e, ok := asObj(ev)
		arg, aok := "", false
		if ok {
			arg, aok = asStr(e.get("arg"))
		}
		if !ok || !aok || !strings.HasPrefix(arg, "-") || reCmdBad.MatchString(arg) || strings.Contains(arg, " ") {
			v.err("invoke.append[%d]: arg geçersiz", i)
			continue
		}
		val := e.get("value")
		valS := ""
		if val != nil {
			s, ok := asStr(val)
			if !ok || !reValue.MatchString(s) {
				v.err("invoke.append[%d]: value geçersiz", i)
				continue
			}
			valS = s
		}
		for _, k := range []string{"required", "interactive"} {
			if e.has(k) && !isBoolV(e.get(k)) {
				v.err("invoke.append[%d]: %s bool olmalı", i, k)
			}
		}
		c.invLines = append(c.invLines, "invoke="+arg+"|"+valS+"|"+yesNo(e.get("required") == true)+"|"+yesNo(e.get("interactive") == true))
	}
}

// --- items: yazılım kataloğu (S2) ---

func (c *vctx) checkItems() {
	v, d := c.v, c.d
	if d.get("items") == nil {
		if d.has("item_var") || d.has("mode_var") {
			v.err("item_var/mode_var yalnızca items ile birlikte kullanılır")
		}
		return
	}
	its, ok := asList(d.get("items"))
	if !ok || len(its) < 1 || len(its) > 30 {
		v.err("items 1-30 öğeli liste olmalı")
		its = nil
	}
	iv, mv := d.get("item_var"), d.get("mode_var")
	ivS, ivOK := asStr(iv)
	if sp, f := c.varSpecs[ivS]; !(ivOK && f && (sp.typ == "string" || sp.typ == "enum")) {
		v.err("items için item_var tanımlı bir string/enum değişkenin adı olmalı")
		ivS = ""
	}
	mvS := ""
	if mv != nil {
		s, ok := asStr(mv)
		sp, f := c.varSpecs[s]
		if !(ok && f && (sp.typ == "string" || sp.typ == "enum") && s != ivS) {
			v.err("mode_var tanımlı, item_var'dan farklı bir string/enum değişkenin adı olmalı")
		} else {
			mvS = s
		}
	}
	if ivS != "" {
		c.itemLines = append(c.itemLines, "item_var="+ivS)
	}
	if mvS != "" {
		c.itemLines = append(c.itemLines, "mode_var="+mvS)
	}
	seenItems := map[string]bool{}
	for i, itv := range its {
		c.checkItem(i, itv, ivS, mvS, seenItems)
	}
}

func (c *vctx) checkItem(i int, itv any, ivS, mvS string, seenItems map[string]bool) {
	v := c.v
	w := fmt.Sprintf("items[%d]", i)
	it, ok := asObj(itv)
	if !ok {
		v.err("%s nesne olmalı", w)
		return
	}
	for _, k := range it.keys {
		switch k {
		case "id", "label", "description", "modes", "actions", "params":
		default:
			v.err("%s: bilinmeyen alan: %s", w, k)
		}
	}
	iid, iidOK := asStr(it.get("id"))
	if !(iidOK && reItem.MatchString(iid)) || seenItems[iid] {
		v.err("%s: id geçersiz ya da yinelenmiş", w)
		return
	}
	seenItems[iid] = true
	if ivS != "" && c.varSpecs[ivS].typ == "enum" {
		if vl, ok := asList(c.varSpecs[ivS].v.getDef("values", []any{})); !ok || !listHas(vl, iid) {
			v.err("%s: %s, item_var enum değerlerinde yok", w, iid)
		}
	}
	if v.textOK(it.get("label"), w+".label", 60) {
		c.itemLines = append(c.itemLines, "item="+iid+"|"+it.get("label").(string))
	}
	if it.has("description") && v.textOK(it.get("description"), w+".description", 500) {
		c.itemLines = append(c.itemLines, "item."+iid+".description="+it.get("description").(string))
	}
	if it.get("modes") != nil {
		c.checkItemModes(w, iid, it, mvS)
	}
	if it.get("actions") != nil {
		c.checkItemActions(w, iid, it)
	}
	if it.get("params") != nil {
		c.checkItemParams(w, iid, it)
	}
}

func (c *vctx) checkItemModes(w, iid string, it *obj, mvS string) {
	v := c.v
	modes, ok := asList(it.get("modes"))
	mOK := ok && len(modes) >= 1 && len(modes) <= 5
	if mOK {
		for _, m := range modes {
			if s, ok := asStr(m); !ok || !reItem.MatchString(s) {
				mOK = false
			}
		}
		if mOK && len(uniqStr(modes)) != len(modes) {
			mOK = false
		}
	}
	if !mOK {
		v.err("%s: modes 1-5 benzersiz küçük harfli kimlik olmalı", w)
		return
	}
	if mvS == "" {
		v.err("%s: modes için mode_var gerekir", w)
		return
	}
	if c.varSpecs[mvS].typ == "enum" {
		vl, _ := asList(c.varSpecs[mvS].v.getDef("values", []any{}))
		for _, m := range modes {
			if !listHas(vl, m) {
				v.err("%s: mod %s, mode_var enum değerlerinde yok", w, m.(string))
			}
		}
	}
	var ms []string
	for _, m := range modes {
		ms = append(ms, m.(string))
	}
	c.itemLines = append(c.itemLines, "item."+iid+".modes="+strings.Join(ms, ","))
}

func (c *vctx) checkItemActions(w, iid string, it *obj) {
	v := c.v
	acts, ok := asList(it.get("actions"))
	aOK := ok && len(acts) > 0
	if aOK {
		for _, a := range acts {
			if s, ok := asStr(a); !ok || !c.actions.has(s) {
				aOK = false
			}
		}
	}
	if !aOK {
		v.err("%s: actions boş olmayan, tanımlı eylem adları listesi olmalı", w)
		return
	}
	var as []string
	for _, a := range acts {
		as = append(as, a.(string))
	}
	for _, a := range as {
		if ao, ok := asObj(c.actions.get(a)); ok {
			if rl, ok := asList(ao.get("requires")); ok {
				for _, r := range rl {
					if !listHas(acts, r) {
						v.err("%s: %s eyleminin ön koşulu %s da actions içinde olmalı", w, a, pyStr(r))
					}
				}
			}
		}
	}
	c.itemLines = append(c.itemLines, "item."+iid+".actions="+strings.Join(as, ","))
}

func (c *vctx) checkItemParams(w, iid string, it *obj) {
	prm, ok := asList(it.get("params"))
	pOK := ok && len(prm) <= 12
	if pOK {
		for _, x := range prm {
			if s, ok := asStr(x); !ok {
				pOK = false
			} else if _, f := c.varSpecs[s]; !f {
				pOK = false
			}
		}
	}
	if !pOK {
		c.v.err("%s: params en çok 12 tanımlı değişken adı olmalı", w)
		return
	}
	var ps []string
	for _, x := range prm {
		ps = append(ps, x.(string))
	}
	c.itemLines = append(c.itemLines, "item."+iid+".params="+strings.Join(ps, ","))
}

// --- menu ---

func (c *vctx) checkMenu() {
	v, d := c.v, c.d
	if d.get("menu") == nil {
		return
	}
	mn, ok := asObj(d.get("menu"))
	if !ok {
		v.err("menu nesne olmalı")
		return
	}
	for _, k := range mn.keys {
		switch k {
		case "category", "title", "order":
		default:
			v.err("menu: bilinmeyen alan: %s", k)
		}
	}
	cat := mn.getDef("category", "paketler")
	if !inStrs(cat, menuCats) {
		v.err("menu.category şunlardan biri olmalı: %s", strings.Join(menuCats, ", "))
	} else {
		c.menuLines = append(c.menuLines, "menu.category="+cat.(string))
	}
	if mn.has("title") {
		if v.textOK(mn.get("title"), "menu.title", 60) {
			c.menuLines = append(c.menuLines, "menu.title="+mn.get("title").(string))
		}
	}
	if mn.has("order") {
		o, ok := asInt(mn.get("order"))
		if !ok || o < 0 || o > 999 {
			v.err("menu.order 0-999 arası tamsayı olmalı")
		} else {
			c.menuLines = append(c.menuLines, fmt.Sprintf("menu.order=%d", o))
		}
	}
}
