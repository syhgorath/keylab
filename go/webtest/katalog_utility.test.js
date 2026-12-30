"use strict";
/* Birleşik utility paketi (0.2.0+): kurulum kataloğu ("uygulama mağazası") geri geldi. Katalog, `kurulum_durum` eylemi olan utility paketi için çizilir;
   kurulu bilgisi o eylemin `kurulu`/`portlar` anahtarlarından okunur; paketin kendi kartları (bilgi, değişkenler, Son durum) katalogun altında görünür. */
process.env.TZ = "UTC";
const test = require("node:test");
const assert = require("node:assert/strict");
const { boot, fixture } = require("./harness");
const { mixedHome } = require("./lib/fakejobs");

const pkg = (d, id) => d.packages.find(p => p.id === id);
const KV = fixture("vars-web1-kurulum").vars;
const merged = d => {
  const kur = pkg(d, "kurulum"), u = pkg(d, "utility"), dur = kur.actions.find(a => a.id === "durum");
  u.actions.push({ ...JSON.parse(JSON.stringify(dur)), id: "kurulum_durum", keys: { kurulu: "docker:docker+nginx:native", portlar: "nginx:80" } });
  d.packages = d.packages.filter(p => p !== kur);
};
const open = async (f, lang) => { const h = await boot({ lang, hash: "#s=web1&p=linux-hardening", overrides: {
  "/api/home": mixedHome,
  "/api/server": u => { const d = fixture("server-" + u.searchParams.get("name")); d.server.up = true; f && f(d); return d; },
  "/api/vars": () => ({ vars: KV }),
} }); await h.click('#srv-tabs [data-p="utility"]'); return h; };
const txt = (h, s) => h.$(s).textContent.replace(/\s+/g, " ").trim();

test("birleşik utility: kurulum_durum varsa uygulama kartları çizilir, kurulu bilgisi kurulum_durum'dan, paketin kendi kartları altta", async () => {
  const h = await open(merged);
  assert.equal(txt(h, ".store-head h2"), "Uygulama kataloğu");
  assert.deepEqual(h.$$("#store-grid .app-card").map(c => c.dataset.app), ["docker", "nginx", "mariadb", "redis"]);
  assert.deepEqual(h.$$("#store-grid .app-card").map(c => c.dataset.st), ["on", "on", "off", "off"]);
  const adv = h.$("#srv-body > .adv-card"); assert.equal(adv, h.$("#srv-body").lastElementChild, "katalogun altında tek satır"); assert.equal(adv.open, false); assert.equal(h.$("#store-grid").nextElementSibling, adv);
  for (const s of ["#act-list", ".pk-info", ".vars-card"]) { assert.ok(adv.querySelector(s), s + " Gelişmiş'in içinde"); assert.equal(h.$$("#srv-body " + s).length, 1, s + " bir kez"); }
  assert.equal(h.$(".gen-card"), null, "utility'de Değişkenler kartı varken Genel ayarlar yinelenmez"); assert.match(txt(h, ".store-read"), /Son durum: .*Sunucudan oku/);
  assert.deepEqual(h.errors, []); h.close();
});

test("birleşik olmayan utility (kurulum_durum yok): katalog çizilmez, normal paket sayfası", async () => {
  const h = await open(null);
  assert.equal(h.$("#store-grid"), null); assert.ok(h.$(".pk-info")); h.close();
});

const withNtp = d => {
  merged(d); const u = pkg(d, "utility"), dur = u.actions.find(a => a.id === "kurulum_durum");
  for (const id of ["ntp_durum", "ntp_ayarla"]) u.actions.push({ ...JSON.parse(JSON.stringify(dur)), id, keys: {}, applicable: true, runnable: id === "ntp_durum", write: id === "ntp_ayarla" });
};

test("birleşik utility: sayfanın en üstünde 'Saat ve NTP' kartı, NTP durum/ayarla düğmeleri ve değişkenleri", async () => {
  const h = await open(withNtp);
  const first = h.$("#srv-body").firstElementChild; assert.ok(first.classList.contains("ntp-card"), "katalogdan önce, en üstte");
  assert.deepEqual([...first.querySelectorAll(".ntp-btns .btn")].map(b => b.textContent), ["NTP durumunu oku", "NTP ayarla"]);
  assert.ok(first.querySelector('[data-run="utility|ntp_durum"]')); assert.ok(first.querySelector('[data-write="utility|ntp_ayarla"]'));
  assert.deepEqual(h.errors, []); h.close();
});

