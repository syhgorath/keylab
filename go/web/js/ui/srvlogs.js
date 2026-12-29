/* KeyLab — Sunucu logları sayfası: sunucunun kendi günlüğünün özeti (girişler, reddedilen denemeler, engeller, hatalar). Veri linux-hardening
   `logs` eyleminin son okumasıdır; sayfa açılınca sunucuya bağlanılmaz. Değerler sunucudan gelir: hepsi kaçışlanır.
   Testler: go/webtest/srvlogs.test.js */
import { $, $$, esc, json, ago } from "../lib/util.js";
import { appState } from "../state.js";
import { osIcon } from "../lib/icons.js";

const PKG = "linux-hardening", ACTION = "logs", STEP = 100;
const KIND = {
  giris: ["ok", "giriş"], red: ["warn", "reddedildi"], sudo: ["plain", "sudo"], sudo_red: ["warn", "sudo reddi"], hesap: ["info", "hesap"],
  engel: ["info", "fail2ban"], duvar: ["plain", "duvar"], hata: ["danger", "hata"], birim: ["danger", "çalışmıyor"],
};
const FILTERS = [["all", "Tümü", Object.keys(KIND)], ["red", "Reddedilen girişler", ["red"]], ["giris", "Girişler", ["giris"]], ["engel", "Engellenen adresler", ["engel"]], ["duvar", "Duvarın düşürdüğü", ["duvar"]],
  ["hata", "Hatalar", ["hata", "birim"]], ["sudo", "sudo", ["sudo", "sudo_red"]], ["hesap", "Hesaplar", ["hesap"]]];
const isoOf = s => new Date(s * 1000).toISOString();
const day = s => new Date(s * 1000).toLocaleString();

// Özet sekmesindeki kısa satır; özet yoksa boş
export function logsLine(l) {
  if (!l) return "";
  const c = l.counts || {}, bad = (c.hata || 0) + (c.birim || 0);
  return `<span title="${esc(day(l.read))}"><span>Loglar:</span> <b>${c.red || 0}</b> <span>reddedilen giriş</span> · <b>${bad}</b> <span>hata</span></span>`;
}

