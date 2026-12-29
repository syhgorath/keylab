// Sunucu sayfası: bileşen ayarları ("settings", bkz. docs/ayar-semasi-taslak.md): istenen değer ile sunucudan SON OKUNAN değerin karşılaştırması.
// Hiçbir şey çalıştırmaz ve sunucuya bağlanmaz; yalnız bildirimi, değer dosyasını ve kayıtlı sonuçları okur.
package main

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"keylab/internal/manifest"
)

// settingDecl: component.json "settings" öğesi (kurulumda manifest doğrulayıcısından geçmiştir).
type settingDecl struct {
	ID          string   `json:"id"`
	Label       string   `json:"label"`
	Var         string   `json:"var"`
	Description string   `json:"description"`
	Risk        []string `json:"risk"`
	RiskNote    string   `json:"risk_note"`
	// enum değerlerinin arayüzde gösterilen açıklamaları
	ValueLabels map[string]string `json:"value_labels"`
	ApplyVia    []string          `json:"apply_via"`
	Flow        []string          `json:"flow"`
	Card        string            `json:"card"`
	State       *settingState     `json:"state"`
}

// settingState: ayarın sunucudaki değerini okuyan eylem ve nasıl karşılaştırılacağı.
type settingState struct {
	Action      string   `json:"action"`
	Key         string   `json:"key"`
	Keys        []string `json:"keys"`
	Compare     string   `json:"compare"`
	StripPrefix []string `json:"strip_prefix"`
	Absent      string   `json:"absent"` // sunucudaki bu değer: ayarlanan şey orada yok
	Ignore      []string `json:"ignore"` // istenen bu değerlerden biriyse yönetilmiyor
	// sunucudaki bu değerler: ayar oradaki kurulum biçiminde anlamsız (örn. native kurulumda imaj sürümü)
	NotApplicable []string `json:"not_applicable"`
}

// settingCardDecl: component.json "setting_cards" öğesi.
type settingCardDecl struct {
	ID          string   `json:"id"`
	Label       string   `json:"label"`
	Description string   `json:"description"`
	Flow        []string `json:"flow"`
	Catalog     bool     `json:"catalog"`
	Icon        string   `json:"icon"`
	Secret      *struct {
		Label string `json:"label"`
	} `json:"secret"`
	Summary *struct {
		Action string `json:"action"`
		Items  []struct {
			Key    string `json:"key"`
			Label  string `json:"label"`
			OK     string `json:"ok"`
			MaxAbs *int64 `json:"max_abs"`
			Unit   string `json:"unit"`
		} `json:"items"`
	} `json:"summary"`
}

// SettingCard: arayüzde katalog kartı + ayar penceresi; Health, özet eyleminin SON okumasından gelen sağlık bilgisidir.
type SettingCard struct {
	ID          string       `json:"id"`
	Label       string       `json:"label"`
	Description string       `json:"description,omitempty"`
	ReadAction  string       `json:"readAction,omitempty"`
	Note        string       `json:"note,omitempty"` // sağlık bilgisi neden yok
	Stale       bool         `json:"stale,omitempty"`
	Health      []HealthItem `json:"health,omitempty"`
	Secret      string       `json:"secret,omitempty"` // "Parolayı kopyala" düğmesinin adı (dosya yolu arayüze gitmez)
	Icon        string       `json:"icon,omitempty"`
	Catalog     bool         `json:"catalog,omitempty"` // kurulum listesinde (uygulama kataloğu) görünür
	Flow        []string     `json:"flow,omitempty"`    // "Kur" düğmesinin sırayla koştuğu adımlar
}

// HealthItem: tek sağlık değeri. State: "ok", "warn" ya da boş (beklenti bildirilmemiş ya da değer bilinmiyor).
type HealthItem struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Unit  string `json:"unit,omitempty"`
	State string `json:"state,omitempty"`
}