test("'Gelişmiş' açıksa sayfa yeniden çizilince (başka sekmeye gidip dönünce) açık kalır", async () => {
  const h = await open(withNtp);
  const det = () => h.$("#srv-body .adv-card");
  assert.equal(det().open, false); det().open = true; det().dispatchEvent(new h.win.Event("toggle"));
  await h.click('#srv-tabs [data-p="linux-hardening"]'); await h.click('#srv-tabs [data-p="utility"]');
  assert.equal(det().open, true, "açık durum korunur"); h.close();
});

test("'Gelişmiş' içinde kısa bilgiler önce, eylemler en sonda; 'Son durum' İngilizcede de çevrilir", async () => {
  let h = await open(merged); const body = [...h.$(".adv-card .slim-body").children]; assert.ok(body.findIndex(x => x.matches(".pk-top")) < body.findIndex(x => x.matches(".act-section"))); assert.ok(body.at(-1).matches(".act-section"));
  h.close();
  for (const [at, want] of [[T1, /^Latest status: \d+ d ago · Read from server$/], ["2026-11-14T10:00:00Z", /^Latest status: just now · Read from server$/], ["", /^Latest status: not read · Read from server$/]]) { h = await open(compose(overview(at)), "en"); h.win.KeyLabI18n.translateTree(); assert.match(txt(h, ".store-read"), want); h.close(); }
});

test("'Gelişmiş' kapalıyken eksik zorunlu değer satırda görünür; eksik yoksa rozet yok", async () => {
  const at = vars => open(d => { merged(d); pkg(d, "utility").vars = vars; }), sum = h => txt(h, ".adv-card > summary");
  let h = await at([{ name: "a", needed: true, set: false }, { name: "b", needed: true, set: true, value: "1" }]); assert.match(sum(h), /1 eksik/); h.close();
  h = await at([]); assert.doesNotMatch(sum(h), /eksik/); h.close();
});

// genel okuma (kurulum_durum) ile uygulama başına okumalar (<uyg>_durum): rozet en yenisinden
const read = (id, lastTime, keys, extra) => d => { const u = pkg(d, "utility"), base = u.actions.find(a => a.id === "kurulum_durum");
  u.actions.push({ ...JSON.parse(JSON.stringify(base)), id, lastTime, lastResult: "ok", effects: [], keys, ...extra }); };
const overview = (lastTime, keys) => d => { const a = pkg(d, "utility").actions.find(x => x.id === "kurulum_durum"); Object.assign(a, { lastTime, lastResult: "ok", ...(keys ? { keys } : {}) }); };
const compose = (...fs) => d => { merged(d); fs.forEach(f => f(d)); };
const states = h => h.$$("#store-grid .app-card").map(c => `${c.dataset.app}:${c.dataset.st}`);
const card = (h, id) => h.$(`#store-grid .app-card[data-app="${id}"]`).textContent.replace(/\s+/g, " ");
const chips = h => h.$$("#srv-body [data-sf]").map(b => b.textContent.replace(/\s+/g, " ").trim());
const T1 = "2026-11-10T10:00:00Z", T2 = "2026-11-10T11:00:00Z";

test("katalog rozeti: uygulamanın daha yeni okuması genel okumayı geçer (kurulum, durmuş, kaldırma, biçim ve port)", async () => {
  const h = await open(compose(overview(T1),
    read("mariadb_durum", T2, { mariadb_kurulu: "evet", mariadb_mod: "docker", mariadb_port: "3307" }),
    read("redis_durum", T2, { redis_kurulu: "durmus", redis_mod: "native", redis_port: "ic" }),
    read("nginx_durum", T2, { nginx_kurulu: "hayir", nginx_mod: "yok", nginx_port: "yok" })));
  assert.deepEqual(states(h), ["docker:on", "nginx:off", "mariadb:on", "redis:on"]);
  assert.match(card(h, "mariadb"), /✔ Kurulu \(docker\).*Port: 3307/); assert.match(card(h, "redis"), /✔ Kurulu \(native\)/); assert.doesNotMatch(card(h, "redis"), /Port:/);
  assert.match(card(h, "nginx"), /Kurulmadı/); assert.deepEqual(chips(h).slice(1), ["Kurulu 3", "Kurulabilir 1"]);
  assert.deepEqual(h.errors, []); h.close();
});

