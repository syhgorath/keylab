"use strict";
/* İndirme (js/savefile.js): KeyLab'ın kendi penceresi tarayıcı indirmesini desteklemez; dosyayı uygulama yazar, ileti yalnız yazılınca çıkar.
   USB şeridi (js/ui/usbnotice.js): uygulama USB'den açıldığı hâlde USB'deki veriler kullanılmıyorsa görünür. */
const test = require("node:test");
const assert = require("node:assert/strict");
const { boot, fixture } = require("./harness");

const saves = h => h.calls.filter(c => c.path === "/api/save-file").map(c => c.body);
const ok = (u, o) => ({ name: o.body.name, path: "/Users/x/Downloads/" + o.body.name });
const EXPORT = { file: { version: 1, servers: [{ name: "web1" }] }, omittedSecrets: 1 };

test("yedek: dosya uygulamaya yazdırılır, ileti adını ve yerini söyler", async () => {
  const h = await boot({ hash: "#v=settings", overrides: { "/api/backup-export": () => EXPORT, "/api/save-file": (u, o) => ({ name: "keylab-envanter-2026-11-14-2.json", path: "/x" }) } });
  await h.click("#bk-export");
  const s = saves(h);
  assert.equal(s.length, 1); assert.equal(s[0].name, "keylab-envanter-2026-11-14.json"); assert.deepEqual(JSON.parse(s[0].text), EXPORT.file);
  assert.equal(h.$("#toast").textContent, "İndirilenler klasörüne kaydedildi: keylab-envanter-2026-11-14-2.json · 1 sunucu · 1 gizli görünen değişken dışarıda bırakıldı");
  assert.equal(h.$("#bk-export").disabled, false); assert.deepEqual(h.errors, []); h.close();
});

test("yedek: yazılamazsa 'kaydedildi' demez, nedeni söyler", async () => {
  const h = await boot({ hash: "#v=settings", overrides: { "/api/backup-export": () => EXPORT, "/api/save-file": () => ({ status: 500, body: "İndirilenler klasörüne yazma izni yok" }) } });
  await h.click("#bk-export");
  assert.match(h.$("#toast").textContent, /^Kaydedilemedi: .*yazma izni yok/); assert.doesNotMatch(h.$("#toast").textContent, /kaydedildi/);
  assert.equal(h.$("#bk-export").disabled, false); assert.deepEqual(h.errors, []); h.close();
});

test("karşılaştırma ve rapor: dört indirme de uygulamaya yazdırılır", async () => {
  let h = await boot({ hash: "#v=compare", overrides: { "/api/save-file": ok } });
  await h.click("#compare-down-csv"); await h.click("#compare-down-json");
  const first = saves(h); assert.deepEqual(h.errors, []); h.close();
  h = await boot({ hash: "#v=reports", overrides: { "/api/save-file": ok } });
  await h.click("#rep-down-md"); await h.click("#rep-down-json");
  const s = [...first, ...saves(h)];
  assert.deepEqual(s.map(x => x.name), ["keylab-drift-2026-11-14.csv", "keylab-drift-2026-11-14.json", "keylab-rapor-2026-11-14.md", "keylab-rapor-2026-11-14.json"]);
  assert.equal(s[0].text[0], "\uFEFF"); JSON.parse(s[1].text); assert.ok(s[2].text.length > 20); JSON.parse(s[3].text);
  assert.match(h.$("#toast").textContent, /İndirilenler klasörüne kaydedildi: keylab-rapor/); assert.deepEqual(h.errors, []); h.close();
});

test("USB şeridi: yalnız USB'deki veriler kullanılmıyorsa görünür; birim adı metin olarak yazılır", async () => {
  const about = x => ({ "/api/about": () => ({ ...fixture("about"), usbNotUsed: x }) });
  let h = await boot({ hash: "", overrides: about("") });
  assert.equal(h.$("#usb-notice"), null); h.close();
  h = await boot({ hash: "", overrides: about("NO <b>NAME") });
  const el = h.$("main.main").firstElementChild;
  assert.equal(el.id, "usb-notice"); assert.equal(el.getAttribute("role"), "alert");
  assert.match(el.textContent, /USB'deki veriler kullanılmıyor \(NO <b>NAME\)/); assert.match(el.textContent, /masaüstüne kopyalayın/); assert.deepEqual(h.errors, []); h.close();
  h = await boot({ hash: "", lang: "en", overrides: about("X") });
  assert.match(h.$("#usb-notice").textContent, /The data on the USB is not being used \(X\)/); h.close();
});
