package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"keylab/internal/platform"
	"keylab/internal/runner"
	"keylab/internal/servers"
)

// Etkileşimli sunucu işlemleri (kabuktaki ImportSSHConfig.sh, Knock.sh knock_manage, SSHModuleEdit.sh ssh_keychain_manage).
// Terminal menüsü (ok tuşu/fzf) bilerek yoktur: kabuğun düz numaralı akışının aynısı. İstem metinleri kabukla aynıdır.

// Servers: bağımlılıklar.
type Servers struct {
	Dir         string // servers/
	In          *bufio.Reader
	Out, Err    io.Writer
	ChildIn     *os.File         // security/ssh-add gibi alt süreçlerin terminali
	Keychain    platform.Secrets // nil: platform.Default()
	DefaultUser string           // ~/.ssh/config'te User yoksa (kabuk: $USER)
	Askpass     string           // ssh-add askpass olarak çağrılacak ikili (boşsa kendisi)
}

func (s *Servers) say(f string, a ...any) { fmt.Fprintf(s.Out, f+"\n", a...) }

func (s *Servers) ask(prompt string) (string, bool) {
	fmt.Fprint(s.Err, prompt)
	l, err := s.In.ReadString('\n')
	if err != nil && l == "" {
		fmt.Fprintln(s.Err)
		return "", false
	}
	return strings.TrimSuffix(l, "\n"), true
}

// ImportSSHConfig, ImportSSHConfig.sh (düz akış): ~/.ssh/config'teki Host kayıtlarından seçilenleri servers/ altına yazar.
// Private key'ler KOPYALANMAZ; IdentityFile yolu KEY olarak yazılır.
func (s *Servers) ImportSSHConfig(config string) int {
	if st, err := os.Stat(config); err != nil || !st.Mode().IsRegular() {
		s.say("⚠️  Config bulunamadı: %s", config)
		return 1
	}
	ents, _ := servers.ParseSSHConfig(config)
	user := s.DefaultUser
	for i := range ents {
		if ents[i].User == "" {
			ents[i].User = user
		}
		if ents[i].Port == "" {
			ents[i].Port = "22"
		}
	}
	if len(ents) == 0 {
		s.say("Joker içermeyen Host kaydı bulunamadı.")
		return 0
	}
	s.say("Bulunan sunucular (%s):", config)
	for i, e := range ents {
		s.say("  %2d) %-20s %s@%s:%s", i+1, e.Alias, e.User, e.Host, e.Port)
	}
	s.say("")
	pick, ok := s.ask("İçe aktarılacaklar (örn: 1,3  |  a = hepsi  |  Enter = iptal): ")
	if !ok || pick == "" {
		s.say("İptal edildi.")
		return 0
	}
	var sel []servers.HostEntry
	if pick == "a" || pick == "A" {
		sel = ents
	} else {
		for _, n := range strings.FieldsFunc(pick, func(r rune) bool { return r == ',' || r == ' ' }) {
			if i, err := strconv.Atoi(n); err == nil && strings.Trim(n, "0123456789") == "" && i >= 1 && i <= len(ents) {
				sel = append(sel, ents[i-1])
			} else {
				s.say("⚠️  Geçersiz seçim atlandı: %s", n)
			}
		}
	}
	imported := 0
	for _, e := range sel {
		r := servers.ImportHosts(s.Dir, []servers.HostEntry{e}, s.DefaultUser)[0]
		switch {
		case r.Skipped:
			s.say("⏭️  %s zaten var, atlandı", r.Name)
		case r.Err != nil:
			s.say("⚠️  %s içe aktarılamadı (geçersiz değer)", r.Name)
		default:
			k := ""
			if e.IdentityFile != "" {
				k = "  key: " + e.IdentityFile
			}
			s.say("✅ %s (%s)%s", r.Name, servers.Prefix(r.Name), k)
			imported++
		}
	}
	s.say("")
	s.say("%d sunucu eklendi. Passphrase'i Keychain'e eklemek için (varsa):", imported)
	s.say("  security add-generic-password -U -a USBMonitor_<ÖNEK>_Passphrase -s USBMonitor -w")
	return 0
}

// secrets: gizli değer deposu (platform katmanı); verilmediyse bu işletim sisteminin varsayılanı.
func (s *Servers) secrets() platform.Secrets {
	if s.Keychain != nil {
		return s.Keychain
	}
	return platform.Default()
}

