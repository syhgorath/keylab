package runner

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"keylab/internal/manifest"
	"keylab/internal/platform"
	"keylab/internal/trust"
)

// Uygulama parolasını panoya alma ("Parolayı kopyala"): paketin kart bildirimindeki dosya sunucuda sudo ile okunur ve YALNIZ bu bilgisayarın
// panosuna yazılır. Değer ekrana, günlüğe, dosyaya, komut satırına ya da ortam değişkenine yazılmaz; süre dolunca pano silinir.

// SecretHold: değerin panoda kalma süresi.
const SecretHold = 45 * time.Second

const secretMax = 256

// sunucuda sudo altında çalışan sabit betik; $1 temel klasörü tutan dosya (boş olabilir), $2 dosya, $3 anahtar. Tek tırnak içermez.
const secretScript = `set -eu
f="$2"
if [ -n "$1" ]; then
  [ -r "$1" ] || exit 21
  k=$(head -n 1 -- "$1")
  case "$k" in /*) ;; *) exit 22 ;; esac
  case "$k" in *..*|*[!A-Za-z0-9_./-]*) exit 22 ;; esac
  f="$k/$2"
fi
[ -f "$f" ] || exit 23
if [ -n "$3" ]; then sed -n "s/^$3=//p" "$f" | head -n 1; else head -n 1 -- "$f"; fi`

type clipboard interface {
	Write(string) error
	Read() (string, error)
}

var newClipboard = func() (clipboard, error) {
	c, err := platform.DefaultClipboard()
	return c, err
}

// secretRemote: sunucu kabuğuna giden komut. Bütün parçalar doğrulanmış, tek tırnak içermeyen sabit ya da dar karakter kümeli değerlerdir.
func secretRemote(root, file, key string) string {
	return "sudo -S -p '' sh -c '" + secretScript + "' keylab '" + root + "' '" + file + "' '" + key + "'"
}

