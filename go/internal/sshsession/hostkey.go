package sshsession

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Sunucu anahtarı değişmiş mi? ssh, kayıtlı host key ile sunucunun şimdi gösterdiği farklıysa ("REMOTE HOST IDENTIFICATION HAS CHANGED")
// soru sormadan bağlantıyı reddeder. Adres başka bir VM'e geçtiğinde (DHCP) ya da sunucu yeniden kurulduğunda bu olur. Bu dosya durumu
// algılar, iki parmak izini karşılaştırmak için gereken bilgiyi toplar ve (kullanıcı onaylarsa) yalnız o ana makinenin eski kaydını siler.

// HostKeyChange, ssh'ın değişmiş anahtar yüzünden reddettiği bir bağlantıyı anlatır.
type HostKeyChange struct {
	File    string   // ssh'ın uyarıda gösterdiği kayıt dosyası
	Line    int      // dosyadaki satır
	KeyType string   // ED25519, RSA, ...
	NewFP   string   // sunucunun şimdi gösterdiği parmak izi (SHA256:...)
	OldFPs  []string // dosyada bu ana makine için kayıtlı parmak izleri
	Pattern string   // ssh-keygen -F/-R kalıbı: ana makine, port 22 değilse [ana makine]:port
}

var (
	reChanged = regexp.MustCompile(`REMOTE HOST IDENTIFICATION HAS CHANGED`)
	reOffend  = regexp.MustCompile(`(?m)^Offending (\S+) key in (.+):(\d+)\s*$`)
	reNewFP   = regexp.MustCompile(`(?s)fingerprint for the (\S+) key sent by the remote host is\s+(SHA256:[A-Za-z0-9+/=]+)`)
	reFP      = regexp.MustCompile(`SHA256:[A-Za-z0-9+/=]+`)
)

// HostKeyChangedTitle, değişmiş anahtar anlatımının başlığıdır; toplu işlem, işin çıktısında sebebi bununla tanır.
const HostKeyChangedTitle = "Sunucunun SSH anahtarı değişmiş görünüyor"

// Explain, durumu kullanıcıya anlatır: iki parmak izi yan yana, kayıt yeri ve sunucunun konsolunda doğrulama komutu. Hiçbir şey silmez.
func (ch *HostKeyChange) Explain(w io.Writer) {
	old := "(dosyada bulunamadı)"
	if len(ch.OldFPs) > 0 {
		old = strings.Join(ch.OldFPs, ", ")
	}
	fmt.Fprintf(w, "\n⚠️  %s (%s).\n", HostKeyChangedTitle, ch.Pattern)
	fmt.Fprintf(w, "   Kayıtlı (eski):  %s\n", old)
	fmt.Fprintf(w, "   Şimdi gelen:     %s  (%s)\n", ch.NewFP, ch.KeyType)
	fmt.Fprintf(w, "   Kayıt: %s (satır %d)\n", ch.File, ch.Line)
	fmt.Fprintln(w, "   Sebep zararsız olabilir (sunucu yeniden kuruldu, adres başka bir sanal makineye geçti), ama aynı uyarı")
	fmt.Fprintln(w, "   ortadaki adam saldırısında da çıkar. Güvenmeden önce SUNUCUNUN KONSOLUNDA gelen parmak izini doğrulayın:")
	fmt.Fprintln(w, "     ssh-keygen -lf /etc/ssh/ssh_host_"+strings.ToLower(ch.KeyType)+"_key.pub")
}

// HostKeyNextStep, soru sorulamayan yerlerde (paket eylemi, toplu işlem, yeni giriş) anlatımın sonuna eklenir.
const HostKeyNextStep = "   Burada kayıt silinmedi. Doğruladıysanız KeyLab'da bu sunucunun sayfasında \"Terminal'de bağlan\"a basın; eski kaydın silinmesi orada sorulur."

// ParseHostKeyWarning, ssh'ın değişmiş-anahtar uyarısını ayrıştırır. Uyarı tam (başlık, kayıt satırı ve yeni parmak izi) değilse ok=false.
func ParseHostKeyWarning(stderr string) (file string, line int, keyType, newFP string, ok bool) {
	if !reChanged.MatchString(stderr) {
		return "", 0, "", "", false
	}
	o := reOffend.FindStringSubmatch(stderr)
	n := reNewFP.FindStringSubmatch(stderr)
	if o == nil || n == nil {
		return "", 0, "", "", false
	}
	ln, err := strconv.Atoi(o[3])
	if err != nil || ln < 1 {
		return "", 0, "", "", false
	}
	return o[2], ln, n[1], n[2], true
}

// HostKeyPattern, ssh-keygen -F/-R için ana makine kalıbıdır.
func HostKeyPattern(host, port string) string {
	if port == "" || port == "22" {
		return host
	}
	return "[" + host + "]:" + port
}

