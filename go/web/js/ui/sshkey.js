/* KeyLab — "SSH girişi" ayar penceresinin üstündeki SSH anahtarı bölümü: şimdiki anahtar, bu anahtarla giriş denendi mi, var olan anahtara geçiş,
   yeni ed25519. Değiştirme görev terminalinde koşar: yeni anahtarla giriş çalışmadan geçilmez, eskisi silinmez (serverkey_cmd.go).
   Özel anahtarın içeriği arayüze hiç gelmez. Testler: go/webtest/sshkey.test.js */
import { $, esc, json } from "../lib/util.js";

const OTHER = ""; // "Başka dosya…" seçeneği
const keyText = k => `${k.path}${k.type ? ` · ${k.type}` : ""}`;

// hooks: { openTask(sunucu, görev, ipucu, ek) }  →  { mount(kutu, sunucu) }
export function initSshKey(hooks) {
  let box = null, srv = "", st = null, turn = 0;

  function paint() {
    const k = st.current, pick = st.keys;
    const badge = !st.exists ? '<span class="badge warn">anahtar yok</span>' : st.tested ? '<span class="badge ok">✔ giriş denendi</span>' : '<span class="badge warn">giriş denenmedi</span>';
    box.innerHTML = `<div class="set-fhead"><span class="set-name">SSH anahtarı</span><span class="grow"></span>${badge}</div>
      ${st.exists ? `<div class="set-have"><span class="chip mono">${esc(k.path)}</span>${k.type ? `<span class="badge plain">${esc(k.type)}</span>` : ""}${k.weak ? '<span class="badge danger">zayıf anahtar</span>' : ""}<button type="button" class="btn sm" data-keytest>Girişi dene</button></div>
        ${k.fp ? `<div class="small muted mono key-fp">${esc(k.fp)}</div>` : ""}${st.tested ? "" : '<div class="small set-warn">Parola girişini kapatmadan önce bu anahtarla girişi deneyin; yoksa dışarıda kalabilirsiniz.</div>'}` : ""}
      ${st.exists && st.external && st.portable ? '<div class="small set-warn">Bu anahtar USB\'de değil, bu bilgisayarda: başka bilgisayarda bu sunucuya girilemez.</div>' : ""}
      <details class="key-change"${st.exists ? "" : " open"}><summary class="small">${st.exists ? "Anahtarı değiştir" : "Anahtar seç ya da üret"}</summary><div class="key-pick">
        <select data-keysel aria-label="Var olan anahtar">${pick.map(x => `<option value="${esc(x.path)}">${esc(keyText(x))}</option>`).join("")}<option value="${OTHER}">Başka dosya…</option></select>
        <input type="text" data-keypath aria-label="Anahtar dosyasının yolu" placeholder="~/.ssh/id_ed25519" spellcheck="false" autocomplete="off"${pick.length ? " hidden" : ""}>
        <div class="app-btns"><button type="button" class="btn sm primary" data-keyuse>Dene ve bu anahtara geç</button><button type="button" class="btn sm" data-keynew>Yeni ed25519 üret ve geç</button></div>
        <div class="small muted">Sunucu anahtarı tanımıyorsa genel anahtar eklenir. Giriş çalışmazsa hiçbir şey değişmez; eski anahtar silinmez. Seçtiğiniz dosya kopyalanmaz.</div>
        <div class="small set-warn" data-keymsg role="status"></div></div></details>`;
    $("[data-keysel]", box).addEventListener("change", e => { $("[data-keypath]", box).hidden = e.target.value !== OTHER; });
  }

  async function mount(el, server) {
    box = el; srv = server;
    if (!box) return;
    const mine = ++turn;
    if (!box.innerHTML) box.innerHTML = '<div class="small muted">yükleniyor…</div>';
    try { const d = await json("/api/server-key?name=" + encodeURIComponent(server)); if (mine !== turn) return; st = d; }
    catch (e) { if (mine === turn) box.innerHTML = `<div class="small set-warn">SSH anahtarı okunamadı: ${esc(e.message)}</div>`; return; }
    paint();
  }

  document.addEventListener("click", e => {
    if (!box || !box.isConnected || !box.contains(e.target)) return;
    if (e.target.closest("[data-keytest]")) hooks.openTask(srv, "key_test", "anahtarla giriş deneniyor; sorular terminalde");
    else if (e.target.closest("[data-keynew]")) hooks.openTask(srv, "key_new", "yeni anahtar üretiliyor; passphrase'i terminalde belirleyin");
    else if (e.target.closest("[data-keyuse]")) {
      const sel = $("[data-keysel]", box).value, path = sel === OTHER ? $("[data-keypath]", box).value.trim() : sel;
      $("[data-keymsg]", box).textContent = path ? "" : "Anahtar dosyasının yolunu yazın.";
      if (path) hooks.openTask(srv, "key_use", "anahtarla giriş deneniyor; sorular terminalde", { key: path });
    }
  });
  window.addEventListener("keylab:taskexit", e => { if (box && box.isConnected && e.detail.server === srv && /^key_/.test(e.detail.action || "")) mount(box, srv); });

  return { mount };
}
