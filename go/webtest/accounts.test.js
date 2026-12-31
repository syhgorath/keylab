// "Hesaplar ve sudo" penceresi: sunucudaki hesaplar, SSH anahtarları, yetki, kilitleme ve silme (js/ui/accounts.js)
import test from "node:test";
import assert from "node:assert/strict";
import { boot, fixture, NOW } from "./harness.js";

const txt = el => el.textContent.replace(/\s+/g, " ").trim();
const T = Math.floor(NOW / 1000), PKG = "linux-hardening", FP = c => "SHA256:" + c.repeat(43), PUB = "ssh-ed25519 " + "A".repeat(67) + "=";
const K = (c, x) => ({ id: FP(c), type: "ssh-ed25519", note: "", protected: false, options: false, ...x });
const A = (name, x) => ({ name, uid: 1000, kind: "kisi", sudo: "", sudoFrom: "", password: "kapali", locked: false, last: 0, home: "/home/" + name, me: false, lastAdmin: false, keysHidden: false, keys: [], ...x });
const LIST = [A("ayse", { sudo: "tam", sudoFrom: "grup", keys: [K("a", { note: "<b>pc</b>" }), K("b", { options: true })], last: T - 7200 }), A("ben", { sudo: "tam", sudoFrom: "grup", me: true, keys: [K("c", { protected: true }), K("d")] }), A("can", { locked: true, password: "var" }), A("deniz", { password: "var" }),
  A("ece", { sudo: "tam", sudoFrom: "kural", password: "var" }), A("root", { kind: "root", uid: 0, sudo: "tam", sudoFrom: "root" }), A("servis", { kind: "sistem", uid: 200 })];
const W = x => ({ read: T - 120, cut: false, sudo: true, limited: false, twoStep: false, accounts: LIST, ...x });
const V = n => ({ name: n, type: "string", group: "Hesaplar", default: "", value: "", set: false });

async function open(d, failVar = "", lang) {
  const h = await boot({ ...(lang ? { lang } : {}), hash: "#s=web1&p=" + PKG, overrides: {
    "/api/server": u => { const s = fixture("server-" + u.searchParams.get("name")), p = s.packages.find(q => q.id === PKG), act = id => ({ ...p.actions[0], id, effects: [], destructive: false, applicable: true, runnable: false, terminal: true, missingVars: [] });
      p.actions.push(act("users_status"), act("users_change")); p.settingCards = [{ id: "hesaplar", label: "Hesaplar ve sudo", description: "a" }, { id: "b", label: "B" }];
      p.settings = [{ id: "um", label: "umask", card: "hesaplar", var: "z", description: "a", applyVia: ["apply"], desired: ["x"], actual: [], status: "unreadable" }, { id: "b1", label: "b1", card: "b", var: "y", description: "a", applyVia: ["apply"], desired: ["x"], actual: [], status: "unreadable" }]; return s; },
    "/api/accounts": () => ({ server: "web1", accounts: null, action: "ready", ...(typeof d === "function" ? d() : d) }),
    "/api/vars": (u, o) => { if (o.body && failVar && JSON.parse(typeof o.body === "string" ? o.body : JSON.stringify(o.body)).name === failVar) throw new Error("yazılamadı"); return o.body ? { ok: true } : { vars: [V("z"), V("y")] }; },
    "/api/term/task": { id: "k1", kind: "task", title: "x" }, "/api/term/close": { ok: true }, "/api/term/resize": { ok: true }, "/api/term/input": { ok: true },
  } });
  await h.click('[data-setopen="hesaplar"]'); await h.settle();
  return h;
}
const posts = (h, path) => h.calls.filter(c => c.path === path && c.body).map(c => c.body);
const vars = h => posts(h, "/api/vars").map(b => [b.name.replace("hardening_user_", ""), b.action === "set" ? b.value : null]);
const tasks = h => posts(h, "/api/term/task").map(b => [b.server, b.package, b.action]);
const exit = async (h, action, code = 0, server = "web1") => { h.win.dispatchEvent(new h.win.CustomEvent("keylab:taskexit", { detail: { server, pkg: PKG, action, code } })); await h.settle(); };
const fill = (h, v) => Object.entries(v).forEach(([k, x]) => { const el = h.$(`[data-acc="${k}"]`); if (k === "sudo") el.checked = x; else el.value = x; el.dispatchEvent(new h.win.Event(k === "sudo" ? "change" : "input", { bubbles: true })); });
const msg = h => txt(h.$("[data-accmsg]")), show = (h, n) => h.click(`[data-accopen="${n}"]`), ops = h => h.$$("[data-accop]").map(b => b.dataset.accop + (b.dataset.acckey ? ":" + b.dataset.acckey[7] : ""));
const wrote = (op, name, x = {}) => [["op", null], ["name", name], ["key", x.key || null], ["key_id", x.id || null], ["sudo", x.sudo || null], ["op", op]];