// knownFlow: adımlarının hepsi bilinen akış; değilse akış yok sayılır.
func knownFlow(flow []string, byID map[string]ActionInfo) []string {
	if len(flow) < 2 || slices.ContainsFunc(flow, func(s string) bool { _, ok := byID[s]; return !ok }) {
		return nil
	}
	return flow
}

// settingCards: bildirimdeki kartları güvenli sınırlara indirir ve sağlık özetini bu sunucunun kayıtlı okumasından hesaplar.
// Başarısız ya da paketin başka sürümünden okumayla sağlık değeri GÖSTERİLMEZ (eski bilgi "iyi" sanılmasın).
func (a *App) settingCards(s Server, p Package, decls []settingCardDecl, actions []ActionInfo) []SettingCard {
	byID := map[string]ActionInfo{}
	for _, ai := range actions {
		byID[ai.ID] = ai
	}
	versions := lastVersions(filepath.Join(a.stateDir, p.ID, s.Name, "results"))
	var out []SettingCard
	for _, d := range decls {
		if !reName.MatchString(d.ID) || len(out) >= 12 {
			continue
		}
		c := SettingCard{ID: d.ID, Label: d.Label, Description: d.Description, Catalog: d.Catalog, Icon: d.Icon}
		c.Flow = knownFlow(d.Flow, byID)
		if d.Secret != nil {
			c.Secret = d.Secret.Label
		}
		if d.Summary != nil {
			read, ok := byID[d.Summary.Action]
			if ok && read.Applicable && len(read.Effects) == 0 {
				c.ReadAction = read.ID
				switch {
				case read.LastTime == "":
					c.Note = "henüz okunmadı"
				case read.LastResult == "fail":
					c.Note = "son okuma başarısız"
				case versions[read.ID] != "" && versions[read.ID] != p.Version:
					c.Note = "son okuma paketin eski sürümünden (" + versions[read.ID] + ")"
				default:
					c.Stale = changedAfter(actions, read.LastTime)
					for i, it := range d.Summary.Items {
						v, found := read.Keys[it.Key]
						if !found || i >= 6 {
							continue
						}
						h := HealthItem{Label: it.Label, Value: v, Unit: it.Unit}
						if v != "unknown" {
							h.State = healthState(v, it.OK, it.MaxAbs)
						}
						c.Health = append(c.Health, h)
					}
				}
			}
		}
		out = append(out, c)
	}
	return out
}

// healthState: beklenen değer (ok) ya da mutlak sınır (maxAbs) bildirilmişse "ok"/"warn"; bildirilmemişse ya da sayı okunamıyorsa boş.
func healthState(v, want string, maxAbs *int64) string {
	good := false
	switch {
	case want != "":
		good = v == want
	case maxAbs != nil:
		n, err := strconv.ParseFloat(v, 64)
		if err != nil || math.IsNaN(n) {
			return ""
		}
		good = math.Abs(n) <= float64(*maxAbs)
	default:
		return ""
	}
	if good {
		return "ok"
	}
	return "warn"
}

// Ayar durumları (arayüz yalnız gösterir).
const (
	setMatch      = "match"      // uyumlu
	setDrift      = "drift"      // sapma
	setUnknown    = "unknown"    // bilinmiyor: okunmadı, son okuma başarısız ya da eski paket sürümünden
	setUnmanaged  = "unmanaged"  // yönetilmiyor: istenen boş ("dokunma") ya da "ignore" değerlerinden
	setAbsent     = "absent"     // sunucuda yok (örn. uygulama kurulu değil)
	setUnreadable = "unreadable" // okunamaz: okuma bildirilmemiş ya da bu sunucuya uygulanmıyor
	setNA         = "na"         // uygulanmaz: "not_applicable" değeri; karşılaştırılmaz
)

