package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"keylab/internal/servers"
)

// captureStd: f çalışırken os.Stdout ve os.Stderr'i yakalar (alt komutlar doğrudan bunlara yazar).
func captureStd(t *testing.T, f func() (int, bool)) (rc int, handled bool, stdout, stderr string) {
	t.Helper()
	oldOut, oldErr := os.Stdout, os.Stderr
	ro, wo, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	re, we, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout, os.Stderr = wo, we
	outC, errC := make(chan string), make(chan string)
	go func() { b, _ := io.ReadAll(ro); outC <- string(b) }()
	go func() { b, _ := io.ReadAll(re); errC <- string(b) }()
	defer func() { os.Stdout, os.Stderr = oldOut, oldErr }()
	rc, handled = f()
	wo.Close()
	we.Close()
	os.Stdout, os.Stderr = oldOut, oldErr
	return rc, handled, <-outC, <-errC
}

func sub(t *testing.T, args ...string) (int, bool, string, string) {
	t.Helper()
	return captureStd(t, func() (int, bool) { return subcommand(args) })
}

// Alt komutların kullanım/doğrulama yolları: çıkış kodu 2 ve kullanıcıya kullanım iletisi; hiçbiri ağa ya da gerçek sunucuya dokunmaz.
func TestSubcommandUsageAndValidation(t *testing.T) {
	d := t.TempDir()
	t.Setenv("SSHPOCKET_ROOT", d)
	t.Setenv("KEYLAB_ROOT", "")
	for _, c := range []struct {
		name string
		args []string
		want string // stderr'de geçmeli
	}{
		{"run argümansız", []string{"run"}, "kullanım: keylab run"},
		{"run eksik klasör", []string{"run", "-servers", d, "p", "e", "s"}, "kullanım: keylab run"},
		{"run fazla argüman", []string{"run", "-servers", d, "-components", d, "p", "e", "s", "x"}, "kullanım: keylab run"},
		{"run -servers eksik", []string{"run", "-components", d, "p", "e", "s"}, "kullanım: keylab run"},
		{"run bilinmeyen bayrak", []string{"run", "-bilinmeyen"}, ""},
		{"run -set ad=değer değil", []string{"run", "-set", "x", "-servers", d, "-components", d, "p", "e", "s"}, "geçersiz -set"},
		{"run -set geçersiz ad", []string{"run", "-set", "a b=1", "-servers", d, "-components", d, "p", "e", "s"}, "geçersiz -set"},
		{"run -set satır sonu", []string{"run", "-set", "a=b\nc", "-servers", d, "-components", d, "p", "e", "s"}, "geçersiz -set"},
		{"secret argümansız", []string{"secret"}, "kullanım: keylab secret"},
		{"secret fazla argüman", []string{"secret", "-servers", d, "-components", d, "p", "k", "s", "x"}, "kullanım: keylab secret"},
		{"secret bilinmeyen bayrak", []string{"secret", "-x"}, ""},
		{"keycopy argüman sayısı", []string{"keycopy", "u"}, "kullanım: keylab keycopy"},
		{"keycopy fazla argüman", []string{"keycopy", "u", "192.0.2.1", "22", "anahtar", "x"}, "kullanım: keylab keycopy"},
		{"keycopy geçersiz ana makine", []string{"keycopy", "kullanici", "a b", "22", "anahtar"}, ""},
		{"agent-add argüman sayısı", []string{"agent-add", "k"}, "kullanım: keylab agent-add"},
		{"agent-add geçersiz önek", []string{"agent-add", "k", "../x"}, "kullanım: keylab agent-add"},
		{"server-remove argüman sayısı", []string{"server-remove", "d"}, "kullanım: keylab server-remove"},
		{"server-remove fazla argüman", []string{"server-remove", "d", "ad", "x"}, "kullanım: keylab server-remove"},
		{"report argümansız", []string{"report"}, "kullanım: keylab report"},
		{"report -servers eksik", []string{"report", "-components", d}, "kullanım: keylab report"},
		{"report fazla argüman", []string{"report", "-servers", d, "-components", d, "p", "1", "x"}, "kullanım: keylab report"},
		{"components bilinmeyen alt komut", []string{"components", "bilinmeyen"}, "kullanım: components"},
		{"servers alt komutsuz", []string{"servers", "-servers", d}, "kullanım: servers"},
		{"servers bilinmeyen", []string{"servers", "-servers", d, "bilinmeyen"}, "kullanım: servers"},
		{"servers knock adsız", []string{"servers", "-servers", d, "knock"}, "kullanım: servers"},
		{"servers knock fazla", []string{"servers", "-servers", d, "knock", "a", "b"}, "kullanım: servers"},
		{"servers keychain fazla", []string{"servers", "-servers", d, "keychain", "a", "b"}, "kullanım: servers"},
		{"servers knock-send fazla", []string{"servers", "-servers", d, "knock-send", "a", "b"}, "kullanım: servers"},
		{"servers keychain adsız", []string{"servers", "-servers", d, "keychain"}, "kullanım: servers"},
		{"servers knock-send adsız", []string{"servers", "-servers", d, "knock-send"}, "kullanım: servers"},
		{"settings bilinmeyen", []string{"settings", "x"}, "kullanım: settings"},
		{"settings get fazla", []string{"settings", "get", "STATUS", "fazla"}, "kullanım: settings"},
		{"settings set eksik", []string{"settings", "set", "STATUS"}, "kullanım: settings"},
	} {
		rc, handled, _, errOut := sub(t, c.args...)
		if rc != 2 || !handled || !strings.Contains(errOut, c.want) {
			t.Errorf("%s: rc=%d handled=%v stderr=%q (beklenen rc=2, %q)", c.name, rc, handled, errOut, c.want)
		}
	}
	// tanınmayan komut ya da argümansız çağrı: alt komut değil
	for _, args := range [][]string{nil, {}, {"yok-boyle-komut"}, {"-x"}} {
		if rc, handled, _, _ := sub(t, args...); handled || rc != 0 {
			t.Errorf("%v: alt komut sayılmamalı (rc=%d handled=%v)", args, rc, handled)
		}
	}
}

