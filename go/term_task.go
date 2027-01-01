package main

// Görev terminali: paket eylemi (`keylab run …`) gömülü terminalde (xterm) bir PTY oturumu olarak çalışır. Sudo/ansible parolası ve motorun
// onay soruları DOĞRUDAN terminalde yazılır (ayrı parola kutusu ya da macOS Terminal.app gerekmez). Kapılar (önizleme, önkoşul, onay) sunucuda
// `authorizeRunItem` ile aynıdır; günlük ve sonuç kaydı yürütücünün işidir. Eylem arayüzde "ssh" oturumuyla aynı terminal penceresinin
// sekmesi olarak görünür; bitince sonuç kartı arayüzde yenilenir.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"keylab/internal/platform"
	"keylab/internal/runner"
	"keylab/internal/servers"
)

// taskEnv: eylem sürecinin ortamı: terminal ortamı (PATH, HOME, SSH_AUTH_SOCK…) + KeyLab'ın kendi ayarları (KEYLAB_*/SSHPOCKET_*: önbellek,
// known_hosts, misafir mod). Renkli çıktı terminalde istenir (TERM xterm-256color).
func taskEnv() []string {
	env := termEnv()
	for _, k := range []string{"DISPLAY", "WAYLAND_DISPLAY", "XDG_RUNTIME_DIR", "XAUTHORITY"} { // Linux'ta pano ("Parolayı kopyala")
		if v := os.Getenv(k); v != "" {
			env = append(env, k+"="+v)
		}
	}
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "KEYLAB_") || strings.HasPrefix(kv, "SSHPOCKET_") {
			env = append(env, kv)
		}
	}
	return env
}

// runningTasks: çalışmakta olan görev terminallerinin sayısı (Çıkış onayı için).
func (a *App) runningTasks() int {
	a.tmu.Lock()
	defer a.tmu.Unlock()
	n := 0
	for _, ts := range a.terms {
		ts.mu.Lock()
		if ts.Kind == "task" && !ts.done {
			n++
		}
		ts.mu.Unlock()
	}
	return n
}

// taskProgram: çalıştırılacak komut adı (üretimde kendi ikilimiz; testte sahte komutla değiştirilir). Kullanıcı değerleri yalnız ayrı argümanlardır, kabuk yok.
var taskProgram = func(exe string) string { return exe }

// openTask: eylemi görev terminali olarak başlatır. Aynı sunucuda aynı anda tek görev; toplam oturum sınırı ssh oturumlarıyla ortaktır.
func (a *App) openTask(server, pkg, action, item string, rows, cols uint16) (*TermSession, int, error) {
	return a.openTaskX(false, server, pkg, action, item, "", rows, cols)
}

// openApproved: e/h onayı arayüzde verilmiş eylem. Yalnız bildirimi buna izin veren (confirm_in_app) eylem için açılır; yürütücü de aynısını denetler.
func (a *App) openApproved(server, pkg, action string, rows, cols uint16) (*TermSession, int, error) {
	if ai, _, err := a.findActionItem(server, pkg, action, ""); err != nil {
		return nil, http.StatusConflict, err
	} else if !ai.InApp {
		return nil, http.StatusConflict, errors.New("bu eylemin onayı terminalde verilir")
	}
	return a.openTaskWith([]string{"-approved"}, false, server, pkg, action, "", "", rows, cols)
}

// openTaskX: chain=true tek tık zinciridir (önizleme → eylem → kontrol, `keylab run -chain`); kapıları authorizeChain denetler, onayları
// (yıkıcı eylemde sunucu adı) ve sudo parolasını yürütücü terminalde sorar.
// setting: zincirde düğmesine basılan ayar (kendi akışı olabilir; boş: kartın akışı).
func (a *App) openTaskX(chain bool, server, pkg, action, item, setting string, rows, cols uint16) (*TermSession, int, error) {
	return a.openTaskWith(nil, chain, server, pkg, action, item, setting, rows, cols)
}

