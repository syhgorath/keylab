//go:build !windows

package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"keylab/internal/servers"
)

func TestVMKeys(t *testing.T) {
	a, dir, _ := keyApp(t)
	home, _ := os.UserHomeDir()
	ssh := filepath.Join(home, ".ssh")
	_ = os.MkdirAll(ssh, 0o700)
	own := newKey(t, filepath.Join(dir, "id_ed25519_kvm"))
	good := newKey(t, filepath.Join(ssh, "iyi"))
	newKey(t, filepath.Join(ssh, "pubsuz"))
	_ = os.Remove(filepath.Join(ssh, "pubsuz.pub"))
	b, _ := os.ReadFile(filepath.Join(ssh, "iyi.pub"))
	k, _ := os.ReadFile(filepath.Join(ssh, "iyi")) // aynı anahtarın kopyası bir kez görünür
	_ = os.WriteFile(filepath.Join(ssh, "kopya"), k, 0o600)
	_ = os.WriteFile(filepath.Join(ssh, "kopya.pub"), b, 0o600)
	newKey(t, filepath.Join(ssh, "coklu"))
	_ = os.WriteFile(filepath.Join(ssh, "coklu.pub"), append(b, b...), 0o600)
	s, _ := a.findServerQuiet("kvm")
	ks := a.vmKeys(s)
	if len(ks) != 2 || ks[0].FP != own || ks[1].FP != good {
		t.Fatalf("anahtarlar: %+v", ks)
	}
	for _, k := range ks {
		if len(strings.Fields(k.Public)) != 2 || strings.Contains(k.Public, "deneme") || publicFP(k.Public) != k.FP {
			t.Errorf("açık anahtar: %q", k.Public)
		}
	}
}

func TestProxmoxHandler(t *testing.T) {
	a := termServerApp(t, "kvm")
	get := func(q string) (int, map[string]any) {
		w := httptest.NewRecorder()
		a.proxmoxHandler(w, httptest.NewRequest("GET", "/api/proxmox?server="+q, nil))
		m := map[string]any{}
		_ = json.Unmarshal(w.Body.Bytes(), &m)
		return w.Code, m
	}
	if code, _ := get("../x"); code != 400 {
		t.Errorf("kötü ad: %d", code)
	}
	if code, m := get("kvm"); code != 200 || m["pve"] != nil || m["action"] != "missing" || m["keys"] == nil {
		t.Errorf("okuma yokken: %d %v", code, m)
	}
	d := filepath.Join(a.stateDir, proxmoxPkg, "kvm", "out", "kvm")
	_ = os.MkdirAll(d, 0o700)
	f := filepath.Join(d, "proxmox.json")
	_ = os.WriteFile(f, []byte(`{"schema":1,"next":"105"}`), 0o600)
	if _, m := get("kvm"); m["pve"] == nil || m["pve"].(map[string]any)["next"] != "105" {
		t.Errorf("okuma: %v", m)
	}
	_ = os.WriteFile(f, []byte("baska\n"), 0o600)
	if code, m := get("kvm"); code != 200 || m["error"] == nil {
		t.Errorf("bozuk dosya: %d %v", code, m)
	}
}