test("katalog rozeti: genel okuma daha yeniyse o geçerli; başarısız, bilinmeyen ve değiştiren eylem sonuçları sayılmaz", async () => {
  const eski = await open(compose(overview(T2), read("mariadb_durum", T1, { mariadb_kurulu: "evet" }), read("nginx_durum", T1, { nginx_kurulu: "hayir" })));
  assert.deepEqual(states(eski), ["docker:on", "nginx:on", "mariadb:off", "redis:off"]); eski.close();
  const h = await open(compose(overview(T1),
    read("mariadb_durum", T2, { mariadb_kurulu: "evet" }, { lastResult: "fail" }),
    read("nginx_durum", T2, { nginx_kurulu: "unknown" }),
    read("redis_kur", T2, { redis_kurulu: "evet" }, { effects: ["changes-config"] }),
    read("redis_durum", T2, { redis_kurulu: "unknown" })));
  assert.deepEqual(states(h), ["docker:on", "nginx:on", "mariadb:off", "redis:off"]); h.close();
  // genel okuma uygulama için "unknown" derse eski davranış: yönetilenler listesi geçerli
  const g = await open(compose(overview(T1, { kurulu: "nginx:native", portlar: "yok", nginx_kurulu: "unknown" })));
  assert.deepEqual(states(g), ["docker:off", "nginx:on", "mariadb:off", "redis:off"]); assert.match(card(g, "nginx"), /✔ Kurulu \(native\)/); g.close();
});

test("katalog rozeti: genel okuma hiç yapılmadıysa yalnız okunan uygulamalar bilinir", async () => {
  const h = await open(compose(overview("", {}), read("redis_durum", T2, { redis_kurulu: "evet", redis_mod: "docker" })));
  assert.deepEqual(states(h), ["docker:?", "nginx:?", "mariadb:?", "redis:on"]);
  assert.match(card(h, "nginx"), /durum okunmadı/); assert.deepEqual(chips(h).slice(1), ["Kurulu 1", "Kurulabilir 0"]);
  assert.equal(h.$(".store-head + .notice"), null, "en az bir okuma varsa 'henüz okunmadı' uyarısı yok");
  assert.deepEqual(h.errors, []); h.close();
});

// yerleşik listede olmayan uygulama (ör. proxy): ayar kartı + `<kart>_kurulu` bildiren salt okunur eylem
const proxy = (keys, extra = {}) => d => {
  const u = pkg(d, "utility");
  u.settingCards = [{ id: "proxy", label: "Nginx Proxy Manager", description: "ters proxy" }, { id: "sistem", label: "Sistem" }];
  u.settings = ["proxy", "sistem"].map(card => ({ id: card + "_a", label: "Ad", card, var: "v_" + card, applyVia: [card + "_kur"], desired: [], actual: [], status: "unknown" }));
  read("proxy_durum", T2, keys, { outKeys: ["proxy_kurulu", "proxy_mod"], ...extra })(d);
  read("durum", T2, {}, { outKeys: ["sistem_kurulu"], effects: ["changes-config"] })(d); // değiştiren eylem kart tanımlamaz
};
const appEl = (h, id) => h.$(`#store-grid .app-card[data-setcard="${id}"]`);

test("listede olmayan uygulama kartı: rozet, süzgeç ve sayılar; uygulama olmayan ayar kartı sayılmaz", async () => {
  const h = await open(compose(overview(T1), proxy({ proxy_kurulu: "evet", proxy_mod: "docker" })));
  assert.equal(appEl(h, "proxy").dataset.st, "on"); assert.match(appEl(h, "proxy").textContent.replace(/\s+/g, " "), /✔ Kurulu \(docker\)/);
  assert.equal(appEl(h, "sistem").dataset.st, "settings"); assert.doesNotMatch(appEl(h, "sistem").textContent, /Kurul|durum okunmadı/);
  assert.deepEqual(chips(h), ["Tümü 6", "Kurulu 3", "Kurulabilir 2"]);
  await h.click('#srv-body [data-sf="on"]'); assert.equal(appEl(h, "proxy").hidden, false); assert.equal(appEl(h, "sistem").hidden, true);
  assert.deepEqual(h.errors, []); h.close();
});