// flags: `keylab run` seçenekleri (istekten gelmez).
func (a *App) openTaskWith(flags []string, chain bool, server, pkg, action, item, setting string, rows, cols uint16) (*TermSession, int, error) {
	if !platform.DefaultPTY().TerminalSupported() {
		return nil, http.StatusNotImplemented, fmt.Errorf("Windows'ta gömülü terminal henüz yok (WSL 2 kullanabilirsiniz)")
	}
	var itemVar string
	var code int
	var err error
	if chain {
		code, err = a.authorizeChain(server, pkg, action, item, setting)
	} else {
		itemVar, code, err = a.authorizeTerm(server, pkg, action, item)
	}
	if err != nil {
		return nil, code, err
	}
	// yeni giriş isteyen adım oturumunu kendisi açar: önceden ortak oturum istenirse kod iki kez sorulurdu
	ai, _, ferr := a.findActionItem(server, pkg, action, item)
	if ferr != nil || !ai.Fresh || chain {
		if code, err := a.requireSession(server); err != nil {
			return nil, code, err
		}
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, http.StatusInternalServerError, fmt.Errorf("ikilinin yolu bulunamadı: %w", err)
	}
	argv := jobArgv(exe, a.serversDir, a.compDir, a.stateDir, pkg, action, server, itemVar, item) // testte değiştirilebilir (bkz. jobArgv)
	if chain {
		opts := []string{argv[0], argv[1], "-chain"}
		if setting != "" {
			opts = append(opts, "-setting", setting)
		}
		argv = append(opts, argv[2:]...)
	}
	argv = slices.Insert(argv, 2, flags...)
	root := filepath.Dir(filepath.Clean(a.compDir))
	var extra []*os.File
	// diziyi yazan adım ile (knock açıksa) yeni giriş açan adım diziyi ister; koşulu kapalı akış adımı istemez
	needs := func(x ActionInfo) bool {
		return x.SecretInput != "" || x.Fresh && servers.KnockEnabled(filepath.Join(a.serversDir, server))
	}
	if ferr == nil && !chain && needs(*ai) || a.chainHasStep(chain, server, pkg, action, setting, needs) {
		pipe, err := a.knockPipe(server)
		if err != nil {
			return nil, http.StatusConflict, err
		}
		defer pipe.Close()
		extra = []*os.File{pipe} // çocukta fd 3
		argv = append([]string{argv[0], argv[1], "-knock-fd", "3"}, argv[2:]...)
	}
	rest, sudo, err := a.sudoArg(server, argv[2:], len(extra))
	if err != nil {
		return nil, http.StatusInternalServerError, err
	}
	if sudo != nil {
		defer sudo.Close()
		extra, argv = append(extra, sudo), append(argv[:2:2], rest...)
	}

	kind := "task:"
	if chain {
		kind = "chain:"
	}
	// komut adı kullanıcı girdisinden gelmez: kendi ikilimiz
	ts, code, err := a.startTask(server, pkg, action, pkg+" · "+action, kind+pkg+"."+action, taskProgram(exe), argv[1:], root, rows, cols, extra...)
	if err == nil && (ferr == nil && ai.Live || a.chainHasStep(chain, server, pkg, action, setting, func(x ActionInfo) bool { return x.Live })) {
		ts.markSecret()
	}
	return ts, code, err
}

// sudoArg: sunucunun sudo parolası kasadaysa boruya koyar ve argümanların başına tanıtıcısını ekler (before: borudan önce verilen dosya sayısı).
// Kasada yoksa dosya nil'dir ve parola eskisi gibi terminalde sorulur.
func (a *App) sudoArg(server string, args []string, before int) ([]string, *os.File, error) {
	pw := a.vaultM().sudoFor(server)
	if pw == "" {
		return args, nil, nil
	}
	f, err := runner.SecretPipe(pw, "")
	if err != nil {
		return nil, nil, errors.New("sudo parolası göreve iletilemedi")
	}
	return append([]string{"-sudo-fd", strconv.Itoa(3 + before)}, args...), f, nil
}