// proxmox paketi yalnız Proxmox sunucusunda görünür ve çalışır.
func TestProxmoxPackageOnlyOnProxmox(t *testing.T) {
	a := termServerApp(t, "kvm")
	d := filepath.Join(a.compDir, proxmoxPkg)
	_ = os.MkdirAll(filepath.Join(d, "0.1.0"), 0o700)
	_ = os.WriteFile(filepath.Join(d, "current"), []byte("0.1.0\n"), 0o600)
	_ = os.WriteFile(filepath.Join(d, "0.1.0", "component.json"), []byte(`{"id":"proxmox","version":"0.1.0","runner":"ansible","actions":{
		"power":{"effects":["changes-config"],"confirm":"yes-no","confirm_in_app":true},"delete":{"effects":["destructive"],"confirm":"type-server-name"}}}`), 0o600)
	s, _ := a.findServerQuiet("kvm")
	has := func(s Server) bool {
		return slices.ContainsFunc(a.packageInfos(s), func(p PackageInfo) bool { return p.ID == proxmoxPkg })
	}
	if has(s) {
		t.Error("sıradan sunucuda görünüyor")
	}
	pve, plat := s, s
	pve.OS, plat.Platform = "proxmox", "proxmox-host"
	if !has(pve) || !has(plat) {
		t.Error("Proxmox sunucusunda görünmüyor")
	}
	for _, p := range a.packageInfos(pve) {
		for _, x := range p.Actions {
			if p.ID == proxmoxPkg && x.InApp != (x.ID == "power") {
				t.Errorf("%s: inApp=%v", x.ID, x.InApp)
			}
		}
	}
}

