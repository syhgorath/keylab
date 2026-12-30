// Hardening konu kartları ve geri alma şeridi (js/ui/pkgsettings.js, js/ui/rollback.js)
import test from "node:test";
import assert from "node:assert/strict";
import { boot, fixture, NOW } from "./harness.js";

const txt = el => el.textContent.replace(/\s+/g, " ").trim();
const tasks = h => h.calls.filter(c => c.path === "/api/term/task").map(c => c.body);
const soon = s => new Date(NOW + s * 1000).toISOString();

const open = (edit, hash = "#s=web1&p=linux-hardening", extra = {}) => boot({ hash, overrides: {
  "/api/server": u => { const d = fixture("server-" + u.searchParams.get("name")); d.server.up = true; edit(d.packages.find(p => p.id === "linux-hardening"), d); return d; },
  "/api/server-key": { name: "web1", current: { path: "~/k", type: "ED25519", fp: "SHA256:x" }, exists: true, tested: true, keys: [] },
  "/api/vars": () => ({ vars: [{ name: "h_ag", type: "list[cidr]", default: "", value: "192.0.2.0/24", set: true }, { name: "h_deneme", type: "int", default: "3", value: "", set: false }] }),
  "/api/term/task": { id: "k1", kind: "task", title: "x" }, "/api/term/close": { ok: true }, "/api/term/resize": { ok: true }, "/api/term/input": { ok: true }, ...extra,
} });
const withCard = p => {
  const a = p.actions.find(x => x.id === "apply"); Object.assign(a, { applicable: true, missingVars: [], askAfter: true });
  const s = (id, label, extra) => ({ id, card: "ssh", label, var: "h_" + id, applyVia: ["apply"], desired: ["1"], actual: [], status: "unreadable", ...extra });
  p.settingCards = [{ id: "ssh", label: "SSH girişi", icon: "🔑", description: "Kim bağlanabilir." }];
  p.settings = [s("ag", "İzinli ağlar", { risk: ["access-loss"], riskNote: "Tüm ağları yazın." }), s("deneme", "Deneme", { description: "1-10", riskNote: "küçük not" })];
};

test("konu kartı: simge, erişim uyarısı kartta ve pencerede açık durur; uygulama bütün paketi uyguladığını söyler", async () => {
  const h = await open(withCard), c = h.$('[data-setcard="ssh"]');
  assert.equal(txt(c.querySelector(".app-ico")), "🔑"); assert.match(txt(c), /erişimi kesebilir/); assert.doesNotMatch(txt(c), /okunamaz|sapma/);
  await h.click('[data-setopen="ssh"]');
  const body = h.$("#set-body"), cut = body.querySelector(".set-cut");
  assert.equal(txt(cut), "⚠ Tüm ağları yazın."); assert.equal(cut.closest("details"), null, "uyarı açılır açıklamada saklanmaz");
  assert.equal(body.querySelectorAll(".set-cut").length, 1); assert.match(txt(body), /KeyLab bunları sunucudan okumaz/);
  const go = h.$('#set-acts [data-chain][data-action="apply"]');
  assert.equal(txt(go), "Önizle ve hepsini uygula"); assert.match(txt(h.$("#set-acts [data-whole]")), /Yalnız bu kartı değil.*bütün ayarlarını uygular/);
  assert.equal(h.$("#set-acts [data-needs]"), null); const row = body.querySelector('[data-set="ag"]');
  assert.ok(row.querySelector(".set-name").compareDocumentPosition(row.querySelector("input")) & 4, "ad kutudan önce gelir");
  await h.click('#set-acts [data-chain][data-action="apply"]');
  assert.deepEqual(tasks(h).map(t => [t.action, t.chain]), [["apply", true]]); assert.deepEqual(h.errors, []); h.close();
});

test("konu kartı: zorunlu değer eksikse uygulama kapalıdır ve hangi ayarın doldurulacağı yazar", async () => {
  const h = await open(p => { withCard(p); p.actions.find(x => x.id === "apply").missingVars = ["h_ag", "h_baska"]; });
  await h.click('[data-setopen="ssh"]');
  assert.equal(h.$('#set-acts [data-chain]'), null); assert.equal(txt(h.$("#set-acts [data-needs]")), "Önce doldurun: İzinli ağlar (SSH girişi kartı), h_baska"); h.close();
});

