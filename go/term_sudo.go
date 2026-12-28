package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// Terminalde sudo parola sorunca kasadaki parolayı KULLANICININ düğmesiyle göndermek.
// Parola tarayıcıya hiç gitmez: arayüz yalnız "gönder" der, uygulama kasadan okuyup açık oturumun PTY'sine yazar.
// Kendiliğinden GÖNDERİLMEZ: istem yalnız ekrandaki metinden tanınır ve sunucudaki herhangi bir program aynı metni basabilir.

var (
	// renk/kip (CSI) ve görünmeyen kabuk işaretleri (OSC: Ubuntu 26.04'te bash her komuttan önce basar, istemle aynı satıra düşer)
	ansiSeq = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)`)
	// "[sudo] password for ali: " (sudo; çevirileri dahil) ya da "[sudo: authenticate] Password: " (sudo-rs)
	sudoAsk = regexp.MustCompile(`^\[sudo(:[^\]]{1,40})?\] ([^:]{1,100}): ?$`)
)

// sudoPrompt: çıktının son satırı bu kullanıcının sudo parolasını mı soruyor? Adı yazan biçimde ad da tutmalıdır: `su` ile başka kullanıcıya ya
// da iç içe ssh ile başka sunucuya geçildiyse kasadaki parola oraya ait değildir.
func sudoPrompt(tail []byte, user string) bool {
	if len(tail) > 4096 {
		tail = tail[len(tail)-4096:]
	}
	if i := bytes.LastIndexAny(tail, "\r\n"); i >= 0 {
		tail = tail[i+1:]
	}
	m := sudoAsk.FindSubmatch(ansiSeq.ReplaceAll(tail, nil))
	if m == nil {
		return false
	}
	if len(m[1]) > 0 {
		return true
	}
	for _, w := range strings.Fields(string(m[2])) {
		if user != "" && strings.Trim(w, `'"’`) == user {
			return true
		}
	}
	return false
}

// setAskLocked: istem durumunu günceller, değiştiyse izleyenlere bildirir (s.mu tutulurken).
func (s *TermSession) setAskLocked(on bool) {
	if s.sudoAsk == on {
		return
	}
	s.sudoAsk = on
	s.broadcast(termEvent{Kind: "sudo", Data: askData(on)})
}

func askData(on bool) string {
	if on {
		return "1"
	}
	return "0"
}

var (
	errNoSudoAsk   = errors.New("terminal şu an sudo parolası sormuyor")
	errNoSudoSaved = errors.New("bu sunucunun sudo parolası kasada yok ya da kasa kilitli")
)

// sendSudo: istem hâlâ ekrandaysa parolayı yazar. İstem başına BİR KEZ: ikinci basış, komut başladıktan sonra kabuğa düşüp ekranda görünürdü.
func (s *TermSession) sendSudo(pw string) error {
	if pw == "" {
		return errNoSudoSaved
	}
	s.mu.Lock()
	ok := s.sudoAsk && !s.done
	if ok {
		s.setAskLocked(false)
		s.lastActive = time.Now()
	}
	s.mu.Unlock()
	if !ok {
		return errNoSudoAsk
	}
	if err := s.writePTY([]byte(pw + "\n")); err != nil {
		return errors.New("gönderilemedi")
	}
	return nil
}

// POST /api/term/sudo {id}: yanıt parola içermez.
func (a *App) termSudoHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req); err != nil {
		http.Error(w, "geçersiz istek", http.StatusBadRequest)
		return
	}
	ts := a.getTerm(req.ID)
	if ts == nil {
		http.Error(w, "oturum yok", http.StatusNotFound)
		return
	}
	if err := ts.sendSudo(a.vaultM().sudoFor(ts.Server)); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	a.auditTerm("sudo-kasadan", ts.Server, ts.ID)
	writeJSON(w, map[string]any{"ok": true})
}
