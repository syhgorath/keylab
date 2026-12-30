/* KeyLab — Sunucu sayfası: başlık düğmeleri, sekmeler, Özet (durum, Lynis, hazırlık), paket sekmesi (Lynis kahramanı, Son durum,
   değişken kartı, eylem kartları + süzgeç), yazılım kataloğu (`items`), adres düzenleme, port knocking bağlantısı, openServer.
   app.js'ten çıkarıldı (refaktör 5d), kod BİREBİR; dış bağlantılar hooks ile. Testler: go/webtest/server1-3.test.js + sayfa görüntüleri */
import { $, $$, t, esc, json, toast, ago, localTime, isOk } from "../lib/util.js";
import { appState } from "../state.js";
import { TAB_LABEL } from "../lib/labels.js";
import { OS_LABEL, osIcon } from "../lib/icons.js";
import { actionInfo, groupActions, DECK } from "../lib/actions.js";
import { chart } from "./lynis.js";
import { copySsh } from "./copyssh.js";
import { initKnock } from "./knock.js";
import { initRollback, rollbackLine, rollbackOn } from "./rollback.js";
import { logsLine } from "./srvlogs.js";
import { initPkgSettings, cardsOf, hasKeySection } from "./pkgsettings.js";

// hooks: { openRun, openWrite, openTerm — iş penceresi; openVars, varCur — değişken penceresi; openDlg, closeDlg — ortak pencere;
//          openTask(sunucu, görev, ipucu?, ek alanlar?) — hazırlık görevi; openCtx(x, y, ad) — sunucu bağlam menüsü; showView, load, renderSrvTree, setHash, stateText;
//          logs, lynis — Günlükler/Lynis sayfası API'leri }
//   →  { openServer, renderServer, goLogs, goLynis, openEditAddr, resetCatalog }
export function initServer(hooks) {
  const { openRun, openWrite, openTerm, openChain, openCheck, openSecret, openVars, varCur, openDlg, closeDlg, openTask, openCtx, showView, load, renderSrvTree, setHash, stateText, logs, lynis, srvlogs } = hooks;

  const TAB_ORDER = ["linux-hardening", "utility", "kurulum"];

  const effectBadges = a => {
    const e = a.effects || [], out = [];
    if (!e.length) out.push('<span class="badge ok">salt okunur</span>');
    if (e.includes("installs-package")) out.push('<span class="badge warn">paket kurar</span>');
    if (e.includes("changes-config")) out.push('<span class="badge warn">yapılandırmayı değiştirir</span>');
    if (e.includes("destructive")) out.push('<span class="badge danger">yıkıcı</span>');
    if (a.requiresSudo) out.push('<span class="badge plain">sudo gerekir</span>');
    if (a.confirm === "yes-no") out.push('<span class="badge plain">e/h onayı</span>');
    if (a.confirm === "type-server-name") out.push('<span class="badge info">sunucu adıyla onay</span>');
    return out.join("");
  };

  const openWarns = new Set(); // açılmış listeler (uyarılar "paket|eylem", grup adımları "paket#grup"): 10 sn'lik tazelemede kapanmasın
  // step: grup kartının içindeki adım (rozetlerin tamamı ayrıntıda, açıkta yalnız türü); yoksa kendi başına kart
  function actionCard(a, pkg, step = false) {
    const byId = id => pkg.actions.find(x => x.id === id);
    const req = (a.prereqs || []).map(q => {
      if (q.ok) return `<span class="ok">✔ ${esc(q.action)}</span> <span class="muted">${Math.max(1, Math.round(q.ageSec / 60))} dk önce · ${Math.max(0, 30 - Math.round(q.ageSec / 60))} dk daha geçerli</span>`;
      if (q.result === "ok") return `<span class="warn">⏱ ${esc(q.action)} eski</span> <span class="muted">(30 dk'yı aştı; yeniden çalıştırın)</span>`;
      if (q.result) return `<span class="danger">✖ ${esc(q.action)} başarısız</span>`;
      return `<span class="warn">${esc(q.action)} henüz çalışmadı</span>`;
    });
    const keys = a.keys ? Object.entries(a.keys).map(([k, v]) => `<span class="chip">${esc(k)}=${esc(v)}</span>`).join("") : "";
    const changed = (a.effects || []).length > 0;
    const newer = !changed && a.lastTime && pkg.actions.some(x => (x.effects || []).length > 0 && x.lastTime && Date.parse(x.lastTime) > Date.parse(a.lastTime));
    const stale = newer ? '<span class="badge warn stale" title="Bu sonuçtan sonra bu sunucuda değişiklik yapan bir eylem çalıştı; değerler güncel olmayabilir. Eylemi yeniden çalıştırınca yenilenir.">güncel olmayabilir</span>' : "";
    const last = a.lastResult
      ? `${a.lastResult === "ok" ? '<span class="res ok">✔ başarılı</span>' : '<span class="res fail">✖ başarısız</span>'} <span class="muted" title="${esc(localTime(a.lastTime))}">${esc(ago(a.lastTime))} önce</span>`
      : (a.lastTime ? `<span class="muted" title="${esc(localTime(a.lastTime))}">${esc(ago(a.lastTime))} önce</span>` : '<span class="muted">bu sunucuda henüz çalışmadı</span>');
    // uyarıların tamamı açılır listede; sunucuyu değiştiren eylemde ilk uyarı kart kapalıyken de (en çok 3 satır) görünür
    const w = a.warnings || [], cat = actCat(a), key = `${pkg.id}|${a.id}`;
    const count = w.length ? `${w.length} ${cat === "read" ? "not" : "uyarı"}` : "";
    const first = w.length && cat !== "read" ? `<p class="app-desc act-warn">⚠ ${esc(w[0])}</p>` : "";
    const warn = first + (step || w.length ? `<details class="act-more" data-warnkey="${esc(key)}"${openWarns.has(key) ? " open" : ""}><summary class="small muted">${step ? `<span>Ayrıntılar</span>${count ? ` <span>${count}</span>` : ""}` : count}</summary>${step ? `<div class="set-badges">${effectBadges(a)}</div>` : ""}${w.length ? `<ul>${w.map(x => `<li>${esc(x)}</li>`).join("")}</ul>` : ""}</details>` : "");
    const { icon, label, tip } = actionInfo(pkg.id, a.id, cat), tipId = `tip-${esc(pkg.id)}-${esc(a.id)}`;
    const e = a.effects || [], kind = cat === "read" ? '<span class="badge ok">salt okunur</span>' : cat === "danger" ? '<span class="badge danger">yıkıcı</span>' : e.includes("changes-config") ? '<span class="badge warn">değiştirir</span>' : '<span class="badge warn">paket kurar</span>';
    return `<div class="${step ? "act-step" : "card app-card"} act act-card r-${cat}" data-cat="${cat}"><div class="app-top act-head">
        <span class="app-ico act-ico"${tip ? ` tabindex="0" role="img" aria-label="${esc(label)}" aria-describedby="${tipId}"` : ' aria-hidden="true"'}>${icon}</span>
        <div class="app-titles"><div class="act-title">${label ? `<b>${esc(label)}</b> ` : ""}<span class="act-name">${esc(a.id)}</span></div><div class="set-badges">${step ? kind : effectBadges(a)}${stale}</div></div>
        ${tip ? `<div class="act-tip" role="tooltip" id="${tipId}">${esc(tip)}</div>` : ""}</div>
      ${warn}${keys ? `<div class="chips">${keys}</div>` : ""}
      <div class="app-foot act-foot"><span>${last}</span>${req.length ? `<span>· önkoşul: ${req.join(", ")}</span>` : ""}<span class="grow"></span>
        ${a.review ? `<button class="btn sm primary" data-review="${esc(pkg.id)}|${esc(a.id)}" title="Önce önizleme koşar; sonuca bakıp terminalde e yazarsanız uygulanır (Enter: hayır)">Önizle ve uygula</button>` : ""}
        ${a.runnable ? `<button class="btn sm primary" data-run="${esc(pkg.id)}|${esc(a.id)}">Çalıştır</button>` : a.write ? (a.destructive ? `<button class="btn sm dangerbtn" data-write="${esc(pkg.id)}|${esc(a.id)}" title="YIKICI: geri alınamayabilir; terminalde sunucu adını yazmanız istenir">Yıkıcı eylem…</button>` : `<button class="btn sm warnbtn" data-write="${esc(pkg.id)}|${esc(a.id)}" title="Gerçek sunucuya yazar; onay terminalde sorulur">Onayla ve çalıştır…</button>`) : a.terminal ? `<button class="btn sm" data-term="${esc(pkg.id)}|${esc(a.id)}" title="Sudo parolası gerekir; gömülü terminalde yazarsınız">Terminal'de çalıştır</button>` : a.review ? "" : `<span class="small muted sj-45fcdd">${esc(a.reason || "")}</span>${step ? '<button class="btn sm" disabled>Çalıştır</button>' : ""}`}</div></div>`;
  }

  // kart tuşu: tek tık eylemi terminalde açar (onay orada sorulur); ayrıntı ipucunda. Çalıştırılamayan tuş soluktur, basınca nedenini söyler.
  function deckKey(a, p) {
    const d = DECK[a.id] || {}, cat = actCat(a), info = actionInfo(p.id, a.id, cat), label = d.label || info.label || a.id, w = a.warnings || [], tipId = `deck-${esc(p.id)}-${esc(a.id)}`;
    const attr = a.review ? `data-review="${esc(p.id)}|${esc(a.id)}"` : actBtnAttr(a, p), why = attr ? "" : a.reason || "şimdi çalıştırılamaz";
    // önizleme, uygulama için 30 dk geçerlidir: süresi geçtiyse tuş "eski" der
    const old = a.lastResult === "ok" && p.actions.some(x => (x.prereqs || []).some(q => q.action === a.id && !q.ok));
    const [st, sub] = !a.lastTime ? ["none", d.none || "yapılmadı"] : a.lastResult === "fail" ? ["fail", "başarısız"] : old ? ["old", "eski"] : ["ok", ago(a.lastTime) + (ago(a.lastTime) === "şimdi" ? "" : " önce")];
    const last = a.lastTime ? `<span title="${esc(localTime(a.lastTime))}">${a.lastResult === "fail" ? "✖ başarısız" : "✔ başarılı"}</span> <span>${esc(ago(a.lastTime))} önce</span>` : "<span>bu sunucuda henüz çalışmadı</span>";
    return `<button type="button" class="deck-key r-${cat}" data-st="${st}" ${attr || `aria-disabled="true" data-why="${esc(why)}"`} aria-describedby="${tipId}">
        <span class="deck-dot" aria-hidden="true"></span><span class="deck-ico">${d.icon || info.icon}</span><span class="deck-label">${esc(label)}</span><span class="deck-sub">${esc(sub)}</span></button>
      <div class="act-tip deck-tip" role="tooltip" id="${tipId}"><div class="deck-tiphead"><b>${esc(info.label || a.id)}</b> <span class="mono">${esc(a.id)}</span></div><div class="set-badges">${effectBadges(a)}</div>
        ${info.tip ? `<p>${esc(info.tip)}</p>` : ""}${w.length && cat !== "read" ? `<p>⚠ ${esc(w[0])}</p>` : ""}${why ? `<p class="deck-why">${esc(why)}</p>` : ""}<div class="deck-last">${last}</div></div>`;
  }

  // tuşlu kartın sağ üstündeki tek cümlelik durum: son tuşlardan "Uygula"nın hazır olup olmadığı
  function deckState(g, p) {
    const a = g.deck.find(x => (x.requires || []).length || (x.prereqs || []).length);
    const [cls, text] = g.rollback && rollbackOn(p) ? ["warn", "geri alma sayacı çalışıyor"] : !a ? ["", ""] : (a.missingVars || []).length ? ["danger", "gerekli değer eksik"]
      : (a.prereqs || []).some(q => !q.ok) ? ["warn", (a.prereqs || []).some(q => !q.ok && q.result === "ok") ? "önizleme eski" : "önce önizleme"] : ["ok", g.ready || "uygulamaya hazır"];
    return text ? `<span class="badge ${cls}">${text}</span>` : "";
  }

  // birlikte kullanılan eylemlerin tek kartı (js/lib/actions.js GROUPS): tuş sırası + kapalı ayrıntılar; tuşu olmayan grup tek satır
  function groupCard(g, p) {
    const key = `${p.id}#${g.id}`, deck = g.deck.length > 1;
    const head = `<span class="app-ico" aria-hidden="true">${g.icon}</span>`, count = `<span class="muted">${g.steps.length} adım</span>`;
    return `<section class="card grp${deck ? "" : " slim"}" data-group="${esc(g.id)}" aria-label="${esc(g.label)}">
      ${deck ? `<div class="grp-head">${head}<div class="app-titles"><b>${esc(g.label)}</b><p class="app-desc">${esc(g.desc)}</p></div>${deckState(g, p)}</div>${g.rollback ? rollbackLine(p) : ""}<div class="deck">${g.deck.map(a => deckKey(a, p)).join("")}</div>` : ""}
      <details class="grp-more" data-warnkey="${esc(key)}"${openWarns.has(key) ? " open" : ""}><summary class="small">${deck ? `<span>Ayrıntılar ve bütün adımlar</span>` : `${head}<b>${esc(g.label)}</b>`}<span class="grow"></span>${count}</summary>
        ${deck ? "" : `<p class="app-desc">${esc(g.desc)}</p>`}<div class="grp-steps">${g.steps.map(a => actionCard(a, p, true)).join("")}</div></details></section>`;
  }

  // paketin bu sunucudaki değişkenleri (salt okunur): ayarlı olanlar ve eylemlerin zorunlu kıldıkları
  // paket sayfasının altındaki ince satır: başlık hep görünür, içerik tıklayınca açılır
  const slimCard = (cls, key, icon, title, side, body) => `<details class="card grp slim ${cls}" data-warnkey="${esc(key)}"${openWarns.has(key) ? " open" : ""}><summary class="small"><span class="app-ico" aria-hidden="true">${icon}</span><b>${title}</b><span class="grow"></span>${side}</summary><div class="slim-body">${body}</div></details>`;

  function varsCard(p, slim = false) {
    const vs = p.vars || [], miss = vs.filter(v => v.needed && !v.set).length, edit = `<button class="btn sm" data-vars="${esc(p.id)}">Düzenle…</button>`;
    const side = miss ? `<span class="badge danger">${miss} eksik</span>` : `<span class="muted">${vs.length ? `${vs.length} ayarlı/gerekli` : "ayarlı değişken yok"}</span>`;
    const card = (hint, body, foot) => slim ? slimCard("vars-card", p.id + "@vars", "🎛️", "Değişkenler", side + edit, `<p class="app-desc">${hint}</p>${body}<p class="small muted">${foot}</p>`) : `<div class="card app-card vars-card"><div class="app-top"><div class="app-ico" aria-hidden="true">🎛️</div><div class="app-titles"><div class="app-title"><span>Değişkenler</span></div><p class="app-desc">${hint}</p></div></div>
      ${body}<div class="app-foot"><span class="small muted">${foot}</span><div class="app-btns">${edit}</div></div></div>`;
    if (!vs.length) return card("bu sunucuda ayarlı değişken yok", "", "Hiç değişken ayarlanmamış; paket varsayılanlarıyla çalışır. <b>Düzenle…</b> ile tüm değişkenleri görüp ayarlayabilirsiniz.");
    const row = v => {
      const shown = v.set ? v.value : v.default;
      const state = v.set ? '<span class="badge ok">ayarlı</span>' : v.needed ? '<span class="badge danger">eksik · gerekli</span>' : '<span class="badge plain">varsayılan</span>';
      const full = v.description || "", desc = full.length > 150 ? full.slice(0, 150).replace(/\s+\S*$/, "") + "…" : full;
      return `<div class="urow sj-ca7706"><div><div class="mono small sj-eed0f8">${esc(v.name)}</div><div>${state}${v.needed && v.set ? ' <span class="badge plain">gerekli</span>' : ""}</div></div>
        <div><span class="chip">${esc(shown) || "(boş)"}</span></div><div class="small muted" title="${esc(full)}">${esc(desc)}</div></div>`;
    };
    return card(`bu sunucu için · ${vs.length} ayarlı/gerekli`, `<div class="vars-rows">${vs.map(row).join("")}</div>`, "Eylemler bu değişkenlerle çalışır. Tüm değişkenleri görmek ve değiştirmek için <b>Düzenle…</b>.");
  }

  /* ---------------- Sunucu özeti ---------------- */
  // başlıktaki durum ile Özet kartındaki rozet aynı rengi ve aynı yazıyı (stateText) kullanır
  const stateCls = s => (!s.valid ? "warn" : !s.checked ? "plain" : s.up ? "ok" : s.knock || s.conn === "refused" ? "warn" : "danger");
  const COPY_ICON = '<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15V6a2 2 0 0 1 2-2h9"/></svg>';
  const GAUGE_PATH = "M18 2.0845 a 15.9155 15.9155 0 0 1 0 31.831 a 15.9155 15.9155 0 0 1 0 -31.831";
  const gauge = score => { const v = Math.max(0, Math.min(100, score)), c = v >= 80 ? "ok" : v >= 60 ? "warn" : "danger"; return `<div class="gauge ${c}"><svg viewBox="0 0 36 36" aria-hidden="true"><path class="g-bg" stroke-width="3" fill="none" d="${GAUGE_PATH}"/><path class="g-fg" stroke-dasharray="${v}, 100" stroke-width="3.2" stroke-linecap="round" fill="none" d="${GAUGE_PATH}"/></svg><div class="g-num"><b>${v}</b><span>/100</span></div></div>`; };

  // Bağlantı hazırlığı satırı: st = ok | warn | todo | idle (ok dışında adım numarası görünür)
  const prepRow = (n, st, title, badge, desc, btn) => `<div class="prep-row"><div class="prep-dot ${st}" aria-hidden="true">${st === "ok" ? "✓" : st === "warn" ? "!" : n}</div><div class="prep-txt"><div class="prep-title">${title}${badge ? ` <span class="prep-badge ${st}">${badge}</span>` : ""}</div><div class="small muted">${desc}</div></div>${btn || ""}</div>`;

  // iki adımlı giriş anahtarı ve (knock ya da 2FA isteyen sunucuda) ortak oturumun durumu
  function sessionRows(s) {
    const x = appState.srv && appState.srv.session;
    if (!x || !x.supported) return [];
    const off = s.valid ? "" : "disabled";
    const rows = [prepRow(6, x.twofa ? "ok" : "idle", "İki adımlı giriş (2FA)", x.twofa ? "açık" : "", x.twofa ? "Sunucu girişte doğrulama kodu istiyor: kodu ortak oturum açılırken terminalde bir kez yazarsınız." : "Sunucu SSH girişinde doğrulama kodu istiyorsa açın. Bu yalnız KeyLab'ın davranışını değiştirir; sunucuda 2FA kurmaz.", `<button class="btn sm" data-twofa="${x.twofa ? "0" : "1"}" ${off}>${x.twofa ? "Kapat" : "Aç"}</button>`)];
    if (x.needed) rows.push(prepRow(7, x.active ? "ok" : "idle", "Ortak oturum", x.active ? "açık" : "", x.active ? `Eylemler ve terminal bu oturumdan geçer. ${x.idleMin} dakika boşta kalınca ya da KeyLab kapanınca kapanır.` : `Bir kez giriş yapılır; ${x.idleMin} dakika boşta kalana dek eylemler aynı oturumdan geçer. İlk eylemde kendiliğinden de açılır.`, x.active ? `<button class="btn sm" data-session="close">Oturumu kapat</button>` : `<button class="btn sm" data-session="open" ${off}>Oturum aç</button>`));
    return rows;
  }
  async function sessionPost(body) {
    const name = appState.srvName;
    try { await json("/api/server-session", { name, ...body }); await reloadServer(); }
    catch (e) { toast("Hata: " + e.message); }
  }

  function renderOzet(s, pk) {
    const k = (appState.srv && appState.srv.knock) || {}, pr = (appState.srv && appState.srv.prep) || {};
    const knockOn = !!k.enabled;
    // MİSAFİR MOD (USB): Keychain kullanılmaz → "Keychain parolası" adımı yerine şifreli kasa yönlendirmesi; knock dizisi saklanamaz (bkz. Ayarlar > Bu Mac'te Keychain)
    const guest = !!appState.guest, inVault = (appState.vaultStored || []).includes(appState.srvName), useVault = guest || inVault;
    // adım durumları (yalnızca bu bilgisayarda bilinenler; "sunucuya gönderildi mi" bağlanmadan bilinemez)
    const steps = [
      ["keygen", s.hasKey ? "ok" : "todo"],
      ["sshadd", !s.hasKey ? "idle" : pr.agent ? "ok" : "todo"],
      useVault ? ["vault", !s.hasKey ? "idle" : inVault ? "ok" : "idle"] : ["keychain", !s.hasKey ? "idle" : pr.passphrase ? "ok" : "todo"],
      ...(knockOn ? [["knock", k.hasSeq ? "ok" : "warn"]] : []),
    ];
    const done = steps.filter(x => x[1] === "ok").length;
    const keyPkg = s.valid && pk.find(p => cardsOf(p).some(c => hasKeySection(p.id, c.id)));
    const btn = (task, label) => `<button class="btn sm" data-task="${task}" ${s.valid ? "" : "disabled"}>${label}</button>`;
    const prep = [
      prepRow(1, s.hasKey ? "ok" : "todo", "SSH anahtarı", s.hasKey ? "var" : "", s.hasKey ? "Eylemler ve terminal bu anahtarla bağlanır." : "Yeni bir ed25519 anahtarı üretir (var olan anahtarın üzerine yazılmaz).", (s.hasKey ? "" : btn("keygen", "Anahtar üret")) + (keyPkg ? ` <button class="btn sm" data-setopen="ssh" data-setpkg="${esc(keyPkg.id)}">${s.hasKey ? "Değiştir…" : "Var olanı kullan…"}</button>` : "")),
      prepRow(2, "idle", "Anahtarı sunucuya gönder", "", 'Genel anahtarı sunucudaki <span class="mono">authorized_keys</span> dosyasına ekler (ssh-copy-id). Sunucuda olup olmadığı bağlanmadan bilinemez.', s.hasKey ? btn("keycopy", "Gönder…") : ""),
      prepRow(3, steps[1][1], "ssh-agent'a ekle", pr.agent ? "ajanda" : "", guest ? t("srv_sshadd_guest", "Eylemlerin parola sormadan bağlanması için anahtarı bu oturumun özel ajanına yükler. Passphrase terminalde sorulur; şifreli kasaya eklediyseniz açılışta kendiliğinden yüklenir.") : "Eylemlerin parola sormadan bağlanması için anahtarı ajana yükler (macOS Keychain).", s.hasKey ? btn("sshadd", pr.agent ? "Yeniden ekle…" : "Ekle…") : ""),
      useVault
        ? prepRow(4, steps[2][1], t("srv_vault_title", "Passphrase (şifreli kasa)"), inVault ? t("srv_vault_in", "kasada kayıtlı") : "", guest ? t("srv_vault_desc", "Misafir (USB) modda Keychain kullanılmaz. Passphrase'i şifreli kasaya ekleyin: açılışta ana parolayı yazınca anahtar kendiliğinden ajana yüklenir. Keychain'i kendi güvendiğiniz Mac'inizde Ayarlar > Bu Mac'te Keychain ile açabilirsiniz.") : t("srv_vault_desc_kc", "Passphrase şifreli kasada; açılışta ana parolayı yazınca anahtar ajana yüklenir."), `<button class="btn sm" data-go-vault>${esc(t("srv_vault_go", "Kasaya git"))}</button>`)
        : prepRow(4, steps[2][1], "Keychain parolası", pr.passphrase ? "bu Mac'te kayıtlı" : "", "Anahtarın passphrase'ini Keychain'e kaydeder, günceller ya da siler (parolasız anahtarda gerekmez).", s.hasKey ? btn("keychain", "Ayarla…") : ""),
      prepRow(5, knockOn ? (k.hasSeq ? "ok" : "warn") : "idle", "Port knocking", knockOn ? (k.hasSeq ? esc(k.hint || "dizi kayıtlı") : "bu Mac'te dizi yok") : "", knockOn ? (k.hasSeq ? `Açık · ${esc(k.proto)}, ${esc(k.delay)} ms. Bağlanmadan önce otomatik gönderilir.${guest ? " " + esc(t("srv_knock_guest_in", "Dizi şifreli kasada tutulur; kasa açıkken kullanılır.")) : ""}` : guest ? esc(t("srv_knock_guest_missing", "Knock açık ama dizi şifreli kasada yok; yeniden girin (kasa açık olmalı).")) : "Knock açık ama dizi bu bilgisayarın Keychain'inde yok; yeniden girin.") : guest ? esc(t("srv_knock_guest", "Sunucu SSH portunu knock dizisiyle açıyorsa (isteğe bağlı). Misafir (USB) modda dizi Keychain'e değil şifreli kasaya kaydedilir; önce Ayarlar > Şifreli kasa'dan kasayı oluşturun.")) : "Sunucu SSH portunu knock dizisiyle açıyorsa (isteğe bağlı).", btn("knock", knockOn ? "Değiştir…" : "Ayarla…")),
      ...sessionRows(s),
    ].join("");
    const test = pk.some(p => p.id === "utility") ? `<div class="prep-test"><div class="prep-dot test" aria-hidden="true">⚡</div><div class="prep-txt"><div class="prep-title">Bağlantıyı dene</div><div class="small muted">Salt okunur <span class="mono">utility durum</span> çalıştırır: ssh bağlantısı, platform ve saat denetlenir.</div></div><button class="btn primary" data-test ${s.valid && s.hasKey ? "" : "disabled"}>Dene ve doğrula</button></div>` : "";

    const st = [stateCls(s), stateText(s)];
    const kvr = (a, b) => `<div class="kv"><span class="muted">${a}</span><span>${b}</span></div>`;
    const l = s.lynis;
    const pkgRows = pk.map(p => `<div class="mini-row"><div class="mini-txt"><div class="mini-title" title="${esc(p.name || p.id)}">${esc(p.name || p.id)}</div><div class="small muted mono">v${esc(p.version)}</div></div><button class="btn sm" data-goto="${esc(p.id)}">Aç</button></div>`).join("") || '<div class="small muted">Bu sunucu için paket yok.</div>';
    const rec = (s.recent || []).slice(0, 4).map(a => `<div class="feed-row ${isOk(a.result) ? "ok" : "fail"}"><div class="feed-top small muted"><span class="mono">${esc(a.package)} ${esc(a.version)}</span><span title="${esc(localTime(a.time))}">${esc(ago(a.time))} önce</span></div><div class="feed-msg">${isOk(a.result) ? "✓" : "✖"} ${esc(a.action)}</div></div>`).join("") || '<div class="small muted">Henüz işlem yok.</div>';

    $("#srv-body").innerHTML = `<div class="ozet4">
      <div class="card oz-card"><div class="oz-top"><span class="oz-title">Durum &amp; ağ</span><span class="badge ${st[0]}">${esc(st[1])}</span></div>
        <div class="oz-body">${kvr("Sistem", esc((OS_LABEL[s.os] || "Linux") + (s.platform ? " · " + s.platform : "")))}${kvr("SSH anahtarı", s.hasKey ? '<span class="badge ok">var</span>' : '<span class="badge warn">yok</span>')}${kvr("Port knocking", !k.enabled ? '<span class="muted">kapalı</span>' : k.hasSeq ? `açık · ${esc(k.proto)}` : '<span class="sj-81fa6c">açık · dizi yok</span>')}</div>
        <div class="oz-foot">Durum TCP bağlantı denemesiyle ölçülür${s.knock ? "; knock'lı sunucuya ayrıca ping atılır" : ""}; sunucuya giriş yapılmaz.</div></div>
      <div class="card oz-card"><div class="oz-top"><span class="oz-title">Sertleştirme</span><span class="oz-tag">Lynis</span></div>
        <div class="oz-body">${l ? `<div class="gauge-row">${gauge(l.score)}<div class="gauge-info"><div class="small muted">100 üzerinden</div><div class="gauge-badges"><span class="badge ${l.warnings ? "warn" : "ok"}">${l.warnings} uyarı</span><span class="badge info">${l.suggestions} öneri</span></div></div></div>` : '<div class="small muted">Bu sunucu için ölçüm yok. linux-hardening <span class="mono">audit</span> eylemi çalıştırılınca skor burada görünür.</div>'}</div>
        <div class="oz-foot oz-foot-row"><span>${l ? "Ölçüm: " + esc((l.date || "").slice(0, 10)) + (auditStale(s) ? ' <span class="stale-flag" title="Son ölçümden sonra sertleştirme uygulandı; yeniden denetleyin">⚠ güncel değil</span>' : "") : ""}</span>${l ? '<button class="link" data-go-lynis>Raporu gör →</button>' : '<button class="link" data-goto="linux-hardening">Hardening →</button>'}</div></div>
      <div class="card oz-card"><div class="oz-top"><span class="oz-title">Paketler</span><span class="oz-tag">bu USB'de</span></div><div class="oz-body">${pkgRows}</div></div>
      <div class="card oz-card"><div class="oz-top"><span class="oz-title">Son işlemler</span></div><div class="oz-body">${rec}</div>
        <div class="oz-foot oz-foot-row">${appState.srv.logs ? `<button class="link" data-go-srvlogs>${logsLine(appState.srv.logs)}</button>` : "<span></span>"}<button class="link" data-go-logs>Bu sunucunun günlükleri →</button></div></div>
    </div>
    <div class="card prep-card"><div class="prep-head"><div><h2>Bağlantı hazırlığı</h2><div class="small muted">Her adım isteğe bağlıdır ve yeniden yapılabilir.</div></div><span class="prep-count" title="${useVault ? "Anahtar, ajan ve şifreli kasadaki passphrase" : "Anahtar, ajan, Keychain parolası"}${knockOn ? " ve knock" : ""} sayılır; ssh-copy-id sayılmaz">${done}/${steps.length} adım hazır</span></div>
      <div class="prep-list">${prep}${test}</div></div>`;

    $$("#srv-body [data-goto]").forEach(b => b.addEventListener("click", () => { appState.srvTab = b.dataset.goto; history.replaceState(null, "", `#s=${encodeURIComponent(appState.srvName)}&p=${encodeURIComponent(appState.srvTab)}`); renderServer(); }));
    $("#srv-body [data-go-vault]")?.addEventListener("click", () => window.dispatchEvent(new CustomEvent("keylab:vaultopen")));
    $("#srv-body [data-go-logs]")?.addEventListener("click", () => goLogs(appState.srvName));
    $("#srv-body [data-go-srvlogs]")?.addEventListener("click", () => srvlogs.go(appState.srvName));
    $("#srv-body [data-go-lynis]")?.addEventListener("click", () => goLynis(appState.srvName, s.lynis && s.lynis.warnings > 0 ? "uyari" : "all"));
    $$("#srv-body [data-task]").forEach(b => b.addEventListener("click", () => (b.dataset.task === "knock" ? openKnock(appState.srvName) : openTask(appState.srvName, b.dataset.task))));
    $$("#srv-body .prep-list [data-setopen]").forEach(b => b.addEventListener("click", () => pkgSettings.open(b.dataset.setpkg, b.dataset.setopen)));
    $("#srv-body [data-test]")?.addEventListener("click", () => openRun(appState.srvName, "utility", "durum"));
    $("#srv-body [data-twofa]")?.addEventListener("click", e => sessionPost({ action: "twofa", enabled: e.currentTarget.dataset.twofa === "1" }));
    $("#srv-body [data-session]")?.addEventListener("click", async e => {
      if (e.currentTarget.dataset.session === "close") return sessionPost({ action: "close" });
      const r = await window.KeyLabTerminal.openShared(appState.srvName);
      if (!r.ok) toast("Oturum açılamadı: " + r.error);
    });
  }

  /* ---------------- Süzgeçli geçişler ve bağlantı bilgisi ---------------- */
  // Günlükler sayfasını yalnızca bu sunucunun günlükleri süzülmüş olarak aç.
  const goLogs = server => logs.go(server);
  // Lynis sayfasını bu sunucu seçili ve (verilmişse) bulgu türü süzülmüş olarak aç.
  const goLynis = (server, kind) => lynis.go(server, kind);

  async function openEditAddr(name) {
    let cur;
    try { cur = (await json("/api/server?name=" + encodeURIComponent(name))).server; }
    catch (e) { toast("Okunamadı: " + e.message); return; }
    openDlg({
      title: "Bağlantı bilgilerini düzenle", sub: name,
      body: `<p class="small muted sj-249d01">Adres, kullanıcı ya da port değişince SSH anahtarı, Keychain parolası ve knock ayarları <b>aynen kalır</b> (sunucu adına bağlıdır). Adres değiştiyse sunucunun parmak izi ilk bağlantıda yeniden sorulabilir.</p>
        <div class="field"><label for="ea-host">Adres (IP ya da sunucu adı)</label><input id="ea-host" autocomplete="off" spellcheck="false" autocapitalize="off" value="${esc(cur.host || "")}"></div>
        <div class="row-flex sj-aba5aa">
          <div class="field sj-eb6218"><label for="ea-user">Kullanıcı</label><input id="ea-user" autocomplete="off" spellcheck="false" autocapitalize="off" value="${esc(cur.user || "")}"></div>
          <div class="field"><label for="ea-port">Port</label><input class="sj-607468" id="ea-port" type="number" min="1" max="65535" inputmode="numeric" value="${esc(cur.port || "22")}"></div></div>`,
      ok: "Kaydet",
      onOk: async () => {
        const host = $("#ea-host").value.trim(), user = $("#ea-user").value.trim(), port = $("#ea-port").value.trim() || "22";
        if (host === (cur.host || "") && user === (cur.user || "") && port === (cur.port || "22")) { $("#dlg-err").textContent = "Değişiklik yok."; return; }
        $("#dlg-ok").disabled = true;
        try { await json("/api/server-edit", { name, host, user, port }); }
        catch (e) { $("#dlg-ok").disabled = false; $("#dlg-err").textContent = "✖ " + e.message; return; }
        closeDlg(); toast("Bağlantı bilgileri güncellendi"); await load(); await reloadServer();
      },
    });
    ["#ea-host", "#ea-user", "#ea-port"].forEach(id => $(id).addEventListener("keydown", e => { if (e.key === "Enter") $("#dlg-ok").click(); }));
    setTimeout(() => { const i = $("#ea-host"); i.focus(); i.select(); }, 50);
  }

  /* ---------------- Port knocking formu (js/ui/knock.js) ---------------- */
  async function reloadServer() {
    if (!appState.srvName) return;
    try { appState.srv = await json("/api/server?name=" + encodeURIComponent(appState.srvName)); if (appState.view === "server") renderServer(); } catch (e) { /* sonraki otomatik yenileme alır */ }
  }
  const knock = initKnock({ openDlg, closeDlg, reloadServer });
  const openKnock = knock.open;
  // paket ayar kartları ve ayar penceresi (js/ui/pkgsettings.js)
  const pkgSettings = initPkgSettings({ installedOf: (p, id) => installedOf(p, id), openChain, openCheck, openKnock, openTask, openVars, reload: reloadServer, saved: () => { catSrv = ""; window.KeyLabCompare?.invalidate(); } });

  const rollback = initRollback({ openAction: openWrite });

  /* ---------------- Paket sayfası (Hardening / Utility / Kurulum) ---------------- */
  let actFilter = "all";
  // eylem kategorisi manifestteki etkilerden türetilir: yıkıcı > değiştirir > salt okunur
  const actCat = a => ((a.effects || []).includes("destructive") || a.destructive ? "danger" : (a.effects || []).length > 0 ? "change" : "read");
  const ACT_CATS = [["all", "Tümü"], ["read", "Salt okunur"], ["change", "Değiştirir"], ["danger", "Yıkıcı"]];
  // "Yeniden denetle" gibi kısayol düğmeleri, eylem kartındaki düğmeyle aynı işleyiciyi kullanır
  function actBtnAttr(a, pkg) { const id = `${esc(pkg.id)}|${esc(a.id)}`; return a.runnable ? `data-run="${id}"` : a.write ? `data-write="${id}"` : a.terminal ? `data-term="${id}"` : ""; }

  // Son başarılı `apply`, son Lynis ölçümünden SONRA ise ölçüm eskidir (skor/bulgular yeni durumu yansıtmaz).
  // Yalnız son 8 işlem bilinir (components.log); daha eski bir apply ancak sonraki bir audit ile birlikte düşer.
  function auditStale(s) {
    const l = s.lynis; if (!l || !l.date) return null;
    const t0 = Date.parse(l.date); if (isNaN(t0)) return null;
    return (s.recent || []).find(a => a.package === "linux-hardening" && a.action === "apply" && isOk(a.result) && Date.parse(a.time) > t0 + 60000) || null;
  }
  function lynisHero(s, p) {
    const l = s.lynis, au = p.actions.find(a => a.id === "audit"), attr = au ? actBtnAttr(au, p) : "";
    const btn = attr ? `<button class="btn" ${attr}>${l ? "Yeniden denetle" : "Denetim çalıştır"}</button>` : "";
    if (!l) return `<div class="card hero-card"><div class="hero-top"><div><div class="hero-kicker">Lynis skoru — ${esc(s.name)}</div><div class="small muted sj-fe7b49">Bu sunucu için ölçüm yok. Denetim çalıştırılınca skor ve geçmiş burada görünür.</div></div>${btn}</div></div>`;
    const st = auditStale(s);
    const h = l.history || [], prev = h.length > 1 ? h[h.length - 2] : null, d = prev === null ? 0 : l.score - prev;
    const lvl = l.score >= 80 ? ["iyi seviye", "ok"] : l.score >= 60 ? ["orta seviye", "warn"] : ["zayıf seviye", "danger"];
    const prevTxt = prev === null ? "henüz yok" : `${prev}${d === 0 ? " (değişmedi)" : ` (${d > 0 ? "▲ +" : "▼ "}${d})`}`;
    return `<div class="card hero-card"><div class="hero-top">
        <div><div class="hero-kicker">Lynis skoru — ${esc(s.name)} <span class="hero-sep" aria-hidden="true"></span> <span class="muted">Son denetim: ${esc((l.date || "").slice(0, 10))}</span>${st ? ' <span class="stale-flag">⚠ güncel değil</span>' : ""}</div>
          <div class="hero-score"><b>${l.score}</b><span class="hero-of">/ 100</span><span class="badge ${lvl[1]}" title="KeyLab ölçeği: 80+ iyi, 60–79 orta, 60 altı zayıf">${lvl[0]}</span></div></div>
        <div class="hero-side"><div class="hero-meta"><b>Toplam ${h.length} ölçüm</b><span class="muted">Önceki: ${prevTxt}</span></div>${btn}</div></div>
      ${st ? `<div class="notice sj-d870e8"><span class="ico" aria-hidden="true">⚠</span><div>Son denetimden sonra sertleştirme uygulandı (<span title="${esc(localTime(st.time))}">${esc(ago(st.time))} önce</span>). Skor ve bulgular eski olabilir; <b>Yeniden denetle</b> ile güncelleyin.</div></div>` : ""}
      <div class="st-grid hero-tiles"><div class="st-tile"><div class="st-label">Uyarı</div><div class="st-val ${l.warnings ? "warn" : "ok"}">${l.warnings}</div></div><div class="st-tile"><div class="st-label">İyileştirme önerisi</div><div class="st-val">${l.suggestions}</div></div><div class="st-tile"><div class="st-label">Son denetim</div><div class="st-val">${esc((l.date || "").slice(0, 10))}</div></div></div>
      <div class="chartbox hero-chart">${chart(l)}</div>
      <div class="oz-foot oz-foot-row"><span>Geçmiş, bu kontrolcüde kayıtlı tüm ölçümleri içerir.</span><button class="link" data-go-lynis-p>Bulguları gör →</button></div></div>`;
  }

  // "Son durum" kartı: paketin salt okunur `durum` eyleminin SON çalıştırma çıktısı (a.keys) kutulara dökülür.
  // Canlı bağlantı yoktur; veri son çalıştırmadan gelir, yaşı ve "güncel olmayabilir" uyarısı gösterilir.
  const ST_LABEL = { locale: "Sistem dili (LANG)", timezone: "Saat dilimi", ntp_senkron: "NTP senkron", ntp_servis: "NTP servisi", kaynak_sayisi: "NTP kaynağı", offset_ms: "Zaman ofseti", sapma_ms: "Sapma", secili_kaynak: "Seçili kaynak", saat_sapma_kontrolcuye_gore_sn: "Kontrol makinesine göre sapma" };
  const ST_MAIN = ["locale", "timezone", "ntp_senkron", "kaynak_sayisi", "offset_ms"];
  function statusCard(p) {
    const a = p.actions.find(x => x.id === "durum");
    if (!a) return "";
    const attr = actBtnAttr(a, p), k = a.keys || {}, has = Object.keys(k).length > 0;
    const stale = a.lastTime && p.actions.some(x => (x.effects || []).length > 0 && x.lastTime && Date.parse(x.lastTime) > Date.parse(a.lastTime));
    const btn = attr ? `<button class="link" ${attr}>${has ? "Şimdi yenile" : "Durumu oku"}</button>` : "";
    const head = `<div class="oz-top"><span class="oz-title">Son durum</span><span class="st-meta">${a.lastTime ? `Son kontrol: ${esc(ago(a.lastTime))} önce` : "henüz okunmadı"}${a.lastResult === "fail" ? ' <span class="badge danger">son çalıştırma başarısız</span>' : ""}${stale ? ' <span class="badge warn" title="Bu okumadan sonra bu sunucuda değişiklik yapan bir eylem çalıştı.">güncel olmayabilir</span>' : ""}${btn ? " · " + btn : ""}</span></div>`;
    if (!has) return `<div class="card st-card">${head}<div class="small muted">Bu sunucuda <span class="mono">durum</span> eylemi henüz çalıştırılmadı; sonucu burada kutular olarak görünür.</div></div>`;
    const unk = v => v === undefined || v === "" || v === "unknown";
    const val = (key, fallback = "—") => (unk(k[key]) ? `<span class="muted">${fallback}</span>` : esc(k[key]));
    const tiles = {
      locale: ["Sistem dili (LANG)", val("locale"), "", ""],
      timezone: ["Saat dilimi", val("timezone"), "", ""],
      ntp_senkron: ["NTP senkron", k.ntp_senkron === "yes" ? "Senkronize" : k.ntp_senkron === "no" ? "Senkron değil" : val("ntp_senkron"), `Servis: ${unk(k.ntp_servis) ? "bilinmiyor" : esc(k.ntp_servis)}`, k.ntp_senkron === "yes" ? "ok" : k.ntp_senkron === "no" ? "warn" : ""],
      kaynak_sayisi: ["NTP kaynağı", unk(k.kaynak_sayisi) ? val("kaynak_sayisi") : `${esc(k.kaynak_sayisi)} kaynak`, k.secili_kaynak === "yes" ? "✓ seçili kaynak var" : k.secili_kaynak === "no" ? "seçili kaynak yok" : "", ""],
      offset_ms: ["Zaman ofseti", unk(k.offset_ms) ? val("offset_ms") : `${esc(k.offset_ms)} ms`, unk(k.sapma_ms) ? "" : `Sapma: ${esc(k.sapma_ms)} ms`, unk(k.sapma_ms) || isNaN(+k.sapma_ms) ? "" : Math.abs(+k.sapma_ms) <= 1000 ? "ok" : "warn"],
    };
    const shown = ST_MAIN.filter(m => m in k);
    const rest = Object.entries(k).filter(([n]) => !shown.includes(n));
    const tile = key => { const [label, v, sub, st] = tiles[key]; return `<div class="st-tile"><div class="st-label">${label}</div><div class="st-val ${st}">${v}</div>${sub ? `<div class="st-sub">${sub}</div>` : ""}</div>`; };
    return `<div class="card st-card">${head}
      ${shown.length ? `<div class="st-grid">${shown.map(tile).join("")}</div>` : ""}
      ${rest.length ? `<details class="st-more"><summary class="small muted">${shown.length ? "Diğer değerler" : "Değerler"} (${rest.length})</summary><div class="chips">${rest.map(([n, v]) => `<span class="chip" title="${esc(n)}">${esc(ST_LABEL[n] || n)}: ${esc(v)}</span>`).join("")}</div></details>` : ""}</div>`;
  }

  // "Öne çıkan öneriler": son Lynis ölçümünün bulguları (önce uyarılar), en çok 5; tam liste Lynis sayfasında. Bulgular /api/lynis'ten gelir
  // (sunucu+ölçüm tarihi başına bir kez okunur; 10 sn'lik tazelemede yeniden istenmez). Okunamazsa ya da bulgu yoksa kart hiç görünmez.
  const recCache = new Map();
  function recsHtml(list, total) {
    if (!list.length) return "";
    const top = [...list].sort((a, b) => (a.kind === "uyari" ? 0 : 1) - (b.kind === "uyari" ? 0 : 1)).slice(0, 5);
    return `<div class="card recs-card"><div class="oz-top"><span class="oz-title">Öne çıkan öneriler</span><span class="oz-tag">${total} bulgu</span></div>
      <div class="recs-list">${top.map(f => `<div class="rec-row"><span class="rec-id mono">${esc(f.id)}</span><span class="rec-text">${esc(f.text)}</span><span class="badge ${f.kind === "uyari" ? "warn" : "info"}">${f.kind === "uyari" ? "uyarı" : "öneri"}</span></div>`).join("")}</div>
      <div class="oz-foot oz-foot-row"><span></span><button class="link" data-go-lynis-p>Tümünü gör →</button></div></div>`;
  }
  async function fillRecs(s) {
    const box = $("#lyn-recs"); if (!box || !s.lynis) return;
    const key = s.name + "|" + (s.lynis.date || "");
    try {
      if (!recCache.has(key)) recCache.set(key, ((await json("/api/lynis?server=" + encodeURIComponent(s.name))) || {}).findings || []);
    } catch (e) { return; }
    const box2 = $("#lyn-recs");
    if (!box2 || appState.srvName !== s.name || appState.srvTab !== "linux-hardening") return;
    box2.innerHTML = recsHtml(recCache.get(key), recCache.get(key).length);
    $("#lyn-recs [data-go-lynis-p]")?.addEventListener("click", () => goLynis(s.name, "all"));
  }

  function pkgInfoCard(p, ok, slim = false) {
    const n = c => ok.filter(a => actCat(a) === c).length, tag = `<span class="oz-tag">${esc(p.id)} ${esc(p.version)} · USB</span>`, name = esc(p.name || p.id);
    const rest = `<div class="pk-counts"><span class="badge plain">${ok.length} eylem</span>${n("read") ? `<span class="badge ok">${n("read")} salt okunur</span>` : ""}${n("change") ? `<span class="badge warn">${n("change")} değiştirir</span>` : ""}${n("danger") ? `<span class="badge danger">${n("danger")} yıkıcı</span>` : ""}</div>${p.platformDefault ? `<div class="small muted" id="pk-platform"><span>Platform seçilmedi; varsayılan kullanılıyor:</span> <b>${esc(p.platformDefault)}</b></div>` : ""}`;
    if (slim) return slimCard("pk-info", p.id + "@info", "📦", name, tag, `<p class="app-desc">${esc(p.description)}</p>${rest}`);
    return `<div class="card app-card pk-info"><div class="app-top"><div class="app-ico" aria-hidden="true">📦</div><div class="app-titles"><div class="app-title"><span>${name}</span>${tag}</div>
      <p class="app-desc">${esc(p.description)}</p></div></div>
      ${rest}</div>`;
  }

  function actionsSection(ok, na, p) {
    const { groups, rest } = groupActions(p.id, ok);
    const chips = ACT_CATS.map(([k, label]) => { const n = k === "all" ? ok.length : ok.filter(a => actCat(a) === k).length; return k === "all" || n ? `<button class="fchip" data-actcat="${k}" aria-pressed="${actFilter === k}">${label} <span class="muted">${n}</span></button>` : ""; }).join("");
    return `<div class="act-section"><div class="act-bar"><h2>Eylemler <span class="hint">${ok.length} tanımlı</span></h2><div class="fchips2">${chips}</div></div>
      <div class="store-grid" id="act-list">${(groups.length ? `<div class="grp-grid">${groups.map(g => groupCard(g, p)).join("")}</div>` : "") + rest.map(a => actionCard(a, p)).join("") || '<div class="card act small muted">Eylem yok.</div>'}
        ${na.length ? `<details class="card na"><summary>Bu sunucuya uygulanmaz (${na.length}): ${na.map(a => esc(a.id)).join(", ")}</summary><div class="store-grid">${na.map(a => actionCard(a, p)).join("")}</div></details>` : ""}</div></div>`;
  }

  function applyActFilter() {
    // seçili süzgeç yeniden çizimlerde (10 sn'lik tazeleme) korunur
    if (!$$("#srv-body [data-actcat]").some(b => b.dataset.actcat === actFilter)) actFilter = "all";
    const all = actFilter === "all";
    $$("#act-list > .act[data-cat], #act-list .grp .act[data-cat]").forEach(el => { el.hidden = !all && el.dataset.cat !== actFilter; });
    // süzgeçte: eşleşeni olmayan grup gizlenir, eşleşen adım kapalı listede kalmaz; "Tümü"ne dönünce liste kullanıcının bıraktığı hâle gelir
    const hit = el => !!el.querySelector(".act[data-cat]:not([hidden])");
    $$("#act-list .grp").forEach(g => { g.hidden = !hit(g); g.classList.toggle("filtered", !all); });
    $$("#act-list .grp-more").forEach(d => { d.hidden = !hit(d); d.open = all ? openWarns.has(d.dataset.warnkey) : hit(d); });
    // ipucu altta (alt çubuğun üstünde) sığmıyorsa tuşların üstüne açılır
    $$("#srv-body .deck-key, #srv-body .set-tile").forEach(b => { b.onpointerenter = b.onfocus = () => {
      const tip = b.nextElementSibling;
      if (!tip) return;
      const floor = $(".wb-dock")?.getBoundingClientRect().top || window.innerHeight;
      tip.classList.remove("end");
      tip.classList.toggle("end", tip.getBoundingClientRect().right > $("#srv-body").getBoundingClientRect().right); // sağdaki kartta ipucu sola doğru açılır
      tip.classList.toggle("up", b.parentElement.getBoundingClientRect().bottom + 6 + tip.offsetHeight > floor);
    }; });
    $$("#srv-body .deck-key[data-why]").forEach(b => { b.onclick = () => toast(b.dataset.why); });
    $$("#srv-body [data-warnkey]").forEach(d => { d.ontoggle = () => {
      if (actFilter !== "all" && d.classList.contains("grp-more")) return;
      if (d.open) openWarns.add(d.dataset.warnkey); else openWarns.delete(d.dataset.warnkey);
    }; });
    $$("#srv-body [data-actcat]").forEach(b => b.setAttribute("aria-pressed", String(b.dataset.actcat === actFilter)));
  }

  /* ---------------- Yazılım kataloğu (paketin `items` bildirimi) ---------------- */
  // GENEL sayfa: component.json'da `items` (+ item_var) taşıyan HER paket için çizilir; sayfa belirli bir paket kimliğine bağlı değildir
  // (bkz. docs/package-standard.md). Kurulu/kurulmadı durumu son `durum` eyleminin `kurulu` ("kimlik[:mod]+kimlik…") ve `portlar`
  // ("kimlik:port+…") anahtarlarından ya da uygulamanın daha yeni kendi okumasından (bkz. itemState) gelir. Uyumluluk: `items` bildirmeyen
  // kurulum 0.1.0 için LEGACY_ITEMS kullanılır.
  // Kur/Yükselt/Kaldır düğmeleri KAPALI: eylemler paket düzeyindedir ve önizleme önkoşulu öğeye özel tutulmaz;
  // öğeye özel çalıştırma (koşuya özel seçim + öğe başına kapı) gelene dek yalnız "Genel eylemler" çalışır.
  let storeFilter = "all", catVars = [], catSrv = "", catPkg = "", storeActOpen = false; // storeActOpen: "Genel eylemler" açık mı (sayfa yenilenince kapanmasın)
  // Katalog (uygulama mağazası) sayfası: eski `kurulum` paketi ya da `kurulum_durum` eylemini taşıyan birleşik `utility` paketi (0.2.0+). Kurulu bilgisi o eylemin `kurulu`/`portlar` anahtarlarından gelir.
  const isKurulumCat = p => p.id === "kurulum" || (p.id === "utility" && p.actions.some(a => a.id === "kurulum_durum"));
  const LEGACY_ICONS = { docker: "🐳", nginx: "🌐", mariadb: "🗄️", redis: "⚡" };
  const LEGACY_ITEMS = [
    { id: "docker", label: "Docker Engine", description: "Konteyner çalışma ortamı ve Docker Compose eklentisi. Konteyner modundaki uygulamalar için gereklidir.", params: [], group: "Docker" },
    { id: "nginx", label: "Nginx", description: "HTTP ters proxy ve statik dosya sunucusu.", params: [], group: "nginx" },
    { id: "mariadb", label: "MariaDB", description: "MySQL uyumlu ilişkisel SQL veritabanı sunucusu.", params: [], group: "mariadb" },
    { id: "redis", label: "Redis", description: "Anahtar-değer veri önbelleği ve mesaj kuyruğu.", params: [], group: "redis" },
  ];
  const LEGACY_GEN = [["Kurulum modu", "kurulum_mod"], ["Ana klasör", "kurulum_ana_klasor"], ["Dışarıya açık", "kurulum_dis_erisim"], ["Eylem hedefi", "kurulum_yazilim"]];
  const splitPlus = v => (!v || v === "yok" ? [] : v.split("+").map(x => x.split(":")));
  const catVal = n => { const v = catVars.find(x => x.name === n); return v ? varCur(v) : ""; };

  // Öğenin kurulu bilgisi: `<kimlik>_kurulu` bildiren okumalarla genel okumanın `kurulu` listesinden EN YENİSİ. Uygulama başına okuma yapan pakette
  // kurulumdan sonra yalnız o uygulama okunur, genel özet eski kalabilir. Hiçbir okuma bir şey söylemiyorsa null ("durum okunmadı").
  function itemState(p, overview, id, listed) {
    let best = null;
    const take = (a, on, mode, port) => { const t = a.lastTime || ""; if (!best || t > best.t) best = { t, on, mode: mode === "yok" ? "" : mode, port: /^\d+$/.test(port || "") ? port : "" }; };
    for (const a of p.actions) {
      const k = a.keys || {}, own = k[id + "_kurulu"];
      if ((a.effects || []).length || !["evet", "durmus", "hayir"].includes(own) || (a !== overview && a.lastResult === "fail")) continue;
      take(a, own !== "hayir", k[id + "_mod"], k[id + "_port"]);
    }
    const k = (overview && overview.keys) || {};
    if (listed && "kurulu" in k && !["evet", "durmus", "hayir"].includes(k[id + "_kurulu"])) {
      const inst = Object.fromEntries(splitPlus(k.kurulu)), ports = Object.fromEntries(splitPlus(k.portlar));
      take(overview, id in inst, inst[id], ports[id]);
    }
    return best;
  }

  // Katalog öğeleri: paketin `items` alanı; yoksa yalnız eski kurulum paketi için yerleşik liste; yoksa null (katalog sayfası yok).
  function catalogItems(p) {
    if (p.items && p.items.length) return p.items.map(it => ({ id: it.id, label: it.label || it.id, description: it.description || "", params: it.params || [], group: "", actions: it.actions || [], states: it.states || {} }));
    if (isKurulumCat(p)) return LEGACY_ITEMS;
    return null;
  }

  const overviewOf = p => p.actions.find(a => a.id === (p.id === "utility" ? "kurulum_durum" : "durum"));

  async function loadCatVars(pkg) {
    catSrv = appState.srvName; catPkg = pkg; // başarısız olsa da yeniden denemeyi bir sonraki tazelemeye bırak (döngü olmasın)
    try { catVars = (await json(`/api/vars?server=${encodeURIComponent(appState.srvName)}&package=${encodeURIComponent(pkg)}`)).vars || []; } catch (e) { return; }
    if (appState.view === "server" && appState.srvTab === pkg && appState.srv) renderServer();
  }

  // Katalog listesinde olmayan uygulama kartları: salt okunur bir eylemi `<kart>_kurulu` anahtarını bildiren ayar kartı (genel `kurulu` listesinde yer almaz).
  const appCards = (p, items) => cardsOf(p).filter(c => !items.some(it => it.id === c.id) && p.actions.some(a => !(a.effects || []).length && (a.outKeys || []).includes(c.id + "_kurulu")))
    .map(c => ({ id: c.id, label: c.label, own: true }));

  // ayar kartı bir uygulamaya aitse kurulu bilgisi: "on" | "off" | "?" (hiç okunmadı); uygulama değilse ""
  function installedOf(p, id) {
    const listed = catalogItems(p) || [], it = listed.concat(appCards(p, listed)).find(x => x.id === id);
    if (!it) return "";
    const st = itemState(p, overviewOf(p), id, !it.own);
    return !st ? "?" : st.on ? "on" : "off";
  }

  // başka paketlerin kurulum listesinde gösterilmek istenen kartları (ör. linux-hardening: Erişim koruması)
  const guestCards = p => ((appState.srv && appState.srv.packages) || []).filter(q => q.id !== p.id).map(pkgSettings.guestCards);
  // kurulum listesi (uygulama kataloğu) olan başka bir paket var mı: varsa "catalog" kartları orada durur
  const hasStore = p => ((appState.srv && appState.srv.packages) || []).some(q => q.id !== p.id && catalogItems(q));

  function catalogStore(s, p, ok, na, listed) {
    const guests = guestCards(p), gSt = guests.flatMap(g => g.states);
    const legacy = !(p.items && p.items.length);
    const items = listed.concat(appCards(p, listed));
    const d = overviewOf(p);
    const states = Object.fromEntries(items.map(it => [it.id, itemState(p, d, it.id, !it.own)]));
    const known = items.some(it => states[it.id]);
    const dattr = d ? actBtnAttr(d, p) : "";
    const gN = st => gSt.filter(x => x === st).length;
    const onN = items.filter(it => states[it.id]?.on).length + gN("on"), offN = items.filter(it => states[it.id] && !states[it.id].on).length + gN("off");
    const loaded = catSrv === appState.srvName && catPkg === p.id;
    const varsOf = it => (it.params && it.params.length) ? catVars.filter(v => it.params.includes(v.name)) : catVars.filter(v => it.group && v.group === it.group);
    const short = (v, it) => { let n = v.name; if (n.startsWith(p.id + "_")) n = n.slice(p.id.length + 1); if (n.startsWith(it.id + "_")) n = n.slice(it.id.length + 1); return n; };
    const claimed = new Set();
    // aynı kimlikli ayar kartı olan uygulama katalogda iki kez görünmez: kurulu bilgisi ayar kartına taşınır, eski kart çizilmez
    const setIds = new Set(cardsOf(p).map(c => c.id));
    const instBadge = id => { const st = states[id]; return !st ? '<span class="badge plain">durum okunmadı</span>' : st.on ? `<span class="badge ok">✔ Kurulu${st.mode ? " (" + esc(st.mode) + ")" : ""}</span>` : '<span class="badge plain">Kurulmadı</span>'; };
    const instSt = id => (!states[id] ? "?" : states[id].on ? "on" : "off");
    const merged = Object.fromEntries(items.filter(it => setIds.has(it.id)).map(it => [it.id, { st: instSt(it.id), badge: instBadge(it.id), icon: esc(LEGACY_ICONS[it.id] || String(it.label).charAt(0).toUpperCase()) }]));
    const cards = items.filter(it => !setIds.has(it.id)).map(it => {
      const id = it.id, on = !!states[id]?.on;
      const badge = instBadge(id);
      const meta = [];
      if (on && states[id].port) meta.push(`Port: <strong>${esc(states[id].port)}</strong>`);
      const vars = varsOf(it);
      vars.forEach(v => claimed.add(v.name));
      const groups = [...new Set(vars.map(v => v.group).filter(Boolean))];
      const rows = vars.map(v => `<div class="av-row"><span class="mono av-name" title="${esc(v.name)}">${esc(short(v, it))}</span><span class="chip">${esc(varCur(v)) || "(boş)"}</span>${v.set ? '<span class="badge ok">ayarlı</span>' : ""}</div>`).join("") || `<div class="small muted">${loaded ? "Değişken bulunamadı." : "Değişkenler yükleniyor…"}</div>`;
      const off = (label, tip) => `<button class="btn sm" disabled title="${esc(tip)}">${label}</button>`;
      const tip = "Öğeye özel çalıştırma yakında: önizleme önkoşulu her öğe için ayrı tutulacak. Şimdilik aşağıdaki Genel eylemler kullanılır.";
      // öğe eylemi düğmesi: durum BU öğenin kapsamında hesaplanmıştır (önkoşul = aynı öğe + mod için taze önizleme)
      const ACT_LBL = { preview: "Önizle", kur: "Kur", yukselt: "Yükselt", kaldir: "Kaldır" };
      const ibtn = a => {
        const st = (it.states || {})[a], label = ACT_LBL[a];
        if (!st) return off(label, "durum okunamadı");
        const kind = st.runnable ? "irun" : st.write ? "iwrite" : st.terminal ? "iterm" : "";
        if (!kind) return off(label, st.reason || "şimdi çalıştırılamaz");
        const cls = st.destructive ? "dangerbtn" : st.write ? "warnbtn" : "";
        return `<button class="btn sm ${cls}" data-${kind}="${esc(p.id)}|${esc(a)}|${esc(id)}" title="${esc(st.reason || "")}">${label}</button>`;
      };
      const itemActs = Object.keys(ACT_LBL).filter(a => (it.actions || []).includes(a));
      const live = itemActs.length > 0; // öğe eylemlerini bildirmeyen (ör. eski kurulum 0.1.0) kartlar eskisi gibi kapalı kalır
      const btns = live ? itemActs.filter(a => a === "preview" || (a === "kur" ? !on : on)).map(ibtn).join("") : `${off("Önizle", tip)}${on ? off("Yükselt", tip) + off("Kaldır", tip) : off("Kur", tip)}`;
      const ico = esc(LEGACY_ICONS[id] || String(it.label).charAt(0).toUpperCase());
      return `<div class="card app-card" data-app="${esc(id)}" data-st="${instSt(id)}">
        <div class="app-top"><div class="app-ico" aria-hidden="true">${ico}</div><div class="app-titles"><div class="app-title"><span>${esc(it.label)}</span>${badge}</div><p class="app-desc">${esc(it.description)}</p></div></div>
        ${meta.length ? `<div class="app-meta">${meta.map(m => `<span class="meta-chip">${m}</span>`).join("")}</div>` : ""}
        <div class="app-vars"><div class="av-head"><span class="oz-title">Değişkenler</span><button class="link" data-kvars="${esc(groups.length === 1 ? groups[0] : "")}">Düzenle…</button></div>${rows}</div>
        <div class="app-foot"><span class="small muted">${live ? "Önizlemeden sonra kurulur" : "Eylemler yakında"}</span><div class="app-btns">${btns}</div></div></div>`;
    }).join("");
    const chip = (key, label, n) => `<button class="fchip" data-sf="${key}" aria-pressed="${storeFilter === key}">${label}${n === undefined ? "" : ` <span class="muted">${n}</span>`}</button>`;
    // genel ayarlar: eski kurulum için sabit dört değişken; diğerlerinde hiçbir öğeye ait olmayan değişkenler (en çok 8)
    const genPairs = legacy && isKurulumCat(p) ? LEGACY_GEN.map(([l, n]) => [l, n]) : catVars.filter(v => !claimed.has(v.name)).slice(0, 8).map(v => [v.name.startsWith(p.id + "_") ? v.name.slice(p.id.length + 1) : v.name, v.name]);
    const gen = genPairs.map(([l, n]) => `<div class="kv"><span class="muted">${esc(l)}</span><span class="chip" title="${esc(n)}">${esc(catVal(n)) || "—"}</span></div>`).join("") || '<div class="small muted">Ortak ayar yok.</div>';
    const itemVar = p.itemVar || (legacy && isKurulumCat(p) ? "kurulum_yazilim" : "");
    const sub = legacy ? "Kurulum motoru" : esc(p.name || p.id);
    return `<div class="store-head"><div><h2>Uygulama kataloğu</h2><div class="small muted">${sub} <span class="mono">v${esc(p.version)}</span> · bu USB'de.${legacy ? " Docker ya da yerel paket (native) olarak kurulur." : p.description ? " " + esc(p.description) : ""}</div></div>
        <div class="fchips2">${chip("all", "Tümü", items.length + cardsOf(p).length - Object.keys(merged).length + gSt.length)}${known || onN + offN ? chip("on", "Kurulu", onN) + chip("off", "Kurulabilir", offN) : ""}</div></div>
      ${known ? "" : `<div class="notice sj-2b583d"><span class="ico" aria-hidden="true">ℹ</span><div>Hangi uygulamaların kurulu olduğu henüz okunmadı. ${dattr ? `<button class="link" ${dattr}>Durumu oku</button> (salt okunur).` : ""}</div></div>`}
      <div class="store-grid" id="store-grid">${pkgSettings.cards(p, merged)}${guests.map(g => g.html).join("")}${cards}</div>
      <div class="card gen-card"><div class="oz-top"><span class="oz-title">Genel ayarlar</span><span class="oz-tag">tüm uygulamalar</span></div>
        <div class="gen-grid">${gen}</div>
        <div class="oz-foot oz-foot-row"><span>${known && dattr ? `<button class="link" ${dattr}>Durumu yenile</button> · ` : ""}Son durum: ${d && d.lastTime ? esc(ago(d.lastTime)) + " önce" : "okunmadı"}</span><button class="link" data-kvars-all>Tüm değişkenler…</button></div></div>
      <details class="card store-actions"${storeActOpen ? " open" : ""}><summary><b>Genel eylemler</b> <span class="small muted">durum, preview, kur, yukselt, kaldir${itemVar ? ` · <span class="mono">${esc(itemVar)}</span> seçimine göre çalışır` : ""}</span></summary>${actionsSection(ok, na, p)}</details>`;
  }

  function applyStoreFilter() {
    $$("#store-grid .app-card").forEach(el => { el.hidden = storeFilter !== "all" && el.dataset.st !== storeFilter; });
    $$("#srv-body [data-sf]").forEach(b => b.setAttribute("aria-pressed", String(b.dataset.sf === storeFilter)));
  }

  // "Saat ve NTP" kartı (birleşik utility sayfasının en üstünde): NTP durumunu okuma ve ayarlama eylemleri ile utility_ntp_* değişkenleri tek bakışta; eylemler ayrıca "Genel eylemler"de de durur
  function ntpCard(p) {
    const byId = id => p.actions.find(a => a.id === id); if (!byId("ntp_durum") && !byId("ntp_ayarla")) return "";
    const btn = (a, label, cls) => { if (!a) return ""; const at = actBtnAttr(a, p); return at ? `<button class="btn sm ${cls}" ${at}>${label}</button>` : `<button class="btn sm" disabled title="${esc(a.reason || "şimdi çalıştırılamaz")}">${label}</button>`; };
    const vars = catVars.filter(v => v.name.startsWith("utility_ntp_")).map(v => `<span class="chip" title="${esc(v.name)}">${esc(v.name.slice("utility_".length))}: ${esc(varCur(v)) || "—"}</span>`).join("");
    return `<div class="card ntp-card"><div class="card-body"><div class="oz-top"><span class="oz-title">Saat ve NTP</span><span class="oz-tag">${esc(p.id)}</span></div>
      <div class="small muted">Sunucunun zaman eşitlemesi: durumu okuyun ya da NTP sunucularını ayarlayın.</div>
      <div class="chips ntp-vars">${vars}${vars ? "" : '<span class="small muted">Değişkenler yükleniyor…</span>'}</div>
      <div class="app-btns ntp-btns">${btn(byId("ntp_durum"), "NTP durumunu oku", "")}${btn(byId("ntp_ayarla"), "NTP ayarla", "warnbtn")}<button class="link" data-kvars="">Değişkenleri düzenle…</button></div></div></div>`;
  }

  function bindCatalog(pkg) {
    $$("#srv-body [data-sf]").forEach(b => b.addEventListener("click", () => { storeFilter = b.dataset.sf; applyStoreFilter(); }));
    $$("#srv-body [data-kvars]").forEach(b => b.addEventListener("click", () => openVars(appState.srvName, pkg, b.dataset.kvars || undefined)));
    const itemRun = (attr, fn) => $$(`#srv-body [data-${attr}]`).forEach(b => b.addEventListener("click", () => { const [pid, aid, iid] = b.dataset[attr].split("|"); fn(appState.srvName, pid, aid, iid); }));
    itemRun("irun", openRun); itemRun("iwrite", openWrite); itemRun("iterm", openTerm);
    $("#srv-body [data-kvars-all]")?.addEventListener("click", () => openVars(appState.srvName, pkg));
    $$("#srv-body [data-actcat]").forEach(b => b.addEventListener("click", () => { actFilter = b.dataset.actcat; applyActFilter(); }));
    if (!$$("#srv-body [data-sf]").some(b => b.dataset.sf === storeFilter)) storeFilter = "all";
    $("#srv-body .store-actions")?.addEventListener("toggle", e => { storeActOpen = e.target.open; });
    applyStoreFilter(); applyActFilter();
    if (catSrv !== appState.srvName || catPkg !== pkg) loadCatVars(pkg);
  }

  function renderServer() {
    if (!appState.srv) return;
    pkgSettings.refresh(); rollback.render();
    const s = appState.srv.server;
    const stCls = stateCls(s);
    const addr = s.valid ? `${s.user}@${s.host}:${s.port}` : "";
    $("#srv-head").innerHTML = `<nav class="sv-crumb" aria-label="Konum"><a href="#" id="srv-back">Sunucular</a><span aria-hidden="true">/</span><span>${esc(s.name)}</span></nav>
      <div class="sv-bar">
        <div class="sv-id">${osIcon(s.os, 34)}<h1>${esc(s.name)}</h1>
          ${s.platform ? `<span class="tag">${esc(s.platform)}</span>` : ""}
          <span class="sv-state ${stCls}"><span class="sv-dot" aria-hidden="true"></span>${esc(stateText(s))}</span>
          ${s.valid ? `<button class="sv-chip" id="srv-addr" type="button" title="Adresi kopyala"><span class="mono">${esc(addr)}</span>${COPY_ICON}</button>` : '<span class="small muted">server.env geçersiz</span>'}
          <button class="sv-edit" id="srv-edit" type="button" title="IP, kullanıcı ve portu düzenle" aria-label="Bağlantı bilgilerini düzenle"><svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M12 20h9"/><path d="M16.5 3.5a2.1 2.1 0 0 1 3 3L7 19l-4 1 1-4Z"/></svg></button></div>
        <div class="sv-actions">
          <button class="btn primary" id="srv-iterm" ${s.valid ? "" : "disabled"} title="Uygulamanın gömülü terminali (ssh -tt); knock etkinse önce knock gönderilir">Terminal'de bağlan</button>
          <button class="btn" id="srv-copy" ${s.valid ? "" : "disabled"} title="knock etkinse önce knock gönderir">SSH komutu</button>
          <button class="btn icon-only" id="srv-more" type="button" aria-haspopup="menu" aria-label="Daha fazla işlem" title="Yeniden adlandır, sil, günlükler…"><svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><circle cx="5" cy="12" r="1.8"/><circle cx="12" cy="12" r="1.8"/><circle cx="19" cy="12" r="1.8"/></svg></button>
        </div>
      </div>`;
    $("#srv-back").addEventListener("click", e => { e.preventDefault(); showView("servers"); });
    $("#srv-iterm").addEventListener("click", () => window.KeyLabTerminal.open(s.name));
    $("#srv-copy").addEventListener("click", () => copySsh(s.name));
    $("#srv-addr")?.addEventListener("click", async () => { try { await navigator.clipboard.writeText(addr); toast("Adres kopyalandı"); } catch { prompt("Kopyalayın:", addr); } });
    $("#srv-edit").addEventListener("click", () => openEditAddr(s.name));
    $("#srv-more").addEventListener("click", e => { e.stopPropagation(); const r = e.currentTarget.getBoundingClientRect(); openCtx(r.right - 230, r.bottom + 6, s.name); });

    const ti = id => { const i = TAB_ORDER.indexOf(id); return i < 0 ? 99 : i; };
    const pk = [...appState.srv.packages].sort((a, b) => ti(a.id) - ti(b.id));
    const tabs = [{ id: "ozet" }, ...pk];
    if (!tabs.some(p => p.id === appState.srvTab)) appState.srvTab = "ozet";
    $("#srv-tabs").innerHTML = tabs.map(p => `<button role="tab" id="tab-${esc(p.id)}" aria-selected="${p.id === appState.srvTab}" data-p="${esc(p.id)}">${esc(p.id === "ozet" ? "Özet" : TAB_LABEL[p.id] || p.name || p.id)}</button>`).join("");
    $$("#srv-tabs button").forEach(b => b.addEventListener("click", () => { appState.srvTab = b.dataset.p; history.replaceState(null, "", `#s=${encodeURIComponent(appState.srvName)}&p=${encodeURIComponent(appState.srvTab)}`); renderServer(); }));

    const p = pk.find(x => x.id === appState.srvTab);
    if (appState.srvTab === "ozet") { renderOzet(s, pk); return; }
    setTimeout(() => $$("#srv-body [data-vars]").forEach(b => b.addEventListener("click", () => openVars(appState.srvName, b.dataset.vars))), 0);
    // eylem düğmelerinde onclick (addEventListener değil): art arda iki çizim aynı düğmeye iki dinleyici bağlamasın — tek tık tek eylem başlatır
    setTimeout(() => $$("#srv-body [data-write]").forEach(b => { b.onclick = () => { const [pid, aid] = b.dataset.write.split("|"); openWrite(appState.srvName, pid, aid); }; }), 0);
    setTimeout(() => $$("#srv-body [data-term]").forEach(b => { b.onclick = () => { const [pid, aid] = b.dataset.term.split("|"); openTerm(appState.srvName, pid, aid); }; }), 0);
    setTimeout(() => $$("#srv-body [data-secret]").forEach(b => { b.onclick = () => { const [pid, cid] = b.dataset.secret.split("|"); openSecret(appState.srvName, pid, cid); }; }), 0);
    setTimeout(() => $$("#srv-body [data-review]").forEach(b => { b.onclick = () => { const [pid, aid] = b.dataset.review.split("|"); openChain(appState.srvName, pid, aid); }; }), 0);
    setTimeout(() => $$("#srv-body [data-run]").forEach(b => { b.onclick = () => { const [pid, aid] = b.dataset.run.split("|"); openRun(appState.srvName, pid, aid); }; }), 0);
    if (!p) { $("#srv-body").innerHTML = '<div class="card"><div class="card-body small muted">Bu sunucu için paket bulunamadı.</div></div>'; return; }
    setTimeout(() => $$("#srv-body [data-setopen]").forEach(b => b.addEventListener("click", () => pkgSettings.open(b.dataset.setpkg, b.dataset.setopen))), 0);
    const ok = p.actions.filter(a => a.applicable), na = p.actions.filter(a => !a.applicable);
    const cat = catalogItems(p);
    // birleşik utility: katalogun altında paketin kendi kartları (bilgi, değişkenler, Son durum: saat dilimi/dil/NTP) da görünür; eylemler katalogdaki "Genel eylemler"de
    // `settings` bildiren pakette ayar kartları kataloğun başındadır; utility'nin elle yazılmış "Saat ve NTP" kartı yalnız eski (settings'siz) sürüm içindir
    if (cat) { $("#srv-body").innerHTML = (p.id === "utility" && !(p.settings || []).length ? ntpCard(p) : "") + catalogStore(s, p, ok, na, cat) + (p.id === "utility" ? `<div class="pk-top">${pkgInfoCard(p, ok)}${varsCard(p)}</div>${statusCard(p)}` : ""); bindCatalog(p.id); return; }
    const away = hasStore(p), here = c => !(away && c.catalog), setCards = pkgSettings.board(p, here);
    $("#srv-body").innerHTML = `${p.id === "linux-hardening" ? lynisHero(s, p) : ""}${p.id === "linux-hardening" && s.lynis ? '<div id="lyn-recs"></div>' : ""}${away ? pkgSettings.guestLine(p) : ""}${setCards}${statusCard(p)}${actionsSection(ok, na, p)}<div class="pk-top slim">${pkgInfoCard(p, ok, true)}${pkgSettings.hasTiles(p, here) ? "" : varsCard(p, true)}</div>`;
    if (p.id === "linux-hardening") fillRecs(s);
    $$("#srv-body [data-actcat]").forEach(b => b.addEventListener("click", () => { actFilter = b.dataset.actcat; applyActFilter(); }));
    $("#srv-body [data-go-lynis-p]")?.addEventListener("click", () => goLynis(appState.srvName, s.lynis && s.lynis.warnings > 0 ? "uyari" : "all"));
    applyActFilter();
  }

  async function openServer(name, tab) {
    appState.srvName = name; appState.srvTab = tab || "ozet";
    appState.srv = null;
    showView("server"); renderSrvTree();
    setHash(`#s=${encodeURIComponent(name)}&p=${encodeURIComponent(appState.srvTab || "")}`, new URLSearchParams(location.hash.slice(1)).get("s") === name);
    $("#srv-head").innerHTML = `<button class="back" id="srv-back">← Sunucular</button><div class="srv-title"><h1>${esc(name)}</h1></div>`;
    $("#srv-back").addEventListener("click", () => showView("servers"));
    $("#srv-tabs").innerHTML = ""; $("#srv-body").innerHTML = '<div class="small muted">yükleniyor…</div>';
    // Yanıt gelene kadar kullanıcı başka sunucuya/sayfaya geçmiş olabilir: eski yanıt yenisini ezmesin.
    let data;
    try { data = await json("/api/server?name=" + encodeURIComponent(name)); }
    catch (e) { if (appState.srvName === name && appState.view === "server") $("#srv-body").innerHTML = `<div class="notice danger"><span class="ico" aria-hidden="true">✕</span><div>Sunucu açılamadı: ${esc(e.message)}</div></div>`; return; }
    if (appState.srvName !== name || appState.view !== "server") return;
    appState.srv = data;
    renderServer();
  }

  return { openServer, renderServer, goLogs, goLynis, openEditAddr, resetCatalog: () => { catSrv = ""; } };
}
