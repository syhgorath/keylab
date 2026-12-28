"use strict";
/* Moda duyarlı arayüz: misafir (USB) modda Keychain kullanılmaz → sunucu sayfasında "Keychain parolası" adımı yerine şifreli kasa yönlendirmesi,
   knock dizisi düğmesi yok (saklanamaz); Keychain modunda (misafir değil) eski adımlar aynen durur. Bayrak: GET /api/about → guest. */
const test = require("node:test");
const assert = require("node:assert/strict");
const { boot, fixture } = require("./harness");

const about = guest => () => ({ ...fixture("about"), guest });
const base = (guest, o = {}) => ({ "/api/home": () => fixture("home"), "/api/about": about(guest), ...o });
const rows = h => h.$$("#srv-body .prep-row").map(r => r.querySelector(".prep-title").textContent.replace(/\s+/g, " ").trim());
const count = h => h.$("#srv-body .prep-count").textContent;

const vcell = (h, k) => h.$(`#vault-rows tr[data-s="web1"] td[data-k="${k}"]`);
const vact = async (h, k, a) => { vcell(h, k).querySelector(`[data-act="${a}"]`).click(); await h.settle(); };
const write = async (h, k, v) => { await vact(h, k, "input"); const f = vcell(h, k).querySelector("form"); f.querySelector("input").value = v; f.dispatchEvent(new h.win.Event("submit", { bubbles: true, cancelable: true })); await h.settle(); };

test("moda duyarlı: Keychain modunda (misafir değil) 'Keychain parolası' adımı ve knock düğmesi var, kasa yönlendirmesi yok", async () => {
  const h = await boot({ hash: "#s=web1", overrides: base(false) });
  assert.ok(rows(h).includes("Keychain parolası")); assert.ok(!rows(h).some(r => /şifreli kasa/.test(r)));
  assert.ok(h.$('#srv-body [data-task="knock"]'), "knock düğmesi var"); assert.equal(h.$("#srv-body [data-go-vault]"), null); // (Keychain düğmesi yalnız anahtarı olan sunucuda çıkar)
  assert.match(h.$("#srv-body .prep-count").title, /Keychain parolası/); assert.deepEqual(h.errors, []); h.close();
});

test("moda duyarlı: misafir modda 'Keychain parolası' yerine 'Passphrase (şifreli kasa)'; knock saklanamaz notu; ssh-agent adımı özel ajanı anlatır", async () => {
  const h = await boot({ hash: "#s=web1", overrides: base(true) });
  const r = rows(h); assert.ok(r.includes("Passphrase (şifreli kasa)")); assert.ok(!r.includes("Keychain parolası"), "misafirde Keychain adımı yok");
  assert.equal(h.$('#srv-body [data-task="keychain"]'), null, "Keychain düğmesi yok"); assert.ok(h.$('#srv-body [data-task="knock"]'), "knock dizisi şifreli kasada tutulduğu için düğme VAR");
  const txt = h.$("#srv-body .prep-list").textContent.replace(/\s+/g, " ");
  assert.match(txt, /Misafir \(USB\) modda Keychain kullanılmaz/); assert.match(txt, /dizi Keychain'e değil şifreli kasaya kaydedilir/); assert.match(txt, /bu oturumun özel ajanına yükler/); assert.doesNotMatch(txt, /\(macOS Keychain\)/);
  assert.match(h.$("#srv-body .prep-count").title, /şifreli kasadaki passphrase/); assert.deepEqual(h.errors, []); h.close();
});

test("moda duyarlı: 'Kasaya git' kasa penceresini açar; kasada kayıtlı sunucuda rozet çıkar ve adım hazır sayılır", async () => {
  const h = await boot({ hash: "#s=web1", overrides: base(true, { "/api/vault": () => ({ available: true, exists: true, unlocked: true, retryAfter: 0, idleMin: 15, stored: ["web1"] }) }) });
  const row = h.$$("#srv-body .prep-row").find(x => /şifreli kasa\)/.test(x.querySelector(".prep-title").textContent));
  assert.match(row.querySelector(".prep-badge").textContent, /kasada kayıtlı/);
  await h.click("#srv-body [data-go-vault]"); assert.ok(h.$("#vault-modal").classList.contains("open")); assert.deepEqual(h.errors, []); h.close();
});

