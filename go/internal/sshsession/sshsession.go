// Package sshsession, port knocking ya da iki adımlı giriş (2FA) isteyen sunucular için ORTAK SSH bağlantısını yönetir:
// kullanıcı terminalde bir kez giriş yapar (OpenSSH ControlMaster), motorun ssh'ı ve Ansible aynı bağlantıdan geçer.
// Bağlantı boşta kalınca (varsayılan 15 dk), "kapat" denince ya da uygulama kapanınca kapanır.
//
// Soket klasörü uygulamanın açılışta kurduğu, yalnız bu kullanıcının erişebildiği geçici klasördür ve alt süreçlere
// KEYLAB_SSH_SESSIONS ile geçer. Değişken yoksa hiçbir ssh seçeneği eklenmez (davranış eskisiyle aynıdır).
package sshsession

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"keylab/internal/envx"
	"keylab/internal/platform"
)

const (
	// EnvDir: soket klasörü (envx öneki ile: KEYLAB_SSH_SESSIONS).
	EnvDir = "KEYLAB_SSH_SESSIONS"
	// EnvIdle: boşta kalma süresi, dakika (1-720).
	EnvIdle     = "KEYLAB_SESSION_IDLE_MIN"
	defaultIdle = 15
	// maxDir: unix soket yolu macOS'ta en çok 104 bayttır; ssh bağlantıyı kurarken ada 17 karakterlik geçici ek koyar.
	maxDir = 60
)

// base: soket klasörünün üst dizini. $TMPDIR macOS'ta unix soket yolu için çok uzundur.
var base = "/tmp"

// Init, soket klasörünü kurar ve ortama yazar; dönen işlev açık bağlantıları kapatıp klasörü siler.
// Gömülü terminal yoksa ya da klasör kurulamazsa ortak bağlantı kapalı kalır.
func Init() (cleanup func(), err error) {
	if !platform.DefaultPTY().TerminalSupported() { // giriş soruları gömülü terminalde yanıtlanır (Windows'ta henüz yok)
		_ = os.Unsetenv(EnvDir)
		return func() {}, nil
	}
	dir, err := os.MkdirTemp(base, "kl-") // 0700, rastgele ad
	if err != nil {
		_ = os.Unsetenv(EnvDir)
		return func() {}, err
	}
	if err := os.Setenv(EnvDir, dir); err != nil {
		_ = os.Remove(dir)
		return func() {}, err
	}
	return func() {
		CloseAll()
		_ = os.RemoveAll(dir)
	}, nil
}

// Dir, kullanılabilir soket klasörü ("" = ortak bağlantı kapalı). Başkasının erişebildiği ya da çok uzun yol reddedilir.
func Dir() string {
	d := envx.Get("SSH_SESSIONS")
	if d == "" || !filepath.IsAbs(d) || len(d) > maxDir || strings.ContainsAny(d, " \t\r\n%\"'\\$") {
		return ""
	}
	st, err := os.Lstat(d)
	if err != nil || !st.IsDir() || st.Mode().Perm()&0o077 != 0 {
		return ""
	}
	return d
}

// Path, bu hedefin soket yolu ("" = ortak bağlantı kapalı). Adres, kullanıcı ya da port değişirse yol da değişir.
// Bu süreçte yeni giriş denenirken (BeginFresh) yeni soketin yolu döner.
func Path(user, host, port string) string {
	std := stdPath(user, host, port)
	if std == "" {
		return ""
	}
	mu.Lock()
	defer mu.Unlock()
	if p, ok := fresh[std]; ok {
		return p
	}
	return std
}

func stdPath(user, host, port string) string {
	d := Dir()
	if d == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(user + "@" + host + ":" + port))
	return filepath.Join(d, hex.EncodeToString(sum[:8]))
}

// Yeni giriş: bu süreçte hedefin soketi geçici olarak ikinci bir yola alınır; eski bağlantıya dokunulmaz.
var (
	mu    sync.Mutex
	fresh = map[string]string{} // asıl yol → yeni girişin yolu
)

// BeginFresh, hedef için ikinci soket yolunu seçer ("" = ortak bağlantı kapalı). Ardından Path/Options/OpenArgs bu yolu kullanır.
func BeginFresh(user, host, port string) string {
	std := stdPath(user, host, port)
	if std == "" {
		return ""
	}
	// Ad HER SEFERİNDE farklı: OpenSSH kapanırken ya da `-O stop` alınca kurulduğu yolu siler; asıl yola taşınmış eski bağlantı aynı adı
	// kullansaydı sonraki yeni girişin soketini silerdi.
	var b [3]byte
	if _, err := rand.Read(b[:]); err != nil {
		return ""
	}
	p := std + "n" + hex.EncodeToString(b[:])
	mu.Lock()
	fresh[std] = p
	mu.Unlock()
	return p
}

func endFresh(user, host, port string) (std, p string, ok bool) {
	std = stdPath(user, host, port)
	mu.Lock()
	defer mu.Unlock()
	p, ok = fresh[std]
	delete(fresh, std)
	return std, p, ok
}

// Discard, yeni girişi kapatır; eski bağlantı olduğu gibi kalır.
func Discard(user, host, port string) {
	if _, p, ok := endFresh(user, host, port); ok {
		if _, err := os.Lstat(p); err == nil {
			_ = closePath(p)
		}
	}
}

// Promote, yeni girişi hedefin asıl bağlantısı yapar. Eski bağlantı yeni iş almayı bırakır (`-O stop`): üzerindeki açık terminaller kopmaz.
func Promote(user, host, port string) error {
	std, p, ok := endFresh(user, host, port)
	if !ok {
		return nil
	}
	if _, err := os.Lstat(std); err == nil {
		if control(std, "stop") != nil {
			_ = os.Remove(std) // karşılığı olmayan eski soket
		}
	}
	return os.Rename(p, std)
}

