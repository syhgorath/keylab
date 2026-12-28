"use strict";
/* Şifreli kasa arayüzü (js/ui/vault.js): açılış girişi, yanlış parola/bekleme, oturum ortasında 423, kasa penceresi, Ayarlar kartı. */
const test = require("node:test");
const assert = require("node:assert/strict");
const { boot, fixture } = require("./harness");

const S = (o = {}) => ({ available: true, exists: true, unlocked: false, retryAfter: 0, idleMin: 15, ...o });
const base = (vault, o = {}) => ({ "/api/home": () => fixture("home"), "/api/vault": vault, ...o });
const posts = (h, p) => h.calls.filter(c => c.method === "POST" && c.path === p).map(c => c.body);
const fill = async (h, sel, v) => { h.$(sel).value = v; };
const cell = (h, srv, k) => h.$(`#vault-rows tr[data-s="${srv}"] td[data-k="${k}"]`);
const act = async (h, srv, k, a) => { cell(h, srv, k).querySelector(`[data-act="${a}"]`).click(); await h.settle(); };
const write = async (h, srv, k, v) => { const f = cell(h, srv, k).querySelector("form"); f.querySelector("input").value = v; f.dispatchEvent(new h.win.Event("submit", { bubbles: true, cancelable: true })); await h.settle(); };
const esc = async h => { h.doc.activeElement.dispatchEvent(new h.win.KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true })); await h.settle(); };
const isOpen = h => h.$("#vault-modal").classList.contains("open");
const submit = async h => { h.$("#vault-lock-form").dispatchEvent(new h.win.Event("submit", { bubbles: true, cancelable: true })); await h.settle(); };

test("kasa: misafir mod yoksa (available:false) kart, düğme ve perde görünmez", async () => {
  const h = await boot({ hash: "", overrides: base({ available: false }) });
  assert.equal(h.$("#vault-card").hidden, true); assert.equal(h.$("#vault-lock").hidden, true); assert.equal(h.$("#vault-lock-btn").hidden, true); assert.equal(h.$("#vault-btn").hidden, true);
  assert.deepEqual(h.errors, []); h.close();
});

test("kasa: dosya yok → üst çubuktaki düğme oluşturma formunu açar; parola uyuşmaz/kısa ise istek gitmez; geçerli parola POST eder ve alanlar temizlenir", async () => {
  let st = S({ exists: false });
  const h = await boot({ hash: "", overrides: base(() => st, { "/api/vault/create": () => { st = S({ unlocked: true, stored: [] }); return { ok: true }; } }) });
  assert.equal(h.$("#vault-go").textContent, "Kasa oluştur"); await h.click("#vault-btn"); assert.ok(isOpen(h)); assert.equal(h.$("#vault-lock-now").hidden, true); assert.equal(h.$("#vault-entries").hidden, true);
  assert.equal(h.$("#vault-card").hidden, false); assert.equal(h.$("#vault-new").hidden, false); assert.equal(h.$("#vault-open").hidden, true); assert.equal(h.$("#vault-lock").hidden, true);
  await fill(h, "#vault-new-pw", "ana-parola-1"); await fill(h, "#vault-new-pw2", "başka-parola"); await h.click("#vault-create");
  assert.match(h.$("#vault-msg").textContent, /aynı değil/); assert.deepEqual(posts(h, "/api/vault/create"), []);
  await fill(h, "#vault-new-pw", "kısa"); await fill(h, "#vault-new-pw2", "kısa"); await h.click("#vault-create");
  assert.match(h.$("#vault-msg").textContent, /en az 8/); assert.deepEqual(posts(h, "/api/vault/create"), []);
  await fill(h, "#vault-new-pw", "ana-parola-1"); await fill(h, "#vault-new-pw2", "ana-parola-1"); await h.click("#vault-create"); await h.settle();
  assert.deepEqual(posts(h, "/api/vault/create"), [{ password: "ana-parola-1" }]);
  assert.equal(h.$("#vault-new-pw").value, ""); assert.equal(h.$("#vault-new-pw2").value, "");
  assert.equal(h.$("#vault-new").hidden, true); assert.equal(h.$("#vault-open").hidden, false); assert.equal(h.$("#vault-lock-btn").hidden, false);
  assert.deepEqual(h.errors, []); h.close();
});

