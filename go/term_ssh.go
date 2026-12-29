package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"keylab/internal/envx"
	"keylab/internal/servers"
	"keylab/internal/sshsession"
)

// term-ssh: gömülü terminalin ssh sarmalayıcısı. `keylab term-ssh -user U -host H -port P [-key K] [-known DOSYA] -- <ssh argümanları>`.
// ssh'ı aynen çalıştırır (aynı terminal, aynı argümanlar). Yalnız bağlantı HİÇ KURULAMADAN (kısa sürede, çıkış kodu 255) biterse
// sebebin değişmiş sunucu anahtarı olup olmadığına bakar ve ortak oturumdaki aynı akışı sunar (bkz. session_hostkey.go): parmak izleri
// gösterilir, kullanıcı sunucuda doğruladıysa ve açıkça "e" derse yalnız o ana makinenin eski kaydı silinir, ssh bir kez yeniden çalışır.

// termQuickExit: ssh bundan KISA sürede 255 ile biterse bağlantı kurulamamış sayılır; uzun bir oturumun kopması değildir (o zaman yoklama yapılmaz).
var termQuickExit = 30 * time.Second

// termSSHFlow, akışın saf mantığıdır: çalıştır; hızlı 255 ise anahtar değişikliğini ara; kullanıcı onaylarsa bir kez daha çalıştır.
func termSSHFlow(run func() (code int, took time.Duration), detect func() *sshsession.HostKeyChange, h hostKeyIO, known []string) int {
	code, took := run()
	if code != 255 || took >= termQuickExit {
		return code
	}
	ch := detect()
	if ch == nil {
		return code
	}
	if !resolveHostKeyChange(h, ch, known) {
		return code
	}
	code, _ = run()
	return code
}

func termSSHCommand(args []string) int {
	fs := flag.NewFlagSet("term-ssh", flag.ContinueOnError)
	user := fs.String("user", "", "kullanıcı")
	host := fs.String("host", "", "ana makine")
	port := fs.String("port", "22", "port")
	key := fs.String("key", "", "SSH anahtarı (varsa)")
	known := fs.String("known", "", "known_hosts dosyası (yoksa ssh'ın varsayılanı)")
	server := fs.String("server", "", "denetim kaydına yazılacak sunucu adı")
	audit := fs.String("audit", "", "denetim kaydı dosyası (boşsa yazılmaz)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	sshArgs := fs.Args()
	if len(sshArgs) == 0 || *user == "" || *host == "" {
		fmt.Fprintln(os.Stderr, "kullanım: keylab term-ssh -user U -host H -port P [-key K] [-known DOSYA] -- <ssh argümanları>")
		return 2
	}
	if err := servers.ValidateTarget(*host, *user, *port); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	var knownOpts []string
	if *known != "" {
		knownOpts = []string{"-o", envx.KnownHostsArg(*known)}
	}
	run := func() (int, time.Duration) {
		cmd := exec.Command("ssh", sshArgs...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		signal.Ignore(os.Interrupt, syscall.SIGQUIT) // Ctrl-C ssh'a (uzak tarafa) gider; sarmalayıcı ölmesin
		defer signal.Reset(os.Interrupt, syscall.SIGQUIT)
		start := time.Now()
		err := cmd.Run()
		took := time.Since(start)
		if err == nil {
			return 0, took
		}
		if ee, ok := err.(*exec.ExitError); ok {
			if c := ee.ExitCode(); c >= 0 {
				return c, took
			}
			return 1, took // sinyalle öldürüldü: anahtar yoklaması yapılmaz
		}
		fmt.Fprintln(os.Stderr, "ssh çalıştırılamadı:", err)
		return 127, took
	}
	detect := func() *sshsession.HostKeyChange {
		return sshsession.DetectHostKeyChange(*user, *host, *port, *key, knownOpts)
	}
	return termSSHFlow(run, detect, stdHostKeyIO(*audit, *server), knownOpts)
}