type SettingInfo struct {
	ID          string            `json:"id"`
	Label       string            `json:"label"`
	Group       string            `json:"group"`          // değişkenin grubu: kart bildirilmemişse kart başlığı
	Card        string            `json:"card,omitempty"` // setting_cards kimliği
	Var         string            `json:"var"`
	Description string            `json:"description,omitempty"`
	Risk        []string          `json:"risk,omitempty"`
	RiskNote    string            `json:"riskNote,omitempty"`
	ValueLabels map[string]string `json:"valueLabels,omitempty"`
	ApplyVia    []string          `json:"applyVia"`
	Flow        []string          `json:"flow,omitempty"` // ayarın kendi "Kur" adımları (yoksa kartınki geçerli)
	ReadAction  string            `json:"readAction,omitempty"`
	Desired     []string          `json:"desired"`
	Actual      []string          `json:"actual"`
	Status      string            `json:"status"`
	Note        string            `json:"note,omitempty"`
	ReadTime    string            `json:"readTime,omitempty"`
	Stale       bool              `json:"stale,omitempty"` // okumadan sonra değiştiren bir eylem çalıştı
	Bool        bool              `json:"bool,omitempty"`  // aç/kapa değişkeni; Desired ve Actual tanınan yazımda "true"/"false" olur
	TwoFA       bool              `json:"twofa,omitempty"` // iki adımlı giriş ayarı (okuması `totp` anahtarı)
	Knock       bool              `json:"knock,omitempty"` // KeyLab'da kayıtlı vuruş dizisiyle çalışan ayar (secret_input adımı bu değişkene bağlı)
}

var reNotResultChar = regexp.MustCompile(`[^A-Za-z0-9_.:+-]`)

// normResult: sonuç satırı sözleşmesinin karakter ve uzunluk kuralı (paket gerçek değeri bu kuralla temizleyip bildirir).
func normResult(s string) string {
	s = reNotResultChar.ReplaceAllString(s, "_")
	if len(s) > 64 {
		s = s[:64]
	}
	return s
}

