/* KeyLab — Paket ayar kartları ve ayar penceresi (#setmodal): component.json "settings" / "setting_cards" bildirimi.
   Pencere form gibidir: solda ad ve açıklama, sağda denetim. Üstte temel ayarlar ("settings"), altta "Gelişmiş" (o karta bağlanan değişkenler: vars[].card).
   Kart yalnız durum özetini gösterir; "Ayarlar" penceresi istenen değeri düzenler (Kaydet yalnız bu bilgisayardaki .vars dosyasını yazar) ve altında
   sunucudan SON OKUNAN değeri gösterir. Durumu arka uç hesaplar (pkgsettings.go).
   Kapatma eylemi olan kartta (`…_disable` / `…_kapat`) düğmeler ortak değildir: her ayar kendi Kaydet / Kur / Sunucuda kapat düğmelerini taşır (rowActs).
   Tek tık: "Sunucudan oku" okumayı, "Kur" / "Uygula" / "Yükselt" önizleme → eylem → kontrol zincirini doğrudan gömülü terminalde açar (ayrı onay penceresi
   yok; parola ve gereken onaylar terminalde yazılır; jobs.js). Terminal açıkken bu pencere gizlenir, kapanınca geri gelir. Testler: go/webtest/ayar_kart.test.js */
import { $, $$, esc, json, toast, ago, localTime } from "../lib/util.js";
import { appState } from "../state.js";
import { initSshKey } from "./sshkey.js";
import { initBans, hasBanSection, optionName } from "./bans.js";
import { initFwRules, hasFwSection } from "./fwrules.js";
import { initAccounts, hasAccountSection } from "./accounts.js";

const ST = { match: ["ok", "✔ uyumlu"], drift: ["warn", "⚠ sapma"], unknown: ["plain", "bilinmiyor"], absent: ["plain", "sunucuda yok"], unmanaged: ["plain", "yönetilmiyor"], unreadable: ["plain", "okunamaz"], na: ["plain", "uygulanmaz"] };
const RISK = { "access-loss": ["danger", "erişimi kesebilir"], "restarts-service": ["warn", "servisi yeniden başlatır"], "time-jump": ["warn", "saati sıçratır"], "data-loss": ["danger", "veriyi etkiler"] };
const GEAR = '<svg class="gear" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="12" cy="12" r="3"/><path d="M12 2v3M12 19v3M2 12h3M19 12h3M4.9 4.9l2.2 2.2M16.9 16.9l2.2 2.2M4.9 19.1l2.2-2.2M16.9 7.1l2.2-2.2"/><circle cx="12" cy="12" r="7"/></svg>';
const uniq = l => [...new Set(l)];
// SSH anahtarı bölümü bu kartın penceresinde durur (parola girişini kapatma ayarının üstünde)
export const hasKeySection = (pkg, card) => pkg === "linux-hardening" && card === "ssh";
const isOff = id => /_(disable|kapat)$/.test(id);
const isUp = id => /_yukselt$/.test(id);
const ONOFF = { true: "açık", false: "kapalı" };
// seçenek değerinin yanında paketin açıklaması ("agdan — ağdaki herkes"); değer değişmez
const valueText = (x, v) => (x.bool && Object.hasOwn(ONOFF, v) ? ONOFF[v] : x.valueLabels && Object.hasOwn(x.valueLabels, v) ? `${v} — ${x.valueLabels[v]}` : v);
const chips = list => list.map(v => `<span class="chip">${esc(v)}</span>`).join("") || '<span class="muted">—</span>';
const risks = x => (x.risk || []).filter(r => RISK[r]).map(r => `<span class="badge ${RISK[r][0]}" title="${esc(x.riskNote || "")}">${RISK[r][1]}</span>`).join("");
const since = iso => { const v = ago(iso); return v === "şimdi" ? v : `${v} önce`; };
// sunucuda karşılığı olmayan ayar (okuma bildirilmemiş): yalnız uygulama sırasında kullanılan seçenek. Bu platformda okunamayan (notlu) ayar tabloda kalır.
const isOption = x => x.status === "unreadable" && !x.note;

const flowOf = (x, c) => ((x.flow || []).length ? x.flow : c.flow || []);

// Kartlar: paketin bildirdiği sırayla "setting_cards"; kartı olmayan ayarlar değişken grubuna göre ayrı kart olur.
export function cardsOf(p) {
  const all = p.settings || [], out = [];
  for (const c of p.settingCards || []) {
    const rows = all.filter(x => x.card === c.id);
    if (rows.length) out.push({ id: c.id, label: c.label || c.id, description: c.description || "", rows, readAction: c.readAction || "", health: c.health || [], note: c.note || "", stale: !!c.stale, secret: c.secret || "", flow: c.flow || [], catalog: !!c.catalog, icon: c.icon || "" });
  }
  const known = new Set(out.map(c => c.id));
  for (const x of all) {
    if (x.card && known.has(x.card)) continue;
    const id = "g:" + (x.group || "");
    let c = out.find(y => y.id === id);
    if (!c) out.push(c = { id, label: x.group || "Ayarlar", description: "", rows: [] });
    c.rows.push(x);
  }
  return out;
}

// erişimi kesebilecek ayarı olan kart bunu pencere açılmadan da söyler
const cuts = c => (c.rows.some(x => (x.risk || []).includes("access-loss")) ? '<span class="badge danger">erişimi kesebilir</span>' : "");