test("kasa: açılışta kilitliyse giriş perdesi çıkar, arka plan inert olur; yanlış parola hata gösterir ve alanı temizler", async () => {
  const h = await boot({ hash: "", overrides: base(() => S(), { "/api/vault/unlock": () => ({ status: 401, body: { error: "ana parola yanlış", retryAfter: 0 } }) }) });
  assert.equal(h.$("#vault-lock").hidden, false);
  assert.ok(h.$("#app, .sidebar, header") && [...h.doc.body.children].some(el => el.id !== "vault-lock" && el.tagName !== "SCRIPT" && el.hasAttribute("inert")), "arka plan inert");
  await fill(h, "#vault-lock-pw", "yanlış"); await submit(h);
  assert.deepEqual(posts(h, "/api/vault/unlock"), [{ password: "yanlış" }]);
  assert.equal(h.$("#vault-lock-err").textContent, "Ana parola yanlış."); assert.equal(h.$("#vault-lock-pw").value, ""); assert.equal(h.$("#vault-lock").hidden, false);
  assert.equal(h.$("#vault-lock-go").disabled, false); assert.deepEqual(h.errors, []); h.close();
});

test("kasa: yanlış parola + sunucu bekleme süresi verirse iki mesaj birlikte görünür, süre bitince yalnız 'yanlış' kalır", async () => {
  const h = await boot({ hash: "", overrides: base(() => S(), { "/api/vault/unlock": () => ({ status: 401, body: { error: "ana parola yanlış", retryAfter: 2 } }) }) });
  await fill(h, "#vault-lock-pw", "x"); await submit(h);
  assert.equal(h.$("#vault-lock-err").textContent, "Ana parola yanlış. Çok fazla yanlış deneme; 2 sn bekleyin."); assert.equal(h.$("#vault-lock-go").disabled, true);
  h.timers.run(3000); await h.settle();
  assert.equal(h.$("#vault-lock-err").textContent, "Ana parola yanlış."); assert.equal(h.$("#vault-lock-go").disabled, false);
  assert.deepEqual(h.errors, []); h.close();
});

test("kasa: 429 bekleme → geri sayım düğmeyi kilitler, süre dolunca açar", async () => {
  const h = await boot({ hash: "", overrides: base(() => S(), { "/api/vault/unlock": () => ({ status: 429, body: { error: "çok fazla yanlış deneme", retryAfter: 3 } }) }) });
  await fill(h, "#vault-lock-pw", "x"); await submit(h);
  assert.equal(h.$("#vault-lock-go").disabled, true); assert.match(h.$("#vault-lock-err").textContent, /3 sn bekleyin/);
  h.timers.run(1000); await h.settle(); assert.match(h.$("#vault-lock-err").textContent, /2 sn bekleyin/);
  h.timers.run(3000); await h.settle(); assert.equal(h.$("#vault-lock-go").disabled, false); assert.equal(h.$("#vault-lock-err").textContent, "", "bekleme bitince eski mesaj kalmaz");
  assert.deepEqual(h.errors, []); h.close();
});

test("kasa: doğru parola → perde kalkar, arka plan inert'ten çıkar; sayfa kilitliyken yüklendiği için tam yenileme istenir", async () => {
  let st = S();
  const h = await boot({ hash: "", overrides: base(() => st, { "/api/vault/unlock": () => { st = S({ unlocked: true, stored: ["web1"] }); return { ok: true, loaded: ["web1"], failed: [] }; } }) });
  let reloads = 0; h.win.KeyLabTestReload = () => { reloads++; };
  await fill(h, "#vault-lock-pw", "ana-parola-1"); await submit(h);
  assert.deepEqual(posts(h, "/api/vault/unlock"), [{ password: "ana-parola-1" }]);
  assert.equal(h.$("#vault-lock").hidden, true); assert.equal(h.$("#vault-lock-pw").value, "");
  assert.ok(![...h.doc.body.children].some(el => el.hasAttribute("inert")), "inert kalktı");
  assert.equal(reloads, 1); assert.equal(h.$("#vault-lock-btn").hidden, false);
  assert.deepEqual(h.errors, []); h.close();
});

