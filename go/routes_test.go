package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Gerçek yol tablosu (a.routes()) üstünden HTTP testleri: korumalar (Host/oturum/CSRF) ve arayüzün dayandığı JSON sözleşmesi.
// Tek tek işleyici testleri yol tablosuna hiç dokunmaz; bir uç korumasız kaydedilirse ya da yanlış işleyiciye bağlanırsa onları geçer.

const routeHost = "127.0.0.1:9999"

// routeApp: fikstür paketli, geçici klasörlü uygulama + gerçek mux + geçerli oturum çerezi.
func routeApp(t *testing.T) (*App, http.Handler, *http.Cookie) {
	t.Helper()
	dir := t.TempDir()
	a := &App{
		serversDir: filepath.Join(dir, "servers"), stateDir: filepath.Join(dir, "state"),
		compDir: fxComp(t, map[string]string{"utility": fxUtility, "kurulum": fxKurulum, "linux-hardening": fxHardening}),
		jobs:    map[string]*Job{}, up: map[string]bool{}, conn: map[string]string{},
		host: routeHost, token: "jeton",
	}
	if err := os.MkdirAll(a.serversDir, 0o700); err != nil {
		t.Fatal(err)
	}
	return a, a.routes(), &http.Cookie{Name: cookieName, Value: a.newSession()}
}

