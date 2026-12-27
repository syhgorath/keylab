//go:build !windows

package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"keylab/internal/manifest"
	"keylab/internal/servers"
)

const flowPkg = `{
 "id":"demo","version":"0.1.0","sshpocket_api":1,"runner":"ansible","inventory_group":"demo","name":"Demo","description":"d",
 "profiles":[{"id":"ubuntu-26.04","status":"supported"}],
 "requires":{"control":{"python":">=3.12","packages":["ansible-core"]},"target":{"python":">=3.9"}},
 "actions":{
  "hazirla":{"cmd":"ansible-playbook playbooks/hazirla.yml","effects":["installs-package"],"confirm":"yes-no","warnings":["w"]},
  "kayit":{"cmd":"scripts/kayit.sh","effects":["changes-config"],"confirm":"yes-no","warnings":["w"],"terminal":true},
  "onizle":{"cmd":"ansible-playbook playbooks/onizle.yml","effects":[],"confirm":"none","warnings":["w"]},
  "uygula":{"cmd":"ansible-playbook playbooks/uygula.yml","effects":["changes-config"],"requires":["onizle"],"confirm":"type-server-name","warnings":["w"],"outputs":{"format":"keyvalue-line","prefix":"SSHPOCKET_RESULT demo.uygula","keys":["pending","totp","remaining_seconds"]}},
  "onayla":{"cmd":"ansible-playbook playbooks/onayla.yml","effects":["changes-config"],"confirm":"yes-no","warnings":["w"],"fresh_login":true},
  "durum":{"cmd":"ansible-playbook playbooks/durum.yml","effects":[],"confirm":"none","warnings":["w"],"outputs":{"format":"keyvalue-line","prefix":"SSHPOCKET_RESULT demo.durum","keys":["totp"]}}
 },
 "vars":[{"name":"demo_totp","type":"bool","default":false,"group":"Erişim","description":"x"}],
 "setting_cards":[{"id":"erisim","label":"Erişim koruması","flow":["hazirla","kayit","onizle","uygula","onayla"]}],
 "settings":[{"id":"totp","card":"erisim","label":"2FA","var":"demo_totp","description":"d","apply_via":["uygula"],"state":{"action":"durum","key":"totp"}}]}`

const flowAnsible = `#!/bin/bash
pb=""; for a in "$@"; do case "$a" in playbooks/*) pb="${a#playbooks/}"; pb="${pb%.yml}" ;; esac; done
echo "$pb" >> "$CHAIN_LOG"
case "$pb" in
uygula) echo "SSHPOCKET_RESULT demo.uygula pending=$FLOW_PENDING totp=yes remaining_seconds=600" ;;
durum) echo "SSHPOCKET_RESULT demo.durum totp=yes" ;;
onayla) echo "SSHPOCKET_RESULT demo.onayla knock=yes" ;;
esac
[ "$pb" = "$CHAIN_FAIL" ] && exit 4
exit 0
`

type flowOpts struct {
	pending, fail, termRC, answer string
	loginErr                      bool
	when                          bool   // terminal adımı demo_totp'ye bağlı
	knock                         bool   // terminal adımı yerine demo_totp'ye bağlı gizli girdili adım; onay adımı knock=yes bildirir
	risky                         bool   // demo_totp=true riskli değer
	vars                          string // değer dosyası
	accepted                      func(bool)
	noLogin                       bool
	edit                          []string // pakete ek değişiklik (eski, yeni)
}

type flowRun struct {
	rc       int
	out      string
	events   []string // ansible adımları, terminal adımı, giriş ve işaretleme olayları sırayla
	recorded []string
}