// hooks: { showView(ad), openAction(sunucu, paket, eylem) }  →  { load(ad?), go(sunucu) }
export function initServerLogs(hooks) {
  let srv = "", data = null, kind = "all", q = "", limit = STEP, turn = 0;

  function row(r) {
    const [cls, label] = KIND[r.kind], times = r.count > 1 ? ` <span class="badge plain">×${r.count}</span>` : "";
    const head = r.kind === "red" || r.kind === "duvar" ? [r.source || "?", r.subject] : r.kind === "engel" ? [r.source, r.subject] : [r.subject, r.source];
    const state = r.kind === "engel" ? (r.detail === "active" ? "hâlâ engelli olabilir" : "engel bitti") : r.kind === "sudo" && r.detail === "ansible" ? "KeyLab ya da Ansible adımı" : r.kind === "sudo_red" && r.detail === "wrong password" ? "yanlış parola" : r.detail === r.subject ? "" : r.detail;
    const first = r.count > 1 && r.first !== r.last ? `<span class="muted"> · </span><span class="muted">ilk:</span> <span class="muted">${esc(day(r.first))}</span>` : "";
    return `<div class="frow"><div class="fid" title="${esc(day(r.last))}">${esc(ago(isoOf(r.last)))}</div><div><span class="badge ${cls}">${label}</span></div>
      <div><div class="ftext"><b class="mono">${esc(head[0])}</b>${head[1] ? ` <span class="mono">${esc(head[1])}</span>` : ""}${times}</div>${state || first ? `<div class="fsub slog-sub">${state ? `<span>${esc(state)}</span>` : ""}${first}</div>` : ""}</div></div>`;
  }

  const inKinds = (rows, id) => { const ks = FILTERS.find(f => f[0] === id)[2]; return rows.filter(r => ks.includes(r.kind)); };

  function paintRows() {
    const want = q.toLowerCase(), list = inKinds(data.logs.rows, kind).filter(r => !want || `${r.subject} ${r.source} ${r.detail}`.toLowerCase().includes(want));
    if (kind === "all") list.sort((a, b) => b.last - a.last);
    $("#slog-rows").innerHTML = list.slice(0, limit).map(row).join("") || '<div class="card-body small muted">Eşleşen kayıt yok.</div>';
    $("#slog-more").hidden = list.length <= limit;
  }

  function paint() {
    const l = data.logs, box = $("#srvlogs-detail");
    const read = data.action === "ready" ? `<button class="btn sm${l ? "" : " primary"}" id="slog-read">Sunucudan oku</button>` : "";
    const why = data.action === "missing" ? '<div class="small set-warn">Kurulu linux-hardening sürümü log okuyamıyor; Paketler sayfasından yeni sürüme geçin.</div>' : data.action === "blocked" ? '<div class="small set-warn">Bu sunucuda log okunamaz: yapılandırma geçersiz ya da sistem desteklenmiyor.</div>' : "";
    const err = data.error ? `<div class="small set-warn">Son okuma açılamadı: ${esc(data.error)}</div>` : "";
    if (!l) {
      box.innerHTML = `<div class="card"><div class="card-body"><div class="empty-state"><h3>Henüz okunmadı</h3><p>Girişler, reddedilen denemeler, engellenen adresler ve servis hataları sunucudan okunur. Sunucuda hiçbir şey değişmez; sudo gerekir.</p>${why}${err}${read}</div></div></div>`;
    } else {
      const short = l.oldest && l.read - l.oldest < l.days * 86400 - 3600;
      const chips = FILTERS.map(([id, label, ks]) => { const n = ks.reduce((t, k) => t + (l.counts[k] || 0), 0); return id !== "all" && !n ? "" : `<button class="fchip" data-k="${id}" aria-pressed="${id === kind}"><span>${label}</span>${id === "all" ? "" : ` <span class="muted">${n}</span>`}</button>`; }).join("");
      box.innerHTML = `<div class="card"><div class="card-head"><h2><span>Olaylar</span> — ${esc(data.server)}</h2><div class="spacer"></div><span class="hint" title="${esc(day(l.read))}"><span>son</span> ${l.days} <span>gün</span> · <span>okundu:</span> ${esc(ago(isoOf(l.read)))}</span>${read}</div>
        <div class="card-body slog-top">${why}${err}${short ? `<div class="small muted"><span>Sunucunun günlüğü daha kısa; en eski kayıt:</span> ${esc(day(l.oldest))}</div>` : ""}${l.cut ? '<div class="small set-warn">Kayıt çok fazla: yalnız bir bölümü gösteriliyor.</div>' : ""}
          <div class="fchips" role="group" aria-label="Tür">${chips}</div><input type="search" id="slog-q" value="${esc(q)}" placeholder="ad, adres ya da ileti ara…" aria-label="Loglarda ara"></div>
        <div class="card-body tight"><div class="fgrid" id="slog-rows"></div><button class="btn sm slog-more" id="slog-more">Daha fazla göster</button></div></div>`;
      $$("#srvlogs-detail [data-k]").forEach(b => b.addEventListener("click", () => { kind = b.dataset.k; limit = STEP; $$("#srvlogs-detail [data-k]").forEach(x => x.setAttribute("aria-pressed", String(x === b))); paintRows(); }));
      $("#slog-q").addEventListener("input", e => { q = e.target.value.trim(); limit = STEP; paintRows(); });
      $("#slog-more").addEventListener("click", () => { limit += STEP; paintRows(); });
      paintRows();
    }
    $("#slog-read")?.addEventListener("click", () => hooks.openAction(srv, PKG, ACTION));
  }

  async function load(name) {
    const all = appState.home.servers, pick = $("#srvlogs-pick"), mine = ++turn;
    if (name && name !== srv) { srv = name; kind = "all"; q = ""; limit = STEP; }
    if (!all.some(s => s.name === srv)) srv = (all.find(s => s.name === appState.selected) || all[0] || {}).name || "";
    pick.innerHTML = all.map(s => `<button class="pickbtn" role="tab" aria-selected="${s.name === srv}" data-n="${esc(s.name)}">${osIcon(s.os, 26)}<span>${esc(s.name)}</span></button>`).join("");
    $$(".pickbtn", pick).forEach(b => b.addEventListener("click", () => load(b.dataset.n)));
    if (!srv) { $("#srvlogs-detail").innerHTML = '<div class="card"><div class="card-body"><div class="empty-state"><h3>Sunucu yok</h3></div></div></div>'; return; }
    try { const d = await json("/api/server-logs?server=" + encodeURIComponent(srv)); if (mine !== turn) return; data = d; }
    catch (e) { if (mine === turn) $("#srvlogs-detail").innerHTML = `<div class="notice danger"><span class="ico" aria-hidden="true">✕</span><div>Yüklenemedi: ${esc(e.message)}</div></div>`; return; }
    if (data.logs && !inKinds(data.logs.rows, kind).length) kind = "all";
    paint();
  }

  window.addEventListener("keylab:taskexit", e => { const d = e.detail || {}; if (d.pkg === PKG && d.action === ACTION && d.server === srv && appState.view === "srvlogs") load(srv); });
  return { load, go(server) { load(server); hooks.showView("srvlogs"); } };
}
