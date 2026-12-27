package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Sahte macOS `security`: -i standart girdiden "add-generic-password -U -a <hesap> -s <servis> -w <değer>" okur.
const fakeSecurity = `#!/bin/bash
S="$FAKE_KC"
case "$1" in
  -i) read -r cmdline; acct=""; val=""; set -- $cmdline
      while [ $# -gt 0 ]; do case "$1" in -a) acct="$2" ;; -w) val="$2" ;; esac; shift; done
      { grep -v "^$acct=" "$S" 2>/dev/null; echo "$acct=$val"; } > "$S.n"; mv "$S.n" "$S"; exit 0 ;;
  find-generic-password)
      grep -q "^$3=" "$S" 2>/dev/null || exit 44
      if [ "$5" = "-w" ] || [ "$6" = "-w" ]; then grep "^$3=" "$S" | tail -1 | cut -d= -f2-; fi; exit 0 ;;
  delete-generic-password) grep -q "^$3=" "$S" 2>/dev/null || exit 44; grep -v "^$3=" "$S" > "$S.n"; mv "$S.n" "$S"; exit 0 ;;
esac
exit 1
`

func knockApp(t *testing.T, env string) (*App, string) {
	t.Helper()
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "security"), []byte(fakeSecurity), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	kc := filepath.Join(t.TempDir(), "kc")
	t.Setenv("FAKE_KC", kc)
	srv := filepath.Join(t.TempDir(), "servers")
	os.MkdirAll(filepath.Join(srv, "kn"), 0o700)
	os.WriteFile(filepath.Join(srv, "kn", "server.env"), []byte(env), 0o600)
	return &App{serversDir: srv, host: "127.0.0.1:9999", token: "jeton", jobs: map[string]*Job{}, up: map[string]bool{}}, kc
}

func call(app *App, method, target, body string, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Host = "127.0.0.1:9999"
	req.AddCookie(&http.Cookie{Name: cookieName, Value: app.newSession()})
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	app.guard(app.knockHandler)(w, req)
	return w
}

var xhr = map[string]string{"X-Requested-With": "sshpocket", "Origin": "http://127.0.0.1:9999"}

func TestKnockAPIFlow(t *testing.T) {
	app, kc := knockApp(t, "IP=192.0.2.9\nUSER=u\nPORT=22\n")

	if w := call(app, "GET", "/api/knock?name=kn", "", nil); w.Code != 200 || !strings.Contains(w.Body.String(), `"enabled":false`) {
		t.Fatalf("ilk durum: %d %s", w.Code, w.Body)
	}
	w := call(app, "POST", "/api/knock", `{"name":"kn","action":"save","proto":"tcp","delay":"300","seq":"7001,7002,7003"}`, xhr)
	if w.Code != 200 {
		t.Fatalf("kaydet: %d %s", w.Code, w.Body)
	}
	if strings.Contains(w.Body.String(), "7001") {
		t.Error("yanıt diziyi içeriyor")
	}
	if b, _ := os.ReadFile(kc); !strings.Contains(string(b), "USBMonitor_KN_Knock=7001,7002,7003") {
		t.Errorf("Keychain'de dizi yok: %q", b)
	}
	w = call(app, "GET", "/api/knock?name=kn", "", nil)
	if !strings.Contains(w.Body.String(), `"hint":"7••1, 7••2, 7••3"`) {
		t.Errorf("yanıtta maskeli ipucu yok: %s", w.Body)
	}
	if !strings.Contains(w.Body.String(), `"enabled":true`) || !strings.Contains(w.Body.String(), `"hasSeq":true`) || strings.Contains(w.Body.String(), "7001") || strings.Contains(w.Body.String(), "7002") || strings.Contains(w.Body.String(), "7003") {
		t.Errorf("kayıttan sonra durum: %s", w.Body)
	}
	if w := call(app, "POST", "/api/knock", `{"name":"kn","action":"disable"}`, xhr); w.Code != 200 {
		t.Fatalf("kapat: %d %s", w.Code, w.Body)
	}
	if w := call(app, "GET", "/api/knock?name=kn", "", nil); !strings.Contains(w.Body.String(), `"hasSeq":false`) {
		t.Errorf("kapattıktan sonra: %s", w.Body)
	}
}