test("listede olmayan uygulama: okunmadan 'durum okunmadı'; genel okumanın listesi onu 'Kurulmadı' yapmaz", async () => {
  const bos = await open(compose(overview(T2), proxy({}, { lastTime: "" })));
  assert.equal(appEl(bos, "proxy").dataset.st, "?"); assert.match(appEl(bos, "proxy").textContent, /durum okunmadı/); bos.close();
  const eski = await open(compose(overview("2026-11-10T12:00:00Z"), proxy({ proxy_kurulu: "evet" })));
  assert.equal(appEl(eski, "proxy").dataset.st, "on", "daha yeni genel okuma uygulamayı bilmiyor"); eski.close();
});

const removable = (keys, review = true) => compose(overview(T1), proxy(keys), d => {
  const u = pkg(d, "utility"), base = u.actions.find(a => a.id === "kurulum_durum");
  for (const id of ["proxy_kaldir", "sistem_kaldir"]) u.actions.push({ ...JSON.parse(JSON.stringify(base)), id, keys: {}, effects: ["changes-config"], runnable: false, review });
});

test("kartta Kaldır: yalnız kurulu uygulamada ve inceleme eyleminde; zinciri terminalde açar", async () => {
  const h = await open(removable({ proxy_kurulu: "evet" }));
  const btn = appEl(h, "proxy").querySelector("[data-review]");
  assert.equal(btn.textContent, "Kaldır"); assert.ok(btn.classList.contains("dangerbtn")); assert.match(btn.title, /Enter: hayır/);
  assert.equal(appEl(h, "sistem").querySelector("[data-review]"), null, "uygulama olmayan kartta yok");
  await h.click('#store-grid [data-review="utility|proxy_kaldir"]');
  assert.deepEqual(h.calls.filter(x => x.path === "/api/term/task").map(({ body }) => [body.package, body.action, body.chain]), [["utility", "proxy_kaldir", true]]); h.close();
  for (const [name, f] of [["kurulu değil", removable({ proxy_kurulu: "hayir" })], ["okunmadı", removable({})], ["inceleme eylemi değil", removable({ proxy_kurulu: "evet" }, false)]]) {
    const x = await open(f); assert.equal(appEl(x, "proxy").querySelector("[data-review]"), null, name); x.close();
  }
});

test("kartta Parolayı kopyala: yalnız kurulu ve sır bildiren uygulamada; görev terminali açar, arayüze değer gelmez", async () => {
  const withSecret = keys => compose(overview(T1), proxy(keys), d => { const u = pkg(d, "utility"); u.settingCards[0].secret = "Yönetici parolası"; u.settingCards[1].secret = "Başka"; });
  const h = await open(withSecret({ proxy_kurulu: "evet" }));
  const btn = appEl(h, "proxy").querySelector("[data-secret]");
  assert.equal(btn.textContent, "Parolayı kopyala"); assert.match(btn.title, /Yönetici parolası: .*ekrana yazılmaz/);
  assert.equal(appEl(h, "sistem").querySelector("[data-secret]"), null, "uygulama olmayan kartta yok");
  await h.click('#store-grid [data-secret="utility|proxy"]');
  const sent = h.calls.filter(x => x.path === "/api/term/task").map(({ body }) => [body.server, body.task, body.package, body.card, body.action, body.chain]);
  assert.deepEqual(sent, [["web1", "secret", "utility", "proxy", undefined, undefined]]); h.close();
  for (const [name, f] of [["kurulu değil", withSecret({ proxy_kurulu: "hayir" })], ["sır bildirmiyor", compose(overview(T1), proxy({ proxy_kurulu: "evet" }))]]) {
    const x = await open(f); assert.equal(appEl(x, "proxy").querySelector("[data-secret]"), null, name); x.close();
  }
});

test("adlar: sunucudan okuyan düğme her yerde 'Sunucudan oku', KeyLab'ın kendi kayıt sayfası 'KeyLab kayıtları'; eski adlar arayüzde yok", () => {
  const fs = require("node:fs"), path = require("node:path"), web = path.join(__dirname, "..", "web"), bad = [];
  const walk = d => fs.readdirSync(d, { withFileTypes: true }).forEach(e => { const f = path.join(d, e.name);
    if (e.isDirectory()) { if (e.name !== "vendor") walk(f); } else if (/\.(js|html)$/.test(e.name)) for (const old of ["Kontrol et", "Durumu oku", "Durumu yenile", "Şimdi yenile", "Günlükler"]) if (fs.readFileSync(f, "utf8").includes(old)) bad.push(`${e.name}: ${old}`); });
  walk(web); assert.deepEqual(bad, []);
});
