"use strict";
/* Evidence adaptörü: Evidence kapalıyken düğme gizli; açıkken "Hata bildir" ve ⌃⌥B, açık sayfayı, son konsol hatalarını ve
   başarısız istekleri (sorgu dizesi olmadan) /api/evidence/report'a gönderir. */
const test = require("node:test");
const assert = require("node:assert/strict");
const { boot } = require("./harness");

const btn = h => h.$("#evidence-btn");
const reports = h => h.calls.filter(c => c.path === "/api/evidence/report");

test("Evidence kapalı: düğme gizli, kısayol bir şey göndermez", async () => {
  const h = await boot({});
  assert.equal(btn(h).hidden, true);
  h.doc.dispatchEvent(new h.win.KeyboardEvent("keydown", { code: "KeyB", ctrlKey: true, altKey: true, bubbles: true }));
  await h.settle();
  assert.equal(reports(h).length, 0);
  assert.deepEqual(h.errors, []); h.close();
});

test("Evidence açık: düğme görünür; rapor sayfa, konsol hatası ve başarısız isteği taşır", async () => {
  const h = await boot({ overrides: {
    "/api/evidence": () => ({ available: true, version: "0.2.0" }),
    "/api/evidence/report": () => ({ ok: true }),
    "/api/bozuk": () => ({ status: 500, body: "patladı" }),
  } });
  assert.equal(btn(h).hidden, false);
  h.win.console.error("deneme hatası", new h.win.Error("ayrıntı"));
  await h.win.fetch("/api/bozuk?gizli=1");
  await h.click(btn(h));
  const [r] = reports(h);
  assert.ok(r, "rapor gönderilmeli");
  assert.equal(r.body.view, "dash");
  assert.match(r.body.url, /^http:\/\/127\.0\.0\.1:7777\//);
  assert.match(r.body.viewport, /^\d+×\d+$/);
  assert.ok(r.body.console.some(l => l.includes("deneme hatası Error: ayrıntı")), r.body.console.join("|"));
  assert.ok(r.body.requests.some(l => /GET \/api\/bozuk → 500/.test(l)), r.body.requests.join("|"));
  assert.ok(!r.body.requests.some(l => l.includes("gizli=1")), "sorgu dizesi tutulmamalı");
  assert.ok(!r.body.requests.some(l => l.includes("/api/evidence")), "kendi istekleri kaydedilmemeli");
  assert.equal(h.$("#toast").textContent, "Evidence: bölgeyi seçin, sonra formu tamamlayın");
  h.doc.dispatchEvent(new h.win.KeyboardEvent("keydown", { code: "KeyB", ctrlKey: true, altKey: true, bubbles: true }));
  await h.settle();
  assert.equal(reports(h).length, 2, "⌃⌥B de rapor gönderir");
  assert.deepEqual(h.errors.filter(e => !e.includes("deneme hatası")), []); h.close();
});
