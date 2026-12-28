// Hardening konu kartları ve geri alma şeridi (js/ui/pkgsettings.js, js/ui/rollback.js)
import test from "node:test";
import assert from "node:assert/strict";
import { boot, fixture, NOW } from "./harness.js";

const txt = el => el.textContent.replace(/\s+/g, " ").trim();
const tasks = h => h.calls.filter(c => c.path === "/api/term/task").map(c => c.body);
const soon = s => new Date(NOW + s * 1000).toISOString();

const open = (edit, hash = "#s=web1&p=linux-hardening") => boot({ hash, overrides: {
  "/api/server": u => { const d = fixture("server-" + u.searchParams.get("name")); d.server.up = true; edit(d.packages.find(p => p.id === "linux-hardening"), d); return d; },
  "/api/vars": () => ({ vars: [{ name: "h_ag", type: "list[cidr]", default: "", value: "192.0.2.0/24", set: true }, { name: "h_deneme", type: "int", default: "3", value: "", set: false }] }),
  "/api/term/task": { id: "k1", kind: "task", title: "x" }, "/api/term/close": { ok: true }, "/api/term/resize": { ok: true }, "/api/term/input": { ok: true },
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

test("geri alma şeridi: süre dolunca kendiliğinden kaybolur; yarıda kalan uygulamada Onayla değil Durumu oku çıkar", async () => {
  const h = await open(p => { p.rollback = { until: soon(90), confirm: "rollback_disarm", now: "rollback_now", read: "rollback_status" }; });
  assert.ok(h.$("#srv-rollback"));
  h.win.Date.now = () => NOW + 30000; await h.timers.run(1000); assert.equal(txt(h.$("#srv-rollback [data-left]")), "1:00");
  h.win.Date.now = () => NOW + 90000; await h.timers.run(1000); assert.equal(h.$("#srv-rollback"), null); h.close();
  const m = await open(p => { p.rollback = { until: soon(300), maybe: true, now: "rollback_now", read: "rollback_status" }; });
  assert.deepEqual(m.$$("#srv-rollback [data-rb]").map(txt), ["Durumu oku", "Şimdi geri al"]); assert.match(txt(m.$("#srv-rollback")), /çalışıyor olabilir/); m.close();
});

test("Sertleştirme kartındaki sayaç satırı: şeritle aynı süre, düğmeler yalnız sayaç çalışırken; süre dolunca söner", async () => {
  const R = x => p => { p.rollback = { until: soon(90), confirm: "rollback_disarm", now: "rollback_now", read: "rollback_status", ...x }; }, line = h => h.$(".grp-rb");
  const none = await open(() => {}); assert.match(txt(line(none)), /bilinen çalışan sayaç yok/); assert.deepEqual([...line(none).querySelectorAll("button")].map(b => b.dataset.rb), ["linux-hardening|rollback_status"]);
  await none.click(".grp-rb [data-rb]"); assert.deepEqual(tasks(none).map(t => t.action), ["rollback_status"]); none.close();
  const h = await open(R()); assert.equal(txt(h.$(".grp-rb [data-left]")), "1:30"); assert.deepEqual([...line(h).querySelectorAll("button")].map(b => b.dataset.rb.split("|")[1]), ["rollback_disarm", "rollback_now", "rollback_status"]);
  h.win.Date.now = () => NOW + 30000; await h.timers.run(1000); assert.equal(txt(h.$(".grp-rb [data-left]")), "1:00"); assert.equal(txt(h.$("#srv-rollback [data-left]")), "1:00");
  await h.click('.grp-rb [data-rb$="rollback_now"]'); assert.deepEqual(tasks(h).map(t => t.action), ["rollback_now"], "tek tık tek eylem");
  h.win.Date.now = () => NOW + 90000; await h.timers.run(1000); assert.match(txt(line(h)), /bilinen çalışan sayaç yok/); assert.equal(line(h).querySelectorAll("button").length, 1); h.close();
  const m = await open(R({ maybe: true, confirm: "" })); assert.match(txt(line(m)), /çalışıyor olabilir/); assert.equal(m.$(".grp-rb [data-left]"), null); assert.deepEqual([...line(m).querySelectorAll("button")].map(b => b.dataset.rb.split("|")[1]), ["rollback_now", "rollback_status"]); m.close();
});
