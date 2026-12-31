//go:build !windows

package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Dosyalar sekmesi: gerçek yol tablosu + gerçek sftp-server. PATH'teki sahte ssh, uzak komut yerine sftp-server'ı başlatır; "sunucu" ayrı bir
// geçici klasördür.
type filesRig struct {
	t             *testing.T
	a             *App
	h             http.Handler
	c             *http.Cookie
	home, remote  string
	sshArgs, gate string
}

func newFilesRig(t *testing.T) *filesRig {
	t.Helper()
	bin := ""
	for _, p := range []string{"/usr/libexec/sftp-server", "/usr/lib/openssh/sftp-server", "/usr/libexec/openssh/sftp-server", "/usr/lib/ssh/sftp-server"} {
		if _, err := os.Stat(p); err == nil {
			bin = p
		}
	}
	if bin == "" {
		t.Skip("sftp-server yok")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := &filesRig{t: t, home: filepath.Join(root, "ev"), remote: filepath.Join(root, "sunucu"), sshArgs: filepath.Join(root, "args"), gate: filepath.Join(root, "kapali")}
	for _, d := range []string{r.home, r.remote, filepath.Join(root, "bin")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	script := "#!/bin/sh\necho \"$*\" >> '" + r.sshArgs + "'\nif [ -e '" + r.gate + "' ]; then echo 'Permission denied (publickey).' >&2; exit 255; fi\ncd '" + r.remote + "' && exec " + bin + "\n"
	if err := os.WriteFile(filepath.Join(root, "bin", "ssh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Join(root, "bin")+":"+os.Getenv("PATH"))
	t.Setenv("HOME", r.home)
	r.a, r.h, r.c = routeApp(t)
	if _, err := r.a.createServer("vm1", "192.0.2.10", "admin", "2222", ""); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.a.stopFiles)
	return r
}

func (r *filesRig) post(path string, body any, want int) map[string]any {
	r.t.Helper()
	b, _ := json.Marshal(body)
	rec := routeDo(r.h, http.MethodPost, path, string(b), r.c, csrf)
	if rec.Code != want {
		r.t.Fatalf("%s %s: kod %d (beklenen %d): %s", path, b, rec.Code, want, rec.Body)
	}
	if want != http.StatusOK {
		return map[string]any{"text": rec.Body.String()}
	}
	return routeJSON(r.t, rec)
}

type o = map[string]any

func (r *filesRig) copy(up bool, from, to, exists string, names ...string) map[string]any {
	r.t.Helper()
	r.post("/api/files/copy", o{"server": "vm1", "up": up, "from": from, "to": to, "names": names, "exists": exists}, 200)
	return r.wait()
}

func (r *filesRig) wait() map[string]any {
	r.t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		v := routeJSON(r.t, routeDo(r.h, http.MethodGet, "/api/files/job?server=vm1", "", r.c, nil))
		if s := v["state"]; s != "scan" && s != "copy" {
			return v
		}
	}
	r.t.Fatal("aktarım bitmedi")
	return nil
}

func (r *filesRig) write(p, s string) {
	r.t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *filesRig) want(p, s string) {
	r.t.Helper()
	if b, err := os.ReadFile(p); err != nil || string(b) != s {
		r.t.Errorf("%s: %q %v, beklenen %q", p, b, err, s)
	}
}

func (r *filesRig) noParts() {
	r.t.Helper()
	_ = filepath.WalkDir(filepath.Dir(r.home), func(p string, _ os.DirEntry, _ error) error {
		if strings.HasSuffix(p, ".part") {
			r.t.Errorf("geçici dosya kaldı: %s", p)
		}
		return nil
	})
}

func names(m map[string]any) string {
	var out []string
	for _, e := range m["entries"].([]any) {
		out = append(out, e.(map[string]any)["name"].(string))
	}
	return strings.Join(out, " ")
}

func TestFilesListAndMkdir(t *testing.T) {
	r := newFilesRig(t)
	r.write(filepath.Join(r.remote, "b.txt"), "x")
	r.write(filepath.Join(r.remote, "alt", "c"), "x")
	_ = os.Symlink("alt", filepath.Join(r.remote, "zbag"))
	m := r.post("/api/files/list", o{"side": "remote", "server": "vm1"}, 200)
	if m["path"] != r.remote || names(m) != "alt zbag b.txt" || m["parent"] != filepath.Dir(r.remote) {
		t.Errorf("uzak liste: %v", m)
	}
	r.post("/api/files/mkdir", o{"side": "remote", "server": "vm1", "path": r.remote, "name": "yeni"}, 200)
	r.post("/api/files/mkdir", o{"side": "remote", "server": "vm1", "path": r.remote, "name": "yeni"}, 409)
	r.post("/api/files/mkdir", o{"side": "remote", "server": "vm1", "path": r.remote, "name": "../kacis"}, 400)
	r.post("/api/files/mkdir", o{"side": "local", "path": r.home, "name": "yerel"}, 200)
	if m = r.post("/api/files/list", o{"side": "local"}, 200); m["path"] != r.home || names(m) != "yerel" {
		t.Errorf("yerel liste: %v", m)
	}
	if e := r.post("/api/files/list", o{"side": "remote", "server": "vm1", "path": "/yok/boyle"}, 409); !strings.Contains(e["text"].(string), "sunucuda böyle bir") {
		t.Errorf("uzak hata bu bilgisayara mal edildi: %v", e)
	}
	// tek bağlantı yeniden kullanılır ve güvenli seçeneklerle açılır
	b, _ := os.ReadFile(r.sshArgs)
	if n := strings.Count(string(b), "\n"); n != 1 {
		t.Errorf("%d bağlantı açıldı", n)
	}
	for _, w := range []string{"BatchMode=yes", "StrictHostKeyChecking=yes", "-p 2222", "-s admin@192.0.2.10 sftp"} {
		if !strings.Contains(string(b), w) {
			t.Errorf("ssh seçeneği yok: %s\n%s", w, b)
		}
	}
	// kopan bağlantı kendiliğinden yenilenir
	r.a.files.mu.Lock()
	c := r.a.files.conns["vm1"]
	r.a.files.mu.Unlock()
	_ = c.Close()
	r.post("/api/files/list", o{"side": "remote", "server": "vm1"}, 200)
}

func TestFilesConnectErrorsAreExplained(t *testing.T) {
	r := newFilesRig(t)
	r.write(r.gate, "")
	if e := r.post("/api/files/list", o{"side": "remote", "server": "vm1"}, 502); !strings.Contains(e["text"].(string), "Anahtar reddedildi") {
		t.Errorf("neden yazmıyor: %v", e)
	}
	r.write(filepath.Join(r.home, "a"), "1")
	if v := r.copy(true, r.home, r.remote, "ask", "a"); v["state"] != "error" || !strings.Contains(v["error"].(string), "Anahtar reddedildi") {
		t.Errorf("aktarım hatası: %v", v)
	}
	r.post("/api/files/list", o{"side": "remote", "server": "yok"}, 404)
}

func TestFilesFence(t *testing.T) {
	r := newFilesRig(t)
	ssh := filepath.Join(r.home, ".ssh")
	r.write(filepath.Join(ssh, "id_x"), "gizli")
	_ = os.Symlink(ssh, filepath.Join(r.home, "masum"))
	_ = os.Mkdir(filepath.Join(ssh, "alt"), 0o700)
	_ = os.Symlink(filepath.Join(ssh, "alt"), filepath.Join(r.home, "arka")) // yasak klasörün İÇİNE giden bağ
	key := filepath.Join(r.home, "anahtarlar", "ozel")
	r.write(key, "gizli")
	kl := filepath.Join(r.home, "keylab") // KeyLab klasörleri açık kökün içinde olsa da kapalıdır
	_ = os.Mkdir(kl, 0o700)
	if err := os.Rename(r.a.serversDir, filepath.Join(kl, "servers")); err != nil {
		t.Fatal(err)
	}
	r.a.serversDir, r.a.stateDir = filepath.Join(kl, "servers"), filepath.Join(kl, "state")
	env := filepath.Join(r.a.serversDir, "vm1", "server.env")
	b, _ := os.ReadFile(env)
	r.write(env, strings.TrimRight(string(b), "\n")+"\nKEY=\""+key+"\"\n")
	if s, _ := r.a.findServerQuiet("vm1"); s.keyPath != key {
		t.Fatalf("deney kurulamadı: anahtar yolu %q", s.keyPath)
	}
	_ = os.MkdirAll(r.a.stateDir, 0o700)
	for _, p := range []string{ssh, filepath.Join(r.home, "masum"), filepath.Join(r.home, "arka"), filepath.Join(r.home, "x", "..", ".ssh"), r.a.serversDir, filepath.Join(r.a.serversDir, "vm1"), r.a.stateDir} {
		if e := r.post("/api/files/list", o{"side": "local", "path": p}, 409); p != filepath.Join(r.home, "x", "..", ".ssh") && !strings.Contains(e["text"].(string), "KeyLab bu klasörü açmaz") {
			t.Errorf("%s: %v", p, e)
		}
		if p != filepath.Join(r.home, "x", "..", ".ssh") {
			r.post("/api/files/copy", o{"server": "vm1", "up": true, "from": p, "to": r.remote, "names": []string{"id_x"}, "exists": "ask"}, 409)
			r.post("/api/files/copy", o{"server": "vm1", "from": r.remote, "to": p, "names": []string{"id_x"}, "exists": "ask"}, 409)
		}
	}
	// ev klasörü seçilse bile içindeki yasaklar gitmez; geri kalan gider
	r.write(filepath.Join(r.home, "not"), "n")
	v := r.copy(true, r.home, r.remote, "ask", ".ssh", "masum", "anahtarlar", "not")
	if v["state"] != "done" || v["failed"].(float64) != 2 {
		t.Errorf("sonuç: %v", v)
	}
	r.want(filepath.Join(r.remote, "not"), "n")
	for _, p := range []string{".ssh", "masum", "anahtarlar/ozel"} {
		if _, err := os.Lstat(filepath.Join(r.remote, p)); err == nil {
			t.Errorf("%s sunucuya gitti", p)
		}
	}
	// sunucudaki .ssh, bu bilgisayardakinin üstüne inmez; hiç yokken de oluşturulmaz
	r.write(filepath.Join(r.remote, ".ssh", "authorized_keys"), "saldirgan")
	r.copy(false, r.remote, r.home, "overwrite", ".ssh")
	_ = os.Rename(ssh, filepath.Join(r.home, "eski"))
	if v := r.copy(false, r.remote, r.home, "overwrite", ".ssh"); v["failed"].(float64) != 1 {
		t.Errorf("sonuç: %v", v)
	}
	if _, err := os.Lstat(ssh); err == nil {
		t.Error(".ssh oluşturuldu")
	}
}

// Ekran "bitti" dedikten sonra bağlantı henüz kapanmamışken başlatılan yeni aktarım reddedilmez; süren aktarım reddettirir.
func TestFilesNextCopyRightAfterDone(t *testing.T) {
	r := newFilesRig(t)
	r.write(filepath.Join(r.home, "a"), "1")
	old := &xfer{id: "eski", req: xferReq{Server: "vm1"}, cancel: func() {}, ended: make(chan struct{})}
	defer close(old.ended)
	r.a.files.mu.Lock()
	r.a.files.jobs = map[string]*xfer{"eski": old}
	r.a.files.mu.Unlock()
	for _, state := range []string{"scan", "copy"} {
		old.set(func(v *xferView) { v.State = state })
		r.post("/api/files/copy", o{"server": "vm1", "up": true, "from": r.home, "to": r.remote, "names": []string{"a"}, "exists": "ask"}, 409)
	}
	old.set(func(v *xferView) { v.State = "done" })
	if v := r.copy(true, r.home, r.remote, "ask", "a"); v["state"] != "done" {
		t.Errorf("sonuç: %v", v)
	}
}

// Bu bilgisayarda yalnız ev klasörü ve takılı diskler açılır: yazarak, bağla ya da "../" ile dışarı çıkılamaz.
func TestFilesStayInsideRoots(t *testing.T) {
	r := newFilesRig(t)
	out := filepath.Join(filepath.Dir(r.home), "ev-disi") // adı ev klasörünün adıyla başlar
	r.write(filepath.Join(out, "a"), "1")
	_ = os.Symlink(out, filepath.Join(r.home, "bag"))
	r.write(filepath.Join(r.remote, "a"), "1")
	for _, p := range []string{"/", "/etc", "/yok-boyle", out, r.home + "/../ev-disi", filepath.Join(r.home, "bag")} {
		for _, e := range []map[string]any{
			r.post("/api/files/list", o{"side": "local", "path": p}, 409),
			r.post("/api/files/mkdir", o{"side": "local", "path": p, "name": "yeni"}, 409),
			r.post("/api/files/copy", o{"server": "vm1", "up": true, "from": p, "to": r.remote, "names": []string{"a"}, "exists": "ask"}, 409),
			r.post("/api/files/copy", o{"server": "vm1", "from": r.remote, "to": p, "names": []string{"a"}, "exists": "overwrite"}, 409),
		} {
			if !strings.Contains(e["text"].(string), "yalnız ev klasörünüzü") {
				t.Errorf("%s: %v", p, e)
			}
		}
	}
	m := r.post("/api/files/list", o{"side": "local"}, 200)
	if m["parent"] != "" || m["roots"].([]any)[0] != r.home || m["entries"].([]any)[0].(map[string]any)["blocked"] != true {
		t.Errorf("ev klasörü: %v", m)
	}
	f := r.a.localFence()
	for _, p := range []string{"", ".", r.home + "/a/../../x", r.home + "x", r.home + "/a\x00"} {
		if got, err := f.within(p); err == nil {
			t.Errorf("within(%q) = %q", p, got)
		}
	}
}

func TestFilesTransferBothWays(t *testing.T) {
	r := newFilesRig(t)
	big := strings.Repeat("satır\n", 400000)
	r.write(filepath.Join(r.home, "p", "a b.txt"), "bir")
	r.write(filepath.Join(r.home, "p", "alt", "büyük"), big)
	_ = os.MkdirAll(filepath.Join(r.home, "p", "bos"), 0o755)
	_ = os.Symlink("a b.txt", filepath.Join(r.home, "p", "bag"))
	_ = os.Chmod(filepath.Join(r.home, "p", "a b.txt"), 0o777)
	v := r.copy(true, r.home, r.remote, "ask", "p")
	if v["state"] != "done" || v["done"].(float64) != 2 || v["failed"].(float64) != 0 || v["noteN"].(float64) != 1 || v["sent"] != v["bytes"] {
		t.Fatalf("gönderme: %v", v)
	}
	r.want(filepath.Join(r.remote, "p", "a b.txt"), "bir")
	r.want(filepath.Join(r.remote, "p", "alt", "büyük"), big)
	if st, err := os.Stat(filepath.Join(r.remote, "p", "bos")); err != nil || !st.IsDir() {
		t.Error("boş klasör gitmedi")
	}
	if st, _ := os.Stat(filepath.Join(r.remote, "p", "a b.txt")); st.Mode().Perm() != 0o755 {
		t.Errorf("izin: %v", st.Mode())
	}
	_ = os.MkdirAll(filepath.Join(r.home, "geri"), 0o755)
	if v = r.copy(false, r.remote, filepath.Join(r.home, "geri"), "ask", "p"); v["state"] != "done" || v["done"].(float64) != 2 {
		t.Fatalf("indirme: %v", v)
	}
	r.want(filepath.Join(r.home, "geri", "p", "alt", "büyük"), big)
	r.noParts()
	if b, _ := os.ReadFile(r.a.auditFile()); !strings.Contains(string(b), "files:upload\tvm1\tdone 2/2 dosya") || strings.Contains(string(b), "a b.txt") {
		t.Errorf("denetim kaydı: %s", b)
	}
}

func TestFilesConflicts(t *testing.T) {
	r := newFilesRig(t)
	for _, up := range []bool{true, false} {
		from, to := r.home, r.remote
		if !up {
			from, to = r.remote, r.home
		}
		d := map[bool]string{true: "git", false: "gel"}[up]
		r.write(filepath.Join(from, d, "var"), "yeni")
		r.write(filepath.Join(from, d, "ilk"), "yeni")
		r.write(filepath.Join(to, d, "var"), "eski")
		r.write(filepath.Join(to, d, "fazla"), "dokunma")
		_ = os.Chmod(filepath.Join(to, d, "var"), 0o600)
		v := r.copy(up, from, to, "ask", d)
		if v["state"] != "conflict" || v["conflictN"].(float64) != 1 || v["conflicts"].([]any)[0] != d+"/var" {
			t.Fatalf("up=%v çakışma: %v", up, v)
		}
		if _, err := os.Stat(filepath.Join(to, d, "ilk")); err == nil {
			t.Error("sormadan kopyaladı")
		}
		if v = r.copy(up, from, to, "skip", d); v["done"].(float64) != 1 || v["skipped"].(float64) != 1 {
			t.Errorf("atla: %v", v)
		}
		r.want(filepath.Join(to, d, "var"), "eski")
		r.want(filepath.Join(to, d, "ilk"), "yeni")
		if v = r.copy(up, from, to, "overwrite", d); v["done"].(float64) != 2 {
			t.Errorf("üzerine yaz: %v", v)
		}
		r.want(filepath.Join(to, d, "var"), "yeni")
		r.want(filepath.Join(to, d, "fazla"), "dokunma")
		if st, _ := os.Stat(filepath.Join(to, d, "var")); st.Mode().Perm() != 0o600 {
			t.Errorf("hedefin izni değişti: %v", st.Mode())
		}
		// tür uyuşmazlığı: "üzerine yaz" klasörü silmez
		r.write(filepath.Join(from, d+"2"), "dosya")
		r.write(filepath.Join(to, d+"2", "ic"), "kalmali")
		if v = r.copy(up, from, to, "overwrite", d+"2"); v["failed"].(float64) != 1 {
			t.Errorf("tür: %v", v)
		}
		r.want(filepath.Join(to, d+"2", "ic"), "kalmali")
	}
	r.noParts()
}

func TestFilesCancelAndGates(t *testing.T) {
	r := newFilesRig(t)
	f, err := os.Create(filepath.Join(r.home, "dev"))
	if err != nil {
		t.Fatal(err)
	}
	_ = f.Truncate(6 << 30) // seyrek: yer kaplamaz, aktarımı uzun sürer
	_ = f.Close()
	v := r.post("/api/files/copy", o{"server": "vm1", "up": true, "from": r.home, "to": r.remote, "names": []string{"dev"}, "exists": "ask"}, 200)
	for end := time.Now().Add(20 * time.Second); r.a.xferBy(func(*xfer) bool { return true }).view().Sent == 0; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("aktarım başlamadı")
		}
	}
	if !r.a.anythingRunning() {
		t.Error("süren aktarım 'çalışıyor' sayılmalı (kasa kilidi, çıkış)")
	}
	r.post("/api/files/copy", o{"server": "vm1", "up": true, "from": r.home, "to": r.remote, "names": []string{"dev"}, "exists": "ask"}, 409)
	r.post("/api/quit", o{}, 409)
	r.post("/api/files/job", o{"id": v["id"]}, 200)
	if v = r.wait(); v["state"] != "cancelled" {
		t.Errorf("iptal: %v", v)
	}
	if _, err := os.Stat(filepath.Join(r.remote, "dev")); err == nil {
		t.Error("yarım dosya yerine geçti")
	}
	r.noParts()
	for _, bad := range []o{
		{"server": "vm1", "up": true, "from": r.home, "to": r.remote, "names": []string{"../x"}, "exists": "ask"},
		{"server": "vm1", "up": true, "from": r.home, "to": r.remote, "names": []string{"dev"}, "exists": ""},
		{"server": "vm1", "up": true, "from": r.home, "to": "goreli", "names": []string{"dev"}, "exists": "ask"},
		{"server": "vm1", "up": true, "from": r.home, "to": r.remote, "names": []string{}, "exists": "ask"},
	} {
		r.post("/api/files/copy", bad, 400)
	}
}
