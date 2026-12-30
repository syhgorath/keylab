// Dosyalar sekmesi (js/ui/files.js): gezinme, seçim, aktarım, çakışma sorusu, oturum isteği
import test from "node:test";
import assert from "node:assert/strict";
import { boot, fixture } from "./harness.js";

const txt = el => el.textContent.replace(/\s+/g, " ").trim();
const F = (name, x = {}) => ({ name, dir: false, size: 2048, mtime: 1700000000, ...x });
const TREE = {
  "local:": { path: "/Users/ben", parent: "", roots: ["/Users/ben", "/Volumes"], entries: [F("Kurulum", { dir: true }), F(".ssh", { dir: true, blocked: true }), F("rapor <b>.txt"), F(".gizli")] },
  "local:/Users/ben/Kurulum": { path: "/Users/ben/Kurulum", parent: "/Users/ben", entries: [] },
  "remote:": { path: "/home/ali", parent: "/home", entries: [F("yedek", { dir: true }), F("soket", { other: true }), F("not.txt")] },
};
const job = x => ({ id: "j1", server: SRV, up: true, to: "/home/ali", state: "copy", files: 2, done: 1, bytes: 4096, sent: 1024, current: "rapor", conflicts: [], conflictN: 0, skipped: 0, failed: 0, notes: [], noteN: 0, error: "", ...x });
const SRV = fixture("home").servers[0].name;
async function open(over = {}, opts = {}) {
  return boot({ hash: `#s=${SRV}&p=dosyalar`, ...opts, overrides: {
    "/api/files/list": (u, o) => { const k = o.body.side + ":" + o.body.path, d = TREE[k] || TREE[o.body.side + ":"]; return { more: false, badName: 0, ...d }; },
    "/api/files/job": { state: "" }, ...over } });
}
const posts = (h, p) => h.calls.filter(c => c.method === "POST" && c.path === p).map(c => c.body);
const names = (h, side) => h.$$(`#fx-${side} .fx-row code`).map(e => e.textContent);
const pick = (h, side, name) => h.click(h.$$(`#fx-${side} .fx-row`).find(r => r.querySelector("code").textContent === name).querySelector("input"));

test("dosyalar: iki panel, gizliler kapalı, yasak ve özel öğe seçilemez, ad kaçışlanır", async () => {
  const h = await open();
  assert.equal(txt(h.$('#srv-tabs [aria-selected="true"]')), "Dosyalar");
  assert.deepEqual(names(h, "local"), ["Kurulum", "rapor <b>.txt"]); assert.equal(h.$("#fx-local .fx-row b"), null);
  assert.match(txt(h.$("#fx-local .fx-foot")), /0 seçili · 2 gizli/);
  assert.equal(h.$$("#fx-remote .fx-row input")[1].disabled, true, "özel dosya");
  assert.equal(h.$("#fx-send").disabled && h.$("#fx-get").disabled, true, "seçim yokken aktarım kapalı");
  await h.click("#fx-hidden"); assert.ok(names(h, "local").includes(".gizli"));
  const ssh = h.$$("#fx-local .fx-row").find(r => r.textContent.includes(".ssh")); assert.equal(ssh.querySelector("input").disabled, true); assert.equal(ssh.querySelector("button"), null, "yasak klasör açılmaz");
  await pick(h, "local", ".gizli"); assert.equal(h.$("#fx-send").disabled, false);
  await h.click("#fx-hidden"); assert.equal(h.$("#fx-send").disabled, true, "görünmeyen öğe seçili kalmaz");
  assert.deepEqual(h.errors, []); h.close();
});

test("dosyalar: klasöre girme, üst klasör, yazılan yol; sayfa yenilemesi seçimi silmez", async () => {
  const h = await open();
  await pick(h, "remote", "not.txt");
  h.timers.run(11000); await h.settle(); assert.equal(h.$("#fx-get").disabled, false, "10 sn'lik yenilemede seçim durur");
  await h.click("#fx-local button.fx-open"); assert.equal(h.$("#fx-local .fx-path input").value, "/Users/ben/Kurulum"); assert.match(txt(h.$("#fx-local .fx-list")), /Bu klasör boş/);
  TREE["local:/Users/ben/Kurulum"].entries = [F(".x")]; await h.click("#fx-local [data-retry]"); assert.match(txt(h.$("#fx-local .fx-list")), /Yalnız gizli dosyalar var/);
  await h.click("#fx-local [data-up]"); assert.equal(posts(h, "/api/files/list").at(-1).path, "/Users/ben");
  await h.click('#fx-local [data-root="/Volumes"]'); assert.equal(posts(h, "/api/files/list").at(-1).path, "/Volumes"); assert.equal(h.$("#fx-remote .fx-roots"), null);
  h.$("#fx-remote .fx-path input").value = "/var/log"; h.$("#fx-remote .fx-path").dispatchEvent(new h.win.Event("submit", { cancelable: true, bubbles: true })); await h.settle();
  assert.deepEqual(posts(h, "/api/files/list").at(-1), { side: "remote", server: SRV, path: "/var/log" });
  assert.ok(!h.calls.some(c => c.path.includes("/var/log")), "yol adres satırına yazılmaz"); h.close();
});