func TestKnockAPIRejects(t *testing.T) {
	app, kc := knockApp(t, "IP=192.0.2.9\nUSER=u\nPORT=22\n")
	cases := []struct {
		name, method, target, body string
		hdr                        map[string]string
		code                       int
	}{
		{"CSRF başlığı yok", "POST", "/api/knock", `{"name":"kn","action":"save","proto":"tcp","delay":"300","seq":"7001"}`, nil, 403},
		{"yabancı Origin", "POST", "/api/knock", `{"name":"kn","action":"save","proto":"tcp","delay":"300","seq":"7001"}`, map[string]string{"X-Requested-With": "sshpocket", "Origin": "http://kotu.example"}, 403},
		{"geçersiz dizi", "POST", "/api/knock", `{"name":"kn","action":"save","proto":"tcp","delay":"300","seq":"7001,abc"}`, xhr, 400},
		{"geçersiz protokol", "POST", "/api/knock", `{"name":"kn","action":"save","proto":"x","delay":"300","seq":"7001"}`, xhr, 400},
		{"yol gezme", "POST", "/api/knock", `{"name":"../kn","action":"disable"}`, xhr, 400},
		{"bilinmeyen eylem", "POST", "/api/knock", `{"name":"kn","action":"sil"}`, xhr, 400},
		{"bozuk gövde", "POST", "/api/knock", `{`, xhr, 400},
		{"aşırı büyük gövde", "POST", "/api/knock", `{"name":"kn","action":"disable","dolgu":"` + strings.Repeat("a", 5000) + `"}`, xhr, 400},
		{"GET geçersiz ad", "GET", "/api/knock?name=..%2Fx", "", nil, 400},
		{"PUT", "PUT", "/api/knock", "", xhr, 405},
	}
	for _, c := range cases {
		if w := call(app, c.method, c.target, c.body, c.hdr); w.Code != c.code {
			t.Errorf("%s: kod %d, beklenen %d (%s)", c.name, w.Code, c.code, strings.TrimSpace(w.Body.String()))
		}
	}
	if b, _ := os.ReadFile(kc); len(b) != 0 {
		t.Errorf("reddedilen isteklerden Keychain'e yazılmış: %q", b)
	}
	// çerezsiz istek
	req := httptest.NewRequest("GET", "/api/knock?name=kn", nil)
	req.Host = "127.0.0.1:9999"
	w := httptest.NewRecorder()
	app.guard(app.knockHandler)(w, req)
	if w.Code != 401 {
		t.Errorf("çerezsiz istek: %d", w.Code)
	}
}

