// sshpocket Go denemesi: ana sayfa (pano, sunucular, paketler, Lynis, günlükler) yerel web arayüzü olarak.
// Yalnızca 127.0.0.1'e bağlanır, oturum çerezi ister. Salt okunur: sunucuda komut ÇALIŞTIRMAZ
// (istisnalar: kullanıcının açtığı gömülü terminal ve onaylı paket eylemleri). Gizli değer okumaz/göstermez.
package main

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"keylab/internal/envx"
	"keylab/internal/platform"
	"keylab/internal/sshsession"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"keylab/internal/runner"
)

//go:embed web
var webFS embed.FS

func (a *App) guard(next http.HandlerFunc) http.HandlerFunc { return a.guardAs("sshpocket", next) }

// guardAs: oturum ve CSRF denetimi; requestedWith, durum değiştiren isteklerde beklenen X-Requested-With değeridir (eklentinin arayüzü kendi değerini gönderir).
func (a *App) guardAs(requestedWith string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// DNS rebinding koruması: Host başlığı bizim adresimiz olmalı
		if r.Host != a.host {
			http.Error(w, "yasak", http.StatusForbidden)
			return
		}
		c, err := r.Cookie(cookieName)
		if err != nil || !a.sessionValid(c.Value) {
			http.Error(w, "oturum yok ya da süresi doldu", http.StatusUnauthorized)
			return
		}
		// durum değiştiren istekler: özel başlık + aynı kaynak (SameSite=Strict çerezle birlikte CSRF savunması)
		if r.Method == http.MethodPost {
			if r.Header.Get("X-Requested-With") != requestedWith {
				http.Error(w, "yasak", http.StatusForbidden)
				return
			}
			if o := r.Header.Get("Origin"); o != "" && o != "http://"+a.host {
				http.Error(w, "yasak", http.StatusForbidden)
				return
			}
		}
		// kasa kilitliyse (dosya var, açık değil) kasa uçları ve çıkış dışındaki her uç 423 verir; kullanıcı eylemleri kilidin boşta sayacını sıfırlar
		if p := r.URL.Path; !strings.HasPrefix(p, "/api/vault") && !strings.HasPrefix(p, "/api/quit") {
			if a.vaultM().locked() {
				http.Error(w, "kasa kilitli", http.StatusLocked)
				return
			}
			if r.Method == http.MethodPost {
				a.vaultM().touch()
			}
		}
		next(w, r)
	}
}

// root: başlatma adresindeki ?t=<jeton> geçerliyse oturum çerezi verir ve adresi temizler; yenilemede çerez devam eder.
// contentSecurityPolicy: parola kutusu bu sayfada çıkabildiği için yalnızca kendi kaynağımızdan betik, dışarıya bağlantı yok, çerçeveye gömülemez.
// style-src 'unsafe-inline' KALIR: gömülü terminalin xterm.js'i çalışırken iki <style> ELEMENTİ ekler (nonce desteği yok). Buna karşılık
// style-src-attr 'none' satır içi `style="…"` ÖZNİTELİKLERİNİ yasaklar (CSS ile veri sızdırma/arayüz taklidi yüzeyi); arayüz stilleri sınıflardır,
// dinamik değerler CSSOM (el.style.x = …) ile verilir. Web dosyalarında `style="` kalmadığı csp_test.go'da denetlenir.
const contentSecurityPolicy = "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; style-src-attr 'none'; img-src 'self' data:; connect-src 'self'; frame-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

