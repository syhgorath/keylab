"use strict";
/* Gömülü terminal: sudo parola sorunca "Kasadan gönder" düğmesi. İstemi arka uç tanır ("sudo" olayı); arayüz parolayı hiç görmez. */
const test = require("node:test");
const assert = require("node:assert/strict");
const { boot, fixture } = require("./harness");

const vault = (o = {}) => ({ available: true, exists: true, unlocked: true, retryAfter: 0, idleMin: 15, stored: [], sudo: ["web1"], ...o });
const mk = (o = {}) => { let n = 0; return { "/api/home": () => fixture("home"), "/api/vault": () => vault(), "/api/term/ticket": { ticket: "b" }, "/api/term/open": () => ({ id: "t" + (++n) }), "/api/term/close": { ok: true }, "/api/term/resize": { ok: true }, "/api/term/input": { ok: true }, "/api/term/sudo": { ok: true }, "/api/vault/touch": { ok: true }, ...o }; };
const open = async (h, name) => { h.win.KeyLabTerminal.open(name); await h.settle(); };
const ev = async (h, i, type, data) => { for (const f of [].concat(h.win.__esObj[i].h[type] || [])) f({ data }); await h.settle(); };
const box = h => h.$("#term-sudo");
const posts = (h, p) => h.calls.filter(c => c.method === "POST" && c.path === p).map(c => c.body);

test("kasadan gönder: istem gelince sunucu adıyla çıkar, basınca yalnız oturum kimliği gider ve düğme kaybolur; yeni istemde yine çıkar", async () => {
  const h = await boot({ hash: "", overrides: mk() });
  await open(h, "web1"); assert.equal(box(h).hidden, true);
  await ev(h, 0, "sudo", "1"); assert.equal(box(h).hidden, false); assert.match(h.$("#term-sudo-go").textContent, /web1: sudo parolasını kasadan gönder/);
  await h.click("#term-sudo-go"); assert.deepEqual(posts(h, "/api/term/sudo"), [{ id: "t1" }]); assert.deepEqual(posts(h, "/api/term/input"), []); assert.equal(box(h).hidden, true);
  await ev(h, 0, "sudo", "0"); await ev(h, 0, "sudo", "1"); assert.equal(box(h).hidden, false);
  await ev(h, 0, "sudo", "0"); assert.equal(box(h).hidden, true);
  await ev(h, 0, "sudo", "1"); await ev(h, 0, "exit", "0"); assert.equal(box(h).hidden, true, "oturum bitince kalkar");
  assert.deepEqual(h.errors, []); h.close();
});

test("kasadan gönder: parolası kasada olmayan sunucuda çıkmaz; sekme değişince yalnız istemi olan sekmede görünür; hata nedeni yazılır", async () => {
  const h = await boot({ hash: "", overrides: mk({ "/api/term/sudo": { status: 409, body: "terminal şu an sudo parolası sormuyor" } }) });
  await open(h, "web1"); await ev(h, 0, "sudo", "1");
  await open(h, "db1"); assert.equal(box(h).hidden, true, "başka sunucunun istemi burada görünmez");
  await ev(h, 1, "sudo", "1"); assert.equal(box(h).hidden, true, "db1'in parolası kasada yok");
  await h.click(h.$$("#term-dock .term-chip").find(c => c.textContent.includes("web1"))); assert.equal(box(h).hidden, false);
  await h.click("#term-sudo-go"); assert.match(h.$("#term-note").textContent, /sormuyor/);
  assert.deepEqual(h.errors, []); h.close();
});

test("kasadan gönder: istem beklerken parola kasaya eklenirse düğme kendiliğinden çıkar", async () => {
  let st = vault({ sudo: [] });
  const h = await boot({ hash: "", overrides: mk({ "/api/vault": () => st }) });
  await open(h, "web1"); await ev(h, 0, "sudo", "1"); assert.equal(box(h).hidden, true);
  st = vault(); await h.click("#vault-btn"); assert.equal(box(h).hidden, false);
  assert.deepEqual(h.errors, []); h.close();
});
