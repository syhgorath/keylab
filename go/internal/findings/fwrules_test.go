package findings

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fwState(t *testing.T, body string) string {
	t.Helper()
	d := t.TempDir()
	p := filepath.Join(d, "linux-hardening", "web", "out", "web")
	if err := os.MkdirAll(p, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p, FirewallFile), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestLoadFirewall(t *testing.T) {
	row := func(c ...string) string { return strings.Join(c, "\t") + "\n" }
	kural := func(id, act, dir, from, to, port, proto, note, mark string) string {
		return row("kural", id, act, dir, from, to, port, proto, note, mark, "metin")
	}
	const ok = "0123456789ab"
	body := firewallHeader + "\n" + row("meta", "kurulu", "1", "", "", "", "", "", "", "", "") + row("meta", "acik", "1", "", "", "", "", "", "", "", "") +
		row("meta", "gelen", "deny", "", "", "", "", "", "", "", "") + row("meta", "giden", "<b>", "", "", "", "", "", "", "", "") +
		kural(ok, "allow", "in", "192.0.2.0/24", "any", "22", "tcp", strings.Repeat("ş", 250), "korumali,ayar") +
		kural(ok, "limit", "out", "any", "2001:db8::/32", "80,443", "any", "", "ozel") +
		// bozuk satırlar
		kural("0123456789aX", "allow", "in", "any", "any", "22", "tcp", "", "") + kural(ok, "flush", "in", "any", "any", "22", "tcp", "", "") + kural(ok, "allow", "fwd", "any", "any", "22", "tcp", "", "") +
		kural(ok, "allow", "in", "x;id", "any", "22", "tcp", "", "") + kural(ok, "allow", "in", "any", "x", "22", "tcp", "", "") + kural(ok, "allow", "in", "any", "any", "22;", "tcp", "", "") +
		kural(ok, "allow", "in", "any", "any", "22", "sctp", "", "") + kural(ok, "", "in", "any", "any", "22", "tcp", "", "") + "kural\tkisa\n" +
		row("dinleyen", "", "", "", "0.0.0.0", "", "443", "tcp", "nginx", "", "") + row("dinleyen", "", "", "", "0.0.0.0", "", "70000", "tcp", "x", "", "") + row("dinleyen", "", "", "", "0.0.0.0", "", "1", "raw", "x", "", "")
	w, err := LoadFirewall(fwState(t, body), "linux-hardening", "web")
	if err != nil || w == nil {
		t.Fatal(w, err)
	}
	if !w.Installed || !w.Active || w.Cut || w.Incoming != "deny" || w.Outgoing != "" || w.Read == 0 {
		t.Errorf("üst bilgi: %+v", w)
	}
	if len(w.Rules) != 2 || !w.Rules[0].Protected || !w.Rules[0].Managed || w.Rules[0].Special || len([]rune(w.Rules[0].Note)) != 201 || !w.Rules[1].Special || w.Rules[1].Protected || w.Rules[1].To != "2001:db8::/32" {
		t.Errorf("kurallar: %+v", w.Rules)
	}
	if len(w.Listen) != 1 || w.Listen[0] != (FwListen{"0.0.0.0", 443, "tcp", "nginx"}) {
		t.Errorf("dinleyenler: %+v", w.Listen)
	}
}

func TestLoadFirewallEdges(t *testing.T) {
	if w, err := LoadFirewall(t.TempDir(), "linux-hardening", "web"); w != nil || err != nil {
		t.Error("dosya yokken nil beklenir", w, err)
	}
	if _, err := LoadFirewall(t.TempDir(), "linux-hardening", "../x"); !errors.Is(err, ErrBadArgs) {
		t.Error(err)
	}
	if _, err := LoadFirewall(fwState(t, "baska\n"), "linux-hardening", "web"); !errors.Is(err, ErrFirewallHeader) {
		t.Error(err)
	}
	var b strings.Builder
	b.WriteString(firewallHeader + "\n")
	for i := 0; i <= maxFwRows; i++ {
		fmt.Fprintf(&b, "kural\t%012x\tallow\tin\tany\tany\t%d\ttcp\t\t\tx\n", i, i+1)
	}
	if w, _ := LoadFirewall(fwState(t, b.String()), "linux-hardening", "web"); w == nil || len(w.Rules) != maxFwRows || !w.Cut {
		t.Error("sınır aşımı söylenmeli")
	}
}
