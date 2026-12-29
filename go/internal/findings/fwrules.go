package findings

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

// Güvenlik duvarı (ufw) kuralları (linux-hardening `firewall_status|change` eylemleri; şema: o paketin docs/duvar-kurallari-sema.md).
// Dosya sunucudan gelir ve GÜVENİLMEZ: bozuk satır atlanır; kural yalnız 12 haneli kimliğiyle geri gönderilir, metni hiçbir komuta girmez.

const (
	FirewallFile   = "duvar.tsv"
	firewallHeader = "tur\tid\teylem\tyon\tkaynak\thedef\tport\tproto\taciklama\tisaret\tmetin"
	maxFwRows      = 500
)

var (
	fwIDRe   = regexp.MustCompile(`^[0-9a-f]{12}$`)
	fwPortRe = regexp.MustCompile(`^(any|[0-9]{1,5}([:,][0-9]{1,5}){0,30})$`)
	fwPolicy = regexp.MustCompile(`^(allow|deny|reject)$`)
)

// ErrFirewallHeader: başlık satırı beklenen şema değil.
var ErrFirewallHeader = errors.New("güvenlik duvarı kuralları başlığı tanınmadı")

type FwRule struct {
	ID        string `json:"id"`
	Action    string `json:"action"` // allow | deny | reject | limit
	Dir       string `json:"dir"`    // in | out
	From      string `json:"from"`
	To        string `json:"to"`
	Port      string `json:"port"`
	Proto     string `json:"proto"`
	Note      string `json:"note"`
	Text      string `json:"text"`
	Protected bool   `json:"protected"` // silinirse bu bağlantının SSH erişimi kesilir ya da port knocking'e ait
	Managed   bool   `json:"managed"`   // değişkenlerden gelir: silinse de sonraki apply geri ekler
	Special   bool   `json:"special"`   // arayüz, yönlendirme, uygulama profili: düzenlenemez
}

type FwListen struct {
	Addr  string `json:"addr"`
	Port  int64  `json:"port"`
	Proto string `json:"proto"`
	Name  string `json:"name"`
}

type Firewall struct {
	Read      int64      `json:"read"`
	Installed bool       `json:"installed"`
	Active    bool       `json:"active"`
	Cut       bool       `json:"cut"`
	Incoming  string     `json:"incoming"`
	Outgoing  string     `json:"outgoing"`
	Rules     []FwRule   `json:"rules"`
	Listen    []FwListen `json:"listen"`
}

// LoadFirewall: <state>/<pkg>/<server> altındaki en yeni okuma. Dosya yoksa (nil, nil).
func LoadFirewall(state, pkg, server string) (*Firewall, error) {
	if !validArgs(pkg, server, FirewallFile) {
		return nil, ErrBadArgs
	}
	path, mtime, found := newestFile(state, pkg, server, FirewallFile)
	if !found {
		return nil, nil
	}
	raw, ok := readCapped(path)
	if !ok {
		return nil, nil
	}
	out := &Firewall{Read: int64(mtime), Rules: []FwRule{}, Listen: []FwListen{}}
	if len(raw) > maxBytes {
		raw, out.Cut = raw[:maxBytes], true
	}
	lines := strings.Split(pyDecode(raw), "\n")
	if strings.TrimRight(lines[0], "\r") != firewallHeader {
		return nil, ErrFirewallHeader
	}
	for _, l := range lines[1:] {
		if f := strings.Split(strings.TrimRight(l, "\r"), "\t"); len(f) == 11 {
			out.add(f)
		}
	}
	return out, nil
}

func fwAddr(s string) bool     { return s == "any" || validAddr(s) }
func oneOf(s, set string) bool { return s != "" && strings.Contains(" "+set+" ", " "+s+" ") }

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

func (w *Firewall) add(f []string) {
	switch f[0] {
	case "meta":
		w.meta(f[1], f[2])
	case "kural":
		if !fwIDRe.MatchString(f[1]) || !oneOf(f[2], "allow deny reject limit") || !oneOf(f[3], "in out") || !fwAddr(f[4]) || !fwAddr(f[5]) || !fwPortRe.MatchString(f[6]) || !oneOf(f[7], "any tcp udp") {
			return
		}
		if len(w.Rules) == maxFwRows {
			w.Cut = true
			return
		}
		marks := "," + f[9] + ","
		w.Rules = append(w.Rules, FwRule{ID: f[1], Action: f[2], Dir: f[3], From: f[4], To: f[5], Port: f[6], Proto: f[7], Note: clip(f[8], 200), Text: clip(f[10], 300),
			Protected: strings.Contains(marks, ",korumali,"), Managed: strings.Contains(marks, ",ayar,"), Special: strings.Contains(marks, ",ozel,")})
	case "dinleyen":
		port, err := strconv.ParseInt(f[6], 10, 32)
		if err != nil || port < 1 || port > 65535 || !oneOf(f[7], "tcp udp") || len(w.Listen) == maxFwRows {
			return
		}
		w.Listen = append(w.Listen, FwListen{Addr: clip(f[4], 64), Port: port, Proto: f[7], Name: clip(f[8], 40)})
	}
}

func (w *Firewall) meta(name, value string) {
	switch name {
	case "kurulu":
		w.Installed = value == "1"
	case "acik":
		w.Active = value == "1"
	case "kesildi":
		w.Cut = w.Cut || value != "0"
	case "gelen", "giden":
		if !fwPolicy.MatchString(value) {
			return
		}
		if name == "gelen" {
			w.Incoming = value
		} else {
			w.Outgoing = value
		}
	}
}