func flowInfo(t *testing.T, edit ...string) (string, []string) {
	t.Helper()
	flowPkg := strings.NewReplacer(edit...).Replace(flowPkg)
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "scripts"), 0o755)
	os.WriteFile(filepath.Join(dir, "scripts", "kayit.sh"), []byte("echo kayit\n"), 0o755)
	os.WriteFile(filepath.Join(dir, "component.json"), []byte(flowPkg), 0o600)
	info, errs, code := manifest.ValidateFile(filepath.Join(dir, "component.json"), "demo", "0.1.0")
	if code != 0 {
		t.Fatalf("paket geçersiz: %v", errs)
	}
	return dir, info
}

func runFlow(t *testing.T, o flowOpts) flowRun {
	t.Helper()
	w := newWorld(t)
	os.WriteFile(filepath.Join(w.bin, "ansible-playbook"), []byte(flowAnsible), 0o755)
	tools := t.TempDir()
	log := filepath.Join(tools, "events")
	os.WriteFile(filepath.Join(tools, "ssh"), []byte(strings.Replace(termSSH, `*" -tt "*) `, `*" -tt "*) echo terminal >> "$CHAIN_LOG"; `, 1)), 0o755)
	t.Setenv("PATH", tools+":"+os.Getenv("PATH"))
	t.Setenv("TERM_LOG", filepath.Join(tools, "calls"))
	t.Setenv("TERM_UPLOAD", filepath.Join(tools, "upload"))
	t.Setenv("TERM_RC", o.termRC)
	t.Setenv("CHAIN_LOG", log)
	t.Setenv("CHAIN_FAIL", o.fail)
	t.Setenv("FLOW_PENDING", o.pending)
	old := statChar
	statChar = func(f *os.File, ok bool) (bool, error) { return ok && f != nil, nil } // boru, terminalin yerine
	t.Cleanup(func() { statChar = old })
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pr.Close() })
	if o.answer == "" {
		o.answer = "srv"
	}
	fmt.Fprintln(pw, o.answer)
	pw.Close()
	var edit []string
	if o.when {
		edit = []string{`"terminal":true`, `"terminal":true,"when_var":"demo_totp"`}
	}
	if o.risky {
		edit = []string{`"default":false`, `"default":false,"warn_if":true`}
	}
	if o.knock {
		edit = []string{`"terminal":true`, `"requires_sudo":true,"secret_input":"knock_sequence","when_var":"demo_totp"`,
			`"fresh_login":true`, `"fresh_login":true,"outputs":{"format":"keyvalue-line","prefix":"SSHPOCKET_RESULT demo.onayla","keys":["knock"]}`}
		os.WriteFile(filepath.Join(tools, "ssh"), []byte("#!/bin/bash\ncase \"$*\" in *mktemp*) cat >/dev/null; printf /tmp/sshpocket-AbCdEfGh ;; esac\nexit 0\n"), 0o755)
	}
	pkg, info := flowInfo(t, append(edit, o.edit...)...)
	plan, err := ChainPlan(info, "uygula", "", "")
	if err != nil {
		t.Fatal(err)
	}
	note := func(s string) {
		f, _ := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		fmt.Fprintln(f, s)
		f.Close()
	}
	var out bytes.Buffer
	var r flowRun
	ec := &ExecCtx{PkgDir: pkg, BinDir: w.bin, Server: "srv", Host: "10.0.0.5", User: "deploy", Port: "22", Key: w.key, Prefix: "SRV", Profile: "ubuntu-26.04",
		Gates: &Gates{StateDir: t.TempDir()}, KnownHosts: w.known, Stdin: pr, Stdout: &out, Stderr: &out, Ctx: context.Background(),
		MarkTwoFA: func() { note("isaret") }}
	if !o.noLogin {
		ec.FreshLogin = func() (func(bool), error) {
			if o.loginErr {
				note("giris-hata")
				return nil, errors.New("Yeni giriş yapılamadı")
			}
			note("giris")
			return func(ok bool) { note(fmt.Sprintf("bitir:%v", ok)) }, nil
		}
	}
	if o.vars != "" {
		ec.ValuesFile = filepath.Join(tools, "demo.vars")
		os.WriteFile(ec.ValuesFile, []byte(o.vars+"\n"), 0o600)
	}
	ec.KnockAccepted = o.accepted
	ec.Knock = okKnock
	r.rc = ec.runChain(info, "demo", "0.1.0", plan, func(a string, _ ExecResult) { r.recorded = append(r.recorded, a) })
	r.out = out.String()
	if b, err := os.ReadFile(log); err == nil {
		r.events = strings.Fields(string(b))
	}
	return r
}

