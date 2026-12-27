package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"keylab/internal/manifest"
	"keylab/internal/platform"
	"keylab/internal/servers"
)

// `secret_input` eylemi: paketin betiği sunucuda root olarak koşar ve gizli değeri (port knocking dizisi) YALNIZ standart girdiden alır.
// Değer komut satırına, ortam değişkenine, diske, günlüğe ya da ekrana yazılmaz; Ansible'a hiç verilmez.

// ErrKnockOff: dizi isteyen adım var ama sunucuda knock ayarı kapalı (kapı kurulursa KeyLab vuruş göndermez, bağlanamazdı).
var ErrKnockOff = errors.New("Port knocking bu sunucu için kapalı; önce sunucu sayfasındaki Port knocking ayarından diziyi kaydedin.")

// KnockForAction: sunucuya yazılacak dizi. Uygulama görev açmadan, yürütücü adımı koşmadan önce aynı kuralı uygular.
func KnockForAction(kc platform.Secrets, dir, prefix string) (servers.Knock, error) {
	if !servers.KnockEnabled(dir) {
		return servers.Knock{}, ErrKnockOff
	}
	return servers.KnockLoad(kc, dir, prefix)
}

// knockGate: bir koşunun vuruş durumu.
type knockGate struct {
	kc                    platform.Secrets // boş: Keychain
	dir, prefix, ip, port string
	say                   func(string, ...any)
	proven                bool // yeni girişte kapalı portu kayıtlı (yeni) dizi açtı
}

func (g *knockGate) secrets() platform.Secrets {
	if g.kc != nil {
		return g.kc
	}
	return platform.Default()
}

// open: yeni girişten hemen önce vuruş (knock kapalıysa hiçbir şey yapmaz).
func (g *knockGate) open(ctx context.Context) (err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	g.proven, err = servers.KnockOpen(ctx, g.secrets(), g.dir, g.prefix, g.ip, g.port)
	return err
}

// accepted: sunucu yeni diziyle çalışıyor (sent: dizi bu koşuda sunucuya yazıldı); saklanan eski dizi silinir. İkisi de değilse sunucudaki
// dizinin kayıtlı dizi olduğu bilinmez ve eskisi durur.
func (g *knockGate) accepted(sent bool) {
	if (sent || g.proven) && servers.KnockPrevKept(g.dir) {
		servers.KnockPrevClear(g.secrets(), g.dir, g.prefix)
		g.say("🚪 Sunucu yeni vuruş dizisini kabul etti; eski dizi silindi.\n")
	}
}

// pipedKnock: uygulamanın boruyla verdiği dizi (misafir modda kasa yalnız uygulama sürecinde açıktır; alt süreç Keychain'e de gitmez).
type pipedKnock struct {
	platform.NoSecrets
	seq  string
	prev string // sunucuda onaylanana dek saklanan önceki ayar (servers.KnockPrevPack); yoksa boş
}

func (p pipedKnock) Find(account string) (string, bool) {
	if strings.HasSuffix(account, servers.KnockPrevAccount("")[len("USBMonitor_"):]) {
		return p.prev, p.prev != ""
	}
	return p.seq, p.seq != ""
}
func (p pipedKnock) Has(account string) bool { _, ok := p.Find(account); return ok }

