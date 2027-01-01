/* KeyLab — paket eylem kartlarının simgesi, okunur adı ve ipucu. Paket bildiriminde eylem adı/açıklaması yoktur; bu tablo yalnız görünümdür.
   Anahtar "paket|eylem", yoksa "eylem". Tabloda olmayan eylem kimliğiyle ve etkisinden seçilen simgeyle görünür. */
const INFO = {
  audit: ["🔍", "Denetim", "Lynis ile sunucuyu tarar, güvenlik skorunu ve bulguları getirir. Ayarları değiştirmez."],
  preview: ["👁️", "Önizleme", "Uygulansa nelerin değişeceğini gösterir. Sunucuda hiçbir şeyi değiştirmez."],
  apply: ["🚀", "Uygula", "Paketin bütün ayarlarını sunucuya yazar. Önce önizleme gerekir."],
  "linux-hardening|apply": ["🛡️", "Uygula", "Kartlardaki bütün sertleştirme ayarlarını sunucuya yazar. Önce önizleme gerekir."],
  pve_firewall_preview: ["🧱", "Proxmox duvarı: önizleme", "Proxmox güvenlik duvarına yazılacak kuralları gösterir. Hiçbir şey yazmaz."],
  pve_firewall_apply: ["🔥", "Proxmox duvarı: uygula", "Proxmox güvenlik duvarını yazar ve açar."],
  rollback_status: ["⏱️", "Geri alma durumu", "Geri alma sayacının çalışıp çalışmadığını ve kalan süreyi okur."],
  rollback_disarm: ["🔕", "Geri almayı iptal et", "Sayacı durdurur, yapılan değişiklik kalıcı olur."],
  rollback_now: ["⏪", "Şimdi geri al", "SSH, güvenlik duvarı ve giriş ayarlarını değişiklikten önceki hâline döndürür."],
  "linux-hardening|kaldir_onizle": ["🔎", "Dosya silme: önizleme", "Seçtiğiniz sertleştirme dosyalarından hangilerinin silineceğini gösterir."],
  "linux-hardening|kaldir": ["🗑️", "Dosyaları sil", "Seçtiğiniz sertleştirme dosyalarını yedekleyip siler."],
  kaldir_geri_yukle: ["♻️", "Silinenleri geri yükle", "Silinen sertleştirme dosyalarını yedekten geri yazar."],
  "linux-hardening|firewall_status": ["🧱", "Güvenlik duvarı kuralları", "Güvenlik duvarının kurallarını ve dinleyen servisleri okur. Hiçbir şeyi değiştirmez."],
  "linux-hardening|firewall_change": ["🧱", "Duvar kuralını değiştir", "Seçilen güvenlik duvarı kuralını ekler, değiştirir ya da siler."],
  "linux-hardening|users_status": ["👤", "Hesaplar", "Sunucudaki hesapları, SSH anahtarlarını ve yönetici yetkisini okur. Hiçbir şeyi değiştirmez."],
  "linux-hardening|users_change": ["👤", "Hesabı değiştir", "Seçilen hesabı ekler, kilitler, siler ya da anahtarını ve yetkisini değiştirir."],
  "proxmox|status": ["🖥️", "Proxmox'u oku", "Proxmox'taki sanal makineleri, container'ları, depoları ve ISO'ları okur. Hiçbir şeyi değiştirmez."],
  "proxmox|power": ["⏻", "Güç", "Seçilen sanal makineyi ya da container'ı başlatır, kapatır ya da yeniden başlatır."],
  "proxmox|vm_create": ["🖥️", "Yeni sanal makine", "Yeni bir Ubuntu sanal makinesi açar ve kurulumu başlatır."],
  "proxmox|vm_finish": ["🖥️", "VM kurulumunu tamamla", "Kurulumu biten sanal makineyi açar ve kurulum ISO'larını çıkarır."],
  "proxmox|delete": ["🗑️", "Sanal makineyi sil", "KeyLab'ın açtığı, kapalı sanal makineyi diskleriyle birlikte siler."],
  "linux-hardening|fail2ban_status": ["🚫", "Engelli adresler", "fail2ban'ın durumunu ve engellediği adresleri okur. Hiçbir şeyi değiştirmez."],
  "linux-hardening|fail2ban_apply": ["🚫", "Saldırı engellemeyi uygula", "Yalnız fail2ban ayarlarını sunucuya yazar."],
  "linux-hardening|fail2ban_unban": ["🚫", "Engeli kaldır", "Seçilen adresin engelini kaldırır."],
  "linux-hardening|logs": ["📜", "Sunucu logları", "Girişleri, reddedilen denemeleri ve servis hatalarını özetler. Hiçbir şeyi değiştirmez."],
  access2fa_status: ["📡", "Erişim durumu", "İki adımlı giriş ve port knocking açık mı, sunucudan okur."],
  access2fa_prepare: ["📦", "Erişim: hazırlık", "Gerekli paketleri kurar. Giriş yöntemi değişmez."],
  access2fa_enroll: ["📱", "Erişim: telefonu ekle", "Telefondaki doğrulama uygulaması için QR kodu ve kurtarma kodlarını üretir."],
  access2fa_knock: ["🚪", "Erişim: vuruş dizisi", "KeyLab'da kayıtlı vuruş dizisini sunucuya yazar. Kapıyı henüz açıp kapatmaz."],
  access2fa_preview: ["👁️", "Erişim: önizleme", "Kuruluma engel olan bir şey var mı, denetler. Hiçbir şeyi değiştirmez."],
  access2fa_apply: ["🔐", "Erişim: uygula", "İki adımlı girişi ve istenirse port knocking'i açar. Onaylanmazsa kendiliğinden geri alınır."],
  access2fa_confirm: ["✅", "Erişim: onayla", "Yeni girişin çalıştığını doğrular ve geri alma sayacını durdurur."],
  access2fa_disable: ["🔓", "İki adımlı girişi kapat", "SSH girişini yeniden yalnız anahtara döndürür."],
  access2fa_knock_disable: ["🚪", "Port knocking'i kapat", "SSH portu yeniden vuruşsuz açılır."],
  durum: ["📊", "Durum", "Sunucudaki güncel değerleri okur. Hiçbir şeyi değiştirmez."],
  geri_yukle: ["♻️", "Yedekten geri yükle", "Uygulamadan önce alınan dosya yedeğini geri yazar."],
  ntp_durum: ["🕒", "Saat durumu", "Zaman eşitlemesini ve saat farkını okur."],
  ntp_ayarla: ["⏰", "Saati ayarla", "Zaman eşitlemesini kurar ve kaynaklarını yazar."],
  kurulum_durum: ["📋", "Kurulu uygulamalar", "Kurulu uygulamaları ve portlarını okur."],
  kurulum_onizle: ["👁️", "Kurulum önizlemesi", "Seçilen uygulama kurulsa nelerin değişeceğini gösterir."],
  kur: ["📥", "Kur", "Seçilen uygulamayı kurar. Önce önizleme gerekir."],
  yukselt: ["⬆️", "Yükselt", "Seçilen uygulamayı yedek alıp yeni sürüme geçirir."],
  kaldir: ["🗑️", "Kaldır", "Seçilen uygulamayı durdurup kaldırır."],
};
const BY_CAT = { read: "📖", change: "✏️", danger: "⚠️" };

