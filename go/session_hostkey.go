package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"keylab/internal/platform"
	"keylab/internal/sshsession"
)

// Sunucunun SSH anahtarı değiştiğinde (adres başka bir VM'e geçti, sunucu yeniden kuruldu) ssh soru sormadan reddeder. Burada durum
// terminalde açıkça anlatılır: kayıtlı ve gelen parmak izi yan yana gösterilir; kullanıcı SUNUCUNUN KONSOLUNDA doğruladıysa ve açıkça "e"
// derse yalnız o ana makinenin eski kaydı silinir (yedek: <dosya>.old). Hiçbir zaman sessizce kabul edilmez; varsayılan cevap "hayır"dır.
// Silindikten sonra olağan "bu anahtarı kabul ediyor musunuz?" sorusu gelir ve gelen parmak izi yukarıdakiyle aynı olmalıdır.

// hostKeyIO: akışın girdi/çıktısı (testte değiştirilir). interactive=false (terminal değil): hiçbir şey sorulmaz ve silinmez.
type hostKeyIO struct {
	in          *bufio.Reader
	out, errw   io.Writer
	interactive bool
	removed     func(*sshsession.HostKeyChange) // eski kayıt silinince çağrılır (denetim kaydı); nil olabilir
}

// stdHostKeyIO: terminal girdisi/çıktısı; silinen anahtar kaydı audit dosyasına (boşsa yazılmaz) parmak izleriyle geçer.
func stdHostKeyIO(audit, server string) hostKeyIO {
	return hostKeyIO{removed: func(ch *sshsession.HostKeyChange) {
		writeAudit(audit, "hostkey-removed", server, ch.Pattern+" "+strings.Join(ch.OldFPs, ",")+" -> "+ch.NewFP)
	}, in: bufio.NewReader(os.Stdin), out: os.Stdout, errw: os.Stderr, interactive: platform.IsTerminal(os.Stdin)}
}

// resolveHostKeyChange, değişmiş anahtarı kullanıcıya anlatır. Eski kayıt silindiyse true döner (çağıran bir kez yeniden dener).
func resolveHostKeyChange(h hostKeyIO, ch *sshsession.HostKeyChange, known []string) bool {
	old := "(dosyada bulunamadı)"
	if len(ch.OldFPs) > 0 {
		old = strings.Join(ch.OldFPs, ", ")
	}
	manual := "ssh-keygen -R " + shQuote(ch.Pattern) + " -f " + shQuote(ch.File)
	fmt.Fprintf(h.errw, "\n⚠️  Sunucunun SSH anahtarı değişmiş görünüyor (%s).\n", ch.Pattern)
	fmt.Fprintf(h.errw, "   Kayıtlı (eski):  %s\n", old)
	fmt.Fprintf(h.errw, "   Şimdi gelen:     %s  (%s)\n", ch.NewFP, ch.KeyType)
	fmt.Fprintf(h.errw, "   Kayıt: %s (satır %d)\n", ch.File, ch.Line)
	fmt.Fprintln(h.errw, "   Sebep zararsız olabilir (sunucu yeniden kuruldu, adres başka bir sanal makineye geçti), ama aynı uyarı")
	fmt.Fprintln(h.errw, "   ortadaki adam saldırısında da çıkar. Güvenmeden önce SUNUCUNUN KONSOLUNDA gelen parmak izini doğrulayın:")
	fmt.Fprintln(h.errw, "     ssh-keygen -lf /etc/ssh/ssh_host_"+strings.ToLower(ch.KeyType)+"_key.pub")

	reason := ""
	switch {
	case !sshsession.SameFile(ch.File, sshsession.KnownHostsFile(known)):
		reason = "Uyarıdaki dosya bu uygulamanın kullandığı kayıt dosyası değil; otomatik silinmedi."
	case len(ch.OldFPs) == 0:
		reason = "Kayıt bu ana makine adıyla dosyada bulunamadı (başka bir ad ya da özet olabilir); otomatik silinmedi."
	case !h.interactive:
		reason = "Burada soru sorulamıyor (terminal değil); otomatik silinmedi."
	}
	if reason != "" {
		fmt.Fprintf(h.errw, "   %s\n   Doğruladıysanız elle: %s\n", reason, manual)
		return false
	}

	fmt.Fprint(h.errw, "   Eski kaydı silip anahtarı yeniden sorayım mı? [e/H]: ")
	line, _ := h.in.ReadString('\n')
	if a := strings.ToLower(strings.TrimSpace(line)); a != "e" && a != "evet" {
		fmt.Fprintf(h.errw, "   Silinmedi. Doğruladıysanız elle: %s\n", manual)
		return false
	}
	if err := sshsession.ForgetHostKey(ch.File, ch.Pattern); err != nil {
		fmt.Fprintf(h.errw, "   ⛔ Eski kayıt silinemedi: %v\n   Elle: %s\n", err, manual)
		return false
	}
	if h.removed != nil {
		h.removed(ch)
	}
	fmt.Fprintf(h.errw, "   🧹 Eski kayıt silindi (yedek: %s.old). Yeniden bağlanılıyor: anahtarı kabul etmeniz istenecek;\n", ch.File)
	fmt.Fprintf(h.errw, "      gelen parmak izi %s ile AYNI olmalı.\n\n", ch.NewFP)
	return true
}

// sessionResult, oturum açma denemesinin sonucudur.
type sessionResult int

const (
	sessionOK      sessionResult = iota
	sessionFailed                // genel hata (ağ, knock, kimlik doğrulama...)
	sessionHostKey               // sebep değişmiş sunucu anahtarıydı; ayrıntı zaten gösterildi
)

// openWithHostKeyRecovery, oturumu açar; başarısızsa sebebin değişmiş anahtar olup olmadığına bakar ve kullanıcı onaylarsa BİR kez daha dener.
func openWithHostKeyRecovery(open func() bool, detect func() *sshsession.HostKeyChange, h hostKeyIO, known []string) sessionResult {
	if open() {
		return sessionOK
	}
	ch := detect()
	if ch == nil {
		return sessionFailed
	}
	if !resolveHostKeyChange(h, ch, known) {
		return sessionHostKey
	}
	if open() {
		return sessionOK
	}
	return sessionFailed // silindikten sonra da açılmadı: sebep başka (anahtarı kabul etmeme, kod, knock...)
}