func (s *Servers) keyNote() {
	s.say("🔐 macOS şimdi SSH anahtarınızın PASSPHRASE'ini (anahtarı oluştururken verdiğiniz) Keychain'e kaydetmek için soracak.")
	s.say("   İstem 'password data for new item:' diye görünür; yazarken ekranda bir şey görünmez.")
	s.say("   Aynı passphrase'i yazın; macOS doğrulama için bir kez daha sorabilir. Sunucunun sudo parolası DEĞİLDİR.")
}

func (s *Servers) dirOf(name string) (string, bool) {
	if !servers.NameValid(name) {
		fmt.Fprintf(s.Err, "⚠️  Geçersiz sunucu adı: %s\n", name)
		return "", false
	}
	d := filepath.Join(s.Dir, name)
	if st, err := os.Stat(filepath.Join(d, "server.env")); err != nil || !st.Mode().IsRegular() {
		fmt.Fprintf(s.Err, "⚠️  Sunucu yok: %s\n", name)
		return "", false
	}
	return d, true
}

func protoOK(v string) bool { return v == "tcp" || v == "udp" }
func delayOK(v string) bool {
	n, err := strconv.Atoi(v)
	return err == nil && strings.Trim(v, "0123456789") == "" && n <= 5000
}

// knockAsk, _knock_ask: geçersizse nedenini söyleyip yeniden sorar (en çok 3 deneme); yanıt küçük harfe çevrilir.
func (s *Servers) knockAsk(prompt, def string, ok func(string) bool, why string) (string, bool) {
	for tries := 0; tries < 3; tries++ {
		ans, got := s.ask(prompt)
		if !got {
			return "", false
		}
		if ans == "" {
			ans = def
		}
		ans = strings.ToLower(ans)
		if ok(ans) {
			return ans, true
		}
		s.say("   ⚠️  '%s' geçerli değil: %s", ans, why)
	}
	s.say("⚠️  3 geçersiz deneme; ayar yapılmadı.")
	return "", false
}

// askSequence: knock dizisini ekranda göstermeden sorar; geçersizse nedenini söyleyip yeniden sorar (en çok 3 deneme).
// Bilinçli fark: kabuk diziyi macOS'un "password data for new item" istemine yazdırırdı (iki kez, parola sanılıyordu).
func (s *Servers) askSequence() (string, bool) {
	if s.ChildIn != nil {
		off := exec.Command("stty", "-echo")
		off.Stdin = s.ChildIn
		if off.Run() == nil {
			defer func() {
				on := exec.Command("stty", "echo")
				on.Stdin = s.ChildIn
				on.Run()
				fmt.Fprintln(s.Err)
			}()
		}
	}
	for tries := 0; tries < 3; tries++ {
		ans, ok := s.ask("    Dizi (portlar, örn. 7000,8000,9000): ")
		if !ok {
			return "", false
		}
		ans = strings.TrimSpace(ans)
		if servers.KnockPortsValid(ans) {
			return ans, true
		}
		fmt.Fprintln(s.Err)
		s.say("   ⚠️  Dizi geçerli değil: 1-10 port, her biri 1-65535, virgülle ayrılmış, boşluksuz (örnek: 7000,8000,9000)")
	}
	s.say("⚠️  3 geçersiz deneme; ayar yapılmadı.")
	return "", false
}

// storeSecret: değeri `security -i` ile komut satırında GÖSTERMEDEN (stdin'den) Keychain'e yazar.
func (s *Servers) storeSecret(account, value string) error {
	return s.secrets().Set(account, value)
}