// → { icon, label, tip }; bilinmeyen eylemde label ve tip boştur
export function actionInfo(pkg, id, cat) {
  const key = [`${pkg}|${id}`, id].find(k => Object.hasOwn(INFO, k));
  const [icon, label, tip] = key ? INFO[key] : [BY_CAT[cat], "", ""];
  return { icon, label, tip };
}

/* Birlikte kullanılan eylemlerin tek kartı. steps: gruptaki bütün eylemler (ayrıntı listesi kapalı durur); deck: kartta tuş sırası olarak açıkta duranlar
   (tuşu olmayan grup tek satırdır); rollback: geri alma sayacı satırı. Hiçbir grupta olmayan eylem kendi kartında kalır. */
const GROUPS = {
  "linux-hardening": [
    { id: "sertlestirme", icon: "🛡️", label: "Sertleştirme", desc: "Önce denetleyin, sonra önizleyin, en son uygulayın.", deck: ["audit", "preview", "apply", "rollback_status"], rollback: true, steps: ["audit", "preview", "apply", "rollback_status", "rollback_disarm", "rollback_now", "logs", "fail2ban_status", "fail2ban_apply", "fail2ban_unban", "firewall_status", "firewall_change", "users_status", "users_change"] },
    { id: "erisim", icon: "🔐", label: "Erişim adımları", deck: ["access2fa_status", "access2fa_preview", "access2fa_apply", "access2fa_confirm"], desc: "Kur düğmesinin sırayla koştuğu adımlar; tek tek de çalıştırabilirsiniz.", steps: ["access2fa_status", "access2fa_prepare", "access2fa_enroll", "access2fa_knock", "access2fa_preview", "access2fa_apply", "access2fa_confirm", "access2fa_disable", "access2fa_knock_disable"] },
    { id: "silme", icon: "🗑️", label: "Dosya silme", ready: "silmeye hazır", deck: ["kaldir_onizle", "kaldir", "kaldir_geri_yukle"], desc: "Seçtiğiniz sertleştirme dosyalarını siler, gerekirse yedekten geri getirir.", steps: ["kaldir_onizle", "kaldir", "kaldir_geri_yukle"] },
    { id: "pve", icon: "🧱", label: "Proxmox güvenlik duvarı", deck: ["pve_firewall_preview", "pve_firewall_apply"], desc: "Önce yazılacak kuralları görün, sonra uygulayın.", steps: ["pve_firewall_preview", "pve_firewall_apply"] },
  ],
};