function cardBadge(c) {
  const rows = c.rows, n = st => rows.filter(x => x.status === st).length;
  const main = n("drift") ? `<span class="badge warn">${n("drift")} sapma</span>` : n("unknown") ? `<span class="badge plain">${n("unknown")} bilinmiyor</span>`
    : n("match") ? '<span class="badge ok">uyumlu</span>' : n("absent") ? '<span class="badge plain">sunucuda yok</span>' : n("unmanaged") ? '<span class="badge plain">yönetilmiyor</span>' : n("na") ? '<span class="badge plain">uygulanmaz</span>' : "";
  // ayarlar uyumlu olsa bile sağlık sorunu varsa kart yalnız yeşil görünmesin
  const ill = (c.health || []).some(h => h.state === "warn") ? '<span class="badge warn">⚠ dikkat</span>' : "";
  return main + ill + (c.stale || rows.some(x => x.stale) ? '<span class="badge warn" title="Bu okumadan sonra bu sunucuda değişiklik yapan bir eylem çalıştı.">güncel olmayabilir</span>' : "");
}

// sağlık özeti (kartın "summary" bildirimi): sonuç sözcükleri okunur yazılır, sayılara birim eklenir; durum arka uçtan gelir
const WORD = { yes: "evet", no: "hayır", evet: "evet", hayir: "hayır", durmus: "durmuş", active: "çalışıyor", inactive: "çalışmıyor", unknown: "bilinmiyor" };
function healthHtml(c) {
  if (!c.readAction) return "";
  if (!c.health.length) return `<div class="set-health small muted"><span>Sağlık bilgisi:</span> <span>${esc(c.note || "okuma bu değeri bildirmedi")}</span></div>`;
  return `<div class="set-health">${c.health.map(h => `<span class="set-hitem" data-st="${esc(h.state || "")}"><span class="muted">${esc(h.label)}</span> <b>${WORD[h.value] || esc(h.value)}</b>${h.unit && !WORD[h.value] ? ` <span class="muted">${esc(h.unit)}</span>` : ""}</span>`).join("")}</div>`;
}

// kartın okuma eylemleri (ayarların ve sağlık özetinin) ve "Son okuma" satırı
function readsOf(p, c) { return uniq([...c.rows.map(x => x.readAction), c.readAction].filter(Boolean)).map(id => p.actions.find(a => a.id === id)).filter(Boolean); }
function whenHtml(p, c) {
  const when = readsOf(p, c).map(a => `<span title="${esc(a.id)}${a.lastTime ? " · " + esc(localTime(a.lastTime)) : ""}">${a.lastTime ? esc(since(a.lastTime)) : "henüz okunmadı"}</span>`).join(" · ");
  return when ? `<span>Son okuma:</span> ${when}` : "";
}

