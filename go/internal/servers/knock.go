package servers

import (
	"context"
	"errors"
	"fmt"
	"keylab/internal/platform"
	"net"
	"strconv"
	"strings"
	"time"
)

// Knock.sh (istemci tarafı port knocking) ve SSHModule.sh ssh_port_open / ssh_module_status karşılığı.
// Knock dizisi düz metin dosyada TUTULMAZ: Keychain hesabı USBMonitor_<ÖNEK>_Knock. server.env: KNOCK=keychain, KNOCK_PROTO, KNOCK_DELAY_MS.

const KeychainService = platform.KeychainService

// KnockAccount, knock_account.
func KnockAccount(prefix string) string { return "USBMonitor_" + prefix + "_Knock" }

// SudoAccount: sunucudaki sudo parolasının hesabı. Yalnız şifreli kasada durur (Keychain'e yazılmaz) ve kullanıcı eklemedikçe yoktur.
func SudoAccount(prefix string) string { return "USBMonitor_" + prefix + "_Sudo" }

// PassphraseAccount, ssh_keychain_account.
func PassphraseAccount(prefix string) string { return "USBMonitor_" + prefix + "_Passphrase" }

// KnockPortsValid, knock_ports_valid: "7000,8000,9000" — 1-10 port, her biri 1-65535.
func KnockPortsValid(seq string) bool {
	parts := strings.Split(seq, ",")
	if len(parts) < 1 || len(parts) > 10 {
		return false
	}
	for _, p := range parts {
		if p == "" || strings.Trim(p, "0123456789") != "" {
			return false
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return false
		}
	}
	return true
}

// KnockEnabled, knock_enabled.
func KnockEnabled(dir string) bool {
	v, _ := Get(dir, "KNOCK")
	return v == "keychain"
}

// KnockSettings: server.env'den protokol ve gecikme (varsayılan tcp, 300 ms); geçersizse hata (kabuk knock_pre_connect iletileri).
func KnockSettings(dir string) (proto string, delayMS int, err error) {
	proto, _ = Get(dir, "KNOCK_PROTO")
	if proto == "" {
		proto = "tcp"
	}
	ds, _ := Get(dir, "KNOCK_DELAY_MS")
	if ds == "" {
		ds = "300"
	}
	if proto != "tcp" && proto != "udp" {
		return "", 0, fmt.Errorf("KNOCK_PROTO geçersiz (%s): tcp veya udp olmalı", proto)
	}
	n, aerr := strconv.Atoi(ds)
	if aerr != nil || strings.Trim(ds, "0123456789") != "" || n > 5000 {
		return "", 0, fmt.Errorf("KNOCK_DELAY_MS geçersiz (%s): 0-5000 olmalı", ds)
	}
	return proto, n, nil
}

// Keychain: gizli değer deposunun macOS uygulaması (internal/platform); eski ad uyumluluk içindir. Testte PATH'teki sahte `security` ile değiştirilir.
type Keychain = platform.SecurityKeychain

// Dialer: knock vuruşu ve port yoklaması için bağlantı kurucu (testte yerel dinleyiciye yönlendirilir).
var dialTimeout = func(network, addr string, d time.Duration) (net.Conn, error) {
	return net.DialTimeout(network, addr, d)
}

// knockWait: vuruş gönderildikten sonra bağlantının bırakıldığı süre; yanıt beklenmez (SYN, bağlantı istenirken gider). Bağlantı açık kalırsa
// çekirdek aynı SYN'i yineler ve sunucudaki sıra bozulur. İlk yineleme için 1 sn'ye GÜVENİLMEZ: macOS, gidiş dönüş süresini bildiği sunucuda
// 50-115 ms sonra yineler (ölçüldü: 500 ms beklemeyle 28 dizinin hiçbiri tutmadı).
const knockWait = 20 * time.Millisecond

// knockLookup: ad çözücü (testte değiştirilir).
var knockLookup = net.DefaultResolver.LookupHost

// knockAddr: vuruşun gideceği adres. Ad önceden çözülür, yoksa çözme süresi knockWait'i tüketir ve vuruş hiç gitmez. IPv4 yeğlenir;
// çözülemezse ad olduğu gibi kalır.
func knockAddr(ctx context.Context, host string) string {
	if net.ParseIP(host) != nil {
		return host
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	addrs, err := knockLookup(ctx, host)
	if err != nil || len(addrs) == 0 {
		return host
	}
	for _, a := range addrs {
		if ip := net.ParseIP(a); ip != nil && ip.To4() != nil {
			return a
		}
	}
	return addrs[0]
}

// KnockSend, knock_send: her port için tek vuruş (en çok knockWait), aralarında delayMS bekler. Hatalar yok sayılır (kapalı porta SYN gitmiştir).
func KnockSend(ctx context.Context, ip, seq, proto string, delayMS int) {
	ip = knockAddr(ctx, ip)
	for _, p := range strings.Split(seq, ",") {
		n, _ := strconv.Atoi(p)
		addr := net.JoinHostPort(ip, strconv.Itoa(n))
		c, err := dialTimeout(proto, addr, knockWait)
		if err == nil {
			if proto == "udp" {
				c.SetWriteDeadline(time.Now().Add(time.Second))
				c.Write([]byte("x"))
			}
			c.Close()
		}
		if delayMS > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Duration(delayMS) * time.Millisecond):
			}
		}
	}
}

