package main

import (
	"crypto/rand"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"keylab/internal/findings"
	"keylab/internal/platform"
	"keylab/internal/runner"
)

// Proxmox konukları için konsol. VM: ekran (VNC) `keylab vm-console` görevinin borularından geçer ve sayfadaki noVNC'ye ham akış olarak verilir;
// sudo parolası gerekirse görevin terminalinde sorulur. CT: metin konsolu (`pct console`) gömülü terminalde açılır.

const (
	consoleTask   = "vm_console"
	consoleMaxIn  = 64 << 10
	consoleKeyHdr = "X-Console-Key"
)

// vmConsole: görevle bu süreç arasındaki ekran verisi.
type vmConsole struct {
	key     string   // ekran parolası: tek kullanımlık, Proxmox 30 sn sonra geçersiz sayar
	in, out *os.File // in: ekrana giden, out: ekrandan gelen
	wmu     sync.Mutex
	taken   bool // VNC akışı baştan sona tek istemcinindir (TermSession.mu)
}

func newConsoleKey() string {
	const abc = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz0123456789"
	b := make([]byte, 0, 8)
	for r := make([]byte, 1); len(b) < 8; {
		if _, err := rand.Read(r); err == nil && int(r[0]) < 256/len(abc)*len(abc) {
			b = append(b, abc[int(r[0])%len(abc)])
		}
	}
	return string(b)
}

// guestOf: son okumada bu türde ve numarada görünen konuk. Dönen kayıttaki numara komuta girer; istekteki metin girmez.
func (a *App) guestOf(server, kind, id string) (Server, findings.Guest, int, error) {
	s, ok := a.findServerQuiet(server)
	if !ok || !s.Valid || !s.isProxmox() {
		return Server{}, findings.Guest{}, http.StatusNotFound, errors.New("Proxmox sunucusu yok ya da yapılandırması geçersiz")
	}
	l, err := findings.LoadProxmox(a.stateDir, proxmoxPkg, s.Name)
	if err == nil && l != nil {
		for _, g := range l.Guests {
			if g.ID == id && g.Kind == kind && runner.GuestIDValid(g.ID) {
				return s, g, 0, nil
			}
		}
	}
	return Server{}, findings.Guest{}, http.StatusConflict, errors.New(`bu konuk son okumada yok; önce "Sunucudan oku" deyin`)
}

// openCT: container'ın konsolu (giriş ekranı) gömülü terminalde. Sudo parolası terminalde sorulur.
func (a *App) openCT(server, id string, rows, cols uint16) (*TermSession, int, error) {
	s, g, code, err := a.guestOf(server, "ct", id)
	if err != nil {
		return nil, code, err
	}
	return a.openTermCmd(s.Name, "CT "+g.Name, "sudo pct console "+g.ID, rows, cols)
}

// openVMConsole: VM ekranını taşıyan görev. Borular çocukta fd 3 (girdi) ve fd 4 (çıktı).
func (a *App) openVMConsole(server, id string, rows, cols uint16) (*TermSession, int, error) {
	if !platform.DefaultPTY().TerminalSupported() {
		return nil, http.StatusNotImplemented, errors.New("Windows'ta gömülü terminal henüz yok (WSL 2 kullanabilirsiniz)")
	}
	s, g, code, err := a.guestOf(server, "vm", id)
	if err != nil {
		return nil, code, err
	}
	if code, err := a.requireSession(s.Name); err != nil {
		return nil, code, err
	}
	childIn, in, err := os.Pipe()
	if err != nil {
		return nil, http.StatusInternalServerError, err
	}
	defer childIn.Close()
	out, childOut, err := os.Pipe()
	if err != nil {
		_ = in.Close()
		return nil, http.StatusInternalServerError, err
	}
	defer childOut.Close()
	con := &vmConsole{key: newConsoleKey(), in: in, out: out}
	fail := func(code int, err error) (*TermSession, int, error) {
		_, _ = in.Close(), out.Close()
		return nil, code, err
	}
	if _, err := io.WriteString(in, con.key+"\n"); err != nil {
		return fail(http.StatusInternalServerError, err)
	}
	extra := []*os.File{childIn, childOut}
	args, sudo, err := a.sudoArg(s.Name, []string{"-servers", a.serversDir, "-in-fd", "3", "-out-fd", "4", s.Name, g.ID}, len(extra))
	if err != nil {
		return fail(http.StatusInternalServerError, err)
	}
	if sudo != nil {
		defer sudo.Close()
		extra = append(extra, sudo)
	}
	ts, code, err := a.startTask(s.Name, "", consoleTask, g.Name+" · konsol", "server:"+consoleTask, taskProgram(selfExe()), append([]string{"vm-console"}, args...), filepath.Dir(filepath.Clean(a.compDir)), rows, cols, extra...)
	if err != nil {
		return fail(code, err)
	}
	ts.mu.Lock()
	ts.con = con
	done := ts.done
	ts.mu.Unlock()
	if done { // waitLoop boruyu görmeden bitti
		_ = in.Close()
	}
	return ts, 0, nil
}

// consoleOf: istekteki görevin ekranı; take: akışı bu istemci alır (ikinci istemciye verilmez).
func (a *App) consoleOf(id string, take bool) (*TermSession, *vmConsole) {
	ts := a.getTerm(id)
	if ts == nil {
		return nil, nil
	}
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if ts.con == nil || take && ts.con.taken {
		return nil, nil
	}
	ts.con.taken = ts.con.taken || take
	return ts, ts.con
}

// POST /api/console/stream?id= → ekrandan gelen ham veri. Yanıt, VM ekranı yanıt verince başlar; istemci ayrılınca görev sonlanır.
func (a *App) consoleStreamHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	ts, con := a.consoleOf(r.URL.Query().Get("id"), true)
	if con == nil {
		http.Error(w, "konsol oturumu yok", http.StatusNotFound)
		return
	}
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		select {
		case <-r.Context().Done(): // sayfa kapandı: bekleyen okuma biter, görev sonlanır
			ts.kill()
		case <-stop:
		}
		_ = con.out.Close()
	}()
	flush := http.NewResponseController(w)
	buf, started := make([]byte, 64<<10), false
	for {
		n, err := con.out.Read(buf)
		if n > 0 {
			if !started {
				started = true
				w.Header().Set("Content-Type", "application/octet-stream")
				w.Header().Set("Cache-Control", "no-store")
				w.Header().Set(consoleKeyHdr, con.key)
			}
			if _, werr := w.Write(buf[:n]); werr != nil || flush.Flush() != nil {
				ts.kill()
				return
			}
		}
		if err != nil {
			if !started {
				http.Error(w, "ekran açılamadı", http.StatusBadGateway)
			}
			return
		}
	}
}

// POST /api/console/input?id= (gövde: ham veri) → ekrana. İstemci istekleri sırayla gönderir.
func (a *App) consoleInputHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, consoleMaxIn))
	if err != nil {
		http.Error(w, "geçersiz istek", http.StatusBadRequest)
		return
	}
	_, con := a.consoleOf(r.URL.Query().Get("id"), false)
	if con == nil {
		http.Error(w, "konsol oturumu yok", http.StatusNotFound)
		return
	}
	con.wmu.Lock()
	defer con.wmu.Unlock()
	_ = con.in.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if _, err := con.in.Write(b); err != nil {
		http.Error(w, "konsol kapalı", http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