// hooks: { installedOf(paket, kart) — "on" | "off" | "?" | ""; openChain, openCheck — gömülü terminalde zincir / okuma; openVars(sunucu, paket) — bütün değişkenler penceresi; reload() — sunucu verisini yeniden al ve sayfayı çiz; saved() — değişken kaydedildi }
//   →  { cards(paket) → kart HTML'i, open(paket, kart), refresh() }
export function initPkgSettings(hooks) {
  const modal = $("#setmodal"), sshKey = initSshKey({ openTask: hooks.openTask }), openAction = (s, p, a) => hooks.openCheck(s, p, a), bans = initBans({ openAction }), fw = initFwRules({ openAction }), accounts = initAccounts({ openAction });
  let cur = null; // { srv, pkg, card, vars, ack: Set, closeAsked }
  const isOpen = () => modal.classList.contains("open");

  // app: katalogdaki bir uygulamanın yerini alan kart için { <kart kimliği>: { st: "on"|"off"|"?", badge, icon } } (kurulu bilgisi katalogdan)
  const cards = (p, app = {}, pick = () => true) => cardsOf(p).filter(pick).map(c => {
    const a = Object.hasOwn(app, c.id) ? app[c.id] : null;
    // kurulu uygulamada kaldırma: paketin `<kart>_kaldir` eylemi (önizlemeli, e/h terminalde); onay düğmeyle verilmez
    const rm = a && a.st === "on" && (p.actions || []).find(x => x.id === c.id + "_kaldir" && x.review);
    return `<div class="card app-card set-app" data-setcard="${esc(c.id)}" data-st="${a ? a.st : "settings"}">
      <div class="app-top"><div class="app-ico" aria-hidden="true">${a ? a.icon : esc(c.icon || "⚙️")}</div><div class="app-titles"><div class="app-title"><span>${esc(c.label)}</span><span class="set-badges">${a ? a.badge : ""}${cardBadge(c)}${cuts(c)}</span></div><p class="app-desc">${esc(c.description)}</p></div></div>
      ${healthHtml(c)}<div class="app-foot"><span class="small muted">${whenHtml(p, c)}</span><div class="app-btns">${a && a.st === "on" && c.secret ? `<button class="btn sm" data-secret="${esc(p.id)}|${esc(c.id)}" title="${esc(c.secret)}: sunucudan okunur, ekrana yazılmaz, panoya kopyalanır ve kısa süre sonra silinir">Parolayı kopyala</button>` : ""}${rm ? `<button class="btn sm dangerbtn" data-review="${esc(p.id)}|${esc(rm.id)}" title="Önce kaldırma önizlemesi koşar; terminalde e yazarsanız kaldırılır (Enter: hayır)">Kaldır</button>` : ""}<button class="btn sm primary" data-setopen="${esc(c.id)}" data-setpkg="${esc(p.id)}">Ayarlar</button></div></div></div>`;
  }).join("");

  // kutu düzeninde dişli düğmesi vardır; sayfanın altındaki Değişkenler satırı o zaman çizilmez
  const hasTiles = (p, pick) => cardsOf(p).filter(pick).filter(c => !readsOf(p, c).length).length >= 2;

  // paket sayfası: yalnız ayar penceresi açan kartlar tek "Ayarlar" kartında küçük kutulardır; sunucudan okunan durumu olan kart büyük kalır
  function board(p, pick) {
    const list = cardsOf(p).filter(pick), small = list.filter(c => !readsOf(p, c).length), big = list.filter(c => !small.includes(c)).map(c => c.id);
    if (small.length < 2) return list.length ? `<div class="store-grid">${cards(p, {}, pick)}</div>` : "";
    const missing = c => (p.vars || []).some(v => v.needed && !v.set && c.rows.some(x => x.var === v.name));
    const tile = c => `<div class="set-cell"><button type="button" class="set-tile" data-setcard="${esc(c.id)}" data-setopen="${esc(c.id)}" data-setpkg="${esc(p.id)}"${c.description ? ` aria-describedby="set-tip-${esc(c.id)}"` : ""}>
        <span class="app-ico" aria-hidden="true">${esc(c.icon || "⚙️")}</span><span class="set-tname">${esc(c.label)}</span><span class="set-badges">${missing(c) ? '<span class="badge danger">değer eksik</span>' : ""}${cardBadge(c)}${cuts(c)}</span></button>
        ${c.description ? `<div class="act-tip deck-tip" role="tooltip" id="set-tip-${esc(c.id)}">${esc(c.description)}</div>` : ""}</div>`;
    return (big.length ? `<div class="store-grid">${cards(p, {}, c => big.includes(c.id))}</div>` : "") +
      `<section class="card grp set-board" aria-label="Ayarlar"><div class="grp-head"><span class="app-ico" aria-hidden="true">⚙️</span><div class="app-titles"><b>Ayarlar</b><p class="app-desc">Değerleri görmek ve değiştirmek için bir konuya tıklayın.</p></div><span class="grow"></span><button type="button" class="btn sm ghost" data-vars="${esc(p.id)}" title="Paketin bütün değişkenleri tek listede; arama burada">${GEAR} <span>Bütün değişkenler</span></button></div><div class="set-tiles">${small.map(tile).join("")}</div></section>`;
  }

  // başka paketin kurulum listesinde gösterilen kartları ("catalog"): kurulu bilgisi aç/kapa ayarlarının sunucudaki değerinden gelir
  const guestState = c => {
    const seen = c.rows.filter(x => x.bool).map(x => (x.actual || [])[0]);
    const st = seen.includes("true") ? "on" : seen.includes("false") ? "off" : "?";
    return { st, icon: esc(c.icon || "🔐"), badge: st === "on" ? '<span class="badge ok">✔ Kurulu</span>' : st === "off" ? '<span class="badge plain">Kurulmadı</span>' : '<span class="badge plain">durum okunmadı</span>' };
  };
  const guests = p => cardsOf(p).filter(c => c.catalog).map(c => ({ c, app: guestState(c) }));
  const guestCards = p => { const g = guests(p); return { states: g.map(x => x.app.st), html: cards(p, Object.fromEntries(g.map(x => [x.c.id, x.app])), c => c.catalog) }; };
  // kartı kurulum listesine taşınan paketin kendi sayfasında tek satırlık durum kalır
  const guestLine = p => guests(p).map(({ c }) => `<div class="card set-line" data-setline="${esc(c.id)}"><span aria-hidden="true">${esc(c.icon || "🔐")}</span><b>${esc(c.label)}</b>
      ${c.rows.filter(x => x.bool).map(x => { const v = (x.actual || [])[0]; return `<span class="small"><span class="muted">${esc(x.label)}:</span> <b>${v === "true" ? "açık" : v === "false" ? "kapalı" : "okunmadı"}</b>${x.stale ? ' <span class="badge warn">güncel olmayabilir</span>' : ""}</span>`; }).join("")}
      <span class="grow"></span><button class="btn sm" data-setopen="${esc(c.id)}" data-setpkg="${esc(p.id)}">Ayarlar</button></div>`).join("");

  const pkgNow = () => appState.srv && (appState.srv.packages || []).find(x => x.id === cur.pkg);
  const cardNow = p => p && cardsOf(p).find(c => c.id === cur.card);

  const varOf = name => cur.vars.find(v => v.name === name);
  const valueOf = v => String((v.set ? v.value : v.default) ?? "");
  const ctlValue = el => (el.type === "checkbox" ? String(el.checked) : el.value.trim());
  const ctlBase = el => { const v = varOf(el.dataset.var); return el.type === "checkbox" ? String(valueOf(v).toLowerCase() === "true") : valueOf(v); };
  const dirty = only => $$("#set-body [data-var]").filter(el => (!only || el.dataset.var === only) && ctlValue(el) !== ctlBase(el));
  const ctlOf = name => $$("#set-body [data-var]").find(el => el.dataset.var === name);
  const rowsApart = c => c.rows.some(x => !isOption(x) && (x.applyVia || []).some(isOff));

  function control(x) {
    const v = varOf(x.var);
    if (!v) return `<span class="small muted">değişken bulunamadı: <span class="mono">${esc(x.var)}</span></span>`;
    const val = valueOf(v), attr = `data-var="${esc(v.name)}" aria-label="${esc(x.label)}"`;
    if (v.type === "bool") return `<input type="checkbox" ${attr}${val.toLowerCase() === "true" ? " checked" : ""}>`;
    // çok seçimli liste: kutucuklar, değeri virgüllü metin olarak gizli alanda tutar (Kaydet ve değişti denetimi o alanı okur)
    if (v.values && v.values.length && /^list/.test(v.type)) return `<div class="set-multi" role="group" data-multi="${esc(v.name)}" aria-label="${esc(x.label)}"><input type="hidden" ${attr} value="${esc(val)}">${v.values.map(o => `<label class="set-optl"><input type="checkbox" data-opt="${esc(o)}"> <span>${esc(optionName(v.name, o))}</span> <span class="small muted" data-note></span></label>`).join("")}</div>`;
    if (v.values && v.values.length) return `<select ${attr}>${v.values.map(o => `<option value="${esc(o)}"${o === val ? " selected" : ""}>${esc(valueText(x, o))}</option>`).join("")}</select>`;
    const type = /^(int|integer|number|float)$/.test(v.type) ? "number" : "text";
    return `<input type="${type}" ${attr} value="${esc(val)}" placeholder="${esc(v.default || "boş = dokunma")}" spellcheck="false" autocomplete="off">${/^list/.test(v.type) ? '<div class="small muted">Birden çok değeri virgülle ayırın.</div>' : ""}`;
  }
  // ad + görünen açıklama; uzun açıklama iki satıra kısalır, tıklayınca açılır
  const nameHtml = x => `<span class="set-name" title="${esc(x.var)}">${esc(x.label)}</span>`;
  function descHtml(x) {
    const t = [x.description, (x.risk || []).includes("access-loss") ? "" : x.riskNote].filter(Boolean).join(" ");
    if (!t) return "";
    return t.length > 130 ? `<button type="button" class="set-desc small muted" data-more aria-expanded="false" title="Tamamını görmek için tıklayın">${esc(t)}</button>` : `<div class="set-desc small muted">${esc(t)}</div>`;
  }

  // erişimi kesebilen ayarın notu açılır açıklamada saklanmaz
  const cutNote = x => (x.riskNote && (x.risk || []).includes("access-loss") ? `<div class="small set-warn set-cut">⚠ ${esc(x.riskNote)}</div>` : "");

  const listOf = s => s.split(",").map(x => x.trim()).filter(Boolean);
  const paintMulti = () => $$("#set-body [data-multi]").forEach(m => { const on = listOf($("[data-var]", m).value); $$("[data-opt]", m).forEach(o => { o.checked = on.includes(o.dataset.opt); }); });

  // "Gelişmiş": paketin bu karta bağladığı (vars[].card), temel ayarlarda olmayan değişkenler; alt başlıklar bildirim sırasıyla ("Diğer" sonda)
  function advOf(c) {
    const used = new Set((pkgNow()?.settings || []).map(x => x.var)), out = new Map();
    for (const v of cur.vars) {
      if (v.card !== c.id || used.has(v.name)) continue;
      const k = v.section || "";
      if (!out.has(k)) out.set(k, []);
      out.get(k).push({ id: "v:" + v.name, var: v.name, label: v.label || v.name, description: v.description });
    }
    const rest = out.get("Diğer"); if (rest) { out.delete("Diğer"); out.set("Diğer", rest); }
    return out;
  }

  // tek satır: solda ad ve açıklama, sağda denetim. Sunucudan okunan ayarda (live) sağda ayrıca durum, sunucudaki değer ve düğmeler durur.
  const rowHtml = (x, live) => `<div class="set-row ${live ? "set-field" : "set-opt"}" data-set="${esc(x.id)}"><div class="set-l">
        <div class="set-fhead">${nameHtml(x)}${risks(x)}<span data-live="chg"></span>${live ? '<span data-live="state"></span>' : ""}</div>${descHtml(x)}${cutNote(x)}</div>
      <div class="set-r">${control(x)}<div data-live="def"></div>${live ? '<div data-live="have"></div><div data-live="acts"></div>' : ""}</div></div>`;

  function paintBody(c) {
    const fields = c.rows.filter(x => !isOption(x)), opts = c.rows.filter(isOption), adv = advOf(c), advN = [...adv.values()].flat().length;
    const banBox = $("#set-bans"), keyBox = $("#set-key"), fwBox = $("#set-fw"), accBox = $("#set-acc"); // yeniden çizimde (Kaydet) aynı kutu kalır: seçilen anahtar kaybolmasın
    const advOpen = !!$("#set-adv")?.open;
    $("#set-body").innerHTML = (hasKeySection(cur.pkg, c.id) ? '<div class="set-field" id="set-key"></div>' : "") + (hasBanSection(cur.pkg, c.id) ? '<div class="set-field" id="set-bans"></div>' : "") + (hasFwSection(cur.pkg, c.id) ? '<div class="set-field" id="set-fw"></div>' : "") + (hasAccountSection(cur.pkg, c.id) ? '<div class="set-field" id="set-acc"></div>' : "") + (c.readAction ? '<div class="set-field" id="set-health"></div>' : "") +
      (advN ? '<div class="set-sec">Temel</div>' : "") + fields.map(x => rowHtml(x, true)).join("") +
      (opts.length ? `<div class="set-optbox"><div class="small muted set-note">${fields.length ? "Uygulama seçenekleri:" : "İstenen değerler. KeyLab bunları sunucudan okumaz; sunucudakiyle farkı gösterilmez."}</div>${opts.map(x => rowHtml(x)).join("")}</div>` : "") +
      (advN ? `<details class="set-adv" id="set-adv"${advOpen ? " open" : ""}><summary><b>Gelişmiş</b> <span class="badge plain">${advN}</span> <span data-advchg></span></summary>${[...adv].map(([sec, rows]) => `${sec ? `<div class="set-sec">${esc(sec)}</div>` : ""}${rows.map(x => rowHtml(x)).join("")}`).join("")}</details>` : "");
    if (keyBox && $("#set-key")) $("#set-key").replaceWith(keyBox); else if ($("#set-key")) sshKey.mount($("#set-key"), cur.srv);
    if (banBox && $("#set-bans")) $("#set-bans").replaceWith(banBox); else if ($("#set-bans")) bans.mount($("#set-bans"), cur.srv);
    if (fwBox && $("#set-fw")) $("#set-fw").replaceWith(fwBox); else if ($("#set-fw")) fw.mount($("#set-fw"), cur.srv);
    if (accBox && $("#set-acc")) $("#set-acc").replaceWith(accBox); else if ($("#set-acc")) accounts.mount($("#set-acc"), cur.srv);
    $$("#set-body [data-multi]").forEach(m => $$("[data-opt]", m).forEach(o => o.addEventListener("change", () => {
      const el = $("[data-var]", m);
      el.value = $$("[data-opt]", m).filter(y => y.checked).map(y => y.dataset.opt).join(",");
      el.dispatchEvent(new Event("input", { bubbles: true }));
    })));
    $$("#set-body [data-var]").forEach(el => {
      let last = ctlValue(el); // "input"tan sonra kutudan çıkınca gelen aynı değerli "change" hiçbir şeyi değiştirmez
      const on = () => { if (ctlValue(el) === last) return; delete el.dataset.unset; last = ctlValue(el); cur.ack.clear(); cur.closeAsked = false; cur.dropAsked = false; say("", ""); paintLive(); };
      el.addEventListener("input", on); el.addEventListener("change", on);
    });
  }

  // yalnız içerik değiştiyse yazar: aksi hâlde tıklanmakta olan düğme (kutudan çıkış, 10 sn'lik tazeleme) yerinden sökülür ve tıklama kaybolur
  const painted = new WeakMap();
  const put = (el, html) => { if (painted.get(el) !== html) { painted.set(el, html); el.innerHTML = html; } };

  // yazılan değer paketin varsayılanından farklı mı
  const defOf = el => { const v = varOf(el.dataset.var); return el.type === "checkbox" ? String(String(v.default).toLowerCase() === "true") : String(v.default ?? ""); };
  const changed = el => ctlValue(el) !== defOf(el);

  // satırların kendi işaretleri: "değiştirilmiş", varsayılan ve ona dönüş, kaydedilmemiş değer. Kendi Kur / Kapat düğmesi olan ayarda gösterilmez.
  function paintRows(c) {
    const own = rowsApart(c) ? new Set(c.rows.filter(x => !isOption(x)).map(x => x.id)) : new Set();
    let n = 0, all = 0, inAdv = 0;
    for (const row of $$("#set-body .set-row")) {
      const el = $("[data-var]", row);
      if (!el) continue;
      all++;
      const chg = !own.has(row.dataset.set) && changed(el), v = varOf(el.dataset.var), def = defOf(el);
      if (chg) { n++; if (row.closest(".set-adv")) inAdv++; }
      row.toggleAttribute("data-dirty", ctlValue(el) !== ctlBase(el));
      put($('[data-live="chg"]', row), chg ? '<span class="badge info">değiştirilmiş</span>' : "");
      put($('[data-live="def"]', row), chg && !v.required ? `<div class="set-def small muted"><span>varsayılan:</span> ${def === "" ? "<span>boş</span>" : el.type === "checkbox" ? `<span>${ONOFF[def]}</span>` : `<span class="mono">${esc(def)}</span>`} <button type="button" class="linkbtn" data-todef>Varsayılana dön</button></div>` : "");
    }
    if ($("[data-advchg]")) put($("[data-advchg]"), inAdv ? `<span class="badge info"><span>${inAdv}</span> <span>değiştirilmiş</span></span>` : "");
    const d = dirty().length;
    put($("#set-dirty"), d ? `<span>${d}</span> <span>kaydedilmemiş değişiklik</span>` : "");
    return `<span>${all}</span> <span>ayar</span>${n ? ` · <span>${n}</span> <span>değiştirilmiş</span>` : ""}`;
  }

  // sunucudan gelen kısımlar (durum, sunucudaki değer, düğmeler): kutulardaki yazılan değere dokunmadan yenilenir
  function paintLive() {
    const p = pkgNow(), c = cardNow(p);
    if (!c) return;
    paintMulti(); bans.sync();
    put($("#set-sub"), `<span>Sunucu: ${esc(cur.srv)}</span>${whenHtml(p, c) ? " · " + whenHtml(p, c) : ""} · ${paintRows(c)}`);
    if ($("#set-health")) put($("#set-health"), healthHtml(c));
    for (const x of c.rows) {
      const el = $$("#set-body .set-field[data-set]").find(f => f.dataset.set === x.id);
      if (!el) continue;
      const [cls, label] = ST[x.status] || ST.unknown;
      // uyumluysa istenen yazım gösterilir (sonuç satırı '/' gibi karakterleri '_' yapar)
      const have = x.status === "match" ? x.desired : x.actual;
      put($('[data-live="state"]', el), `<span class="badge ${cls}">${label}</span>`);
      put($('[data-live="have"]', el), `<div class="set-have"><span class="small muted">Sunucuda:</span>${chips((have || []).map(v => valueText(x, v)))}</div>${x.note ? `<div class="small muted">${esc(x.note)}</div>` : ""}`);
    }
    const byId = id => p.actions.find(a => a.id === id);
    // kurulu olmayan uygulamada Yükselt çizilmez; hiç okunmadıysa kapalı durur
    const inst = hooks.installedOf ? hooks.installedOf(p, c.id) : "";
    const managed = rows => rows.some(x => x.status !== "unmanaged" && (x.desired || []).length);
    const appliesOf = rows => (managed(rows) ? uniq(rows.flatMap(x => x.applyVia || [])).map(byId).filter(a => a && a.applicable && !(isUp(a.id) && inst === "off")) : []);
    const btn = (a, text, cls, attr, why) => (why ? `<button class="btn sm" disabled title="${esc(why)}">${text}</button>`
      : `<button class="btn sm ${cls}" ${attr} data-action="${esc(a.id)}" title="${esc(a.id)}">${text}</button>`);
    const reads = readsOf(p, c);
    put($("#set-reads"), reads.map(a => btn(a, reads.length > 1 ? `Sunucudan oku: ${esc(a.id)}` : "Sunucudan oku", "", "data-check",
      a.runnable || a.terminal ? "" : a.reason || "şimdi çalıştırılamaz")).join(""));
    const ownFlows = rowsApart(c) && c.rows.some(x => (x.flow || []).length); // ayar kendi akışını bildirmiş: adımlar her ayarın altında yazar
    const inFlow = a => (c.flow || []).includes(a.id) || ownFlows && c.rows.some(x => (x.flow || []).includes(a.id));
    const verb = a => (inFlow(a) || /_kur$/.test(a.id) ? "Kur" : isUp(a.id) ? "Yükselt" : isOff(a.id) ? "Sunucuda kapat" : a.askAfter ? "Önizle ve hepsini uygula" : "Uygula");
    // kutuya yazılmış ama kaydedilmemiş değer eksik sayılmaz: düğme önce kaydeder (chain). Ayarı kendi düğmesiyle uygulanan kartta yalnız o ayar kaydedilir.
    const lacks = (a, only) => { const typed = dirty(only).filter(el => ctlValue(el) !== "").map(el => el.dataset.var); return (a.missingVars || []).filter(v => !typed.includes(v)); };
    const missing = (a, only) => { const l = lacks(a, only); return l.length ? `gerekli değişken eksik: ${l.join(", ")}` : isUp(a.id) && inst === "?" ? "kurulu mu bilinmiyor: önce Sunucudan oku" : ""; };
    const saveBtn = (name, primary) => { const rows = name ? [name] : [...cur.ack];
      return `<button class="btn sm${primary ? " primary" : ""}" data-save="${esc(name)}"${dirty(name).length ? "" : " disabled"}>${rows.some(n => cur.ack.has(n)) ? "Onayla ve kaydet" : "Kaydet"}</button>`; };
    const actBtns = (list, off, why = () => "") => list.map(a => btn(a, list.filter(b => verb(b) === verb(a)).length > 1 ? `${verb(a)}: ${esc(a.id)}` : verb(a),
      a.destructive || isOff(a.id) ? "dangerbtn" : "primary", isOff(a.id) && off ? `data-off="${esc(off)}"` : "data-chain", missing(a, off) || why(a))).join("");
    const flowHtml = (list, steps = c.flow || []) => (list.some(a => steps.includes(a.id)) ? `<div class="small muted" data-flow>Kur sırasıyla: <span class="mono">${steps.map(id => esc(id) + (byId(id)?.whenVar ? ` (${esc(byId(id).whenVar)} açıksa)` : "")).join(" → ")}</span></div>` : "");
    if (!rowsApart(c)) {
      const applies = appliesOf(c.rows);
      // düğmeyi kapalı tutan zorunlu değer, ayarın adı ve kartıyla yazılır (değişken adı düğmenin ipucunda kalır)
      const needs = uniq(applies.flatMap(a => lacks(a))).map(v => { const o = cardsOf(p).find(k => k.rows.some(x => x.var === v)); return o ? `${o.rows.find(x => x.var === v).label} (${o.label} kartı)` : v; });
      put($("#set-acts"), saveBtn("", !applies.length) + actBtns(applies) + flowHtml(applies) + (applies.some(a => a.askAfter) ? `<div class="small muted" data-whole>Yalnız bu kartı değil, ${esc(p.name || p.id)} paketinin bütün ayarlarını uygular. Önizlemeden sonra terminalde sorar.</div>` : "") +
        (needs.length ? `<div class="small set-warn" data-needs>Önce doldurun: ${needs.map(esc).join(", ")}</div>` : ""));
      return;
    }
    for (const x of c.rows.filter(y => !isOption(y))) {
      const el = $$("#set-body .set-field[data-set]").find(f => f.dataset.set === x.id);
      if (el) put($('[data-live="acts"]', el), rowActs(x, appliesOf([x]), { saveBtn, actBtns, flowHtml: list => (ownFlows ? flowHtml(list, flowOf(x, c)) : "") }));
    }
    put($("#set-acts"), (c.rows.some(isOption) || $("#set-adv") ? saveBtn("") : "") + (ownFlows ? "" : flowHtml(appliesOf(c.rows))));
  }

  // tek ayarın düğmeleri. İşaret kaldırılmışsa Kur çıkmaz: Kur sunucudakini kapatmaz, yalnız "Sunucuda kapat" kapatır.
  function rowActs(x, applies, { saveBtn, actBtns, flowHtml }) {
    const el = ctlOf(x.var), wantOff = !!el && el.type === "checkbox" && !el.checked;
    const known = !x.stale && (x.actual || []).length === 1 ? x.actual[0] : "", on = (x.actual || [])[0] === "true";
    const k = x.knock ? (appState.srv.knock || {}) : null, noSeq = k && !(k.enabled && k.hasSeq);
    const list = applies.filter(a => isOff(a.id) || !wantOff);
    const why = a => (isOff(a.id) ? (known === "false" ? "sunucuda zaten kapalı" : "") : noSeq ? "önce vuruş dizisini kaydedin" : "");
    const seq = !k ? "" : `<div class="set-have"><span class="small muted">Vuruş dizisi:</span>${noSeq ? "<b>kayıtlı değil</b>" : `<span class="mono">${esc(k.hint || "kayıtlı")}</span>`}
        <button class="btn sm" data-seqset>${noSeq ? "Diziyi gir…" : "Değiştir…"}</button>${noSeq ? "" : `<button class="btn sm" data-seqdrop${on ? ' disabled title="Sunucu hâlâ vuruş istiyor: önce Sunucuda kapat"' : ""}>${cur.dropAsked ? "Emin misiniz? Tekrar tıklayın" : "Diziyi sil"}</button>`}</div>${noSeq ? '<div class="small muted">Sunucuda zaten kuruluysa onun dizisini girin, sonra Sunucudan oku ile doğrulayın.</div>' : ""}`;
    // sunucuda KeyLab dışında ya da başka bilgisayardan kurulmuş 2FA: KeyLab kodu soracağını bilmeden giremez, bu yüzden önce işaretlenir, sonra okunur
    const have = x.twofa && !known && !(appState.srv.session || {}).twofa && x.readAction
      ? `<div class="set-have"><span class="small muted">Bu sunucuda iki adımlı giriş zaten var mı?</span><button class="btn sm" data-have2fa="${esc(x.readAction)}">Zaten kurdum</button></div>` : "";
    const adopt = wantOff && known === "true" && !dirty(x.var).length ? `<div><button class="btn sm" data-adopt="${esc(x.var)}">Açık kalsın, ayara işle</button></div>` : "";
    return `${have}${seq}<div class="app-btns set-racts">${saveBtn(x.var)}${actBtns(list, x.var, why)}</div>${flowHtml(list)}` +
      (wantOff && on ? '<div class="small set-warn"><span>İşareti kaldırmak sunucudakini kapatmaz: son okumada sunucuda açıktı. Kapatmak için</span> <b>Sunucuda kapat</b> <span>düğmesine basın.</span>' + adopt + "</div>" : "");
  }

  const say = (cls, text) => { const m = $("#set-msg"); m.className = "small " + cls; m.textContent = text; };
  const loadVars = async () => (await json(`/api/vars?server=${encodeURIComponent(cur.srv)}&package=${encodeURIComponent(cur.pkg)}`)).vars || [];

  async function open(pkg, card) {
    cur = { srv: appState.srvName, pkg, card, vars: [], ack: new Set(), closeAsked: false, dropAsked: false };
    const c = cardNow(pkgNow());
    if (!c) { cur = null; return; }
    $("#set-title").textContent = c.label; $("#set-sub").textContent = `Sunucu: ${cur.srv}`;
    $("#set-body").innerHTML = '<div class="small muted">yükleniyor…</div>'; put($("#set-reads"), ""); put($("#set-dirty"), ""); put($("#set-acts"), ""); say("", "");
    modal.classList.add("open");
    const mine = cur;
    try { const vars = await loadVars(); if (cur !== mine) return; cur.vars = vars; }
    catch (e) { if (cur === mine) $("#set-body").innerHTML = `<div class="notice danger"><span class="ico" aria-hidden="true">✕</span><div>Yüklenemedi: ${esc(e.message)}</div></div>`; return; }
    paintBody(c); paintLive();
  }

  // yeniden çizimde kaydedilmemiş değerler yerinde kalır
  const unsaved = () => dirty().map(el => [el.dataset.var, el.type === "checkbox" ? el.checked : el.value, el.dataset.unset]);
  function repaint(c, kept) {
    paintBody(c);
    for (const [name, v, unset] of kept) { const el = ctlOf(name); if (!el) continue; if (el.type === "checkbox") el.checked = v; else el.value = v; if (unset) el.dataset.unset = unset; }
    paintLive();
  }

  // varsayılana dön: değer kutuya yazılır; Kaydet satırı siler (paketin sonraki varsayılanı da geçerli olsun diye değer olarak yazılmaz)
  function toDefault(row) {
    const el = $("[data-var]", row), def = defOf(el);
    if (el.type === "checkbox") el.checked = def === "true"; else el.value = def;
    el.dispatchEvent(new Event("input", { bubbles: true }));
    el.dataset.unset = "1"; el.type === "checkbox" || el.type === "hidden" || el.focus();
  }

  // Bütün değişkenler penceresi kapandı: orada kaydedilenler burada da görünsün
  async function varsClosed() {
    const mine = cur;
    try { const vars = await loadVars(); if (cur !== mine) return; const kept = unsaved(); cur.vars = vars; const c = cardNow(pkgNow()); if (c) repaint(c, kept); }
    catch (e) { if (cur === mine) say("err", "✖ " + e.message); }
  }

  // Kaydet: değişen değerleri sırayla yazar. Boş bırakılan değer satırı siler (paket varsayılanı). Uyarı eşiği (409 needAck) ikinci tıklamayla onaylanır.
  // only: yalnız o ayar; diğer kutularda yazılmış ama kaydedilmemiş değer yerinde kalır.
  async function save(only) {
    const mine = cur;
    for (const el of dirty(only)) {
      const name = el.dataset.var, value = ctlValue(el), v = varOf(name);
      const action = value === "" || el.dataset.unset ? "unset" : "set";
      if (action === "unset" && !v.set) { if (el.type !== "checkbox") el.value = valueOf(v); continue; }
      let r, body;
      try {
        r = await fetch("/api/vars", { method: "POST", headers: { "X-Requested-With": "sshpocket" }, body: JSON.stringify({ server: cur.srv, package: cur.pkg, name, value, action, ack: cur.ack.has(name) }) });
        body = await r.json().catch(() => ({}));
      } catch (e) { if (cur === mine) say("err", `✖ ${name}: ${e.message}`); return false; }
      if (cur !== mine) return;
      if (!r.ok) {
        if (r.status === 409 && body.needAck) { cur.ack.add(name); say("warn", `⚠ ${el.getAttribute("aria-label")}: ${String(body.error).replace(/[.;\s]+$/, "")}. Yine de kaydetmek için tekrar tıklayın.`); }
        else say("err", `✖ ${name}: ${body.error || "kaydedilemedi"}`);
        const adv = el.closest(".set-adv"); if (adv) adv.open = true; // sorulan ayar kapalı bölümde kalmasın
        paintLive(); return false;
      }
      cur.ack.delete(name);
      if (action === "set") { v.value = value; v.set = true; } else { v.value = ""; v.set = false; delete el.dataset.unset; if (el.type !== "checkbox") el.value = valueOf(v); }
    }
    toast("Ayarlar kaydedildi (sunucu değişmedi)"); hooks.saved();
    try { const vars = await loadVars(); if (cur !== mine) return; cur.vars = vars; await hooks.reload(); } catch (e) { /* sonraki yenilemede toparlanır */ }
    if (cur !== mine) return;
    const c = cardNow(pkgNow());
    if (c) {
      repaint(c, unsaved()); say("ok", "✔ Kaydedildi. Sunucu değişmedi" + (rowsApart(c) ? "." : ": yazmak için Kur / Uygula."));
    }
    return true;
  }

  // Kur / Uygula / Yükselt: kaydedilmemiş değer varsa önce kaydeder (uyarı onayı gerekiyorsa durur), sonra zinciri açar
  async function chain(action, only, setting) {
    const mine = cur;
    if (dirty(only).length && !(await save(only))) return;
    if (cur !== mine) return;
    say("", ""); // "Kaydedildi, sunucu değişmedi" yazısı uygulama bittikten sonra kalmasın
    hooks.openChain(mine.srv, mine.pkg, action, setting);
  }

  // ayar kendi akışını bildirmişse kimliği (Kur o akışı koşar), yoksa boş (kartın akışı)
  const ownFlow = id => ((cardNow(pkgNow())?.rows.find(x => x.id === id)?.flow || []).length ? id : "");

  // Sunucuda kapat: istenen değer de "kapalı" olur (yoksa sonraki Kur yeniden açardı), sonra sunucudaki kapatma eylemi terminalde koşar
  function turnOff(action, name) {
    const el = ctlOf(name);
    if (el && el.type === "checkbox" && el.checked) { el.checked = false; cur.ack.clear(); paintLive(); }
    return chain(action, name);
  }

  // Zaten kurdum: sunucu "iki adımlı giriş" diye işaretlenir (kod terminalde sorulsun), ardından gerçek durum okunur; ayar ancak okuma "açık" derse işlenir
  async function haveTwoFA(read) {
    const mine = cur;
    try { await json("/api/server-session", { name: mine.srv, action: "twofa", enabled: true }); await hooks.reload(); }
    catch (e) { if (cur === mine) say("err", "✖ " + e.message); return; }
    if (cur === mine) { paintLive(); hooks.openCheck(mine.srv, mine.pkg, read); }
  }

  // sunucuda zaten açık olan ayar: istenen değer de "açık" yazılır, sunucuya dokunulmaz (riskli değer onayı yine istenir)
  function adoptOn(name) {
    const el = ctlOf(name);
    el.checked = true; paintLive();
    return save(name);
  }

  async function dropSeq() {
    const mine = cur;
    if (!cur.dropAsked) { cur.dropAsked = true; paintLive(); return; }
    cur.dropAsked = false;
    try { await json("/api/knock", { name: cur.srv, action: "disable" }); }
    catch (e) { if (cur === mine) { say("err", "✖ " + e.message); paintLive(); } return; }
    await hooks.reload();
    if (cur === mine) { paintLive(); say("ok", "✔ Dizi silindi; KeyLab artık vuruş göndermez."); }
  }

  const forceClose = () => { cur = null; modal.classList.remove("open", "behind"); };
  function close() {
    if (!cur) return forceClose();
    if (dirty().length && !cur.closeAsked) { cur.closeAsked = true; say("warn", "Kaydedilmemiş değişiklik var. Kapatmak için tekrar tıklayın."); return; }
    forceClose();
  }

  // sayfa yeniden çizildikçe (10 sn'lik tazeleme, iş bitişi) pencere de tazelenir
  function refresh() {
    if (!cur || !isOpen()) return;
    if (appState.srvName !== cur.srv || !cardNow(pkgNow())) return forceClose();
    if ($("#set-body [data-var]")) paintLive();
  }

  $("#set-x").addEventListener("click", close);
  $("#set-allvars").addEventListener("click", () => { if (cur) { cur.inVars = true; hooks.openVars(cur.srv, cur.pkg); } });
  $("#set-reads").addEventListener("click", e => {
    const b = e.target.closest("[data-check]");
    if (b && cur) hooks.openCheck(cur.srv, cur.pkg, b.dataset.action);
  });
  $("#set-acts").addEventListener("click", e => {
    if (!cur) return;
    const b = e.target.closest("[data-chain]"), s = e.target.closest("[data-save]");
    if (s) save(s.dataset.save); else if (b) chain(b.dataset.action);
  });
  $("#set-body").addEventListener("click", e => {
    if (!cur) return;
    const hit = sel => e.target.closest(sel), only = hit("[data-set]")?.querySelector("[data-var]")?.dataset.var;
    if (hit("[data-more]")) hit("[data-more]").setAttribute("aria-expanded", String(hit("[data-more]").classList.toggle("open")));
    else if (hit("[data-todef]")) toDefault(hit(".set-row"));
    else if (hit("[data-save]")) save(hit("[data-save]").dataset.save);
    else if (hit("[data-off]")) turnOff(hit("[data-off]").dataset.action, hit("[data-off]").dataset.off);
    else if (hit("[data-chain]")) chain(hit("[data-chain]").dataset.action, only, ownFlow(hit("[data-set]").dataset.set));
    else if (hit("[data-have2fa]")) haveTwoFA(hit("[data-have2fa]").dataset.have2fa);
    else if (hit("[data-adopt]")) adoptOn(hit("[data-adopt]").dataset.adopt);
    else if (hit("[data-seqset]")) hooks.openKnock(cur.srv);
    else if (hit("[data-seqdrop]")) dropSeq();
  });
  // başka bir pencere (onay, terminal, Python denetimi…) açıkken bu pencere gizlenir: iki pencere üst üste binmez
  const others = $$(".modal-back").filter(m => m !== modal);
  const covered = () => others.some(m => m.classList.contains("open"));
  const sync = () => {
    modal.classList.toggle("behind", isOpen() && covered());
    if (cur && cur.inVars && !covered()) { cur.inVars = false; varsClosed(); }
  };
  const obs = new MutationObserver(sync);
  others.forEach(m => obs.observe(m, { attributes: true, attributeFilter: ["class"] }));
  // yakalama aşaması: üstteki pencerenin Esc işleyicisi onu kapatmadan ÖNCE bakılır; Esc bu pencereye yalnız üstte pencere yokken ulaşır
  document.addEventListener("keydown", e => { if (e.key === "Escape" && isOpen() && !covered()) close(); }, true);

  return { cards, board, hasTiles, guestCards, guestLine, open, refresh };
}