// knockPipe: sunucunun kayıtlı knock dizisini görev sürecine verilecek boruya koyar. Dizi komut satırına ve ortama yazılmaz; misafir modda
// kasayı yalnız bu süreç okuyabilir. Eksikse görev hiç açılmaz.
func (a *App) knockPipe(server string) (*os.File, error) {
	if !servers.NameValid(server) {
		return nil, fmt.Errorf("port knocking için sunucu adı küçük harfle başlamalı; yalnız küçük harf, rakam ve _ içermeli (%s)", server)
	}
	kc, dir, prefix := a.knockSecrets(), filepath.Join(a.serversDir, server), servers.Prefix(server)
	k, err := runner.KnockForAction(kc, dir, prefix)
	if err != nil {
		return nil, a.knockErr(err)
	}
	prev := ""
	if p, ok := servers.KnockPrev(kc, dir, prefix); ok {
		prev = servers.KnockPrevPack(p)
	}
	return runner.SecretPipe(k.Seq, prev)
}

// chainHasStep: tek tık zincirinin akışında (ayarın kendi akışı varsa onda, yoksa kartınkinde), bu koşuda koşacak ve koşula uyan bir adım var mı (zincir değilse yok).
func (a *App) chainHasStep(chain bool, server, pkg, action, setting string, match func(ActionInfo) bool) bool {
	s, ok := a.findServerQuiet(server)
	if !chain || !ok {
		return false
	}
	for _, p := range a.packageInfosFor(s, "") {
		if p.ID != pkg {
			continue
		}
		flows := [][]string{}
		for _, c := range p.SettingCards {
			flows = append(flows, c.Flow)
		}
		for _, x := range p.Settings {
			if x.ID == setting && slices.Contains(x.Flow, action) {
				flows = [][]string{x.Flow}
			}
		}
		for _, flow := range flows {
			if !slices.Contains(flow, action) {
				continue
			}
			for _, x := range p.Actions {
				if match(x) && slices.Contains(flow, x.ID) && a.flowStepOn(server, p, x) {
					return true
				}
			}
		}
	}
	return false
}

// flowStepOn: akış adımının koşulu (when_var) sağlanıyor mu. Değerler okunamıyorsa hayır: yürütücü aynı denetimi yapar ve nedenini söyler.
func (a *App) flowStepOn(server string, p PackageInfo, x ActionInfo) bool {
	if x.WhenVar == "" {
		return true
	}
	vars := filepath.Join(a.serversDir, server, p.ID+".vars")
	if !fileExists(vars) {
		vars = ""
	}
	on, err := runner.VarOn(filepath.Join(a.compDir, p.ID, p.Version, "component.json"), vars, nil, x.WhenVar)
	return err == nil && on
}

// startTask: görev terminali başlatır. Aynı sunucuda aynı anda tek görev; toplam oturum sınırı ssh oturumlarıyla ortaktır.
// program sabit bir ad ya da kendi ikilimizdir; istekten türeyen değerler yalnız args içindedir (kabuk yok).
func (a *App) startTask(server, pkg, action, title, audit, program string, args []string, dir string, rows, cols uint16, extra ...*os.File) (*TermSession, int, error) {
	a.topen.Lock()
	defer a.topen.Unlock()
	if err := a.termSlotCheck(); err != nil {
		return nil, http.StatusConflict, err
	}
	a.tmu.Lock()
	for _, ts := range a.terms {
		ts.mu.Lock()
		// açık VM ekranı sunucuda bir şey değiştirmez: ne o eylemi bekletir ne eylem onu
		busy := ts.Kind == "task" && !ts.done && ts.Server == server && ts.Action != consoleTask && action != consoleTask
		ts.mu.Unlock()
		if busy {
			a.tmu.Unlock()
			return nil, http.StatusConflict, fmt.Errorf("bu sunucuda zaten çalışan bir eylem var")
		}
	}
	a.tmu.Unlock()

	ts, err := startTermProcess(program, args, dir, taskEnv(), rows, cols, extra...)
	if err != nil {
		return nil, http.StatusInternalServerError, err
	}
	ts.Server, ts.Kind, ts.Pkg, ts.Action = server, "task", pkg, action
	ts.Title = title
	a.tmu.Lock()
	a.terms[ts.ID] = ts
	a.tmu.Unlock()
	a.auditTerm(audit, server, ts.ID)
	go ts.readLoop()
	go ts.waitLoop(a)
	return ts, 0, nil
}

