/* KeyLab — sunucu sayfasının Dosyalar sekmesi: solda bu bilgisayar, sağda sunucu; seçilen dosya ve klasörler SFTP ile aktarılır.
   Silme ve yeniden adlandırma yoktur; var olan dosyanın üzerine yalnız sorulunca yazılır (kurallar: go/files_xfer.go).
   Dosya adları <code> içindedir: çeviri katmanı kullanıcı verisine dokunmaz. Testler: go/webtest/files.test.js */
import { $, $$, esc, json, toast } from "../lib/util.js";

export const FILES_TAB = "dosyalar";
const SIDES = { local: "Bu bilgisayar", remote: "Sunucu" };
const ICON = {
  dir: '<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>',
  file: '<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z"/><path d="M14 3v5h5"/>',
};
const icon = k => `<svg class="fx-ico ${k}" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round" aria-hidden="true">${ICON[k]}</svg>`;

export function sizeText(n) {
  if (n < 1024) return n + " B";
  let i = -1; do { n /= 1024; i++; } while (n >= 1024 && i < 3);
  return (n < 10 ? n.toFixed(1) : Math.round(n)) + " " + ["KB", "MB", "GB", "TB"][i];
}
const active = j => !!j && (j.state === "scan" || j.state === "copy");

export function initFiles() {
  const states = new Map(); // sunucu → gezilen klasörler, seçim, aktarım
  const side0 = () => ({ path: "", list: null, sel: new Set(), err: null, busy: false, turn: 0, making: false });
  const stateOf = name => { if (!states.has(name)) states.set(name, { name, hidden: false, local: side0(), remote: side0(), job: null, req: null, polling: false, fail: "" }); return states.get(name); };
  const root = st => { const el = $("#fx"); return el && el.dataset.srv === st.name ? el : null; };

  /* ---------------- klasör panelleri ---------------- */
  async function list(st, side, path) {
    const p = st[side], mine = ++p.turn;
    p.busy = true; p.err = null; paintSide(st, side);
    try {
      const d = await json("/api/files/list", { side, server: st.name, path });
      if (mine !== p.turn) return;
      if (d.path !== p.path) { p.sel.clear(); p.making = false; }
      p.path = d.path; p.list = d;
      const names = new Set(d.entries.map(e => e.name)); p.sel.forEach(n => names.has(n) || p.sel.delete(n));
    } catch (e) { if (mine !== p.turn) return; p.err = e; }
    p.busy = false; paintSide(st, side);
  }

  const shown = (st, side) => (st[side].list ? st[side].list.entries.filter(e => st.hidden || !e.name.startsWith(".")) : []);
  const pickable = e => !e.blocked && !e.other;

  function rowHtml(st, side, e, i) {
    const id = `fx-${side}-${i}`, name = `<code>${esc(e.name)}</code>`, why = e.blocked ? "KeyLab açmaz" : e.other ? "özel dosya" : e.link ? "bağ" : "";
    const label = e.dir && !e.blocked ? `<button type="button" class="fx-open" id="${id}" data-i="${i}">${name}</button>` : `<label class="fx-open" id="${id}" for="${id}-c">${name}</label>`;
    return `<div class="fx-row${pickable(e) ? "" : " off"}"><input type="checkbox" id="${id}-c" data-i="${i}" aria-labelledby="${id}"${st[side].sel.has(e.name) ? " checked" : ""}${pickable(e) ? "" : " disabled"}>
      ${icon(e.dir ? "dir" : "file")}${label}${why ? `<span class="fx-why">${why}</span>` : ""}<span class="fx-size">${e.dir ? "" : sizeText(e.size)}</span><span class="fx-date">${e.mtime ? esc(new Date(e.mtime * 1000).toLocaleDateString()) : ""}</span></div>`;
  }

  function errHtml(p) {
    const login = p.err.status === 428 || p.err.status === 502;
    return `<div class="fx-msg"><div class="set-warn">${esc(p.err.message)}</div><div class="fx-acts">${login ? '<button type="button" class="btn sm primary" data-login>Oturum aç</button>' : ""}<button type="button" class="btn sm" data-retry>Yeniden dene</button></div></div>`;
  }

  function paintSide(st, side) {
    if (!root(st)) return;
    const box = $("#fx-" + side), p = st[side], rows = shown(st, side), l = p.list, scroll = $(".fx-list", box)?.scrollTop || 0;
    const body = p.err ? errHtml(p) : !l ? '<div class="fx-msg small muted">yükleniyor…</div>' : rows.map((e, i) => rowHtml(st, side, e, i)).join("") || `<div class="fx-msg small muted">${l.entries.length ? "Yalnız gizli dosyalar var." : "Bu klasör boş."}</div>`;
    box.innerHTML = `<div class="card-head"><h2>${SIDES[side]}</h2><div class="spacer"></div>
        <button type="button" class="btn sm" data-mk${l ? "" : " disabled"}>Yeni klasör</button><button type="button" class="btn sm" data-retry aria-label="Listeyi yenile" title="Listeyi yenile">↻</button></div>
      <form class="fx-path"><button type="button" class="btn sm" data-up aria-label="Üst klasör" title="Üst klasör"${l && l.parent ? "" : " disabled"}>↑</button><input type="text" value="${esc(p.path)}" aria-label="Klasör yolu" spellcheck="false" autocomplete="off"></form>
      ${l && (l.roots || []).length > 1 ? `<div class="fx-roots">${l.roots.map((r, i) => `<button type="button" class="btn sm ghost" data-root="${esc(r)}">${i ? `<code>${esc(r)}</code>` : "Ev klasörü"}</button>`).join("")}</div>` : ""}
      ${p.making ? '<form class="fx-mk"><input type="text" placeholder="klasör adı" aria-label="Yeni klasörün adı" maxlength="255" spellcheck="false" autocomplete="off"><button class="btn sm primary">Oluştur</button><button type="button" class="btn sm" data-mkno>Vazgeç</button></form>' : ""}
      <div class="fx-list" aria-busy="${p.busy}">${body}</div>
      <div class="fx-foot small muted"></div>`;
    $(".fx-list", box).scrollTop = scroll;
    $$("[data-retry]", box).forEach(b => b.addEventListener("click", () => list(st, side, p.path)));
    $("[data-up]", box).addEventListener("click", () => list(st, side, l.parent));
    $$("[data-root]", box).forEach(b => b.addEventListener("click", () => list(st, side, b.dataset.root)));
    $(".fx-path", box).addEventListener("submit", e => { e.preventDefault(); list(st, side, $("input", e.target).value.trim()); });
    $("[data-mk]", box).addEventListener("click", () => { p.making = !p.making; paintSide(st, side); $(".fx-mk input", box)?.focus(); });
    $("[data-mkno]", box)?.addEventListener("click", () => { p.making = false; paintSide(st, side); });
    $(".fx-mk", box)?.addEventListener("submit", async e => {
      e.preventDefault(); const name = $("input", e.target).value.trim(); if (!name) return;
      try { await json("/api/files/mkdir", { side, server: st.name, path: p.path, name }); p.making = false; await list(st, side, p.path); }
      catch (err) { toast("Klasör oluşturulamadı: " + err.message, 5000); }
    });
    $("[data-login]", box)?.addEventListener("click", () => login(st).then(ok => ok && list(st, side, p.path)));
    $$("button.fx-open", box).forEach(b => b.addEventListener("click", () => list(st, side, p.path.replace(/[/\\]$/, "") + (p.path.includes("\\") ? "\\" : "/") + rows[b.dataset.i].name)));
    $$(".fx-row input", box).forEach(c => c.addEventListener("change", () => { const n = rows[c.dataset.i].name; if (c.checked) p.sel.add(n); else p.sel.delete(n); paintBar(st); }));
    paintBar(st);
  }

  // seçim sayıları ve ortadaki iki düğme (liste yeniden çizilmez: kaydırma yeri korunur)
  function paintBar(st) {
    if (!root(st)) return;
    for (const side of Object.keys(SIDES)) {
      const p = st[side], foot = $(`#fx-${side} .fx-foot`); if (!foot || !p.list) continue;
      const hid = p.list.entries.length - shown(st, side).length, parts = [`<span>${p.sel.size} seçili</span>`];
      if (hid) parts.push(`<span>${hid} gizli</span>`);
      if (p.list.badName) parts.push(`<span>${p.list.badName} öğenin adı okunamadı</span>`);
      if (p.list.more) parts.push("<span>liste uzun: ilk 5000 öğe</span>");
      foot.innerHTML = parts.join(" · ");
    }
    const ready = st.local.list && st.remote.list && !st.local.err && !st.remote.err && !active(st.job);
    $("#fx-send").disabled = !(ready && st.local.sel.size); $("#fx-get").disabled = !(ready && st.remote.sel.size);
  }

  /* ---------------- aktarım ---------------- */
  async function login(st) {
    const r = await window.KeyLabTerminal.openShared(st.name);
    if (!r.ok) toast(r.error, 5000);
    return r.ok;
  }

  const copy = (st, up) => start(st, { server: st.name, up, from: st[up ? "local" : "remote"].path, to: st[up ? "remote" : "local"].path, names: [...st[up ? "local" : "remote"].sel], exists: "ask" });

  async function start(st, req, retried) {
    st.req = req; st.fail = "";
    try { st.job = await json("/api/files/copy", req); }
    catch (e) {
      if (e.status === 428 && !retried) { if (await login(st)) return start(st, req, true); return; }
      st.job = null; st.fail = e.message;
    }
    paintJob(st); paintBar(st); poll(st);
  }

  function poll(st, ms = 400) {
    if (st.polling || !active(st.job)) return;
    st.polling = true;
    setTimeout(async () => {
      let wait = 400;
      try { const j = await json("/api/files/job?server=" + encodeURIComponent(st.name)); st.job = j.state ? j : null; } catch (e) { wait = 3000; } // kasa kilitli ya da geçici hata: aktarım sürer
      st.polling = false;
      paintJob(st);
      if (active(st.job)) { poll(st, wait); return; }
      finished(st);
    }, ms);
  }

  function finished(st) {
    const j = st.job; paintBar(st); if (!j) return;
    if (!root(st)) toast(`${st.name}: ${j.state === "done" && !j.failed ? "✔ dosya aktarımı bitti" : j.state === "conflict" ? "dosya aktarımı sizi bekliyor" : "✖ dosya aktarımı tamamlanmadı"}`, 5000);
    if (j.state === "conflict") return;
    const from = j.up ? "local" : "remote", to = j.up ? "remote" : "local";
    if (j.state === "done" && !j.failed) { st[from].sel.clear(); paintSide(st, from); }
    if (root(st) && st[to].list) list(st, to, st[to].path);
  }

  function paintJob(st) {
    if (!root(st)) return;
    const box = $("#fx-job"), j = st.job;
    box.hidden = !j && !st.fail || !!j && j.state === "conflict" && !st.req; // sayfa yenilendiyse yanıtlanacak istek kalmamıştır
    if (box.hidden) { box.innerHTML = ""; return; }
    if (!j) { box.innerHTML = `<div class="card-body"><div class="set-warn">${esc(st.fail)}</div></div>`; return; }
    const names = (xs, n) => `<ul class="fx-names">${xs.map(x => `<li><code>${esc(x)}</code></li>`).join("")}${n > xs.length ? `<li><span>ve ${n - xs.length} tane daha</span></li>` : ""}</ul>`;
    let html;
    if (active(j)) {
      const pct = j.bytes ? Math.floor(j.sent * 100 / j.bytes) : 0;
      html = `<div class="fx-line"><b>${j.state === "scan" ? "Dosyalar taranıyor…" : j.up ? "Sunucuya gönderiliyor…" : "Bilgisayara indiriliyor…"}</b><div class="spacer"></div><button type="button" class="btn sm" id="fx-cancel">İptal</button></div>
        <progress max="100"${j.state === "scan" ? "" : ` value="${pct}"`} aria-label="Aktarım ilerlemesi"></progress>
        <div class="small muted fx-line"><span>${j.done} / ${j.files} dosya</span> · <span>${sizeText(j.sent)} / ${sizeText(j.bytes)}</span> · <span>%${pct}</span> <code class="fx-cur">${esc(j.current)}</code></div>`;
    } else if (j.state === "conflict") {
      html = `<div class="set-warn"><b>${j.conflictN} dosya hedefte zaten var.</b> <span>Henüz hiçbir şey kopyalanmadı.</span></div>${names(j.conflicts, j.conflictN)}
        <div class="fx-acts"><button type="button" class="btn" data-ex="skip">Var olanları atla</button><button type="button" class="btn danger" data-ex="overwrite">Üzerine yaz</button><button type="button" class="btn ghost" id="fx-close">Vazgeç</button></div>`;
    } else {
      const head = j.state === "cancelled" ? "Aktarım iptal edildi" : j.state === "error" ? "Aktarım durdu" : j.failed ? "Aktarım eksik bitti" : "✔ Aktarım bitti";
      html = `<div class="fx-line"><b class="${j.state === "done" && !j.failed ? "" : "set-warn"}">${head}</b> <span class="small muted">${j.done} / ${j.files} dosya</span>${j.skipped ? `<span class="small muted">${j.skipped} dosya zaten vardı, atlandı</span>` : ""}${j.failed ? `<span class="small set-warn">${j.failed} öğe aktarılamadı</span>` : ""}
        <div class="spacer"></div><button type="button" class="btn sm" id="fx-close">Kapat</button></div>${j.error ? `<div class="set-warn">${esc(j.error)}</div>` : ""}${j.notes.length ? names(j.notes, j.noteN) : ""}`;
    }
    box.innerHTML = `<div class="card-body">${html}</div>`;
    $("#fx-cancel")?.addEventListener("click", e => { e.currentTarget.disabled = true; json("/api/files/job", { id: j.id }).catch(err => toast(err.message)); });
    $("#fx-close")?.addEventListener("click", () => { st.job = null; paintJob(st); paintBar(st); });
    $$("[data-ex]", box).forEach(b => b.addEventListener("click", () => start(st, { ...st.req, exists: b.dataset.ex })));
  }

  /* ---------------- sekme ---------------- */
  // 10 sn'lik sayfa yenilemesi de buradan geçer: sekme açıksa yeniden çizilmez (yazılan yol ve seçim kaybolmasın)
  function render(box, name) {
    const st = stateOf(name);
    if (root(st)) return;
    box.innerHTML = `<div id="fx" data-srv="${esc(name)}"><div class="card" id="fx-job" aria-live="polite" hidden></div>
      <div class="fx-cols"><section class="card fx-side" id="fx-local" aria-label="${SIDES.local}"></section>
        <div class="fx-mid"><button type="button" class="btn primary" id="fx-send" disabled>Gönder →</button><button type="button" class="btn primary" id="fx-get" disabled>← İndir</button></div>
        <section class="card fx-side" id="fx-remote" aria-label="${SIDES.remote}"></section></div>
      <div class="fx-note small muted"><label><input type="checkbox" id="fx-hidden"${st.hidden ? " checked" : ""}> <span>Gizli dosyaları göster</span></label>
        <span>Sunucuda giriş kullanıcınızın yetkisiyle çalışır. /etc gibi yerlere yazmak için dosyayı kendi klasörünüze gönderip terminalde sudo ile taşıyın.</span></div></div>`;
    $("#fx-send").addEventListener("click", () => copy(st, true));
    $("#fx-get").addEventListener("click", () => copy(st, false));
    $("#fx-hidden").addEventListener("change", e => {
      st.hidden = e.target.checked;
      if (!st.hidden) for (const s of Object.keys(SIDES)) st[s].sel.forEach(n => n.startsWith(".") && st[s].sel.delete(n)); // görünmeyen öğe seçili kalmaz
      paintSide(st, "local"); paintSide(st, "remote");
    });
    paintJob(st); paintSide(st, "local"); paintSide(st, "remote");
    list(st, "local", st.local.path); list(st, "remote", st.remote.path);
    if (!st.job) json("/api/files/job?server=" + encodeURIComponent(name)).then(j => { if (!st.job && active(j)) { st.job = j; paintJob(st); paintBar(st); poll(st); } }).catch(() => {}); // sayfa yenilenmişse süren aktarım
  }

  return { render };
}
