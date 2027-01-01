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

// secretErr: kullanıcıya olduğu gibi gösterilen ret iletisi.
type secretErr string

func (e secretErr) Error() string { return string(e) }

// secretSource: kartın bildirdiği sır (etiket, dosya, temel klasör kaydı, anahtar).
type secretSource struct{ label, file, root, key string }

// loadSecretSource: kilidi, paketi ve bildirimi doğrulayıp kartın sır bilgisini çıkarır; hata iletisi kullanıcıya gösterilir.
func (c *CLI) loadSecretSource(id, card string) (secretSource, error) {
	lock, err := trust.LoadLock(c.LockPath)
	if err != nil {
		return secretSource{}, err
	}
	ver, mf, err := trust.Prepare(c.ComponentsDir, lock, id)
	if err != nil {
		return secretSource{}, err
	}
	info, merrs, mcode := manifest.ValidateFile(mf, id, ver)
	if mcode != 0 {
		return secretSource{}, secretErr(strings.Join(merrs, "\n"))
	}
	p := "setting_card." + card + ".secret"
	src := secretSource{label: manifest.InfoGet(info, p), file: manifest.InfoGet(info, p+"_file"),
		root: manifest.InfoGet(info, p+"_root"), key: manifest.InfoGet(info, p+"_key")}
	if src.label == "" || !manifest.SecretPathOK(src.root, src.file) || !manifest.SecretKeyOK(src.key) {
		return secretSource{}, secretErr("Bu kart için kopyalanacak bir parola bildirilmemiş.")
	}
	return src, nil
}

// secretTarget: sırrın okunacağı sunucu bağlantısı.
type secretTarget struct{ ip, user, port, priv string }

// resolveSecretTarget: sunucu kaydını okur; adres, SSH key, bilinen sunucu ve ssh-agent denetimlerini yapar.
func (c *CLI) resolveSecretTarget(ec *ExecCtx, server string) (secretTarget, error) {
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
		return secretTarget{}, secretErr("Sunucu bilgisi eksik/geçersiz (IP, kullanıcı, port).")
	}
	if st, err := os.Stat(priv); err != nil || !st.Mode().IsRegular() {
		return secretTarget{}, secretErr("SSH key bulunamadı: " + priv)
	}
	if err := KnownHost(ip, port, c.KnownHosts); err != nil {
		return secretTarget{}, err
	}
	addRetry := c.AddRetry
	if addRetry == nil {
		addRetry = (&AgentAdder{Ask: ec.ask, Err: c.Stderr}).AddRetry
	}
	if err := Agent(prefix, priv, addRetry); err != nil {
		return secretTarget{}, err
	}
	return secretTarget{ip, user, port, priv}, nil
}

// fetchSecret: sudo parolasını sorar, sırrı sunucudan okur ve tek satırlık güvenli bir değer olduğunu doğrular.
func (c *CLI) fetchSecret(ec *ExecCtx, src secretSource, t secretTarget) (string, error) {
	ec.say("🔐 %s sunucudan okunacak; ekrana yazılmaz, yalnız panoya kopyalanır.\n", src.label)
	ec.Host, ec.User, ec.Port, ec.Key = t.ip, t.user, t.port, t.priv
	pw, err := ec.becomePassword()
	if err != nil {
		return "", err
	}
	args := append(append(SSHOptionsFor(t.user, t.ip, t.port), "-p", t.port, "-i", t.priv), t.user+"@"+t.ip, secretRemote(src.root, src.file, src.key))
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
			return "", secretErr("Sunucuda paketin klasör kaydı yok (uygulama kurulu mu?).")
		case 22:
			return "", secretErr("Sunucudaki klasör kaydı beklenen biçimde değil; okunmadı.")
		case 23:
			return "", secretErr("Parola dosyası sunucuda yok (uygulama kurulu mu?).")
		}
		return "", secretErr("Parola okunamadı (sudo parolası ya da bağlantı; ayrıntı yukarıda).")
	}
	value := strings.TrimRight(out.String(), "\r\n")
	if value == "" || len(value) > secretMax || strings.IndexFunc(value, func(r rune) bool { return r < 0x20 || r == 0x7f }) >= 0 {
		return "", secretErr("Dosyada kopyalanabilir tek satırlık bir değer yok.")
	}
	return value, nil
}

// holdThenClear: değer panoda tutulur; süre dolunca (ya da Enter'da) pano, hâlâ aynı değeri taşıyorsa silinir.
func (ec *ExecCtx) holdThenClear(clip clipboard, value string, hold time.Duration) int {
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

// CopySecret: paketin kartındaki sırrı sunucudan okuyup panoya kopyalar. Çıkış kodu: 0 başarı, 2 geçersiz girdi, 190 yapılamadı.
func (c *CLI) CopySecret(id, card, server string, hold time.Duration) int {
	ec := &ExecCtx{Server: server, Stdin: c.Stdin, Stderr: c.Stderr, Ctx: c.Ctx, savedSudo: c.Sudo}
	refuse := func(msg string) int {
		ec.say("%s\n", msg)
		return Refused
	}
	if !trust.IDValid(id) || !reActionName.MatchString(card) || !reServerName.MatchString(server) {
		ec.say("Geçersiz paket, kart ya da sunucu adı.\n")
		return 2
	}
	src, err := c.loadSecretSource(id, card)
	if err != nil {
		return refuse(err.Error())
	}
	clip, err := newClipboard()
	if err != nil {
		return refuse("Pano kullanılamıyor: " + err.Error())
	}
	t, err := c.resolveSecretTarget(ec, server)
	if err != nil {
		return refuse(err.Error())
	}
	value, err := c.fetchSecret(ec, src, t)
	if err != nil {
		return refuse(err.Error())
	}
	if err := clip.Write(value); err != nil {
		return refuse("Panoya yazılamadı.")
	}
	return ec.holdThenClear(clip, value, hold)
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
