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
	"strings"
	"testing"

	"keylab/internal/manifest"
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
esac
[ "$pb" = "$CHAIN_FAIL" ] && exit 4
exit 0
`

type flowOpts struct {
	pending, fail, termRC, answer string
	loginErr                      bool
	noLogin                       bool
}

type flowRun struct {
	rc       int
	out      string
	events   []string // ansible adımları, terminal adımı, giriş ve işaretleme olayları sırayla
	recorded []string
}

func flowInfo(t *testing.T) (string, []string) {
	t.Helper()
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
	pkg, info := flowInfo(t)
	plan, err := ChainPlan(info, "uygula", "")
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
	r.rc = ec.runChain(info, "demo", "0.1.0", plan, func(a string, _ ExecResult) { r.recorded = append(r.recorded, a) })
	r.out = out.String()
	if b, err := os.ReadFile(log); err == nil {
		r.events = strings.Fields(string(b))
	}
	return r
}

func TestFlowPlan(t *testing.T) {
	_, info := flowInfo(t)
	c, err := ChainPlan(info, "uygula", "")
	if err != nil || !reflect.DeepEqual(c.Flow, []string{"hazirla", "kayit", "onizle", "uygula", "onayla"}) || !reflect.DeepEqual(c.Post, []string{"durum"}) || c.Ask || c.Pre != nil {
		t.Fatalf("%+v %v", c, err)
	}
	// akıştaki diğer adımlar tek başına akışı başlatmaz
	for _, a := range []string{"hazirla", "kayit", "onayla"} {
		if c, err := ChainPlan(info, a, ""); err == nil && c.Flow != nil {
			t.Errorf("%s akış başlatmamalı: %+v", a, c)
		}
	}
	limited := append(append([]string(nil), info...), "action.onayla.platforms=baska")
	if _, err := ChainPlan(limited, "uygula", "generic"); err == nil || !strings.Contains(err.Error(), "onayla") {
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
