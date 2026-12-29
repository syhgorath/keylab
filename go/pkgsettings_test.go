package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const setPkg = `{"id":"demo","version":"0.2.0","sshpocket_api":1,"name":"Demo","description":"d",
 "actions":{
  "durum":{"cmd":"x","effects":[],"outputs":{"format":"keyvalue-line","keys":["timezone"]}},
  "ntp_durum":{"cmd":"x","effects":[],"outputs":{"format":"keyvalue-line","keys":["ntp_kaynak_1","ntp_kaynak_2","ntp_senkron","liste"]}},
  "apply":{"cmd":"x","effects":["changes-config"],"confirm":"yes-no"},
  "pve_oku":{"cmd":"x","effects":[],"platforms":["proxmox-host"],"outputs":{"format":"keyvalue-line","keys":["pve"]}}
 },
 "vars":[
  {"name":"demo_ntp","type":"list[string]","default":[],"group":"NTP","description":"x"},
  {"name":"demo_zone","type":"string","default":"","group":"Zaman","description":"y"},
  {"name":"demo_adim","type":"bool","default":true,"group":"NTP","description":"z"},
  {"name":"demo_uyg","type":"string","default":"","group":"Uyg","description":"u"},
  {"name":"demo_erisim","type":"enum","values":["otomatik","ic","agdan"],"default":"otomatik","group":"Uyg","description":"e"}
 ],
 "setting_cards":[{"id":"saat","label":"Saat","description":"d"},{"id":"../kotu","label":"x"}],
 "settings":[
  {"id":"ntp","label":"NTP sunucuları","var":"demo_ntp","risk":["time-jump"],"apply_via":["apply"],
   "state":{"action":"ntp_durum","keys":["ntp_kaynak_1","ntp_kaynak_2"],"compare":"set","strip_prefix":["server ","pool "]}},
  {"id":"zone","label":"Saat dilimi","var":"demo_zone","apply_via":["apply"],"state":{"action":"durum","key":"timezone"}},
  {"id":"adim","label":"Saat adımlama","var":"demo_adim","apply_via":["apply"],"card":"saat"},
  {"id":"uyg","label":"Uygulamalar","var":"demo_uyg","apply_via":["apply"],"state":{"action":"ntp_durum","key":"liste","compare":"set"}},
  {"id":"pve","label":"PVE","var":"demo_uyg","apply_via":["apply"],"state":{"action":"pve_oku","key":"pve"}},
  {"id":"erisim","label":"Erişim","var":"demo_erisim","apply_via":["apply"],"state":{"action":"ntp_durum","key":"liste","absent":"yok","ignore":["otomatik"],"not_applicable":["dagitim"]},"value_labels":{"ic":"yalnız iç ağ"}}
 ]}`

// result.<eylem> dosyası ve results günlüğü
type setRead struct {
	action, ver, outcome string
	epoch                int64
	keys                 []string
}

func setSettings(t *testing.T, vars string, reads ...setRead) map[string]SettingInfo {
	t.Helper()
	comp, srv, state := t.TempDir(), t.TempDir(), t.TempDir()
	writePkg(t, comp, "demo", "0.2.0", setPkg)
	os.MkdirAll(filepath.Join(srv, "web1"), 0o700)
	if vars != "" {
		os.WriteFile(filepath.Join(srv, "web1", "demo.vars"), []byte(vars), 0o600)
	}
	sdir := filepath.Join(state, "demo", "web1")
	os.MkdirAll(sdir, 0o700)
	var log strings.Builder
	for _, r := range reads {
		fmt.Fprintf(&log, "%d|%s|%s|%s\n", r.epoch, r.ver, r.action, r.outcome)
		if r.keys != nil {
			os.WriteFile(filepath.Join(sdir, "result."+r.action), []byte(fmt.Sprintf("%d\n%s\n", r.epoch, strings.Join(r.keys, "\n"))), 0o600)
		}
	}
	os.WriteFile(filepath.Join(sdir, "results"), []byte(log.String()), 0o600)
	a := &App{serversDir: srv, compDir: comp, stateDir: state}
	infos := a.packageInfos(Server{Name: "web1"})
	if len(infos) != 1 {
		t.Fatalf("paket: %+v", infos)
	}
	out := map[string]SettingInfo{}
	for _, s := range infos[0].Settings {
		out[s.ID] = s
	}
	return out
}

