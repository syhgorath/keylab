package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"keylab/internal/cli"
	"keylab/internal/envx"
	"keylab/internal/runner"
	"keylab/internal/servers"
	"keylab/internal/sshsession"
)

// `keylab server-key test|use|new <servers klasörü> <sunucu> <denetim kaydı> [<anahtar>]`: görev terminalinde koşar.
//
//	test  şimdiki anahtarla giriş dener
//	use   var olan anahtara geçer: dener; sunucu tanımıyorsa genel anahtarı ekler ve yeniden dener
//	new   yeni ed25519 üretir, genel anahtarı ekler, dener
//
// Kural: denenen anahtarla giriş ÇALIŞMADAN server.env ve anahtar dosyaları değişmez. Eski anahtar ne sunucudan ne bu bilgisayardan silinir.

type loginResult int

const (
	loginOK       loginResult = iota
	loginRejected             // sunucu bu anahtarı tanımıyor
	loginStopped              // sunucu anahtarı tanıdı ama giriş tamamlanmadı (passphrase ya da doğrulama kodu)
	loginNoReach              // bağlantı kurulamadı
)

// parseLogin, `ssh -v -E` günlüğünden sonucu çıkarır. Çıkış kodu 0 yetmez: ~/.ssh/config başka bir anahtarla da girebilir.
func parseLogin(log, fp string, ok bool) loginResult {
	last, mine := "", false
	for _, l := range strings.Split(log, "\n") {
		if strings.Contains(l, "Server accepts key: ") {
			last = l
			mine = mine || strings.Contains(l, " "+fp)
		}
	}
	switch {
	case ok && strings.Contains(last, " "+fp):
		return loginOK
	case mine && !ok:
		return loginStopped
	case ok || strings.Contains(log, "Permission denied") || strings.Contains(log, "Too many authentication failures"):
		return loginRejected
	}
	return loginNoReach
}

type keyTask struct {
	serversDir, name, dir, audit string
	user, host, port, cur        string
	known                        []string
	knocked                      bool // ilk bağlantının vuruşunu uygulama gönderdi
	out                          io.Writer
}

func (k *keyTask) say(f string, a ...any) { fmt.Fprintf(k.out, f+"\n", a...) }

func (k *keyTask) target() string { return k.user + "@" + k.host }