test("moda duyarlı: kasada kayıt yokken rozet yok; sayfa açıldıktan SONRA gelen kasa durumu/guest bayrağı sayfayı yeniden çizer", async () => {
  let st = { available: true, exists: true, unlocked: true, retryAfter: 0, idleMin: 15, stored: [] };
  const h = await boot({ hash: "#s=web1", overrides: base(true, { "/api/vault": () => st, "/api/vault/passphrase": (u, o) => { st = { ...st, stored: [o.body.server] }; return { ok: true }; } }) });
  const row = () => h.$$("#srv-body .prep-row").find(x => /şifreli kasa\)/.test(x.querySelector(".prep-title").textContent));
  assert.equal(row().querySelector(".prep-badge"), null, "kasada kayıt yok: rozet yok");
  // kasa durumu sayfa açıkken değişirse ('keylab:vaultstate' olayı) sunucu sayfası yeniden çizilir: passphrase eklenince rozet kendiliğinden çıkar
  await h.click("#vault-btn"); await write(h, "pp", "gizli");
  assert.match(row().querySelector(".prep-badge").textContent, /kasada kayıtlı/, "passphrase kasaya eklenince sunucu sayfası kendiliğinden güncellenir");
  assert.deepEqual(h.errors, []); h.close();
});

test("moda duyarlı: İngilizce arayüzde misafir metinleri çevrilir", async () => {
  const h = await boot({ hash: "#s=web1", lang: "en", overrides: base(true) });
  const r = rows(h); assert.ok(r.includes("Passphrase (encrypted vault)"), r.join("|")); assert.match(h.$("#srv-body .prep-list").textContent, /Keychain is not used/);
  assert.equal(h.$("#srv-body [data-go-vault]").textContent, "Go to the vault"); h.close();
});

test("eski oturum: önceki kapanış düzgün değilse temizlenenler açılışta bir kez bildirilir; temizlenen yoksa bildirim çıkmaz", async () => {
  let h = await boot({ hash: "", overrides: base(false, { "/api/about": () => ({ ...fixture("about"), guest: false, staleCleaned: { dirs: 2, agents: 1 } }) }) });
  assert.match(h.$("#toast").textContent, /Önceki oturum düzgün kapanmamıştı: 2 geçici klasör silindi, 1 özel ssh-agent durduruldu/); assert.deepEqual(h.errors, []); h.close();
  h = await boot({ hash: "", overrides: base(false, { "/api/about": () => ({ ...fixture("about"), guest: false, staleCleaned: { dirs: 0, agents: 0 } }) }) });
  assert.doesNotMatch(h.$("#toast").textContent, /düzgün kapanmamıştı/); h.close();
  h = await boot({ hash: "", lang: "en", overrides: base(false, { "/api/about": () => ({ ...fixture("about"), guest: false, staleCleaned: { dirs: 1, agents: 0 } }) }) });
  assert.match(h.$("#toast").textContent, /The previous session was not closed properly: 1 temporary folder\(s\) deleted, 0 private ssh-agent\(s\) stopped/); h.close();
});

/* ---- knock dizisi misafir modda şifreli kasada ---- */
const vaultSt = (o = {}) => ({ available: true, exists: true, unlocked: true, retryAfter: 0, idleMin: 15, stored: [], knock: [], ...o });
const knockPosts = h => h.calls.filter(c => c.method === "POST" && c.path === "/api/knock").map(c => c.body);
const ppPosts = h => h.calls.filter(c => c.method === "POST" && c.path === "/api/vault/passphrase").map(c => c.body);

test("kasa+knock: dizi hücreden mevcut protokol/bekleme ile kaydedilir; hücre yalnız sunucunun verdiği ipucunu gösterir, dizi sayfada kalmaz", async () => {
  let st = vaultSt();
  const h = await boot({ hash: "", overrides: base(true, { "/api/vault": () => st, "/api/knock": (u, o) => (o.method === "POST" ? (st = vaultSt({ knock: [o.body.name] }), { ok: true }) : { enabled: false, hasSeq: false, proto: "udp", delay: "500", hint: "7••1, 7••2" }) }) });
  await h.click("#vault-btn"); await write(h, "knock", " 7001,7002 ");
  assert.deepEqual(ppPosts(h), []); assert.deepEqual(knockPosts(h), [{ name: "web1", action: "save", proto: "udp", delay: "500", seq: "7001,7002" }]);
  assert.match(h.$("#vault-msg").textContent, /web1: knock dizisi eklendi\./); assert.equal(vcell(h, "knock").textContent, "7••1, 7••2"); assert.ok(!h.doc.body.innerHTML.includes("7001,7002"));
  assert.deepEqual(h.errors, []); h.close();
});