// Active, soket dosyası var mı (ucuz denetim; bağlantının canlılığı için Alive).
func Active(user, host, port string) bool {
	p := Path(user, host, port)
	if p == "" {
		return false
	}
	st, err := os.Lstat(p)
	return err == nil && st.Mode()&os.ModeSocket != 0
}

// control: açık bağlantıya yerel denetim iletisi (sunucuya yeni bağlantı kurmaz; hedef adı önemsizdir).
func control(path, op string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "ssh", "-F", "/dev/null", "-o", "ControlPath="+path, "-O", op, "keylab").Run()
}

// Alive, bağlantı gerçekten açık mı. Dinleyeni olmayan (bayat) soket dosyası silinir: taşınmış bağlantı kapanırken asıl yolu silmez.
func Alive(user, host, port string) bool {
	if !Active(user, host, port) {
		return false
	}
	p := Path(user, host, port)
	if control(p, "check") == nil {
		return true
	}
	if c, err := net.DialTimeout("unix", p, time.Second); err == nil {
		_ = c.Close()
	} else if errors.Is(err, syscall.ECONNREFUSED) {
		_ = os.Remove(p)
	}
	return false
}

// Options, açık bağlantı varsa ssh'ı ondan geçiren seçenekler (yoksa nil). ControlMaster=no: bu çağrılar bağlantı AÇMAZ.
func Options(user, host, port string) []string {
	if !Active(user, host, port) {
		return nil
	}
	return []string{"-o", "ControlPath=" + Path(user, host, port), "-o", "ControlMaster=no"}
}

// AnsibleArgs, açık bağlantı varsa ANSIBLE_SSH_ARGS değeri (extra = ortamda zaten verilmiş değer; ssh'ta ilk değer geçerli olduğu için sona eklenir).
func AnsibleArgs(user, host, port, extra string) (string, bool) {
	if !Active(user, host, port) {
		return "", false
	}
	v := "-C -o ControlMaster=no -o ControlPath=" + Path(user, host, port)
	if e := strings.TrimSpace(extra); e != "" {
		v += " " + e
	}
	return v, true
}

// Close, bu hedefin bağlantısını kapatır (açık değilse bir şey yapmaz).
func Close(user, host, port string) error {
	if !Active(user, host, port) {
		return nil
	}
	return closePath(Path(user, host, port))
}

func closePath(p string) error {
	if err := control(p, "exit"); err != nil {
		// karşılığı olmayan (bayat) soket: dosyayı kaldır
		if control(p, "check") != nil {
			return os.Remove(p)
		}
		return fmt.Errorf("ortak bağlantı kapatılamadı: %w", err)
	}
	// başka addan taşınmış bağlantı kapanırken bu yolu silmez: dosya kalmasın
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// StopAll, açık tüm ortak bağlantıları yeni işe kapatır (kasa kilidi). Üzerindeki açık terminaller kopmaz; bağlantı son kanal kapanınca biter.
// Bundan sonra her iş yeniden giriş ister.
func StopAll() {
	eachSocket(func(p string) {
		if control(p, "stop") != nil && control(p, "check") == nil {
			_ = closePath(p) // durdurulamıyorsa açık bırakma
		}
		_ = os.Remove(p) // yeni iş bulamasın (başka addan taşınmış bağlantı bu yolu silmez)
	})
}

// CloseAll, açık tüm ortak bağlantıları kapatır.
func CloseAll() { eachSocket(func(p string) { _ = closePath(p) }) }

func eachSocket(f func(path string)) {
	d := Dir()
	if d == "" {
		return
	}
	ents, err := os.ReadDir(d)
	if err != nil {
		return
	}
	for _, e := range ents {
		if e.Type()&os.ModeSocket != 0 {
			f(filepath.Join(d, e.Name()))
		}
	}
}

// IdleMinutes, boşta kalma süresi (dakika).
func IdleMinutes() int {
	if n, err := strconv.Atoi(envx.Get("SESSION_IDLE_MIN")); err == nil && n >= 1 && n <= 720 {
		return n
	}
	return defaultIdle
}

// FreshArgs, yeni giriş için OpenArgs: tek istem (kullanılmış doğrulama kodu hemen yeniden denenip deneme hakkı harcanmasın).
func FreshArgs(user, host, port, key string, knownHosts []string) []string {
	return append([]string{"-o", "NumberOfPasswordPrompts=1"}, OpenArgs(user, host, port, key, knownHosts)...)
}

// OpenArgs, bağlantıyı açan ssh argümanları. Terminalde çalışır: host key sorusu, anahtar parolası ve ikinci adım orada yanıtlanır.
// Uzak komut yalnız `true`dur; ssh giriş başarılıysa arka planda kalır (ControlPersist). Parola ile giriş kapalıdır.
func OpenArgs(user, host, port, key string, knownHosts []string) []string {
	a := []string{"-o", "ControlMaster=yes", "-o", "ControlPath=" + Path(user, host, port), "-o", "ControlPersist=" + strconv.Itoa(IdleMinutes()*60),
		"-o", "IdentitiesOnly=yes", "-o", "StrictHostKeyChecking=ask", "-o", "ConnectTimeout=10",
		"-o", "PreferredAuthentications=publickey,keyboard-interactive", "-o", "PasswordAuthentication=no",
		"-o", "ForwardAgent=no", "-o", "ForwardX11=no", "-o", "ClearAllForwardings=yes",
		"-o", "ServerAliveInterval=30", "-o", "ServerAliveCountMax=3"}
	a = append(a, knownHosts...)
	return append(a, "-i", key, "-p", port, user+"@"+host, "true")
}