// ErrKnockSeqMissing: knock açık ama dizi depoda (Keychain ya da misafir modda kasa) yok. Çağıranlar errors.Is ile ayırt eder;
// başka hatalar (ad, ayar, dizi biçimi) bu iletiye çevrilmemelidir.
var ErrKnockSeqMissing = errors.New("Knock dizisi Keychain'de yok; 'Knock ayarları'nı yapın")

// Knock: sunucunun kayıtlı vuruş ayarı. Seq gizlidir: iletiye, günlüğe ya da komut satırına yazılmaz.
type Knock struct {
	Seq, Proto string
	DelayMS    int
}

// KnockLoad: server.env'deki ayarı ve depodaki diziyi okuyup doğrular (knock'un etkin olup olmadığına bakmaz).
func KnockLoad(kc platform.Secrets, dir, prefix string) (Knock, error) {
	proto, delay, err := KnockSettings(dir)
	if err != nil {
		return Knock{}, err
	}
	seq, ok := kc.Find(KnockAccount(prefix))
	if !ok {
		return Knock{}, ErrKnockSeqMissing
	}
	if !KnockPortsValid(seq) {
		return Knock{}, errors.New("Keychain'deki knock dizisi geçersiz")
	}
	return Knock{Seq: seq, Proto: proto, DelayMS: delay}, nil
}

// Dizi değişince sunucu, yenisi orada ONAYLANANA dek eskisini bekler (onaylanmazsa da eskisine döner). O süre boyunca önceki ayar ayrı bir
// kayıtta durur; server.env'de yalnız işareti vardır (KNOCK_PREV=keychain).
const knockPrevKey = "KNOCK_PREV"

// KnockPrevAccount: önceki vuruş ayarının hesabı.
func KnockPrevAccount(prefix string) string { return "USBMonitor_" + prefix + "_KnockPrev" }

// KnockPrevPack: önceki ayarın saklandığı biçim (tür:bekleme:dizi).
func KnockPrevPack(k Knock) string {
	return k.Proto + ":" + strconv.Itoa(k.DelayMS) + ":" + k.Seq
}

func knockPrevParse(s string) (Knock, bool) {
	f := strings.Split(s, ":")
	if len(f) != 3 || (f[0] != "tcp" && f[0] != "udp") || !KnockPortsValid(f[2]) {
		return Knock{}, false
	}
	n, err := strconv.Atoi(f[1])
	if err != nil || n < 0 || n > 5000 {
		return Knock{}, false
	}
	return Knock{Seq: f[2], Proto: f[0], DelayMS: n}, true
}

// KnockPrevKept: onay bekleyen bir dizi değişikliği yüzünden önceki ayar saklanıyor mu.
func KnockPrevKept(dir string) bool {
	v, _ := Get(dir, knockPrevKey)
	return v == "keychain"
}

// KnockPrev: saklanan önceki ayar. İşaret yoksa kayıt yok sayılır.
func KnockPrev(kc platform.Secrets, dir, prefix string) (Knock, bool) {
	if !KnockPrevKept(dir) {
		return Knock{}, false
	}
	s, ok := kc.Find(KnockPrevAccount(prefix))
	if !ok {
		return Knock{}, false
	}
	return knockPrevParse(s)
}

// KnockPrevSave: önceki ayarı saklar.
func KnockPrevSave(kc platform.Secrets, dir, prefix string, k Knock) error {
	if err := kc.Set(KnockPrevAccount(prefix), KnockPrevPack(k)); err != nil {
		return err
	}
	return Set(dir, knockPrevKey, "keychain")
}

// KnockPrevClear: önceki ayarı unutur. Görev süreci misafir modda kasaya yazamaz: işaret kalkar, kalan kaydı uygulama siler (KnockPrevSweep).
func KnockPrevClear(kc platform.Secrets, dir, prefix string) {
	if KnockPrevKept(dir) {
		_ = Set(dir, knockPrevKey, "")
	}
	kc.Delete(KnockPrevAccount(prefix))
}