test("kasa+knock: geçersiz dizi istek göndermez; sunucu reddederse nedeni gösterilir", async () => {
  const h = await boot({ hash: "", overrides: base(true, { "/api/vault": () => vaultSt(), "/api/knock": (u, o) => (o.method === "POST" ? { status: 409, body: "misafir modda knock dizisi şifreli kasada tutulur" } : { enabled: false, hasSeq: false, proto: "tcp", delay: "300" }) }) });
  await h.click("#vault-btn"); await write(h, "knock", "70,abc"); assert.match(h.$("#vault-msg").textContent, /1-10 port olmalı/); assert.equal(knockPosts(h).length, 0);
  await vact(h, "knock", "cancel"); await write(h, "knock", "7001,7002"); assert.equal(knockPosts(h).length, 1);
  assert.match(h.$("#vault-msg").textContent, /web1: misafir modda knock dizisi şifreli kasada tutulur/); assert.ok(h.$("#vault-msg").classList.contains("bad"));
  h.close();
});

test("kasa+knock: Sil /api/knock disable gönderir (force olmadan); sunucu hâlâ knock istiyorsa kayıt kalır ve neden yazar", async () => {
  let st = vaultSt({ knock: ["web1"] }), on = true;
  const h = await boot({ hash: "", overrides: base(true, { "/api/vault": () => st, "/api/knock": (u, o) => (o.method !== "POST" ? { enabled: true, hasSeq: true, proto: "tcp", delay: "300" } : on ? { status: 409, body: "sunucu hâlâ vuruş istiyor" } : (st = vaultSt(), { ok: true })) }) });
  const rm = async () => { await vact(h, "knock", "menu"); await vact(h, "knock", "rm"); await vact(h, "knock", "rm"); };
  await h.click("#vault-btn"); assert.equal(vcell(h, "knock").textContent, "••••••••", "ipucu yoksa nokta");
  await rm(); assert.match(h.$("#vault-msg").textContent, /hâlâ vuruş istiyor/); assert.match(vcell(h, "knock").textContent, /••/);
  on = false; await rm(); assert.deepEqual(knockPosts(h), Array(2).fill({ name: "web1", action: "disable" })); assert.match(h.$("#vault-msg").textContent, /knock dizisi kasadan silindi/); assert.match(vcell(h, "knock").textContent, /Ekle/);
  assert.deepEqual(h.errors, []); h.close();
});

test("kasa+knock: misafir modda knock penceresi diziyi 'şifreli kasada' kayıtlı der (Keychain demez); Keychain modunda eski metin; sunucu sayfası satırı 'kasada tutulur' der", async () => {
  const knockOn = { enabled: true, hasSeq: true, proto: "tcp", delay: "300", hint: "7…1" };
  const srvOv = { "/api/server": u => ({ ...fixture("server-" + u.searchParams.get("name")), knock: knockOn }), "/api/knock": knockOn };
  let h = await boot({ hash: "#s=web1", overrides: base(true, srvOv) });
  assert.match(h.$("#srv-body .prep-list").textContent.replace(/\s+/g, " "), /Dizi şifreli kasada tutulur; kasa açıkken kullanılır/);
  await h.click('#srv-body [data-task="knock"]'); const dlg = () => h.$("#dlg").textContent.replace(/\s+/g, " ");
  assert.match(dlg(), /Dizi şifreli kasada kayıtlı/); assert.doesNotMatch(dlg(), /Keychain/); h.close();
  h = await boot({ hash: "#s=web1", overrides: base(false, srvOv) });
  await h.click('#srv-body [data-task="knock"]'); assert.match(h.$("#dlg").textContent.replace(/\s+/g, " "), /Dizi bu bilgisayarın Keychain'inde kayıtlı/); h.close();
});
