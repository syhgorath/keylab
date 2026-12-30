"use strict";
/* Paket ayar kartları ve ayar penceresi (component.json "settings" / "setting_cards"). Kart yalnız durum özetini gösterir; pencerede istenen değer
   düzenlenir (Kaydet yalnız .vars dosyasını yazar) ve altında sunucudan okunan değer durur. Durum arka uçtan gelir (pkgsettings.go).
   Tek tık: Sunucudan oku ve Kur / Uygula / Yükselt gömülü terminalde açılır (ayrı onay penceresi yok). */
process.env.TZ = "UTC";
const test = require("node:test");
const assert = require("node:assert/strict");
const { boot, fixture } = require("./harness");
const { mixedHome } = require("./lib/fakejobs");

const set = (id, status, extra) => ({ id, label: "Ad " + id, group: "NTP", card: "saat", var: "v_" + id, applyVia: ["ntp_ayarla"], readAction: "ntp_durum", desired: [], actual: [], status, ...extra });
const SETTINGS = [
  set("kaynak", "drift", { desired: ["0.tr.pool.ntp.org"], actual: ["eski.example.org"], risk: ["time-jump", "uydurma"], riskNote: "risk notu", description: "uzun açıklama" }),
  set("adim", "unreadable", { desired: ["true"], readAction: "", risk: ["time-jump"] }),
  set("platform", "unreadable", { desired: ["y"], readAction: "", note: "bu sunucuda okunamıyor" }),
  set("zone", "match", { card: "sistem", group: "Zaman", desired: ["Europe/Istanbul"], actual: ["Europe_Istanbul"], readAction: "durum", applyVia: ["apply"] }),
  set("dil", "unmanaged", { card: "sistem", group: "Dil", actual: ["unset"], readAction: "durum", applyVia: ["apply"] }),
];
const CARDS = [{ id: "saat", label: "Saat (NTP)", description: "chrony ile saat eşitleme" }, { id: "sistem", label: "Sistem", description: "saat dilimi ve dil" }];
const V = (name, extra) => ({ name, type: "string", default: "", value: "", set: false, group: "G", description: "", ...extra });
const VARS = () => [
  V("v_kaynak", { type: "list[string]", value: "0.tr.pool.ntp.org", set: true }), V("v_adim", { type: "bool", default: "true" }),
  V("v_platform", { value: "y", set: true }), V("v_zone", { value: "Europe/Istanbul", set: true }), V("v_dil"),
];

// state: testin değiştirebildiği sahte sunucu; posts: /api/vars'a yazılanlar
function world(opts = {}) {
  const w = { settings: opts.settings || JSON.parse(JSON.stringify(SETTINGS)), cards: opts.cards === undefined ? CARDS : opts.cards, vars: opts.vars || VARS(), posts: [], reply: opts.reply, catalog: opts.catalog, f: opts.f, run: opts.run };
  const server = u => {
    const d = fixture("server-" + u.searchParams.get("name")); d.server.up = true;
    const p = d.packages.find(x => x.id === "utility"), base = p.actions.find(a => a.id === "durum");
    const mk = (id, extra) => ({ ...JSON.parse(JSON.stringify(base)), id, keys: {}, applicable: true, runnable: false, write: false, terminal: false, destructive: false, effects: [], requires: [], prereqs: [], lastTime: "", lastResult: "", ...extra });
    p.actions = p.actions.filter(a => !["durum", "preview", "apply", "ntp_durum", "ntp_ayarla"].includes(a.id));
    p.actions.push(mk("durum", { runnable: true }), mk("ntp_durum", { runnable: true }), mk("preview", { terminal: true }),
      mk("ntp_ayarla", { write: true, effects: ["changes-config"], requires: ["preview"] }), mk("apply", { effects: ["changes-config"], requires: ["preview"], reason: "önce preview" }));
    if (w.catalog) p.actions.push(mk("kurulum_durum", { runnable: true }));
    p.settings = w.settings; p.settingCards = w.cards || undefined;
    if (w.f) w.f(p);
    return d;
  };
  w.overrides = {
    "/api/home": mixedHome, "/api/server": server,
    "/api/term/task": opts.task || { id: "k1", kind: "task", title: "utility · eylem" }, "/api/term/close": { ok: true }, "/api/term/resize": { ok: true }, "/api/term/input": { ok: true },
    "/api/vars": (u, { method, body }) => {
      if (method !== "POST") return { vars: JSON.parse(JSON.stringify(w.vars)) };
      w.posts.push(body);
      const r = w.reply && w.reply(body);
      if (r) return r;
      const v = w.vars.find(x => x.name === body.name); v.set = body.action === "set"; v.value = v.set ? body.value : "";
      return { ok: true };
    },
  };
  if (w.run !== undefined) w.overrides["/api/run"] = w.run;
  return w;
}
const open = async opts => {
  const w = world(opts);
  const h = await boot({ hash: "#s=web1&p=linux-hardening", overrides: w.overrides });
  await h.click('#srv-tabs [data-p="utility"]');
  h.w = w; return h;
};
const txt = el => el.textContent.replace(/\s+/g, " ").trim();
const cardEl = (h, id) => h.$(`#srv-body [data-setcard="${id}"]`);
const openCard = (h, id) => h.click(`#srv-body [data-setopen="${id}"]`);
const modal = h => h.$("#setmodal");
const isOpen = h => modal(h).classList.contains("open");
const field = (h, id) => h.$(`#set-body .set-field[data-set="${id}"]`);
const ctl = (h, name) => h.$(`#set-body [data-var="${name}"]`);
const btns = h => [...h.$$("#set-reads .btn"), ...h.$$("#set-acts .btn")].map(txt);
const btn = (h, text) => [...h.$$("#set-reads .btn"), ...h.$$("#set-acts .btn")].find(b => txt(b) === text);
const edit = async (h, name, value) => { const el = ctl(h, name); if (el.type === "checkbox") el.checked = value; else el.value = value; el.dispatchEvent(new h.win.Event(el.type === "checkbox" ? "change" : "input", { bubbles: true })); await h.settle(); };
const esc = async h => { h.doc.dispatchEvent(new h.win.KeyboardEvent("keydown", { key: "Escape", bubbles: true })); await h.settle(); };

test("kartlar paketin bildirdiği sırayla; rozet durum özeti, ayrıntı kartta yok; sayfa açılınca hiçbir şey çalışmaz", async () => {
  const h = await open();
  assert.deepEqual(h.$$("#srv-body [data-setcard]").map(c => [c.dataset.setcard, txt(c.querySelector(".app-title span")), txt(c.querySelector(".app-title .badge"))]),
    [["saat", "Saat (NTP)", "1 sapma"], ["sistem", "Sistem", "uyumlu"]]);
  assert.match(txt(cardEl(h, "saat")), /chrony ile saat eşitleme.*Son okuma: henüz okunmadı.*Ayarlar/);
  assert.doesNotMatch(txt(cardEl(h, "saat")), /0\.tr\.pool/);
  assert.ok(!isOpen(h));
  assert.equal(h.w.posts.length, 0); assert.equal(h.calls.filter(c => c.method === "POST").length, 0);
  assert.deepEqual(h.errors, []); h.close();
});

test("katalog sayfasında kartlar mağazanın başında; 'Tümü' sayar, kurulu süzgeci gizler; eski 'Saat ve NTP' kartı yok", async () => {
  const h = await open({ catalog: true, f: p => { const k = p.actions.find(a => a.id === "kurulum_durum"); k.keys = { kurulu: "docker:docker", portlar: "yok" }; } });
  const grid = h.$$("#store-grid > .app-card");
  assert.deepEqual(grid.slice(0, 2).map(c => c.dataset.setcard), ["saat", "sistem"]);
  assert.equal(h.$("#srv-body .ntp-card"), null);
  assert.equal(txt(h.$('[data-sf="all"]')), `Tümü ${grid.length}`);
  await h.click('[data-sf="on"]'); assert.equal(cardEl(h, "saat").hidden, true);
  await h.click('[data-sf="all"]'); assert.equal(cardEl(h, "saat").hidden, false);
  h.close();
  const eski = await open({ catalog: true, settings: [] });
  assert.ok(eski.$("#srv-body .ntp-card"), "settings'siz sürümde eski kart"); eski.close();
});

test("kart bildirilmemişse değişken grubu kart olur", async () => {
  const h = await open({ cards: null });
  assert.deepEqual(h.$$("#srv-body [data-setcard]").map(c => [c.dataset.setcard, txt(c.querySelector(".app-title span"))]),
    [["g:NTP", "NTP"], ["g:Zaman", "Zaman"], ["g:Dil", "Dil"]]);
  await openCard(h, "g:Zaman"); assert.equal(h.$("#set-title").textContent, "Zaman"); assert.ok(field(h, "zone")); h.close();
});

