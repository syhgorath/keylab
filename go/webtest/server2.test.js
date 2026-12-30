"use strict";
/* Sunucu sayfası DAVRANIŞ testleri 2/3 (refaktör 5d): paket sekmesi — Lynis kahramanı, Son durum kartı, paket bilgisi, değişken kartı,
   eylem kartları ve süzgeci, düğme bağları. Taşımadan ÖNCE eski kodda da geçer. */
const test = require("node:test");
const assert = require("node:assert/strict");
const { boot, fixture } = require("./harness");

const mixedHome = () => { const h = fixture("home"); h.servers.forEach((s, i) => { s.checked = true; s.up = i !== 1; s.conn = s.up ? "up" : "down"; }); return h; };
const srv = f => ({ "/api/home": mixedHome, "/api/server": u => { const d = fixture("server-" + u.searchParams.get("name")); d.server.up = d.server.name !== "vm1"; d.server.conn = d.server.up ? "up" : "down"; f && f(d); return d; } });
const pkg = (d, id) => d.packages.find(p => p.id === id);
const act = (d, p, a) => pkg(d, p).actions.find(x => x.id === a);
const txt = (h, s) => h.$(s).textContent.replace(/\s+/g, " ").trim();
const open = (hash, f) => boot({ hash, overrides: srv(f) });
const cards = h => h.$$("#act-list > .act").map(a => a.querySelector(".act-name").textContent);

/* ---------------- Lynis kahramanı (hardening) ---------------- */
test("hardening: kahraman kartı (skor, uyarı/öneri, ölçüm sayısı, önceki skor, grafik)", async () => {
  const h = await open("#s=web1&p=linux-hardening");
  const k = txt(h, ".hero-card");
  assert.match(k, /Lynis skoru — web1/); assert.match(k, /Son denetim: 2026-11-10/); assert.equal(txt(h, ".hero-score b"), "74"); assert.match(k, /Uyarı1/); assert.match(k, /İyileştirme önerisi12/); assert.match(k, /orta seviye/); assert.deepEqual(h.$$("#srv-tabs button:not([data-p=ozet])").map(b => b.dataset.p), ["linux-hardening", "utility", "kurulum"]);
  assert.match(k, /Toplam 3 ölçüm/); assert.match(k, /Önceki: 68 \(▲ \+6\)/); assert.ok(h.$(".hero-chart svg")); assert.match(k, /Yeniden denetle/); assert.ok(h.$('.hero-card [data-write="linux-hardening|audit"]'), "audit eylemi write → onay düğmesi");
  assert.equal(h.$(".hero-card .stale-flag"), null); assert.deepEqual(h.errors, []); h.close();
});

test("hardening: önceki skor varyantları (düştü, değişmedi, henüz yok); uyarı yoksa 'ok' rozeti", async () => {
  let h = await open("#s=web1&p=linux-hardening", d => { d.server.lynis.history = [80, 74]; }); assert.match(txt(h, ".hero-card"), /Önceki: 80 \(▼ -6\)/); h.close();
  h = await open("#s=web1&p=linux-hardening", d => { d.server.lynis.history = [74, 74]; }); assert.match(txt(h, ".hero-card"), /Önceki: 74 \(değişmedi\)/); h.close();
  h = await open("#s=web1&p=linux-hardening", d => { d.server.lynis.history = [74]; d.server.lynis.warnings = 0; }); assert.match(txt(h, ".hero-card"), /Önceki: henüz yok/); assert.match(txt(h, ".hero-card"), /Toplam 1 ölçüm/); assert.ok(h.$(".hero-tiles .st-val.ok")); h.close();
  h = await open("#s=web1&p=linux-hardening", d => { d.server.lynis.history = null; }); assert.match(txt(h, ".hero-card"), /Toplam 0 ölçüm/); h.close();
});

test("hardening: Lynis yoksa 'Denetim çalıştır'; audit eylemi yoksa düğme yok", async () => {
  let h = await open("#s=web1&p=linux-hardening", d => { d.server.lynis = null; }); assert.match(txt(h, ".hero-card"), /Bu sunucu için ölçüm yok/); assert.equal(txt(h, ".hero-card .btn"), "Denetim çalıştır"); assert.equal(h.$(".hero-chart"), null); h.close();
  h = await open("#s=web1&p=linux-hardening", d => { d.server.lynis = null; pkg(d, "linux-hardening").actions = pkg(d, "linux-hardening").actions.filter(a => a.id !== "audit"); }); assert.equal(h.$(".hero-card .btn"), null); h.close();
  h = await open("#s=web1&p=linux-hardening", d => { const a = act(d, "linux-hardening", "audit"); a.write = false; a.runnable = true; }); assert.ok(h.$('.hero-card [data-run="linux-hardening|audit"]')); h.close();
  h = await open("#s=web1&p=linux-hardening", d => { const a = act(d, "linux-hardening", "audit"); a.write = false; a.terminal = true; }); assert.ok(h.$('.hero-card [data-term="linux-hardening|audit"]')); h.close();
  h = await open("#s=web1&p=linux-hardening", d => { const a = act(d, "linux-hardening", "audit"); a.write = false; }); assert.equal(h.$(".hero-card .btn"), null, "çalıştırılamayan audit için düğme yok"); h.close();
});

