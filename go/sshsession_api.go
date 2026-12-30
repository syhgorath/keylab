package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"time"

	"keylab/internal/cli"
	"keylab/internal/platform"
	"keylab/internal/runner"
	"keylab/internal/servers"
	"keylab/internal/sshsession"
)

// Ortak oturum (bkz. internal/sshsession): port knocking ya da iki adımlı giriş (server.env TWOFA=yes) isteyen sunucuda kullanıcı terminalde bir
// kez giriş yapar; paket eylemleri, parola kopyalama ve gömülü SSH terminali aynı bağlantıdan geçer.
//
// Oturum isteyen bir iş oturum yokken istenirse 428 döner; arayüz oturum görevini açar ve bitince işi yeniden ister.

// sessionState: sunucu sayfasının gösterdiği durum.
type sessionState struct {
	Supported bool `json:"supported"` // bu sistemde ortak oturum var mı (Windows'ta yok)
	TwoFA     bool `json:"twofa"`
	Needed    bool `json:"needed"` // knock ya da 2FA: oturumsuz eylem çalışmaz
	Active    bool `json:"active"`
	IdleMin   int  `json:"idleMin"`
}

func (a *App) sessionStateOf(name string) sessionState {
	st := sessionState{Supported: sshsession.Dir() != "", IdleMin: sshsession.IdleMinutes()}
	dir := filepath.Join(a.serversDir, name)
	v, _ := servers.Get(dir, "TWOFA")
	st.TwoFA = v == "yes"
	st.Needed = st.Supported && (st.TwoFA || servers.KnockEnabled(dir))
	if user, host, port, _, err := runner.ServerTarget(a.serversDir, name); err == nil && st.Supported {
		st.Active = sshsession.Alive(user, host, port)
	}
	return st
}

// requireSession: sunucuya bağlanan bir iş başlamadan önce. Oturum gerekmiyorsa ya da açıksa 0.
func (a *App) requireSession(name string) (int, error) {
	if !reName.MatchString(name) {
		return http.StatusBadRequest, fmt.Errorf("geçersiz istek")
	}
	if st := a.sessionStateOf(name); st.Needed && !st.Active {
		return http.StatusPreconditionRequired, fmt.Errorf("bu sunucu ortak oturum istiyor (port knocking ya da iki adımlı giriş): önce oturum açın")
	}
	return 0, nil
}

// openSession: knock (etkinse) süreç içinde gönderilir, ardından giriş görev terminalinde yapılır.
func (a *App) openSession(server string, rows, cols uint16) (*TermSession, int, error) {
	if !platform.DefaultPTY().TerminalSupported() || sshsession.Dir() == "" {
		return nil, http.StatusNotImplemented, fmt.Errorf("bu sistemde ortak oturum yok")
	}
	s, ok := a.findServerQuiet(server)
	if !ok || !s.Valid {
		return nil, http.StatusConflict, fmt.Errorf("sunucu yok ya da yapılandırması geçersiz")
	}
	kctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := cli.SendKnockWith(kctx, a.knockSecrets(), a.serversDir, server); err != nil {
		return nil, http.StatusBadGateway, a.knockFail(err)
	}
	return a.startTask(server, "", "session", server+" · oturum", "server:session", taskProgram(selfExe()), []string{"session-open", a.serversDir, server, a.auditFile()}, a.engineRoot(), rows, cols)
}

// /api/server-session  POST {name, action:"close"} ya da {name, action:"twofa", enabled}
func (a *App) serverSessionHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Name    string `json:"name"`
		Action  string `json:"action"`
		Enabled bool   `json:"enabled"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req) != nil || !reName.MatchString(req.Name) {
		http.Error(w, "geçersiz istek", http.StatusBadRequest)
		return
	}
	user, host, port, _, err := runner.ServerTarget(a.serversDir, req.Name)
	if err != nil {
		http.Error(w, "sunucu yok ya da yapılandırması geçersiz", http.StatusNotFound)
		return
	}
	switch req.Action {
	case "close":
		if err := sshsession.Close(user, host, port); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		a.auditTerm("server:session-close", req.Name, "-")
	case "twofa":
		v := "no"
		if req.Enabled {
			v = "yes"
		}
		a.vmu.Lock()
		err := servers.Set(filepath.Join(a.serversDir, req.Name), "TWOFA", v)
		a.vmu.Unlock()
		if err != nil {
			http.Error(w, "server.env yazılamadı", http.StatusInternalServerError)
			return
		}
	default:
		http.Error(w, "bilinmeyen eylem", http.StatusBadRequest)
		return
	}
	writeJSON(w, a.sessionStateOf(req.Name))
}
