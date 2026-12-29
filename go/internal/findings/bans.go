package findings

import (
	"errors"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
)

// fail2ban durumu (linux-hardening `fail2ban_status|apply|unban` eylemleri; şema: o paketin docs/fail2ban-durum-sema.md).
// Dosya sunucudan gelir ve GÜVENİLMEZ: bozuk satır atlanır, adres gerçekten bir IP (ya da ağ) değilse alınmaz.

const (
	BansFile   = "fail2ban.tsv"
	bansHeader = "tur\tad\tdeger\ts1\ts2\ts3"
	maxBanRows = 1000
)

var (
	jailRe   = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	signedRe = regexp.MustCompile(`^-?[0-9]{1,11}$`)
)

// ErrBansHeader: başlık satırı beklenen şema değil.
var ErrBansHeader = errors.New("fail2ban durumu başlığı tanınmadı")

type Jail struct {
	Name     string `json:"name"`
	Banned   int64  `json:"banned"`
	MaxRetry int64  `json:"maxretry"`
	FindTime int64  `json:"findtime"`
	BanTime  int64  `json:"bantime"` // ilk engelin süresi (sn); negatif: süresiz
}

type Ban struct {
	Jail  string `json:"jail"`
	IP    string `json:"ip"`
	Start int64  `json:"start"`
	End   int64  `json:"end"` // 0: süresiz
}

type Bans struct {
	Read      int64           `json:"read"`
	Installed bool            `json:"installed"`
	Running   bool            `json:"running"`
	Cut       bool            `json:"cut"`
	Jails     []Jail          `json:"jails"`
	Bans      []Ban           `json:"bans"`
	Services  map[string]bool `json:"services"` // servis → bu sunucuda korunabilir mi
}

func validAddr(s string) bool {
	if _, err := netip.ParseAddr(s); err == nil {
		return !strings.Contains(s, "%")
	}
	_, err := netip.ParsePrefix(s)
	return err == nil
}

// LoadBans: <state>/<pkg>/<server> altındaki en yeni durum. Dosya yoksa (nil, nil).
func LoadBans(state, pkg, server string) (*Bans, error) {
	if !validArgs(pkg, server, BansFile) {
		return nil, ErrBadArgs
	}
	path, mtime, found := newestFile(state, pkg, server, BansFile)
	if !found {
		return nil, nil
	}
	raw, ok := readCapped(path)
	if !ok {
		return nil, nil
	}
	out := &Bans{Read: int64(mtime), Jails: []Jail{}, Bans: []Ban{}, Services: map[string]bool{}}
	if len(raw) > maxBytes {
		raw, out.Cut = raw[:maxBytes], true
	}
	lines := strings.Split(pyDecode(raw), "\n")
	if strings.TrimRight(lines[0], "\r") != bansHeader {
		return nil, ErrBansHeader
	}
	for _, l := range lines[1:] {
		f := strings.Split(strings.TrimRight(l, "\r"), "\t")
		if len(f) != 6 || !signedRe.MatchString(f[3]) || !signedRe.MatchString(f[4]) || !signedRe.MatchString(f[5]) || !jailRe.MatchString(f[1]) {
			continue
		}
		out.add(f)
	}
	return out, nil
}

func (b *Bans) add(f []string) {
	num := func(s string) int64 { n, _ := strconv.ParseInt(s, 10, 64); return n }
	s1, s2, s3 := num(f[3]), num(f[4]), num(f[5])
	switch f[0] {
	case "meta":
		switch f[1] {
		case "kurulu":
			b.Installed = s1 == 1
		case "calisiyor":
			b.Running = s1 == 1
		case "kesildi":
			b.Cut = b.Cut || s1 != 0
		}
	case "servis":
		b.Services[f[1]] = s1 == 1
	case "jail":
		if numRe.MatchString(f[2]) && len(b.Jails) < 100 {
			b.Jails = append(b.Jails, Jail{Name: f[1], Banned: num(f[2]), MaxRetry: s1, FindTime: s2, BanTime: s3})
		}
	case "engel":
		if !validAddr(f[2]) {
			return
		}
		if len(b.Bans) == maxBanRows {
			b.Cut = true
			return
		}
		b.Bans = append(b.Bans, Ban{Jail: f[1], IP: f[2], Start: s1, End: s2})
	}
}