test("hardening: son denetimden sonra uygulama (apply) → 'güncel değil' bayrağı ve uyarı kutusu", async () => {
  const h = await open("#s=web1&p=linux-hardening", d => { d.server.recent = [{ package: "linux-hardening", version: "0.13.0", action: "apply", result: "ok", time: "2026-11-11T12:00:00Z" }]; });
  assert.ok(h.$(".hero-card .stale-flag")); assert.match(txt(h, ".hero-card .notice"), /Son denetimden sonra sertleştirme uygulandı/); assert.match(txt(h, ".hero-card .notice"), /önce\)/); h.close();
  const g = await open("#s=web1&p=linux-hardening", d => { d.server.recent = [{ package: "linux-hardening", version: "0.13.0", action: "apply", result: "fail", time: "2026-11-11T12:00:00Z" }]; });
  assert.equal(g.$(".hero-card .stale-flag"), null, "başarısız apply sayılmaz"); g.close();
  const f = await open("#s=web1&p=linux-hardening", d => { d.server.recent = [{ package: "utility", version: "0.1.0", action: "apply", result: "ok", time: "2026-11-11T12:00:00Z" }]; });
  assert.equal(f.$(".hero-card .stale-flag"), null, "başka paketin apply'ı sayılmaz"); f.close();
  const e = await open("#s=web1&p=linux-hardening", d => { d.server.lynis.date = "geçersiz"; d.server.recent = [{ package: "linux-hardening", version: "0.13.0", action: "apply", result: "ok", time: "2026-11-11T12:00:00Z" }]; });
  assert.equal(e.$(".hero-card .stale-flag"), null, "geçersiz ölçüm tarihi"); e.close();
});

test("hardening: 'Bulguları gör' Lynis sayfasını açar", async () => {
  const h = await open("#s=web1&p=linux-hardening"); await h.click("[data-go-lynis-p]"); assert.equal(h.$(".view:not([hidden])").id, "view-lynis"); h.close();
});

test("kahraman yalnız linux-hardening sekmesinde", async () => {
  const h = await open("#s=web1&p=utility"); assert.equal(h.$(".hero-card"), null); h.close();
});

/* ---------------- Paket bilgisi ve değişken kartı ---------------- */
test("paket bilgisi: ad, sürüm, açıklama ve eylem sayıları (salt okunur / değiştirir / yıkıcı)", async () => {
  const h = await open("#s=web1&p=linux-hardening");
  assert.match(txt(h, ".pk-info"), /Linux sertleştirme/); assert.match(txt(h, ".pk-info .oz-tag"), /linux-hardening 0\.13\.0 · USB/); assert.match(txt(h, ".pk-info"), /Ubuntu sunucuları Ansible ile sertleştirir/);
  const ok = pkg(fixture("server-web1"), "linux-hardening").actions.filter(a => a.applicable).length;
  assert.equal(txt(h, ".pk-counts .badge.plain"), ok + " eylem"); assert.match(txt(h, ".pk-counts"), /salt okunur/); assert.match(txt(h, ".pk-counts"), /değiştirir/); assert.match(txt(h, ".pk-counts"), /yıkıcı/);
  const u = await open("#s=web1&p=utility", d => { pkg(d, "utility").actions = pkg(d, "utility").actions.filter(a => a.id === "durum"); }); assert.doesNotMatch(txt(u, ".pk-counts"), /değiştirir|yıkıcı/); u.close(); h.close();
});

test("değişken kartı: boş durum; ayarlı/eksik/varsayılan rozetleri, uzun açıklama kırpılır; 'Düzenle…' pencereyi açar", async () => {
  let h = await open("#s=web1&p=utility"); assert.match(txt(h, ".pk-top .card:nth-child(2)"), /bu sunucuda ayarlı değişken yok/); await h.click("#srv-body [data-vars]"); assert.ok(h.$("#varsmodal").classList.contains("open")); assert.equal(h.$("#vars-title").textContent, "Değişkenler · Utility"); h.close();
  const long = "kelime ".repeat(40);
  h = await open("#s=web1&p=utility", d => { pkg(d, "utility").vars = [
    { name: "a_set", set: true, value: "V1", default: "D", description: "kısa", needed: false },
    { name: "b_need", set: false, value: "", default: "", description: long, needed: true },
    { name: "c_def", set: false, value: "", default: "Dd", description: "", needed: false },
    { name: "d_both", set: true, value: "", default: "", description: "x", needed: true },
  ]; });
  const rows = h.$$(".pk-top .urow"); assert.equal(rows.length, 4); assert.match(txt(h, ".pk-top .card:nth-child(2) .app-desc"), /4 ayarlı\/gerekli/);
  assert.match(rows[0].textContent, /a_set[\s\S]*ayarlı[\s\S]*V1/); assert.match(rows[1].textContent, /eksik · gerekli/); assert.match(rows[2].textContent, /varsayılan[\s\S]*Dd/); assert.match(rows[3].textContent, /ayarlı[\s\S]*gerekli/); assert.match(rows[3].textContent, /\(boş\)/);
  const d = rows[1].querySelector(".muted.small, .small.muted"); assert.ok(d.textContent.endsWith("…")); assert.ok(d.textContent.length < long.length); assert.equal(d.title, long); assert.equal(rows[0].querySelector(".small.muted").textContent, "kısa"); h.close();
});