test("pencere: istenen değer kutuda, sunucudaki değer ve durum altında; seçenekler ayrı bölümde", async () => {
  const h = await open();
  await openCard(h, "saat");
  assert.ok(isOpen(h)); assert.equal(h.$("#set-title").textContent, "Saat (NTP)");
  assert.match(txt(h.$("#set-sub")), /Sunucu: web1 · Son okuma: henüz okunmadı/);
  assert.equal(h.calls.filter(c => c.path === "/api/vars?server=web1&package=utility").length >= 1, true);
  assert.equal(ctl(h, "v_kaynak").value, "0.tr.pool.ntp.org");
  assert.equal(ctl(h, "v_adim").type, "checkbox"); assert.equal(ctl(h, "v_adim").checked, true, "ayarsız: varsayılan");
  const k = field(h, "kaynak");
  assert.equal(txt(k.querySelector('[data-live="state"]')), "⚠ sapma");
  assert.match(txt(k.querySelector('[data-live="have"]')), /Sunucuda:.*eski\.example\.org/);
  assert.match(txt(k.querySelector(".set-l .set-desc")), /uzun açıklama.*risk notu/, "açıklama tıklamadan görünür"); assert.ok(k.querySelector(".set-r [data-var]"), "denetim sağ sütunda");
  assert.deepEqual([...k.querySelectorAll(".set-fhead .badge")].map(txt), ["saati sıçratır", "değiştirilmiş", "⚠ sapma"], "sözlük dışı risk gösterilmez");
  assert.match(txt(field(h, "platform")), /okunamaz.*bu sunucuda okunamıyor/);
  const opts = h.$("#set-body .set-optbox");
  assert.deepEqual([...opts.querySelectorAll(".set-opt")].map(o => o.dataset.set), ["adim"]); assert.doesNotMatch(txt(opts), /okunamaz/);
  assert.deepEqual(btns(h), ["Sunucudan oku", "Kaydet", "Uygula"]);
  assert.ok(btn(h, "Kaydet").disabled); assert.ok(!btn(h, "Uygula").disabled, "önizleme önkoşulu aranmaz: zincirin içinde");
  assert.equal(btn(h, "Uygula").dataset.action, "ntp_ayarla");
  await h.click("#set-x"); assert.ok(!isOpen(h));
  await openCard(h, "sistem");
  assert.equal(txt(field(h, "zone").querySelector('[data-live="have"] .chip')), "Europe/Istanbul", "uyumluysa istenen yazım");
  assert.equal(btn(h, "Uygula").dataset.action, "apply"); assert.ok(!btn(h, "Uygula").disabled);
  assert.deepEqual(h.errors, []); h.close();
});

test("değişiklik: Kaydet açılır; sayfa tazelenince yazılan silinmez, durum yenilenir", async () => {
  const h = await open();
  await openCard(h, "saat");
  await edit(h, "v_kaynak", "yeni.example.org");
  assert.ok(!btn(h, "Kaydet").disabled);
  assert.ok(!btn(h, "Uygula").disabled, "Uygula önce kendisi kaydeder"); assert.ok(!btn(h, "Sunucudan oku").disabled);
  h.w.settings[0].status = "match"; h.w.settings[0].desired = ["a"]; h.w.settings[0].actual = ["a"];
  await h.click('#srv-tabs [data-p="linux-hardening"]'); await h.click('#srv-tabs [data-p="utility"]');
  h.win.dispatchEvent(new h.win.CustomEvent("keylab:taskexit", { detail: { server: "web1", pkg: "utility", action: "preview", code: 0 } })); await h.settle();
  assert.equal(ctl(h, "v_kaynak").value, "yeni.example.org", "yazılan değer korunur");
  assert.equal(txt(field(h, "kaynak").querySelector('[data-live="state"]')), "✔ uyumlu", "sunucu tarafı yenilenir");
  await edit(h, "v_kaynak", "0.tr.pool.ntp.org");
  assert.ok(btn(h, "Kaydet").disabled, "eski değere dönünce değişiklik yok"); assert.ok(!btn(h, "Uygula").disabled);
  h.close();
});

test("düğmeler yerinde kalır: kutudan çıkışta gelen 'change' ve sayfa tazelemesi tıklanmakta olan düğmeyi sökmez", async () => {
  const h = await open();
  await openCard(h, "saat");
  await edit(h, "v_kaynak", "yeni.example.org");
  const save = btn(h, "Kaydet"), check = btn(h, "Sunucudan oku");
  ctl(h, "v_kaynak").dispatchEvent(new h.win.Event("change", { bubbles: true })); await h.settle();
  h.win.dispatchEvent(new h.win.CustomEvent("keylab:taskexit", { detail: { server: "web1", pkg: "utility", action: "preview", code: 0 } })); await h.settle();
  assert.equal(btn(h, "Kaydet"), save); assert.equal(btn(h, "Sunucudan oku"), check);
  await h.click(save); assert.equal(h.w.posts.length, 1); h.close();
});

test("kaydet: yalnız değişenler yazılır; boş bırakılan satır silinir; pencere açık kalır ve sunucuya eylem başlatılmaz", async () => {
  const h = await open();
  await openCard(h, "saat");
  await edit(h, "v_kaynak", "  yeni.example.org  "); await edit(h, "v_adim", false);
  await h.click(btn(h, "Kaydet"));
  assert.deepEqual(h.w.posts.map(p => [p.server, p.package, p.name, p.value, p.action, p.ack]),
    [["web1", "utility", "v_kaynak", "yeni.example.org", "set", false], ["web1", "utility", "v_adim", "false", "set", false]]);
  assert.ok(isOpen(h)); assert.match(txt(h.$("#set-msg")), /Kaydedildi/); assert.ok(btn(h, "Kaydet").disabled);
  assert.equal(ctl(h, "v_kaynak").value, "yeni.example.org");
  await edit(h, "v_kaynak", ""); await h.click(btn(h, "Kaydet"));
  assert.deepEqual(h.w.posts.at(-1).action, "unset"); assert.equal(h.w.posts.length, 3);
  assert.equal(h.calls.filter(c => c.method === "POST" && c.path !== "/api/vars").length, 0);
  assert.deepEqual(h.errors, []); h.close();
});

test("kaydet: uyarı eşiği ikinci tıklamayla onaylanır", async () => {
  const h = await open({ reply: b => (b.name === "v_kaynak" && !b.ack ? { status: 409, body: { error: "riskli değer.", needAck: true } } : null) });
  await openCard(h, "saat");
  await edit(h, "v_kaynak", "x.example.org"); await h.click(btn(h, "Kaydet"));
  assert.match(txt(h.$("#set-msg")), /riskli değer\. Yine de kaydetmek için tekrar tıklayın/);
  assert.ok(btn(h, "Onayla ve kaydet")); assert.equal(h.w.posts.length, 1);
  await h.click(btn(h, "Onayla ve kaydet"));
  assert.equal(h.w.posts[1].ack, true); assert.match(txt(h.$("#set-msg")), /Kaydedildi/); h.close();
});

test("kaydet: onay isteyen değer değiştirilirse onay sıfırlanır", async () => {
  const h = await open({ reply: b => (!b.ack ? { status: 409, body: { error: "riskli", needAck: true } } : null) });
  await openCard(h, "saat");
  await edit(h, "v_kaynak", "a"); await h.click(btn(h, "Kaydet")); assert.ok(btn(h, "Onayla ve kaydet"));
  await edit(h, "v_kaynak", "b"); assert.ok(btn(h, "Kaydet")); await h.click(btn(h, "Kaydet"));
  assert.deepEqual(h.w.posts.map(p => [p.value, p.ack]), [["a", false], ["b", false]]); h.close();
});

test("kaydet: hata gösterilir, değişiklik korunur", async () => {
  const h = await open({ reply: () => ({ status: 400, body: { error: "geçersiz değer" } }) });
  await openCard(h, "saat");
  await edit(h, "v_kaynak", "bad"); await h.click(btn(h, "Kaydet"));
  assert.match(txt(h.$("#set-msg")), /v_kaynak: geçersiz değer/); assert.equal(ctl(h, "v_kaynak").value, "bad"); assert.ok(!btn(h, "Kaydet").disabled);
  await h.click(btn(h, "Uygula")); assert.deepEqual(tasks(h), [], "kaydedilemeyen değerle zincir açılmaz");
  h.close();
});

test("kaydedilmemiş değişiklikle kapatma ikinci tıklama ister; Esc de aynı", async () => {
  const h = await open();
  await openCard(h, "saat"); await esc(h); assert.ok(!isOpen(h), "temizken Esc kapatır");
  await openCard(h, "saat"); await edit(h, "v_kaynak", "z");
  await h.click("#set-x"); assert.ok(isOpen(h)); assert.match(txt(h.$("#set-msg")), /Kaydedilmemiş değişiklik/);
  await esc(h); assert.ok(!isOpen(h));
  await openCard(h, "saat"); assert.equal(ctl(h, "v_kaynak").value, "0.tr.pool.ntp.org", "atılan değişiklik geri gelmez"); assert.equal(h.w.posts.length, 0); h.close();
});

const tasks = h => h.calls.filter(c => c.method === "POST" && c.path === "/api/term/task").map(c => { const { rows, cols, ...x } = JSON.parse(JSON.stringify(c.body)); return x; });
const termOpen = h => h.$("#termmodal").classList.contains("open");

test("Sunucudan oku: ayrı onay penceresi olmadan doğrudan terminalde açılır; ayar penceresi gizlenir", async () => {
  const h = await open();
  await openCard(h, "saat");
  await h.click(btn(h, "Sunucudan oku"));
  assert.deepEqual(tasks(h), [{ server: "web1", package: "utility", action: "ntp_durum" }]);
  assert.ok(termOpen(h)); assert.ok(!h.$("#runmodal").classList.contains("open"));
  assert.ok(modal(h).classList.contains("behind")); assert.ok(isOpen(h));
  assert.deepEqual(h.errors, []); h.close();
});

test("Uygula: tek tık zinciri terminalde açar; onay penceresi, snapshot kutusu ve Önizle yok", async () => {
  const h = await open();
  await openCard(h, "saat");
  await h.click(btn(h, "Uygula"));
  assert.deepEqual(tasks(h), [{ server: "web1", package: "utility", action: "ntp_ayarla", chain: true }]);
  assert.ok(termOpen(h)); assert.ok(!h.$("#runmodal").classList.contains("open")); assert.equal(h.w.posts.length, 0);
  assert.match(h.$("#toast").textContent, /terminalde çalışıyor/); assert.deepEqual(h.errors, []); h.close();
});

