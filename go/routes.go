package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"keylab/internal/cli"
)

// routes: yerel HTTP uç noktalarının tümü. Her uç guard'dan geçer (Host, oturum çerezi, CSRF, kasa kilidi).
func (a *App) routes() *http.ServeMux {
	sub, _ := fs.Sub(webFS, "web")
	mux := http.NewServeMux()
	mux.Handle("/", a.root(http.FileServer(http.FS(sub))))
	mux.HandleFunc(pluginPath, a.guardAs("mtm", a.pluginHandler))
	mux.HandleFunc("/api/home", a.guard(a.homeHandler))
	// gömülü terminal (bkz. term.go): hepsi guard'lı; POST uç noktaları CSRF başlığı ister
	mux.HandleFunc("/api/term/open", a.guard(a.termOpenHandler))
	mux.HandleFunc("/api/term/ticket", a.guard(a.termTicketHandler))
	mux.HandleFunc("/api/term/task", a.guard(a.termTaskHandler))
	mux.HandleFunc("/api/term/stream", a.guard(a.termStreamHandler))
	mux.HandleFunc("/api/term/input", a.guard(a.termInputHandler))
	mux.HandleFunc("/api/term/sudo", a.guard(a.termSudoHandler))
	mux.HandleFunc("/api/term/resize", a.guard(a.termResizeHandler))
	mux.HandleFunc("/api/term/close", a.guard(a.termCloseHandler))
	mux.HandleFunc("/api/term/list", a.guard(a.termListHandler))
	mux.HandleFunc("/api/files/list", a.guard(a.filesListHandler))
	mux.HandleFunc("/api/files/mkdir", a.guard(a.filesMkdirHandler))
	mux.HandleFunc("/api/files/copy", a.guard(a.filesCopyHandler))
	mux.HandleFunc("/api/files/job", a.guard(a.filesJobHandler))
	mux.HandleFunc("/api/trusted-mac", a.guard(a.trustedMacHandler))
	mux.HandleFunc("/api/vault", a.guard(a.vaultStatusHandler))
	mux.HandleFunc("/api/vault/", a.guard(a.vaultActionHandler))
	mux.HandleFunc("/api/monitor", a.guard(a.monitorHandler))
	mux.HandleFunc("/api/python", a.guard(a.pythonHandler))
	mux.HandleFunc("/api/update/check", a.guard(a.updateCheckHandler))
	mux.HandleFunc("/api/update/status", a.guard(a.updateStatusHandler))
	mux.HandleFunc("/api/update/apply", a.guard(a.updateApplyHandler))
	mux.HandleFunc("/api/quit", a.guard(a.quitHandler))
	mux.HandleFunc("/api/quit/status", a.guard(a.quitStatusHandler))
	mux.HandleFunc("/api/quit/finish", a.guard(a.quitFinishHandler))
	mux.HandleFunc("/api/status", a.guard(a.statusHandler))
	mux.HandleFunc("/api/server", a.guard(a.serverHandler))
	mux.HandleFunc("/api/server-logs", a.guard(a.serverLogsHandler))
	mux.HandleFunc("/api/bans", a.guard(a.bansHandler))
	mux.HandleFunc("/api/firewall", a.guard(a.firewallHandler))
	mux.HandleFunc("/api/accounts", a.guard(a.accountsHandler))
	mux.HandleFunc("/api/proxmox", a.guard(a.proxmoxHandler))
	mux.HandleFunc("/api/console/stream", a.guard(a.consoleStreamHandler))
	mux.HandleFunc("/api/console/input", a.guard(a.consoleInputHandler))
	mux.HandleFunc("/api/lynis", a.guard(a.lynisHandler))
	mux.HandleFunc("/api/packages", a.guard(a.packagesHandler))
	mux.HandleFunc("/api/run", a.guard(a.runHandler))
	// iş bir istem bekliyorsa (parola, e/h, ad onayı) kullanıcının yazdığı satırı pty'ye gönderir. İçerik ASLA günlüğe yazılmaz.
	// iş parola bekliyorsa: sistem penceresinden alınan parola pty'ye yazılır ve bellekte sıfırlanır. Sayfa parolayı HİÇ görmez.
	mux.HandleFunc("/api/server-files", a.guard(a.serverFilesHandler))
	mux.HandleFunc("/api/server-rename", a.guard(a.serverRenameHandler))
	mux.HandleFunc("/api/server-purge", a.guard(a.serverPurgeHandler))
	mux.HandleFunc("/api/server-create", a.guard(a.serverCreateHandler))
	mux.HandleFunc("/api/jobs", a.guard(a.jobsHandler))
	mux.HandleFunc("/api/ui-settings", a.guard(a.uiSettingsHandler))
	mux.HandleFunc("/api/batch", a.guard(a.batchHandler))
	mux.HandleFunc("/api/batch/options", a.guard(a.batchOptionsHandler))
	mux.HandleFunc("/api/batch/cancel", a.guard(a.batchCancelHandler))
	mux.HandleFunc("/api/backup-export", a.guard(a.backupExportHandler))
	mux.HandleFunc("/api/backup-import", a.guard(a.backupImportHandler))
	mux.HandleFunc("/api/save-file", a.guard(a.saveFileHandler))
	mux.HandleFunc("/api/ssh-config-hosts", a.guard(a.sshConfigHostsHandler))
	mux.HandleFunc("/api/ssh-config-import", a.guard(a.sshConfigImportHandler))
	mux.HandleFunc("/api/updates", a.guard(a.updatesHandler))
	mux.HandleFunc("/api/upgrade", a.guard(a.upgradeHandler))
	mux.HandleFunc("/api/vars", a.guard(a.varsHandler))
	mux.HandleFunc("/api/run/askpass", a.guard(a.runAskpassHandler))
	mux.HandleFunc("/api/run/input", a.guard(a.runInputHandler))
	mux.HandleFunc("/api/run/cancel", a.guard(a.runCancelHandler))
	mux.HandleFunc("/api/about", a.guard(a.aboutHandler))
	mux.HandleFunc("/api/evidence", a.guard(a.evidenceHandler))              // Evidence adaptörü (isteğe bağlı ayrı uygulama)
	mux.HandleFunc("/api/evidence/report", a.guard(a.evidenceReportHandler)) // bkz. evidence.go
	mux.HandleFunc("/api/profiles", a.guard(a.profilesHandler))
	mux.HandleFunc("/api/server-draft", a.guard(a.serverDraftHandler))
	mux.HandleFunc("/api/logs", a.guard(a.logsHandler))
	mux.HandleFunc("/api/log", a.guard(a.logHandler))
	mux.HandleFunc("/api/action", a.guard(a.actionHandler))
	mux.HandleFunc("/api/knock", a.guard(a.knockHandler))
	mux.HandleFunc("/api/server-edit", a.guard(a.serverEditHandler))
	mux.HandleFunc("/api/server-key", a.guard(a.serverKeyHandler))
	mux.HandleFunc("/api/server-session", a.guard(a.serverSessionHandler))
	return mux
}