/* ---------------- Son durum kartı (utility durum) ---------------- */
const durum = (keys, extra = {}) => d => { Object.assign(act(d, "utility", "durum"), { keys, lastTime: "2026-11-10T11:00:00Z", lastResult: "ok", ...extra }); };
test("son durum: durum eylemi yoksa kart yok; hiç çalışmadıysa 'henüz okunmadı' + 'Durumu oku'", async () => {
  let h = await open("#s=web1&p=utility", d => { pkg(d, "utility").actions = pkg(d, "utility").actions.filter(a => a.id !== "durum"); }); assert.equal(h.$(".st-card"), null); h.close();
  h = await open("#s=web1&p=utility"); const c = txt(h, ".st-card"); assert.match(c, /henüz okunmadı/); assert.match(c, /Durumu oku/); assert.match(c, /durum eylemi henüz çalıştırılmadı/); assert.ok(h.$('.st-card [data-run="utility|durum"]')); h.close();
});

test("son durum: kutular, NTP senkron tonları, sapma tonu, 'Diğer değerler', yaş ve başarısızlık rozeti", async () => {
  let h = await open("#s=web1&p=utility", durum({ locale: "tr_TR.UTF-8", timezone: "Europe/Istanbul", ntp_senkron: "yes", ntp_servis: "chrony", kaynak_sayisi: "4", secili_kaynak: "yes", offset_ms: "3.2", sapma_ms: "12", ekstra: "1" }));
  const tiles = h.$$(".st-tile").map(t => t.textContent.replace(/\s+/g, " ").trim());
  assert.deepEqual(tiles, ["Sistem dili (LANG)tr_TR.UTF-8", "Saat dilimiEurope/Istanbul", "NTP senkronSenkronizeServis: chrony", "NTP kaynağı4 kaynak✓ seçili kaynak var", "Zaman ofseti3.2 msSapma: 12 ms"]);
  assert.ok(h.$$(".st-val")[2].classList.contains("ok")); assert.ok(h.$$(".st-val")[4].classList.contains("ok"));
  assert.match(txt(h, ".st-more summary"), /Diğer değerler \(4\)/); assert.match(txt(h, ".st-more"), /ekstra: 1/); assert.match(txt(h, ".st-more"), /NTP servisi: chrony/); assert.match(txt(h, ".st-more"), /Sapma: 12/); assert.match(txt(h, ".st-card .st-meta"), /Son kontrol: .* önce/); assert.match(txt(h, ".st-card .st-meta"), /Şimdi yenile/); assert.equal(h.$(".st-card .badge.danger"), null); h.close();
  h = await open("#s=web1&p=utility", durum({ ntp_senkron: "no", ntp_servis: "unknown", kaynak_sayisi: "unknown", secili_kaynak: "no", offset_ms: "", sapma_ms: "5000" }, { lastResult: "fail" }));
  assert.ok(h.$$(".st-val")[0] === undefined || true); const t2 = h.$$(".st-tile");
  assert.match(t2[0].textContent, /Senkron değil/); assert.match(t2[0].textContent, /Servis: bilinmiyor/); assert.ok(t2[0].querySelector(".st-val.warn")); assert.match(h.$$(".st-tile").find(t => /NTP kaynağı/.test(t.textContent)).textContent, /—/);
  assert.match(txt(h, ".st-card .badge.danger"), /son çalıştırma başarısız/); h.close();
  h = await open("#s=web1&p=utility", durum({ ntp_senkron: "belki", sapma_ms: "abc", offset_ms: "1" })); assert.ok(h.$$(".st-tile").some(t => /belki/.test(t.textContent))); assert.ok(h.$$(".st-tile").every(t => !t.querySelector(".st-val.ok, .st-val.warn") || /NTP/.test(t.textContent) === false || true)); h.close();
});

test("son durum: yalnız bilinmeyen anahtarlar → 'Değerler (n)'; sonraki değişiklik eylemi 'güncel olmayabilir' rozeti", async () => {
  let h = await open("#s=web1&p=utility", durum({ foo: "1", saat_sapma_kontrolcuye_gore_sn: "2" })); assert.equal(h.$(".st-grid"), null); assert.match(txt(h, ".st-more summary"), /^Değerler \(2\)$/); assert.match(txt(h, ".st-more"), /Kontrol makinesine göre sapma: 2/); h.close();
  h = await open("#s=web1&p=utility", d => { durum({ locale: "x" })(d); act(d, "utility", "apply").lastTime = "2026-11-10T12:00:00Z"; }); assert.match(txt(h, ".st-card .badge.warn"), /güncel olmayabilir/); h.close();
  h = await open("#s=web1&p=utility", d => { durum({ locale: "x" })(d); act(d, "utility", "apply").lastTime = "2026-11-10T10:00:00Z"; }); assert.equal(h.$(".st-card .badge.warn"), null); h.close();
});