test("kasa: oturum ortasında 423 → perde yeniden iner (açık sayfa yenilenmez); açınca yalnız veri yenilenir", async () => {
  let st = S({ unlocked: true, stored: [] }), locked = false;
  const h = await boot({ hash: "", overrides: base(() => st, {
    "/api/vault/unlock": () => { locked = false; st = S({ unlocked: true, stored: [] }); return { ok: true, loaded: [], failed: [] }; },
    "/api/about": () => (locked ? { status: 423, body: "kasa kilitli" } : fixture("about")),
  }) });
  let reloads = 0; h.win.KeyLabTestReload = () => { reloads++; };
  assert.equal(h.$("#vault-lock").hidden, true);
  locked = true; st = S(); // sunucu boşta kilitledi
  await h.win.eval('fetch("/api/about", {headers:{"X-Requested-With":"sshpocket"}}).catch(()=>{})'); h.win.dispatchEvent(new h.win.CustomEvent("keylab:vaultlocked")); await h.settle();
  assert.equal(h.$("#vault-lock").hidden, false); assert.match(h.$("#vault-lock-err").textContent, /kilitlendi/);
  await fill(h, "#vault-lock-pw", "ana-parola-1"); await submit(h);
  assert.equal(h.$("#vault-lock").hidden, true); assert.equal(reloads, 0, "açık sayfa yenilenmez");
  assert.deepEqual(h.errors, []); h.close();
});

test("kasa: util.api 423'ü olaya çevirir: kasa açıkken bir istek 423 alırsa (sunucu boşta kilitlemiş) perde iner", async () => {
  const h = await boot({ hash: "", overrides: base(() => S({ unlocked: true, stored: [] }), { "/api/about": { status: 423, body: "kasa kilitli" } }) });
  assert.equal(h.$("#vault-lock").hidden, false); assert.match(h.$("#vault-lock-err").textContent, /kilitlendi/);
  assert.deepEqual(h.errors, []); h.close();
});

test("kasa penceresi: her sunucu bir satır; hücreden passphrase eklenir, değiştirilir, ikinci tıkla silinir; hata gösterilir ve alan boşalır", async () => {
  let st = S({ unlocked: true, stored: [] });
  const h = await boot({ hash: "", overrides: base(() => st, {
    "/api/vault/passphrase": (u, o) => (o.body.passphrase === "yanlış" ? { status: 400, body: { error: "passphrase anahtarı açmıyor (yanlış olabilir); kaydedilmedi" } } : (st = S({ unlocked: true, stored: [o.body.server] }), { ok: true })),
    "/api/vault/passphrase/delete": () => { st = S({ unlocked: true, stored: [] }); return { ok: true, removed: true }; },
  }) });
  await h.click("#vault-btn"); assert.ok(isOpen(h)); assert.match(h.$("#vault-idle").textContent, /15 dk/);
  assert.deepEqual(h.$$("#vault-rows tr").map(r => r.dataset.s), fixture("home").servers.map(s => s.name), "bütün sunucular görünür");
  assert.equal(h.$$('#vault-rows [data-act="input"]').length, 3 * fixture("home").servers.length, "boş hücrelerin hepsinde Ekle");
  await act(h, "web1", "pp", "input"); assert.equal(h.doc.activeElement, cell(h, "web1", "pp").querySelector("input")); assert.equal(h.doc.activeElement.type, "password");
  await write(h, "web1", "pp", ""); assert.deepEqual(posts(h, "/api/vault/passphrase"), [], "boş değer gitmez");
  await write(h, "web1", "pp", "yanlış");
  assert.match(h.$("#vault-msg").textContent, /web1: .*kaydedilmedi/); assert.ok(h.$("#vault-msg").classList.contains("bad")); assert.equal(cell(h, "web1", "pp").querySelector("input").value, "", "alan boşalır, yazmaya devam edilebilir");
  await write(h, "web1", "pp", "doğru");
  assert.deepEqual(posts(h, "/api/vault/passphrase"), [{ server: "web1", passphrase: "yanlış" }, { server: "web1", passphrase: "doğru" }]);
  assert.match(h.$("#vault-msg").textContent, /passphrase eklendi ve anahtar ajana yüklendi/); assert.equal(h.$("#vault-msg").classList.contains("bad"), false);
  const val = () => cell(h, "web1", "pp").querySelector('[data-act="menu"]');
  assert.equal(val().textContent, "••••••••"); assert.equal(h.doc.activeElement, val(), "odak hücrede kalır"); assert.equal(cell(h, "web1", "pp").querySelector('[data-act="rm"]'), null, "Sil ancak tıklayınca çıkar");
  await act(h, "web1", "pp", "menu"); await act(h, "web1", "pp", "rm"); assert.deepEqual(posts(h, "/api/vault/passphrase/delete"), [], "ilk tık silmez"); assert.match(cell(h, "web1", "pp").textContent, /Emin misiniz/);
  await act(h, "web1", "pp", "rm"); assert.deepEqual(posts(h, "/api/vault/passphrase/delete"), [{ server: "web1" }]); assert.match(h.$("#vault-msg").textContent, /silindi/); assert.match(cell(h, "web1", "pp").textContent, /Ekle/);
  assert.deepEqual(h.errors, []); h.close();
});

