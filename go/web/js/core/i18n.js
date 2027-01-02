/* KeyLab çeviri motoru (TR/EN). pocketui'deki js/core/i18n.js'ten esinlenildi; farklar: metinler textContent ile yazılır
   (HTML enjeksiyonu olmaz) ve saklama anahtarı "keylab.lang". Eksik anahtar Türkçeye, o da yoksa t() çağrısındaki varsayılana düşer;
   böylece çeviri parça parça eklenebilir. Yeni arayüz metinleri: HTML'de data-i18n="anahtar" (metin), data-i18n-placeholder,
   data-i18n-title, data-i18n-aria; JS'te t("anahtar", "Türkçe varsayılan"). */
(function () {
  "use strict";

  const STORAGE_KEY = "keylab.lang";
  const SUPPORTED_LANGS = ["tr", "en"];
  let currentLang = "tr";

  const DICTS = {
    tr: {
      nav_general: "Genel", nav_security: "Güvenlik", nav_system: "Sistem", nav_network: "Ağ",
      nav_dash: "Pano", nav_servers: "Sunucular", nav_packages: "Paketler",
      nav_lynis: "Lynis denetimi", nav_srvlogs: "Sunucu logları", nav_logs: "KeyLab kayıtları", nav_settings: "Ayarlar",
      nav_compare: "Karşılaştır",
      nav_reports: "Raporlar",
      search_ph: "Sunucu, paket ara…",
      tree_title: "Sunucular", tree_add: "+ Ekle", tree_search: "Sunucu veya IP ara…", tree_none: "Eşleşen sunucu yok.",
      term_find_none: "Bulunamadı", term_quick_sudo: "sudo parolası sorabilir", term_sudo_go: "🔑 {s}: sudo parolasını kasadan gönder", term_sudo_hint: "Yalnız sudo komutunu siz yazdıysanız gönderin.", term_ip_copied: "IP panoya kopyalandı: ",
      ff_all: "Tümü", ff_up: "Çevrimiçi", ff_down: "Kapalı", ff_warn: "Uyarılı", ff_nokey: "Anahtarsız",
      lang_title: "Dil / Language",
      st_invalid: "yapılandırma geçersiz", st_checking: "denetleniyor", st_up: "çevrimiçi", st_knock: "🔒 kapalı — knock gerekir", st_knock_up: "🔒 ayakta — knock bekliyor",
      st_closed: "port kapalı (makine yanıt veriyor)", st_down: "bağlantı yok",
      theme_light: "Açık",
      imp_selected: "seçili", imp_loading: "Taranıyor…", imp_fail: "Hata:", imp_done: "sunucu eklendi", imp_skipped: "zaten vardı (atlandı)", imp_errors: "hata",
      term_sub: "Gömülü terminal: kayıtlı sunucuya ssh ile bağlanır. Parola ve passphrase burada, terminalde sorulur.",
      term_foot: "Küçültmek (sarı) oturumu kapatmaz; kırmızı düğme bu sunucunun tüm terminallerini, sekmedeki ✕ yalnız o oturumu sonlandırır. Terminal açma/kapama durum klasöründe terminal-audit.log dosyasına yazılır.",
      term_ct_note: "Container konsolu: ekran boşsa Enter'a basın. Çıkmak için Ctrl+a, sonra q.",
      term_max: "En fazla 4 terminal oturumu açık olabilir; birini kapatın.",
      quit_btn: "Çıkış", quit_btn_title: "Çıkış (terminalleri kapatır; USB'den çalışıyorsa USB'yi çıkarır)", quit_title: "Çıkış", quit_sub_force: "Çalışan iş var",
      quit_what: "Açık terminaller kapanır, KeyLab durur.", quit_running: "iş çalışıyor", quit_running2: "çıkarsanız yarıda kesilir.",
      quit_usb: "USB çıkarılır", quit_usb2: "bu USB'deki anahtarlar ssh-agent'tan silinir.", quit_keychain: "Keychain kayıtlarına dokunulmaz.",
      quit_ok: "Çıkış yap", quit_ok_force: "Yine de çık", quit_done_title: "KeyLab kapatıldı", quit_done_plain: "Temizlik tamam. Kapat'a basınca KeyLab durur.",
      quit_done_usb: "USB çıkarıldı", quit_done_deferred: "USB uygulama kapandıktan hemen sonra çıkarılacak",
      quit_cleaned_h: "Temizlendi", quit_remains_h: "Bu bilgisayarda kalanlar", quit_c_terms: "Açık terminaller kapatıldı",
      quit_c_agent: "Özel ssh-agent sonlandırıldı (anahtarlar bellekten silindi)", quit_c_tmp: "Geçici klasör silindi (Python ortamı, tarayıcı profili)",
      quit_r_macos: "macOS'un kendi izleri (Spotlight, son kullanılanlar, sistem günlükleri)", quit_r_keychain: "Keychain kayıtları (passphrase, knock dizisi)",
      quit_r_agent: "Kendi ssh-agent'ınıza eklenen anahtarlar", quit_done_nousb: "USB çıkarılamadı, elle çıkarın",
      srv_sshadd_guest: "Eylemlerin parola sormadan bağlanması için anahtarı bu oturumun özel ajanına yükler. Passphrase terminalde sorulur; şifreli kasaya eklediyseniz açılışta kendiliğinden yüklenir.",
      srv_vault_title: "Passphrase (şifreli kasa)", srv_vault_in: "kasada kayıtlı", srv_vault_go: "Kasaya git",
      srv_vault_desc: "Misafir (USB) modda Keychain kullanılmaz. Passphrase'i şifreli kasaya ekleyin: açılışta ana parolayı yazınca anahtar kendiliğinden ajana yüklenir. Keychain'i kendi güvendiğiniz Mac'inizde Ayarlar > Bu Mac'te Keychain ile açabilirsiniz.",
      srv_knock_guest: "Sunucu SSH portunu knock dizisiyle açıyorsa (isteğe bağlı). Misafir (USB) modda dizi Keychain'e değil şifreli kasaya kaydedilir; önce Ayarlar > Şifreli kasa'dan kasayı oluşturun.",
      srv_vault_wiz: "Misafir (USB) modda Keychain kullanılmaz: passphrase'i şifreli kasaya ekleyin (parolalı anahtar kullanıyorsanız).",
      srv_sshadd_wiz_guest: "Eylemlerin parola sormadan bağlanması için (bu oturumun özel ajanı; passphrase terminalde sorulur)",
      nav_monitor: "Kaynaklar", mon_disk: "Disk", mon_procs_h: "Şu an çalışanlar", mon_th_name: "Süreç", mon_th_kind: "Tür", mon_th_time: "Süre", mon_disk_h: "Diskte kapladığı yer",
      mon_note_h: "Yalnızca KeyLab'ın kendisi ve başlattığı süreçler sayılır (özel ssh-agent, eylem terminalleri, ssh, Python/Ansible). Pencerenin kendisi (WebKit) macOS'un ayrı süreçleridir ve burada görünmez. CPU yüzdesi tek çekirdeğe göredir. Klasör boyutları 30 sn'de bir yenilenir.",
      mon_cpu_sub: "tek çekirdeğe göre · tüm çekirdeklerin {n}%'i ({c} çekirdek)", mon_ram_sub: "bilgisayarın belleğinin {n}%'i ({total})", mon_ram_sub0: "KeyLab ve alt süreçleri",
      mon_disk_sub: "diskte kapladığı yer · birimde boş: {free} / {total}", mon_disk_sub0: "diskte kapladığı yer", mon_up: "KeyLab {d} önce açıldı · {t} terminal, {a} eylem çalışıyor · {g} goroutine", mon_procs_n: "{n} süreç",
      mon_k_self: "KeyLab (ana süreç)", mon_k_agent: "Özel ssh-agent", mon_k_ssh: "ssh", mon_k_python: "Python / Ansible", mon_k_task: "Eylem (keylab run)", mon_k_other: "Diğer",
      mon_d_servers: "Sunucular", mon_d_components: "Paketler", mon_d_state: "Durum ve günlükler", mon_d_cache: "Önbellek (Python ortamı)", mon_temp: "geçici — çıkışta silinir",
      mon_u_d: "g", mon_u_h: "sa", mon_u_m: "dk", mon_u_s: "sn",
      vault_kc: "Kasa isteğe bağlıdır: oluşturmazsanız Keychain ile devam edersiniz. Keychain'de kayıtlı olanlar silinmez; kasa kilitliyken de bu Mac'te durur.",
      
      
      vault_sudo_warn: "{s}: iki adımlı giriş işaretli değil. Kasa açıkken bu bilgisayarı ele geçiren biri sunucuda hem oturum hem root yetkisi alır. Önce iki adımlı girişi kurmanız önerilir.",
      
      
      vault_done_sudo: "sudo parolası eklendi (ilk işlemde sunucuda denenir)",
      vault_sudo_removed: "{s}: sudo parolası kasadan silindi; artık terminalde sorulur.",
      sys_btn: "Kilitle ve çık",
      sys_vault: "Kasayı kilitle",
      sys_vault_d: "Açmak için ana parola gerekir",
      sys_hide: "Ekranı gizle",
      sys_hide_d: "Yalnız ekranı örter, parola sormaz",
      sys_keys: "Klavye kısayolları",
      sys_quit: "Çıkış yap",
      sys_quit_d: "Terminalleri kapatır, KeyLab'ı durdurur",
      vault_new_d: "Kayıtlarınız bu parolayla şifrelenir. Unutursanız kasa açılamaz, kurtarma yolu yoktur.",
      vault_go: "Kasa penceresini aç",
      vault_settings: "Kasa ayarları",
      vault_close: "Kapat",
      vault_c_pp: "Passphrase",
      vault_c_knock: "Knock dizisi",
      vault_c_sudo: "Sudo parolası",
      vault_plus: "Ekle",
      vault_save: "Kaydet",
      vault_cancel: "Vazgeç",
      vault_change: "Değiştir",
      vault_sure: "Emin misiniz?",
      vault_has: "kayıtlı; değiştir ya da sil",
      vault_no_srv: "Henüz sunucu yok. Önce sunucu ekleyin.",
      vault_foot: "Hepsi isteğe bağlıdır; eklemediğiniz passphrase ve sudo parolası terminalde sorulur. Kayıtlı değerler gösterilmez, nokta sayısı gerçek uzunluk değildir.",
      vault_foot_kc: "Keychain'de kayıtlı olanlar burada görünmez.",
      vault_del: "Kasayı kaldır",
      vault_del_go: "Kasayı sil",
      vault_del_desc: "Kasa dosyası silinir ve geri getirilemez. Knock dizileri önce Keychain'e taşınır; passphrase ve sudo parolaları taşınmaz, yeniden sorulur.",
      vault_del_desc_usb: "Kasa dosyası silinir ve geri getirilemez. Kasada knock dizisi varsa silinmez: önce dizileri not edip kasadan silin.",
      vault_deleted: "Kasa silindi.",
      srv_vault_desc_kc: "Passphrase şifreli kasada; açılışta ana parolayı yazınca anahtar ajana yüklenir.",
      vault_lock_h: "KeyLab kilitli", vault_lock_sub: "Devam etmek için ana parolayı yazın. Kayıtlı parolalarınız bu parolayla şifreli kasada durur.",
      vault_pw: "Ana parola", vault_pw2: "Ana parola (tekrar)", vault_unlock: "Kilidi aç", vault_wrong: "Ana parola yanlış.", vault_err: "Kasa açılamadı.",
      vault_wait: "Çok fazla yanlış deneme; {n} sn bekleyin.", vault_opened: "Kasa açıldı: {n} anahtar ajana yüklendi.", vault_failed: "Yüklenemeyen: {names}",
      vault_relocked: "Kasa kilitlendi (boşta kalma ya da elle). Devam etmek için ana parolayı yazın.", 
      vault_card: "Şifreli kasa", vault_s_none: "kasa yok", vault_s_open: "açık", vault_s_locked: "kilitli",
      vault_card_desc: "Anahtar passphrase'i, knock dizisi ve isterseniz sudo parolası ana parolayla şifreli tek dosyada durur (AES-256-GCM). KeyLab her açılışta ve boşta kalınca ana parolayı sorar. Unutursanız kasa açılamaz (kurtarma yolu yok). İki adımlı giriş anahtarını ve kurtarma kodlarını buraya yazmayın.",
      vault_create: "Kasa oluştur", vault_mismatch: "Parolalar aynı değil.", vault_short: "Ana parola en az 8 karakter olmalı.", vault_created: "Kasa oluşturuldu ve açık. Kayıtlarınızı bu pencereden ekleyin.",
      vault_rm: "Sil", vault_srv: "Sunucu", vault_pp_ph: "Anahtar passphrase'i", 
      
      vault_removed: "{s}: passphrase kasadan silindi.", vault_lock_now: "Şimdi kilitle",
      vault_idle_n: "{n} dk işlem yapılmazsa kilitlenir", vault_idle_off: "otomatik kilit kapalı", vault_chg: "Ana parolayı değiştir", vault_old: "Mevcut ana parola",
      vault_new: "Yeni ana parola", vault_chg_go: "Parolayı değiştir", vault_changed: "Ana parola değiştirildi.",
      tm_card: "Bu Mac'te Keychain", tm_s_on: "güvenilir", tm_s_off: "misafir",
      tm_desc: "USB'den çalışırken varsayılan misafir moddur: bu bilgisayarın Keychain'i ve ssh-agent'ı kullanılmaz, iz kalmaz. Yalnızca KENDİ, güvendiğiniz Mac'inizde bunu açabilirsiniz: passphrase Keychain'de durur ve anahtarlar tek tıkla ajana girer. İşaret USB'ye değil bu bilgisayara yazılır; USB başka bir bilgisayara takılınca misafir mod geçerli kalır.",
      tm_active_keychain: "Şu an: bu Mac'in Keychain'i ve ssh-agent'ı kullanılıyor.", tm_active_guest: "Şu an: misafir mod (özel ssh-agent, Keychain kullanılmıyor).",
      tm_on: "Bu Mac'e güveniyorum: Keychain'i kullan", tm_off: "Bu Mac'e artık güvenme", tm_pending: "Değişiklik KeyLab'ı yeniden başlatınca geçerli olur.", tm_err: "Ayar kaydedilemedi.",
      quit_closing: "KeyLab kapanıyor…", quit_ready: "Kapatabilirsiniz", quit_finish: "Kapat", quit_stopped: "KeyLab durduruldu. Bu pencereyi kapatabilirsiniz.",
      quit_s_terms_run: "Açık terminaller kapatılıyor…", quit_s_terms_done: "{n} terminal oturumu kapatıldı", quit_s_terms_skip: "Açık terminal yoktu",
      quit_s_vault_run: "Şifreli kasa kilitleniyor…", quit_s_vault_done: "Kasa kilitlendi; bellekteki anahtar ve passphrase'ler sıfırlandı",
      quit_s_usb_run: "USB'deki anahtarlar ajandan siliniyor ve USB çıkarılıyor…", quit_s_usb_done: "USB çıkarıldı: {name}",
      quit_s_usb_def: "USB, uygulama kapandıktan hemen sonra çıkarılacak: {name}", quit_s_usb_err: "USB çıkarılamadı, elle çıkarın: {name}",
      quit_s_agent_run: "Özel ssh-agent durduruluyor…", quit_s_agent_done: "Özel ssh-agent durduruldu; anahtarlar bellekten silindi",
      quit_s_tmp_run: "Geçici klasör siliniyor…", quit_s_tmp_done: "Geçici klasör silindi (Python ortamı, tarayıcı profili)",
      quit_s_kc_run: "Keychain denetleniyor…", quit_s_kc_guest: "Bu bilgisayarın Keychain'i ve ssh-agent'ı hiç kullanılmadı", quit_s_kc_kept: "Keychain kayıtlarına dokunulmadı (bu Mac'te kalır)",
      vault_knock_ph: "ör. 7000,8000,9000", vault_knock_bad: "Knock dizisi 1-10 port olmalı: virgülle ayrılmış, her biri 1-65535, boşluksuz (örnek: 7000,8000,9000).",
      vault_done_pp: "passphrase eklendi ve anahtar ajana yüklendi", vault_done_knock: "knock dizisi eklendi",
      vault_knock_removed: "{s}: knock dizisi kasadan silindi; KeyLab artık vuruş göndermez.",
      kn_prev: "Dizi değişti. Yenisi sunucuda onaylanana dek eskisi de saklanır; bağlanırken önce yeni, port açılmazsa eski dizi denenir. Onaydan sonra eski dizi kendiliğinden silinir.",
      kn_forget: "Eski diziyi şimdi sil", kn_forget_sure: "Sunucu yeni diziyle açılıyor mu? Silmek için tekrar tıklayın", kn_forgot: "Eski dizi silindi",
      cp_knocking: "Knock gönderiliyor…", cp_knock_err: "Knock gönderilemedi, komutu yapıştırmayın",
      cp_knocked: "🚪 Knock vuruldu. Komut kopyalandı: şimdi terminale yapıştırın (kapı kısa süre açık kalır, varsayılan 30 sn).", cp_knocked_prompt: "🚪 Knock vuruldu. Kopyalayıp hemen terminale yapıştırın:",
      kn_drop: "KeyLab'daki diziyi sil", kn_drop_force: "Sunucuda kapalı, yine de sil", kn_dropped: "Dizi silindi; KeyLab artık vuruş göndermez",
      kn_where_setup: "Burası yalnız KeyLab'ın göndereceği diziyi saklar; sunucuda knock'u kurmaz ve kapatmaz. Sunucudaki kurulum paket ayarlarından (Erişim koruması) ya da yönetici tarafından yapılır.",
      kn_where_vault: "şifreli kasada", kn_where_kc: "bu bilgisayarın Keychain'inde", kn_guest_missing: "Bu sunucuda knock açık görünüyor ama dizi şifreli kasada yok. Diziyi burada girin (şifreli kasa açık olmalı; yoksa Ayarlar > Şifreli kasa'dan oluşturun).",
      srv_knock_guest_in: "Dizi şifreli kasada tutulur; kasa açıkken kullanılır.", srv_knock_guest_missing: "Knock açık ama dizi şifreli kasada yok; yeniden girin (kasa açık olmalı).",
      stale_cleaned: "Önceki oturum düzgün kapanmamıştı: {d} geçici klasör silindi, {a} özel ssh-agent durduruldu (anahtarlar bellekten silindi).",
      usbn_title: "USB'deki veriler kullanılmıyor", usbn_why: "macOS, internetten inen uygulamayı geçici bir yerden açtı. Sunucular ve ayarlar şu an bu bilgisayarda tutuluyor.",
      usbn_fix: "Düzeltmek için KeyLab'ı kapatın. Finder'da KeyLab.app'i masaüstüne kopyalayın, USB'dekini silin, masaüstündekini USB'ye geri sürükleyin ve oradan açın.",
      upd_card: "Güncelleme", upd_check: "Güncellemeyi denetle", upd_apply: "Güncelle ve yeniden başlat", upd_checking: "Denetleniyor…", upd_offline: "Son sürüm öğrenilemedi (internet yok mu?).", upd_err: "Denetlenemedi.",
      upd_new: "Yeni sürüm var: v{l} (kurulu: v{c})", upd_ok: "Güncelsiniz: v{c} (son sürüm v{l})", upd_notes: "v{l} sürüm notları", upd_badge_title: "Yeni sürüm var: sürüm notları ve güncelleme için tıklayın",
      upd_hint: "KeyLab kendiliğinden internete çıkmaz: yalnızca \"Güncellemeyi denetle\" dediğinizde GitHub'a bakılır. Güncelleme paketi KeyLab'ın release anahtarıyla imzalı olmalıdır; imza doğrulanamazsa hiçbir şey kurulmaz. Yalnız KeyLab.app olarak çalışıyorsanız ve uygulamanın klasörü yazılabilirse tek düğmeyle güncellenir.",
      upd_why_bundle: "KeyLab.app olarak çalışmıyorsunuz (komut satırı ikilisi). Terminalde `keylab update` kullanın.", upd_why_transloc: "macOS uygulamayı karantina nedeniyle geçici bir konumdan çalıştırıyor, bu yüzden kendini güncelleyemez: KeyLab.app'i Uygulamalar'a (ya da USB'ye) taşıyıp oradan açın.",
      upd_why_ro: "Uygulamanın bulunduğu klasöre yazılamıyor (USB yazma korumalı olabilir ya da izin yok).", upd_starting: "Güncelleme başlıyor…", upd_apply_err: "Güncelleme başarısız.", upd_restarting: "Güncellendi: v{v}. KeyLab yeniden başlatılıyor…",
      py_title: "Önce Python kurmalısınız", py_sub: "Bu paket Ansible kullanır; Python {r} gerekir", py_found: "Bulunan ama uymayan sürümler: {v}.", py_none: "Bu bilgisayarda Python bulunamadı.", py_stub: "/usr/bin/python3 yalnızca Command Line Tools kurulunca gerçek Python olur; KeyLab onu çalıştırmaz.", py_step1: "python.org/downloads adresinden macOS yükleyicisini indirip kurun", py_step1b: "ya da Homebrew varsa:", py_step2: "Kurduktan sonra aşağıdan \"Yeniden denetle\"ye basın.", py_why: "KeyLab Python'u ve Ansible'ı kendi içinde taşımaz (boyut ve lisans yükü nedeniyle) ve kendisi kurmaz. Sunucu yönetimi, terminal ve anahtarlar Python olmadan çalışır.", py_retry: "Yeniden denetle", py_still: "Hâlâ uygun Python bulunamadı.",
      upd_busy: "Başka bir güncelleme sürüyor.", upd_uptodate: "Zaten güncelsiniz.", upd_dlg_title: "Güncelle ve yeniden başlat", upd_dlg_ok: "Güncelle", upd_dlg_force: "Yine de güncelle",
      upd_dlg_body: "Paket indirilip imzası doğrulanacak, sonra KeyLab yeni sürümle yeniden açılacak. Açık terminaller kapanır ve şifreli kasa kilitlenir; sunucularınız, anahtarlarınız ve ayarlarınız korunur (eski sürüm yedeklenir).",
      upd_s_dl: "Paket indiriliyor…", upd_s_sig: "İmza doğrulanıyor…", upd_s_unzip: "Paket açılıyor…", upd_s_check: "Paket denetleniyor…", upd_s_swap: "Yeni sürüm yerleştiriliyor…",
      term_end: "Oturumu kapat", term_exited: "oturum bitti", term_state_connecting: "başlatılıyor…", term_state_open: "terminal açık", term_state_ended: "oturum bitti", term_state_failed: "bağlanamadı", term_task_done: "eylem bitti", term_task_arm: "Eylem hâlâ çalışıyor: kapatmak onu yarıda keser ve sunucuyu yarım bırakabilir. Yine de kapatmak için bir kez daha basın.", term_lib_missing: "xterm.js yüklenemedi.",
      term_input_fail: "Girdi iletilemedi: oturum kapanmış olabilir.", term_conn_lost: "Akış koptu; oturum kapanmış olabilir.",
    },
    en: {
      nav_general: "General", nav_security: "Security", nav_system: "System", nav_network: "Network",
      nav_dash: "Dashboard", nav_servers: "Servers", nav_packages: "Packages",
      nav_lynis: "Lynis audit", nav_srvlogs: "Server logs", nav_logs: "KeyLab logs", nav_settings: "Settings",
      nav_compare: "Compare",
      nav_reports: "Reports",
      search_ph: "Search servers, packages…",
      tree_title: "Servers", tree_add: "+ Add", tree_search: "Search server or IP…", tree_none: "No matching server.",
      term_find_none: "Not found", term_quick_sudo: "may ask for the sudo password", term_sudo_go: "🔑 {s}: send the sudo password from the vault", term_sudo_hint: "Send it only if you typed the sudo command yourself.", term_ip_copied: "IP copied to clipboard: ",
      ff_all: "All", ff_up: "Online", ff_down: "Offline", ff_warn: "With warnings", ff_nokey: "No key",
      lang_title: "Dil / Language",
      st_invalid: "invalid configuration", st_checking: "checking", st_up: "online", st_knock: "🔒 closed — knock required", st_knock_up: "🔒 host is up — waiting for the knock",
      st_closed: "port closed (host is responding)", st_down: "no connection",
      theme_light: "Light",
      imp_selected: "selected", imp_loading: "Scanning…", imp_fail: "Error:", imp_done: "server(s) added", imp_skipped: "already existed (skipped)", imp_errors: "error(s)",
      term_sub: "Embedded terminal: connects to the registered server over ssh. Passwords and passphrases are asked here, in the terminal.",
      term_foot: "Minimizing (yellow) does not close the session; the red button terminates all terminals of this server, the ✕ on a tab only that session. Opening/closing a terminal is logged to terminal-audit.log in the state folder.",
      term_ct_note: "Container console: if the screen is empty, press Enter. To leave, press Ctrl+a, then q.",
      term_max: "At most 4 terminal sessions can be open; close one.",
      quit_btn: "Quit", quit_btn_title: "Quit (closes terminals; ejects the USB if you run from one)", quit_title: "Quit", quit_sub_force: "A job is running",
      quit_what: "Open terminals are closed and KeyLab stops.", quit_running: "job(s) running", quit_running2: "quitting interrupts them.",
      quit_usb: "The USB is ejected", quit_usb2: "the keys on this USB are removed from ssh-agent.", quit_keychain: "Keychain entries are not touched.",
      quit_ok: "Quit", quit_ok_force: "Quit anyway", quit_done_title: "KeyLab has quit", quit_done_plain: "Cleanup done. KeyLab stops when you press Close.",
      quit_done_usb: "USB ejected", quit_done_deferred: "The USB will be ejected right after the app closes",
      quit_cleaned_h: "Cleaned up", quit_remains_h: "Left on this computer", quit_c_terms: "Open terminals closed",
      quit_c_agent: "Private ssh-agent stopped (keys wiped from memory)", quit_c_tmp: "Temporary folder deleted (Python environment, browser profile)",
      quit_r_macos: "macOS's own traces (Spotlight, recent items, system logs)", quit_r_keychain: "Keychain entries (passphrases, knock sequence)",
      quit_r_agent: "Keys added to your own ssh-agent", quit_done_nousb: "Could not eject the USB, eject it manually",
      srv_sshadd_guest: "Loads the key into this session's private agent so actions can connect without asking. The passphrase is asked in the terminal; if you added it to the encrypted vault it loads by itself at startup.",
      srv_vault_title: "Passphrase (encrypted vault)", srv_vault_in: "stored in the vault", srv_vault_go: "Go to the vault",
      srv_vault_desc: "In guest (USB) mode the Keychain is not used. Add the passphrase to the encrypted vault: after you enter the master password at startup the key loads into the agent by itself. On your own trusted Mac you can turn the Keychain on under Settings > Keychain on this Mac.",
      srv_knock_guest: "If the server opens its SSH port by knocking (optional). In guest (USB) mode the sequence is stored in the encrypted vault, not the Keychain; create the vault first under Settings > Encrypted vault.",
      srv_vault_wiz: "In guest (USB) mode the Keychain is not used: add the passphrase to the encrypted vault (if your key has a passphrase).",
      srv_sshadd_wiz_guest: "So actions can connect without asking (this session's private agent; the passphrase is asked in the terminal)",
      nav_monitor: "Resources", mon_disk: "Disk", mon_procs_h: "Running now", mon_th_name: "Process", mon_th_kind: "Kind", mon_th_time: "Uptime", mon_disk_h: "Disk space used",
      mon_note_h: "Only KeyLab itself and the processes it started are counted (private ssh-agent, action terminals, ssh, Python/Ansible). The window itself (WebKit) consists of separate macOS processes and is not shown here. CPU is relative to one core. Folder sizes refresh every 30 s.",
      mon_cpu_sub: "relative to one core · {n}% of all cores ({c} cores)", mon_ram_sub: "{n}% of this computer's memory ({total})", mon_ram_sub0: "KeyLab and its child processes",
      mon_disk_sub: "disk space used · free on the volume: {free} / {total}", mon_disk_sub0: "disk space used", mon_up: "KeyLab started {d} ago · {t} terminal(s), {a} action(s) running · {g} goroutines", mon_procs_n: "{n} processes",
      mon_k_self: "KeyLab (main process)", mon_k_agent: "Private ssh-agent", mon_k_ssh: "ssh", mon_k_python: "Python / Ansible", mon_k_task: "Action (keylab run)", mon_k_other: "Other",
      mon_d_servers: "Servers", mon_d_components: "Packages", mon_d_state: "State and logs", mon_d_cache: "Cache (Python environment)", mon_temp: "temporary — deleted on exit",
      mon_u_d: "d", mon_u_h: "h", mon_u_m: "m", mon_u_s: "s",
      vault_kc: "The vault is optional: without one you keep using the Keychain. Existing Keychain entries are not deleted; they stay on this Mac even while the vault is locked.",
      
      
      vault_sudo_warn: "{s}: two-factor sign-in is not marked. Anyone who takes over this computer while the vault is unlocked gets both a session and root on the server. Setting up two-factor sign-in first is recommended.",
      
      
      vault_done_sudo: "sudo password added (tested on the server at the first action)",
      vault_sudo_removed: "{s}: sudo password removed from the vault; it is asked in the terminal again.",
      sys_btn: "Lock and quit",
      sys_vault: "Lock the vault",
      sys_vault_d: "Opening it needs the master password",
      sys_hide: "Hide the screen",
      sys_hide_d: "Only covers the screen, no password",
      sys_keys: "Keyboard shortcuts",
      sys_quit: "Quit",
      sys_quit_d: "Closes the terminals and stops KeyLab",
      vault_new_d: "Your entries are encrypted with this password. If you forget it the vault cannot be opened; there is no recovery.",
      vault_go: "Open the vault window",
      vault_settings: "Vault settings",
      vault_close: "Close",
      vault_c_pp: "Passphrase",
      vault_c_knock: "Knock sequence",
      vault_c_sudo: "Sudo password",
      vault_plus: "Add",
      vault_save: "Save",
      vault_cancel: "Cancel",
      vault_change: "Change",
      vault_sure: "Are you sure?",
      vault_has: "stored; change or remove",
      vault_no_srv: "No servers yet. Add a server first.",
      vault_foot: "Everything is optional; a passphrase or sudo password you do not add is asked in the terminal. Stored values are not shown, and the number of dots is not the real length.",
      vault_foot_kc: "Items stored in the Keychain are not shown here.",
      vault_del: "Remove the vault",
      vault_del_go: "Delete vault",
      vault_del_desc: "The vault file is deleted and cannot be restored. Knock sequences are moved to the Keychain first; passphrases and sudo passwords are not moved and will be asked again.",
      vault_del_desc_usb: "The vault file is deleted and cannot be restored. If it holds knock sequences it is not deleted: write them down and remove them from the vault first.",
      vault_deleted: "Vault deleted.",
      srv_vault_desc_kc: "The passphrase is in the encrypted vault; the key loads into the agent once you enter the master password.",
      vault_lock_h: "KeyLab is locked", vault_lock_sub: "Enter the master password to continue. Your saved passwords are kept in a vault encrypted with it.",
      vault_pw: "Master password", vault_pw2: "Master password (again)", vault_unlock: "Unlock", vault_wrong: "Wrong master password.", vault_err: "Could not unlock the vault.",
      vault_wait: "Too many wrong attempts; wait {n} s.", vault_opened: "Vault unlocked: {n} key(s) loaded into the agent.", vault_failed: "Could not load: {names}",
      vault_relocked: "The vault was locked (idle or manual). Enter the master password to continue.", 
      vault_card: "Encrypted vault", vault_s_none: "no vault", vault_s_open: "unlocked", vault_s_locked: "locked",
      vault_card_desc: "The key passphrase, the knock sequence and, if you want, the sudo password are kept in one file encrypted with a master password (AES-256-GCM). KeyLab asks for the master password at every start and after inactivity. If you forget it the vault cannot be opened (no recovery). Do not put your two-factor setup key or recovery codes here.",
      vault_create: "Create vault", vault_mismatch: "Passwords do not match.", vault_short: "The master password must be at least 8 characters.", vault_created: "Vault created and unlocked. Add your entries in this window.",
      vault_rm: "Remove", vault_srv: "Server", vault_pp_ph: "Key passphrase", 
      
      vault_removed: "{s}: passphrase removed from the vault.", vault_lock_now: "Lock now",
      vault_idle_n: "locks after {n} min of inactivity", vault_idle_off: "auto-lock is off", vault_chg: "Change master password", vault_old: "Current master password",
      vault_new: "New master password", vault_chg_go: "Change password", vault_changed: "Master password changed.",
      tm_card: "Keychain on this Mac", tm_s_on: "trusted", tm_s_off: "guest",
      tm_desc: "When running from a USB stick, KeyLab defaults to guest mode: this computer's Keychain and ssh-agent are not used and no traces are left. Only on YOUR OWN trusted Mac can you turn this on: passphrases stay in the Keychain and keys load into the agent in one go. The marker is written to this computer, not the USB stick; if the stick is plugged into another computer, guest mode stays in effect.",
      tm_active_keychain: "Currently: this Mac's Keychain and ssh-agent are in use.", tm_active_guest: "Currently: guest mode (private ssh-agent, no Keychain).",
      tm_on: "I trust this Mac: use the Keychain", tm_off: "Stop trusting this Mac", tm_pending: "The change takes effect after restarting KeyLab.", tm_err: "Could not save the setting.",
      quit_closing: "KeyLab is closing…", quit_ready: "You can close now", quit_finish: "Close", quit_stopped: "KeyLab has stopped. You can close this window.",
      quit_s_terms_run: "Closing open terminals…", quit_s_terms_done: "{n} terminal session(s) closed", quit_s_terms_skip: "No open terminals",
      quit_s_vault_run: "Locking the encrypted vault…", quit_s_vault_done: "Vault locked; the in-memory key and passphrases were wiped",
      quit_s_usb_run: "Removing the USB keys from the agent and ejecting the USB stick…", quit_s_usb_done: "USB ejected: {name}",
      quit_s_usb_def: "The USB stick will be ejected right after the app closes: {name}", quit_s_usb_err: "Could not eject the USB stick, eject it manually: {name}",
      quit_s_agent_run: "Stopping the private ssh-agent…", quit_s_agent_done: "Private ssh-agent stopped; keys wiped from memory",
      quit_s_tmp_run: "Deleting the temporary folder…", quit_s_tmp_done: "Temporary folder deleted (Python environment, browser profile)",
      quit_s_kc_run: "Checking the Keychain…", quit_s_kc_guest: "This computer's Keychain and ssh-agent were never used", quit_s_kc_kept: "Keychain entries were left untouched (they stay on this Mac)",
      vault_knock_ph: "e.g. 7000,8000,9000", vault_knock_bad: "The knock sequence must be 1-10 ports: comma-separated, each 1-65535, no spaces (e.g. 7000,8000,9000).",
      vault_done_pp: "passphrase added and key loaded into the agent", vault_done_knock: "knock sequence added",
      vault_knock_removed: "{s}: knock sequence removed from the vault; KeyLab no longer knocks.",
      kn_prev: "The sequence changed. The old one is kept until the server confirms the new one; when connecting, the new one is tried first, then the old one if the port stays closed. After confirmation the old one is deleted automatically.",
      kn_forget: "Delete the old sequence now", kn_forget_sure: "Does the server open with the new sequence? Click again to delete", kn_forgot: "Old sequence deleted",
      cp_knocking: "Knocking…", cp_knock_err: "Could not knock, do not paste the command",
      cp_knocked: "🚪 Knocked. Command copied: paste it into the terminal now (the gate stays open briefly, 30 s by default).", cp_knocked_prompt: "🚪 Knocked. Copy this and paste it into the terminal right away:",
      kn_drop: "Delete the sequence from KeyLab", kn_drop_force: "It is off on the server, delete anyway", kn_dropped: "Sequence deleted; KeyLab no longer knocks",
      kn_where_setup: "This only stores the sequence KeyLab sends; it does not set up or turn off knocking on the server. The server side is set up in the package settings (access protection) or by the administrator.",
      kn_where_vault: "in the encrypted vault", kn_where_kc: "in this computer's Keychain", kn_guest_missing: "Knocking looks enabled on this server but the sequence is not in the encrypted vault. Enter it here (the vault must be unlocked; create it under Settings > Encrypted vault if needed).",
      srv_knock_guest_in: "The sequence is kept in the encrypted vault and used while it is unlocked.", srv_knock_guest_missing: "Knocking is on but the sequence is not in the encrypted vault; enter it again (the vault must be unlocked).",
      stale_cleaned: "The previous session was not closed properly: {d} temporary folder(s) deleted, {a} private ssh-agent(s) stopped (keys wiped from memory).",
      usbn_title: "The data on the USB is not being used", usbn_why: "macOS opened the downloaded app from a temporary location. Servers and settings are currently kept on this computer.",
      usbn_fix: "To fix this, quit KeyLab. In Finder, copy KeyLab.app to the desktop, delete the one on the USB, drag the desktop copy back to the USB and open it from there.",
      upd_card: "Update", upd_check: "Check for updates", upd_apply: "Update and restart", upd_checking: "Checking…", upd_offline: "Could not find out the latest version (no internet?).", upd_err: "Could not check.",
      upd_new: "New version available: v{l} (installed: v{c})", upd_ok: "You are up to date: v{c} (latest v{l})", upd_notes: "Release notes for v{l}", upd_badge_title: "New version available: click for release notes and the update",
      upd_hint: "KeyLab never goes online by itself: GitHub is contacted only when you press \"Check for updates\". The update package must be signed with KeyLab's release key; nothing is installed if the signature cannot be verified. One-click update works only when you run KeyLab.app and the app's folder is writable.",
      upd_why_bundle: "You are not running KeyLab.app (command-line binary). Use `keylab update` in a terminal.", upd_why_transloc: "macOS runs the app from a temporary location because of quarantine, so it cannot update itself: move KeyLab.app to Applications (or the USB stick) and open it from there.",
      upd_why_ro: "The app's folder is not writable (the USB stick may be write-protected, or no permission).", upd_starting: "Starting the update…", upd_apply_err: "The update failed.", upd_restarting: "Updated: v{v}. Restarting KeyLab…",
      py_title: "Install Python first", py_sub: "This package uses Ansible; Python {r} is required", py_found: "Versions found but not matching: {v}.", py_none: "No Python was found on this computer.", py_stub: "/usr/bin/python3 only becomes a real Python once the Command Line Tools are installed; KeyLab does not run it.", py_step1: "Download and install the macOS installer from python.org/downloads", py_step1b: "or, with Homebrew:", py_step2: "After installing, press \"Check again\" below.", py_why: "KeyLab does not bundle Python or Ansible (because of size and licensing overhead) and does not install them itself. Server management, the terminal and keys work without Python.", py_retry: "Check again", py_still: "Still no suitable Python found.",
      upd_busy: "Another update is in progress.", upd_uptodate: "You are already up to date.", upd_dlg_title: "Update and restart", upd_dlg_ok: "Update", upd_dlg_force: "Update anyway",
      upd_dlg_body: "The package is downloaded and its signature verified, then KeyLab reopens with the new version. Open terminals are closed and the encrypted vault is locked; your servers, keys and settings are kept (the old version is backed up).",
      upd_s_dl: "Downloading the package…", upd_s_sig: "Verifying the signature…", upd_s_unzip: "Unpacking the package…", upd_s_check: "Checking the package…", upd_s_swap: "Installing the new version…",
      term_end: "End session", term_exited: "session ended", term_state_connecting: "starting…", term_state_open: "terminal open", term_state_ended: "session ended", term_state_failed: "could not connect", term_task_done: "action finished", term_task_arm: "The action is still running: closing it interrupts it and may leave the server half-configured. Press once more to close anyway.", term_lib_missing: "xterm.js could not be loaded.",
      term_input_fail: "Input could not be sent: the session may have closed.", term_conn_lost: "Stream lost; the session may have closed.",
    },
  };

  const getLang = () => currentLang;

  function t(key, fallback) {
    const d = DICTS[currentLang];
    if (d && d[key] != null) return d[key];
    if (DICTS.tr[key] != null) return DICTS.tr[key];
    return fallback != null ? fallback : key;
  }

  let applyI18n = function (root) {
    const base = root || document;
    const each = (attr, fn) => base.querySelectorAll("[" + attr + "]").forEach(el => fn(el, t(el.getAttribute(attr), null)));
    each("data-i18n", (el, v) => { if (v != null) el.textContent = v; });
    each("data-i18n-title", (el, v) => { if (v != null) el.title = v; });
    each("data-i18n-placeholder", (el, v) => { if (v != null) el.placeholder = v; });
    each("data-i18n-aria", (el, v) => { if (v != null) el.setAttribute("aria-label", v); });
    const badge = document.getElementById("lang-cur");
    if (badge) badge.textContent = currentLang.toUpperCase();
  };

  function setLang(lang) {
    if (!SUPPORTED_LANGS.includes(lang)) lang = "tr";
    currentLang = lang;
    try { localStorage.setItem(STORAGE_KEY, lang); } catch (_) { /* depolama kapalı olabilir */ }
    document.documentElement.lang = lang;
    applyI18n(document);
    window.dispatchEvent(new CustomEvent("keylab:langchange", { detail: { lang } }));
  }

  function init() {
    let saved = null;
    try { saved = localStorage.getItem(STORAGE_KEY); } catch (_) { /* yoksay */ }
    currentLang = SUPPORTED_LANGS.includes(saved) ? saved : "tr";
    document.documentElement.lang = currentLang;
    applyI18n(document);
  }

  /* ---- Ekranda çizilen metin için ifade çevirisi (geçiş katmanı) ----
     Çizim kodları Türkçe metni doğrudan üretir. İngilizce seçiliyken burada, tam eşleşen metin düğümleri (ve title / placeholder /
     aria-label öznitelikleri) js/core/i18n-phrases-en.js tablosuna göre değiştirilir; Türkçeye dönünce özgün metin geri konur.
     Tam eşleşme aranır: kullanıcı verisi (sunucu adı, günlük satırı) bir ifadeyle tıpatıp aynı değilse asla değişmez.
     Eşleşmeyen metin Türkçe kalır (çeviri parça parça eklenir). Kalıcı çözüm: metinleri data-i18n / t() anahtarlarına taşımak. */
  const PHRASES = window.KeyLabPhrasesEN || { exact: {}, patterns: [] };
  const tracked = new Map(); // düğüm -> özgün değer (metin düğümü için nodeValue; öznitelik için {attr: değer})
  const ATTRS = ["title", "placeholder", "aria-label"];
  const SKIP = new Set(["SCRIPT", "STYLE", "TEXTAREA", "INPUT", "PRE", "CODE"]);
  function trPhrase(raw) {
    const k = raw.replace(/\s+/g, " ").trim();
    if (!k) return null;
    if (PHRASES.exact[k] != null) return PHRASES.exact[k];
    for (const [re, rep] of PHRASES.patterns) if (re.test(k)) return k.replace(re, rep);
    return null;
  }
  let busy = false, scheduled = false;
  function translateTree() {
    if (busy) return;
    busy = true;
    try {
      if (currentLang !== "en") {
        tracked.forEach((orig, node) => {
          if (!node.isConnected) { tracked.delete(node); return; }
          if (node.nodeType === 3) node.nodeValue = orig;
          else Object.keys(orig).forEach(a => node.setAttribute(a, orig[a]));
        });
        tracked.clear();
        return;
      }
      const w = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT, {
        acceptNode: n => (n.parentNode && SKIP.has(n.parentNode.nodeName)) ? NodeFilter.FILTER_REJECT : NodeFilter.FILTER_ACCEPT,
      });
      let n;
      while ((n = w.nextNode())) {
        if (tracked.has(n)) continue;
        const r = trPhrase(n.nodeValue);
        if (r == null) continue;
        const lead = n.nodeValue.match(/^\s*/)[0], trail = n.nodeValue.match(/\s*$/)[0];
        tracked.set(n, n.nodeValue);
        n.nodeValue = lead + r + trail;
      }
      document.body.querySelectorAll("[title],[placeholder],[aria-label]").forEach(el => {
        const orig = tracked.get(el) || {};
        let changed = false;
        ATTRS.forEach(a => {
          const v = el.getAttribute(a);
          if (v == null) return;
          const r = trPhrase(orig[a] != null ? orig[a] : v);
          if (r != null && r !== v) { orig[a] = orig[a] != null ? orig[a] : v; el.setAttribute(a, r); changed = true; }
        });
        if (changed) tracked.set(el, orig);
      });
    } finally { busy = false; }
  }
  function scheduleTranslate() {
    if (scheduled) return;
    scheduled = true;
    // setTimeout: arka plandaki sekmede requestAnimationFrame durur; kısa bir gecikme art arda çizimleri de tek turda toplar
    setTimeout(() => { scheduled = false; translateTree(); }, 20);
  }
  const origApply = applyI18n;
  applyI18n = function (root) { origApply(root); translateTree(); };

  window.KeyLabI18n = { getLang, setLang, t, applyI18n, translateTree, SUPPORTED_LANGS, DICTS };
  init();
  new MutationObserver(() => { if (!busy) scheduleTranslate(); }).observe(document.documentElement, { childList: true, subtree: true, characterData: true });
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", () => applyI18n(document));
})();