// knock: ikinci ve sonraki bağlantılardan önce. Dizi yalnız uygulamanın kasasındaysa buradan gönderilemez; önceki vuruş hâlâ geçerli olabilir.
func (k *keyTask) knock() {
	if !k.knocked {
		k.knocked = true
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := cli.SendKnock(ctx, k.serversDir, k.name); errors.Is(err, servers.ErrKnockClosed) {
		k.say("⚠️  Port knocking: %v.", err)
	}
}

func onTerminal(cmd *exec.Cmd) *exec.Cmd {
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd
}

// login: ortak oturumu KULLANMADAN, yalnız verilen anahtarla yeni giriş (doğrulama kodu sorulabilir). AddKeysToAgent: burada yazılan
// passphrase'i eylemler yeniden sormasın. Günlük ayrı dosyaya gider; passphrase ve kod soruları terminalde kalır.
func (k *keyTask) login(key, fp string) (loginResult, string) {
	k.knock()
	tmp, err := os.MkdirTemp("", "keylab-key-")
	if err != nil {
		return loginNoReach, err.Error()
	}
	defer os.RemoveAll(tmp)
	logf := filepath.Join(tmp, "ssh.log")
	args := []string{"-v", "-E", logf, "-o", "ControlMaster=no", "-o", "ControlPath=none", "-o", "IdentitiesOnly=yes", "-o", "AddKeysToAgent=yes",
		"-o", "PreferredAuthentications=publickey,keyboard-interactive", "-o", "PasswordAuthentication=no", "-o", "StrictHostKeyChecking=ask",
		"-o", "ConnectTimeout=10", "-o", "ClearAllForwardings=yes", "-o", "ForwardAgent=no"}
	args = append(append(args, k.known...), "-i", key, "-p", k.port, k.target(), "true")
	err = onTerminal(exec.Command("ssh", args...)).Run()
	b, _ := os.ReadFile(logf)
	return parseLogin(string(b), fp, err == nil), string(b)
}

// addKeyScript: genel anahtarı (standart girdiden tek satır) authorized_keys'e ekler; zaten varsa dokunmaz, son satırı yarım bırakmaz.
const addKeyScript = `umask 077; IFS= read -r k; [ -n "$k" ] || exit 2; d="$HOME/.ssh"; f="$d/authorized_keys"; mkdir -p "$d" && touch "$f" || exit 3; ` +
	`grep -qxF -- "$k" "$f" && exit 0; if [ -s "$f" ] && [ -n "$(tail -c1 "$f")" ]; then echo >> "$f"; fi; printf "%s\n" "$k" >> "$f"`

// send: genel anahtarı sunucuya ekler. Açık ortak oturum varsa oradan, yoksa şimdiki anahtar ya da parolayla girer (sorular terminalde).
func (k *keyTask) send(pub string) error {
	args := sshsession.Options(k.user, k.host, k.port)
	if args == nil || !sshsession.Alive(k.user, k.host, k.port) {
		args = nil
		k.knock()
	}
	args = append(args, "-T", "-o", "StrictHostKeyChecking=ask", "-o", "ConnectTimeout=10", "-o", "ClearAllForwardings=yes", "-o", "ForwardAgent=no")
	if fileExists(k.cur) {
		args = append(args, "-o", "IdentitiesOnly=yes", "-i", k.cur)
	}
	args = append(append(args, k.known...), "-p", k.port, k.target(), "exec sh -c "+shQuote(addKeyScript))
	cmd := onTerminal(exec.Command("ssh", args...))
	cmd.Stdin = strings.NewReader(pub + "\n") // ssh parolayı /dev/tty'den sorar
	return cmd.Run()
}

// publicKey: yanındaki .pub, yoksa özel anahtardan türetilir (passphrase sorulabilir). Kullanıcının klasörüne dosya yazılmaz.
func publicKey(key string) (string, error) {
	b, err := os.ReadFile(key + ".pub")
	if err != nil {
		cmd := exec.Command("ssh-keygen", "-y", "-f", key)
		cmd.Stdin, cmd.Stderr = os.Stdin, os.Stderr
		if b, err = cmd.Output(); err != nil {
			return "", errors.New("genel anahtar türetilemedi")
		}
	}
	line, _, _ := strings.Cut(strings.TrimSpace(string(b)), "\n")
	if f := strings.Fields(line); len(f) < 2 {
		return "", errors.New("genel anahtar okunamadı")
	}
	return strings.TrimSpace(line), nil
}

// verify: giriş dener; sunucu anahtarı tanımıyorsa ve izin varsa ekleyip yeniden dener. true: bu anahtarla giriş çalıştı.
func (k *keyTask) verify(key, fp, pub string, fresh bool) bool {
	res, log := loginRejected, ""
	if !fresh {
		k.say("🔎 Bu anahtarla giriş deneniyor (%s:%s)…", k.target(), k.port)
		res, log = k.login(key, fp)
	}
	if res == loginRejected && pub != "" {
		if !fresh {
			k.say("ℹ️  Sunucu bu anahtarı tanımıyor.")
		}
		k.say("📤 Genel anahtar sunucuya ekleniyor; gerekirse şimdiki girişiniz (passphrase, parola ya da kod) sorulur…")
		if err := k.send(pub); err != nil {
			k.say("⛔ Genel anahtar eklenemedi. Sunucuda parola girişi kapalıysa ve eski anahtar yoksa, sunucunun konsolunda bu satırı ~/.ssh/authorized_keys dosyasına ekleyin:\n\n%s\n", pub)
			return false
		}
		k.say("🔎 Yeni anahtarla giriş deneniyor…")
		res, log = k.login(key, fp)
	}
	switch res {
	case loginOK:
		k.say("✅ Bu anahtarla giriş çalıştı.")
		return true
	case loginStopped:
		k.say("⛔ Sunucu anahtarı tanıdı ama giriş tamamlanmadı: passphrase ya da doğrulama kodu yanlış olabilir.")
	case loginRejected:
		k.say("⛔ Sunucu bu anahtarla girişi kabul etmedi.")
	default:
		if ch := sshsession.HostKeyChangeFrom(log, k.host, k.port); ch != nil {
			ch.Explain(k.out)
			k.say("%s", sshsession.HostKeyNextStep)
			return false
		}
		k.say("⛔ Sunucuya bağlanılamadı.")
		for _, l := range lastPlainLines(log, 3) {
			k.say("   %s", l)
		}
		if servers.KnockEnabled(k.dir) {
			k.say("   Port knocking açık: vuruşun süresi dolmuş olabilir, yeniden deneyin.")
		}
	}
	return false
}

// lastPlainLines: ssh günlüğünün ayrıntı (debug) olmayan son satırları.
func lastPlainLines(log string, n int) []string {
	var out []string
	for _, l := range strings.Split(log, "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "debug") && !strings.HasPrefix(l, "OpenSSH_") {
			out = append(out, l)
		}
	}
	return out[max(0, len(out)-n):]
}

// adoptNew: denenmiş yeni anahtarı asıl adına taşır; öndeki anahtar aynı klasörde ".old-<zaman>" adıyla kalır. Hata olursa eski düzen geri gelir.
func adoptNew(fresh, def, stamp string) (old string, err error) {
	var done [][2]string
	move := func(from, to string) error {
		if _, e := os.Lstat(from); os.IsNotExist(e) {
			return nil
		}
		if e := os.Rename(from, to); e != nil {
			return e
		}
		done = append(done, [2]string{from, to})
		return nil
	}
	if fileExists(def) {
		old = def + ".old-" + stamp
	}
	for _, m := range [][2]string{{def, def + ".old-" + stamp}, {def + ".pub", def + ".old-" + stamp + ".pub"}, {fresh, def}, {fresh + ".pub", def + ".pub"}} {
		if err = move(m[0], m[1]); err != nil {
			for i := len(done) - 1; i >= 0; i-- {
				_ = os.Rename(done[i][1], done[i][0])
			}
			return "", err
		}
	}
	return old, nil
}