test("kasa penceresi: Esc önce yazılan hücreyi, sonra pencereyi kapatır; arka plan yenilemesi yazılanı silmez; kilitlenince pencere kapanır ve yazılan silinir", async () => {
  let st = S({ unlocked: true, stored: [] });
  const h = await boot({ hash: "", overrides: base(() => st, { "/api/vault/touch": { ok: true }, "/api/vault/lock": () => { st = S(); return { ok: true }; } }) });
  await h.click("#vault-btn"); await act(h, "web1", "sudo", "input"); await esc(h);
  assert.ok(isOpen(h)); assert.equal(h.$("#vault-rows form"), null); await esc(h); assert.ok(!isOpen(h));
  await h.click("#vault-btn"); await act(h, "web1", "sudo", "input"); cell(h, "web1", "sudo").querySelector("input").value = "yarim-kalan";
  h.win.dispatchEvent(new h.win.CustomEvent("keylab:homeloaded")); await h.settle();
  assert.equal(cell(h, "web1", "sudo").querySelector("input").value, "yarim-kalan");
  await h.click("#vault-lock-now"); await h.settle();
  assert.equal(posts(h, "/api/vault/lock").length, 1); assert.ok(!isOpen(h)); assert.equal(h.$("#vault-lock").hidden, false); assert.equal(h.$("#vault-rows").children.length, 0); assert.equal(h.$("#vault-lock-btn").hidden, true);
  assert.deepEqual(h.errors, []); h.close();
});

test("kasa penceresi: 'Kasa ayarları' pencereyi kapatıp Ayarlar'ı açar; Ayarlar'daki 'Kasa penceresini aç' pencereyi açar", async () => {
  const h = await boot({ hash: "", overrides: base(() => S({ unlocked: true, private: true })) });
  await h.click("#vault-btn"); assert.equal(h.$("#vault-foot-kc").hidden, true, "USB modda Keychain notu yok");
  await h.click("#vault-settings"); assert.ok(!isOpen(h)); assert.equal(h.$(".view:not([hidden])").id, "view-settings");
  assert.equal(h.$("#vault-go").textContent, "Kasa penceresini aç"); await h.click("#vault-go"); assert.ok(isOpen(h));
  assert.deepEqual(h.errors, []); h.close();
});

test("kilitle ve çık menüsü: düğme açar, oklar gezer, Esc kapatıp odağı döndürür; kasa kapalıyken 'Kasayı kilitle' yok; öğe seçilince menü kapanır", async () => {
  const h = await boot({ hash: "", overrides: base(() => S({ unlocked: true }), { "/api/vault/touch": { ok: true } }) });
  const menu = () => h.$("#sys-menu").classList.contains("open"), key = async k => { h.doc.activeElement.dispatchEvent(new h.win.KeyboardEvent("keydown", { key: k, bubbles: true, cancelable: true })); await h.settle(); };
  await h.click("#sys-btn"); assert.ok(menu()); assert.equal(h.$("#sys-btn").getAttribute("aria-expanded"), "true"); assert.equal(h.doc.activeElement.id, "vault-lock-btn");
  await key("ArrowDown"); assert.equal(h.doc.activeElement.id, "lock-btn"); await key("End"); assert.equal(h.doc.activeElement.id, "quit-btn"); await key("ArrowDown"); assert.equal(h.doc.activeElement.id, "vault-lock-btn");
  await key("Escape"); assert.ok(!menu()); assert.equal(h.doc.activeElement.id, "sys-btn");
  await h.click("#sys-btn"); await h.click("#shortcuts-btn"); assert.ok(!menu()); assert.ok(h.$("#shortcuts-modal").classList.contains("open"));
  await h.click("#sc-close"); assert.equal(h.doc.activeElement.id, "sys-btn", "pencere kapanınca odak menü düğmesine döner");
  await h.click("#sys-btn"); await h.click("#lock-btn"); assert.ok(!menu()); assert.equal(h.$("#privacy-lock").hidden, false); await h.click("#privacy-unlock");
  await h.click("#sys-btn"); h.$("#search-input").click(); await h.settle(); assert.ok(!menu(), "dışarı tıklama kapatır");
  assert.deepEqual(h.errors, []); h.close();
  const k = await boot({ hash: "", overrides: base({ available: false }) });
  await k.click("#sys-btn"); assert.equal(k.$("#vault-lock-btn").hidden, true); assert.equal(k.doc.activeElement.id, "lock-btn"); k.close();
});