func splitList(s, sep string) []string {
	out := []string{}
	for _, x := range strings.Split(s, sep) {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

// boolWord: aç/kapa ayarının sunucu ve değer dosyası yazımları (yes/no, evet/hayir, on/off) tek biçime iner; tanınmayan değer olduğu gibi kalır.
func boolWord(s string) string {
	switch strings.ToLower(s) {
	case "true", "yes", "on", "evet":
		return "true"
	case "false", "no", "off", "hayir":
		return "false"
	}
	return s
}

func boolWords(l []string) []string {
	out := make([]string, 0, len(l))
	for _, s := range l {
		out = append(out, boolWord(s))
	}
	return out
}

// settingMatches: istenen (ham yazım) ile gerçek (sonuç satırı yazımı) değerleri compare kuralıyla karşılaştırır.
func settingMatches(compare string, desired, actual, prefixes []string) bool {
	if compare == "present" {
		return len(actual) > 0
	}
	want := make([]string, 0, len(desired))
	for _, d := range desired {
		for _, p := range prefixes {
			if rest, ok := strings.CutPrefix(d, p); ok {
				d = strings.TrimSpace(rest)
				break
			}
		}
		want = append(want, normResult(d))
	}
	got := slices.Clone(actual)
	if compare == "set" {
		slices.Sort(want)
		slices.Sort(got)
		want, got = slices.Compact(want), slices.Compact(got)
	}
	return slices.Equal(want, got)
}

// settingEnv: bir paketin ayarları değerlendirilirken paylaşılan, sunucuya özel bağlam.
type settingEnv struct {
	p        Package
	groups   map[string]string
	types    map[string]string // değişken türleri
	actions  []ActionInfo
	byID     map[string]ActionInfo
	versions map[string]string // eylem -> son kaydın paket sürümü
	desired  map[string]string // etkin değişken değerleri
	verr     error             // değişken dosyası geçersizse
}

// settingInfos: bildirimdeki ayarları bu sunucu için değerlendirir. actions: aynı paketin hesaplanmış eylem bilgileri.
func (a *App) settingInfos(s Server, p Package, decls []settingDecl, groups, types map[string]string, plats map[string][]string, actions []ActionInfo) []SettingInfo {
	if len(decls) == 0 {
		return nil
	}
	if len(decls) > 60 {
		decls = decls[:60]
	}
	names := make([]string, 0, len(decls))
	for _, d := range decls {
		names = append(names, d.Var)
	}
	valuesPath := filepath.Join(a.serversDir, s.Name, p.ID+".vars")
	effective, verr := manifest.EffectiveVars(filepath.Join(a.compDir, p.ID, p.Version, "component.json"), valuesPath, nil, names...)
	env := settingEnv{p: p, groups: groups, types: types, actions: actions, byID: map[string]ActionInfo{}, desired: effective, verr: verr,
		versions: lastVersions(filepath.Join(a.stateDir, p.ID, s.Name, "results"))}
	for _, ai := range actions {
		env.byID[ai.ID] = ai
	}
	out := []SettingInfo{}
	for _, d := range decls {
		if !reName.MatchString(d.ID) || !reName.MatchString(d.Var) {
			continue
		}
		// başka platformun seçeneği (örn. Proxmox): bu sunucunun değişken listesinde de yoktur. Okuması olan ayar kalır, "okunamaz" görünür.
		if d.State == nil && s.Platform != "" && len(plats[d.Var]) > 0 && !slices.Contains(plats[d.Var], s.Platform) {
			continue
		}
		out = append(out, env.settingInfo(d))
	}
	return out
}

// settingInfo: tek ayarın bu sunucudaki durumu (istenen, sunucuda okunan, karşılaştırma sonucu).
func (env *settingEnv) settingInfo(d settingDecl) SettingInfo {
	info := SettingInfo{ID: d.ID, Label: d.Label, Group: env.groups[d.Var], Var: d.Var, Description: d.Description, Risk: d.Risk, RiskNote: d.RiskNote, ValueLabels: d.ValueLabels,
		Card: d.Card, ApplyVia: d.ApplyVia, Desired: splitList(env.desired[d.Var], ","), Actual: []string{}}
	if info.ApplyVia == nil {
		info.ApplyVia = []string{}
	}
	info.Flow = knownFlow(d.Flow, env.byID)
	info.Bool = env.types[d.Var] == "bool"
	info.TwoFA = info.Bool && d.State != nil && d.State.Key == "totp"
	if info.Bool {
		info.Desired = boolWords(info.Desired)
	}
	info.Knock = slices.ContainsFunc(env.actions, func(x ActionInfo) bool { return x.SecretInput == "knock_sequence" && x.WhenVar == d.Var })
	readable := false
	var read ActionInfo
	if d.State != nil {
		read, readable = env.byID[d.State.Action]
		readable = readable && read.Applicable && len(read.Effects) == 0
	}
	if readable {
		info.ReadAction = read.ID
	}
	switch {
	case env.verr != nil:
		info.Status, info.Note = setUnknown, "değişken dosyası geçersiz: istenen değer okunamadı"
	case !readable:
		info.Status = setUnreadable
		if d.State != nil { // okuma bildirilmiş ama bu sunucuda çalışmaz: arayüz bunu "yalnız seçenek"ten ayırır
			info.Note = "bu sunucuda okunamıyor"
		}
	default:
		env.compareWithServer(&info, d, read)
	}
	// istenen boş ya da "ignore" değeri = "dokunma": henüz okunmamış olsa da sapma/bilinmiyor değildir
	if env.verr == nil && readable && allIn(info.Desired, d.State.Ignore) {
		info.Status, info.Note = setUnmanaged, ""
	}
	return info
}

// readState: okuma eyleminin sonuç anahtarlarından ayarın sunucudaki değeri.
type readState struct {
	actual                     []string
	found, unknown, absent, na bool
}

// readActual: ayarın anahtar(lar)ını okuma sonucundan toplar. Bildirimdeki "unknown/absent/not_applicable" değerleri ilk eşleşmede durdurur.
func readActual(st *settingState, read ActionInfo) readState {
	keys := st.Keys
	if st.Key != "" {
		keys = []string{st.Key}
	}
	rs := readState{actual: []string{}}
	for _, k := range keys {
		v, ok := read.Keys[k]
		if !ok {
			continue
		}
		rs.found = true
		if v == "unknown" { // paket "okuyamadım" diyor
			rs.unknown, rs.actual = true, []string{}
			break
		}
		if st.Absent != "" && v == st.Absent {
			rs.absent = true
			break
		}
		if st.Key != "" && slices.Contains(st.NotApplicable, v) {
			rs.na = true
			break
		}
		// tek anahtarlı liste "a+b" biçimindedir
		if st.Key != "" && (st.compare() == "set" || st.compare() == "ordered") {
			if v != "yok" {
				rs.actual = append(rs.actual, splitList(v, "+")...)
			}
		} else if v != "" {
			rs.actual = append(rs.actual, v)
		}
	}
	// çok anahtarlı listede hiçbir anahtarın olmaması "boş liste" demektir (başarılı ve güncel sürümden bir okuma varsa)
	if len(st.Keys) > 0 && len(read.Keys) > 0 {
		rs.found = true
	}
	return rs
}

// compare: karşılaştırma kipi (varsayılan exact).
func (st *settingState) compare() string {
	if st.Compare == "" {
		return "exact"
	}
	return st.Compare
}

// compareWithServer: okuma sonucunu istenen değerle karşılaştırıp durumu (uyumlu, sapma, bilinmiyor, yok, uygulanmaz) yazar.
func (env *settingEnv) compareWithServer(info *SettingInfo, d settingDecl, read ActionInfo) {
	info.ReadTime = read.LastTime
	info.Stale = read.LastTime != "" && changedAfter(env.actions, read.LastTime)
	rs := readActual(d.State, read)
	info.Actual = rs.actual
	if info.Bool {
		info.Actual = boolWords(info.Actual)
	}
	switch {
	case read.LastTime == "":
		info.Status, info.Note = setUnknown, "henüz okunmadı"
	case read.LastResult == "fail":
		info.Status, info.Note, info.Actual = setUnknown, "son okuma başarısız", []string{}
	case env.versions[read.ID] != "" && env.versions[read.ID] != env.p.Version:
		info.Status, info.Note, info.Actual = setUnknown, "son okuma paketin eski sürümünden ("+env.versions[read.ID]+")", []string{}
	case !rs.found || rs.unknown:
		info.Status, info.Note = setUnknown, "okuma bu değeri bildirmedi"
	case rs.absent:
		info.Status = setAbsent
	case rs.na:
		info.Status, info.Note = setNA, "bu kurulum biçiminde geçerli değil"
	case settingMatches(d.State.compare(), info.Desired, info.Actual, d.State.StripPrefix):
		info.Status = setMatch
	default:
		info.Status = setDrift
	}
}

// allIn: her öğe listede mi (boş küme için doğru: istenen boşsa yönetilmiyor).
func allIn(items, list []string) bool {
	for _, x := range items {
		if !slices.Contains(list, x) {
			return false
		}
	}
	return true
}

// changedAfter:verilen zamandan sonra değişiklik yapan (effects dolu) bir eylem çalıştı mı (arayüzdeki "güncel olmayabilir" kuralı).
func changedAfter(actions []ActionInfo, t string) bool {
	for _, x := range actions {
		if len(x.Effects) > 0 && x.LastTime > t { // RFC3339 UTC: metin sırası zaman sırasıdır
			return true
		}
	}
	return false
}

// lastVersions: eylem başına son kaydın paket sürümü (results: epoch|sürüm|eylem|sonuç[|kapsam]).
func lastVersions(path string) map[string]string {
	out := map[string]string{}
	b, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if p := strings.Split(l, "|"); len(p) >= 4 {
			out[p[2]] = p[1]
		}
	}
	return out
}