// Aç/kapa ayarı: değer dosyasındaki true ile sunucunun "yes" yanıtı aynıdır (sapma değil). Özet, dizinin varlığını misafir modda kasadan okur.
// Sunucu son okumada hâlâ vuruş istiyorsa dizi silinmez; yalnız "force" siler.
func TestKnockSequenceIsKeptWhileServerStillKnocks(t *testing.T) {
	a, f := guestKnockApp(t)
	if err := f.m.create("ana-parola-1"); err != nil {
		t.Fatal(err)
	}
	a.compDir, a.stateDir = t.TempDir(), t.TempDir()
	dir := filepath.Join(a.compDir, "demo", "1.0.0")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(a.compDir, "demo", "current"), []byte("1.0.0\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "component.json"), []byte(`{"schema":1,"id":"demo","name":"Demo","version":"1.0.0","runner":"script",
	 "actions":{"oku":{"label":"o","cmd":"scripts/o.sh","effects":[],"outputs":{"format":"keyvalue-line","prefix":"SSHPOCKET_RESULT demo.oku","keys":["k","t"]}},
	  "yaz":{"label":"y","cmd":"scripts/y.sh","effects":["changes-config"],"requires_sudo":true,"confirm":"yes-no","secret_input":"knock_sequence","when_var":"demo_knock"}},
	 "vars":[{"name":"demo_knock","type":"bool","default":false,"description":"d"},{"name":"demo_totp","type":"bool","default":false,"description":"d"},{"name":"demo_ad","type":"string","default":"","description":"d"}],
	 "settings":[{"id":"knock","label":"K","var":"demo_knock","apply_via":["yaz"],"state":{"action":"oku","key":"k"}},
	  {"id":"totp","label":"T","var":"demo_totp","apply_via":["yaz"],"state":{"action":"oku","key":"t"}},
	  {"id":"ad","label":"A","var":"demo_ad","apply_via":["yaz"],"state":{"action":"oku","key":"t"}}]}`), 0o644)
	os.WriteFile(filepath.Join(a.serversDir, "web1", "demo.vars"), []byte("demo_knock=true\ndemo_totp=true\ndemo_ad=true\n"), 0o600)
	state := filepath.Join(a.stateDir, "demo", "web1")
	os.MkdirAll(state, 0o700)
	read := func(k, result string) {
		os.WriteFile(filepath.Join(state, "result.oku"), []byte("1798362000\nk="+k+"\nt=yes\n"), 0o600)
		os.WriteFile(filepath.Join(state, "results"), []byte("1798362000|1.0.0|oku|"+result+"\n"), 0o600)
	}
	post := func(body string) *httptest.ResponseRecorder {
		return call(a, "POST", "/api/knock", body, map[string]string{"X-Requested-With": "sshpocket", "Origin": "http://127.0.0.1:9999"})
	}
	save := func() {
		if w := post(`{"name":"web1","action":"save","proto":"tcp","delay":"0","seq":"7001,7002,7003"}`); w.Code != 200 {
			t.Fatalf("kaydet: %d %s", w.Code, w.Body)
		}
	}
	page := func() map[string]SettingInfo {
		w := httptest.NewRecorder()
		a.serverHandler(w, httptest.NewRequest("GET", "/api/server?name=web1", nil))
		var d struct {
			Packages []PackageInfo
			Knock    struct{ HasSeq bool }
		}
		if err := json.Unmarshal(w.Body.Bytes(), &d); err != nil || !d.Knock.HasSeq {
			t.Fatalf("özet kasadaki diziyi görmüyor (%v): %s", err, w.Body)
		}
		out := map[string]SettingInfo{}
		for _, p := range d.Packages {
			for _, x := range p.Settings {
				out[x.ID] = x
			}
		}
		return out
	}
	save()
	read("yes", "ok")
	g := page()
	if k := g["knock"]; k.Status != setMatch || !k.Bool || !k.Knock || strings.Join(k.Actual, ",") != "true" {
		t.Errorf("true/yes uyumlu değil: %+v", k)
	}
	if x := g["totp"]; x.Status != setMatch || x.Knock {
		t.Errorf("totp: %+v", x)
	}
	if x := g["ad"]; x.Status != setDrift || x.Bool { // yalnız bool değişkende çevrilir
		t.Errorf("metin değişkeni: %+v", x)
	}
	if w := post(`{"name":"web1","action":"disable"}`); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "hâlâ vuruş istiyor") {
		t.Fatalf("sunucu knock isterken silindi: %d %s", w.Code, w.Body)
	}
	page() // dizi duruyor
	if w := post(`{"name":"web1","action":"disable","force":true}`); w.Code != 200 {
		t.Fatalf("force: %d %s", w.Code, w.Body)
	}
	for _, c := range [][2]string{{"no", "ok"}, {"unknown", "ok"}, {"yes", "fail"}} {
		save()
		read(c[0], c[1])
		if w := post(`{"name":"web1","action":"disable"}`); w.Code != 200 {
			t.Errorf("%v: %d %s", c, w.Code, w.Body)
		}
	}
}

func TestBoolWord(t *testing.T) {
	for in, want := range map[string]string{"yes": "true", "on": "true", "evet": "true", "True": "true", "no": "false", "off": "false", "hayir": "false", "False": "false", "unset": "unset", "1": "1"} {
		if got := boolWord(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}
