package runner

import (
	"io"
	"os"
	"os/exec"
	"regexp"
)

// Proxmox'taki bir VM'in ekranı (VNC): `qm vncproxy` ekranı standart girdi/çıktıya bağlar, yani veri açık SSH bağlantısından geçer ve sunucuda
// yeni port açılmaz. Parola istemi ve iletiler terminalde kalır; ekran verisi ayrı borulardan akar.

var (
	reGuestID    = regexp.MustCompile(`^[1-9][0-9]{2,8}$`)
	reConsoleKey = regexp.MustCompile(`^[A-Za-z0-9]{8}$`)
)

// GuestIDValid: Proxmox konuk numarası (komut satırına girer).
func GuestIDValid(id string) bool { return reGuestID.MatchString(id) }

// consoleScript: ekran parolası komut satırında görünmesin diye standart girdiden okunur. Sudo parola istemiyorsa parola satırı da buraya
// düşer; işaretli satıra dek gelenler atılır. Tek tırnak içermez.
const consoleScript = `while IFS= read -r l; do case "$l" in KEYLAB_VNC=*) LC_PVE_TICKET="${l#KEYLAB_VNC=}"; export LC_PVE_TICKET; exec qm vncproxy "$1";; esac; done; exit 1`

func consoleRemote(sudo, vmid string) string {
	return sudo + " sh -c '" + consoleScript + "' keylab " + vmid
}

// VMConsole: in'in ilk satırı tek kullanımlık ekran parolasıdır, gerisi istemcinin VNC verisi; sunucudan gelen VNC verisi out'a yazılır.
// VM kapanınca 0 ile biter. Çıkış kodu: 2 geçersiz girdi, 190 açılamadı.
func (c *CLI) VMConsole(server, vmid string, in, out *os.File) int {
	ec := &ExecCtx{Server: server, Stdin: c.Stdin, Stderr: c.Stderr, Ctx: c.Ctx, savedSudo: c.Sudo}
	key := make([]byte, 9)
	if _, err := io.ReadFull(in, key); err != nil || key[8] != '\n' || !reConsoleKey.Match(key[:8]) || !reServerName.MatchString(server) || !GuestIDValid(vmid) {
		ec.say("Geçersiz konsol isteği.\n")
		return 2
	}
	t, err := c.resolveSecretTarget(ec, server)
	if err != nil {
		return ec.refuse(err.Error())
	}
	ec.Host, ec.User, ec.Port, ec.Key = t.ip, t.user, t.port, t.priv
	pw, err := ec.becomePassword()
	if err != nil {
		return ec.refuse(err.Error())
	}
	if !ec.sudoProven { // yanlış parolada sudo sonraki satırı da parola denemesi sayardı
		if rc, msg := ec.trySudo(pw); rc != 0 {
			ec.say("%s", msg)
			return ec.refuse("Sudo parolası doğrulanamadı; konsol açılmadı.")
		}
	}
	ec.say("🖥  VM %s ekranı açılıyor; bu sekme kapanırsa ekran da kapanır.\n", vmid)
	cmd := exec.CommandContext(ec.ctx(), "ssh", append(sshBase(ec), "-T", ec.User+"@"+ec.Host, consoleRemote(ec.sudoStdin(), vmid))...)
	cmd.Stdout, cmd.Stderr = out, c.Stderr
	// VM kapandığında girdi borusu hâlâ açıktır: kopyalama ayrı yürür, bitişi beklenmez
	stdin, err := cmd.StdinPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		return ec.refuse("ssh başlatılamadı: " + err.Error())
	}
	go func() {
		defer stdin.Close()
		if _, err := io.WriteString(stdin, pw+"\nKEYLAB_VNC="+string(key[:8])+"\n"); err == nil {
			_, _ = io.Copy(stdin, in)
		}
	}()
	rc := exitCode(cmd.Wait())
	if rc != 0 && ec.ctx().Err() == nil {
		ec.say("✖ Ekran bağlantısı hatayla bitti (kod %d). VM kapalı olabilir; \"Sunucudan oku\" ile durumuna bakın.\n", rc)
	}
	return rc
}
