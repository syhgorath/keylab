package runner

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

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

// pipedKnock: uygulamanın boruyla verdiği dizi (misafir modda kasa yalnız uygulama sürecinde açıktır; alt süreç Keychain'e de gitmez).
type pipedKnock struct {
	platform.NoSecrets
	seq string
}

func (p pipedKnock) Find(string) (string, bool) { return p.seq, p.seq != "" }
func (p pipedKnock) Has(string) bool            { return p.seq != "" }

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
	return pipedKnock{seq: strings.TrimSuffix(string(b), "\n")}, nil
}

// SecretPipe: değeri yalnız çocuk sürecin okuyacağı bir boruya koyar (uygulama → `keylab run -knock-fd`).
func SecretPipe(value string) (*os.File, error) { return passwordPipe(value) }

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
	sudo := "sudo"
	if ec.BecomeExe != "" {
		sudo = ec.BecomeExe
	}
	sudo += " -S -k -p ''"
	// remote: çıktı tampona alınır ve süzülür; betik ya da sudo değeri yankılasa bile ekrana ve günlüğe geçmez
	remote := func(rcmd, input string) (int, string) {
		cmd := exec.CommandContext(ec.ctx(), "ssh", append(sshBase(ec), "-T", ec.User+"@"+ec.Host, rcmd)...)
		var out bytes.Buffer
		w := &limitedWriter{b: &out, max: secretOutMax}
		cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(input), w, w
		cmd.WaitDelay = 500 * time.Millisecond
		return exitCode(cmd.Run()), hideSecrets(out.String(), k.Seq, pw)
	}
	if rc, out := remote(sudo+" true", pw+"\n"); rc != 0 {
		ec.say("%s", out)
		ec.secret, ec.secretAsked = "", false
		return ec.refuse("Sudo parolası doğrulanamadı; dizi sunucuya gönderilmedi.")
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