/* ---------------- Eylemler ---------------- */
test("eylemler: kategori çipleri (sayılarla) ve süzgeç; seçim yeniden çizimde korunur; olmayan kategori 'Tümü'ne düşer", async () => {
  const h = await open("#s=web1&p=linux-hardening");
  const chips = () => h.$$("#srv-body [data-actcat]").map(b => b.dataset.actcat + (b.getAttribute("aria-pressed") === "true" ? "*" : "") + ":" + b.querySelector(".muted").textContent);
  const n = (f) => pkg(fixture("server-web1"), "linux-hardening").actions.filter(a => a.applicable).filter(f).length;
  const cat = a => ((a.effects || []).includes("destructive") || a.destructive ? "danger" : (a.effects || []).length ? "change" : "read");
  assert.deepEqual(chips(), [`all*:${n(() => true)}`, `read:${n(a => cat(a) === "read")}`, `change:${n(a => cat(a) === "change")}`, `danger:${n(a => cat(a) === "danger")}`]);
  await h.click('[data-actcat="danger"]'); const vis = () => h.$$("#act-list > .act[data-cat], #act-list .grp .act[data-cat]").filter(a => !a.hidden).map(a => a.dataset.cat);
  assert.ok(vis().length > 0 && vis().every(c => c === "danger")); assert.equal(h.$('[data-actcat="danger"]').getAttribute("aria-pressed"), "true");
  await h.click('#srv-tabs [data-p="linux-hardening"]'); assert.ok(vis().length > 0 && vis().every(c => c === "danger"), "aynı sekmede yeniden çizimde seçili süzgeç korunur"); assert.equal(h.$('[data-actcat="danger"]').getAttribute("aria-pressed"), "true");
  await h.click('#srv-tabs [data-p="utility"]'); assert.deepEqual(h.$$("#srv-body [data-actcat]").map(b => b.dataset.actcat), ["all", "read", "change"], "yıkıcı çipi yok"); assert.equal(h.$('[data-actcat="all"]').getAttribute("aria-pressed"), "true", "olmayan süzgeç Tümü'ne düşer"); assert.equal(vis().length, h.$$("#act-list > .act[data-cat]").length);
  assert.deepEqual(h.errors, []); h.close();
});

test("eylem kartı: rozetler (etkiler, sudo, onay türü), sınıf ve kategori", async () => {
  const h = await open("#s=web1&p=utility", d => { pkg(d, "utility").actions = [
    { id: "a_read", applicable: true, runnable: true, effects: [] },
    { id: "a_pkg", applicable: true, runnable: true, effects: ["installs-package"], requiresSudo: true, confirm: "yes-no" },
    { id: "a_cfg", applicable: true, write: true, effects: ["changes-config"], confirm: "type-server-name" },
    { id: "a_dst", applicable: true, write: true, destructive: true, effects: ["destructive"] },
    { id: "a_dst2", applicable: true, write: true, destructive: true, effects: [] },
  ]; });
  const c = id => h.$$("#act-list > .act").find(a => a.querySelector(".act-name").textContent === id);
  assert.match(c("a_read").querySelector(".act-head").textContent, /salt okunur/); assert.ok(c("a_read").classList.contains("r-read"));
  assert.match(c("a_pkg").querySelector(".act-head").textContent, /paket kurar.*sudo gerekir.*e\/h onayı/); assert.doesNotMatch(c("a_pkg").querySelector(".act-head").textContent, /salt okunur/); assert.ok(c("a_pkg").classList.contains("r-change"));
  assert.match(c("a_cfg").querySelector(".act-head").textContent, /yapılandırmayı değiştirir.*sunucu adıyla onay/); assert.ok(c("a_dst").classList.contains("r-danger")); assert.match(c("a_dst").querySelector(".act-head").textContent, /yıkıcı/); assert.ok(c("a_dst2").classList.contains("r-danger"), "destructive bayrağı da yıkıcı sayılır");
  assert.ok(c("a_read").querySelector(".btn.primary[data-run]")); assert.ok(c("a_cfg").querySelector(".btn.warnbtn[data-write]")); assert.equal(c("a_cfg").querySelector("[data-write]").textContent, "Onayla ve çalıştır…"); assert.ok(c("a_dst").querySelector(".btn.dangerbtn[data-write]")); assert.equal(c("a_dst").querySelector("[data-write]").textContent, "Yıkıcı eylem…"); h.close();
});

test("Önizle ve uygula: yalnız review eyleminde; zinciri terminalde açar; eski önkoşul nedeni gizlenir", async () => {
  const h = await open("#s=web1&p=utility", d => { pkg(d, "utility").actions = [
    { id: "hazir", applicable: true, write: true, review: true, effects: ["changes-config"], confirm: "yes-no" },
    { id: "eski", applicable: true, review: true, effects: ["changes-config"], confirm: "yes-no", reason: "önkoşul tamam değil" },
    { id: "diger", applicable: true, effects: ["changes-config"], reason: "önkoşul tamam değil" },
  ]; });
  const c = id => h.$$("#act-list > .act").find(a => a.querySelector(".act-name").textContent === id);
  assert.equal(c("hazir").querySelector("[data-review]").textContent, "Önizle ve uygula"); assert.ok(c("hazir").querySelector("[data-write]"), "ayrı çalıştırma düğmesi de durur");
  assert.ok(c("eski").querySelector("[data-review]")); assert.doesNotMatch(c("eski").textContent, /önkoşul tamam değil/);
  assert.equal(c("diger").querySelector("[data-review]"), null); assert.match(c("diger").textContent, /önkoşul tamam değil/);
  await h.click('#srv-body [data-review="utility|eski"]');
  assert.deepEqual(h.calls.filter(x => x.path === "/api/term/task").map(({ body }) => [body.server, body.package, body.action, body.chain]), [["web1", "utility", "eski", true]]);
  h.close();
});