test("Uygula: kaydedilmemiş değer önce kaydedilir; uyarı onayı gerekiyorsa ikinci tıklama ister", async () => {
  const h = await open({ reply: b => (!b.ack ? { status: 409, body: { error: "riskli", needAck: true } } : null) });
  await openCard(h, "saat");
  await edit(h, "v_kaynak", "x.example.org"); await h.click(btn(h, "Uygula"));
  assert.deepEqual(tasks(h), [], "onay verilmeden zincir açılmaz"); assert.match(txt(h.$("#set-msg")), /riskli/);
  await h.click(btn(h, "Uygula"));
  assert.deepEqual(h.w.posts.map(p => p.ack), [false, true]); assert.equal(tasks(h).length, 1);
  assert.deepEqual(h.calls.filter(c => c.method === "POST" && c.path !== "/api/term/ticket").map(c => c.path), ["/api/vars", "/api/vars", "/api/term/task"]); h.close();
});

test("zincir başlatılamazsa söylenir; yıkıcı ve adlı düğmeler; eksik değişkende kapalı", async () => {
  const h = await open({ task: { status: 409, body: "bu sunucuda zaten çalışan bir eylem var" } });
  await openCard(h, "saat"); await h.click(btn(h, "Uygula"));
  assert.equal(h.$("#toast").textContent, "Eylem başlatılamadı: bu sunucuda zaten çalışan bir eylem var"); assert.ok(!modal(h).classList.contains("behind")); h.close();
  const rows = [set("kaynak", "drift", { desired: ["8080"], applyVia: ["nginx_kur", "nginx_yukselt"] })];
  const k = await open({ settings: rows, cards: [CARDS[0]], f: p => {
    const base = p.actions.find(a => a.id === "ntp_ayarla");
    p.actions.push({ ...base, id: "nginx_kur" }, { ...base, id: "nginx_yukselt", destructive: true, effects: ["destructive"] });
  } });
  await openCard(k, "saat"); assert.deepEqual(btns(k), ["Sunucudan oku", "Kaydet", "Kur", "Yükselt"]);
  assert.ok(btn(k, "Yükselt").classList.contains("dangerbtn")); await k.click(btn(k, "Yükselt"));
  assert.deepEqual(tasks(k), [{ server: "web1", package: "utility", action: "nginx_yukselt", chain: true }]); k.close();
  const e = await open({ f: p => { p.actions.find(a => a.id === "ntp_ayarla").missingVars = ["v_zorunlu"]; } });
  await openCard(e, "saat"); assert.ok(btn(e, "Uygula").disabled); assert.match(btn(e, "Uygula").title, /v_zorunlu/); e.close();
});

// Erişim koruması benzeri kart: iki aç/kapa ayarı, ortak Kur, ayrı kapatma eylemleri
const korumaOpen = ({ totp = {}, knock = {}, srvKnock = {}, vals = {}, extra = [], vars = [], reply, overrides } = {}) => {
  const base = { bool: true, label: "", status: "match", desired: ["true"], actual: ["true"] };
  const settings = [set("totp", "match", { ...base, label: "Kod", applyVia: ["x_apply", "x_disable"], ...totp }), set("knock", "match", { ...base, label: "Vuruş", knock: true, applyVia: ["x_apply", "x_knock_disable"], ...knock }), ...extra];
  const w = { settings, cards: [{ ...CARDS[0], flow: ["preview", "x_apply"] }], reply,
    vars: [V("v_totp", { type: "bool", default: "false", value: vals.totp ?? "true", set: true }), V("v_knock", { type: "bool", default: "false", value: vals.knock ?? "true", set: true }), ...vars],
    f: p => { const a = p.actions.find(x => x.id === "ntp_ayarla");
      p.actions.push({ ...a, id: "x_apply" }, { ...a, id: "x_disable" }, { ...a, id: "x_knock_disable" }); } };
  const wd = world(w), server = wd.overrides["/api/server"];
  wd.srvKnock = { enabled: true, hasSeq: true, hint: "7••1", proto: "tcp", delay: "300", ...srvKnock };
  wd.overrides["/api/server"] = u => ({ ...server(u), knock: wd.srvKnock });
  Object.assign(wd.overrides, overrides && overrides(wd));
  return boot({ hash: "#s=web1&p=linux-hardening", overrides: wd.overrides }).then(async h => { await h.click('#srv-tabs [data-p="utility"]'); h.w = wd; await openCard(h, "saat"); return h; });
};
const acts = (h, id) => [...field(h, id).querySelectorAll('[data-live="acts"] .btn')].map(b => txt(b) + (b.disabled ? " (kapalı)" : ""));
const act = (h, id, text) => [...field(h, id).querySelectorAll('[data-live="acts"] .btn')].find(b => txt(b) === text);
const press = async (h, id, text) => { act(h, id, text).click(); await h.settle(); };
const chains = h => h.calls.filter(c => c.method === "POST" && c.path === "/api/term/task").map(c => c.body.action);

test("kapatma eylemi olan kartta her ayarın kendi düğmeleri var; altta ortak düğme kalmaz, aç/kapa değeri okunur yazılır", async () => {
  const h = await korumaOpen();
  assert.deepEqual(acts(h, "totp"), ["Kaydet (kapalı)", "Kur", "Sunucuda kapat"]);
  assert.deepEqual(acts(h, "knock"), ["Değiştir…", "Diziyi sil (kapalı)", "Kaydet (kapalı)", "Kur", "Sunucuda kapat"]);
  assert.deepEqual(btns(h), ["Sunucudan oku"]); assert.equal(txt(h.$("#set-acts [data-flow]")), "Kur sırasıyla: preview → x_apply");
  assert.equal(act(h, "totp", "Sunucuda kapat").dataset.action, "x_disable"); assert.equal(act(h, "knock", "Sunucuda kapat").dataset.action, "x_knock_disable");
  assert.ok(act(h, "knock", "Sunucuda kapat").classList.contains("dangerbtn"), "kapatma düğmesi Kur ile aynı görünmez"); assert.ok(act(h, "knock", "Kur").classList.contains("primary"));
  assert.match(txt(field(h, "totp").querySelector('[data-live="have"]')), /Sunucuda:\s*açık/); assert.match(txt(field(h, "knock")), /Vuruş dizisi:\s*7••1/);
  assert.deepEqual(h.errors, []); h.close();
});

test("ayar başına Kaydet: yalnız o ayar yazılır, öbür kutudaki kaydedilmemiş değer yerinde kalır", async () => {
  const h = await korumaOpen({ vals: { totp: "false", knock: "false" }, extra: [set("ad", "match", { applyVia: ["x_apply"], desired: ["true"], actual: ["true"] })], vars: [V("v_ad", { value: "eski", set: true })] });
  assert.match(txt(field(h, "ad")), /Sunucuda:\s*true/, "aç/kapa olmayan değer çevrilmez");
  await edit(h, "v_totp", true); await edit(h, "v_knock", true); await edit(h, "v_ad", "yeni");
  await press(h, "totp", "Kaydet");
  assert.deepEqual(h.w.posts.map(p => [p.name, p.value]), [["v_totp", "true"]]);
  assert.equal(ctl(h, "v_knock").checked, true); assert.equal(ctl(h, "v_ad").value, "yeni"); assert.ok(!act(h, "knock", "Kaydet").disabled); assert.ok(act(h, "totp", "Kaydet").disabled);
  await press(h, "knock", "Kur");
  assert.deepEqual(h.w.posts.map(p => p.name), ["v_totp", "v_knock"], "Kur yalnız kendi ayarını kaydeder"); assert.deepEqual(chains(h), ["x_apply"]);
  assert.deepEqual(h.errors, []); h.close();
});

test("ayar başına uyarı onayı: yalnız o ayarın düğmesi 'Onayla ve kaydet' olur", async () => {
  const h = await korumaOpen({ vals: { totp: "false", knock: "false" }, reply: b => (b.ack ? null : { status: 409, body: { needAck: true, error: "riskli" } }) });
  await edit(h, "v_knock", true); await press(h, "knock", "Kaydet");
  assert.ok(act(h, "knock", "Onayla ve kaydet")); assert.ok(act(h, "totp", "Kaydet"));
  await press(h, "knock", "Onayla ve kaydet"); assert.equal(h.w.posts[1].ack, true); assert.ok(act(h, "knock", "Kaydet").disabled); h.close();
});

test("işaret kaldırılınca Kur çıkmaz, son okumada açık olduğu ve Sunucuda kapat gerektiği yazar", async () => {
  const h = await korumaOpen();
  assert.doesNotMatch(txt(field(h, "knock")), /kapatmaz/);
  await edit(h, "v_knock", false);
  assert.deepEqual(acts(h, "knock").slice(2), ["Kaydet", "Sunucuda kapat"]); assert.match(txt(field(h, "knock")), /sunucudakini kapatmaz: son okumada sunucuda açıktı.*Sunucuda kapat düğmesine basın/);
  assert.doesNotMatch(txt(field(h, "totp")), /kapatmaz/); assert.ok(act(h, "totp", "Kur")); h.close();
});

test("Kapat: istenen değeri kapalı yapıp kaydeder, sonra kapatma eylemini terminalde açar; yazılamazsa eylem başlamaz", async () => {
  const h = await korumaOpen({ vals: { totp: "false" } });
  await edit(h, "v_totp", true); // öbür satırdaki kaydedilmemiş değişiklik bu düğmeyle yazılmaz
  await press(h, "knock", "Sunucuda kapat");
  assert.deepEqual(h.w.posts.map(p => [p.name, p.value]), [["v_knock", "false"]]); assert.deepEqual(chains(h), ["x_knock_disable"]);
  assert.deepEqual(h.errors, []); h.close();
  const g = await korumaOpen({ reply: () => ({ status: 500, body: { error: "yazılamadı" } }) });
  await press(g, "totp", "Sunucuda kapat"); assert.deepEqual(chains(g), []); assert.match(g.$("#set-msg").textContent, /yazılamadı/); g.close();
});