// kendi ekranından çalıştırılan eylemler: ayar kartının kimliği ya da "page" (Sunucu logları sayfası, Proxmox sekmesi)
const SCREENS = { "linux-hardening": { logs: "page", fail2ban_status: "saldiri", fail2ban_apply: "saldiri", fail2ban_unban: "saldiri", firewall_status: "duvar", firewall_change: "duvar", users_status: "hesaplar", users_change: "hesaplar" }, proxmox: { status: "page", power: "page", vm_create: "page", vm_finish: "page", delete: "page" } };
export const screenOf = (pkg, id) => (Object.hasOwn(SCREENS, pkg) && Object.hasOwn(SCREENS[pkg], id) ? SCREENS[pkg][id] : "");

// tuş simgesi (çizgi) ve kısa adı; adı olmayan tuş eylemin okunur adını kullanır
const svg = d => `<svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${d}</svg>`;
const EYE = svg('<path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7-10-7-10-7Z"/><circle cx="12" cy="12" r="3"/>'), BOLT = svg('<path d="M13 2 4 14h7l-1 8 9-12h-7l1-8z"/>');
export const DECK = {
  audit: { icon: svg('<circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/>') },
  preview: { icon: EYE },
  apply: { icon: BOLT },
  rollback_status: { icon: svg('<path d="M11 19 2 12l9-7z"/><path d="m22 19-9-7 9-7z"/>'), label: "Geri alma", none: "durumu oku" },
  access2fa_status: { icon: svg('<path d="M3 12h4l3-8 4 16 3-8h4"/>'), label: "Durum", none: "durumu oku" },
  access2fa_preview: { icon: EYE, label: "Önizleme" },
  access2fa_apply: { icon: BOLT, label: "Uygula" },
  access2fa_confirm: { icon: svg('<path d="m4 12 5 5L20 6"/>'), label: "Onayla" },
  kaldir_onizle: { icon: EYE, label: "Önizleme" },
  kaldir: { icon: svg('<path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13"/>'), label: "Sil" },
  kaldir_geri_yukle: { icon: svg('<path d="M4 4v6h6"/><path d="M4.5 10a8 8 0 1 1-.5 5"/>'), label: "Geri yükle" },
  pve_firewall_preview: { icon: EYE, label: "Önizleme" },
  pve_firewall_apply: { icon: BOLT, label: "Uygula" },
};

// → { groups: [{ …grup, steps: [eylem], deck: [eylem] }], rest: [eylem] }; tek eylemi kalan grup kurulmaz
export function groupActions(pkg, list) {
  const pick = ids => (ids || []).map(id => list.find(a => a.id === id)).filter(Boolean);
  const groups = (Object.hasOwn(GROUPS, pkg) ? GROUPS[pkg] : []).map(g => ({ ...g, steps: pick(g.steps), deck: pick(g.deck) })).filter(g => g.steps.length > 1);
  const taken = new Set(groups.flatMap(g => g.steps));
  return { groups, rest: list.filter(a => !taken.has(a)) };
}