func TestCreateServerWithKey(t *testing.T) {
	a, dir, _ := keyApp(t)
	home, _ := os.UserHomeDir()
	_ = os.MkdirAll(filepath.Join(home, ".ssh"), 0o700)
	own, ext := filepath.Join(dir, "id_ed25519_kvm"), filepath.Join(home, ".ssh", "dis")
	fp, fpExt := newKey(t, own), newKey(t, ext)
	// başka sunucunun klasöründeki anahtar kopyalanır: o sunucu silinse de VM'e girilir
	if code, err := a.createServerWithKey("web1", "192.0.2.7", "ayse", "22", "", own); err != nil {
		t.Fatal(code, err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	s, ok := a.findServerQuiet("web1")
	p := filepath.Join(a.serversDir, "web1", "id_ed25519_web1")
	if !ok || !s.HasKey || s.keyPath != p || describeKey(t.Context(), p).FP != fp {
		t.Fatalf("kopya: %+v", s)
	}
	if st, err := os.Stat(p); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("izin: %v %v", st, err)
	}
	// dışarıdaki anahtarın yalnız yolu yazılır
	if code, err := a.createServerWithKey("web2", "192.0.2.8", "ayse", "22", "", ext); err != nil {
		t.Fatal(code, err)
	}
	if v, _ := servers.Get(filepath.Join(a.serversDir, "web2"), "KEY"); v != "~/.ssh/dis" {
		t.Errorf("KEY: %q", v)
	}
	if s, _ := a.findServerQuiet("web2"); describeKey(t.Context(), s.keyPath).FP != fpExt {
		t.Errorf("dış anahtar: %+v", s)
	}
	// geçersiz anahtar: sunucu hiç oluşmaz
	if code, err := a.createServerWithKey("web3", "192.0.2.9", "ayse", "22", "", "/etc/hosts"); err == nil || code != 400 || !a.serverGone("web3") {
		t.Errorf("geçersiz anahtar: %d %v", code, err)
	}
	// sunucular klasörünün dışına çıkan ad: reddedilir, hiçbir yere anahtar yazılmaz
	for _, bad := range []string{"../disari", "a/b", "..", "/tmp/x"} {
		if code, err := a.createServerWithKey(bad, "192.0.2.9", "ayse", "22", "", ext); err == nil || code != 400 {
			t.Errorf("%q: %d %v", bad, code, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(filepath.Dir(a.serversDir), "disari")); !os.IsNotExist(err) {
		t.Errorf("klasör dışına yazıldı: %v", err)
	}
}

func TestOpenVMKey(t *testing.T) {
	a, dir, _ := keyApp(t)
	for _, c := range []struct {
		server, vm string
		code       int
	}{{"kvm", "", 400}, {"kvm", "../x", 400}, {"kvm", "-f", 400}, {"kvm", "a/b", 400}, {"kvm", "Web", 400}, {"kvm", "a\nb", 400}, {"yok_boyle", "web2", 404}} {
		if _, code, err := a.openVMKey(c.server, c.vm, 24, 80); err == nil || code != c.code {
			t.Errorf("%q %q: %d %v", c.server, c.vm, code, err)
		}
	}
	ts, code, err := a.openVMKey("kvm", "web-2", 24, 80)
	if err != nil {
		t.Fatal(code, err)
	}
	endTask(t, ts)
	for _, prompt := range []string{"Enter passphrase", "Enter same passphrase"} {
		waitOut(t, ts, prompt)
		if ok, err := ts.write([]byte("\n")); err != nil || !ok {
			t.Fatal(ok, err)
		}
	}
	waitDone(t, ts, 15*time.Second)
	p := filepath.Join(dir, "id_ed25519_vm_web-2")
	st, err := os.Stat(p)
	if ts.exit != 0 || ts.Action != "vm_key" || err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("üretilmedi: %d %v %s", ts.exit, err, taskOutput(ts))
	}
	// üretilen anahtar formda seçilebilir; ikinci istek üzerine yazmaz
	s, _ := a.findServerQuiet("kvm")
	ks := a.vmKeys(s)
	if len(ks) == 0 || !strings.HasSuffix(ks[len(ks)-1].Path, "/id_ed25519_vm_web-2") || strings.Contains(ks[len(ks)-1].Public, "web-2") {
		t.Errorf("listede yok: %+v", ks)
	}
	before, _ := os.ReadFile(p)
	if _, code, err := a.openVMKey("kvm", "web-2", 24, 80); err == nil || code != 409 {
		t.Errorf("üzerine yazma: %d %v", code, err)
	}
	if after, _ := os.ReadFile(p); string(after) != string(before) {
		t.Error("anahtar değişti")
	}
}

// Arayüzde verilen onay: yalnız bildirimi izin veren eylemde `-approved` geçer; zincir, öğe ve sunucu göreviyle birlikte gönderilemez.
func TestApprovedTask(t *testing.T) {
	a := batchApp(t)
	writePkg(t, a.compDir, "demo", "0.2.0", `{"id":"demo","version":"0.2.0","sshpocket_api":1,"runner":"ansible","name":"Demo","description":"d",
	 "actions":{"guc":{"cmd":"x","effects":["changes-config"],"confirm":"yes-no","confirm_in_app":true},"yaz":{"cmd":"x","effects":["changes-config"],"confirm":"yes-no"}}}`)
	old := taskProgram
	taskProgram = func(string) string { return "echo" }
	t.Cleanup(func() { taskProgram = old })
	do := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		a.termTaskHandler(w, httptest.NewRequest("POST", "/api/term/task", strings.NewReader(body)))
		return w
	}
	if w := do(`{"server":"s1","package":"demo","action":"yaz","approved":true}`); w.Code != 409 || !strings.Contains(w.Body.String(), "terminalde verilir") {
		t.Errorf("izinsiz eylem: %d %s", w.Code, w.Body)
	}
	for _, bad := range []string{`"package":"demo","action":"guc","chain":true`, `"package":"demo","action":"guc","item":"x"`, `"task":"session"`} {
		if w := do(`{"server":"s1","approved":true,` + bad + `}`); w.Code != 400 {
			t.Errorf("%s: %d", bad, w.Code)
		}
	}
	for server, approved := range map[string]bool{"s1": true, "s2": false} {
		var ts *TermSession
		var err error
		if approved {
			ts, _, err = a.openApproved(server, "demo", "guc", 24, 80)
		} else {
			ts, _, err = a.openTask(server, "demo", "guc", "", 24, 80)
		}
		if err != nil {
			t.Fatal(err)
		}
		endTask(t, ts)
		waitDone(t, ts, 5*time.Second)
		if got := strings.Contains(taskOutput(ts), "-approved"); got != approved {
			t.Errorf("approved=%v: %q", approved, taskOutput(ts))
		}
	}
}