// save: KEY ("" = klasördeki varsayılan ad) ve denenmiş parmak izi.
func (k *keyTask) save(key, fp string) error {
	if err := servers.Set(k.dir, "KEY", key); err != nil {
		return err
	}
	return servers.Set(k.dir, "KEY_TESTED", fp)
}

func (k *keyTask) run(op, chosen string) int {
	ctx := context.Background()
	oldFP := describeKey(ctx, k.cur).FP
	def := filepath.Join(k.dir, "id_ed25519_"+k.name)
	key := k.cur
	switch op {
	case "use":
		key = chosen
	case "new":
		key = def + ".new"
		if fileExists(key) {
			k.say("ℹ️  Önceki denemeden kalan yeni anahtar kullanılacak.")
		} else {
			k.say("🔑 Yeni ed25519 anahtarı üretiliyor. Bir passphrase belirleyin (boş bırakmanız önerilmez).")
			if onTerminal(exec.Command("ssh-keygen", "-t", "ed25519", "-a", "100", "-C", k.name, "-f", key)).Run() != nil {
				k.say("⛔ Anahtar üretilemedi; hiçbir şey değişmedi.")
				return 1
			}
			k.knocked = true // passphrase yazılırken ilk vuruşun süresi dolmuş olabilir: bağlantıdan önce yeniden gönderilir
		}
	}
	if st, err := os.Stat(key); err != nil || !st.Mode().IsRegular() {
		k.say("⛔ Anahtar dosyası yok: %s", tildePath(key))
		return 1
	} else if st.Mode().Perm()&0o077 != 0 {
		k.say("⛔ Anahtar dosyasını başkaları da okuyabiliyor; ssh böyle bir anahtarı kullanmaz. Önce: chmod 600 %s", shQuote(key))
		return 1
	}
	info := describeKey(ctx, key)
	pub := ""
	if op != "test" {
		p, err := publicKey(key)
		if err != nil {
			k.say("⛔ %v; hiçbir şey değişmedi.", err)
			return 1
		}
		pub = p
	}
	if info.FP == "" {
		k.say("⛔ Anahtarın parmak izi okunamadı: %s", tildePath(key))
		return 1
	}
	k.say("   Anahtar: %s · %s · %s", info.Type, info.FP, info.Path)
	if !k.verify(key, info.FP, pub, op == "new") {
		if op != "test" {
			k.say("   KeyLab eski ayarda kaldı; anahtar değiştirilmedi.")
		}
		return 1
	}
	env := ""
	switch {
	case op == "test":
		if err := servers.Set(k.dir, "KEY_TESTED", info.FP); err != nil {
			k.say("⛔ server.env yazılamadı: %v", err)
			return 1
		}
		return 0
	case key != def && filepath.Dir(key) == k.dir: // yeni ya da bu klasörde duran eski anahtar: asıl ada taşınır (USB'de mutlak yol yazılmaz)
		old, err := adoptNew(key, def, time.Now().Format("20060102-150405"))
		if err != nil {
			k.say("⛔ Anahtar dosyaları taşınamadı, eski düzen korundu: %v", err)
			return 1
		}
		if old != "" {
			k.say("   Eski anahtar silinmedi: %s", tildePath(old))
		}
	case key != def:
		env = tildePath(key)
	}
	if err := k.save(env, info.FP); err != nil {
		k.say("⛔ server.env yazılamadı: %v", err)
		return 1
	}
	writeAudit(k.audit, "server-key-changed", k.name, oldFP+" -> "+info.FP)
	k.say("✅ %s artık bu anahtarı kullanıyor. Eski anahtar sunucudan kaldırılmadı.", k.name)
	if oldFP != "" && oldFP != info.FP {
		k.say("ℹ️  Keychain'de ya da kasada kayıtlı passphrase varsa eski anahtara aittir; Özet sekmesinden yenileyin.")
	}
	return 0
}

func serverKeyCommand(args []string) int {
	if len(args) < 4 || (args[0] == "use") != (len(args) == 5) || (args[0] != "use" && args[0] != "new" && args[0] != "test") {
		fmt.Fprintln(os.Stderr, "kullanım: keylab server-key test|use|new <servers klasörü> <sunucu> <denetim kaydı> [<anahtar>]")
		return 2
	}
	user, host, port, cur, err := runner.ServerTarget(args[1], args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	k := &keyTask{serversDir: args[1], name: args[2], dir: filepath.Join(args[1], args[2]), audit: args[3],
		user: user, host: host, port: port, cur: cur, known: envx.KnownHostsOption(), out: os.Stdout}
	chosen := ""
	if len(args) == 5 {
		chosen = args[4]
	}
	return k.run(args[0], chosen)
}