test("sunucuda zaten kapalıysa Kapat kapalıdır; okuma eskimişse açık kalır", async () => {
  const off = { status: "drift", actual: ["false"] };
  const h = await korumaOpen({ knock: off }); assert.ok(act(h, "knock", "Sunucuda kapat").disabled); assert.match(act(h, "knock", "Sunucuda kapat").title, /zaten kapalı/); assert.ok(!act(h, "knock", "Diziyi sil").disabled); h.close();
  const g = await korumaOpen({ knock: { ...off, stale: true } }); assert.ok(!act(g, "knock", "Sunucuda kapat").disabled); g.close();
  const u = await korumaOpen({ knock: { status: "unknown", actual: [] } }); assert.ok(!act(u, "knock", "Sunucuda kapat").disabled); u.close();
});

test("vuruş dizisi: yokken Kur kapalı ve girme düğmesi formu açar; silme iki tıklama ister ve sayfayı yeniler", async () => {
  const h = await korumaOpen({ srvKnock: { enabled: false, hasSeq: false, hint: "" }, knock: { status: "drift", actual: ["false"] }, overrides: () => ({ "/api/knock": { enabled: false, hasSeq: false, proto: "tcp", delay: "300" } }) });
  assert.ok(act(h, "knock", "Kur").disabled); assert.match(act(h, "knock", "Kur").title, /dizisini kaydedin/); assert.ok(!act(h, "totp", "Kur").disabled);
  assert.equal(act(h, "knock", "Diziyi sil"), undefined);
  await press(h, "knock", "Diziyi gir…"); assert.ok(h.$("#dlg").classList.contains("open")); assert.equal(h.$("#dlg-title").textContent, "Port knocking"); h.close();
  const g = await korumaOpen({ knock: { status: "drift", actual: ["false"] }, overrides: w => ({ "/api/knock": (u, { body }) => { w.sent = body; w.srvKnock = { enabled: false, hasSeq: false }; return { ok: true }; } }) });
  await press(g, "knock", "Diziyi sil"); assert.equal(g.w.sent, undefined);
  await press(g, "knock", "Emin misiniz? Tekrar tıklayın"); assert.deepEqual(g.w.sent, { name: "web1", action: "disable" });
  assert.match(txt(field(g, "knock")), /Vuruş dizisi:\s*kayıtlı değil/); assert.match(g.$("#set-msg").textContent, /Dizi silindi/); assert.deepEqual(g.errors, []); g.close();
  const e = await korumaOpen({ knock: { status: "unknown", actual: [] }, overrides: () => ({ "/api/knock": { status: 409, body: "sunucu hâlâ vuruş istiyor" } }) });
  await press(e, "knock", "Diziyi sil"); await press(e, "knock", "Emin misiniz? Tekrar tıklayın");
  assert.match(e.$("#set-msg").textContent, /✖ sunucu hâlâ vuruş istiyor/); assert.ok(act(e, "knock", "Diziyi sil")); e.close();
});

test("ayrı düğmeli kartta seçenek satırları alttaki ortak Kaydet ile yazılır; aynı adlı iki kapatma eylemi adıyla", async () => {
  const h = await korumaOpen({ totp: { applyVia: ["x_apply", "x_disable", "x_knock_disable"] }, extra: [set("sec", "unreadable", { desired: ["true"], readAction: "" })], vars: [V("v_sec", { type: "bool", default: "true" })] });
  assert.deepEqual(acts(h, "totp").slice(2), ["Sunucuda kapat: x_disable", "Sunucuda kapat: x_knock_disable"]);
  assert.deepEqual(btns(h), ["Sunucudan oku", "Kaydet"]); await edit(h, "v_sec", false); await h.click("#set-acts [data-save]");
  assert.deepEqual(h.w.posts.map(p => [p.name, p.value]), [["v_sec", "false"]]); h.close();
});

test("zincir bitince güncel okumalar yeniden koşmaz; yalnız toparlanmamış sağlık özeti okunur", async () => {
  const saglam = await open({ run: fakeRun() });
  await openCard(saglam, "saat"); await saglam.click(btn(saglam, "Uygula"));
  await exitEvent(saglam, "ntp_ayarla"); await advance(saglam, 60000); assert.deepEqual(runs(saglam), []); saglam.close();
  const hasta = await open({ run: fakeRun(), cards: sickCards() });
  await openCard(hasta, "saat"); await hasta.click(btn(hasta, "Uygula"));
  await exitEvent(hasta, "ntp_ayarla"); await advance(hasta, 5000); await finishRound(hasta, 1);
  assert.deepEqual(reads(hasta), ["ntp_durum"]);
  // aynı eylem sonradan zincirsiz biterse (Genel eylemler) bütün okumalar koşar
  await exitEvent(hasta, "ntp_ayarla"); await advance(hasta, 5000); await finishRound(hasta, 2);
  assert.deepEqual(reads(hasta).slice(1), ["durum", "ntp_durum"]); assert.deepEqual(hasta.errors, []); hasta.close();
});

test("zincirin okumadığı kartta okuma eskidiyse arka planda yalnız o yenilenir (ayar ya da sağlık özeti)", async () => {
  const eskiAyar = SETTINGS.map(x => (x.id === "zone" ? { ...x, stale: true } : x));
  const a = await open({ run: fakeRun(), settings: eskiAyar });
  await openCard(a, "saat"); await a.click(btn(a, "Uygula"));
  await exitEvent(a, "ntp_ayarla"); await advance(a, 4000); assert.deepEqual(runs(a), []);
  await advance(a, 1000); await finishRound(a, 1); await advance(a, 60000);
  assert.deepEqual(reads(a), ["durum"], "güncel olan ntp_durum yeniden okunmaz"); assert.deepEqual(a.errors, []); a.close();
  const ozet = await open({ run: fakeRun(), cards: [CARDS[0], { ...CARDS[1], readAction: "durum", stale: true }] });
  await openCard(ozet, "saat"); await ozet.click(btn(ozet, "Uygula"));
  await exitEvent(ozet, "ntp_ayarla"); await advance(ozet, 5000); await finishRound(ozet, 1); await advance(ozet, 60000);
  assert.deepEqual(reads(ozet), ["durum"]); assert.deepEqual(ozet.errors, []); ozet.close();
});

test("yeni eylem başlatılınca bekleyen arka plan okuması bırakılır", async () => {
  const h = await open({ run: fakeRun() });
  await exitEvent(h, "ntp_ayarla"); await advance(h, 2000);
  await openCard(h, "saat"); await h.click(btn(h, "Uygula")); assert.equal(tasks(h).length, 1);
  await advance(h, 60000); assert.deepEqual(runs(h), [], "eylem sürerken okuma koşmaz"); assert.deepEqual(h.errors, []); h.close();
});

test("üstte ortak iletişim penceresi (ör. Python denetimi) varken Esc yalnız onu kapatır", async () => {
  const h = await open();
  await openCard(h, "saat");
  h.$("#dlg").classList.add("open"); await h.settle();
  assert.ok(modal(h).classList.contains("behind"));
  await esc(h);
  assert.ok(!h.$("#dlg").classList.contains("open")); assert.ok(isOpen(h)); assert.ok(!modal(h).classList.contains("behind"));
  await esc(h); assert.ok(!isOpen(h)); h.close();
});

test("yönetilmeyen kartta uygulama düğmesi yok; birden çok uygulama eylemi adıyla; eskimiş okuma kartta uyarılır", async () => {
  const h = await open({ settings: [set("kaynak", "unmanaged", { readAction: "ntp_durum" })] });
  await openCard(h, "saat"); assert.deepEqual(btns(h), ["Sunucudan oku", "Kaydet"]); h.close();
  const iki = await open({ settings: [set("kaynak", "match", { desired: ["a"], actual: ["a"], stale: true }), set("adim", "drift", { desired: ["2"], applyVia: ["apply"] })] });
  assert.deepEqual([...cardEl(iki, "saat").querySelectorAll(".app-title .badge")].map(txt), ["1 sapma", "güncel olmayabilir"]);
  await openCard(iki, "saat"); assert.deepEqual(btns(iki), ["Sunucudan oku", "Kaydet", "Uygula: ntp_ayarla", "Uygula: apply"]); iki.close();
});

const H = (label, value, state, unit) => ({ label, value, state, unit });
const healthCards = (extra, items) => [{ ...CARDS[0], readAction: "ntp_durum", health: items, ...extra }, CARDS[1]];

test("sağlık özeti kartta ve pencerede: sözcükler okunur yazılır, birim eklenir, sorun varsa kart yalnız yeşil görünmez", async () => {
  const iyi = [set("kaynak", "match", { desired: ["a"], actual: ["a"] })].concat(SETTINGS.slice(3));
  const h = await open({ settings: iyi, cards: healthCards({}, [H("Senkron", "no", "warn"), H("Servis", "active", "ok"), H("Ofset", "-0.5", "ok", "ms"), H("Kaynak", "unknown", "", "ms")]) });
  const card = cardEl(h, "saat");
  assert.deepEqual([...card.querySelectorAll(".app-title .badge")].map(txt), ["uyumlu", "⚠ dikkat"]);
  assert.deepEqual([...card.querySelectorAll(".set-hitem")].map(i => [txt(i), i.dataset.st]),
    [["Senkron hayır", "warn"], ["Servis çalışıyor", "ok"], ["Ofset -0.5 ms", "ok"], ["Kaynak bilinmiyor", ""]]);
  assert.equal(cardEl(h, "sistem").querySelector(".set-health"), null, "özet bildirmeyen kartta yok");
  await openCard(h, "saat");
  assert.equal(h.$("#set-body").firstElementChild.id, "set-health", "pencerenin başında");
  assert.equal(h.$$("#set-health .set-hitem").length, 4);
  h.w.cards[0].health = [H("Senkron", "yes", "ok")];
  h.win.dispatchEvent(new h.win.CustomEvent("keylab:taskexit", { detail: { server: "web1", pkg: "utility", action: "ntp_durum", code: 0 } })); await h.settle();
  assert.deepEqual(h.$$("#set-health .set-hitem").map(txt), ["Senkron evet"], "okuma sonrası tazelenir");
  assert.deepEqual([...cardEl(h, "saat").querySelectorAll(".app-title .badge")].map(txt), ["uyumlu"]);
  assert.deepEqual(h.errors, []); h.close();
});

