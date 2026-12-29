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

// GET /api/server-logs?server= → {server, logs|null, error?, action: "ready"|"blocked"|"missing"}
func (a *App) serverLogsHandler(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("server")
	if !reName.MatchString(name) {
		http.Error(w, "geçersiz", http.StatusBadRequest)
		return
	}
	s, ok := a.findServerQuiet(name)
	if !ok {
		http.Error(w, "sunucu yok", http.StatusNotFound)
		return
	}
	out := map[string]any{"server": name, "logs": nil, "action": "missing"} // missing: kurulu paket sürümü bu eylemi tanımıyor
	for _, p := range a.packageInfos(s) {
		for _, x := range p.Actions {
			if p.ID == logsPkg && x.ID == logsAction {
				out["action"] = "ready"
				if !x.Applicable || !s.Valid {
					out["action"] = "blocked"
				}
			}
		}
	}
	if l, err := findings.LoadServerLogs(a.stateDir, logsPkg, name); err != nil {
		out["error"] = err.Error()
	} else if l != nil {
		out["logs"] = l
	}
	writeJSON(w, out)
}