// homeHandler: /api/home
func (a *App) homeHandler(w http.ResponseWriter, r *http.Request) {
	pk, serial := a.packages()
	writeJSON(w, map[string]any{"servers": a.servers(false), "packages": pk, "indexSerial": serial})
}

// statusHandler: /api/status
func (a *App) statusHandler(w http.ResponseWriter, r *http.Request) {
	detail := r.URL.Query().Get("detail") == "1" // ayrıntı: {ad: {up, conn}}; varsayılan eski biçim {ad: up}
	res := map[string]bool{}
	det := map[string]map[string]any{}
	for _, sv := range a.servers(true) {
		if sv.Checked {
			res[sv.Name] = sv.Up
			det[sv.Name] = map[string]any{"up": sv.Up, "conn": sv.Conn}
		}
	}
	if detail {
		writeJSON(w, det)
		return
	}
	writeJSON(w, res)
}

// serverHandler: /api/server
func (a *App) serverHandler(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if !reName.MatchString(name) {
		http.Error(w, "geçersiz", http.StatusBadRequest)
		return
	}
	s, ok := a.findServer(name)
	if !ok {
		http.Error(w, "sunucu yok", http.StatusNotFound)
		return
	}
	ki, _ := (&cli.Servers{Dir: a.serversDir, Keychain: a.knockSecrets()}).KnockStatus(name) // dizinin değeri yok; yalnızca "kayıtlı mı" (misafir modda şifreli kasada)
	writeJSON(w, map[string]any{"server": s, "packages": a.packageInfos(s), "knock": ki, "prep": a.prepState(s), "session": a.sessionStateOf(name), "logs": a.logSummary(name)})
}

// lynisHandler: /api/lynis
func (a *App) lynisHandler(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("server")
	if !reName.MatchString(name) {
		http.Error(w, "geçersiz", http.StatusBadRequest)
		return
	}
	report, list := a.findings(name)
	writeJSON(w, map[string]any{"server": name, "report": report, "lynis": a.lynis(name), "findings": list})
}

// packagesHandler: /api/packages
func (a *App) packagesHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"packages": a.packageOverview(), "servers": a.servers(false)})
}