test("kasa: ana parolayı değiştir → uyuşmazlık/kısa istek göndermez; geçerli istek eski+yeni parolayı yollar ve alanları temizler", async () => {
  const h = await boot({ hash: "#v=settings", overrides: base(() => S({ unlocked: true, stored: [] }), { "/api/vault/password": () => ({ ok: true }) }) });
  await fill(h, "#vault-old-pw", "eski-parola-1"); await fill(h, "#vault-chg-pw", "yeni-parola-2"); await fill(h, "#vault-chg-pw2", "yeni-parola-3"); await h.click("#vault-chg-go");
  assert.match(h.$("#vault-set-msg").textContent, /aynı değil/); assert.deepEqual(posts(h, "/api/vault/password"), []);
  await fill(h, "#vault-chg-pw2", "yeni-parola-2"); await h.click("#vault-chg-go"); await h.settle();
  assert.deepEqual(posts(h, "/api/vault/password"), [{ password: "eski-parola-1", newPassword: "yeni-parola-2" }]);
  for (const id of ["#vault-old-pw", "#vault-chg-pw", "#vault-chg-pw2"]) assert.equal(h.$(id).value, "");
  assert.match(h.$("#vault-set-msg").textContent, /değiştirildi/); assert.deepEqual(h.errors, []); h.close();
});

test("kasa: İngilizce arayüzde perde ve kart çevrilir", async () => {
  const h = await boot({ hash: "", lang: "en", overrides: base(() => S()) });
  assert.equal(h.$("#vault-lock-h").textContent, "KeyLab is locked"); assert.equal(h.$("#vault-lock-go").textContent, "Unlock");
  assert.equal(h.$("label[for=vault-lock-pw]").textContent, "Master password"); h.close();
});

test("kasa: gerçek kullanıcı girdisi (fare/klavye) boşta sayacı için /api/vault/touch bildirir; 30 sn içinde tekrar etmez; kilitliyken/kasa yokken yok", async () => {
  const h = await boot({ hash: "", overrides: base(() => S({ unlocked: true, stored: [] }), { "/api/vault/touch": () => ({ ok: true }) }) });
  const n = () => posts(h, "/api/vault/touch").length;
  h.$("body").dispatchEvent(new h.win.Event("pointerdown", { bubbles: true })); await h.settle();
  h.$("body").dispatchEvent(new h.win.Event("keydown", { bubbles: true })); await h.settle();
  assert.equal(n(), 1, "ilk girdi bildirilir, 30 sn içindeki ikincisi bildirilmez");
  assert.deepEqual(h.errors, []); h.close();
  const k = await boot({ hash: "", overrides: base(() => S()) });
  k.$("body").dispatchEvent(new k.win.Event("keydown", { bubbles: true })); await k.settle();
  assert.equal(k.calls.filter(c => c.path === "/api/vault/touch").length, 0, "kilitliyken bildirilmez"); k.close();
  const o = await boot({ hash: "", overrides: base({ available: false }) });
  o.$("body").dispatchEvent(new o.win.Event("keydown", { bubbles: true })); await o.settle();
  assert.equal(o.calls.filter(c => c.path === "/api/vault/touch").length, 0, "kasa yokken bildirilmez"); o.close();
});

