/* KeyLab — "Saldırı engelleme" ayar penceresinin üstündeki bölüm: fail2ban çalışıyor mu, şu an engelli adresler, tek adresin engelini kaldırma.
   Veri linux-hardening `fail2ban_*` eylemlerinin son okumasıdır; pencere açılınca sunucuya bağlanılmaz. Değerler sunucudan gelir: hepsi kaçışlanır.
   Testler: go/webtest/bans.test.js */
import { $, $$, esc, json, ago } from "../lib/util.js";

const PKG = "linux-hardening", READ = "fail2ban_status", UNBAN = "fail2ban_unban", TARGET = "hardening_fail2ban_unban", LEVEL = "hardening_fail2ban_level", SERVICES = "hardening_fail2ban_services";
const OWN = ["hardening_fail2ban_maxretry", "hardening_fail2ban_bantime"]; // yalnız "ozel" düzeyde kullanılan değerler
const SHOWN = 8;
const NAMES = { nginx: "nginx (web)", apache: "Apache (web)", postfix: "Postfix (posta)", dovecot: "Dovecot (posta)", tekrar: "Tekrar edenler (1 hafta, bütün portlar)" };

export const hasBanSection = (pkg, card) => pkg === PKG && card === "saldiri";
// çok seçimli değişkenin seçenek adı; bilinmeyen değer olduğu gibi yazılır
export const optionName = (name, v) => (name === SERVICES && Object.hasOwn(NAMES, v) ? NAMES[v] : v);

// saniye → "10 dk", "3 sa", "2 gün"
const span = s => (s < 5400 ? [Math.max(1, Math.round(s / 60)), "dk"] : s < 129600 ? [Math.round(s / 3600), "sa"] : [Math.round(s / 86400), "gün"]);

// hooks: { openAction(sunucu, paket, eylem) }  →  { mount(kutu, sunucu), sync() }
export function initBans(hooks) {
  let box = null, srv = "", data = null, all = false, busy = false, turn = 0;

  function left(b) {
    if (!b.end) return "<span>süresiz</span>";
    const s = b.end - Date.now() / 1000;
    if (s <= 0) return "<span>süresi doldu</span>";
    const [n, unit] = span(s);
    return `<b>${n}</b> <span>${unit}</span> <span>kaldı</span>`;
  }

  function paint() {
    const b = data.bans, ready = data.action === "ready";
    const badge = !b ? '<span class="badge plain">okunmadı</span>' : !b.installed ? '<span class="badge warn">kurulu değil</span>' : b.running ? '<span class="badge ok">✔ çalışıyor</span>' : '<span class="badge danger">çalışmıyor</span>';
    const why = data.action === "missing" ? '<div class="small set-warn">Kurulu linux-hardening sürümü engelleri okuyamıyor; Paketler sayfasından yeni sürüme geçin.</div>'
      : data.action === "blocked" ? '<div class="small set-warn">Bu sunucuda okunamaz: yapılandırma geçersiz ya da sistem desteklenmiyor.</div>' : "";
    const err = data.error ? `<div class="small set-warn"><span>Son okuma açılamadı:</span> ${esc(data.error)}</div>` : "";
    const list = b ? b.bans : [], rows = (all ? list : list.slice(0, SHOWN)).map(x => `<li><b class="mono">${esc(x.ip)}</b> <span class="badge plain">${esc(x.jail)}</span> <span class="small muted">${left(x)}</span><span class="grow"></span>${ready && b.running && !x.ip.includes("/") ? `<button type="button" class="btn sm" data-unban="${esc(x.ip)}">Engeli kaldır</button>` : ""}</li>`).join("");
    box.innerHTML = `<div class="set-fhead"><span class="set-name">Şu an engelli adresler</span>${b && b.running ? `<span class="badge plain">${list.length}</span>` : ""}<span class="grow"></span>${badge}</div>
      ${why}${err}${b && b.running ? (rows ? `<ul class="ban-list">${rows}</ul>` : '<div class="small muted">Engelli adres yok.</div>') : ""}
      ${list.length > SHOWN && !all ? '<button type="button" class="btn sm" data-banall>Hepsini göster</button>' : ""}
      ${b && b.running && b.jails.length ? `<div class="set-have"><span class="small muted">Korunan:</span>${b.jails.map(j => `<span class="chip">${esc(j.name)}</span>`).join("")}</div>` : ""}
      ${b && b.cut ? '<div class="small set-warn">Liste çok uzun: yalnız bir bölümü gösteriliyor.</div>' : ""}
      <div class="app-btns">${ready ? '<button type="button" class="btn sm" data-banread>Sunucudan oku</button>' : ""}${b ? `<span class="small muted"><span>okundu:</span> ${esc(ago(new Date(b.read * 1000).toISOString()))}</span>` : ""}</div>
      <div class="small set-warn" data-banmsg role="status"></div>`;
    sync();
  }

  // seçime bağlı görünüm: hazır düzeyde kendi değerleri kapalı durur; sunucuda olmayan servis kutusunun yanında yazar
  function sync() {
    const level = $(`#set-body [data-var="${LEVEL}"]`);
    if (level) OWN.forEach(n => { const el = $(`#set-body [data-var="${n}"]`); if (el) el.disabled = level.value !== "ozel"; });
    const known = data && data.bans ? data.bans.services : {};
    $$(`#set-body [data-multi="${SERVICES}"] [data-opt]`).forEach(el => { const note = el.parentElement.querySelector("[data-note]"); if (note) note.textContent = known[el.dataset.opt] === false ? "bu sunucuda bulunamadı" : ""; });
  }

  async function mount(el, server) {
    if (server !== srv) { all = false; data = null; }
    box = el; srv = server; busy = false;
    if (!box) return;
    const mine = ++turn;
    if (!box.innerHTML) box.innerHTML = '<div class="small muted">yükleniyor…</div>';
    try { const d = await json("/api/bans?server=" + encodeURIComponent(server)); if (mine !== turn) return; data = d; }
    catch (e) { if (mine === turn) box.innerHTML = `<div class="small set-warn"><span>Yüklenemedi:</span> ${esc(e.message)}</div>`; return; }
    paint();
  }

  const setTarget = (server, value) => json("/api/vars", { server, package: PKG, name: TARGET, value, action: value ? "set" : "unset", ack: false });

  // adres sunucu değişkeni olarak eyleme verilir; eylem bitince değişken silinir
  async function unban(ip) {
    if (busy) return;
    busy = true;
    const mine = srv;
    try { await setTarget(mine, ip); if (mine === srv) hooks.openAction(mine, PKG, UNBAN); }
    catch (e) { const m = box && $("[data-banmsg]", box); if (m) m.textContent = "✖ " + e.message; }
    finally { busy = false; }
  }

  document.addEventListener("click", e => {
    if (!box || !box.isConnected || !box.contains(e.target)) return;
    const b = e.target.closest("[data-unban]");
    if (b) unban(b.dataset.unban);
    else if (e.target.closest("[data-banread]")) hooks.openAction(srv, PKG, READ);
    else if (e.target.closest("[data-banall]")) { all = true; paint(); }
  });
  window.addEventListener("keylab:taskexit", e => {
    const d = e.detail || {};
    if (d.pkg !== PKG || !/^fail2ban_/.test(d.action || "")) return;
    if (d.action === UNBAN) setTarget(d.server, "").catch(() => { /* değer zararsız: yalnız bu eylem okur, sonraki kaldırma üstüne yazar */ });
    if (box && box.isConnected && d.server === srv) mount(box, srv);
  });

  return { mount, sync };
}
