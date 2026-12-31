package findings

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

// Sunucudaki hesaplar (linux-hardening `users_status|change` eylemleri; şema: o paketin docs/kullanicilar-sema.md).
// Dosya sunucudan gelir ve GÜVENİLMEZ: bozuk satır atlanır; eyleme yalnız desene uyan hesap adı ve parmak izi geri gönderilir.

const (
	AccountsFile   = "kullanicilar.tsv"
	accountsHeader = "tur\tad\tdeger\tsinif\tsudo\tkaynak\tparola\tkilitli\tson\tisaret\tmetin"
	maxAccounts    = 300
	maxAccKeys     = 100
)

var (
	accNameRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,31}$`)
	accKeyRe  = regexp.MustCompile(`^SHA256:[A-Za-z0-9+/]{43}$`)
	accTypeRe = regexp.MustCompile(`^[a-z0-9@.-]{3,40}$`)
)

// ErrAccountsHeader: başlık satırı beklenen şema değil.
var ErrAccountsHeader = errors.New("hesap listesi başlığı tanınmadı")

type AccountKey struct {
	ID        string `json:"id"` // SHA256 parmak izi
	Type      string `json:"type"`
	Note      string `json:"note"`
	Protected bool   `json:"protected"` // KeyLab bu anahtarla bağlanıyor
	Options   bool   `json:"options"`   // command=, from= gibi kısıtları var
}

type Account struct {
	Name       string       `json:"name"`
	UID        int64        `json:"uid"`
	Kind       string       `json:"kind"`       // kisi | root | sistem
	Sudo       string       `json:"sudo"`       // tam | sinirli | bilinmiyor | ""
	SudoFrom   string       `json:"sudoFrom"`   // grup | kural | root | ""
	Password   string       `json:"password"`   // var | yok | kapali
	Locked     bool         `json:"locked"`     // süresi doldurulmuş: anahtarla da girilemez
	Last       int64        `json:"last"`       // son başarılı giriş; 0 = bilinmiyor
	Home       string       `json:"home"`       //
	Me         bool         `json:"me"`         // KeyLab'ın bağlandığı hesap
	LastAdmin  bool         `json:"lastAdmin"`  // tek yönetici
	KeysHidden bool         `json:"keysHidden"` // authorized_keys okunamadı
	Keys       []AccountKey `json:"keys"`
}

type Accounts struct {
	Read     int64     `json:"read"`
	Cut      bool      `json:"cut"`
	Sudo     bool      `json:"sudo"`    // sudo kurulu
	Limited  bool      `json:"limited"` // sshd AllowUsers / AllowGroups kullanıyor
	TwoStep  bool      `json:"twoStep"` // SSH doğrulama kodu da istiyor
	Accounts []Account `json:"accounts"`
}

// LoadAccounts: <state>/<pkg>/<server> altındaki en yeni okuma. Dosya yoksa (nil, nil).
func LoadAccounts(state, pkg, server string) (*Accounts, error) {
	if !validArgs(pkg, server, AccountsFile) {
		return nil, ErrBadArgs
	}
	path, mtime, found := newestFile(state, pkg, server, AccountsFile)
	if !found {
		return nil, nil
	}
	raw, ok := readCapped(path)
	if !ok {
		return nil, nil
	}
	out := &Accounts{Read: int64(mtime), Accounts: []Account{}}
	if len(raw) > maxBytes {
		raw, out.Cut = raw[:maxBytes], true
	}
	lines := strings.Split(pyDecode(raw), "\n")
	if strings.TrimRight(lines[0], "\r") != accountsHeader {
		return nil, ErrAccountsHeader
	}
	at := map[string]int{}
	for _, l := range lines[1:] {
		if f := strings.Split(strings.TrimRight(l, "\r"), "\t"); len(f) == 11 {
			out.add(f, at)
		}
	}
	return out, nil
}

func (w *Accounts) add(f []string, at map[string]int) {
	marks := "," + f[9] + ","
	has := func(m string) bool { return strings.Contains(marks, ","+m+",") }
	switch f[0] {
	case "meta":
		on := f[2] == "1"
		switch f[1] {
		case "kesildi":
			w.Cut = w.Cut || on
		case "sudo_kurulu":
			w.Sudo = on
		case "ssh_sinirli":
			w.Limited = on
		case "iki_adim":
			w.TwoStep = on
		}
	case "hesap":
		uid, err := strconv.ParseInt(f[2], 10, 64)
		_, twice := at[f[1]]
		if err != nil || uid < 0 || twice || !accNameRe.MatchString(f[1]) || !oneOf(f[3], "kisi root sistem") || (f[4] != "" && !oneOf(f[4], "tam sinirli bilinmiyor")) || (f[5] != "" && !oneOf(f[5], "grup kural root")) || !oneOf(f[6], "var yok kapali") {
			return
		}
		if len(w.Accounts) == maxAccounts {
			w.Cut = true
			return
		}
		last, err := strconv.ParseInt(f[8], 10, 64)
		if err != nil || last < 0 {
			last = 0
		}
		at[f[1]] = len(w.Accounts)
		w.Accounts = append(w.Accounts, Account{Name: f[1], UID: uid, Kind: f[3], Sudo: f[4], SudoFrom: f[5], Password: f[6], Locked: f[7] == "1", Last: last, Home: clip(f[10], 200),
			Me: has("ben"), LastAdmin: has("son_yonetici"), KeysHidden: has("anahtar_okunamadi"), Keys: []AccountKey{}})
	case "anahtar":
		i, ok := at[f[1]]
		if !ok || !accKeyRe.MatchString(f[2]) || !accTypeRe.MatchString(f[3]) {
			return
		}
		if a := &w.Accounts[i]; len(a.Keys) < maxAccKeys {
			a.Keys = append(a.Keys, AccountKey{ID: f[2], Type: f[3], Note: clip(f[10], 100), Protected: has("korumali"), Options: has("secenekli")})
		} else {
			w.Cut = true
		}
	}
}