func ntpRead(epoch int64, keys ...string) setRead {
	return setRead{"ntp_durum", "0.2.0", "ok", epoch, keys}
}

const setVars = "demo_ntp=server b.example.org,a.example.org\ndemo_zone=Europe/Istanbul\ndemo_uyg=nginx,docker\n"

func TestSettingsStatus(t *testing.T) {
	want := func(name string, s SettingInfo, status string, actual ...string) {
		t.Helper()
		if s.Status != status || strings.Join(s.Actual, " ") != strings.Join(actual, " ") {
			t.Errorf("%s: durum=%q gerçek=%v not=%q (beklenen %q %v)", name, s.Status, s.Actual, s.Note, status, actual)
		}
	}
	// hiç okunmamış
	g := setSettings(t, setVars)
	want("okunmamış", g["ntp"], setUnknown)
	want("okunmayan ayar", g["adim"], setUnreadable)
	want("uygulanmayan platform", g["pve"], setUnreadable)
	if g["pve"].Note != "bu sunucuda okunamıyor" || g["pve"].ReadAction != "" {
		t.Errorf("platform notu: %+v", g["pve"])
	}
	if g["adim"].Note != "" {
		t.Errorf("okuma bildirmeyen ayarda not olmamali: %q", g["adim"].Note)
	}
	if g["ntp"].Group != "NTP" || g["ntp"].ReadAction != "ntp_durum" || g["adim"].ReadAction != "" || g["adim"].Desired[0] != "true" {
		t.Errorf("alanlar: %+v / %+v", g["ntp"], g["adim"])
	}
	if strings.Join(g["ntp"].Desired, "|") != "server b.example.org|a.example.org" {
		t.Errorf("istenen liste: %v", g["ntp"].Desired)
	}
	// uyumlu: önek atılır, sıra önemsiz; '/' sonuç kuralıyla karşılaştırılır; tek anahtarlı '+' listesi
	g = setSettings(t, setVars,
		ntpRead(100, "ntp_kaynak_1=a.example.org", "ntp_kaynak_2=b.example.org", "liste=docker+nginx"),
		setRead{"durum", "0.2.0", "ok", 100, []string{"timezone=Europe_Istanbul"}})
	want("liste uyumlu", g["ntp"], setMatch, "a.example.org", "b.example.org")
	want("saat dilimi uyumlu", g["zone"], setMatch, "Europe_Istanbul")
	want("+ listesi", g["uyg"], setMatch, "docker", "nginx")
	if g["ntp"].Stale || g["ntp"].ReadTime == "" {
		t.Errorf("eskimiş/okuma zamanı: %+v", g["ntp"])
	}
	// sapma: eksik kaynak, farklı dilim
	g = setSettings(t, setVars,
		ntpRead(100, "ntp_kaynak_1=a.example.org", "liste=yok"),
		setRead{"durum", "0.2.0", "ok", 100, []string{"timezone=Etc_UTC"}})
	want("liste sapma", g["ntp"], setDrift, "a.example.org")
	want("dilim sapma", g["zone"], setDrift, "Etc_UTC")
	want("boş + listesi", g["uyg"], setDrift)
	// hiçbir liste anahtarı yok: okundu, sunucuda kaynak yok → sapma; tek anahtar yoksa bilinmiyor
	g = setSettings(t, setVars, ntpRead(100, "ntp_senkron=no"))
	want("kaynak yok", g["ntp"], setDrift)
	want("tek anahtar yok", g["uyg"], setUnknown)
	// paket "unknown" bildirirse bilinmiyor
	g = setSettings(t, setVars, ntpRead(100, "ntp_kaynak_1=unknown"))
	want("unknown", g["ntp"], setUnknown)
	// son okuma başarısız: eski değerlerle karar verilmez
	g = setSettings(t, setVars, ntpRead(100, "ntp_kaynak_1=a.example.org", "ntp_kaynak_2=b.example.org"), setRead{"ntp_durum", "0.2.0", "fail", 200, nil})
	want("başarısız", g["ntp"], setUnknown)
	// eski paket sürümünden okuma
	g = setSettings(t, setVars, setRead{"ntp_durum", "0.1.0", "ok", 100, []string{"ntp_senkron=yes"}})
	want("eski sürüm", g["ntp"], setUnknown)
	if !strings.Contains(g["ntp"].Note, "0.1.0") {
		t.Errorf("not: %q", g["ntp"].Note)
	}
	// istenen boş: yönetilmiyor (okunmamış olsa da)
	g = setSettings(t, "")
	want("yönetilmiyor", g["ntp"], setUnmanaged)
	if g["ntp"].Note != "" || g["ntp"].Desired == nil || g["ntp"].Actual == nil {
		t.Errorf("boş alanlar: %+v", g["ntp"])
	}
	g = setSettings(t, "", ntpRead(100, "ntp_kaynak_1=a.example.org"))
	want("yönetilmiyor ama okunan görünür", g["ntp"], setUnmanaged, "a.example.org")
	// okumadan sonra değiştiren eylem: eskimiş
	g = setSettings(t, setVars, ntpRead(100, "ntp_kaynak_1=a.example.org"), setRead{"apply", "0.2.0", "ok", 300, nil})
	if !g["ntp"].Stale {
		t.Errorf("eskimiş değil: %+v", g["ntp"])
	}
	// geçersiz değer dosyası: sapma/uyum uydurulmaz
	g = setSettings(t, "demo_adim=belki\n", ntpRead(100, "ntp_kaynak_1=a.example.org"))
	want("geçersiz değer", g["ntp"], setUnknown)
}

