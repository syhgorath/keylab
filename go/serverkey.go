package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"keylab/internal/cli"
	"keylab/internal/platform"
	"keylab/internal/servers"
)

// Sunucunun SSH anahtarı: hangi dosya, denendi mi, bu bilgisayarda başka hangi anahtarlar var. Özel anahtarın içeriği okunmaz (yalnız
// dosyanın "PRIVATE KEY" başlığına bakılır), kopyalanmaz ve arayüze gitmez; parmak izini ssh-keygen verir. Değiştirme görev terminalinde
// koşar (serverkey_cmd.go): yeni anahtarla giriş çalışmadan geçilmez.

// envKeyPath: server.env'deki KEY (yoksa ya da kullanılamaz biçimdeyse klasördeki id_ed25519_<ad>).
func envKeyPath(dir, name, key string) string {
	if strings.HasPrefix(key, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			key = filepath.Join(h, key[2:])
		}
	}
	if filepath.IsAbs(key) && !strings.ContainsAny(key, "\n\r") {
		return key
	}
	return filepath.Join(dir, "id_ed25519_"+name)
}

// tildePath: ev klasörü altındaki yol "~/…" yazılır (başka kullanıcı adında da geçerli kalır).
func tildePath(p string) string {
	if h, err := os.UserHomeDir(); err == nil && strings.HasPrefix(p, h+string(os.PathSeparator)) {
		return "~/" + filepath.ToSlash(p[len(h)+1:])
	}
	return p
}

type keyInfo struct {
	Path string `json:"path"` // "~/…" ya da mutlak
	Type string `json:"type"` // ED25519, RSA 4096…; okunamadıysa boş
	FP   string `json:"fp"`   // SHA256:…
	Weak bool   `json:"weak"` // DSA ya da 2048 bitten kısa RSA
}

type keyState struct {
	Name     string    `json:"name"`
	Current  keyInfo   `json:"current"`
	Exists   bool      `json:"exists"`
	External bool      `json:"external"` // anahtar sunucu klasörünün dışında (taşınabilir kullanımda başka bilgisayarda bulunmaz)
	Tested   bool      `json:"tested"`   // bu anahtarla giriş KeyLab'dan çalıştı
	Portable bool      `json:"portable"`
	Keys     []keyInfo `json:"keys"` // seçilebilecek diğer anahtarlar
}

// isPrivateKeyFile: düz dosya ve "-----BEGIN … PRIVATE KEY-----" başlığı (yalnız ilk satırın başı okunur).
func isPrivateKeyFile(path string) bool {
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 64<<10 {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, 48)
	n, _ := io.ReadFull(f, b)
	line, _, _ := strings.Cut(string(b[:n]), "\n")
	return strings.HasPrefix(line, "-----BEGIN ") && strings.Contains(line, "PRIVATE KEY-----")
}

// describeKey: `ssh-keygen -lf` çıktısı "256 SHA256:… yorum (ED25519)".
func describeKey(ctx context.Context, path string) keyInfo {
	k := keyInfo{Path: tildePath(path)}
	out, err := exec.CommandContext(ctx, "ssh-keygen", "-lf", path).Output()
	f := strings.Fields(string(out))
	if err != nil || len(f) < 3 || !strings.HasPrefix(f[1], "SHA256:") {
		return k
	}
	k.FP, k.Type = f[1], strings.Trim(f[len(f)-1], "()")
	bits := 0
	_, _ = fmt.Sscanf(f[0], "%d", &bits)
	k.Weak = k.Type == "DSA" || k.Type == "RSA" && bits < 2048
	if k.Type == "RSA" {
		k.Type += " " + f[0]
	}
	return k
}

func (a *App) keyStateOf(s Server) keyState {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	dir := filepath.Join(a.serversDir, s.Name)
	st := keyState{Name: s.Name, Exists: s.HasKey, External: filepath.Dir(s.keyPath) != dir, Portable: platform.GuestMode(), Keys: []keyInfo{}}
	st.Current = keyInfo{Path: tildePath(s.keyPath)}
	if s.HasKey {
		st.Current = describeKey(ctx, s.keyPath)
		st.Tested = keyTested(dir, s, st.Current.FP)
	}
	home, _ := os.UserHomeDir()
	for _, d := range []string{filepath.Join(home, ".ssh"), dir} {
		ents, _ := os.ReadDir(d)
		var names []string
		for _, e := range ents {
			// sshpocket_release: sürüm imza anahtarı; giriş için önerilmez, dosyası hiç açılmaz
			if p := filepath.Join(d, e.Name()); p != s.keyPath && e.Name() != "sshpocket_release" && !strings.HasSuffix(p, ".new") && isPrivateKeyFile(p) {
				names = append(names, p)
			}
		}
		sort.Strings(names)
		for _, p := range names {
			if len(st.Keys) < 40 {
				st.Keys = append(st.Keys, describeKey(ctx, p))
			}
		}
	}
	// önerilen tür (ed25519) önce; kalan sıra korunur
	sort.SliceStable(st.Keys, func(i, j int) bool { return st.Keys[i].Type == "ED25519" && st.Keys[j].Type != "ED25519" })
	return st
}

