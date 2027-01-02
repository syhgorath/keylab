"use strict";
/* MikroTik eklentisi (bkz. plugin.go): menü yalnız eklenti dosyası varsa görünür (GET /api/about → mikrotik); sayfası ilk açılışta bir çerçevede yüklenir, sonra yerinde kalır. */
const test = require("node:test");
const assert = require("node:assert/strict");
const { boot, fixture } = require("./harness");

const base = on => ({ "/api/home": () => fixture("home"), "/api/about": () => ({ ...fixture("about"), mikrotik: on }) });

test("mikrotik: eklenti yoksa menüde yok ve çerçeve açılmaz", async () => {
  const h = await boot({ hash: "", overrides: base(false) });
  assert.equal(h.$("#nav-mikrotik").hidden, true); assert.equal(h.$("#view-mikrotik iframe"), null);
  assert.deepEqual(h.errors, []); h.close();
});

test("mikrotik: eklenti varsa menüden açılır; çerçeve bir kez oluşur, başka sayfaya gidip dönünce korunur", async () => {
  const h = await boot({ hash: "", overrides: base(true) });
  assert.equal(h.$("#nav-mikrotik").hidden, false);
  await h.click('.nav-item[data-nav="mikrotik"]'); await h.settle();
  assert.equal(h.$(".view:not([hidden])").id, "view-mikrotik");
  const f = h.$("#view-mikrotik iframe"); assert.equal(f.getAttribute("src"), "/mikrotik/"); assert.equal(f.title, "MikroTik");
  await h.click('.nav-item[data-nav="dash"]'); await h.click('.nav-item[data-nav="mikrotik"]'); await h.settle();
  assert.equal(h.$("#view-mikrotik iframe"), f); h.close();
});