func TestSettingAbsentAndIgnore(t *testing.T) {
	read := func(v string) setRead { return ntpRead(100, "liste="+v) }
	check := func(name, vars, status, actual string, reads ...setRead) {
		t.Helper()
		s := setSettings(t, vars, reads...)["erisim"]
		if s.Status != status || strings.Join(s.Actual, " ") != actual {
			t.Errorf("%s: durum=%q gerçek=%v not=%q (beklenen %q %q)", name, s.Status, s.Actual, s.Note, status, actual)
		}
	}
	// "ignore": varsayılan "otomatik" yönetilmiyor (okunmamış olsa da), okunan değer görünür
	check("otomatik okunmamış", "", setUnmanaged, "")
	check("otomatik okunmuş", "", setUnmanaged, "agdan", read("agdan"))
	// yönetilen değer: karşılaştırılır
	check("uyumlu", "demo_erisim=ic\n", setMatch, "ic", read("ic"))
	if got := setSettings(t, "")["erisim"].ValueLabels; !reflect.DeepEqual(got, map[string]string{"ic": "yalnız iç ağ"}) {
		t.Errorf("seçenek açıklamaları: %v", got)
	}
	check("sapma", "demo_erisim=ic\n", setDrift, "agdan", read("agdan"))
	// "absent": sunucuda yok → sapma değil, ayrı durum; okunmamışsa bilinmiyor
	check("yok", "demo_erisim=ic\n", setAbsent, "", read("yok"))
	check("yok ama başarısız", "demo_erisim=ic\n", setUnknown, "", read("yok"), setRead{"ntp_durum", "0.2.0", "fail", 200, nil})
	check("okunmamış", "demo_erisim=ic\n", setUnknown, "")
	check("yok ve otomatik", "", setUnmanaged, "", read("yok"))
	// "not_applicable": karşılaştırılmaz, sapma değil; istenen "ignore" ise yine yönetilmiyor
	check("uygulanmaz", "demo_erisim=ic\n", setNA, "", read("dagitim"))
	check("uygulanmaz ama başarısız", "demo_erisim=ic\n", setUnknown, "", read("dagitim"), setRead{"ntp_durum", "0.2.0", "fail", 200, nil})
	check("uygulanmaz ve otomatik", "", setUnmanaged, "", read("dagitim"))
}

func TestSettingCardsInInfo(t *testing.T) {
	comp := t.TempDir()
	writePkg(t, comp, "demo", "0.2.0", setPkg)
	a := &App{serversDir: t.TempDir(), compDir: comp, stateDir: t.TempDir()}
	p := a.packageInfos(Server{Name: "web1"})[0]
	if len(p.SettingCards) != 1 || !reflect.DeepEqual(p.SettingCards[0], SettingCard{ID: "saat", Label: "Saat", Description: "d"}) {
		t.Fatalf("kartlar: %+v", p.SettingCards)
	}
	for _, s := range p.Settings {
		if want := map[string]string{"adim": "saat"}[s.ID]; s.Card != want {
			t.Errorf("%s kartı %q (beklenen %q)", s.ID, s.Card, want)
		}
	}
}