func TestFlowPlan(t *testing.T) {
	_, info := flowInfo(t)
	c, err := ChainPlan(info, "uygula", "", "")
	if err != nil || !reflect.DeepEqual(c.Flow, []string{"hazirla", "kayit", "onizle", "uygula", "onayla"}) || !reflect.DeepEqual(c.Post, []string{"durum"}) || c.Ask || c.Pre != nil {
		t.Fatalf("%+v %v", c, err)
	}
	// akıştaki diğer adımlar tek başına akışı başlatmaz
	for _, a := range []string{"hazirla", "kayit", "onayla"} {
		if c, err := ChainPlan(info, a, "", ""); err == nil && c.Flow != nil {
			t.Errorf("%s akış başlatmamalı: %+v", a, c)
		}
	}
	limited := append(append([]string(nil), info...), "action.onayla.platforms=baska")
	if _, err := ChainPlan(limited, "uygula", "generic", ""); err == nil || !strings.Contains(err.Error(), "onayla") {
		t.Fatalf("platforma uymayan adım: %v", err)
	}
}

func TestFlowPendingRunsConfirmOnNewLogin(t *testing.T) {
	r := runFlow(t, flowOpts{pending: "yes"})
	want := []string{"hazirla", "terminal", "onizle", "uygula", "isaret", "giris", "onayla", "bitir:true", "durum"}
	if r.rc != 0 || !reflect.DeepEqual(r.events, want) {
		t.Fatalf("rc=%d olaylar=%v\n%s", r.rc, r.events, r.out)
	}
	if !reflect.DeepEqual(r.recorded, []string{"hazirla", "kayit", "onizle", "uygula", "onayla", "durum"}) {
		t.Fatalf("kayıtlar: %v", r.recorded)
	}
	for _, s := range []string{"kalan süre 600 sn", "Yeni girişle onay: onayla", "Terminal adımı: kayit", "✅ Tamamlandı"} {
		if !strings.Contains(r.out, s) {
			t.Errorf("çıktıda %q yok:\n%s", s, r.out)
		}
	}
}

func TestFlowNothingPendingSkipsConfirm(t *testing.T) {
	r := runFlow(t, flowOpts{pending: "no"})
	want := []string{"hazirla", "terminal", "onizle", "uygula", "durum"}
	if r.rc != 0 || !reflect.DeepEqual(r.events, want) || !strings.Contains(r.out, "adım atlandı") || strings.Contains(r.out, "→ onayla") {
		t.Fatalf("rc=%d olaylar=%v\n%s", r.rc, r.events, r.out)
	}
}

func TestFlowStopsAndExplains(t *testing.T) {
	for name, c := range map[string]struct {
		o       flowOpts
		rc      int
		events  []string
		message string
	}{
		"onay başarısız":  {flowOpts{pending: "yes", fail: "onayla"}, 4, []string{"hazirla", "terminal", "onizle", "uygula", "isaret", "giris", "onayla", "bitir:false"}, "Onaylanmadı"},
		"giriş olmadı":    {flowOpts{pending: "yes", loginErr: true}, 1, []string{"hazirla", "terminal", "onizle", "uygula", "isaret", "giris-hata"}, "Onaylanmadı"},
		"giriş açılamaz":  {flowOpts{pending: "yes", noLogin: true}, 1, []string{"hazirla", "terminal", "onizle", "uygula", "isaret"}, "burada açılamıyor"},
		"kayıt başarısız": {flowOpts{pending: "yes", termRC: "5"}, 5, []string{"hazirla", "terminal"}, "adımında durdu"},
		"yanlış ad":       {flowOpts{pending: "yes", answer: "baska"}, Refused, []string{"hazirla", "terminal", "onizle"}, "adımında durdu"},
	} {
		r := runFlow(t, c.o)
		if r.rc != c.rc || !reflect.DeepEqual(r.events, c.events) || !strings.Contains(r.out, c.message) {
			t.Errorf("%s: rc=%d olaylar=%v\n%s", name, r.rc, r.events, r.out)
		}
	}
}

