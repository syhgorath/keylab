package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"keylab/internal/runner"
	"keylab/internal/sftp"
)

// Dosyalar sekmesi: bağlantı ve bu bilgisayardaki klasörlerin sınırı.
//
// Sunucuya KeyLab'ın diğer ssh çağrılarıyla aynı seçeneklerle bağlanılır (runner.SSHOptionsFor: host key denetimi açık, parola sorulmaz,
// ortak oturum açıksa ondan geçilir). İşlemler giriş kullanıcısının yetkisiyledir; sudo hiç kullanılmaz.

const (
	filesIdle    = 3 * time.Minute  // gezinme bağlantısı bu kadar boşta kalınca kapanır
	filesDial    = 25 * time.Second // el sıkışma sınırı
	filesListing = 20 * time.Second // bir listeleme isteğinin sınırı
)

// fileConn: bir sunucuya açık gezinme bağlantısı. Aktarımlar kendi bağlantısını kullanır (iptal gezinmeyi kesmesin).
type fileConn struct {
	*sftp.Client
	target string
	idle   *time.Timer
}

type filesState struct {
	mu    sync.Mutex
	conns map[string]*fileConn // sunucu adı →
	jobs  map[string]*xfer
}

// tailBuffer: ssh'ın hata çıktısının ilk 4 KB'ı.
type tailBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if room := 4096 - t.b.Len(); room > 0 {
		t.b.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}

func (t *tailBuffer) bytes() []byte {
	t.mu.Lock()
	defer t.mu.Unlock()
	return bytes.Clone(t.b.Bytes())
}