test("kasa penceresi: sudo parolası sunucu başına eklenir ve silinir; 2FA işaretli değilse yazarken uyarır, eklemeyi engellemez", async () => {
  let st = S({ unlocked: true, stored: [], no2fa: ["web1"] });
  const h = await boot({ hash: "", overrides: base(() => st, {
    "/api/vault/sudo": (u, o) => { st = S({ unlocked: true, stored: [], sudo: [o.body.server] }); return { ok: true }; },
    "/api/vault/sudo/delete": () => { st = S({ unlocked: true, stored: [] }); return { ok: true, removed: true }; },
  }) });
  const warn = h.$("#vault-sudo-warn"), other = fixture("home").servers.map(s => s.name).find(n => n !== "web1");
  await h.click("#vault-btn"); assert.equal(warn.hidden, true);
  await act(h, "web1", "pp", "input"); assert.equal(warn.hidden, true, "passphrase eklerken uyarı yok");
  await act(h, other, "sudo", "input"); assert.equal(warn.hidden, true, "2FA işaretli sunucuda uyarı yok");
  await act(h, "web1", "sudo", "input"); assert.equal(warn.hidden, false); assert.match(warn.textContent, /web1: iki adımlı giriş işaretli değil/);
  await write(h, "web1", "sudo", " gizli-sudo ");
  assert.deepEqual(posts(h, "/api/vault/sudo"), [{ server: "web1", sudo: " gizli-sudo " }], "parola kırpılmaz"); assert.deepEqual(posts(h, "/api/vault/passphrase"), []);
  assert.equal(warn.hidden, true); assert.match(h.$("#vault-msg").textContent, /web1: sudo parolası eklendi/);
  assert.equal(cell(h, "web1", "sudo").textContent, "••••••••", "uzunluk belli olmaz"); assert.ok(!h.doc.body.innerHTML.includes("gizli-sudo"));
  await act(h, "web1", "sudo", "menu"); await act(h, "web1", "sudo", "rm"); await act(h, "web1", "sudo", "rm");
  assert.deepEqual(posts(h, "/api/vault/sudo/delete"), [{ server: "web1" }]); assert.match(h.$("#vault-msg").textContent, /artık terminalde sorulur/);
  assert.deepEqual(h.errors, []); h.close();
});

test("kasa: normal modda isteğe bağlı olduğu yazar (USB modda yazmaz); kasa ana parolayla kaldırılır", async () => {
  const usb = await boot({ hash: "#v=settings", overrides: base(S({ exists: false, private: true })) });
  assert.equal(usb.$("#vault-kc").hidden, true); usb.close();
  let st = S({ exists: false });
  const h = await boot({ hash: "#v=settings", overrides: base(() => st, { "/api/vault/destroy": (u, o) => (o.body.password === "doğru" ? (st = S({ exists: false }), { ok: true }) : { status: 401, body: { error: "ana parola yanlış" } }) }) });
  assert.equal(h.$("#vault-kc").hidden, false); assert.match(h.$("#vault-kc").textContent, /isteğe bağlıdır/);
  st = S({ unlocked: true, stored: [] }); h.win.dispatchEvent(new h.win.CustomEvent("keylab:vaultlocked")); await h.settle();
  assert.match(h.$("#vault-del-desc").textContent, /Keychain'e taşınır/); assert.equal(h.$("#vault-kc").hidden, true);
  await h.click("#vault-del-go"); assert.deepEqual(posts(h, "/api/vault/destroy"), [], "parolasız istek gitmez");
  h.$("#vault-del-pw").value = "yanlış"; await h.click("#vault-del-go"); await h.settle();
  assert.match(h.$("#vault-set-msg").textContent, /Ana parola yanlış/); assert.equal(h.$("#vault-open").hidden, false); assert.equal(h.$("#vault-del-pw").value, "");
  h.$("#vault-del-pw").value = "doğru"; await h.click("#vault-del-go"); await h.settle();
  assert.match(h.$("#vault-set-msg").textContent, /Kasa silindi/); assert.equal(h.$("#vault-new").hidden, false); assert.equal(h.$("#vault-open").hidden, true);
  assert.deepEqual(h.errors, []); h.close();
});

test("kasa: normal modda passphrase'i kasada olan sunucunun hazırlık satırı kasayı gösterir, olmayanınki Keychain'i", async () => {
  for (const [stored, want, not] of [[["web1"], /Passphrase şifreli kasada/, /Keychain parolası/], [[], /Keychain parolası/, /şifreli kasada/]]) {
    const h = await boot({ hash: "#s=web1", overrides: base(S({ unlocked: true, stored })) });
    const txt = h.$("#srv-body .prep-list").textContent;
    assert.match(txt, want); assert.doesNotMatch(txt, not); assert.doesNotMatch(txt, /Misafir/);
    assert.deepEqual(h.errors, []); h.close();
  }
});