// keyTested: giriş bu anahtarla denenip çalıştıysa parmak izi server.env'de durur. İşaret yoksa, anahtar dosyasından sonra bu sunucuda
// başarıyla biten bir eylem de kanıttır (eylemler yalnız anahtarla bağlanır).
func keyTested(dir string, s Server, fp string) bool {
	if v, ok := servers.Get(dir, "KEY_TESTED"); ok && v != "" {
		return fp != "" && v == fp
	}
	st, err := os.Stat(s.keyPath)
	if err != nil {
		return false
	}
	for _, x := range s.Recent {
		if t, err := time.Parse(time.RFC3339, x.Time); err == nil && x.Result == "ok" && t.After(st.ModTime()) {
			return true
		}
	}
	return false
}

// GET /api/server-key?name=
func (a *App) serverKeyHandler(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if !reName.MatchString(name) {
		http.Error(w, "geçersiz", http.StatusBadRequest)
		return
	}
	s, ok := a.findServerQuiet(name)
	if !ok {
		http.Error(w, "sunucu yok", http.StatusNotFound)
		return
	}
	writeJSON(w, a.keyStateOf(s))
}

// chosenKey: arayüzde seçilen ya da yazılan yol → mutlak yol. Yalnız ev klasörünün ya da sunucu klasörünün altındaki, var olan bir özel
// anahtar dosyası kabul edilir; uç, bilgisayarın başka yerlerindeki dosyaları yoklamaya yaramaz.
func chosenKey(serversDir, p string) (string, error) {
	h, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("ev klasörü bulunamadı")
	}
	p = strings.TrimSpace(p)
	if strings.HasPrefix(p, "~/") {
		p = filepath.Join(h, p[2:])
	}
	if !filepath.IsAbs(p) || strings.ContainsAny(p, "\n\r\"'#") {
		return "", fmt.Errorf("anahtarın tam yolunu yazın (örn. ~/.ssh/id_ed25519)")
	}
	p = filepath.Clean(p) // ".." burada çözülür; önek denetimi bundan sonra
	for _, root := range []string{h, serversDir} {
		if filepath.IsAbs(root) && strings.HasPrefix(p, filepath.Clean(root)+string(os.PathSeparator)) {
			return checkKeyFile(p)
		}
	}
	return "", fmt.Errorf("anahtar ev klasörünüzde olmalı (örn. ~/.ssh/id_ed25519); başka yerdeyse oraya kopyalayın")
}

func checkKeyFile(p string) (string, error) {
	if strings.HasSuffix(p, ".pub") {
		return "", fmt.Errorf("bu genel anahtar (.pub); yanındaki özel anahtarı seçin")
	}
	if st, err := os.Stat(p); err != nil || !st.Mode().IsRegular() {
		return "", fmt.Errorf("dosya yok: %s", tildePath(p))
	}
	if !isPrivateKeyFile(p) {
		return "", fmt.Errorf("bu dosya bir SSH özel anahtarı değil: %s", tildePath(p))
	}
	return p, nil
}

// openKeyTask: key_test (şimdiki anahtarla giriş), key_use (var olan anahtara geçiş), key_new (yeni ed25519 üret ve geç).
// Knock dizisi misafir modda yalnız bu sürecin kasasındadır: ilk bağlantının vuruşu buradan gönderilir.
func (a *App) openKeyTask(task, server, key string, rows, cols uint16) (*TermSession, int, error) {
	if !platform.DefaultPTY().TerminalSupported() {
		return nil, http.StatusNotImplemented, fmt.Errorf("Windows'ta gömülü terminal henüz yok (WSL 2 kullanabilirsiniz)")
	}
	s, ok := a.findServerQuiet(server)
	if !ok || !s.Valid {
		return nil, http.StatusNotFound, fmt.Errorf("sunucu yok ya da yapılandırması geçersiz")
	}
	args := []string{"server-key", strings.TrimPrefix(task, "key_"), a.serversDir, server, a.auditFile()}
	switch task {
	case "key_test":
		if !s.HasKey {
			return nil, http.StatusConflict, fmt.Errorf("bu sunucunun anahtarı yok")
		}
	case "key_use":
		p, err := chosenKey(a.serversDir, key)
		if err != nil {
			return nil, http.StatusBadRequest, err
		}
		args = append(args, p)
	}
	kctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := cli.SendKnockWith(kctx, a.knockSecrets(), a.serversDir, server); err != nil {
		return nil, http.StatusBadGateway, fmt.Errorf("knock gönderilemedi: %v", a.knockErr(err))
	}
	return a.startTask(server, "", task, server+" · SSH anahtarı", "server:"+task, taskProgram(selfExe()), args, a.engineRoot(), rows, cols)
}