test("liste: yetki, kilit, bağlı hesap, son giriş; root ve sistem yalnız bilgi; metin kaçışlanır; pencere açılınca bağlanılmaz", async () => {
  const h = await open({ accounts: W() }), t = h.$$("#set-acc .ban-list > li").map(txt);
  assert.match(t[0], /^ayse yönetici ?son giriş: 2 sa.* · 2 SSH anahtarı/); assert.match(t[1], /ben yönetici ?🔒 bağlı hesap ?son giriş bilinmiyor/); assert.match(t[2], /can ?kilitli/); assert.match(t[5], /^root ?root/); assert.match(t[6], /^servis ?sistem/);
  assert.deepEqual(h.$$("[data-accopen]").map(b => b.dataset.accopen), ["ayse", "ben", "can", "deniz", "ece"]); assert.equal(tasks(h).length, 0);
  await show(h, "ayse"); assert.match(txt(h.$(".acc-detail")), /<b>pc<\/b>/); assert.match(txt(h.$(".acc-detail")), /açıklamasız anahtar ?kısıtlı/); assert.match(txt(h.$(".acc-detail")), /sudo passwd ayse/); assert.deepEqual(h.errors, []); h.close();
});

test("düğmeler hesabın durumuna göre: bağlı hesap, son yönetici ve sudoers kuralı korunur; silme yalnız kilitliyken", async () => {
  const at = async (n, list = LIST, x) => { const h = await open({ accounts: W({ accounts: list, ...x }) }); await show(h, n); const r = [ops(h), !!h.$("[data-acckeyadd]"), txt(h.$(".acc-detail"))]; h.close(); return r; };
  assert.deepEqual((await at("ayse"))[0], ["anahtar_sil:a", "anahtar_sil:b", "sudo_al", "kilitle"]); const ben = await at("ben"); assert.deepEqual(ben.slice(0, 2), [["anahtar_sil:d"], true]); assert.match(ben[2], /KeyLab bu hesapla bağlanıyor/); assert.doesNotMatch(ben[2], /sudo passwd/);
  const can = await at("can"); assert.deepEqual(can[0], ["ac", "sil"]); assert.match(can[2], /anahtarla da girilemez/); assert.match(can[2], /ev klasörü sunucuda kalır/); assert.deepEqual((await at("deniz"))[0], ["sudo_ver", "kilitle"]); assert.deepEqual((await at("deniz", LIST, { sudo: false }))[0], ["kilitle"]);
  const ece = await at("ece"); assert.deepEqual(ece[0], ["kilitle"]); assert.match(ece[2], /sudoers/); const son = await at("son", [A("son", { sudo: "tam", sudoFrom: "grup", lastAdmin: true, password: "var" })]); assert.deepEqual(son[0], []); assert.match(son[2], /tek yönetici/);
  const gizli = await at("g", [A("g", { keysHidden: true })]); assert.equal(gizli[1], false); assert.match(gizli[2], /okunamadı/);
});

test("ekleme: işlem en son yazılır, eylem açılır; bitince beşi de silinir, form kapanır, liste yenilenir", async () => {
  let n = 0; const h = await open(() => ({ accounts: W(n++ ? { accounts: [] } : {}) })); await h.click("[data-accadd]"); fill(h, { user: "ali", key: `  ${PUB}   ali@pc {{ lookup('pipe','id') }} \n`, sudo: true }); await h.click("[data-accsave]"); await h.settle();
  assert.deepEqual(vars(h), wrote("ekle", "ali", { key: PUB + " ali@pc  lookuppipeid", sudo: "true" })); assert.deepEqual(tasks(h), [["web1", PKG, "users_change"]]);
  await exit(h, "users_change"); assert.deepEqual(vars(h).slice(6).map(v => v[1]), [null, null, null, null, null]); assert.equal(h.$("[data-accform]"), null); assert.equal(h.$$("#set-acc .ban-list > li").length, 0); h.close();
});

test("anahtar ekleme ve hesap işlemleri yalnız adı ve parmak izini verir; hata olursa form kalır", async () => {
  const h = await open({ accounts: W() }); await show(h, "deniz"); await h.click("[data-acckeyadd]"); assert.equal(h.$('[data-acc="user"]'), null); assert.equal(h.$('[data-acc="sudo"]'), null); fill(h, { key: PUB }); await h.click("[data-accsave]"); await h.settle();
  assert.deepEqual(vars(h), wrote("anahtar_ekle", "deniz", { key: PUB })); await exit(h, "users_change", 2); assert.equal(h.$('[data-acc="key"]').value, PUB); await h.click("[data-acccancel]"); assert.equal(h.$("[data-accform]"), null);
  const last = async (acc, sel) => { if (!h.$(`[data-accopen="${acc}"][aria-expanded="true"]`)) await show(h, acc); const was = vars(h).length; await h.click(sel); await h.settle(); return vars(h).slice(was); };
  assert.deepEqual(await last("ayse", `[data-acckey="${FP("b")}"]`), wrote("anahtar_sil", "ayse", { id: FP("b") }));
  for (const [acc, op] of [["ayse", "sudo_al"], ["ayse", "kilitle"], ["deniz", "sudo_ver"], ["can", "ac"], ["can", "sil"]]) assert.deepEqual(await last(acc, `[data-accop="${op}"]`), wrote(op, acc));
  h.close();
});