// KnockPrevSweep: işareti kalkmış ama silinememiş eski kaydı temizler.
func KnockPrevSweep(kc platform.Secrets, dir, prefix string) {
	if !KnockPrevKept(dir) && kc.Has(KnockPrevAccount(prefix)) {
		kc.Delete(KnockPrevAccount(prefix))
	}
}

// knockProbe: vuruştan sonra SSH portunun açılıp açılmadığına bakma süresi; ilk SYN kapıdan önce varırsa 1 sn sonraki yinelemesi yetişsin.
const knockProbe = 2.0

// knockLastProbe: son vuruştan sonraki bakış daha uzundur; port burada da açılmazsa bağlantı hiç denenmez, yavaş ağda erken vazgeçilmesin.
const knockLastProbe = 4.0

// ErrKnockClosed: vuruşlar gitti ama SSH portu açılmadı. Bağlanmak boşunadır (ssh zaman aşımına kadar bekler, neden de görünmez).
var ErrKnockClosed = errors.New("vuruş gönderildi ama SSH portu açılmadı. Yeniden deneyin; sürerse sunucu kapalı olabilir ya da kayıtlı vuruş dizisi sunucudakinden farklıdır")

// knockRounds: port açılmazsa vuruş yinelenir; önceki ayar da deneniyorsa dizi başına 2, yalnız tek dizi varsa 3 tur. Tek vuruş kaybolabilir ya da hiç gitmeyebilir (knockWait kısadır; ilk kurulumların
// onay girişinde ilk vuruş üç kez üst üste tutmadı) ve o zaman ssh zaman aşımına kadar boşuna bekler.
const (
	knockRounds       = 2
	knockRoundsSingle = 3
)

// KnockOpen: bağlanmadan önce vuruş gönderir (knock kapalıysa hiçbir şey yapmaz) ve portun açıldığına bakar; açılmadıysa yineler. Önceki ayar
// saklanıyorsa sunucunun hangisini beklediği bilinmez: her turda önce yeni dizi, port açılmazsa eskisi gönderilir.
// Son vuruştan sonra da açılmadıysa ErrKnockClosed döner (süre dolduysa sonuç bilinmez, hata verilmez). proven: önceki ayar saklanırken, port kapalıyken YENİ dizi açtı.
func KnockOpen(ctx context.Context, kc platform.Secrets, dir, prefix, ip, port string) (proven bool, err error) {
	if !KnockEnabled(dir) {
		return false, nil
	}
	k, err := KnockLoad(kc, dir, prefix)
	if err != nil {
		return false, err
	}
	tries := []Knock{k}
	closed := false
	if prev, kept := KnockPrev(kc, dir, prefix); kept {
		tries = append(tries, prev)
		closed = !PortOpen(ip, port, knockProbe)
	}
	last := knockRoundsSingle - 1
	if len(tries) > 1 {
		last = knockRounds*len(tries) - 1
	}
	for n := 0; n <= last; n++ {
		t := tries[n%len(tries)]
		KnockSend(ctx, ip, t.Seq, t.Proto, t.DelayMS)
		if ctx.Err() != nil {
			return false, nil
		}
		wait := knockProbe
		if n == last {
			wait = knockLastProbe
		}
		if PortOpen(ip, port, wait) {
			return closed && n%len(tries) == 0, nil
		}
	}
	return false, ErrKnockClosed
}

// PreConnect, knock_pre_connect: etkin değilse hiçbir şey yapmaz. Keychain/ayar bozuksa hata (bağlantı denenmemeli).
func PreConnect(ctx context.Context, kc platform.Secrets, dir, prefix, ip string) error {
	port, _ := Get(dir, "PORT")
	if port == "" {
		port = "22"
	}
	_, err := KnockOpen(ctx, kc, dir, prefix, ip, port)
	return err
}

// PortOpen, ssh_port_open: TCP bağlantısı en çok secs saniyede kurulabiliyor mu.
func PortOpen(ip, port string, secs float64) bool {
	if secs <= 0 {
		secs = 1
	}
	c, err := dialTimeout("tcp", net.JoinHostPort(ip, port), time.Duration(secs*float64(time.Second)))
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// Status, ssh_module_status: "green" (açık), "red" (kapalı), "lock" (kapalı ama knock gerekir), "unset" (ayar yok/geçersiz).
// Durum denetimi knock GÖNDERMEZ.
func Status(serversDir, name string, timeoutSec float64) string {
	d := joinDir(serversDir, name)
	if !fileExists(d + "/server.env") {
		return "unset"
	}
	ip, _ := Get(d, "IP")
	port, _ := Get(d, "PORT")
	if port == "" {
		port = "22"
	}
	if ip == "" || ValidateTarget(ip, "x", port) != nil {
		return "unset"
	}
	if PortOpen(ip, port, timeoutSec) {
		return "green"
	}
	if KnockEnabled(d) {
		return "lock"
	}
	return "red"
}
