/* KeyLab — "USB'den açıldı ama USB'deki veriler kullanılmıyor" şeridi (/api/about usbNotUsed = birimin adı). macOS, internetten inen uygulamayı
   geçici ve salt okunur bir kopyadan çalıştırınca (App Translocation) yanındaki servers/ görünmez ve veriler ~/.keylab'da kalır.
   Geçici konum bilerek atlatılmaz: o koruma, güvenilmeyen klasördeki yan dosyaların uygulamayla birlikte yüklenmesini önler. */
import { $, esc, t } from "../lib/util.js";

export function showUsbNotice(volume) {
  if (!volume || $("#usb-notice")) return;
  const el = document.createElement("div");
  el.id = "usb-notice"; el.className = "notice danger"; el.setAttribute("role", "alert");
  const paint = () => {
    el.innerHTML = `<span class="ico" aria-hidden="true">!</span><div><b>${esc(t("usbn_title", "USB'deki veriler kullanılmıyor"))}</b> (${esc(volume)}). ${esc(t("usbn_why", "macOS, internetten inen uygulamayı geçici bir yerden açtı. Sunucular ve ayarlar şu an bu bilgisayarda tutuluyor."))}<br>${esc(t("usbn_fix", "Düzeltmek için KeyLab'ı kapatın. Finder'da KeyLab.app'i masaüstüne kopyalayın, USB'dekini silin, masaüstündekini USB'ye geri sürükleyin ve oradan açın."))}</div>`;
  };
  paint();
  window.addEventListener("keylab:langchange", paint);
  $("main.main").prepend(el);
}