// CopySecret: paketin kartındaki sırrı sunucudan okuyup panoya kopyalar. Çıkış kodu: 0 başarı, 2 geçersiz girdi, 190 yapılamadı.
func (c *CLI) CopySecret(id, card, server string, hold time.Duration) int {
	ec := &ExecCtx{Stdin: c.Stdin, Stderr: c.Stderr, Ctx: c.Ctx}
	refuse := func(msg string) int {
		ec.say("%s\n", msg)
		return Refused
	}
	if !trust.IDValid(id) || !reActionName.MatchString(card) || !reServerName.MatchString(server) {
		ec.say("Geçersiz paket, kart ya da sunucu adı.\n")
		return 2
	}
	lock, err := trust.LoadLock(c.LockPath)
	if err != nil {
		return refuse(err.Error())
	}
	ver, mf, err := trust.Prepare(c.ComponentsDir, lock, id)
	if err != nil {
		return refuse(err.Error())
	}
	info, merrs, mcode := manifest.ValidateFile(mf, id, ver)
	if mcode != 0 {
		return refuse(strings.Join(merrs, "\n"))
	}
	p := "setting_card." + card + ".secret"
	label, file := manifest.InfoGet(info, p), manifest.InfoGet(info, p+"_file")
	root, key := manifest.InfoGet(info, p+"_root"), manifest.InfoGet(info, p+"_key")
	if label == "" || !manifest.SecretPathOK(root, file) || !manifest.SecretKeyOK(key) {
		return refuse("Bu kart için kopyalanacak bir parola bildirilmemiş.")
	}
	clip, err := newClipboard()
	if err != nil {
		return refuse("Pano kullanılamıyor: " + err.Error())
	}
	dir := filepath.Join(c.ServersDir, server)
	prefix := strings.ToUpper(server)
	ip, _ := serverGet(dir, prefix, "IP")
	user, _ := serverGet(dir, prefix, "USER")
	port, _ := serverGet(dir, prefix, "PORT")
	if port == "" {
		port = "22"
	}
	priv, _ := serverGet(dir, prefix, "KEY")
	if priv != "" {
		if priv[0] == '~' {
			priv = os.Getenv("HOME") + priv[1:]
		}
	} else {
		priv = filepath.Join(dir, "id_ed25519_"+server)
	}
	if !validTarget(ip, user, port) {
		return refuse("Sunucu bilgisi eksik/geçersiz (IP, kullanıcı, port).")
	}
	if st, err := os.Stat(priv); err != nil || !st.Mode().IsRegular() {
		return refuse("SSH key bulunamadı: " + priv)
	}
	if err := KnownHost(ip, port, c.KnownHosts); err != nil {
		return refuse(err.Error())
	}
	addRetry := c.AddRetry
	if addRetry == nil {
		addRetry = (&AgentAdder{Ask: ec.ask, Err: c.Stderr}).AddRetry
	}
	if err := Agent(prefix, priv, addRetry); err != nil {
		return refuse(err.Error())
	}

	ec.say("🔐 %s sunucudan okunacak; ekrana yazılmaz, yalnız panoya kopyalanır.\n", label)
	pw, err := ec.becomePassword()
	if err != nil {
		return refuse(err.Error())
	}
	args := append(append(SSHOptionsFor(user, ip, port), "-p", port, "-i", priv), user+"@"+ip, secretRemote(root, file, key))
	cmd := exec.CommandContext(ec.ctx(), "ssh", args...)
	var out bytes.Buffer
	cmd.Stdin = strings.NewReader(pw + "\n")
	cmd.Stdout = &limitedWriter{b: &out, max: secretMax + 2}
	cmd.Stderr = c.Stderr
	if err := cmd.Run(); err != nil {
		code := -1
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		}
		switch code {
		case 21:
			return refuse("Sunucuda paketin klasör kaydı yok (uygulama kurulu mu?).")
		case 22:
			return refuse("Sunucudaki klasör kaydı beklenen biçimde değil; okunmadı.")
		case 23:
			return refuse("Parola dosyası sunucuda yok (uygulama kurulu mu?).")
		}
		return refuse("Parola okunamadı (sudo parolası ya da bağlantı; ayrıntı yukarıda).")
	}
	value := strings.TrimRight(out.String(), "\r\n")
	if value == "" || len(value) > secretMax || strings.IndexFunc(value, func(r rune) bool { return r < 0x20 || r == 0x7f }) >= 0 {
		return refuse("Dosyada kopyalanabilir tek satırlık bir değer yok.")
	}
	if err := clip.Write(value); err != nil {
		return refuse("Panoya yazılamadı.")
	}
	ec.dropTypeahead() // parola yazılırken fazladan basılan Enter panoyu hemen sildirmesin
	ec.say("✅ Panoya kopyalandı. %d sn sonra panodan silinir; hemen silmek için Enter.\n", int(hold.Seconds()))
	ec.waitEnterOr(hold)
	if cur, err := clip.Read(); err == nil && strings.TrimRight(cur, "\r\n") != value {
		ec.say("Panoda artık başka bir şey var; dokunulmadı.\n")
		return 0
	}
	if err := clip.Write(""); err != nil {
		ec.say("⚠️  Pano silinemedi; panoyu elle temizleyin.\n")
		return Refused
	}
	ec.say("🧹 Pano silindi.\n")
	return 0
}

// waitEnterOr: Enter'a basılana, süre dolana ya da koşu iptal edilene dek bekler.
func (ec *ExecCtx) waitEnterOr(d time.Duration) {
	entered := make(chan struct{})
	in := ec.input()
	go func() {
		if _, err := in.ReadString('\n'); err == nil {
			close(entered)
		}
	}()
	ctx, cancel := context.WithTimeout(ec.ctx(), d)
	defer cancel()
	select {
	case <-entered:
	case <-ctx.Done():
	}
}

// limitedWriter: en çok max bayt tutar; fazlası atılır (değer zaten reddedilir).
type limitedWriter struct {
	b   *bytes.Buffer
	max int
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if room := l.max - l.b.Len(); room > 0 {
		l.b.Write(p[:min(room, len(p))])
	}
	return len(p), nil
}