// KnockManage, knock_manage (düz akış): protokol, bekleme ve dizi ayarı; dizi Keychain'de.
func (s *Servers) KnockManage(name string) int {
	dir, ok := s.dirOf(name)
	if !ok {
		return 1
	}
	prefix := servers.Prefix(name)
	account := servers.KnockAccount(prefix)
	s.say("")
	fmt.Fprintf(s.Out, "%s\n\n", "Port knocking: sunucunun SSH portu kapalıyken, önceden kararlaştırılmış bir port\nsırasına 'vurarak' açtırma yöntemidir. Sunucu yöneticisi bu sırayı sunucuda tanımlamış olmalı.")
	if servers.KnockEnabled(dir) && s.secrets().Has(account) {
		p, _ := servers.Get(dir, "KNOCK_PROTO")
		d, _ := servers.Get(dir, "KNOCK_DELAY_MS")
		s.say("Durum: ✅ etkin (%s, gecikme %s ms; dizi Keychain'de)", p, d)
	} else {
		s.say("Durum: ❌ kapalı")
	}
	s.say("  1) Diziyi kaydet / güncelle")
	s.say("  2) Kapat (Keychain kaydını sil)")
	s.say("  0) Geri (q)")
	choice, got := s.ask("Seçim [0]: ")
	if !got {
		return 0
	}
	switch choice {
	case "1":
		s.say("")
		s.say("1/3 Protokol: knock paketlerinin türü. Çoğu kurulumda tcp; sunucu yöneticiniz udp dediyse udp.")
		proto, ok := s.knockAsk("    Protokol (tcp/udp) [Enter = tcp]: ", "tcp", protoOK, "yalnızca tcp veya udp yazın (bilmiyorsanız Enter = tcp)")
		if !ok {
			return 1
		}
		s.say("2/3 Bekleme: her vuruş arasında beklenecek süre (milisaniye). Bilmiyorsanız 300 uygundur.")
		delay, ok := s.knockAsk("    Bekleme ms (0-5000) [Enter = 300]: ", "300", delayOK, "0 ile 5000 arasında bir sayı yazın")
		if !ok {
			return 1
		}
		s.say("3/3 Dizi: sunucu yöneticisinin verdiği PORT SIRASI, virgülle ayrılmış, boşluksuz (örnek: 7000,8000,9000). Adım numarasını değil, portları yazın.")
		s.say("    Yazarken ekranda görünmez; Keychain'e kaydedilir (macOS ayrıca parola SORMAZ).")
		seq, ok := s.askSequence()
		if !ok {
			return 1
		}
		switch err := s.knockStore(dir, prefix, proto, delay, seq); {
		case errors.Is(err, ErrKnockVerify):
			s.say("⚠️  Kayıt doğrulanamadı ve silindi.")
			return 1
		case err != nil:
			s.say("⚠️  Kaydedilemedi")
			return 1
		}
		s.say("✅ Knock etkin (%s, %s ms): bağlanmadan önce otomatik gönderilir", proto, delay)
	case "2":
		s.knockForget(dir, prefix)
		s.say("✅ Knock kapatıldı")
	}
	return 0
}

// Etkileşimsiz knock API'si (arayüz formu): KnockManage'in sorular yerine parametreyle çalışan karşılığı.
// Dizi yalnızca `security -i` standart girdisiyle yazılır (komut satırında görünmez) ve ASLA geri döndürülmez.
var (
	ErrKnockStore  = errors.New("knock dizisi Keychain'e kaydedilemedi")
	ErrKnockVerify = errors.New("Keychain kaydı doğrulanamadı ve silindi")
)

// KnockInfo, bir sunucunun knock durumu (dizinin değeri yok).
type KnockInfo struct {
	Enabled  bool   `json:"enabled"` // server.env KNOCK=keychain
	HasSeq   bool   `json:"hasSeq"`  // dizi BU bilgisayarın Keychain'inde var mı
	Proto    string `json:"proto"`
	Delay    string `json:"delay"`
	PrevKept bool   `json:"prevKept,omitempty"` // dizi değişti, sunucuda onaylanana dek eskisi de saklanıyor
	Hint     string `json:"hint,omitempty"`     // kayıtlı dizinin maskeli ipucu: her portun yalnızca ilk ve son rakamı ("7••1, 7••2")
}

// MaskSequence: "7001,7002,12345" → "7••1, 7••2, 1•••5". 3+ haneli portta ilk ve son rakam görünür; 1-2 haneli portun
// tamamı gizlenir (iki rakamın ikisini de göstermek portu açığa çıkarırdı). Geçersiz dizi için "" döner.
func MaskSequence(seq string) string {
	if !servers.KnockPortsValid(seq) {
		return ""
	}
	parts := strings.Split(seq, ",")
	for i, p := range parts {
		if len(p) < 3 {
			parts[i] = strings.Repeat("•", len(p))
			continue
		}
		parts[i] = p[:1] + strings.Repeat("•", len(p)-2) + p[len(p)-1:]
	}
	return strings.Join(parts, ", ")
}

func (s *Servers) serverDir(name string) (string, error) {
	if !servers.NameValid(name) {
		return "", errors.New("geçersiz sunucu adı")
	}
	dir := filepath.Join(s.Dir, name)
	if st, err := os.Stat(filepath.Join(dir, "server.env")); err != nil || !st.Mode().IsRegular() {
		return "", errors.New("sunucu yok")
	}
	return dir, nil
}