// runHandler: /api/run
func (a *App) runHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method == http.MethodPost {
		var req struct {
			Server, Package, Action, Item, Confirm string
			Snapshot                               bool
			AckDestructive                         bool
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) != nil ||
			!reName.MatchString(req.Server) || !reName.MatchString(req.Package) || !reAction.MatchString(req.Action) ||
			(req.Item != "" && !reName.MatchString(req.Item)) {
			http.Error(w, "geçersiz istek", http.StatusBadRequest)
			return
		}
		j, code, err := a.startJob(req.Server, req.Package, req.Action, req.Item, req.Snapshot, req.Confirm, req.AckDestructive)
		if err != nil {
			http.Error(w, err.Error(), code)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": j.ID})
		return
	}
	id := r.URL.Query().Get("id")
	from := 0
	fmt.Sscanf(r.URL.Query().Get("from"), "%d", &from)
	a.jmu.Lock()
	defer a.jmu.Unlock()
	j, ok := a.jobs[id]
	if !ok {
		http.Error(w, "iş yok", http.StatusNotFound)
		return
	}
	if from < 0 || from > len(j.buf) {
		from = len(j.buf)
	}
	chunk := j.buf[from:]
	n := len(chunk)
	if !j.Done {
		n = validUTF8Prefix(chunk)
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"id": j.ID, "server": j.Server, "package": j.Package, "action": j.Action, "started": j.Started,
		"text": maskLine2(string(chunk[:n])), "next": from + n, "done": j.Done, "exit": j.Exit})
}

// serverFilesHandler: /api/server-files
func (a *App) serverFilesHandler(w http.ResponseWriter, r *http.Request) {
	files, state, err := a.serverFiles(r.URL.Query().Get("name"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	writeJSON(w, map[string]any{"files": files, "state": state})
}

// serverRenameHandler: /api/server-rename
func (a *App) serverRenameHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var req struct{ Old, New string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req) != nil {
		http.Error(w, "geçersiz istek", http.StatusBadRequest)
		return
	}
	if code, err := a.renameServer(strings.TrimSpace(req.Old), strings.TrimSpace(req.New)); err != nil {
		http.Error(w, err.Error(), code)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"ok":true}`))
}

// serverPurgeHandler: /api/server-purge
func (a *App) serverPurgeHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var req struct{ Name string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 512)).Decode(&req) != nil {
		http.Error(w, "geçersiz istek", http.StatusBadRequest)
		return
	}
	if code, err := a.purgeServerState(req.Name); err != nil {
		http.Error(w, err.Error(), code)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"ok":true}`))
}

// serverCreateHandler: /api/server-create
func (a *App) serverCreateHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var req struct{ Name, Host, User, Port, OS, Key string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) != nil {
		http.Error(w, "geçersiz istek", http.StatusBadRequest)
		return
	}
	if code, err := a.createServerWithKey(strings.TrimSpace(req.Name), strings.TrimSpace(req.Host), strings.TrimSpace(req.User), strings.TrimSpace(req.Port), strings.TrimSpace(req.OS), strings.TrimSpace(req.Key)); err != nil {
		http.Error(w, err.Error(), code)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"ok":true}`))
}

// updatesHandler: /api/updates
func (a *App) updatesHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	rep, err := a.checkUpdates()
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	_ = json.NewEncoder(w).Encode(rep)
}

// upgradeHandler: /api/upgrade
func (a *App) upgradeHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Package, Version string
		Ack              bool
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req) != nil || !req.Ack {
		http.Error(w, "onay gerekli", http.StatusBadRequest)
		return
	}
	j, code, err := a.startUpgrade(req.Package, req.Version)
	if err != nil {
		http.Error(w, err.Error(), code)
		return
	}
	writeJSON(w, map[string]any{"id": j.ID})
}

// varsHandler: /api/vars
func (a *App) varsHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method == http.MethodPost {
		var req struct {
			Server, Package, Name, Value, Action string
			Ack                                  bool
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) != nil ||
			!reName.MatchString(req.Server) || !reName.MatchString(req.Package) || (req.Action != "set" && req.Action != "unset") {
			http.Error(w, "geçersiz istek", http.StatusBadRequest)
			return
		}
		warn, code, err := a.saveVar(req.Server, req.Package, req.Name, req.Value, req.Action, req.Ack)
		if err != nil {
			w.WriteHeader(code)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": err.Error(), "needAck": warn != "" && !req.Ack})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "warn": warn != ""})
		return
	}
	server, pkg := r.URL.Query().Get("server"), r.URL.Query().Get("package")
	if !reName.MatchString(server) || !reName.MatchString(pkg) {
		http.Error(w, "geçersiz", http.StatusBadRequest)
		return
	}
	list, err := a.varSchemas(server, pkg)
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	if list == nil {
		list = []VarSchema{}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"server": server, "package": pkg, "vars": list})
}

// runAskpassHandler: /api/run/askpass
func (a *App) runAskpassHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var req struct{ ID, Prompt string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&req) != nil {
		http.Error(w, "geçersiz", http.StatusBadRequest)
		return
	}
	if !a.promptOS().Available() {
		http.Error(w, "sistem parola penceresi bu platformda yok", http.StatusNotImplemented)
		return
	}
	a.jmu.Lock()
	j, ok := a.jobs[req.ID]
	var in io.WriteCloser
	if ok && !j.Done {
		in = j.stdin
	}
	a.jmu.Unlock()
	if in == nil {
		http.Error(w, "çalışan iş yok", http.StatusNotFound)
		return
	}
	pw, err := a.promptOS().Secret(req.Prompt)
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	_, werr := in.Write(append(pw, '\n'))
	for i := range pw { // bellekte sıfırla
		pw[i] = 0
	}
	if werr != nil {
		http.Error(w, "gönderilemedi", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"ok":true}`))
}