func TestServersListAndReportAndVersion(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SSHPOCKET_ROOT", root)
	t.Setenv("KEYLAB_ROOT", "")
	t.Setenv("SSHPOCKET_SERVERS_DIR", "")
	t.Setenv("KEYLAB_SERVERS_DIR", "")
	srv := filepath.Join(root, "servers")
	rc, _, out, _ := sub(t, "servers", "-servers", srv, "list")
	if rc != 0 || !strings.Contains(out, "(sunucu yok)") {
		t.Errorf("boş liste: rc=%d %q", rc, out)
	}
	if err := servers.Write(srv, "web1", "192.0.2.10", "admin", "22", "", ""); err != nil {
		t.Fatal(err)
	}
	rc, _, out, _ = sub(t, "servers", "-servers", srv, "list")
	if rc != 0 || !strings.Contains(out, "web1") || strings.Contains(out, "(sunucu yok)") {
		t.Errorf("sunucu listesi: rc=%d %q", rc, out)
	}
	// -servers verilmezse kök/servers kullanılır
	rc, _, out, _ = sub(t, "servers", "list")
	if rc != 0 || !strings.Contains(out, "web1") {
		t.Errorf("varsayılan klasör: rc=%d %q", rc, out)
	}
	// components alt komutsuz: varsayılan "list"
	comp0 := filepath.Join(root, "comp0")
	os.MkdirAll(comp0, 0o755)
	rcDef, _, outDef, _ := sub(t, "components", "-root", root, "-servers", srv, "-components", comp0)
	rcList, _, outList, _ := sub(t, "components", "-root", root, "-servers", srv, "-components", comp0, "list")
	if rcDef != rcList || outDef != outList {
		t.Errorf("alt komutsuz components 'list' gibi davranmalı: rc %d/%d\n%q\n%q", rcDef, rcList, outDef, outList)
	}
	if rcDef == 2 {
		t.Errorf("alt komutsuz components kullanım hatası vermemeli: rc=%d", rcDef)
	}
	// rapor: paketsiz klasörlerle hata vermeden biter
	comp := filepath.Join(root, "components")
	os.MkdirAll(comp, 0o755)
	if rc, _, _, errOut := sub(t, "report", "-servers", srv, "-components", comp); rc != 0 {
		t.Errorf("boş rapor: rc=%d %q", rc, errOut)
	}
	// sürüm
	old := buildVersion
	buildVersion = "9.8.7"
	defer func() { buildVersion = old }()
	rc, handled, out, _ := sub(t, "version")
	if rc != 0 || !handled || strings.TrimSpace(out) != "sshpocket 9.8.7" {
		t.Errorf("version: rc=%d handled=%v %q", rc, handled, out)
	}
	for _, alias := range []string{"--version", "-V"} {
		if _, handled, out, _ := sub(t, alias); !handled || !strings.Contains(out, "sshpocket 9.8.7") {
			t.Errorf("%s: %q", alias, out)
		}
	}
}