test("konu kartı: eksik değer kutuya yazılınca uygulama açılır, önce kaydeder; silinince yine kapanır", async () => {
  const posts = [], order = []; let missing = ["h_ag"];
  const h = await open(p => { withCard(p); p.actions.find(x => x.id === "apply").missingVars = missing; }, "#s=web1&p=linux-hardening", {
    "/api/vars": (u, { method, body }) => {
      if (method === "POST") { posts.push(body); order.push("kaydet"); missing = []; return { ok: true }; }
      const v = posts.length ? posts.at(-1).value : ""; return { vars: [{ name: "h_ag", type: "list[cidr]", default: "", value: v, set: !!v }, { name: "h_deneme", type: "int", default: "3", value: "", set: false }] };
    },
    "/api/term/task": () => { order.push("uygula"); return { id: "k1", kind: "task", title: "x" }; },
  });
  await h.click('[data-setopen="ssh"]');
  const yaz = v => { const el = h.$('#set-body [data-var="h_ag"]'); el.value = v; el.dispatchEvent(new h.win.Event("input", { bubbles: true })); };
  assert.equal(h.$("#set-acts [data-chain]"), null); assert.match(txt(h.$("#set-acts [data-needs]")), /İzinli ağlar/);
  yaz("192.0.2.0/24"); assert.equal(h.$("#set-acts [data-needs]"), null, "dolu alan için 'Önce doldurun' yazmaz"); assert.ok(h.$("#set-acts [data-chain]"));
  yaz("  "); assert.equal(h.$("#set-acts [data-chain]"), null); assert.ok(h.$("#set-acts [data-needs]"), "boşluk değer sayılmaz");
  yaz("192.0.2.0/24"); await h.click("#set-acts [data-chain]");
  assert.deepEqual(posts.map(b => [b.name, b.value, b.action]), [["h_ag", "192.0.2.0/24", "set"]]); assert.deepEqual(order, ["kaydet", "uygula"]);
  assert.deepEqual(h.errors, []); h.close();
});

test("geri alma şeridi: yalnız sayaç çalışırken durur, her sekmede görünür; Onayla ve Şimdi geri al doğru eylemi açar", async () => {
  const none = await open(() => {}); assert.equal(none.$("#srv-rollback"), null); none.close();
  const past = await open(p => { p.rollback = { until: soon(-5), confirm: "rollback_disarm", now: "rollback_now", read: "rollback_status" }; });
  assert.equal(past.$("#srv-rollback"), null); past.close();
  const h = await open(p => { p.rollback = { until: soon(125), confirm: "rollback_disarm", now: "rollback_now", read: "rollback_status" }; }, "#s=web1");
  assert.ok(h.$("#srv-rollback")); assert.match(txt(h.$("#srv-rollback")), /onay bekleniyor.*en geç 2:05 içinde/);
  assert.deepEqual(h.$$("#srv-rollback [data-rb]").map(txt), ["Onayla", "Şimdi geri al"]);
  await h.click('#srv-rollback [data-rb$="rollback_now"]'); assert.deepEqual(tasks(h).map(t => [t.package, t.action]), [["linux-hardening", "rollback_now"]]);
  assert.deepEqual(h.errors, []); h.close();
});

test("geri alma şeridi: süre dolunca kendiliğinden kaybolur; yarıda kalan uygulamada Onayla değil Sunucudan oku çıkar", async () => {
  const h = await open(p => { p.rollback = { until: soon(90), confirm: "rollback_disarm", now: "rollback_now", read: "rollback_status" }; });
  assert.ok(h.$("#srv-rollback"));
  h.win.Date.now = () => NOW + 30000; await h.timers.run(1000); assert.equal(txt(h.$("#srv-rollback [data-left]")), "1:00");
  h.win.Date.now = () => NOW + 90000; await h.timers.run(1000); assert.equal(h.$("#srv-rollback"), null); h.close();
  const m = await open(p => { p.rollback = { until: soon(300), maybe: true, now: "rollback_now", read: "rollback_status" }; });
  assert.deepEqual(m.$$("#srv-rollback [data-rb]").map(txt), ["Sunucudan oku", "Şimdi geri al"]); assert.match(txt(m.$("#srv-rollback")), /çalışıyor olabilir/); m.close();
});

