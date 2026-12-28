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

/* Birlikte kullanılan eylemlerin tek kartı. steps: açıkta duran adımlar (flow: sırayla, ok işaretli); more: "tek tek göster" altında kapalı duranlar;
   rollback: geri alma sayacı satırı. Hiçbir grupta olmayan eylem kendi kartında kalır. */
const GROUPS = {
  "linux-hardening": [
    { id: "sertlestirme", icon: "🛡️", label: "Sertleştirme", desc: "Önce denetleyin, sonra önizleyin, en son uygulayın.", steps: ["audit", "preview", "apply"], flow: true, rollback: true, more: ["rollback_status", "rollback_disarm", "rollback_now"], moreLabel: "Geri alma adımlarını göster" },
    { id: "erisim", icon: "🔐", label: "Erişim koruması adımları", desc: "Erişim koruması kartındaki Kur düğmesi gereken adımları sırayla koşar. Buradan tek tek de çalıştırabilirsiniz.", steps: [], more: ["access2fa_status", "access2fa_prepare", "access2fa_enroll", "access2fa_knock", "access2fa_preview", "access2fa_apply", "access2fa_confirm", "access2fa_disable", "access2fa_knock_disable"], moreLabel: "Adımları tek tek göster" },
    { id: "silme", icon: "🗑️", label: "Dosya silme", desc: "Seçtiğiniz sertleştirme dosyalarını siler, gerekirse yedekten geri getirir.", steps: ["kaldir_onizle", "kaldir", "kaldir_geri_yukle"] },
    { id: "pve", icon: "🧱", label: "Proxmox güvenlik duvarı", desc: "Önce yazılacak kuralları görün, sonra uygulayın.", steps: ["pve_firewall_preview", "pve_firewall_apply"], flow: true },
  ],
};

// → { groups: [{ …grup, steps: [eylem], more: [eylem] }], rest: [eylem] }; tek eylemi kalan grup kurulmaz
export function groupActions(pkg, list) {
  const taken = new Set(), pick = ids => (ids || []).map(id => list.find(a => a.id === id)).filter(Boolean);
  const groups = (Object.hasOwn(GROUPS, pkg) ? GROUPS[pkg] : []).map(g => ({ ...g, steps: pick(g.steps), more: pick(g.more) })).filter(g => g.steps.length + g.more.length > 1);
  groups.forEach(g => [...g.steps, ...g.more].forEach(a => taken.add(a)));
  return { groups, rest: list.filter(a => !taken.has(a)) };
}