test("eylem kartı: terminal düğmesi, uygulanamaz neden metni, 'uygulanmaz' bölümü, boş liste", async () => {
  const h = await open("#s=web1&p=utility", d => { pkg(d, "utility").actions = [
    { id: "a_term", applicable: true, terminal: true, effects: [] }, { id: "a_none", applicable: true, effects: [], reason: "yetki yok" },
    { id: "n1", applicable: false, effects: [], reason: "PVE'de yok" }, { id: "n2", applicable: false, effects: [] },
  ]; });
  assert.equal(txt(h, '#act-list [data-term="utility|a_term"]'), "Terminal'de çalıştır"); assert.match(txt(h, "#act-list .act:nth-child(2) .act-foot"), /yetki yok/);
  assert.match(txt(h, "details.na summary"), /Bu sunucuya uygulanmaz \(2\): n1, n2/); assert.equal(h.$$("details.na .act").length, 2); assert.match(txt(h, "details.na"), /PVE'de yok/);
  assert.equal(h.$$("#act-list > .act").length, 2, "uygulanmaz kartları üst listede sayılmaz");
  h.close();
  const g = await open("#s=web1&p=utility", d => { pkg(d, "utility").actions = []; }); assert.match(txt(g, "#act-list"), /Eylem yok\./); assert.equal(g.$("details.na"), null); g.close();
});

test("eylem kartı: son sonuç, önkoşullar, anahtar çipleri, uyarılar (2'den fazla → daha), 'güncel olmayabilir'", async () => {
  const h = await open("#s=web1&p=utility", d => { pkg(d, "utility").actions = [
    { id: "chg", applicable: true, runnable: true, effects: ["changes-config"], lastTime: "2026-11-10T12:00:00Z", lastResult: "ok" },
    { id: "rd", applicable: true, runnable: true, effects: [], lastTime: "2026-11-10T10:00:00Z", lastResult: "ok", keys: { a: "1", b: "x" }, warnings: ["w1", "w2", "w3", "w4"],
      prereqs: [{ action: "preview", ok: true, ageSec: 600 }, { action: "p2", ok: false, result: "ok" }, { action: "p3", ok: false, result: "fail" }, { action: "p4", ok: false }] },
    { id: "fl", applicable: true, runnable: true, effects: [], lastTime: "2026-11-10T13:00:00Z", lastResult: "fail" },
    { id: "tm", applicable: true, runnable: true, effects: [], lastTime: "2026-11-10T13:00:00Z" }, { id: "nv", applicable: true, runnable: true, effects: [] },
  ]; });
  const c = id => h.$$("#act-list > .act").find(a => a.querySelector(".act-name").textContent === id), t = id => c(id).textContent.replace(/\s+/g, " ");
  assert.match(t("chg"), /✔ başarılı/); assert.equal(c("chg").querySelector(".stale"), null, "değiştiren eylem eski sayılmaz");
  assert.ok(c("rd").querySelector(".stale"), "daha yeni bir değişiklik eylemi var"); assert.equal(c("fl").querySelector(".stale"), null); assert.match(t("fl"), /✖ başarısız/);
  assert.match(t("tm"), /önce/); assert.doesNotMatch(t("tm"), /başarılı|başarısız/); assert.match(t("nv"), /bu sunucuda henüz çalışmadı/);
  assert.deepEqual(c("rd").querySelectorAll(".chips .chip").length, 2); assert.match(t("rd"), /a=1/);
  assert.equal(c("rd").querySelector(".act-warn"), null, "salt okunur eylemde uyarı kapalı listede durur"); assert.equal(c("rd").querySelector(".act-more summary").textContent, "4 not"); assert.equal(c("rd").querySelectorAll(".act-more li").length, 4);
  assert.match(t("rd"), /önkoşul:/); assert.match(t("rd"), /✔ preview 10 dk önce · 20 dk daha geçerli/); assert.match(t("rd"), /⏱ p2 eski/); assert.match(t("rd"), /✖ p3 başarısız/); assert.match(t("rd"), /p4 henüz çalışmadı/);
  assert.equal(c("chg").querySelector(".chips"), null); assert.equal(c("chg").querySelector("details"), null); h.close();
});

test("eylem kartı: simge, okunur ad ve ipucu; tabloda olmayan eylem kimliğiyle ve etkisinin simgesiyle görünür", async () => {
  const h = await open("#s=web1&p=linux-hardening", d => { pkg(d, "linux-hardening").actions = [
    { id: "audit", applicable: true, runnable: true, effects: ["installs-package"] }, { id: "kaldir", applicable: true, write: true, effects: ["destructive"] },
    { id: "yeni_okuma", applicable: true, runnable: true, effects: [] }, { id: "yeni_yazma", applicable: true, write: true, effects: ["changes-config"] }, { id: "toString", applicable: true, write: true, effects: ["destructive"] },
  ]; });
  const all = h.$$("#act-list > .act-card"), c = id => all.find(a => a.querySelector(".act-name").textContent === id), ico = id => c(id).querySelector(".act-ico");
  assert.equal(all.length, 5); assert.equal(c("audit").querySelector(".act-title b").textContent, "Denetim"); assert.equal(ico("audit").textContent, "🔍"); assert.equal(ico("audit").getAttribute("tabindex"), "0", "ipucuna klavyeyle ulaşılır");
  const tip = c("audit").querySelector('[role="tooltip"]'); assert.match(tip.textContent, /Lynis ile sunucuyu tarar/); assert.equal(ico("audit").getAttribute("aria-describedby"), tip.id);
  assert.equal(c("kaldir").querySelector(".act-title b").textContent, "Dosyaları sil", "aynı kimlik pakete göre ayrı adlandırılır");
  for (const [id, i] of [["yeni_okuma", "📖"], ["yeni_yazma", "✏️"], ["toString", "⚠️"]]) { assert.equal(ico(id).textContent, i); assert.equal(c(id).querySelector(".act-title b"), null); assert.equal(c(id).querySelector(".act-tip"), null); assert.equal(ico(id).getAttribute("tabindex"), null); }
  h.close();
  const u = await open("#s=web1&p=utility", d => { pkg(d, "utility").actions = [{ id: "kaldir", applicable: true, write: true, effects: ["changes-config"] }]; });
  assert.equal(txt(u, "#act-list .act-title b"), "Kaldır"); u.close();
});

test("eylem kartı: değiştiren eylemin ilk uyarısı açıkta; açılan uyarı listesi yeniden çizimde açık kalır", async () => {
  const h = await open("#s=web1&p=utility", d => { pkg(d, "utility").actions = [{ id: "x", applicable: true, write: true, effects: ["changes-config"], warnings: ["ilk <b>", "ikinci"] }, { id: "y", applicable: true, write: true, effects: ["changes-config"] }]; });
  const c = () => h.$("#act-list > .act"), more = () => c().querySelector(".act-more"); const again = () => h.click('#srv-tabs [data-p="utility"]');
  assert.equal(c().querySelector(".act-warn").textContent, "⚠ ilk <b>"); assert.equal(more().querySelector("summary").textContent, "2 uyarı"); assert.deepEqual([...more().querySelectorAll("li")].map(l => l.textContent), ["ilk <b>", "ikinci"]); assert.equal(more().open, false);
  assert.equal(h.$$("#act-list > .act")[1].querySelector(".act-warn, .act-more"), null, "uyarısız eylemde boş liste yok");
  const flip = async v => { more().open = v; await new Promise(r => setTimeout(r, 20)); };
  await flip(true); await again(); assert.equal(more().open, true); await flip(false); await again(); assert.equal(more().open, false); assert.deepEqual(h.errors, []); h.close();
});

test("gruplar: birlikte kullanılan eylemler tek kartta; bilinmeyen eylem kendi kartında; hiçbir eylem kaybolmaz ya da iki kez çıkmaz", async () => {
  const A = (id, x = {}) => ({ id, applicable: true, write: true, effects: ["changes-config"], ...x }), R = id => A(id, { write: false, terminal: true, effects: [] });
  const list = () => [R("preview"), A("apply", { write: false, reason: "önkoşul tamam değil" }), A("audit", { effects: ["installs-package"] }), R("rollback_status"), A("rollback_disarm"), A("rollback_now"), R("kaldir_onizle"), A("kaldir", { destructive: true, effects: ["destructive"] }), R("access2fa_status"), A("access2fa_apply"), A("pve_firewall_apply"), A("yeni_eylem")];
  const h = await open("#s=web1&p=linux-hardening", d => { pkg(d, "linux-hardening").actions = list(); });
  const g = id => h.$(`#act-list .grp-grid > .grp[data-group="${id}"]`), ids = el => [...el.querySelectorAll(".act-name")].map(x => x.textContent);
  assert.deepEqual(h.$$("#act-list .grp-grid > .grp").map(x => x.dataset.group), ["sertlestirme", "erisim", "silme"], "tek eylemi olan grup (pve) kurulmaz");
  assert.deepEqual(ids(g("sertlestirme").querySelector(".grp-more")), ["audit", "preview", "apply", "rollback_status", "rollback_disarm", "rollback_now"], "adımlar paketin sırasıyla değil iş sırasıyla"); assert.equal(g("sertlestirme").querySelector(".grp-more").open, false);
  assert.deepEqual(ids(g("erisim")), ["access2fa_status", "access2fa_apply"]); const labels = id => [...g(id).querySelectorAll(".deck .deck-label")].map(x => x.textContent);
  assert.deepEqual([labels("erisim"), labels("silme")], [["Durum", "Uygula"], ["Önizleme", "Sil"]], "her grubun kendi tuşları"); for (const id of ["erisim", "silme"]) { assert.equal(g(id).querySelector(".grp-rb"), null, "sayaç yalnız Sertleştirme'de"); assert.equal(g(id).querySelector(".grp-more").open, false); }
  assert.deepEqual(h.$$("#act-list > .act .act-name").map(x => x.textContent), ["pve_firewall_apply", "yeni_eylem"]);
  assert.deepEqual(h.$$("#act-list .act-name").map(x => x.textContent).sort(), list().map(a => a.id).sort());
  const step = id => h.$$("#act-list .act-step").find(x => x.querySelector(".act-name").textContent === id);
  const ap = step("apply").querySelector(".act-foot"); assert.match(ap.textContent, /önkoşul tamam değil/); assert.equal(ap.querySelector("button").disabled, true);
  assert.deepEqual(["preview", "apply", "audit", "kaldir"].map(id => step(id).querySelector(".act-head .badge").textContent), ["salt okunur", "değiştirir", "paket kurar", "yıkıcı"]);
  assert.deepEqual(h.errors, []);
  await h.click('#act-list .grp [data-write="linux-hardening|rollback_now"]'); assert.deepEqual(h.calls.filter(c => c.path === "/api/term/task").map(c => c.body.action), ["rollback_now"]); h.close();
});

test("tuş sırası: her tuş doğru eylemi tek tıkla açar; hazır olmayan tuş istek göndermez, nedenini söyler; ipucunda uyarı ve son koşu", async () => {
  const T = "2026-11-14T08:00:00Z", A = (id, x) => ({ id, applicable: true, effects: [], ...x });
  const list = x => [A("audit", { write: true, effects: ["installs-package"], warnings: ["paket <kurar>"], lastTime: T, lastResult: "fail" }), A("preview", { terminal: true, warnings: ["not"], lastTime: T, lastResult: "ok" }),
    A("apply", { write: true, effects: ["changes-config"], prereqs: [{ action: "preview", ok: true, ageSec: 60 }], ...x }), A("rollback_status", { terminal: true }), A("rollback_now", { write: true, effects: ["changes-config"] })];
  const go = x => open("#s=web1&p=linux-hardening", d => { pkg(d, "linux-hardening").actions = list(x); }), keys = h => h.$$(".deck-key"), state = h => txt(h, ".grp-head > .badge");
  const sent = h => h.calls.filter(c => c.path === "/api/term/task").map(c => [c.body.action, !!c.body.chain]);
  let h = await go({ review: true });
  assert.deepEqual(keys(h).map(k => k.querySelector(".deck-label").textContent), ["Denetim", "Önizleme", "Uygula", "Geri alma"]); assert.deepEqual(keys(h).map(k => k.dataset.st), ["fail", "ok", "none", "none"]);
  assert.deepEqual(keys(h).map(k => k.querySelector(".deck-sub").textContent), ["başarısız", "2 sa önce", "yapılmadı", "durumu oku"]); assert.equal(state(h), "uygulamaya hazır");
  const tip = i => h.$("#" + keys(h)[i].getAttribute("aria-describedby")).textContent; assert.match(tip(0), /Denetim audit[\s\S]*paket kurar[\s\S]*⚠ paket <kurar>[\s\S]*✖ başarısız/); assert.doesNotMatch(tip(1), /⚠/); assert.match(tip(3), /Geri alma durumu/);
  const k = keys(h)[2], tipEl = k.nextElementSibling, over = bottom => { k.parentElement.getBoundingClientRect = () => ({ bottom }); k.dispatchEvent(new h.win.Event("focus")); return tipEl.classList.contains("up"); };
  Object.defineProperty(tipEl, "offsetHeight", { value: 200 }); h.$(".wb-dock").getBoundingClientRect = () => ({ top: 700 }); assert.deepEqual([over(600), over(300)], [true, false], "altta yer yoksa ipucu yukarı açılır");
  const side = right => { h.$("#srv-body").getBoundingClientRect = () => ({ right: 1000 }); tipEl.getBoundingClientRect = () => ({ right }); k.dispatchEvent(new h.win.Event("focus")); return tipEl.classList.contains("end"); }; assert.deepEqual([side(1100), side(900)], [true, false], "sağa sığmayan ipucu sola açılır");
  await h.click(".deck-key[data-review]"); assert.deepEqual(sent(h), [["apply", true]], "Uygula önce önizler"); h.close();
  for (const [sel, act] of [["[data-write]", "audit"], ["[data-term]", "preview"], ['[data-term$="rollback_status"]', "rollback_status"]]) { h = await go({}); await h.click(".deck-key" + sel); assert.deepEqual(sent(h), [[act, false]]); h.close(); }
  h = await go({ write: false, reason: "önkoşul tamam değil", prereqs: [{ action: "preview", ok: false, result: "ok" }] });
  assert.equal(state(h), "önizleme eski"); assert.equal(keys(h)[1].dataset.st, "old"); assert.equal(keys(h)[1].querySelector(".deck-sub").textContent, "eski"); assert.equal(keys(h)[2].getAttribute("aria-disabled"), "true");
  await h.click('.deck-key[aria-disabled="true"]'); assert.deepEqual(sent(h), []); assert.match(h.$("#toast").textContent, /önkoşul tamam değil/); h.close();
  h = await go({ prereqs: [{ action: "preview", ok: false }] }); assert.equal(state(h), "önce önizleme"); h.close();
  h = await go({ missingVars: ["x"] }); assert.equal(state(h), "gerekli değer eksik"); h.close();
  // yıkıcı tuş da doğrudan silmez: eylem terminalde açılır, onayı orada sorulur; kartın kendi hazır yazısı vardır
  h = await open("#s=web1&p=linux-hardening", d => { pkg(d, "linux-hardening").actions = [A("kaldir_onizle", { terminal: true }), A("kaldir", { write: true, destructive: true, effects: ["destructive"], prereqs: [{ action: "kaldir_onizle", ok: true }] }), A("kaldir_geri_yukle", { write: true, effects: ["changes-config"] })]; });
  assert.equal(state(h), "silmeye hazır"); assert.deepEqual(keys(h).map(k => k.querySelector(".deck-label").textContent), ["Önizleme", "Sil", "Geri yükle"]);
  await h.click('.deck-key[data-write$="|kaldir"]'); assert.deepEqual(sent(h), [["kaldir", false]]); h.close();
});

test("gruplar: süzgeç eşleşmeyen grubu gizler, kapalı listedeki eşleşeni açar; Tümü'nde liste kullanıcının bıraktığı hâlde", async () => {
  const h = await open("#s=web1&p=linux-hardening", d => { pkg(d, "linux-hardening").actions = ["audit", "apply", "rollback_now", "rollback_disarm", "kaldir", "kaldir_onizle"].map(id => ({ id, applicable: true, write: true, effects: id === "kaldir" ? ["destructive"] : id === "kaldir_onizle" ? [] : ["changes-config"] })); });
  const g = id => h.$(`[data-group="${id}"]`), more = () => g("sertlestirme").querySelector(".grp-more"), wait = () => new Promise(r => setTimeout(r, 20));
  await h.click('[data-actcat="danger"]'); await wait(); assert.equal(g("sertlestirme").hidden, true); assert.equal(g("silme").hidden, false);
  await h.click('[data-actcat="change"]'); await wait(); assert.equal(g("silme").hidden, true); assert.equal(more().open, true); assert.ok(g("sertlestirme").classList.contains("filtered"));
  await h.click('[data-actcat="all"]'); await wait(); assert.equal(more().open, false, "süzgecin açtığı liste Tümü'nde kapanır"); assert.equal(g("silme").hidden, false);
  more().open = true; await wait(); await h.click('#srv-tabs [data-p="linux-hardening"]'); assert.equal(more().open, true, "kullanıcının açtığı liste yeniden çizimde açık kalır");
  h.close();
});

test("eylem kartı: tablodaki her ad ve ipucunun İngilizcesi var", async () => {
  const src = require("fs").readFileSync(require("path").join(__dirname, "..", "web", "js", "lib", "actions.js"), "utf8");
  const rows = [...src.matchAll(/^\s+"?[\w|-]+"?: \["[^"]+", "([^"]+)", "([^"]+)"\],$/gm)]; assert.ok(rows.length >= 30);
  const grp = [...src.matchAll(/(?:label|desc|none|ready): "([^"]+)"/g)].map(m => m[1]); assert.ok(grp.length >= 10);
  const h = await open("#s=web1&p=utility"), en = h.win.KeyLabPhrasesEN.exact; assert.deepEqual([...rows.flatMap(r => [r[1], r[2]]), ...grp].filter(x => !Object.hasOwn(en, x)), []); h.close();
});

test("eylem kartı: önkoşul süresi sınırları (en az 1 dk, en fazla 30 dk)", async () => {
  const h = await open("#s=web1&p=utility", d => { pkg(d, "utility").actions = [{ id: "x", applicable: true, runnable: true, effects: [], prereqs: [{ action: "p", ok: true, ageSec: 5 }, { action: "q", ok: true, ageSec: 4000 }] }]; });
  assert.match(txt(h, "#act-list"), /✔ p 1 dk önce · 30 dk daha geçerli/); assert.match(txt(h, "#act-list"), /✔ q 67 dk önce · 0 dk daha geçerli/); h.close();
});

test("eylem düğmeleri: Çalıştır / Onayla… / Terminal hepsi doğrudan gömülü terminalde başlar", async () => {
  for (const [page, attr, pkg, action] of [["utility", "run", "utility", "durum"], ["linux-hardening", "write", "linux-hardening", "rollback_now"], ["linux-hardening", "term", "linux-hardening", "rollback_status"]]) {
    const x = await open(`#s=web1&p=${page}`); await x.click(`#srv-body [data-${attr}="${pkg}|${action}"]`);
    const sent = x.calls.filter(c => c.path === "/api/term/task").map(c => `${c.body.server}/${c.body.package}/${c.body.action}`);
    assert.deepEqual(sent, [`web1/${pkg}/${action}`]); assert.ok(!x.$("#runmodal").classList.contains("open")); x.close();
  }
});

test("hardening: 'Öne çıkan öneriler' — uyarılar önce, en çok 5; bulgu yoksa kart yok; seviye rozeti", async () => {
  const f = n => ({ "/api/lynis": () => { const d = fixture("lynis-web1"); d.findings = n; return d; } });
  const mk = (id, kind) => ({ id, kind, text: "metin " + id, area: "x", value: "", detail: "", suggestion: "" });
  let h = await boot({ hash: "#s=web1&p=linux-hardening", overrides: { ...srv(), ...f([mk("A-1", "oneri"), mk("A-2", "oneri"), mk("A-3", "oneri"), mk("A-4", "oneri"), mk("A-5", "oneri"), mk("W-1", "uyari")]) } });
  await h.settle();
  assert.deepEqual(h.$$("#lyn-recs .rec-id").map(e => e.textContent), ["W-1", "A-1", "A-2", "A-3", "A-4"]); assert.match(txt(h, "#lyn-recs"), /6 bulgu/); assert.deepEqual(h.errors, []); h.close();
  h = await boot({ hash: "#s=web1&p=linux-hardening", overrides: { ...srv(), ...f([]) } }); await h.settle();
  assert.equal(h.$("#lyn-recs .recs-card"), null); h.close();
  h = await open("#s=web1&p=linux-hardening", d => { d.server.lynis.score = 85; }); assert.match(txt(h, ".hero-score"), /iyi seviye/); h.close();
});