// KnockFromPipe: diziyi devralınan tanıtıcıdan okuyup kapatır. Başka bir alt süreç başlatılmadan ÖNCE çağrılmalıdır (tanıtıcı miras kalmasın).
func KnockFromPipe(fd uintptr) (platform.Secrets, error) {
	f := os.NewFile(fd, "knock")
	if f == nil {
		return nil, errors.New("Knock dizisi uygulamadan alınamadı.")
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || st.Mode()&os.ModeNamedPipe == 0 {
		return nil, errors.New("Knock dizisi uygulamadan alınamadı.")
	}
	b, err := io.ReadAll(io.LimitReader(f, 256))
	if err != nil {
		return nil, errors.New("Knock dizisi uygulamadan alınamadı.")
	}
	seq, prev, _ := strings.Cut(strings.TrimSuffix(string(b), "\n"), "\n")
	return pipedKnock{seq: seq, prev: prev}, nil
}

// SecretPipe: diziyi (ve saklanıyorsa önceki ayarı, ikinci satırda) yalnız çocuk sürecin okuyacağı bir boruya koyar (uygulama → `keylab run -knock-fd`).
func SecretPipe(seq, prev string) (*os.File, error) {
	if prev != "" {
		seq += "\n" + prev
	}
	return passwordPipe(seq)
}

// SudoMax: kasada saklanabilen en uzun sudo parolası (bayt).
const SudoMax = 256

// SudoFromPipe: uygulamanın kasadan boruyla verdiği sudo parolası (fd 0-2: verilmedi, boş). KnockFromPipe gibi alt süreçlerden önce çağrılmalıdır.
func SudoFromPipe(fd uintptr) (string, error) {
	if fd <= 2 {
		return "", nil
	}
	bad := errors.New("Sudo parolası uygulamadan alınamadı.")
	f := os.NewFile(fd, "sudo")
	if f == nil {
		return "", bad
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || st.Mode()&os.ModeNamedPipe == 0 {
		return "", bad
	}
	b, err := io.ReadAll(io.LimitReader(f, SudoMax+2))
	pw := strings.TrimSuffix(string(b), "\n")
	if err != nil || pw == "" || len(pw) > SudoMax {
		return "", bad
	}
	return pw, nil
}

// sudoStdin: parolayı standart girdiden okuyan sudo komutu (sunucudaki önbelleğe güvenmez).
func (ec *ExecCtx) sudoStdin() string {
	if ec.BecomeExe != "" {
		return ec.BecomeExe + " -S -k -p ''"
	}
	return "sudo -S -k -p ''"
}

// trySudo: parolayı sunucuda TEK BAŞINA dener. 0: kabul edildi (ya da sudo parola istemiyor), 255: bağlantı kurulamadı.
func (ec *ExecCtx) trySudo(pw string) (int, string) {
	return ec.remoteInput(ec.sudoStdin()+" true", pw+"\n", pw)
}

// remoteInput: komutu terminalsiz koşar, girdiyi standart girdiden verir. Çıktı tampona alınır ve gizli değerler süzülür: betik ya da sudo
// yankılasa bile ekrana ve günlüğe geçmez.
func (ec *ExecCtx) remoteInput(rcmd, input string, secrets ...string) (int, string) {
	cmd := exec.CommandContext(ec.ctx(), "ssh", append(sshBase(ec), "-T", ec.User+"@"+ec.Host, rcmd)...)
	var out bytes.Buffer
	w := &limitedWriter{b: &out, max: secretOutMax}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(input), w, w
	cmd.WaitDelay = 500 * time.Millisecond
	return exitCode(cmd.Run()), hideSecrets(out.String(), secrets...)
}

// SecretKnock: `secret_input` alanının tanınan tek değeri.
const SecretKnock = manifest.SecretKnockSequence

const secretOutMax = 64 << 10

// execSecretInput: önce sudo parolası TEK BAŞINA doğrulanır, sonra betik koşar. Ayrı doğrulama gereklidir: yanlış parolada sudo yeniden sorar ve
// girdideki sonraki satırı (gizli diziyi) parola denemesi sayardı.
func (ec *ExecCtx) execSecretInput(info []string, action, vf, work, sdir string) int {
	if ec.Knock == nil {
		return ec.refuse("Bu adım gizli bir değer ister; burada alınamıyor.")
	}
	k, err := ec.Knock()
	if err != nil {
		return ec.refuse(err.Error())
	}
	payload, script, rargs, fail := ec.scriptPayload(info, action, vf, work)
	if fail != "" {
		return ec.refuse(fail)
	}
	hash, herr := fileHash(payload)
	if herr != nil || !reHex64.MatchString(hash) {
		return ec.refuse("Betiğin özeti hesaplanamadı (sha256sum/shasum yok).")
	}
	pw, err := ec.becomePassword()
	if err != nil {
		return ec.refuse(err.Error())
	}
	remote := func(rcmd, input string) (int, string) { return ec.remoteInput(rcmd, input, k.Seq, pw) }
	sudo := ec.sudoStdin()
	if !ec.sudoProven {
		if rc, out := ec.trySudo(pw); rc != 0 {
			ec.say("%s", out)
			ec.secret, ec.secretAsked = "", false
			return ec.refuse("Sudo parolası doğrulanamadı; dizi sunucuya gönderilmedi.")
		}
	}

	logPath := filepath.Join(sdir, "last-run.log")
	note := fmt.Sprintf("komut: ssh -T -p %s %s@%s sudo bash%s  (betik: %s; gizli değer standart girdiden, KAYDEDİLMEZ)\n", ec.Port, ec.User, ec.Host, rargs, script)
	if err := os.WriteFile(logPath, []byte(note), 0o600); err != nil {
		return Refused
	}
	os.Chmod(logPath, 0o600)
	pf, err := os.Open(payload)
	if err != nil {
		return Refused
	}
	defer pf.Close()
	rpath, fail := ec.upload(pf)
	if fail != "" {
		return ec.refuse(fail)
	}
	defer ec.remoteRm(rpath)
	// ilk satır sudo'nundur; sudo parola istemiyorsa betiğe düşer ve betik onu atar (paket standardı)
	input := pw + "\nKNOCK_PORTS=" + k.Seq + "\nKNOCK_PROTO=" + k.Proto + "\nKNOCK_DELAY_MS=" + strconv.Itoa(k.DelayMS) + "\n"
	rc, out := remote(fmt.Sprintf("%s bash -c '%s' bash %s %s%s", sudo, remoteScript, rpath, hash, rargs), input)
	if ec.Stdout != nil {
		io.WriteString(ec.Stdout, out)
	}
	if lf, err := os.OpenFile(logPath, os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
		io.WriteString(lf, out)
		lf.Close()
	}
	if rc == 97 {
		ec.say("⛔ Sunucudaki betik özeti yerelle uyuşmadı: betik ÇALIŞTIRILMADI. Sunucuda /tmp'ye başka bir süreç yazmış olabilir; sunucuyu inceleyin.\n")
	}
	return rc
}

// hideSecrets: verilen değerleri metinden siler.
func hideSecrets(s string, secrets ...string) string {
	for _, x := range secrets {
		if x != "" {
			s = strings.ReplaceAll(s, x, "****")
		}
	}
	return s
}