test("sağlık yoksa nedeni yazılır; özetin okuma eylemi 'Sunucudan oku' ile çalıştırılabilir; eskimiş özet uyarılır", async () => {
  const only = [set("adim", "unreadable", { desired: ["true"], readAction: "" })].concat(SETTINGS.slice(3));
  const h = await open({ settings: only, cards: healthCards({ note: "son okuma başarısız", stale: true }, []) });
  assert.match(txt(cardEl(h, "saat")), /Sağlık bilgisi: son okuma başarısız.*Son okuma: henüz okunmadı/);
  assert.deepEqual([...cardEl(h, "saat").querySelectorAll(".app-title .badge")].map(txt), ["güncel olmayabilir"]);
  await openCard(h, "saat");
  assert.match(txt(h.$("#set-health")), /son okuma başarısız/);
  assert.equal(btn(h, "Sunucudan oku").dataset.action, "ntp_durum"); h.close();
});

test("sağlık metni HTML olarak yorumlanmaz", async () => {
  const bad = '<img src=x onerror="window.__x=1">';
  const h = await open({ cards: healthCards({}, [H(bad, bad, bad, bad)]) });
  await openCard(h, "saat");
  assert.equal(h.$("#srv-body img"), null); assert.equal(h.$("#setmodal img"), null); h.close();
  const n = await open({ cards: healthCards({ note: bad }, []) });
  assert.equal(n.$("#srv-body img"), null); assert.equal(n.win.__x, undefined); n.close();
});

test("uygulama ile aynı kimlikli ayar kartı katalogdaki kartın yerine geçer: tek kart, kurulu bilgisi ve süzgeç korunur", async () => {
  const cards = [{ id: "nginx", label: "nginx", description: "web sunucusu" }];
  const rows = [set("port", "match", { card: "nginx", desired: ["8080"], actual: ["8080"] })];
  const katalog = kurulu => p => { p.actions.find(a => a.id === "kurulum_durum").keys = kurulu; };
  const h = await open({ catalog: true, cards, settings: rows, f: katalog({ kurulu: "nginx:docker", portlar: "nginx:8080" }) });
  assert.equal(h.$('#store-grid [data-app="nginx"]'), null, "eski nginx kartı çizilmez");
  assert.deepEqual(h.$$("#store-grid > .app-card").map(c => c.dataset.setcard || c.dataset.app), ["nginx", "docker", "mariadb", "redis"]);
  assert.deepEqual([...cardEl(h, "nginx").querySelectorAll(".app-title .badge")].map(txt), ["✔ Kurulu (docker)", "uyumlu"]);
  assert.equal(txt(h.$('[data-sf="all"]')), "Tümü 4"); assert.equal(txt(h.$('[data-sf="on"]')), "Kurulu 1"); assert.equal(txt(h.$('[data-sf="off"]')), "Kurulabilir 3");
  await h.click('[data-sf="on"]'); assert.equal(cardEl(h, "nginx").hidden, false);
  await h.click('[data-sf="off"]'); assert.equal(cardEl(h, "nginx").hidden, true);
  assert.deepEqual(h.errors, []); h.close();
  const yok = await open({ catalog: true, cards, settings: rows, f: katalog({ kurulu: "yok", portlar: "yok" }) });
  assert.match(txt(cardEl(yok, "nginx")), /Kurulmadı/); assert.equal(cardEl(yok, "nginx").dataset.st, "off"); yok.close();
  const okunmadi = await open({ catalog: true, cards, settings: rows, f: katalog({}) });
  assert.match(txt(cardEl(okunmadi, "nginx")), /durum okunmadı/); okunmadi.close();
});

test("sunucuda yok: ayrı durum, sapma sayılmaz; kurmak için uygulama düğmesi açık kalır", async () => {
  const h = await open({ settings: [set("kaynak", "absent", { desired: ["8080"] })], cards: [CARDS[0]] });
  assert.deepEqual([...cardEl(h, "saat").querySelectorAll(".app-title .badge")].map(txt), ["sunucuda yok"]);
  await openCard(h, "saat");
  assert.equal(txt(field(h, "kaynak").querySelector('[data-live="state"]')), "sunucuda yok");
  assert.match(txt(field(h, "kaynak").querySelector('[data-live="have"]')), /Sunucuda:\s*—/);
  assert.deepEqual(btns(h), ["Sunucudan oku", "Kaydet", "Uygula"]); h.close();
});

test("uygulanmaz: karşılaştırılmaz, sapma sayılmaz; yanında uyumlu ayar varsa kart uyumlu kalır", async () => {
  const note = "bu kurulum biçiminde geçerli değil";
  const tek = await open({ settings: [set("kaynak", "na", { note })], cards: [CARDS[0]] });
  assert.deepEqual([...cardEl(tek, "saat").querySelectorAll(".app-title .badge")].map(txt), ["uygulanmaz"]);
  await openCard(tek, "saat");
  assert.equal(txt(field(tek, "kaynak").querySelector('[data-live="state"]')), "uygulanmaz");
  assert.match(txt(field(tek, "kaynak").querySelector('[data-live="have"]')), /geçerli değil/); tek.close();
  const karisik = await open({ settings: [set("kaynak", "na", { note }), set("adim", "match")], cards: [CARDS[0]] });
  assert.deepEqual([...cardEl(karisik, "saat").querySelectorAll(".app-title .badge")].map(txt), ["uyumlu"]); karisik.close();
});

test("paket metni HTML olarak yorumlanmaz", async () => {
  const bad = '<img src=x onerror="window.__x=1">';
  const h = await open({
    cards: [{ id: "saat", label: bad, description: bad }],
    settings: [set("kaynak", "drift", { label: bad, group: bad, description: bad, desired: [bad], actual: [bad], note: bad, riskNote: bad, risk: ["data-loss"] }),
      set("adim", "unreadable", { label: bad, description: bad, desired: [bad], readAction: "" })],
    vars: [V("v_kaynak", { value: bad, set: true, default: bad }), V("v_adim", { type: "enum", values: [bad], default: bad })],
  });
  assert.equal(h.$("#srv-body img"), null);
  await openCard(h, "saat");
  assert.equal(h.$("#setmodal img"), null); assert.equal(ctl(h, "v_kaynak").value, bad); assert.equal(h.win.__x, undefined); h.close();
});

test("settings yoksa kart yok", async () => {
  const h = await open({ settings: [] });
  assert.equal(h.$("#srv-body [data-setcard]"), null); h.close();
});

// değiştiren eylem bitince ayar kartlarının parola istemeyen okumaları kendiliğinden koşar
const exitEvent = async (h, action, code = 0) => { h.win.dispatchEvent(new h.win.CustomEvent("keylab:taskexit", { detail: { server: "web1", pkg: "utility", action, code } })); await h.settle(); };
const advance = async (h, ms) => { h.timers.run(ms); await h.settle(); };
const runs = h => h.calls.filter(c => c.path === "/api/run" && c.method === "POST").map(c => c.body);
const fakeRun = (opts = {}) => { let n = 0, polls = 0; return (u, { method }) => method === "POST" ? { id: "j" + ++n } : { done: ++polls > (opts.busy || 0), exit: opts.exit || 0, next: 0 }; };
const toastText = h => h.$("#toast").textContent;

test("uygulama bitince: kısa beklemeden sonra okumalar sırayla koşar, sayfa yenilenir, 'Sunucudan oku' gerekmez", async () => {
  const h = await open({ run: fakeRun({ busy: 2 }) });
  await exitEvent(h, "ntp_ayarla");
  assert.match(toastText(h), /✔ ntp_ayarla/); await advance(h, 4000); assert.deepEqual(runs(h), [], "hizmet toparlanmadan okunmaz");
  await advance(h, 1000);
  assert.deepEqual(runs(h), [{ server: "web1", package: "utility", action: "durum" }], "ikincisi birincisi bitmeden başlamaz");
  assert.match(toastText(h), /durum okunuyor/);
  await advance(h, 700); await advance(h, 700); assert.equal(runs(h).length, 1);
  const n0 = h.calls.filter(c => c.path === "/api/server?name=web1").length;
  await advance(h, 700); await advance(h, 700);
  assert.deepEqual(runs(h).map(b => b.action), ["durum", "ntp_durum"]);
  assert.match(toastText(h), /web1: ✔ durum güncellendi/);
  assert.ok(h.calls.filter(c => c.path === "/api/server?name=web1").length > n0);
  assert.deepEqual(h.errors, []); h.close();
});

test("kendiliğinden okuma yalnız başarılı DEĞİŞTİREN eylemden sonra; parola isteyen okuma elle kalır", async () => {
  const h = await open({ run: fakeRun() });
  await exitEvent(h, "preview"); await exitEvent(h, "ntp_ayarla", 1); await advance(h, 20000);
  assert.deepEqual(runs(h), [], "salt okunur ya da başarısız eylem okuma başlatmaz"); h.close();
  const sudo = await open({ run: fakeRun(), f: p => { Object.assign(p.actions.find(a => a.id === "durum"), { runnable: false, terminal: true }); } });
  await exitEvent(sudo, "ntp_ayarla"); await advance(sudo, 5000); await advance(sudo, 700);
  assert.deepEqual(runs(sudo).map(b => b.action), ["ntp_durum"]); assert.deepEqual(sudo.errors, []); sudo.close();
  const yok = await open({ run: fakeRun(), settings: [] });
  await exitEvent(yok, "ntp_ayarla"); await advance(yok, 20000); assert.deepEqual(runs(yok), [], "ayar kartı yoksa okuma yok"); yok.close();
});