func (a *App) root(static http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != a.host {
			http.Error(w, "yasak", http.StatusForbidden)
			return
		}
		// tek kullanımlık açılış jetonu (?b=): tarayıcı başlatıcısı bunu kullanır; geçerliyse çerez verir ve jeton yanar
		if b := r.URL.Query().Get("b"); b != "" {
			if a.useBootToken(b) {
				http.SetCookie(w, &http.Cookie{Name: cookieName, Value: a.newSession(), Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			}
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		if t := r.URL.Query().Get("t"); t != "" {
			if subtle.ConstantTimeCompare([]byte(t), []byte(a.token)) == 1 {
				http.SetCookie(w, &http.Cookie{Name: cookieName, Value: a.newSession(), Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			}
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		// parola kutusu bu sayfada çıkabildiği için: yalnızca kendi kaynağımızdan betik, dışarıya bağlantı yok, çerçeveye gömülemez
		w.Header().Set("Content-Security-Policy", contentSecurityPolicy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		static.ServeHTTP(w, r)
	})
}

// useBootToken: açılış jetonu doğruysa VE daha önce kullanılmadıysa true (bir kez); sonraki her deneme false.
func (a *App) useBootToken(b string) bool {
	a.bootMu.Lock()
	defer a.bootMu.Unlock()
	if a.bootUsed || a.bootTok == "" || subtle.ConstantTimeCompare([]byte(b), []byte(a.bootTok)) != 1 {
		return false
	}
	a.bootUsed = true
	return true
}

func (a *App) findServer(name string) (Server, bool) {
	for _, s := range a.servers(true, name) {
		if s.Name == name {
			return s, true
		}
	}
	return Server{}, false
}

// findServerQuiet: findServer'ın ağa dokunmayan hali (erişilebilirlik ölçülmez; Up/Conn alanları güvenilmez). Yetki/kapı kararları ve
// toplu işlem için: kapalı bir sunucuyu aramak her seferinde bağlantı zaman aşımı beklememeli.
func (a *App) findServerQuiet(name string) (Server, bool) {
	for _, s := range a.servers(false, name) {
		if s.Name == name {
			return s, true
		}
	}
	return Server{}, false
}

func shQuote(s string) string { return platform.ShQuote(s) }

func (s Server) sshCmd() string {
	k := ""
	if s.HasKey {
		k = "-i " + shQuote(s.keyPath) + " "
	}
	return fmt.Sprintf("ssh %s-p %s %s@%s", k, s.Port, s.User, s.Host)
}

// copyCmd: panoya kopyalanan komut. Knock etkinse önce kendi vuruşunu gönderir (zincirleme), böylece yapıştırıldığı anda geçerli olur.
// Dizi şifreli kasadaysa ayrı süreç okuyamaz: komut yalnız ssh'tır, vuruşu arayüz uygulamadan gönderir (copyKnocks).
func (a *App) copyCmd(s Server) string {
	if !s.Knock || a.copyKnocks(s) {
		return s.sshCmd()
	}
	return fmt.Sprintf("%s servers -servers %s knock-send %s && %s", shQuote(selfExe()), shQuote(a.serversDir), shQuote(s.Name), s.sshCmd())
}

// copyKnocks: kopyalanan komutun vuruşu komutta değil, uygulamadan gönderilir.
func (a *App) copyKnocks(s Server) bool {
	return s.Knock && (platform.GuestMode() || a.vaultM().inUse())
}

func defaultStateDir() string {
	if d := envx.Get("STATE_DIR"); d != "" {
		return d
	}
	base := ""
	if x := os.Getenv("XDG_DATA_HOME"); x != "" {
		base = x
	} else {
		h, _ := os.UserHomeDir()
		base = filepath.Join(h, ".local", "share")
	}
	// yeni ad keylab; eski sshpocket klasörü varsa (ve yenisi yoksa) veri taşınmadan onda devam edilir
	return envx.PickDir(filepath.Join(base, "keylab"), filepath.Join(base, "sshpocket"))
}

// startOpts: komut satırı bayrakları.
type startOpts struct {
	servers, comps, state string
	noOpen                bool
	browserMode           string // normalize + etkin kip (auto/default/window)
}

// parseStartFlags: bayrakları okur ve doğrular; geçersizse mesaj yazıp çıkar.
func parseStartFlags() startOpts {
	o, code := parseStartArgs(os.Args[1:], os.Stderr)
	if code != -1 {
		os.Exit(code)
	}
	return o
}

// parseStartArgs: parseStartFlags'in sınanabilir çekirdeği. Dönüş kodu -1: devam; aksi hâlde süreç bu kodla çıkmalı
// (geçersiz bayrak ve kip 2, -h/-help 0). Hata ve yardım metni errOut'a yazılır.
func parseStartArgs(args []string, errOut io.Writer) (startOpts, int) {
	fs := flag.NewFlagSet(os.Args[0], flag.ContinueOnError)
	fs.SetOutput(errOut)
	servers := fs.String("servers", "", "sunucular klasörü (varsayılan: $KEYLAB_SERVERS, ikilinin yanındaki servers/ [taşınabilir], ~/.keylab/servers)")
	comps := fs.String("components", "", "components klasörü (varsayılan: sunucular klasörünün yanında)")
	state := fs.String("state", "", "durum/günlük klasörü (varsayılan: ~/.local/share/keylab; eski sshpocket klasörü varsa o)")
	noOpen := fs.Bool("no-open", false, "tarayıcıyı açma")
	browserMode := fs.String("browser", "auto", "tarayıcı: auto = gömülü pencere derlemesinde uygulamanın kendi penceresi, değilse Chrome/Edge/Brave/Chromium varsa KeyLab'a ait ayrı, eklentisiz profille uygulama penceresinde (yoksa sistem tarayıcısı); default = her zaman sistem tarayıcısı")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return startOpts{}, 0
		}
		return startOpts{}, 2
	}
	bm, okMode := normalizeBrowserMode(*browserMode)
	if !okMode {
		fmt.Fprintln(errOut, "-browser auto, default ya da window olmalı")
		return startOpts{}, 2
	}
	if bm == "window" && !windowSupported() {
		fmt.Fprintln(errOut, "bu derlemede pencere kabuğu yok (CGO ve -tags webview ile derlenmeli); -browser auto ya da default kullanın")
		return startOpts{}, 2
	}
	bm = effectiveBrowserMode(bm, windowSupported())
	return startOpts{servers: *servers, comps: *comps, state: *state, noOpen: *noOpen, browserMode: bm}, -1
}

// resolveDataDirs: sunucular, components ve durum klasörlerini belirler; ilk açılışta oluşturur ve paket kilidini hazırlar.
func resolveDataDirs(o startOpts) (sd, cd, st string) {
	cwd, _ := os.Getwd()
	exe := selfExe()
	onExternal := platform.DefaultVolumes().MountRoot(appBase(exe)) != "" // uygulama USB/harici sürücüde mi?
	dd, derr := prepareDataDirs(o.servers, o.comps, envServers(), exe, cwd, onExternal)
	if derr != nil {
		fmt.Fprintln(os.Stderr, "veri klasörü oluşturulamadı:", derr)
		os.Exit(1)
	}
	sd, cd, createDirs := dd.servers, dd.components, dd.created
	if sd == "" {
		fmt.Fprintln(os.Stderr, "sunucular klasörü bulunamadı ve ev klasörü bilinmiyor (-servers verin)")
		os.Exit(1)
	}
	if dd.note != "" {
		fmt.Fprintln(os.Stderr, "uyarı:", dd.note)
	}
	if createDirs { // ilk açılış: ~/.keylab/{servers,components} ya da (harici sürücüde) uygulamanın yanında
		fmt.Println("ilk açılış: veri klasörü oluşturuldu:", filepath.Dir(sd))
	}
	// kurulu ya da taşınabilir (servers/ ikilinin/.app'in yanında) mod: components/ klasörü ve gömülü paket kilidi ilk açılışta hazırlanır
	if needsFirstRunSetup(sd, selfExe(), createDirs) {
		_ = os.MkdirAll(cd, 0o755)
		if bootstrapLock(filepath.Dir(filepath.Clean(cd))) {
			fmt.Println("ilk açılış: paket kilidi (components.lock) oluşturuldu; paketler Paketler sayfasından kurulur")
		}
	}
	st = o.state
	if st == "" {
		st = stateDirFor(sd, selfExe())
	}
	return sd, cd, st
}

// setupPortableMode: taşınabilir düzende venv/tarayıcı profili geçici klasöre alınır (çıkışta silinir), known_hosts USB'de kalır;
// misafir kipte özel ssh-agent başlatılır. Dönüş: tarayıcı profili kökü ve çıkışta çağrılacak temizlikler (taşınabilir değilse hepsi boş).
func setupPortableMode(sd, st string) (traceProf string, traceCleanup, agentStop func()) {
	if !isPortableLayout(sd, selfExe()) {
		return "", nil, nil
	}
	var terr error
	traceProf, traceCleanup, terr = setupPortableTraces(st)
	if terr != nil {
		fmt.Fprintln(os.Stderr, "uyarı: geçici klasör oluşturulamadı; önbellek ve tarayıcı profili bu bilgisayarın varsayılan yerlerinde tutulacak:", terr)
	} else if !wantGuestMode(envx.Get("GUEST"), trustedMac()) {
		if envx.Get("GUEST") == "" { // ortam değişkeni vermeden: işaret dosyası belirledi
			fmt.Println("taşınabilir mod: bu bilgisayar güvenilir olarak işaretli; Keychain ve kendi ssh-agent'ınız kullanılıyor (Ayarlar > Bu Mac'te Keychain)")
		}
	} else { // misafir mod: özel ssh-agent, Keychain yok (KEYLAB_GUEST=0 ya da güvenilir Mac işaretiyle kapatılır)
		if sock, stop, aerr := platform.StartPrivateAgent(traceProf); aerr != nil {
			fmt.Fprintln(os.Stderr, "uyarı: özel ssh-agent başlatılamadı; misafir mod kapalı (bu bilgisayarın ssh-agent'ı ve Keychain'i kullanılacak):", aerr)
		} else {
			os.Setenv("SSH_AUTH_SOCK", sock)
			platform.SetGuestMode(true)
			sweepWebKitNow() // önceki oturumdan (Cmd+Q/çökme) kalan pencere verisi
			agentStop = stop
			fmt.Println("taşınabilir mod: özel ssh-agent (anahtarlar yalnız bu oturumda), Keychain kullanılmıyor")
		}
	}
	return traceProf, traceCleanup, agentStop
}

// newApp: dinleyiciye bağlı uygulama durumunu kurar (jetonlar, ortak SSH oturumu, çıkış temizlikleri).
func newApp(ln net.Listener, sd, cd, st string, stale staleReport, traceCleanup, agentStop func()) *App {
	tb := make([]byte, 24)
	_, _ = rand.Read(tb)
	bb := make([]byte, 24)
	_, _ = rand.Read(bb)
	app := &App{serversDir: sd, compDir: cd, stateDir: st, token: hex.EncodeToString(tb), bootTok: hex.EncodeToString(bb), host: ln.Addr().String(), up: map[string]bool{}, conn: map[string]string{}, jobs: map[string]*Job{}}
	app.stale = stale
	app.ownAgent = agentStop != nil
	app.loadUISettings()
	sessionStop, serr := sshsession.Init()
	if serr != nil {
		fmt.Fprintln(os.Stderr, "Uyarı: ortak SSH oturumu kapalı (geçici klasör kurulamadı):", serr)
	}
	app.addCleanup("sessions", func() { // kasa kilitlenir (yüklediği anahtarlar ajandan çıkar), açık ortak bağlantılar kapanır
		app.vaultM().lock()
		if sessionStop != nil {
			sessionStop()
		}
	})
	app.addCleanup("agent", agentStop) // önce özel ajanı kapat, sonra geçici klasörü sil
	app.addCleanup("tmp", traceCleanup)
	return app
}

// handleSignals: Ctrl-C / kapatma: terminalleri bitir, geçici klasörü sil, çık.
func handleSignals(app *App) {
	sigc := make(chan os.Signal, 1)
	signal.Notify(sigc, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		<-sigc
		app.stopPlugin()
		app.killAllTerms()
		app.runCleanups()
		sweepWebKitNow()
		os.Exit(130)
	}()
}

// serveWindow: uygulamanın kendi penceresi (gömülü webview): pencere kapanınca süreç biter; terminaller ve geçici klasör/özel ajan temizlenir.
func serveWindow(app *App, ln net.Listener, mux *http.ServeMux) {
	go app.reapTerms()
	go app.vaultIdleLoop(nil) // boşta kasa kilidi
	wsrv := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		if err := wsrv.Serve(ln); err != nil && err != http.ErrServerClosed {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}()
	runWindow(fmt.Sprintf("http://%s/?b=%s", app.host, app.bootTok), "KeyLab") // ana iş parçacığında bloklar; pencere kapanınca döner
	app.stopPlugin()
	app.killAllTerms()
	app.runCleanups()
	sweepWebKitNow() // pencere kapandı: WebKit'in yazdığı veri artık silinebilir
	os.Exit(0)
}

// openBrowser: KeyLab'a ait ayrı profille uygulama penceresi (yoksa sistem tarayıcısı) açar.
func openBrowser(app *App, o startOpts, st, traceProf string) {
	// komut satırına GERÇEK jeton değil, tek kullanımlık açılış jetonu yazılır (ps ile görünür); yazdırılan adres elle açmak içindir
	bootURL := fmt.Sprintf("http://%s/?b=%s", app.host, app.bootTok)
	profBase := st // ayrı profil USB'ye konmaz (FAT/exFAT'ta SingletonLock sembolik bağı oluşmaz): taşınabilirde geçici klasör, değilse varsayılan durum klasörü
	if traceProf != "" {
		profBase = traceProf
	} else if o.state == "" {
		profBase = defaultStateDir()
	}
	if launchBrowser(bootURL, profBase, o.browserMode) {
		fmt.Println("tarayıcı: KeyLab'a ait ayrı profil, eklentiler kapalı (uygulama penceresi); profil:", filepath.Join(profBase, "browser-profile"))
	} else if o.browserMode == "auto" {
		fmt.Println("not: Chrome/Edge/Brave/Chromium bulunamadı; sistem tarayıcısı açıldı (eklentileriniz etkin olabilir). Ayrı profil için bunlardan birini kurun.")
	}
}

func main() {
	// Dock/Finder'dan açılınca PATH çıplaktır (Homebrew yok): bilinen araç klasörlerini ekle; alt süreçler (terminal, eylemler, Ansible) devralır
	platform.EnsureToolPath()
	// ssh-add bizi SSH_ASKPASS olarak çağırdıysa: Keychain parolasını yaz ve çık (bkz. runner.AskpassMain)
	if handled, code := runner.AskpassMain(os.Stdout); handled {
		os.Exit(code)
	}
	if code, ok := subcommand(os.Args[1:]); ok {
		os.Exit(code)
	}
	opts := parseStartFlags()
	sd, cd, st := resolveDataDirs(opts)
	// eski (düzgün kapanmamış: Cmd+Q, çökme…) oturumların artıkları: yetim özel ssh-agent'lar ve geçici klasörler (bkz. stale.go)
	stale := cleanStaleSessions(staleEnv{root: os.TempDir(), self: os.Getpid(), procs: platform.ProcessCommands, kill: platform.Terminate, owned: ownedByUs})
	if stale.Dirs+stale.Agents > 0 {
		fmt.Printf("önceki oturum düzgün kapanmamıştı: %d geçici klasör silindi, %d özel ssh-agent durduruldu\n", stale.Dirs, stale.Agents)
	}
	traceProf, traceCleanup, agentStop := setupPortableMode(sd, st)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	app := newApp(ln, sd, cd, st, stale, traceCleanup, agentStop)
	handleSignals(app)
	mux := app.routes()
	fmt.Println("KeyLab (Go deneme):", fmt.Sprintf("http://%s/?t=%s", app.host, app.token))
	fmt.Println("sunucular:", sd, "| components:", cd, "| durum:", st, "| durdurmak için Ctrl-C")
	if opts.browserMode == "window" && !opts.noOpen {
		serveWindow(app, ln, mux)
	}
	if !opts.noOpen && platform.DefaultBrowser().Supported() {
		openBrowser(app, opts, st, traceProf)
	}
	go app.reapTerms()        // boşta/bitmiş terminal oturumlarını temizler
	go app.vaultIdleLoop(nil) // boşta kasa kilidi
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	if err := srv.Serve(ln); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}