test("Sertleştirme kartındaki sayaç satırı: yalnız sayaç çalışırken; şeritle aynı süre; süre dolunca kaybolur", async () => {
  const R = x => p => { p.rollback = { until: soon(90), confirm: "rollback_disarm", now: "rollback_now", read: "rollback_status", ...x }; }, line = h => h.$(".grp-rb"), acts = h => [...line(h).querySelectorAll("button")].map(b => b.dataset.rb.split("|")[1]);
  const none = await open(() => {}); assert.equal(line(none), null); none.close();
  const h = await open((p, d) => { p.actions.push(...["kaldir_onizle", "kaldir"].map(id => ({ ...p.actions.find(x => x.id === "audit"), id }))); R()(p, d); }); assert.ok(h.$$(".grp-grid > .grp").length > 1); assert.deepEqual(h.$$(".grp-rb").map(x => x.closest(".grp").dataset.group), ["sertlestirme"], "sayaç yalnız kendi kartında"); assert.equal(txt(h.$(".grp-rb [data-left]")), "1:30"); assert.deepEqual(acts(h), ["rollback_disarm", "rollback_now"]); assert.equal(txt(h.$(".grp-head > .badge")), "geri alma sayacı çalışıyor");
  h.win.Date.now = () => NOW + 30000; await h.timers.run(1000); assert.equal(txt(h.$(".grp-rb [data-left]")), "1:00"); assert.equal(txt(h.$("#srv-rollback [data-left]")), "1:00");
  await h.click('.grp-rb [data-rb$="rollback_now"]'); assert.deepEqual(tasks(h).map(t => t.action), ["rollback_now"], "tek tık tek eylem");
  h.win.Date.now = () => NOW + 90000; await h.timers.run(1000); assert.equal(line(h), null); h.close();
  const m = await open(R({ maybe: true, confirm: "" })); assert.match(txt(line(m)), /çalışıyor olabilir/); assert.equal(m.$(".grp-rb [data-left]"), null); assert.deepEqual(acts(m), ["rollback_status", "rollback_now"]); m.close();
});

test("Ayarlar kartı: konular tek kartta kutu; bütün kutu pencereyi açar, açıklama ipucunda; durumu okunan kart büyük kalır", async () => {
  const two = p => { withCard(p); p.settingCards.push({ id: "duvar", label: "Güvenlik duvarı", icon: "🧱", description: "Gelen <trafik> kapalı." }); p.settings.push({ ...p.settings[1], id: "port", card: "duvar", var: "h_port" }); p.vars = [{ name: "h_ag", needed: true, set: false, value: "", default: "", description: "" }]; };
  const h = await open(two), tiles = h.$$(".set-board .set-tile");
  assert.deepEqual(tiles.map(t => [t.dataset.setcard, txt(t.querySelector(".set-tname")), [...t.querySelectorAll(".badge")].map(txt)]), [["ssh", "SSH girişi", ["değer eksik", "erişimi kesebilir"]], ["duvar", "Güvenlik duvarı", []]]);
  assert.equal(h.$(".store-grid [data-setcard]"), null, "aynı konu ayrıca büyük kart olmaz");
  assert.equal(txt(h.$("#" + tiles[1].getAttribute("aria-describedby"))), "Gelen <trafik> kapalı.");
  await h.click('.set-tile[data-setcard="duvar"]'); assert.ok(h.$("#setmodal").classList.contains("open")); assert.match(txt(h.$("#setmodal")), /Güvenlik duvarı/); assert.deepEqual(tasks(h), []); h.close();
  const g = await open(two); assert.equal(g.$(".vars-card"), null, "alttaki Değişkenler satırı yerine dişli"); await g.click(".set-board [data-vars]"); assert.ok(g.$("#varsmodal").classList.contains("open")); g.close();
  const ok = await open(p => { two(p); p.vars[0].set = true; }); assert.doesNotMatch(txt(ok.$('.set-tile[data-setcard="ssh"]')), /değer eksik/); ok.close();
  const read = await open(p => { two(p); p.settingCards.push({ id: "okunan", label: "Okunan", description: "" }); p.actions.push({ ...p.actions.find(a => a.id === "audit"), id: "oku" }); p.settings.push({ ...p.settings[1], id: "o", card: "okunan", var: "h_o", readAction: "oku" }); });
  assert.deepEqual(read.$$(".store-grid [data-setcard]").map(c => c.dataset.setcard), ["okunan"]); assert.equal(read.$$(".set-tile").length, 2); read.close();
});

test("paket bilgisi ve Değişkenler ince satır: kapalı başlar, eksik sayısı satırda, Düzenle doğrudan açar; eylem süzgeci dokunmaz", async () => {
  const h = await open(p => { p.vars = ["a", "b"].map((name, i) => ({ name, needed: true, set: i === 1, value: "x", default: "", description: "" })); });
  const info = h.$("details.pk-info"), vars = h.$("details.vars-card"); assert.equal(info.open, false); assert.equal(vars.open, false);
  assert.equal(txt(vars.querySelector("summary .badge")), "1 eksik"); assert.match(txt(info.querySelector("summary")), /linux-hardening/);
  assert.ok(h.$("#act-list").compareDocumentPosition(info) & 4, "eylemlerin altında");
  await h.click('[data-actcat="danger"]'); assert.equal(info.hidden || vars.hidden || info.open || vars.open, false);
  await h.click(".vars-card summary [data-vars]"); assert.ok(h.$("#varsmodal").classList.contains("open")); h.close();
  const none = await open(p => { p.vars = []; }); assert.match(txt(none.$(".vars-card summary")), /ayarlı değişken yok/); none.close();
});