test("kendiliğinden okuma: art arda iki bitiş tek okuma; başlatılamazsa ya da başarısızsa söylenir", async () => {
  const h = await open({ run: fakeRun({ busy: 99 }) });
  await exitEvent(h, "ntp_ayarla"); await exitEvent(h, "apply"); await advance(h, 5000);
  assert.equal(runs(h).length, 1); h.close();
  const dolu = await open({ run: { status: 409, body: "bu sunucuda zaten çalışan bir eylem var" } });
  await exitEvent(dolu, "ntp_ayarla"); await advance(dolu, 5000);
  assert.equal(runs(dolu).length, 1); assert.match(toastText(dolu), /durum kendiliğinden okunamadı \(bu sunucuda zaten çalışan bir eylem var\); "Sunucudan oku" ile yeniden deneyin/); dolu.close();
  const bozuk = await open({ run: fakeRun({ exit: 4 }) });
  await exitEvent(bozuk, "ntp_ayarla"); await advance(bozuk, 5000); await advance(bozuk, 700); await advance(bozuk, 700);
  assert.equal(runs(bozuk).length, 2, "biri başarısız olsa da diğeri okunur"); assert.match(toastText(bozuk), /durum okunamadı/); bozuk.close();
});

// sağlık özeti uyarı veriyorsa (hizmet henüz toparlanmamış) yalnız o okuma aralıklarla yeniden koşar
const sickCards = () => [{ ...CARDS[0], readAction: "ntp_durum", health: [{ label: "Senkron", value: "no", unit: "", state: "warn" }] }, { ...CARDS[1] }];
const heal = h => { h.w.cards[0].health[0] = { label: "Senkron", value: "yes", unit: "", state: "ok" }; };
const reads = h => runs(h).map(b => b.action);
const finishRound = async (h, n) => { for (let i = 0; i < n; i++) await advance(h, 700); };

test("sağlık uyarısı varsa yalnız o özetin okuması yeniden koşar; düzelince durur", async () => {
  const h = await open({ run: fakeRun(), cards: sickCards() });
  await exitEvent(h, "ntp_ayarla"); await advance(h, 5000); await finishRound(h, 2);
  assert.deepEqual(reads(h), ["durum", "ntp_durum"]); assert.match(toastText(h), /birazdan yeniden okunacak/);
  await advance(h, 14000); assert.equal(runs(h).length, 2, "aralık dolmadan okunmaz");
  heal(h); await advance(h, 1000); await finishRound(h, 1);
  assert.deepEqual(reads(h), ["durum", "ntp_durum", "ntp_durum"]); assert.match(toastText(h), /✔ durum güncellendi/);
  await advance(h, 120000); assert.equal(runs(h).length, 3); assert.deepEqual(h.errors, []); h.close();
});

test("sağlık uyarısı sürerse iki yeniden denemeden sonra vazgeçilir ve söylenir", async () => {
  const h = await open({ run: fakeRun(), cards: sickCards() });
  await exitEvent(h, "ntp_ayarla"); await advance(h, 5000); await finishRound(h, 2);
  await advance(h, 15000); await finishRound(h, 1); await advance(h, 25000); await finishRound(h, 1);
  assert.match(toastText(h), /sağlık özetinde uyarı sürüyor/);
  await advance(h, 200000); assert.deepEqual(reads(h), ["durum", "ntp_durum", "ntp_durum", "ntp_durum"]); assert.deepEqual(h.errors, []); h.close();
});

test("bekleme sırasında yeni bir uygulama biterse eski sıra bırakılır, okumalar baştan koşar", async () => {
  const h = await open({ run: fakeRun(), cards: sickCards() });
  await exitEvent(h, "ntp_ayarla"); await advance(h, 5000); await finishRound(h, 2);
  heal(h); await exitEvent(h, "apply"); await advance(h, 5000); await finishRound(h, 2);
  assert.deepEqual(reads(h), ["durum", "ntp_durum", "durum", "ntp_durum"], "ikinci uygulama da okunur");
  await advance(h, 120000); assert.equal(runs(h).length, 4, "eski sıranın yeniden denemesi koşmaz"); assert.deepEqual(h.errors, []); h.close();
});

test("seçenek açıklaması: açılır listede ve Sunucuda satırında değerin yanında; kaydedilen değer değişmez; HTML yorumlanmaz", async () => {
  const labels = { agdan: "ağdaki herkes", sunucu: '<img src=x onerror="window.__x=1">' };
  const h = await open({ cards: [CARDS[0]], settings: [set("kaynak", "drift", { desired: ["sunucu"], actual: ["agdan"], valueLabels: labels })],
    vars: [V("v_kaynak", { type: "enum", values: ["otomatik", "sunucu", "agdan"], default: "otomatik" })] });
  await openCard(h, "saat");
  const sel = ctl(h, "v_kaynak");
  assert.deepEqual([...sel.options].map(o => [o.value, o.textContent]), [["otomatik", "otomatik"], ["sunucu", 'sunucu — <img src=x onerror="window.__x=1">'], ["agdan", "agdan — ağdaki herkes"]]);
  assert.equal(txt(field(h, "kaynak").querySelector('[data-live="have"] .chip')), "agdan — ağdaki herkes");
  assert.equal(h.$("#setmodal img"), null); assert.equal(h.win.__x, undefined);
  await edit(h, "v_kaynak", "agdan"); await h.click(btn(h, "Kaydet"));
  assert.deepEqual(h.w.posts.map(p => p.value), ["agdan"]); assert.deepEqual(h.errors, []); h.close();
});

test("kart akışı: koşullu adımın hangi değişkene bağlı olduğu yazar", async () => {
  const cards = JSON.parse(JSON.stringify(CARDS));
  cards[1].flow = ["preview", "apply"];
  const h = await open({ cards, f: p => { p.actions.find(a => a.id === "preview").whenVar = "v_<b>x"; } });
  await openCard(h, "sistem");
  assert.equal(txt(h.$("#set-acts [data-flow]")), "Kur sırasıyla: preview (v_<b>x açıksa) → apply");
  assert.equal(h.$("#set-acts [data-flow] b"), null); assert.deepEqual(h.errors, []); h.close();
});

test("kart akışı: uygulama düğmesi 'Kur' olur, adımlar sırasıyla yazar ve tek tık zinciri açar; akışsız kart değişmez", async () => {
  const cards = JSON.parse(JSON.stringify(CARDS));
  cards[1].flow = ["preview", "apply"];
  const h = await open({ cards });
  await openCard(h, "sistem");
  assert.ok(btns(h).includes("Kur"), btns(h).join(","));
  assert.equal(txt(h.$("#set-acts [data-flow]")), "Kur sırasıyla: preview → apply");
  await h.click(btn(h, "Kur"));
  const sent = h.calls.filter(c => c.method === "POST" && c.path === "/api/term/task").map(c => c.body);
  assert.equal(sent.length, 1); assert.equal(sent[0].action, "apply"); assert.equal(sent[0].chain, true);
  assert.deepEqual(h.errors, []); h.close();
  const g = await open();
  await openCard(g, "sistem");
  assert.ok(!btns(g).includes("Kur")); assert.equal(g.$("#set-acts [data-flow]"), null);
  assert.deepEqual(g.errors, []); g.close();
});

test("ayarın kendi akışı: adımlar her ayarın altında yazar; Kur o ayarın kimliğini yollar, akışsız ayar kart akışında kalır", async () => {
  const h = await korumaOpen({ knock: { flow: ["x_apply", "ntp_durum"] } });
  const line = id => { const el = field(h, id).querySelector("[data-flow]"); return el && txt(el); };
  assert.equal(line("totp"), "Kur sırasıyla: preview → x_apply"); assert.equal(line("knock"), "Kur sırasıyla: x_apply → ntp_durum");
  assert.equal(h.$("#set-acts [data-flow]"), null, "altta ortak akış satırı kalmaz");
  await press(h, "knock", "Kur"); await press(h, "knock", "Sunucuda kapat"); await press(h, "totp", "Kur");
  const sent = h.calls.filter(c => c.method === "POST" && c.path === "/api/term/task").map(c => [c.body.action, c.body.setting]);
  assert.deepEqual(sent, [["x_apply", "knock"], ["x_knock_disable", undefined], ["x_apply", undefined]]);
  assert.deepEqual(h.errors, []); h.close();
  const g = await korumaOpen({ knock: { flow: ["x_apply", "ntp_durum"] }, vals: { knock: "false" } });
  assert.equal(field(g, "knock").querySelector("[data-flow]"), null, "Kur yokken adımlar yazmaz"); g.close();
});

// Kurulum listesi: başka paketin "catalog" kartı
const listeOpen = async ({ totp = "", knock = "", session = {}, store = true, vals = {}, posts = [] } = {}) => {
  const w = world({ settings: [], cards: null, vars: [V("v_totp", { type: "bool", default: "false", value: vals.totp || "", set: !!vals.totp }), V("v_knock", { type: "bool", default: "false" })] });
  const server = w.overrides["/api/server"], ses = { supported: true, twofa: false, needed: false, active: false, idleMin: 15, ...session };
  const row = (id, actual, extra) => set(id, actual ? "match" : "unknown", { card: "erisim", bool: true, readAction: "e_durum", applyVia: ["e_uygula", "e_disable"], desired: ["false"], actual: actual ? [actual] : [], ...extra });
  w.overrides["/api/server"] = u => {
    const d = server(u), util = d.packages.find(x => x.id === "utility"), hard = d.packages.find(x => x.id === "linux-hardening"), base = util.actions[0];
    if (!store) d.packages = d.packages.filter(x => x.id !== "kurulum");
    if (store) util.actions.push({ ...base, id: "kurulum_durum", runnable: true, keys: {}, effects: [] });
    const act = (id, x) => ({ ...base, id, keys: {}, effects: [], applicable: true, runnable: false, terminal: false, write: false, lastTime: "", ...x });
    hard.actions.push(act("e_durum", { runnable: true }), act("e_uygula", { effects: ["changes-config"] }), act("e_disable", { effects: ["changes-config"] }));
    hard.settings = [row("totp", totp, { label: "Kod", twofa: true }), row("knock", knock, { label: "Vuruş", knock: true })];
    hard.settingCards = [{ id: "erisim", label: "Erişim koruması", catalog: true }];
    return { ...d, session: ses, knock: { enabled: false } };
  };
  w.overrides["/api/server-session"] = (u, { body }) => { posts.push(body); ses.twofa = body.enabled; return ses; };
  const h = await boot({ hash: "#s=web1&p=utility", overrides: w.overrides });
  h.w = w; h.posts = posts; return h;
};