// KnockStatus: ayarlar server.env'den, dizinin varlığı Keychain'den. Dizi okunur ama YALNIZCA maskeli ipucu (Hint) döner.
func (s *Servers) KnockStatus(name string) (KnockInfo, error) {
	dir, err := s.serverDir(name)
	if err != nil {
		return KnockInfo{}, err
	}
	p, _ := servers.Get(dir, "KNOCK_PROTO")
	d, _ := servers.Get(dir, "KNOCK_DELAY_MS")
	if p == "" {
		p = "tcp"
	}
	if d == "" {
		d = "300"
	}
	seq, has := s.secrets().Find(servers.KnockAccount(servers.Prefix(name)))
	servers.KnockPrevSweep(s.secrets(), dir, servers.Prefix(name)) // görev sürecinin (misafir mod) silemediği kayıt
	info := KnockInfo{Enabled: servers.KnockEnabled(dir), HasSeq: has, Proto: p, Delay: d, PrevKept: servers.KnockPrevKept(dir)}
	if has {
		info.Hint = MaskSequence(seq)
	}
	return info, nil
}

// KnockSave: doğrular, diziyi Keychain'e yazar, geri okuyup denetler, sonra server.env'i günceller.
func (s *Servers) KnockSave(name, proto, delay, seq string) error {
	dir, err := s.serverDir(name)
	if err != nil {
		return err
	}
	if !protoOK(proto) {
		return errors.New("protokol tcp veya udp olmalı")
	}
	if !delayOK(delay) {
		return errors.New("bekleme 0-5000 ms arasında bir sayı olmalı")
	}
	account := servers.KnockAccount(servers.Prefix(name))
	if seq == "" { // dizi boş: bu bilgisayarda kayıtlı dizi KORUNUR, yalnızca protokol ve bekleme güncellenir
		if !s.secrets().Has(account) {
			return errors.New("dizi gerekli: bu bilgisayarın Keychain'inde kayıtlı dizi yok")
		}
	} else if !servers.KnockPortsValid(seq) {
		return errors.New("dizi virgülle ayrılmış 1-10 port olmalı (her biri 1-65535, boşluksuz)")
	}
	return s.knockStore(dir, servers.Prefix(name), proto, delay, seq)
}

// knockStore: doğrulanmış ayarı yazar (seq boşsa kayıtlı dizi kalır). Ayar değişiyorsa ÖNCE eskisi saklanır: sunucu yeni diziyi onaylanana dek
// tanımaz. Zaten saklanan bir eski ayar varsa o kalır (sunucudaki odur); eski ayara dönülürse saklanan kayıt silinir.
func (s *Servers) knockStore(dir, prefix, proto, delay, seq string) error {
	kc, account := s.secrets(), servers.KnockAccount(prefix)
	old, had := servers.Knock{}, false
	if servers.KnockEnabled(dir) {
		k, err := servers.KnockLoad(kc, dir, prefix)
		old, had = k, err == nil
	}
	next := servers.Knock{Seq: seq, Proto: proto}
	next.DelayMS, _ = strconv.Atoi(delay)
	if seq == "" {
		next.Seq, _ = kc.Find(account)
	}
	kept, prev := false, servers.Knock{}
	if prev, kept = servers.KnockPrev(kc, dir, prefix); !kept && had && next != old {
		if servers.KnockPrevSave(kc, dir, prefix, old) != nil {
			return ErrKnockStore
		}
	}
	if seq != "" {
		undo := func(cause error) error {
			if had {
				_ = s.storeSecret(account, old.Seq)
			}
			if !kept {
				servers.KnockPrevClear(kc, dir, prefix)
			}
			return cause
		}
		if err := s.storeSecret(account, seq); err != nil {
			return undo(ErrKnockStore)
		}
		if got, _ := kc.Find(account); got != seq {
			kc.Delete(account)
			return undo(ErrKnockVerify)
		}
	}
	servers.Set(dir, "KNOCK", "keychain")
	servers.Set(dir, "KNOCK_PROTO", proto)
	servers.Set(dir, "KNOCK_DELAY_MS", delay)
	if kept && next == prev {
		servers.KnockPrevClear(kc, dir, prefix)
	}
	return nil
}