// runInputHandler: /api/run/input
func (a *App) runInputHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var req struct{ ID, Text string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req) != nil || len(req.Text) > 256 || strings.ContainsAny(req.Text, "\r\n\x00") {
		http.Error(w, "geçersiz", http.StatusBadRequest)
		return
	}
	a.jmu.Lock()
	j, ok := a.jobs[req.ID]
	var in io.WriteCloser
	if ok && !j.Done {
		in = j.stdin
	}
	a.jmu.Unlock()
	if in == nil {
		http.Error(w, "çalışan iş yok", http.StatusNotFound)
		return
	}
	if _, err := in.Write([]byte(req.Text + "\n")); err != nil {
		http.Error(w, "gönderilemedi", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"ok":true}`))
}

// runCancelHandler: /api/run/cancel
func (a *App) runCancelHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var req struct{ ID string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req) != nil {
		http.Error(w, "geçersiz", http.StatusBadRequest)
		return
	}
	a.jmu.Lock()
	j, ok := a.jobs[req.ID]
	a.jmu.Unlock()
	if !ok || j.Done {
		http.Error(w, "çalışan iş yok", http.StatusNotFound)
		return
	}
	if j.Action == "upgrade" {
		http.Error(w, "paket kurulumu atomiktir; iptal edilemez", http.StatusConflict)
		return
	}
	j.cancel()
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"ok":true}`))
}

// aboutHandler: /api/about
func (a *App) aboutHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, a.aboutInfo())
}

// profilesHandler: /api/profiles
func (a *App) profilesHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, a.profiles())
}

// serverDraftHandler: /api/server-draft
func (a *App) serverDraftHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var req struct{ Name, Host, User, Port, OS string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) != nil {
		http.Error(w, "geçersiz", http.StatusBadRequest)
		return
	}
	writeJSON(w, a.draft(strings.TrimSpace(req.Name), strings.TrimSpace(req.Host), strings.TrimSpace(req.User), strings.TrimSpace(req.Port), strings.TrimSpace(req.OS)))
}

// logsHandler: /api/logs
func (a *App) logsHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, a.logs())
}

// logHandler: /api/log
func (a *App) logHandler(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	pkg, srv, file := q.Get("package"), q.Get("server"), q.Get("file")
	if !reName.MatchString(pkg) || !reName.MatchString(srv) || !reFile.MatchString(file) {
		http.Error(w, "geçersiz", http.StatusBadRequest)
		return
	}
	p := filepath.Join(a.stateDir, pkg, srv, filepath.FromSlash(file))
	info, err := os.Lstat(p)
	if err != nil || !info.Mode().IsRegular() {
		http.Error(w, "yok", http.StatusNotFound)
		return
	}
	f, err := os.Open(p)
	if err != nil {
		http.Error(w, "açılamadı", http.StatusInternalServerError)
		return
	}
	defer f.Close()
	buf := make([]byte, maxLogBytes)
	n, _ := f.Read(buf)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Log-Mtime", info.ModTime().UTC().Format(time.RFC3339Nano))
	_, _ = w.Write(buf[:n])
	if info.Size() > int64(n) {
		_, _ = w.Write([]byte("\n… (kısaltıldı: ilk 1 MB gösteriliyor)\n"))
	}
}

// actionHandler: /api/action
func (a *App) actionHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var req struct{ Name, Action string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) != nil {
		http.Error(w, "geçersiz", http.StatusBadRequest)
		return
	}
	s, ok := a.findServer(req.Name)
	if !ok || !s.Valid {
		http.Error(w, "sunucu yok", http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	switch req.Action {
	case "cmd":
		writeJSON(w, map[string]any{"cmd": a.copyCmd(s), "knock": a.copyKnocks(s)})
	default:
		http.Error(w, "bilinmeyen eylem", http.StatusBadRequest)
	}
}
