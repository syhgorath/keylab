package main

import (
	"net/http"

	"keylab/internal/findings"
)

// Sunucu logları sayfası: linux-hardening `logs` eyleminin bu bilgisayarda duran son özeti. Burada sunucuya bağlanılmaz; okuma ayrı bir eylemdir.
const logsPkg, logsAction = "linux-hardening", "logs"

// logSummary: Özet sekmesindeki tek satır (satırların kendisi olmadan); özet yoksa nil.
func (a *App) logSummary(server string) *findings.ServerLogs {
	l, err := findings.LoadServerLogs(a.stateDir, logsPkg, server)
	if err != nil || l == nil {
		return nil
	}
	l.Rows = nil
	return l
}

// readTarget: "bu bilgisayarda duran son okuma" uçlarının ortak girişi. Ad geçersizse yanıtı yazar ve ok=false döner. action: okuma eylemi "ready",
// bu sunucuda koşamıyorsa "blocked", kurulu paket sürümü tanımıyorsa "missing".
func (a *App) readTarget(w http.ResponseWriter, r *http.Request, pkg, id string) (name, action string, ok bool) {
	name = r.URL.Query().Get("server")
	if !reName.MatchString(name) {
		http.Error(w, "geçersiz", http.StatusBadRequest)
		return "", "", false
	}
	s, found := a.findServerQuiet(name)
	if !found {
		http.Error(w, "sunucu yok", http.StatusNotFound)
		return "", "", false
	}
	for _, p := range a.packageInfos(s) {
		for _, x := range p.Actions {
			if p.ID == pkg && x.ID == id {
				if !x.Applicable || !s.Valid {
					return name, "blocked", true
				}
				return name, "ready", true
			}
		}
	}
	return name, "missing", true
}

// GET /api/server-logs?server= → {server, logs|null, error?, action: "ready"|"blocked"|"missing"}
func (a *App) serverLogsHandler(w http.ResponseWriter, r *http.Request) {
	name, action, ok := a.readTarget(w, r, logsPkg, logsAction)
	if !ok {
		return
	}
	out := map[string]any{"server": name, "logs": nil, "action": action}
	if l, err := findings.LoadServerLogs(a.stateDir, logsPkg, name); err != nil {
		out["error"] = err.Error()
	} else if l != nil {
		out["logs"] = l
	}
	writeJSON(w, out)
}

// GET /api/bans?server= → {server, bans|null, error?, action}: fail2ban'ın son okunan durumu ("Saldırı engelleme" penceresi)
func (a *App) bansHandler(w http.ResponseWriter, r *http.Request) {
	name, action, ok := a.readTarget(w, r, logsPkg, "fail2ban_status")
	if !ok {
		return
	}
	out := map[string]any{"server": name, "bans": nil, "action": action}
	if b, err := findings.LoadBans(a.stateDir, logsPkg, name); err != nil {
		out["error"] = err.Error()
	} else if b != nil {
		out["bans"] = b
	}
	writeJSON(w, out)
}

// GET /api/firewall?server= → {server, firewall|null, error?, action}: ufw'nin son okunan kuralları ("Güvenlik duvarı" penceresi)
func (a *App) firewallHandler(w http.ResponseWriter, r *http.Request) {
	name, action, ok := a.readTarget(w, r, logsPkg, "firewall_status")
	if !ok {
		return
	}
	out := map[string]any{"server": name, "firewall": nil, "action": action}
	if f, err := findings.LoadFirewall(a.stateDir, logsPkg, name); err != nil {
		out["error"] = err.Error()
	} else if f != nil {
		out["firewall"] = f
	}
	writeJSON(w, out)
}

// GET /api/accounts?server= → {server, accounts|null, error?, action}: hesapların son okuması ("Hesaplar ve sudo" penceresi)
func (a *App) accountsHandler(w http.ResponseWriter, r *http.Request) {
	name, action, ok := a.readTarget(w, r, logsPkg, "users_status")
	if !ok {
		return
	}
	out := map[string]any{"server": name, "accounts": nil, "action": action}
	if l, err := findings.LoadAccounts(a.stateDir, logsPkg, name); err != nil {
		out["error"] = err.Error()
	} else if l != nil {
		out["accounts"] = l
	}
	writeJSON(w, out)
}