// openServerTask: sunucu hazırlık görevi (anahtar üret/gönder, ajana ekle, Keychain, knock) görev terminalinde; soruları orada yanıtlanır.
func (a *App) openServerTask(task, server string, rows, cols uint16) (*TermSession, int, error) {
	if !platform.DefaultPTY().TerminalSupported() {
		return nil, http.StatusNotImplemented, fmt.Errorf("Windows'ta gömülü terminal henüz yok (WSL 2 kullanabilirsiniz)")
	}
	program, args, code, err := a.serverTaskCmd(task, server)
	if err != nil {
		return nil, code, err
	}
	return a.startTask(server, "", task, task, "server:"+task, program, args, a.engineRoot(), rows, cols)
}

// openRemove: sunucu silme görev terminalinde. Motor "sunucu adını yazın" diye sorar: arayüzde birebir yazılan ve burada yeniden denetlenen
// ad o istem belirince iletilir; sonraki sorular (Keychain kaydı) terminalde yanıtlanır.
func (a *App) openRemove(name, confirm string, ack bool, rows, cols uint16) (*TermSession, int, error) {
	if !platform.DefaultPTY().TerminalSupported() {
		return nil, http.StatusNotImplemented, fmt.Errorf("Windows'ta gömülü terminal henüz yok (WSL 2 kullanabilirsiniz)")
	}
	if code, err := a.authorizeRemove(name, confirm, ack); err != nil {
		return nil, code, err
	}
	ts, code, err := a.startTask(name, "", "remove", "remove", "server:remove", taskProgram(selfExe()), []string{"server-remove", a.serversDir, name}, a.engineRoot(), rows, cols)
	if err != nil {
		return nil, code, err
	}
	go answerWhenAsked(ts, "sunucu adını yazın", name+"\n", 20*time.Second)
	return ts, 0, nil
}

// answerWhenAsked: çıktıda istem belirince yanıtı terminale yazar (oturum biterse ya da süre dolarsa vazgeçer).
func answerWhenAsked(ts *TermSession, prompt, answer string, limit time.Duration) {
	for deadline := time.Now().Add(limit); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		ts.mu.Lock()
		has, done := bytes.Contains(ts.ring, []byte(prompt)), ts.done
		ts.mu.Unlock()
		if has {
			_, _ = ts.write([]byte(answer))
			return
		}
		if done {
			return
		}
	}
}