func TestSettingCardHealth(t *testing.T) {
	manifestWithSummary := strings.Replace(setPkg, `{"id":"saat","label":"Saat","description":"d"}`,
		`{"id":"saat","label":"Saat","summary":{"action":"ntp_durum","items":[
		  {"key":"ntp_senkron","label":"Senkron","ok":"yes"},
		  {"key":"ntp_kaynak_1","label":"Ofset","max_abs":1000,"unit":"ms"},
		  {"key":"liste","label":"Bilgi"},
		  {"key":"yok_boyle","label":"Eksik"}]}}`, 1)
	card := func(reads ...setRead) SettingCard {
		t.Helper()
		comp, srv, state := t.TempDir(), t.TempDir(), t.TempDir()
		writePkg(t, comp, "demo", "0.2.0", manifestWithSummary)
		sdir := filepath.Join(state, "demo", "web1")
		os.MkdirAll(sdir, 0o700)
		var log strings.Builder
		for _, r := range reads {
			fmt.Fprintf(&log, "%d|%s|%s|%s\n", r.epoch, r.ver, r.action, r.outcome)
			if r.keys != nil {
				os.WriteFile(filepath.Join(sdir, "result."+r.action), []byte(fmt.Sprintf("%d\n%s\n", r.epoch, strings.Join(r.keys, "\n"))), 0o600)
			}
		}
		os.WriteFile(filepath.Join(sdir, "results"), []byte(log.String()), 0o600)
		a := &App{serversDir: srv, compDir: comp, stateDir: state}
		return a.packageInfos(Server{Name: "web1"})[0].SettingCards[0]
	}
	items := func(c SettingCard) string {
		var out []string
		for _, h := range c.Health {
			out = append(out, h.Label+"="+h.Value+h.Unit+"/"+h.State)
		}
		return strings.Join(out, " ")
	}
	if c := card(); c.ReadAction != "ntp_durum" || c.Note != "henüz okunmadı" || c.Health != nil {
		t.Errorf("okunmamış: %+v", c)
	}
	good := card(ntpRead(100, "ntp_senkron=yes", "ntp_kaynak_1=-12.5", "liste=a+b"))
	if got := items(good); got != "Senkron=yes/ok Ofset=-12.5ms/ok Bilgi=a+b/" || good.Note != "" || good.Stale {
		t.Errorf("iyi: %q %+v", got, good)
	}
	if got := items(card(ntpRead(100, "ntp_senkron=no", "ntp_kaynak_1=-1500"))); got != "Senkron=no/warn Ofset=-1500ms/warn" {
		t.Errorf("kötü: %q", got)
	}
	if got := items(card(ntpRead(100, "ntp_senkron=unknown", "ntp_kaynak_1=abc"))); got != "Senkron=unknown/ Ofset=abcms/" {
		t.Errorf("bilinmeyen: %q", got)
	}
	if c := card(ntpRead(100, "ntp_senkron=yes"), setRead{"ntp_durum", "0.2.0", "fail", 200, nil}); c.Note != "son okuma başarısız" || c.Health != nil {
		t.Errorf("başarısız okumada eski sağlık gösterildi: %+v", c)
	}
	if c := card(setRead{"ntp_durum", "0.1.0", "ok", 100, []string{"ntp_senkron=yes"}}); !strings.Contains(c.Note, "0.1.0") || c.Health != nil {
		t.Errorf("eski sürüm: %+v", c)
	}
	if c := card(ntpRead(100, "ntp_senkron=yes"), setRead{"apply", "0.2.0", "ok", 300, nil}); !c.Stale {
		t.Errorf("eskimiş değil: %+v", c)
	}
}

