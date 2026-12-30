/* KeyLab — Geri alma şeridi ve Sertleştirme kartındaki sayaç satırı: sunucuda geri alma sayacı çalışırken sunucu sayfasının üstünde durur, süre dolunca ya da onaylanınca kaybolur.
   Bilgi arka uçtan gelir (rollback.go: yalnız kayıtlı sonuçlar). Testler: go/webtest/hardening_kart.test.js */
import { $, $$, esc } from "../lib/util.js";
import { appState } from "../state.js";

const left = until => Math.max(0, Math.round((Date.parse(until) - Date.now()) / 1000));
const clock = s => `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;

export const rollbackOn = p => !!(p.rollback && left(p.rollback.until));

// Sertleştirme kartındaki satır: aynı sayaç; yalnız sayaç çalışırken (ya da çalışıyor olabilirken) vardır
export function rollbackLine(p) {
  if (!rollbackOn(p)) return "";
  const r = p.rollback, b = (act, text, cls) => (act ? `<button class="btn sm ${cls}" data-rb="${esc(p.id)}|${esc(act)}" title="${esc(act)}">${text}</button>` : "");
  const text = r.maybe ? "<span>sayaç çalışıyor olabilir</span>" : `<b class="mono" data-left>${clock(left(r.until))}</b> <span>içinde onaylanmazsa geri alınır</span>`;
  return `<div class="grp-rb" data-rbline data-until="${esc(r.until)}"><span aria-hidden="true">⏱️</span><b>Geri alma</b>${text}<span class="grow"></span><div class="app-btns">${r.maybe ? b(r.read, "Sunucudan oku", "primary") : b(r.confirm, "Onayla", "primary")}${b(r.now, "Şimdi geri al", "dangerbtn")}</div></div>`;
}

// hooks: { openAction(sunucu, paket, eylem) }  →  { render() } (sunucu sayfası her çizildiğinde)
export function initRollback({ openAction }) {
  let timer = 0;
  const stop = () => { clearInterval(timer); timer = 0; };
  function tick() {
    for (const el of $$("#srv-body [data-rbline]")) {
      const s = left(el.dataset.until);
      if (!s) el.remove(); else if ($("[data-left]", el)) $("[data-left]", el).textContent = clock(s);
    }
    const rows = $$("#srv-rollback [data-until]");
    for (const el of rows) {
      const s = left(el.dataset.until);
      if (!s || !el.isConnected) { el.remove(); continue; }
      const c = $("[data-left]", el);
      if (c) c.textContent = clock(s);
    }
    if (!$("#srv-rollback [data-until]")) { $("#srv-rollback")?.remove(); stop(); }
  }
  $("#srv-body").addEventListener("click", e => { const b = e.target.closest("[data-rb]"); if (b) openAction(appState.srvName, ...b.dataset.rb.split("|")); });
  function render() {
    const list = ((appState.srv && appState.srv.packages) || []).filter(p => p.rollback && left(p.rollback.until));
    stop();
    if (!list.length) { $("#srv-rollback")?.remove(); return; }
    let box = $("#srv-rollback");
    if (!box) { box = document.createElement("section"); box.id = "srv-rollback"; box.setAttribute("aria-label", "Geri alma sayacı"); $("#srv-body").before(box); }
    box.innerHTML = list.map(p => {
      const r = p.rollback, name = esc(p.name || p.id), b = (act, text, cls = "") => (act ? `<button class="btn sm ${cls}" data-rb="${esc(p.id)}|${esc(act)}" title="${esc(act)}">${text}</button>` : "");
      const text = r.maybe
        ? `<b>${name}: son uygulama yarıda kaldı.</b> Geri alma sayacı çalışıyor olabilir; çalışıyorsa sunucu kendini önceki hâline döndürür.`
        : `<b>${name}: onay bekleniyor.</b> Onaylamazsanız sunucu en geç <b class="mono" data-left></b> içinde önceki hâline döner.`;
      return `<div class="notice warn rb-strip" data-until="${esc(r.until)}"><span class="ico" aria-hidden="true">⏱</span><div class="rb-text">${text}</div>
        <div class="app-btns">${r.maybe ? b(r.read, "Sunucudan oku", "primary") : b(r.confirm, "Onayla", "primary")}${b(r.now, "Şimdi geri al", "dangerbtn")}</div></div>`;
    }).join("");
    $$("#srv-rollback [data-rb]").forEach(el => { el.onclick = () => { const [pkg, act] = el.dataset.rb.split("|"); openAction(appState.srvName, pkg, act); }; });
    tick(); timer = setInterval(tick, 1000);
  }
  return { render };
}