// KnownHostsFile, ssh'a verilen known_hosts seçeneklerinden dosya yolunu çıkarır; seçenek yoksa ssh'ın varsayılanı ~/.ssh/known_hosts.
func KnownHostsFile(opts []string) string {
	for i := 0; i+1 < len(opts); i++ {
		if opts[i] == "-o" && strings.HasPrefix(opts[i+1], "UserKnownHostsFile=") {
			return expandHome(strings.TrimPrefix(opts[i+1], "UserKnownHostsFile="))
		}
	}
	h, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(h, ".ssh", "known_hosts")
}

func expandHome(p string) string {
	if strings.HasPrefix(p, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, p[2:])
		}
	}
	return p
}

// SameFile, uyarıdaki dosya yolu bu uygulamanın kullandığı dosya mı (silme yalnız o dosyada yapılır).
func SameFile(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return filepath.Clean(expandHome(a)) == filepath.Clean(expandHome(b))
}

// ProbeArgs, anahtarı yoklayan ssh argümanlarıdır: etkileşimsiz, ortak bağlantı yok, kimlik doğrulama denenmez ("none").
// Anahtar doğrulaması kimlik doğrulamadan ÖNCE yapıldığı için değişmiş anahtar uyarısı hemen çıkar.
func ProbeArgs(user, host, port, key string, knownHosts []string) []string {
	a := []string{"-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes", "-o", "ConnectTimeout=10",
		"-o", "ControlMaster=no", "-o", "ControlPath=none", "-o", "IdentitiesOnly=yes",
		"-o", "PreferredAuthentications=none", "-o", "ForwardAgent=no", "-o", "ForwardX11=no", "-o", "ClearAllForwardings=yes"}
	a = append(a, knownHosts...)
	if key != "" {
		a = append(a, "-i", key)
	}
	return append(a, "-p", port, user+"@"+host, "true")
}

// Probe, ssh'ı çalıştırıp hata çıktısını döndürür (testte değiştirilir).
var Probe = func(args []string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, "ssh", args...)
	cmd.Stdout, cmd.Stderr = &out, &out
	_ = cmd.Run()
	return out.String()
}

// DetectHostKeyChange, başarısız bir bağlantıdan sonra çağrılır: etkileşimsiz tek bir yoklama yapar. Sebep değişmiş anahtar değilse
// (ağ, knock, kimlik doğrulama...) nil döner.
func DetectHostKeyChange(user, host, port, key string, knownHosts []string) *HostKeyChange {
	return HostKeyChangeFrom(Probe(ProbeArgs(user, host, port, key, knownHosts)), host, port)
}

// HostKeyChangeFrom, eldeki ssh hata çıktısından (yeniden bağlanmadan) aynı bilgiyi çıkarır; sebep değişmiş anahtar değilse nil.
func HostKeyChangeFrom(stderr, host, port string) *HostKeyChange {
	file, line, kt, nfp, ok := ParseHostKeyWarning(stderr)
	if !ok {
		return nil
	}
	ch := &HostKeyChange{File: file, Line: line, KeyType: kt, NewFP: nfp, Pattern: HostKeyPattern(host, port)}
	ch.OldFPs = StoredFingerprints(file, ch.Pattern)
	return ch
}

// StoredFingerprints, dosyada bu kalıp için kayıtlı parmak izleridir (yoksa boş).
func StoredFingerprints(file, pattern string) []string {
	out, err := exec.Command("ssh-keygen", "-l", "-F", pattern, "-f", file).Output()
	if err != nil {
		return nil
	}
	var fps []string
	seen := map[string]bool{}
	for _, l := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(l, "#") {
			continue
		}
		for _, fp := range reFP.FindAllString(l, -1) {
			if !seen[fp] {
				seen[fp] = true
				fps = append(fps, fp)
			}
		}
	}
	return fps
}

// ForgetHostKey, dosyadaki bu ana makinenin kayıtlarını siler. ssh-keygen -R önce <dosya>.old yedeğini yazar. Yalnız o kalıp silinir;
// sonunda kayıt gerçekten kalmadığı doğrulanır.
func ForgetHostKey(file, pattern string) error {
	if file == "" || pattern == "" || strings.HasPrefix(pattern, "-") || strings.ContainsAny(pattern, " \t\r\n") {
		return errors.New("geçersiz kalıp ya da dosya")
	}
	if out, err := exec.Command("ssh-keygen", "-R", pattern, "-f", file).CombinedOutput(); err != nil {
		return errors.New("ssh-keygen -R başarısız: " + strings.TrimSpace(string(out)))
	}
	if len(StoredFingerprints(file, pattern)) > 0 {
		return errors.New("kayıt silinemedi")
	}
	return nil
}