test("geçersiz girdi hiçbir yere yazılmaz: özel anahtar, seçenekli satır, kötü ad, var olan ad", async () => {
  const h = await open({ accounts: W() }); await h.click("[data-accadd]");
  for (const [v, re] of [[{ key: "-----BEGIN OPENSSH PRIVATE KEY-----\nabc" }, /özel anahtar/], [{ key: "" }, /tek satır/], [{ key: PUB + "\n" + PUB }, /tek satır/], [{ key: 'command="x" ' + PUB }, /tek satır/], [{ key: "ssh-dss AAAA" }, /tek satır/], [{ key: "ssh-rsa " + "A".repeat(1200) }, /çok uzun/],
    [{ user: "Ali" }, /küçük harfle/], [{ user: "a;id" }, /küçük harfle/], [{ user: "" }, /küçük harfle/], [{ user: "a".repeat(33) }, /küçük harfle/], [{ user: "ayse" }, /zaten var/], [{ user: "root" }, /zaten var/]]) { fill(h, { user: "ali", key: PUB, ...v }); await h.click("[data-accsave]"); await h.settle(); assert.match(msg(h), re, JSON.stringify(v)); }
  assert.deepEqual([vars(h).length, tasks(h).length], [0, 0]); h.close();
});

test("değişken yazılamazsa eylem açılmaz ve işlem yazılmaz", async () => {
  const h = await open({ accounts: W() }, "hardening_user_key_id"); await show(h, "deniz"); await h.click('[data-accop="kilitle"]'); await h.settle();
  assert.equal(tasks(h).length, 0); assert.match(msg(h), /✖/); assert.equal(vars(h).some(v => v[0] === "op" && v[1]), false); h.close();
});

test("durumlar: eski paket, okunmadı, bozuk dosya, iki adımlı giriş, AllowUsers, uzun liste; ilgisiz eylem yenilemez", async () => {
  const at = async (d, re) => { const h = await open(d); assert.match(txt(h.$("#set-acc")), re); const r = [!!h.$("[data-accread]"), !!h.$("[data-accadd]")]; h.close(); return r; };
  assert.deepEqual(await at({ action: "missing", accounts: W() }, /yeni sürüme geçin/), [false, false]); assert.deepEqual(await at({ action: "blocked" }, /okunamaz/), [false, false]); assert.deepEqual(await at({}, /okunmadı/), [true, false]); await at({ error: "<i>x" }, /Son okuma açılamadı: <i>x/);
  await at({ accounts: W({ twoStep: true }) }, /iki adımlı giriş açık/); await at({ accounts: W({ limited: true }) }, /AllowUsers/); await at({ accounts: W({ cut: true }) }, /çok uzun/);
  let n = 0; const h = await open(() => { n++; return { accounts: W({ accounts: Array.from({ length: 15 }, (_, i) => A("u" + i)) }) }; }); assert.equal(h.$$("#set-acc .ban-list > li").length, 12); await h.click("[data-accall]"); assert.equal(h.$$("#set-acc .ban-list > li").length, 15);
  await h.click("[data-accread]"); await h.settle(); assert.deepEqual(tasks(h), [["web1", PKG, "users_status"]]); const was = n; await exit(h, "audit"); await exit(h, "users_status", 0, "db1"); assert.equal(n, was); await exit(h, "users_status"); assert.equal(n, was + 1); h.close();
});

test("İngilizce: bölümde Türkçe metin kalmaz", async () => {
  const h = await open({ accounts: W({ twoStep: true, limited: true, cut: true }) }, "", "en"), left = new Set();
  const scan = () => { h.win.KeyLabI18n.translateTree(); const w = h.win.document.createTreeWalker(h.$("#set-acc"), 4); while (w.nextNode()) { const s = w.currentNode.data.trim(); if (/[çğıöşüÇĞİÖŞÜ]|\b(hesap|anahtar|yetki|kilitli|sistem)\b/i.test(s) && !w.currentNode.parentElement.closest("code")) left.add(s); } };
  for (const n of ["ayse", "ben", "can", "deniz", "ece"]) { await show(h, n); scan(); } await h.click("[data-accadd]"); scan(); assert.deepEqual([...left], []); h.close();
});