func routeDo(h http.Handler, method, path, body string, c *http.Cookie, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Host = routeHost
	if c != nil {
		req.AddCookie(c)
	}
	for k, v := range hdr {
		if k == "Host" {
			req.Host = v
			continue
		}
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

var csrf = map[string]string{"X-Requested-With": "sshpocket"}

// routePaths: routes.go'daki /api/ yolları ve her birinin a.guard(...) ile sarılıp sarılmadığı.
func routePaths(t *testing.T) (paths []string, unguarded []string) {
	t.Helper()
	src, err := os.ReadFile("routes.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range regexp.MustCompile(`mux\.HandleFunc\("(/api/[^"]*)", ([^\n]*)`).FindAllStringSubmatch(string(src), -1) {
		paths = append(paths, m[1])
		if !strings.HasPrefix(m[2], "a.guard(") {
			unguarded = append(unguarded, m[1])
		}
	}
	return
}

func TestRoutesEveryAPIEndpointIsGuarded(t *testing.T) {
	paths, unguarded := routePaths(t)
	if len(paths) < 40 {
		t.Fatalf("yol tablosu okunamadı ya da küçüldü: %d uç", len(paths))
	}
	if len(unguarded) != 0 {
		t.Fatalf("a.guard ile sarılmamış uçlar: %v", unguarded)
	}
	_, h, c := routeApp(t)
	for _, p := range paths {
		if strings.HasSuffix(p, "/") { // alt ağaç kaydı (örn. /api/vault/): bir alt yol dene
			p += "x"
		}
		if r := routeDo(h, http.MethodGet, p, "", c, map[string]string{"Host": "evil.example"}); r.Code != http.StatusForbidden {
			t.Errorf("%s: yanlış Host kabul edildi (kod %d)", p, r.Code)
		}
		if r := routeDo(h, http.MethodGet, p, "", nil, nil); r.Code != http.StatusUnauthorized {
			t.Errorf("%s: oturumsuz istek kabul edildi (kod %d)", p, r.Code)
		}
		if r := routeDo(h, http.MethodGet, p, "", &http.Cookie{Name: cookieName, Value: "uydurma"}, nil); r.Code != http.StatusUnauthorized {
			t.Errorf("%s: uydurma oturum kabul edildi (kod %d)", p, r.Code)
		}
		// durum değiştiren istek: başlıksız ve yabancı kaynaklı POST işleyiciye ulaşmadan reddedilir
		if r := routeDo(h, http.MethodPost, p, "{}", c, nil); r.Code != http.StatusForbidden {
			t.Errorf("%s: X-Requested-With'siz POST kabul edildi (kod %d)", p, r.Code)
		}
		if r := routeDo(h, http.MethodPost, p, "{}", c, map[string]string{"X-Requested-With": "sshpocket", "Origin": "http://evil.example"}); r.Code != http.StatusForbidden {
			t.Errorf("%s: yabancı Origin'li POST kabul edildi (kod %d)", p, r.Code)
		}
	}
}

func routeJSON(t *testing.T, r *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	if r.Code != http.StatusOK {
		t.Fatalf("kod %d: %s", r.Code, r.Body.String())
	}
	if ct := r.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("içerik türü %q", ct)
	}
	var m map[string]any
	if err := json.Unmarshal(r.Body.Bytes(), &m); err != nil {
		t.Fatalf("JSON değil: %v\n%s", err, r.Body.String())
	}
	return m
}

// Arayüzün her açılışta okuduğu uçlar: anahtarlar sözleşmedir (webtest kayıtlı yanıtları bunlara dayanır).
func TestRoutesReadEndpointsKeepContract(t *testing.T) {
	a, h, c := routeApp(t)
	if code, err := a.createServer("vm1", "192.0.2.10", "admin", "22", ""); err != nil {
		t.Fatalf("sunucu oluşturulamadı (%d): %v", code, err)
	}
	for path, keys := range map[string][]string{
		"/api/home":            {"servers", "packages", "indexSerial"},
		"/api/packages":        {"packages", "servers"},
		"/api/server?name=vm1": {"server", "packages", "knock", "prep", "session"},
	} {
		m := routeJSON(t, routeDo(h, http.MethodGet, path, "", c, nil))
		for _, k := range keys {
			if _, ok := m[k]; !ok {
				t.Errorf("%s: %q anahtarı yok (var: %v)", path, k, keysOf(m))
			}
		}
	}
	// sunucu listesi yeni sunucuyu içerir
	home := routeJSON(t, routeDo(h, http.MethodGet, "/api/home", "", c, nil))
	if b, _ := json.Marshal(home["servers"]); !strings.Contains(string(b), `"vm1"`) {
		t.Errorf("/api/home sunucuları: vm1 yok: %s", b)
	}
	// paket katalogu: fikstür paketleri görünür
	pk, _ := json.Marshal(routeJSON(t, routeDo(h, http.MethodGet, "/api/packages", "", c, nil))["packages"])
	for _, id := range []string{"utility", "kurulum", "linux-hardening"} {
		if !strings.Contains(string(pk), `"`+id+`"`) {
			t.Errorf("/api/packages: %s yok", id)
		}
	}
	// olmayan sunucu 404, geçersiz ad 400; yanlış yöntem 405
	if r := routeDo(h, http.MethodGet, "/api/server?name=yok", "", c, nil); r.Code != http.StatusNotFound {
		t.Errorf("olmayan sunucu: kod %d", r.Code)
	}
	if r := routeDo(h, http.MethodGet, "/api/server?name=../x", "", c, nil); r.Code != http.StatusBadRequest {
		t.Errorf("geçersiz sunucu adı: kod %d", r.Code)
	}
	if r := routeDo(h, http.MethodGet, "/api/server-rename", "", c, nil); r.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET ile yeniden adlandırma: kod %d", r.Code)
	}
}

func keysOf(m map[string]any) []string {
	var k []string
	for x := range m {
		k = append(k, x)
	}
	return k
}

func TestRoutesServerLifecycle(t *testing.T) {
	_, h, c := routeApp(t)
	post := func(path, body string) *httptest.ResponseRecorder {
		return routeDo(h, http.MethodPost, path, body, c, csrf)
	}

	if r := post("/api/server-create", `{"Name":"vm1","Host":"192.0.2.10","User":"admin","Port":"22"}`); r.Code != http.StatusOK || !strings.Contains(r.Body.String(), `"ok":true`) {
		t.Fatalf("oluşturma: kod %d %s", r.Code, r.Body.String())
	}
	if r := post("/api/server-create", `{"Name":"vm1","Host":"192.0.2.10","User":"admin","Port":"22"}`); r.Code != http.StatusConflict {
		t.Errorf("aynı ad yeniden oluşturuldu (üzerine yazma): kod %d", r.Code)
	}
	if r := post("/api/server-create", `{"Name":"x y","Host":"192.0.2.10","User":"admin"}`); r.Code != http.StatusBadRequest {
		t.Errorf("geçersiz ad kabul edildi: kod %d", r.Code)
	}
	if r := post("/api/server-create", `bozuk`); r.Code != http.StatusBadRequest {
		t.Errorf("bozuk gövde: kod %d", r.Code)
	}
	if r := post("/api/server-rename", `{"Old":"vm1","New":"vm2"}`); r.Code != http.StatusOK {
		t.Fatalf("yeniden adlandırma: kod %d %s", r.Code, r.Body.String())
	}
	if r := routeDo(h, http.MethodGet, "/api/server?name=vm1", "", c, nil); r.Code != http.StatusNotFound {
		t.Errorf("eski ad hâlâ var: kod %d", r.Code)
	}
	if r := routeDo(h, http.MethodGet, "/api/server?name=vm2", "", c, nil); r.Code != http.StatusOK {
		t.Errorf("yeni ad yok: kod %d", r.Code)
	}
	if r := post("/api/server-rename", `{"Old":"yok","New":"vm3"}`); r.Code == http.StatusOK {
		t.Errorf("olmayan sunucu yeniden adlandırıldı")
	}
}

// Değişken yazma uçtan uca (HTTP): doğrulama, uyarı eşiğinde onay isteme, onayla yazma.
func TestRoutesVarsFlow(t *testing.T) {
	a, h, c := routeApp(t)
	if code, err := a.createServer("vm1", "192.0.2.10", "admin", "22", ""); err != nil {
		t.Fatalf("sunucu (%d): %v", code, err)
	}
	post := func(body string) (*httptest.ResponseRecorder, map[string]any) {
		r := routeDo(h, http.MethodPost, "/api/vars", body, c, csrf)
		var m map[string]any
		_ = json.Unmarshal(r.Body.Bytes(), &m)
		return r, m
	}
	if r, m := post(`{"Server":"vm1","Package":"utility","Name":"utility_locale","Value":"en_US.UTF-8","Action":"set"}`); r.Code != http.StatusOK || m["ok"] != true {
		t.Fatalf("geçerli yazma: kod %d %s", r.Code, r.Body.String())
	}
	if b, _ := os.ReadFile(filepath.Join(a.serversDir, "vm1", "utility.vars")); !strings.Contains(string(b), "utility_locale=en_US.UTF-8") {
		t.Errorf("değer dosyaya yazılmadı: %q", b)
	}
	// okuma: yazılan değer şemada görünür
	g := routeJSON(t, routeDo(h, http.MethodGet, "/api/vars?server=vm1&package=utility", "", c, nil))
	if b, _ := json.Marshal(g["vars"]); !strings.Contains(string(b), "en_US.UTF-8") {
		t.Errorf("GET /api/vars yazılan değeri göstermiyor: %s", b)
	}
	// geçersiz değer ve geçersiz eylem
	if r, m := post(`{"Server":"vm1","Package":"kurulum","Name":"kurulum_yazilim","Value":"oracle","Action":"set"}`); r.Code != http.StatusBadRequest || m["error"] == nil {
		t.Errorf("geçersiz enum değeri: kod %d %s", r.Code, r.Body.String())
	}
	if r, _ := post(`{"Server":"vm1","Package":"utility","Name":"utility_locale","Value":"x","Action":"sil"}`); r.Code != http.StatusBadRequest {
		t.Errorf("geçersiz eylem: kod %d", r.Code)
	}
	if r, _ := post(`{"Server":"../x","Package":"utility","Name":"utility_locale","Value":"x","Action":"set"}`); r.Code != http.StatusBadRequest {
		t.Errorf("yol geçişli sunucu adı: kod %d", r.Code)
	}
	// uyarı eşiği: onaysız 409 + needAck, dosya oluşmaz; onayla yazılır
	warn := `{"Server":"vm1","Package":"linux-hardening","Name":"hardening_ssh_disable_password","Value":"false","Action":"set"`
	if r, m := post(warn + `}`); r.Code != http.StatusConflict || m["needAck"] != true {
		t.Errorf("onaysız uyarılı değer: kod %d %s", r.Code, r.Body.String())
	}
	if _, err := os.Stat(filepath.Join(a.serversDir, "vm1", "linux-hardening.vars")); err == nil {
		t.Error("onaysız uyarılı değer yazıldı")
	}
	if r, m := post(warn + `,"Ack":true}`); r.Code != http.StatusOK || m["warn"] != true {
		t.Errorf("onayla yazma: kod %d %s", r.Code, r.Body.String())
	}
}