func TestMarkTwoFA(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "server.env"), []byte("IP=10.0.0.5\nUSER=u\n"), 0o600)
	var out bytes.Buffer
	markTwoFA(d, &out)
	markTwoFA(d, &out)
	b, _ := os.ReadFile(filepath.Join(d, "server.env"))
	if string(b) != "IP=10.0.0.5\nUSER=u\nTWOFA=yes\n" || strings.Count(out.String(), "işaretlendi") != 1 {
		t.Fatalf("%q %q", b, out.String())
	}
	legacy := t.TempDir()
	os.WriteFile(filepath.Join(legacy, ".env"), []byte("SRV_IP=10.0.0.5\n"), 0o600)
	out.Reset()
	markTwoFA(legacy, &out)
	if _, err := os.Stat(filepath.Join(legacy, "server.env")); !os.IsNotExist(err) || !strings.Contains(out.String(), "işaretlenemedi") {
		t.Fatalf("eski biçime dokunulmamalı: %v %q", err, out.String())
	}
}

// Koşullu adım (when_var) yalnız değişkenin birleştirilmiş değeri true iken koşar: varsayılan < değer dosyası < koşuya özel.
func TestStepOn(t *testing.T) {
	pkg := t.TempDir()
	os.WriteFile(filepath.Join(pkg, "component.json"), []byte(strings.Replace(flowPkg, `"terminal":true`, `"terminal":true,"when_var":"demo_totp"`, 1)), 0o600)
	info, errs, code := manifest.ValidateFile(filepath.Join(pkg, "component.json"), "demo", "0.1.0")
	if code != 0 {
		t.Fatal(errs)
	}
	vars := filepath.Join(t.TempDir(), "demo.vars")
	for _, c := range []struct {
		file string
		on   bool
	}{{"", false}, {"demo_totp=true\n", true}, {"demo_totp=false\n", false}} {
		os.WriteFile(vars, []byte(c.file), 0o600)
		ec := &ExecCtx{PkgDir: pkg, ValuesFile: vars}
		if on, err := ec.stepOn(info, "kayit"); err != nil || on != c.on {
			t.Errorf("%+v: %v %v", c, on, err)
		}
		if on, err := ec.stepOn(info, "onizle"); err != nil || !on {
			t.Errorf("koşulsuz adım hep koşar: %v %v", on, err)
		}
	}
	mf := filepath.Join(pkg, "component.json")
	for _, v := range []string{"true", "false"} { // koşuya özel değer dosyadakini ezer
		os.WriteFile(vars, []byte("demo_totp="+map[string]string{"true": "false", "false": "true"}[v]+"\n"), 0o600)
		if on, err := VarOn(mf, vars, map[string]string{"demo_totp": v}, "demo_totp"); err != nil || on != (v == "true") {
			t.Errorf("koşuya özel %s: %v %v", v, on, err)
		}
	}
	os.WriteFile(vars, []byte("demo_totp=belki\n"), 0o600)
	if on, err := (&ExecCtx{PkgDir: pkg, ValuesFile: vars}).stepOn(info, "kayit"); err == nil || on {
		t.Errorf("bozuk değer hata olmalı: %v %v", on, err)
	}
}

