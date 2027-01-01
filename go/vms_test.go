//go:build !windows

package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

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

func TestVMsHandler(t *testing.T) {
	a := termServerApp(t, "kvm")
	get := func(q string) (int, map[string]any) {
		w := httptest.NewRecorder()
		a.vmsHandler(w, httptest.NewRequest("GET", "/api/vms?server="+q, nil))
		m := map[string]any{}
		_ = json.Unmarshal(w.Body.Bytes(), &m)
		return w.Code, m
	}
	if code, _ := get("../x"); code != 400 {
		t.Errorf("kötü ad: %d", code)
	}
	if code, m := get("kvm"); code != 200 || m["vms"] != nil || m["action"] != "missing" || m["keys"] == nil {
		t.Errorf("okuma yokken: %d %v", code, m)
	}
	d := filepath.Join(a.stateDir, "linux-hardening", "kvm", "out", "kvm")
	_ = os.MkdirAll(d, 0o700)
	f := filepath.Join(d, "sanal-makineler.tsv")
	_ = os.WriteFile(f, []byte("tur\tad\tdeger\tek\tdurum\tasama\tmetin\nmeta\tsonraki\t105\t\t\t\t\n"), 0o600)
	if _, m := get("kvm"); m["vms"] == nil || m["vms"].(map[string]any)["next"] != "105" {
		t.Errorf("okuma: %v", m)
	}
	_ = os.WriteFile(f, []byte("baska\n"), 0o600)
	if code, m := get("kvm"); code != 200 || m["error"] == nil {
		t.Errorf("bozuk dosya: %d %v", code, m)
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
