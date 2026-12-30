package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"keylab/internal/envx"
	"keylab/internal/servers"
	"keylab/internal/sshsession"
)

// `fresh_login: true` eylemi: YENİ bir SSH girişiyle koşar (ör. iki adımlı giriş kurulumunun onayı: paket, kurulumdan önce açılmış bağlantıyı
// reddeder). Eski ortak bağlantıya dokunulmaz; yeni giriş ya da eylem başarısız olursa geri alma için elde kalır.

// Sunucu 30 saniyede sınırlı sayıda deneme kabul eder ve kullanılmış doğrulama kodu yeniden geçmez.
var (
	freshAttempts = 3
	freshWait     = 30 * time.Second
)

// freshLogin: yeni girişi terminalde açar. Dönen işlev eylem bitince çağrılır: başarıda yeni bağlantı eskisinin yerine geçer, aksi hâlde kapatılır.
// knock: her denemeden önce çağrılır (kapı kısa süre açık kalır); hata verirse giriş denenmez.
func (c *CLI) freshLogin(user, host, port, key string, knock func() error) (func(success bool), error) {
	tty, ok := c.Stdin.(*os.File)
	if st, err := statChar(tty, ok); err != nil || !st {
		return nil, errors.New("Bu adım yeni bir giriş ister; yalnız terminalde çalışır.")
	}
	cleanup := func() {}
	if sshsession.Dir() == "" { // uygulama dışından (komut satırı) çalıştırma: yalnız bu koşuya ait geçici soket klasörü
		stop, err := sshsession.Init()
		if err != nil || sshsession.Dir() == "" {
			return nil, errors.New("Bu adım yeni bir giriş ister; bu sistemde ortak oturum kurulamıyor.")
		}
		cleanup = stop
	}
	ctx := c.Ctx
	if ctx == nil {
		ctx = context.Background()
	}
	_ = sshsession.Alive(user, host, port) // kapanmış eski bağlantının bayat dosyası temizlensin
	path := sshsession.BeginFresh(user, host, port)
	say := func(format string, a ...any) { fmt.Fprintf(c.Stderr, format, a...) }
	say("🔐 Bu adım için YENİ bir giriş açılıyor (%s@%s:%s). Eski oturum açık kalır.\n", user, host, port)
	say("   Doğrulama kodu sorulursa telefondaki YENİ kodu yazın; az önce kullandığınız kod kabul edilmez.\n")
	for i := 1; ; i++ {
		closed := false // vuruş gitti, port açılmadı: ssh boşuna beklemesin, ama deneme hakkı sürsün
		if knock != nil {
			err := knock()
			if closed = errors.Is(err, servers.ErrKnockClosed); closed {
				say("🚪 Port knocking: %v.\n", err)
			} else if err != nil {
				sshsession.Discard(user, host, port)
				cleanup()
				return nil, fmt.Errorf("Port knocking gönderilemedi: %w", err)
			}
		}
		if !closed {
			cmd := exec.CommandContext(ctx, "ssh", sshsession.FreshArgs(user, host, port, key, envx.KnownHostsOption())...)
			cmd.Stdin, cmd.Stdout, cmd.Stderr = tty, c.Stderr, c.Stderr
			if cmd.Run() == nil && sshsession.Alive(user, host, port) {
				break
			}
			_ = os.Remove(path)
			// Değişmiş anahtarda yeniden denemek boşunadır: beklemeden anlatılır ve bırakılır.
			if ctx.Err() == nil {
				if ch := sshsession.DetectHostKeyChange(user, host, port, key, envx.KnownHostsOption()); ch != nil {
					ch.Explain(c.Stderr)
					say("%s\n", sshsession.HostKeyNextStep)
					sshsession.Discard(user, host, port)
					cleanup()
					return nil, errors.New("Yeni giriş yapılamadı: sunucunun SSH anahtarı değişmiş; adım çalıştırılmadı. Eski oturum (açıksa) duruyor.")
				}
			}
		}
		if i >= freshAttempts || ctx.Err() != nil {
			sshsession.Discard(user, host, port)
			cleanup()
			return nil, errors.New("Yeni giriş yapılamadı; adım çalıştırılmadı. Eski oturum (açıksa) duruyor.")
		}
		say("⏳ Giriş olmadı. %d saniye sonra yeniden denenecek; kod sorulursa telefondaki YENİ kodu yazın (deneme %d/%d)…\n", int(freshWait.Seconds()), i+1, freshAttempts)
		select {
		case <-ctx.Done():
		case <-time.After(freshWait):
		}
	}
	return func(success bool) {
		if success {
			if err := sshsession.Promote(user, host, port); err != nil {
				say("Uyarı: yeni oturum yerine alınamadı: %v\n", err)
			}
		} else {
			sshsession.Discard(user, host, port)
			say("Adım başarısız: yeni giriş kapatıldı, eski oturum (açıksa) duruyor.\n")
		}
		cleanup()
	}, nil
}

// markTwoFA: server.env'e TWOFA=yes yazar (sonraki işler ortak oturum ister). Eski biçimli sunucu klasörüne dokunulmaz.
func markTwoFA(dir string, errw io.Writer) {
	if st, err := os.Stat(filepath.Join(dir, "server.env")); err == nil && st.Mode().IsRegular() {
		if v, _ := servers.Get(dir, "TWOFA"); v == "yes" {
			return
		}
		if err := servers.Set(dir, "TWOFA", "yes"); err == nil {
			fmt.Fprintln(errw, "🔐 Bu sunucu 'İki adımlı giriş' olarak işaretlendi.")
			return
		}
	}
	fmt.Fprintln(errw, "Uyarı: sunucu 'İki adımlı giriş' olarak işaretlenemedi; sunucu sayfasından açın.")
}