func TestFlowSkipsConditionalStep(t *testing.T) {
	for _, c := range []struct {
		vars, want string
		rc         int
	}{
		{"", "hazirla onizle uygula giris onayla bitir:true durum", 0},
		{"demo_totp=true", "hazirla terminal onizle uygula giris onayla bitir:true durum", 0},
		{"demo_totp=belki", "", Refused},
	} {
		r := runFlow(t, flowOpts{pending: "yes", when: true, vars: c.vars})
		got := strings.Join(slices.DeleteFunc(r.events, func(s string) bool { return s == "isaret" }), " ")
		if r.rc != c.rc || got != c.want {
			t.Errorf("%q: %d %s\n%s", c.vars, r.rc, got, r.out)
		}
		if skipped := strings.Contains(r.out, "demo_totp kapalı; adım atlandı"); skipped != (c.vars == "") {
			t.Errorf("%q: atlama iletisi %v", c.vars, skipped)
		}
	}
}

// Eski dizi yalnız sunucunun yenisiyle çalıştığı görülünce unutulur.
func TestKnockAccepted(t *testing.T) {
	for name, c := range map[string]struct {
		rc     int
		result []string
		fresh  bool
		want   bool
	}{
		"onay adımı":              {0, []string{"knock=yes"}, true, true},
		"uygulama, bekleyen yok":  {0, []string{"knock=yes", "pending=no"}, false, true},
		"uygulama, onay bekliyor": {0, []string{"knock=yes", "pending=yes"}, false, false},
		"durum okuması":           {0, []string{"knock=yes"}, false, false},
		"knock kapalı":            {0, []string{"knock=no", "pending=no"}, true, false},
		"başarısız onay":          {1, []string{"knock=yes"}, true, false},
	} {
		called := false
		(&ExecCtx{KnockAccepted: func(bool) { called = true }}).knockAccepted(ExecResult{RC: c.rc, Result: c.result}, c.fresh, true)
		if called != c.want {
			t.Errorf("%s: %v", name, called)
		}
	}
	for _, c := range []struct{ sent, proven, kept, want bool }{{true, false, true, true}, {false, true, true, true}, {false, false, true, false}, {true, true, false, false}} {
		dir := t.TempDir()
		env := "KNOCK=keychain\n"
		if c.kept {
			env += "KNOCK_PREV=keychain\n"
		}
		os.WriteFile(filepath.Join(dir, "server.env"), []byte(env), 0o600)
		said := ""
		(&knockGate{kc: pipedKnock{seq: "1,2"}, dir: dir, prefix: "SRV", proven: c.proven, say: func(f string, _ ...any) { said = f }}).accepted(c.sent)
		if forgotten := said != ""; forgotten != c.want || c.kept && servers.KnockPrevKept(dir) == c.want {
			t.Errorf("%+v: %q", c, said)
		}
	}
}

// Dizi bu koşuda yazıldıysa (sent) zincir bunu onay adımına kadar taşır.
func TestFlowTellsSequenceWasSent(t *testing.T) {
	for _, on := range []bool{true, false} {
		var sent []bool
		r := runFlow(t, flowOpts{pending: "yes", knock: true, answer: "parola\nsrv", vars: fmt.Sprintf("demo_totp=%v", on), accepted: func(s bool) { sent = append(sent, s) }})
		if r.rc != 0 || !reflect.DeepEqual(sent, []bool{on}) {
			t.Errorf("%v: rc=%d %v\n%s", on, r.rc, sent, r.out)
		}
	}
}