// dialFiles: `ssh -s … sftp` başlatır. ctx iptal edilirse el sıkışma kesilir (kurulmuş bağlantıya dokunmaz).
func (a *App) dialFiles(ctx context.Context, server string) (*fileConn, int, error) {
	user, host, port, key, err := runner.ServerTarget(a.serversDir, server)
	if err != nil {
		return nil, http.StatusNotFound, fmt.Errorf("sunucu yok ya da yapılandırması geçersiz")
	}
	if code, err := a.requireSession(server); err != nil {
		return nil, code, err
	}
	args := append(runner.SSHOptionsFor(user, host, port), "-T", "-o", "ServerAliveInterval=15", "-o", "ServerAliveCountMax=3", "-p", port)
	if st, err := os.Stat(key); err == nil && st.Mode().IsRegular() {
		args = append(args, "-i", key)
	}
	cmd := exec.Command("ssh", append(args, "-s", user+"@"+host, "sftp")...)
	errOut := &tailBuffer{}
	cmd.Stderr, cmd.WaitDelay = errOut, 2*time.Second
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, http.StatusInternalServerError, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, http.StatusInternalServerError, err
	}
	if err := cmd.Start(); err != nil {
		return nil, http.StatusInternalServerError, fmt.Errorf("ssh başlatılamadı: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, filesDial)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { _ = cmd.Process.Kill() })
	c, err := sftp.New(out, in, func() error {
		_ = in.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil
	})
	stop()
	if err != nil {
		if h := runner.SSHHint(errOut.bytes()); h != "" {
			err = errors.New(h)
		} else if ctx.Err() == context.DeadlineExceeded {
			err = errors.New("sunucu zamanında yanıt vermedi")
		} else {
			err = errors.New("sunucuda dosya aktarımı (sftp) açılamadı; sshd ayarında sftp alt sistemi kapalı olabilir")
		}
		return nil, http.StatusBadGateway, err
	}
	return &fileConn{Client: c, target: user + "@" + host + ":" + port}, 0, nil
}

// browse: fn'i açık gezinme bağlantısıyla koşar; bağlantı kopmuşsa bir kez yeniden bağlanır.
func (a *App) browse(ctx context.Context, server string, fn func(*sftp.Client) error) (int, error) {
	for try := 0; ; try++ {
		c, code, err := a.browseConn(ctx, server)
		if err != nil {
			return code, err
		}
		t := time.AfterFunc(filesListing, func() { _ = c.Close() })
		err = fn(c.Client)
		t.Stop()
		if err != nil && c.Err() != nil {
			a.dropFileConn(server, c)
			if try == 0 {
				continue
			}
			return http.StatusBadGateway, errors.New("sunucuyla bağlantı koptu; yeniden deneyin")
		}
		return http.StatusConflict, err
	}
}

func (a *App) browseConn(ctx context.Context, server string) (*fileConn, int, error) {
	user, host, port, _, err := runner.ServerTarget(a.serversDir, server)
	if err != nil {
		return nil, http.StatusNotFound, fmt.Errorf("sunucu yok ya da yapılandırması geçersiz")
	}
	a.files.mu.Lock()
	c := a.files.conns[server]
	if c != nil && c.Err() == nil && c.target == user+"@"+host+":"+port {
		c.idle.Reset(filesIdle)
		a.files.mu.Unlock()
		return c, 0, nil
	}
	a.files.mu.Unlock()
	if c != nil {
		a.dropFileConn(server, c)
	}
	c, code, err := a.dialFiles(ctx, server)
	if err != nil {
		return nil, code, err
	}
	c.idle = time.AfterFunc(filesIdle, func() { a.dropFileConn(server, c) })
	a.files.mu.Lock()
	if a.files.conns == nil {
		a.files.conns = map[string]*fileConn{}
	}
	old := a.files.conns[server]
	a.files.conns[server] = c
	a.files.mu.Unlock()
	if old != nil { // aynı anda iki istek bağlandı: tek bağlantı kalır
		old.idle.Stop()
		_ = old.Close()
	}
	return c, 0, nil
}

func (a *App) dropFileConn(server string, c *fileConn) {
	a.files.mu.Lock()
	if a.files.conns[server] == c {
		delete(a.files.conns, server)
	}
	a.files.mu.Unlock()
	c.idle.Stop()
	_ = c.Close()
}

// closeFileConns: gezinme bağlantılarının tümü (kasa kilitlenince ve çıkışta).
func (a *App) closeFileConns() {
	a.files.mu.Lock()
	all := a.files.conns
	a.files.conns = nil
	a.files.mu.Unlock()
	for _, c := range all {
		c.idle.Stop()
		_ = c.Close()
	}
}

// ---------------- bu bilgisayar ----------------

var errBlocked = errors.New("KeyLab bu klasörü açmaz: SSH anahtarları ve KeyLab'ın kendi kayıtları burada durur")

var errOutside = errors.New("KeyLab bu bilgisayarda yalnız ev klasörünüzü ve takılı diskleri açar")

// localFence: Dosyalar sekmesinin bu bilgisayardaki sınırı. Açık olan: ev klasörü ve takılı diskler (roots). Onların içinde de kapalı olanlar: ~/.ssh, ~/.gnupg, KeyLab'ın sunucu ve durum klasörleri, sunucuların
// anahtar dosyaları. Ad yerine dosya kimliğine bakılır (os.SameFile): sembolik bağ, büyük/küçük harf ya da başka yazım aşamaz.
type localFence struct {
	roots []string // [0] ev klasörü
	infos []os.FileInfo
	paths []string // henüz olmayan klasörler (ör. ~/.ssh hiç yoksa) adıyla
}

func (a *App) localFence() *localFence {
	f := &localFence{}
	add := func(p string) {
		if p == "" {
			return
		}
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		f.paths = append(f.paths, p)
		if st, err := os.Stat(p); err == nil {
			f.infos = append(f.infos, st)
		}
	}
	if h, err := os.UserHomeDir(); err == nil && filepath.IsAbs(h) {
		if real, err := filepath.EvalSymlinks(h); err == nil {
			f.roots = append(f.roots, real)
		}
		f.roots = append(f.roots, filepath.Clean(h))
		for _, d := range []string{"/Volumes", "/media", "/run/media", "/mnt"} {
			if st, err := os.Stat(d); err == nil && st.IsDir() {
				f.roots = append(f.roots, d)
			}
		}
		add(filepath.Join(h, ".ssh"))
		add(filepath.Join(h, ".gnupg"))
	}
	add(a.serversDir)
	add(a.stateDir)
	for _, s := range a.servers(false) {
		add(s.keyPath)
	}
	return f
}

// within: yol açık köklerden birinin kendisi ya da altındaysa yolu verir. Diske dokunmaz; bağları resolve çözer.
func (f *localFence) within(p string) (string, error) {
	if p != filepath.Clean(p) || strings.ContainsRune(p, 0) {
		return "", errOutside
	}
	for _, root := range f.roots {
		if p == root {
			return root, nil
		}
		if strings.HasPrefix(p, strings.TrimSuffix(root, string(os.PathSeparator))+string(os.PathSeparator)) {
			return p, nil
		}
	}
	return "", errOutside
}

// is: yol yasak yerlerden birinin KENDİSİ mi (üst klasörlere bakmaz).
func (f *localFence) is(p string) bool {
	for _, b := range f.paths {
		if strings.EqualFold(p, b) {
			return true
		}
	}
	st, err := os.Stat(p)
	if err != nil {
		return false
	}
	for _, b := range f.infos {
		if os.SameFile(st, b) {
			return true
		}
	}
	return false
}

// resolve: var olan yerel yolun bağları çözülmüş hali; yol ya da üst klasörlerinden biri yasaksa errBlocked.
func (f *localFence) resolve(p string) (string, error) {
	if !filepath.IsAbs(p) || strings.ContainsRune(p, 0) {
		return "", errors.New("klasörün tam yolu gerekir")
	}
	p, err := f.within(filepath.Clean(p))
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		return "", localErr(err)
	}
	if real, err = f.within(real); err != nil { // bağ, açık köklerin dışına götürmesin
		return "", err
	}
	for q := real; ; q = filepath.Dir(q) {
		if f.is(q) {
			return "", errBlocked
		}
		if q == filepath.Dir(q) {
			return real, nil
		}
	}
}

// localErr: sistem iletisi yerine anlaşılır neden.
func localErr(err error) error {
	var se *sftp.StatusError
	switch {
	case errors.As(err, &se): // sunucunun reddi kendi iletisini taşır
		return err
	case errors.Is(err, errBlocked), errors.Is(err, errOutside):
		return err
	case errors.Is(err, os.ErrNotExist):
		return errors.New("bu bilgisayarda böyle bir dosya ya da klasör yok")
	case errors.Is(err, os.ErrPermission):
		return errors.New("bu bilgisayarda izin yok; macOS sorduysa KeyLab'a bu klasör için izin verin")
	}
	var pe *os.PathError
	if errors.As(err, &pe) {
		return errors.New("bu bilgisayar: " + pe.Err.Error())
	}
	return err
}