test("kurulum listesi: başka paketin 'catalog' kartı kurulu rozetiyle listede durur, süzgeçte sayılır; kendi sayfasında tek satır kalır", async () => {
  for (const [totp, st, badge] of [["true", "on", /Kurulu/], ["false", "off", /Kurulmadı/], ["", "?", /durum okunmadı/]]) {
    const h = await listeOpen({ totp }), el = h.$('#store-grid [data-setcard="erisim"]');
    assert.equal(el.dataset.st, st); assert.match(txt(el), badge);
    if (st === "on") {
      await h.click('#srv-body [data-sf="on"]'); assert.equal(h.$('#store-grid [data-setcard="erisim"]').hidden, false); assert.match(txt(h.$('[data-sf="on"]')), /1$/);
      await h.click('#srv-tabs [data-p="linux-hardening"]');
      assert.equal(cardEl(h, "erisim"), null); assert.match(txt(h.$('[data-setline="erisim"]')), /Erişim koruması Kod: açık ?Vuruş: okunmadı/);
      await openCard(h, "erisim"); assert.ok(isOpen(h)); assert.match(txt(h.$("#set-title")), /Erişim koruması/);
    }
    assert.deepEqual(h.errors, []); h.close();
  }
  const g = await listeOpen({ store: false }); await g.click('#srv-tabs [data-p="linux-hardening"]');
  assert.ok(cardEl(g, "erisim"), "kurulum listesi yoksa kart kendi sayfasında kalır"); assert.equal(g.$("[data-setline]"), null); g.close();
});

test("zaten kurdum: 2FA önce işaretlenir, sonra gerçek durum okunur; ayar ancak okuma 'açık' derse tek tıkla işlenir", async () => {
  const h = await listeOpen(); await openCard(h, "erisim");
  await h.click('#set-body [data-have2fa]');
  assert.deepEqual(h.posts, [{ name: "web1", action: "twofa", enabled: true }]);
  assert.deepEqual(tasks(h), [{ server: "web1", package: "linux-hardening", action: "e_durum" }]);
  assert.equal(h.w.posts.length, 0, "okumadan önce ayar yazılmaz"); assert.equal(h.$("[data-have2fa]"), null, "işaretliyken yeniden sorulmaz");
  assert.equal(h.$("[data-adopt]"), null); assert.match(txt(field(h, "knock")), /zaten kuruluysa onun dizisini girin/); h.close();
  const on = await listeOpen({ totp: "true", session: { twofa: true } }); await openCard(on, "erisim");
  await on.click('#set-body [data-adopt="v_totp"]');
  assert.deepEqual(on.w.posts.map(p => [p.name, p.value, p.action]), [["v_totp", "true", "set"]]); assert.deepEqual(tasks(on), [], "sunucuda eylem koşmaz");
  assert.deepEqual(on.errors, []); on.close();
  const off = await listeOpen({ totp: "false" }); await openCard(off, "erisim");
  assert.equal(off.$("[data-have2fa]"), null, "okuma kapalı diyorsa sorulmaz"); assert.equal(off.$("[data-adopt]"), null); off.close();
});

// ortak oturum (knock / iki adımlı giriş) açılınca kartların okumaları bir kez kendiliğinden koşar
const sessionOpen = async (h, code = 0) => { h.win.dispatchEvent(new h.win.CustomEvent("keylab:taskexit", { detail: { server: "web1", pkg: "", action: "session", code } })); await h.settle(); };
const ses = async ({ active = true, last = {}, run = fakeRun(), python, ...opts } = {}) => {
  const w = world({ run, ...opts, f: p => { for (const a of p.actions) a.lastTime = last[a.id] || ""; if (opts.f) opts.f(p); } }), server = w.overrides["/api/server"];
  w.overrides["/api/server"] = u => ({ ...server(u), session: { supported: true, twofa: true, needed: true, active, idleMin: 15 } });
  if (python) w.overrides["/api/python"] = () => python;
  const h = await boot({ hash: "#s=web1&p=utility", overrides: w.overrides });
  h.w = w; h.now = h.win.Date.now(); return h;
};

test("ortak oturum açılınca okumalar kendiliğinden koşar; başarısız girişte ya da kapanmış oturumda koşmaz", async () => {
  const h = await ses();
  await sessionOpen(h); assert.deepEqual(reads(h), []); await advance(h, 5000); await finishRound(h, 2);
  assert.deepEqual(reads(h), ["durum", "ntp_durum"]); assert.match(toastText(h), /✔ durum güncellendi/);
  await advance(h, 120000); assert.equal(reads(h).length, 2, "bir kez"); assert.deepEqual(h.errors, []); h.close();
  const fail = await ses(); await sessionOpen(fail, 1); await advance(fail, 20000); assert.deepEqual(reads(fail), []); fail.close();
  const kapali = await ses({ active: false }); await sessionOpen(kapali); await advance(kapali, 20000); assert.deepEqual(reads(kapali), []); kapali.close();
});

test("ortak oturum: yeni okunan bilgi atlanır; ortamı kurulu olmayan pakette ve sudo isteyen okumada hiç koşmaz", async () => {
  const probe = await ses(), now = probe.now; probe.close();
  const at = min => new Date(now - min * 60000).toISOString();
  const h = await ses({ last: { durum: at(9), ntp_durum: at(11) } });
  await sessionOpen(h); await advance(h, 5000); await finishRound(h, 1);
  assert.deepEqual(reads(h), ["ntp_durum"]); h.close();
  const kurulu = await ses({ python: { needed: true, ok: true, ready: false } });
  await sessionOpen(kurulu); await advance(kurulu, 20000); assert.deepEqual(reads(kurulu), [], "kurulum sorusu yanıtsız kalmasın"); assert.doesNotMatch(toastText(kurulu), /okunuyor/); kurulu.close();
  const sudo = await ses({ f: p => { for (const a of p.actions) if (/durum/.test(a.id)) Object.assign(a, { runnable: false, terminal: true }); } });
  await sessionOpen(sudo); await advance(sudo, 20000); assert.deepEqual(reads(sudo), []); assert.deepEqual(sudo.errors, []); sudo.close();
});

test("ortak oturum: sunucuda görev sürerken okunmaz, bitince okunur; meşgul sunucu (409) sessiz geçilir", async () => {
  const h = await ses(); let running = true; h.win.KeyLabTerminal.taskRunning = s => s === "web1" && running;
  await sessionOpen(h); await advance(h, 5000); await advance(h, 5000); assert.deepEqual(reads(h), []);
  running = false; await advance(h, 5000); await finishRound(h, 2); assert.deepEqual(reads(h), ["durum", "ntp_durum"]); h.close();
  const dolu = await ses({ run: { status: 409, body: "bu sunucuda başka bir eylem çalışıyor" } });
  await sessionOpen(dolu); await advance(dolu, 5000); assert.equal(runs(dolu).length, 1); assert.doesNotMatch(toastText(dolu), /okunamadı/); dolu.close();
});

test("ortak oturum: okuma sürerken başlatılan eylem onu bekler, kalan okumalar eylemden sonraya kalır", async () => {
  const h = await ses({ run: fakeRun({ busy: 2 }), last: {} });
  const tasks = []; let running = false;
  h.win.KeyLabTerminal.taskRunning = () => running;
  h.win.KeyLabTerminal.openTask = async spec => { tasks.push(spec.action); running = true; return { ok: true, id: "t1" }; };
  await sessionOpen(h); await advance(h, 5000); assert.deepEqual(reads(h), ["durum"]);
  await openCard(h, "sistem"); await h.click(btns(h).includes("Uygula") ? btn(h, "Uygula") : h.$("#set-acts .btn"));
  assert.deepEqual(tasks, [], "okuma bitmeden başlamaz"); assert.match(toastText(h), /süren durum okuması bitince/);
  await finishRound(h, 3); assert.equal(tasks.length, 1); assert.deepEqual(reads(h), ["durum"], "ikinci okuma araya girmez");
  await advance(h, 10000); assert.deepEqual(reads(h), ["durum"]);
  running = false; await advance(h, 5000); await finishRound(h, 6); assert.ok(reads(h).includes("ntp_durum")); assert.deepEqual(h.errors, []); h.close();
});

test("ortak oturum: ortam hazır değilse okuma sunucudaki ilk eylemden sonra yapılır", async () => {
  const py = { needed: true, ok: true, ready: false }, h = await ses({ python: py });
  await sessionOpen(h); await advance(h, 20000); assert.deepEqual(reads(h), []);
  py.ready = true; await advance(h, 20000); assert.deepEqual(reads(h), []);
  await exitEvent(h, "preview"); await advance(h, 5000); await finishRound(h, 2); assert.deepEqual(reads(h), ["durum", "ntp_durum"]);
  await exitEvent(h, "preview"); await advance(h, 20000); assert.equal(reads(h).length, 2, "bir kez"); assert.deepEqual(h.errors, []); h.close();
});