// Riskli değer (warn_if) akışta bir kez sorulur; reddedilirse akış durur.
func TestFlowAsksRiskyValueOnce(t *testing.T) {
	r := runFlow(t, flowOpts{pending: "yes", risky: true, vars: "demo_totp=true", answer: "e\nsrv"})
	if n := strings.Count(r.out, "riskli bir değerde"); r.rc != 0 || n != 1 {
		t.Errorf("rc=%d, soru %d kez\n%s", r.rc, n, r.out)
	}
	r = runFlow(t, flowOpts{pending: "yes", risky: true, vars: "demo_totp=true", answer: "h\nsrv"})
	if r.rc != Refused || strings.Contains(strings.Join(r.events, " "), "uygula") {
		t.Errorf("ret akışı durdurmalı: %d %v", r.rc, r.events)
	}
	ec := &ExecCtx{warned: []string{"a"}}
	if got := ec.unasked([]string{"a"}); len(got) != 1 {
		t.Error("zincir dışında her koşu sorar")
	}
}

// risk_vars: eylem yalnız bildirdiği değişkenlerin riskli değerini sorar; bildirmeyen eylem hepsini sorar.
func TestRiskVarsLimitTheQuestion(t *testing.T) {
	warns := []string{"a", "ab", "c"}
	for _, c := range []struct {
		info []string
		want []string
	}{
		{nil, warns},
		{[]string{"action.diger.risk_vars="}, warns},
		{[]string{"action.u.risk_vars="}, nil},
		{[]string{"action.u.risk_vars=ab,yok"}, []string{"ab"}},
	} {
		if got := RiskVars(c.info, "u", warns); !slices.Equal(got, c.want) {
			t.Errorf("%q: %q, istenen %q", c.info, got, c.want)
		}
	}
	// akışta: sıfır soru, sunucu adı onayı yine sorulur
	none := func(cmd string) string { return cmd + `"risk_vars":[],` }
	edit := []string{}
	for _, a := range []string{`"kayit":{`, `"uygula":{`, `"onayla":{`} {
		edit = append(edit, a, none(a))
	}
	r := runFlow(t, flowOpts{pending: "yes", risky: true, vars: "demo_totp=true", answer: "srv", edit: edit})
	if r.rc != 0 || strings.Contains(r.out, "riskli bir değerde") || !strings.Contains(r.out, "sunucu adını yazın") {
		t.Errorf("rc=%d\n%s", r.rc, r.out)
	}
	if r = runFlow(t, flowOpts{pending: "yes", risky: true, vars: "demo_totp=true", answer: "yanlis", edit: edit}); r.rc == 0 || strings.Contains(strings.Join(r.events, " "), "uygula") {
		t.Errorf("yanlış ad uygulamayı durdurmalı: %d %v", r.rc, r.events)
	}
}

// Ayar kendi akışını bildirmişse yalnız onun düğmesi o akışı koşar; kartın ortak düğmesi ve akışsız ayar kartınkini.
func TestChainPlanUsesSettingFlow(t *testing.T) {
	_, info := flowInfo(t, `"apply_via":["uygula"],`, `"apply_via":["uygula"],"flow":["onizle","uygula","onayla"],`,
		`"settings":[`, `"settings":[{"id":"baska","card":"erisim","label":"B","var":"demo_totp","description":"d","apply_via":["uygula"],"state":{"action":"durum","key":"totp"}},`)
	whole := []string{"hazirla", "kayit", "onizle", "uygula", "onayla"}
	for setting, want := range map[string][]string{"totp": {"onizle", "uygula", "onayla"}, "baska": whole, "": whole} {
		c, err := ChainPlan(info, "uygula", "", setting)
		if err != nil || !slices.Equal(c.Flow, want) || !slices.Equal(c.Post, []string{"durum"}) {
			t.Errorf("%q: %v %v %v", setting, c.Flow, c.Post, err)
		}
	}
	for _, c := range [][2]string{{"uygula", "yok"}, {"hazirla", "totp"}} {
		if _, err := ChainPlan(info, c[0], "", c[1]); err == nil || !strings.Contains(err.Error(), "uygulanan bir ayar değil") {
			t.Errorf("%v: %v", c, err)
		}
	}
}