// POST /api/term/task {server, package, action, item?, chain?, approved?, rows?, cols?} (paket eylemi)
// ya da {server, task, confirm?, ack?, rows?, cols?} (sunucu görevi; task="remove": sunucu silme) → {id, server, kind, title, pkg, action}
func (a *App) termTaskHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Server   string `json:"server"`
		Package  string `json:"package"`
		Action   string `json:"action"`
		Item     string `json:"item"`
		Chain    bool   `json:"chain"`
		Setting  string `json:"setting"`  // yalnız zincir: düğmesine basılan ayar
		Approved bool   `json:"approved"` // e/h onayı arayüzde verildi (yalnız confirm_in_app bildiren eylem)
		Task     string `json:"task"`
		Card     string `json:"card"`    // yalnız "secret": parolası kopyalanacak ayar kartı
		Guest    string `json:"guest"`   // "vm_console": Proxmox VM numarası
		Key      string `json:"key"`     // "key_use": geçilecek anahtarın yolu; "vm_key": yeni VM'in adı
		Confirm  string `json:"confirm"` // yalnız silme: birebir yazılan sunucu adı
		Ack      bool   `json:"ack"`     // yalnız silme: özel anahtarın silineceği onayı
		Rows     uint16 `json:"rows"`
		Cols     uint16 `json:"cols"`
	}
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req)
	packaged := reName.MatchString(req.Package) && reAction.MatchString(req.Action)
	server := reAction.MatchString(req.Task) && req.Package == "" && req.Action == "" && !req.Chain
	secret := req.Task == "secret" && reName.MatchString(req.Package) && reName.MatchString(req.Card) && req.Action == "" && !req.Chain
	if err != nil || (req.Approved && (!packaged || req.Chain || req.Item != "" || req.Task != "")) || (req.Setting != "" && (!req.Chain || !reName.MatchString(req.Setting))) || !reName.MatchString(req.Server) || (req.Task == "" && !packaged) || (req.Task != "" && !server && !secret) {
		http.Error(w, "geçersiz istek", http.StatusBadRequest)
		return
	}
	if req.Rows < 4 || req.Rows > 300 {
		req.Rows = 24
	}
	if req.Cols < 10 || req.Cols > 600 {
		req.Cols = 80
	}
	var ts *TermSession
	var code int
	switch req.Task {
	case "":
		if req.Approved {
			ts, code, err = a.openApproved(req.Server, req.Package, req.Action, req.Rows, req.Cols)
			break
		}
		ts, code, err = a.openTaskX(req.Chain, req.Server, req.Package, req.Action, req.Item, req.Setting, req.Rows, req.Cols)
	case "secret":
		ts, code, err = a.openSecret(req.Server, req.Package, req.Card, req.Rows, req.Cols)
	case "session":
		ts, code, err = a.openSession(req.Server, req.Rows, req.Cols)
	case "key_test", "key_use", "key_new":
		ts, code, err = a.openKeyTask(req.Task, req.Server, req.Key, req.Rows, req.Cols)
	case "vm_key":
		ts, code, err = a.openVMKey(req.Server, req.Key, req.Rows, req.Cols)
	case consoleTask:
		ts, code, err = a.openVMConsole(req.Server, req.Guest, req.Rows, req.Cols)
	case "remove":
		ts, code, err = a.openRemove(req.Server, req.Confirm, req.Ack, req.Rows, req.Cols)
	default:
		ts, code, err = a.openServerTask(req.Task, req.Server, req.Rows, req.Cols)
	}
	if err != nil {
		http.Error(w, err.Error(), code)
		return
	}
	writeJSON(w, map[string]any{"id": ts.ID, "server": ts.Server, "kind": ts.Kind, "title": ts.Title, "pkg": ts.Pkg, "action": ts.Action,
		"started": ts.Started.Format(time.RFC3339)})
}

// openSecret: "Parolayı kopyala" görevi. Yalnız bu sunucuda paketin sır bildiren kartı için açılır; dosya yolu istekten gelmez, motor paketten okur.
func (a *App) openSecret(server, pkg, card string, rows, cols uint16) (*TermSession, int, error) {
	if !platform.DefaultPTY().TerminalSupported() {
		return nil, http.StatusNotImplemented, fmt.Errorf("Windows'ta gömülü terminal henüz yok (WSL 2 kullanabilirsiniz)")
	}
	s, ok := a.findServerQuiet(server)
	if !ok || !s.Valid {
		return nil, http.StatusConflict, fmt.Errorf("sunucu yok ya da yapılandırması geçersiz")
	}
	declared := false
	for _, p := range a.packageInfosFor(s, "") {
		if p.ID != pkg {
			continue
		}
		for _, c := range p.SettingCards {
			declared = declared || (c.ID == card && c.Secret != "")
		}
	}
	if !declared {
		return nil, http.StatusConflict, fmt.Errorf("bu kartta kopyalanacak parola yok")
	}
	if code, err := a.requireSession(server); err != nil {
		return nil, code, err
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, http.StatusInternalServerError, err
	}
	root := filepath.Dir(a.compDir)
	args, sudo, err := a.sudoArg(server, []string{"-servers", a.serversDir, "-components", a.compDir, pkg, card, server}, 0)
	if err != nil {
		return nil, http.StatusInternalServerError, err
	}
	var extra []*os.File
	if sudo != nil {
		defer sudo.Close()
		extra = []*os.File{sudo}
	}
	return a.startTask(server, pkg, "secret", pkg+" · parola", "secret:"+pkg+"."+card, taskProgram(exe), append([]string{"secret"}, args...), root, rows, cols, extra...)
}