test("dosyalar: gönder → ilerleme → iptal → bitti; seçim temizlenir, hedef yenilenir", async () => {
  let j = job();
  const h = await open({ "/api/files/copy": () => j, "/api/files/job": (u, o) => (o.method === "POST" ? j : j) });
  await pick(h, "local", "Kurulum"); await pick(h, "local", "rapor <b>.txt"); await h.click("#fx-send");
  assert.deepEqual(posts(h, "/api/files/copy"), [{ server: SRV, up: true, from: "/Users/ben", to: "/home/ali", names: ["Kurulum", "rapor <b>.txt"], exists: "ask" }]);
  assert.match(txt(h.$("#fx-job")), /Sunucuya gönderiliyor…İptal 1 \/ 2 dosya · 1\.0 KB \/ 4\.0 KB · %25/); assert.equal(h.$("#fx-job progress").value, 25); assert.equal(h.$("#fx-send").disabled, true);
  await h.click("#fx-cancel"); assert.deepEqual(posts(h, "/api/files/job"), [{ id: "j1" }]);
  const n = posts(h, "/api/files/list").length; j = job({ state: "done", done: 2, sent: 4096 }); h.timers.run(500); await h.settle();
  assert.match(txt(h.$("#fx-job")), /✔ Aktarım bitti 2 \/ 2 dosya/); assert.equal(h.$$("#fx-local input:checked").length, 0); assert.equal(posts(h, "/api/files/list").length, n + 1);
  await h.click("#fx-close"); assert.equal(h.$("#fx-job").hidden, true); assert.deepEqual(h.errors, []); h.close();
});

test("dosyalar: aynı adda dosya varsa sorar; vazgeçince istek gitmez, üzerine yaz seçilince aynı istek yinelenir", async () => {
  let j = job({ state: "conflict", up: false, conflictN: 40, conflicts: ["not.txt"] });
  const h = await open({ "/api/files/copy": (u, o) => (o.body.exists === "ask" ? { ...j, state: "scan" } : job({ up: false, state: "done", failed: 1, notes: ["a: izin yok"], noteN: 1 })), "/api/files/job": () => j });
  await pick(h, "remote", "not.txt"); await h.click("#fx-get"); h.timers.run(500); await h.settle();
  assert.match(txt(h.$("#fx-job")), /40 dosya hedefte zaten var\. Henüz hiçbir şey kopyalanmadı\.not\.txtve 39 tane daha/);
  await h.click("#fx-close"); assert.equal(posts(h, "/api/files/copy").length, 1);
  await h.click("#fx-get"); h.timers.run(500); await h.settle(); await h.click('[data-ex="overwrite"]');
  const [a, , b] = posts(h, "/api/files/copy"); assert.deepEqual(b, { ...a, exists: "overwrite" }); assert.equal(a.up, false); assert.equal(a.from, "/home/ali");
  assert.match(txt(h.$("#fx-job")), /Aktarım eksik bitti.*1 öğe aktarılamadı.*a: izin yok/); assert.equal(h.$$("#fx-remote input:checked").length, 1, "eksik bitince seçim durur"); h.close();
});

test("dosyalar: oturum isteyen sunucuda giriş önerilir; yeni klasör; yarıda kalan sayfa süren işi bulur; İngilizce", async () => {
  let ok = false;
  const h = await open({ "/api/files/list": (u, o) => (o.body.side === "remote" && !ok ? { status: 428, body: "önce oturum açın" } : { more: false, badName: 0, ...TREE[o.body.side + ":"] }), "/api/files/mkdir": { ok: true }, "/api/files/job": () => job() });
  assert.match(txt(h.$("#fx-remote")), /önce oturum açın/); assert.match(txt(h.$("#fx-job")), /Sunucuya gönderiliyor/, "süren iş bulunur");
  h.win.KeyLabTerminal.openShared = async s => { ok = s === SRV; return { ok }; };
  await h.click("#fx-remote [data-login]"); assert.deepEqual(names(h, "remote"), ["yedek", "soket", "not.txt"]);
  await h.click("#fx-remote [data-mk]"); h.$("#fx-remote .fx-mk input").value = "yeni"; h.$("#fx-remote .fx-mk").dispatchEvent(new h.win.Event("submit", { cancelable: true, bubbles: true })); await h.settle();
  assert.deepEqual(posts(h, "/api/files/mkdir"), [{ side: "remote", server: SRV, path: "/home/ali", name: "yeni" }]); assert.equal(h.$("#fx-remote .fx-mk"), null); h.close();
  const e = await open({}, { lang: "en" }); e.win.KeyLabI18n.translateTree();
  assert.match(txt(e.$("#fx-local")), /This computer New folder.*Kurulum.*0 selected · 2 hidden/, "klasör adı çevrilmez"); assert.equal(txt(e.$("#fx-send")), "Send →"); e.close();
});