func TestSettingMatches(t *testing.T) {
	long := strings.Repeat("a", 70)
	for _, c := range []struct {
		compare         string
		desired, actual []string
		want            bool
	}{
		{"ordered", []string{"a", "b"}, []string{"b", "a"}, false},
		{"ordered", []string{"a", "b"}, []string{"a", "b"}, true},
		{"set", []string{"a", "a", "b"}, []string{"b", "a"}, true},
		{"set", []string{"a"}, []string{"a", "b"}, false},
		{"exact", []string{long}, []string{long[:64]}, true},
		{"exact", []string{"a b"}, []string{"a_b"}, true},
		{"present", []string{"x"}, []string{"y"}, true},
		{"present", []string{"x"}, nil, false},
	} {
		if got := settingMatches(c.compare, c.desired, c.actual, nil); got != c.want {
			t.Errorf("%+v: %v", c, got)
		}
	}
}

// catalog: kart kurulum listesinde görünür; twofa: iki adımlı giriş ayarı, okuması `totp` anahtarı olan aç/kapa ayarıdır.
func TestSettingCatalogAndTwoFA(t *testing.T) {
	m := strings.NewReplacer(`"label":"Saat","description":"d"`, `"label":"Saat","icon":"🕒","catalog":true`, `"apply_via":["apply"],"card":"saat"`, `"apply_via":["apply"],"card":"saat","state":{"action":"totp_oku","key":"totp"}`,
		`"apply":{"cmd"`, `"totp_oku":{"cmd":"x","effects":[],"outputs":{"format":"keyvalue-line","keys":["totp"]}},"apply":{"cmd"`).Replace(setPkg)
	comp := t.TempDir()
	writePkg(t, comp, "demo", "0.2.0", m)
	a := &App{serversDir: t.TempDir(), compDir: comp, stateDir: t.TempDir()}
	p := a.packageInfos(Server{Name: "web1"})[0]
	if len(p.SettingCards) != 1 || !p.SettingCards[0].Catalog || p.SettingCards[0].Icon != "🕒" {
		t.Errorf("kartlar: %+v", p.SettingCards)
	}
	for _, s := range p.Settings {
		if s.TwoFA != (s.ID == "adim") {
			t.Errorf("%s: twofa=%v", s.ID, s.TwoFA)
		}
	}
}

// Başka platformun ayarı ve yalnız ondan oluşan kart gösterilmez; okuması olan ayar ve platform bilinmeyen sunucu etkilenmez.
func TestSettingsFilteredByPlatform(t *testing.T) {
	const pkg = `{"id":"demo","version":"0.2.0","sshpocket_api":1,"name":"Demo","description":"d","platform_var":"demo_plat",
 "actions":{"oku":{"cmd":"x","effects":[],"outputs":{"format":"keyvalue-line","keys":["a"]}},"apply":{"cmd":"x","effects":["changes-config"],"confirm":"yes-no"}},
 "vars":[{"name":"demo_plat","type":"string","default":"generic"},{"name":"demo_pve","type":"bool","default":false,"platforms":["proxmox-host"]},{"name":"demo_x","type":"string","default":""}],
 "settings":[{"id":"pve","label":"P","var":"demo_pve","apply_via":["apply"]},{"id":"pve_oku","label":"O","var":"demo_pve","apply_via":["apply"],"state":{"action":"oku","key":"a"}},
  {"id":"x","label":"X","var":"demo_x","apply_via":["apply"]}]}`
	comp, srv := t.TempDir(), t.TempDir()
	writePkg(t, comp, "demo", "0.2.0", pkg)
	_ = os.MkdirAll(filepath.Join(srv, "web1"), 0o700)
	a := &App{serversDir: srv, compDir: comp, stateDir: t.TempDir()}
	ids := func(vars, osName string) string {
		_ = os.WriteFile(filepath.Join(srv, "web1", "demo.vars"), []byte(vars), 0o600)
		var out []string
		for _, s := range a.packageInfos(Server{Name: "web1", OS: osName})[0].Settings {
			out = append(out, s.ID)
		}
		return strings.Join(out, ",")
	}
	if got := ids("", "ubuntu"); got != "pve_oku,x" {
		t.Errorf("genel sunucu: %s", got)
	}
	if got := ids("demo_plat=proxmox-host\n", "proxmox"); got != "pve,pve_oku,x" {
		t.Errorf("Proxmox: %s", got)
	}
	if got := ids("", "proxmox"); got != "pve,pve_oku,x" {
		t.Errorf("platform seçilmemiş: %s", got)
	}
}
