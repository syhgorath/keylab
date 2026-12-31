package findings

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func vmState(t *testing.T, body string) string {
	t.Helper()
	d := t.TempDir()
	p := filepath.Join(d, "linux-hardening", "pve", "out", "pve")
	if err := os.MkdirAll(p, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p, VMsFile), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestLoadVMs(t *testing.T) {
	row := func(c ...string) string { return strings.Join(append(c, make([]string, 7-len(c))...), "\t") + "\n" }
	fp, iso := "SHA256:"+strings.Repeat("a", 43), "local:iso/ubuntu-26.04-live-server-amd64.iso"
	body := vmsHeader + "\n" + row("meta", "kvm", "1") + row("meta", "kume", "0") + row("meta", "cekirdek", "8") + row("meta", "bellek", "31") + row("meta", "sonraki", "105") +
		row("depo", "local-lvm", "200", "300") + row("iso", iso) + row("ag", "vmbr0") +
		row("vm", "<b>eski</b>", "101", "", "running", "yabanci") + row("vm", "web1", "105", "ayse", "running", "hazir", "192.0.2.7") +
		row("anahtar", "105", fp) + row("parmakizi", "105", fp) + row("kontrol", "105", "bolumler", "sorun", "", "", "/var") +
		// bozuk satırlar
		row("depo", "a b", "1") + row("depo", "x,y", "1") + row("iso", "local:iso/../x.iso") + row("iso", "local:iso/a b.iso") + row("ag", "--x") + row("vm", "iki", "105", "", "running", "hazir") +
		row("vm", "x", "1; id", "", "running", "hazir") + row("vm", "x", "106", "", "running", "baska") + row("anahtar", "999", fp) + row("anahtar", "101", "MD5:x") + row("kontrol", "105", "baska", "tamam") + row("kontrol", "105", "servisler", "<b>") +
		row("vm", "kotu", "107", "Root;", "stopped", "tamamla", "evil.example") + row("meta", "sonraki", "x") + "vm\tkisa\n"
	w, err := LoadVMs(vmState(t, body), "linux-hardening", "pve")
	if err != nil || w == nil || w.Read == 0 {
		t.Fatal(w, err)
	}
	w.Read = 0
	want := &VMs{KVM: true, Cores: 8, Memory: 31, Next: "105", Stores: []VMStore{{"local-lvm", 200, 300}}, ISOs: []string{iso}, Bridges: []string{"vmbr0"}, VMs: []VM{
		{ID: "101", Name: "<b>eski</b>", Running: true, Stage: "yabanci", Checks: []VMCheck{}},
		{ID: "105", Name: "web1", Running: true, Stage: "hazir", User: "ayse", IP: "192.0.2.7", Key: fp, HostKey: fp, Checks: []VMCheck{{"bolumler", "sorun", "/var"}}},
		{ID: "107", Name: "kotu", Stage: "tamamla", Checks: []VMCheck{}}}}
	if !reflect.DeepEqual(w, want) {
		t.Errorf("\ngelen    %+v\nbeklenen %+v", w, want)
	}
}

func TestLoadVMsEdges(t *testing.T) {
	if w, err := LoadVMs(t.TempDir(), "linux-hardening", "pve"); w != nil || err != nil {
		t.Error("dosya yokken nil beklenir", w, err)
	}
	if _, err := LoadVMs(t.TempDir(), "linux-hardening", "../x"); !errors.Is(err, ErrBadArgs) {
		t.Error("kötü ad", err)
	}
	if _, err := LoadVMs(vmState(t, "baska\n"), "linux-hardening", "pve"); !errors.Is(err, ErrVMsHeader) {
		t.Error("başlık", err)
	}
}
