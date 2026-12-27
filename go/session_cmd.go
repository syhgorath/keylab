package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"keylab/internal/envx"
	"keylab/internal/runner"
	"keylab/internal/servers"
	"keylab/internal/sshsession"
)

// sessionOpenCommand: `keylab session-open <servers klasörü> <sunucu> [<denetim kaydı>]`. Arayüzün görev terminalinde çalışır; giriş soruları (host key,
// anahtar parolası, ikinci adım kodu) orada yanıtlanır. Port knocking'i uygulama bu komutu başlatmadan hemen önce gönderir
// (misafir modda knock dizisi yalnız uygulama sürecindeki kasadadır).
func sessionOpenCommand(args []string) int {
	audit := ""
	if len(args) == 3 {
		audit, args = args[2], args[:2]
	}
	if len(args) != 2 {
		fmt.Fprintln(os.Stderr, "kullanım: keylab session-open <servers klasörü> <sunucu> [<denetim kaydı>]")
		return 2
	}
	user, host, port, key, err := runner.ServerTarget(args[0], args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if sshsession.Dir() == "" {
		fmt.Fprintln(os.Stderr, "Ortak oturum bu sistemde kullanılamıyor (geçici soket klasörü yok).")
		return 1
	}
	if sshsession.Alive(user, host, port) {
		fmt.Println("✅ Oturum zaten açık.")
		return 0
	}
	if p := sshsession.Path(user, host, port); sshsession.Active(user, host, port) {
		_ = os.Remove(p) // karşılığı olmayan eski soket yeni bağlantıyı engellemesin
	}
	if st, err := os.Stat(key); err != nil || !st.Mode().IsRegular() {
		fmt.Fprintln(os.Stderr, "SSH key bulunamadı: "+key)
		return 1
	}
	fmt.Printf("🔐 %s için ortak oturum açılıyor (%s@%s:%s).\n", args[1], user, host, port)
	if v, _ := servers.Get(filepath.Join(args[0], args[1]), "TWOFA"); v == "yes" {
		fmt.Println("   Sunucu doğrulama kodu sorarsa buraya yazın.")
	}
	known := envx.KnownHostsOption()
	open := func() bool {
		cmd := exec.Command("ssh", sshsession.OpenArgs(user, host, port, key, known)...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		return cmd.Run() == nil && sshsession.Alive(user, host, port)
	}
	detect := func() *sshsession.HostKeyChange { return sshsession.DetectHostKeyChange(user, host, port, key, known) }
	switch openWithHostKeyRecovery(open, detect, stdHostKeyIO(audit, args[1]), known) {
	case sessionHostKey:
		fmt.Fprintln(os.Stderr, "⛔ Oturum açılamadı: sunucunun SSH anahtarı kayıtlıdan farklı (ayrıntı yukarıda).")
		return 1
	case sessionFailed:
		fmt.Fprintln(os.Stderr, "⛔ Oturum açılamadı. Kodu ve (varsa) knock ayarını kontrol edip yeniden deneyin.")
		return 1
	}
	fmt.Printf("✅ Oturum açık: %d dakika boşta kalınca ya da KeyLab kapanınca kapanır.\n", sshsession.IdleMinutes())
	return 0
}