func TestSettingsCommandRoundTrip(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SSHPOCKET_ROOT", root)
	t.Setenv("KEYLAB_ROOT", "")
	t.Setenv("SSHPOCKET_CONF", filepath.Join(root, "ayar.conf"))
	t.Setenv("KEYLAB_CONF", "")
	t.Setenv("SSHPOCKET_STATUS", "")
	t.Setenv("SSHPOCKET_STATUS_TIMEOUT", "")

	rc, _, out, _ := sub(t, "settings")
	if rc != 0 || !strings.Contains(out, "STATUS") || !strings.Contains(out, "on") || !strings.Contains(out, "(default)") {
		t.Errorf("varsayılanlar: rc=%d %q", rc, out)
	}
	if rc, _, _, errOut := sub(t, "settings", "set", "STATUS", "off"); rc != 0 {
		t.Fatalf("yazılamadı: %d %q", rc, errOut)
	}
	if rc, _, out, _ := sub(t, "settings", "get", "STATUS"); rc != 0 || strings.TrimSpace(out) != "off" {
		t.Errorf("get: rc=%d %q", rc, out)
	}
	if _, _, out, _ := sub(t, "settings"); !strings.Contains(out, "(file)") {
		t.Errorf("kaynak 'file' olmalı: %q", out)
	}
	// ortam değişkeni dosyadan baskın
	t.Setenv("SSHPOCKET_STATUS", "on")
	if _, _, out, _ := sub(t, "settings", "get", "STATUS"); strings.TrimSpace(out) != "on" {
		t.Errorf("ortam dosyayı ezmeli: %q", out)
	}
	if _, _, out, _ := sub(t, "settings"); !strings.Contains(out, "(env)") {
		t.Errorf("kaynak 'env' olmalı: %q", out)
	}
	// hatalar
	if rc, _, _, errOut := sub(t, "settings", "get", "YOK"); rc != 1 || !strings.Contains(errOut, "Bilinmeyen ayar: YOK") {
		t.Errorf("bilinmeyen anahtar get: rc=%d %q", rc, errOut)
	}
	if rc, _, _, errOut := sub(t, "settings", "set", "YOK", "1"); rc != 1 || !strings.Contains(errOut, "Bilinmeyen ayar") {
		t.Errorf("bilinmeyen anahtar set: rc=%d %q", rc, errOut)
	}
	if rc, _, _, errOut := sub(t, "settings", "set", "STATUS_TIMEOUT", "99"); rc != 1 || !strings.Contains(errOut, "Geçersiz değer") {
		t.Errorf("geçersiz değer: rc=%d %q", rc, errOut)
	}
}

func TestRunCmdHelpers(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SSHPOCKET_SERVERS_DIR", "")
	t.Setenv("KEYLAB_SERVERS_DIR", "")
	if got := serversDirOf("/bayrak", root); got != "/bayrak" {
		t.Errorf("bayrak önce gelmeli: %q", got)
	}
	t.Setenv("SSHPOCKET_SERVERS_DIR", "/ortam")
	if got := serversDirOf("", root); got != "/ortam" {
		t.Errorf("ortam ikinci: %q", got)
	}
	if got := serversDirOf("/bayrak", root); got != "/bayrak" {
		t.Errorf("bayrak ortamdan önce: %q", got)
	}
	t.Setenv("SSHPOCKET_SERVERS_DIR", "")
	if got := serversDirOf("", root); got != filepath.Join(root, "servers") {
		t.Errorf("varsayılan: %q", got)
	}

	t.Setenv("SSHPOCKET_CONF", "")
	t.Setenv("KEYLAB_CONF", "")
	if got := confFile(root); got != filepath.Join(root, "sshpocket.conf") {
		t.Errorf("varsayılan conf: %q", got)
	}
	t.Setenv("SSHPOCKET_CONF", "/baska.conf")
	if got := confFile(root); got != "/baska.conf" {
		t.Errorf("ortam conf: %q", got)
	}

	// fileExists yalnız düzenli dosya
	f := filepath.Join(root, "f")
	os.WriteFile(f, []byte("x"), 0o644)
	if !fileExists(f) || fileExists(root) || fileExists(filepath.Join(root, "yok")) {
		t.Error("fileExists: düzenli dosya true, klasör/yok false olmalı")
	}
	// signersPath: kökteki dosya önce; yoksa eski düzen sistem/<ad>
	os.WriteFile(filepath.Join(root, "ornek_signers"), []byte("k"), 0o644)
	if got := signersPath(root, "ornek_signers"); got != filepath.Join(root, "ornek_signers") {
		t.Errorf("kök dosyası: %q", got)
	}
	os.MkdirAll(filepath.Join(root, "sistem"), 0o755)
	os.WriteFile(filepath.Join(root, "sistem", "eski_signers"), []byte("k"), 0o644)
	if got := signersPath(root, "eski_signers"); got != filepath.Join(root, "sistem", "eski_signers") {
		t.Errorf("eski düzen: %q", got)
	}

	// versionOf: derleme sürümü > VERSION dosyası (ilk satır, boşluksuz) > unknown
	old := buildVersion
	defer func() { buildVersion = old }()
	buildVersion = ""
	if got := versionOf(root); got != "unknown" {
		t.Errorf("dosya yok: %q", got)
	}
	os.WriteFile(filepath.Join(root, "VERSION"), []byte("  4.1. 2 \nikinci satır\n"), 0o644)
	if got := versionOf(root); got != "4.1.2" {
		t.Errorf("VERSION ilk satır: %q", got)
	}
	os.WriteFile(filepath.Join(root, "VERSION"), []byte("\n\n"), 0o644)
	if got := versionOf(root); got != "unknown" {
		t.Errorf("boş VERSION: %q", got)
	}
	buildVersion = "7.7.7"
	if got := versionOf(root); got != "7.7.7" {
		t.Errorf("derleme sürümü önce: %q", got)
	}
}