// knockForget: knock'u kapatır; dizinin ve saklanan eskisinin kaydını siler.
func (s *Servers) knockForget(dir, prefix string) {
	s.secrets().Delete(servers.KnockAccount(prefix))
	servers.KnockPrevClear(s.secrets(), dir, prefix)
	servers.Set(dir, "KNOCK", "")
}

// KnockForgetPrev: saklanan eski diziyi siler (sunucu KeyLab dışından yönetiliyorsa onay hiç gelmez).
func (s *Servers) KnockForgetPrev(name string) error {
	dir, err := s.serverDir(name)
	if err != nil {
		return err
	}
	servers.KnockPrevClear(s.secrets(), dir, servers.Prefix(name))
	return nil
}

// KnockDisable: Keychain kaydını siler ve knock'u kapatır.
func (s *Servers) KnockDisable(name string) error {
	dir, err := s.serverDir(name)
	if err != nil {
		return err
	}
	s.knockForget(dir, servers.Prefix(name))
	return nil
}

// KeychainManage, ssh_keychain_manage (düz akış): passphrase Keychain kaydını kaydet/güncelle/sil; kayıttan sonra anahtarı açarak doğrular.
func (s *Servers) KeychainManage(name string) int {
	dir, ok := s.dirOf(name)
	if !ok {
		return 1
	}
	prefix := servers.Prefix(name)
	account := servers.PassphraseAccount(prefix)
	key := servers.KeyPath(s.Dir, name)
	s.say("")
	if s.secrets().Has(account) {
		s.say("Keychain kaydı: ✅ var (%s)", account)
	} else {
		s.say("Keychain kaydı: ❌ yok")
	}
	s.say("  1) Kaydet / güncelle")
	s.say("  2) Sil")
	s.say("  0) Geri (q)")
	choice, got := s.ask("Seçim [0]: ")
	if !got {
		return 0
	}
	switch choice {
	case "1":
		s.keyNote()
		var in io.Reader // typed-nil *os.File tuzağı: ChildIn yoksa girdi yok
		if s.ChildIn != nil {
			in = s.ChildIn
		}
		if err := s.secrets().SetInteractive(account, in, s.Out, s.Err); err != nil {
			s.say("⚠️  Kaydedilemedi")
			return 0
		}
		s.say("✅ Keychain'e kaydedildi")
		if st, err := os.Stat(key); err == nil && st.Mode().IsRegular() {
			s.say("🔎 Doğrulanıyor (key agent'tan çıkarılıp passphrase ile yeniden ekleniyor)...")
			exec.Command("ssh-add", "-d", key).Run()
			ad := &runner.AgentAdder{Err: s.Err, Exe: s.Askpass}
			if ad.AddOnce(prefix, key) == nil {
				s.say("✅ Key açıldı, passphrase doğru.")
			} else {
				s.say("⚠️  Doğrulanamadı: passphrase yanlış olabilir. Seçenek 1 ile tekrar deneyin.")
			}
		}
	case "2":
		if s.secrets().Delete(account) {
			s.say("✅ Keychain kaydı silindi")
		} else {
			s.say("ℹ️  Silinecek kayıt yok")
		}
	}
	_ = dir
	return 0
}

// SendKnock: bağlanmadan önce knock gönderir (etkin değilse hiçbir şey yapmaz). Dizi platform.Default() deposundadır (Keychain).
func SendKnock(ctx context.Context, serversDir, name string) error {
	return SendKnockWith(ctx, platform.Default(), serversDir, name)
}

// SendKnockWith: SendKnock, ama dizi verilen depodan okunur (misafir modda şifreli kasa).
func SendKnockWith(ctx context.Context, kc platform.Secrets, serversDir, name string) error {
	if !servers.DirNameSafe(name) {
		return fmt.Errorf("geçersiz sunucu adı")
	}
	dir := filepath.Join(serversDir, name)
	if !servers.KnockEnabled(dir) {
		return nil // knock kapalıyken ad kuralı aranmaz: sunucu uygulamada kullanılabiliyorsa bağlanabilmeli
	}
	if !servers.NameValid(name) { // knock hesabı adı büyük harfe çevirir: yalnız küçük harf, rakam ve _ çakışmasız eşlenir
		return fmt.Errorf("port knocking için sunucu adı küçük harfle başlamalı; yalnız küçük harf, rakam ve _ içermeli (%s)", name)
	}
	ip, _ := servers.Get(dir, "IP")
	return servers.PreConnect(ctx, kc, dir, servers.Prefix(name), ip)
}