/* ---------------- form düzeni: Temel / Gelişmiş, değiştirilmiş işareti, varsayılana dönüş, dişli ---------------- */
const ADV = () => [
  V("v_adim", { type: "bool", default: "true" }), V("g_son", { card: "sistem", section: "Diğer", label: "Son" }), V("g_sure", { type: "int", default: "60", value: "30", set: true, card: "saat", section: "Oturum", label: "Süre", description: "x".repeat(200) }),
  V("g_kip", { type: "bool", default: "false", card: "saat", section: "Yönlendirme", label: "Kip <b>", description: "kısa" }), V("g_ad", { default: "", card: "saat", section: "Oturum", label: "Ad" }),
  V("g_baska", { card: "sistem", section: "S", label: "Başka kart" }), V("g_kartsiz"),
];
const advOpen = extra => open({ settings: [set("adim", "unreadable", { desired: ["true"], readAction: "" }), set("dil", "unmanaged", { card: "sistem" })], vars: ADV().concat(V("v_dil", { card: "saat", label: "çift" })), ...extra });
const row = (h, name) => ctl(h, name).closest(".set-row");
const chg = (h, name) => !!row(h, name).querySelector('[data-live="chg"] .badge');

test("Gelişmiş: karta bağlı değişkenler alt başlıklarıyla; temel ayarlarda olan yinelenmez, başka kartınki görünmez", async () => {
  const h = await advOpen(); await openCard(h, "saat");
  const adv = h.$("#set-adv"); assert.equal(adv.open, false); assert.equal(txt(adv.querySelector("summary")), "Gelişmiş 3 1 değiştirilmiş");
  assert.deepEqual([...adv.querySelectorAll(".set-sec, .set-name")].map(txt), ["Oturum", "Süre", "Ad", "Yönlendirme", "Kip <b>"], "aynı alt başlık bir kez; ad düz metin");
  assert.equal(row(h, "g_sure").querySelector(".set-name").title, "g_sure", "teknik ad ipucunda"); assert.match(txt(h.$("#set-sub")), /4 ayar · 1 değiştirilmiş$/);
  assert.equal(txt(h.$("#set-body > .set-sec")), "Temel");
  const more = adv.querySelector("[data-more]"); assert.equal(more.getAttribute("aria-expanded"), "false"); await h.click(more); assert.equal(more.getAttribute("aria-expanded"), "true"); assert.ok(more.classList.contains("open"));
  assert.equal(row(h, "g_kip").querySelector("[data-more]"), null, "kısa açıklama düğme değildir"); assert.deepEqual(h.errors, []);
  await h.click("#set-x"); await openCard(h, "sistem"); assert.deepEqual([...h.$$("#set-adv .set-sec")].map(txt), ["S", "Diğer"]); h.close();
  const none = await open(); await openCard(none, "saat"); assert.equal(none.$("#set-adv"), null); assert.equal(none.$("#set-body > .set-sec"), null); none.close();
});

test("tek Kaydet temel ve gelişmiş değerleri birlikte yazar; sayaç ve işaretler yazdıkça yenilenir, bölüm açık kalır", async () => {
  const h = await advOpen(); await openCard(h, "saat"); h.$("#set-adv").open = true;
  assert.equal(txt(h.$("#set-dirty")), ""); await edit(h, "v_adim", false); await edit(h, "g_ad", "yeni");
  assert.equal(txt(h.$("#set-dirty")), "2 kaydedilmemiş değişiklik"); assert.ok(chg(h, "v_adim")); assert.ok(row(h, "g_ad").hasAttribute("data-dirty")); assert.ok(!row(h, "g_kip").hasAttribute("data-dirty"));
  assert.match(txt(row(h, "v_adim").querySelector('[data-live="def"]')), /varsayılan: açık Varsayılana dön/);
  await h.click(btn(h, "Kaydet")); assert.deepEqual(h.w.posts.map(p => [p.name, p.value, p.action]), [["v_adim", "false", "set"], ["g_ad", "yeni", "set"]]);
  assert.equal(txt(h.$("#set-dirty")), ""); assert.ok(h.$("#set-adv").open); assert.match(txt(h.$("#set-sub")), /3 değiştirilmiş$/); h.close();
});

test("Varsayılana dön: satırı siler (unset); sonra elle yazılan değer yine yazılır; hiç ayarlanmamışta istek gitmez", async () => {
  const h = await advOpen(); await openCard(h, "saat");
  await h.click(row(h, "g_sure").querySelector("[data-todef]")); assert.equal(ctl(h, "g_sure").value, "60"); assert.ok(!chg(h, "g_sure")); assert.equal(h.w.posts.length, 0, "Kaydet'ten önce yazılmaz");
  await h.click(btn(h, "Kaydet")); assert.deepEqual(h.w.posts.map(p => [p.name, p.action]), [["g_sure", "unset"]]); assert.equal(ctl(h, "g_sure").value, "60");
  await edit(h, "g_sure", "45"); await h.click(row(h, "g_sure").querySelector("[data-todef]")); assert.equal(txt(h.$("#set-dirty")), "", "ayarsız değer varsayılanındaysa değişiklik yok");
  await edit(h, "g_sure", "50"); await h.click(btn(h, "Kaydet")); assert.deepEqual(h.w.posts.at(-1).value, "50"); assert.equal(h.w.posts.at(-1).action, "set");
  await edit(h, "g_kip", true); await h.click(btn(h, "Kaydet")); await h.click(row(h, "g_kip").querySelector("[data-todef]")); assert.equal(ctl(h, "g_kip").checked, false);
  await h.click(btn(h, "Kaydet")); assert.deepEqual([h.w.posts.at(-1).name, h.w.posts.at(-1).action], ["g_kip", "unset"]); h.close();
});

test("uyarı isteyen gelişmiş değer: kapalı bölüm açılır, ikinci tıklama onaylar", async () => {
  const h = await advOpen({ reply: b => (b.name === "g_ad" && !b.ack ? { status: 409, body: { error: "riskli değer", needAck: true } } : null) }); await openCard(h, "saat");
  await edit(h, "g_ad", "z"); await h.click(btn(h, "Kaydet"));
  assert.equal(h.$("#set-adv").open, true); assert.match(txt(h.$("#set-msg")), /^⚠ Ad: riskli değer\. Yine/, "tek Kaydet birçok ayarı yazar: hangisi olduğu yazılır"); await h.click(btn(h, "Onayla ve kaydet")); assert.equal(h.w.posts.at(-1).ack, true); h.close();
});

test("dişli: bütün değişkenler açılır, ayar penceresi gizlenir; kapanınca orada kaydedilen görünür, yazılmış değer kaybolmaz", async () => {
  const h = await advOpen(); await openCard(h, "saat"); await edit(h, "g_ad", "yarım");
  await h.click("#set-allvars"); assert.ok(h.$("#varsmodal").classList.contains("open")); assert.ok(modal(h).classList.contains("behind")); assert.match(txt(h.$("#vars-list")), /g_kartsiz/); assert.match(txt(h.$("#vars-list")), /Süre/);
  Object.assign(h.w.vars.find(v => v.name === "g_sure"), { value: "99", set: true }); await h.click("#vars-x"); await h.settle();
  assert.ok(!modal(h).classList.contains("behind")); assert.equal(ctl(h, "g_sure").value, "99"); assert.equal(ctl(h, "g_ad").value, "yarım"); assert.equal(txt(h.$("#set-dirty")), "1 kaydedilmemiş değişiklik"); assert.equal(h.w.posts.length, 0); h.close();
});

test("ayrı düğmeli kartta (iki adımlı giriş) kendi düğmesi olan ayarda varsayılana dönüş yok; gelişmiş ayar alttaki Kaydet ile yazılır", async () => {
  const h = await korumaOpen({ vars: [V("g_sn", { type: "int", default: "30", card: "saat", section: "S", label: "Saniye" })] });
  assert.deepEqual([...h.$$('#set-body .set-field [data-live="chg"] .badge, #set-body .set-field [data-todef]')], []); await edit(h, "g_sn", "40");
  await h.click("#set-acts [data-save]"); assert.deepEqual(h.w.posts.map(p => [p.name, p.value]), [["g_sn", "40"]]); h.close();
});

test("Yükselt: kurulu değilse çizilmez, hiç okunmadıysa kapalı durur, kuruluysa açılır", async () => {
  const at = async kurulu => {
    const h = await open({ settings: [set("port", "drift", { card: "nginx", desired: ["8080"], applyVia: ["nginx_kur", "nginx_yukselt"], readAction: "nginx_durum" })],
      cards: [{ id: "nginx", label: "nginx", description: "web" }, CARDS[1]], catalog: true, vars: [V("v_port", { value: "8080", set: true })], f: p => {
        const b = p.actions.find(a => a.id === "ntp_ayarla"), r = p.actions.find(a => a.id === "ntp_durum");
        p.actions.push({ ...b, id: "nginx_kur" }, { ...b, id: "nginx_yukselt", destructive: true, effects: ["destructive"] },
          { ...r, id: "nginx_durum", outKeys: ["nginx_kurulu"], ...(kurulu ? { keys: { nginx_kurulu: kurulu }, lastTime: "2026-11-14T09:00:00Z", lastResult: "ok" } : {}) });
      } });
    await openCard(h, "nginx"); return h;
  };
  let h = await at("hayir"); assert.deepEqual(btns(h), ["Sunucudan oku", "Kaydet", "Kur"]); h.close();
  h = await at(""); assert.ok(btn(h, "Yükselt").disabled); assert.match(btn(h, "Yükselt").title, /önce Sunucudan oku/); assert.ok(!btn(h, "Kur").disabled); h.close();
  for (const on of ["evet", "durmus"]) { h = await at(on); assert.ok(!btn(h, "Yükselt").disabled, on); h.close(); }
});
