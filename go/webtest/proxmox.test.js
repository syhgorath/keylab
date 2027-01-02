// "Proxmox" sekmesi: VM/CT kartları, güç düğmeleri, silme, Yeni VM penceresi, bölüm önerisi, tamamlama ve KeyLab'a ekleme (js/ui/proxmox.js)
import test from "node:test";
import assert from "node:assert/strict";
import { boot, fixture, NOW } from "./harness.js";

const txt = el => el.textContent.replace(/\s+/g, " ").trim();
const T = Math.floor(NOW / 1000), PKG = "proxmox", FP = c => "SHA256:" + c.repeat(43), ISO = "local:iso/ubuntu-26.04-live-server-amd64.iso", PUB = "ssh-ed25519 " + "A".repeat(68);
const UBU = "ubuntu-26.04-standard_26.04-1_amd64.tar.zst", DEB = "debian-13-standard_13.1-2_amd64.tar.zst";
const G = (id, name, x) => ({ kind: "vm", id, name, target: `${(x && x.kind) || "vm"} ${id} ${name}`, running: true, mine: false, stage: "", cores: 2, memory: 4096, memoryUsed: 1024, disk: 80, uptime: 7200, user: "", ip: "", key: "", hostKey: "", checks: [], ...x });
const MINE = (id, name, stage, x) => G(id, name, { mine: true, stage, user: "ayse", key: FP("a"), ...x });
const LIST = [G("101", "<b>eski</b>", { target: "" }), G("102", "dns", { kind: "ct", running: false }), G("103", "dosya"), MINE("105", "kur1", "installing"), MINE("106", "tam1", "finish", { running: false }),
  MINE("107", "web-1", "ready", { ip: "192.0.2.7", hostKey: FP("h"), checks: [{ id: "partitions", result: "problem", text: "/var <i>" }, { id: "ssh_password", result: "ok", text: "" }, { id: "services", result: "unreadable", text: "" }] }), MINE("109", "eskiweb", "ready", { running: false })];
const W = x => ({ read: T - 120, cut: false, kvm: true, cluster: false, cores: 8, memory: 31, next: "108", stores: [{ name: "kucuk", free: 7, total: 100 }, { name: "local-lvm", free: 500, total: 600 }], isos: [ISO], bridges: ["vmbr0", "vmbr1"], networks: [{ name: "vmbr0", cidr: "192.0.2.5/24", gateway: "192.0.2.1" }, { name: "vmbr1", cidr: "10.9.0.1/16", gateway: "" }], ctStores: [{ name: "local-lvm", free: 500, total: 600 }], templates: [{ name: DEB, ready: false }, { name: UBU, ready: true }], node: { cpu: 13, memory: 32768, memoryUsed: 8192, disk: 90, diskUsed: 85, uptime: 7200, version: "9.1.1" },
  storages: [{ name: "local", type: "dir", active: true, iso: true, free: 9, total: 20 }, { name: "nas", type: "nfs", active: true, iso: true, free: 3, total: 90 }, { name: "eski<b>", type: "cifs", active: false, iso: false, free: 0, total: 0 }],
  tasks: [{ type: "vzdump", id: "101", user: "root@pam", start: T - 60, end: 0, status: "" }, { type: "qmstart", id: "103", user: "root@pam", start: T - 600, end: T - 590, status: "OK" }, { type: "imgcopy", id: "", user: "root@pam", start: T - 700, end: T - 690, status: "bozuk <i>" }, { type: "vzdump", id: "102", user: "x", start: T - 800, end: T - 700, status: "WARNINGS: 1" }], guests: LIST, ...x });
const KEYS = [{ path: "~/.ssh/pve", type: "ED25519", fp: FP("a"), public: PUB }, { path: "~/.ssh/iki", type: "ED25519", fp: FP("b"), public: PUB + "B" }];

async function open(d = {}, { platform = "proxmox-host", failVar = "", lang, home, noTask, vault } = {}) {
  let n = 0;
  return boot({ ...(lang ? { lang } : {}), hash: "#s=web1&p=proxmox", overrides: {
    "/api/server": u => { const s = fixture("server-" + u.searchParams.get("name")); Object.assign(s.server, { platform, os: "linux" }); return s; },
    ...(home ? { "/api/home": home } : {}),
    ...(vault ? { "/api/vault": { available: true, exists: true, unlocked: true, retryAfter: 0, idleMin: 15, stored: [], sudo: ["web1"] } } : {}),
    "/api/proxmox": () => ({ server: "web1", pve: W(), keys: KEYS, action: "ready", ...(typeof d === "function" ? d() : d) }),
    "/api/vars": (u, o) => { const b = typeof o.body === "string" ? JSON.parse(o.body) : o.body; if (b && b.name === failVar) return { status: 500, body: "yazılamadı" }; return b ? { ok: true } : { vars: [] }; },
    "/api/server-create": { ok: true },
    "/api/term/task": () => (noTask ? { status: 409, body: "dolu" } : { id: "k" + (++n), kind: "task", title: "x" }), "/api/term/close": { ok: true }, "/api/term/resize": { ok: true }, "/api/term/input": { ok: true },
  } });
}
const posts = (h, path) => h.calls.filter(c => c.path === path && c.body).map(c => c.body);
const vars = h => posts(h, "/api/vars").map(b => [b.name.replace("proxmox_", ""), b.action === "set" ? b.value : null]);
const tasks = h => posts(h, "/api/term/task").map(b => [b.server, b.package, b.action, !!b.approved]);
const exit = async (h, action, code = 0, server = "web1") => { h.win.dispatchEvent(new h.win.CustomEvent("keylab:taskexit", { detail: { server, pkg: PKG, action, code } })); await h.settle(); };
const set = (h, sel, v) => { const el = h.$(sel); el.value = v; el.dispatchEvent(new h.win.Event(el.tagName === "SELECT" ? "change" : "input", { bubbles: true })); };
const fill = (h, v) => Object.entries(v).forEach(([k, x]) => set(h, `[data-vmf="${k}"]`, String(x)));
const parts = h => Object.fromEntries(h.$$("[data-vmp]").map(i => [i.dataset.vmp, Number(i.value)]));
const msg = h => txt(h.$("#vm-msg"));
const shown = h => h.$("#vmmodal").classList.contains("open"), termOpen = h => h.$("#termmodal").classList.contains("open");
const save = async h => { h.$("#vm-body").dispatchEvent(new h.win.Event("submit", { bubbles: true, cancelable: true })); await h.settle(); await h.settle(); };
// ayrıntı yalnız seçili makine için çizilir: card önce listeden seçer, host sunucu sayfasına döner
const choose = (h, id) => { if (h.$(".pve-row[aria-current]").dataset.pick !== id) h.$(`.pve-row[data-pick="${id}"]`).dispatchEvent(new h.win.MouseEvent("click", { bubbles: true })); };
const card = (h, id) => { choose(h, id); return h.$(`[data-guest="${id}"]`); }, host = h => { choose(h, ""); return h.$(".pve-main"); };
const menuItems = h => h.$$(".pop-menu [data-act]"), menu = (h, id) => { const b = card(h, id).querySelector("[data-pvemenu]"); if (!b) return []; b.click(); return menuItems(h); };
const acts = (h, id) => menu(h, id).filter(b => !b.getAttribute("aria-disabled")).map(b => b.dataset.act);
const press = async (h, id, act) => { const b = card(h, id).querySelector(`[data-pve="${act}"]`) || menu(h, id).find(i => i.dataset.act === act); await h.click(b); await h.settle(); };
const RUN = ["console", "reboot", "shutdown", "stop"], SET = ["resize", "disk_add", "net_add", "settings"];
const hostMenu = h => h.$('.pve-row[data-pick=""]').dispatchEvent(new h.win.MouseEvent("contextmenu", { bubbles: true, cancelable: true }));
const tabOf = h => h.$(".pve-panel:not([hidden])").dataset.panel;
const closeTerms = async h => { for (const s of h.win.__esObj) s.emit("exit", "0"); await h.settle(); while (h.$("#term-dock .term-chip-x")) await h.click("#term-dock .term-chip-x"); };
const openNew = h => h.click('[data-pve="new"]');

test("sekme yalnız Proxmox sunucusunda; açılınca sunucuya bağlanılmaz", async () => {
  const h = await open(); assert.equal(txt(h.$('#srv-tabs [aria-selected="true"]')), "Proxmox"); assert.equal(h.$$("#tab-proxmox").length, 1); assert.equal(tasks(h).length, 0); assert.deepEqual(h.errors, []); h.close();
  const g = await open({}, { platform: "generic" }); assert.equal(g.$("#tab-proxmox"), null); assert.equal(g.$("#srv-pve"), null); g.close();
});

test("kartlar: VM ve CT, duruma göre düğmeler; adı tanınmayan konuğa dokunulmaz; metin kaçışlanır", async () => {
  const h = await open();
  assert.equal(h.$$(".vm-grid .vm-card").length, LIST.length);
  assert.match(txt(card(h, "101")), /^VM<b>eski<\/b>çalışıyor/); assert.deepEqual(acts(h, "101"), ["console"], "adı tanınmasa da ekranı görülebilir");
  assert.match(txt(card(h, "102")), /^CTdnskapalı/); assert.deepEqual(acts(h, "102"), ["start", "snapshot", "clone", ...SET]); assert.deepEqual(acts(h, "103"), [...RUN, "snapshot", ...SET]);
  assert.match(txt(card(h, "103")), /2 çekirdek · disk 80 GB bellek 1 \/ 4 GB açılış:/);
  assert.match(txt(card(h, "105")), /kuruluyor.*Continue with autoinstall/); assert.deepEqual(acts(h, "105"), ["console", "stop"]);
  assert.match(txt(card(h, "106")), /tamamlanmayı bekliyor/); assert.deepEqual(acts(h, "106"), ["finish", "delete"]);
  assert.match(txt(card(h, "107")), /192\.0\.2\.7.*Bölümler ⚠.*\/var <i>.*SHA256:h/); assert.deepEqual(acts(h, "107"), [...RUN, "snapshot", ...SET, "add"]);
  assert.deepEqual(acts(h, "109"), ["start", "snapshot", "clone", ...SET, "delete"]); h.close();
});

test("güç: soru kartta sorulur, hedef ve işlem yazılır, terminalde e/h istenmez; bitince değişkenler silinir", async () => {
  const h = await open();
  await press(h, "103", "shutdown"); assert.match(txt(card(h, "103")), /Kapatılsın mı\?/); assert.equal(tasks(h).length, 0); await press(h, "103", "no"); assert.deepEqual(acts(h, "103"), [...RUN, "snapshot", ...SET]);
  for (const [id, op, target, word] of [["103", "shutdown", "vm 103 dosya", "kapatılıyor…"], ["103", "reboot", "vm 103 dosya", "yeniden başlatılıyor…"], ["103", "stop", "vm 103 dosya", "durduruluyor…"], ["102", "start", "ct 102 dns", "başlatılıyor…"]]) {
    const v = vars(h).length, t = tasks(h).length;
    await press(h, id, op); if (op !== "start") await press(h, id, "yes");
    assert.deepEqual(vars(h).slice(v), [["guest", target], ["power", op]]); assert.deepEqual(tasks(h).slice(t), [["web1", PKG, "power", true]]);
    assert.match(txt(card(h, id)), new RegExp(word)); for (const other of ["103", "102", "109"]) assert.deepEqual([...card(h, other).querySelectorAll("[data-pve]")].map(b => b.dataset.pve).concat(acts(h, other)).filter(a => !["add", "open", "console"].includes(a)), [], "iş sürerken başka eylem başlatılamaz"); assert.ok(h.$('[data-pve="read"]').disabled);
    await exit(h, "power"); assert.deepEqual(vars(h).slice(v + 2), [["guest", null], ["power", null]]); assert.ok(acts(h, id).length);
    await closeTerms(h);
  }
  assert.deepEqual(h.errors, []); h.close();
});

test("kasadaki parolayla terminal açılmaz; soru sorulursa ya da hata olursa açılır, başarıda sekme kalkar", async () => {
  const enc = s => Buffer.from(s, "utf8").toString("base64"), last = h => h.win.__esObj.at(-1);
  const go = async o => { const h = await open({}, o); await h.settle(); await press(h, "102", "start"); return h; };
  const plain = await go({}); assert.ok(termOpen(plain), "parola kasada değilse terminal açılır"); plain.close();
  const h = await go({ vault: true }); assert.equal(termOpen(h), false); assert.equal(h.$$("#term-dock .term-chip").length, 1);
  last(h).emit("data", enc("TASK [motor] ***\r\nok: [web1]\r\n")); h.timers.run(1000); assert.equal(termOpen(h), false);
  last(h).emit("exit", "0"); await h.settle(); assert.equal(termOpen(h), false); assert.equal(h.$$("#term-dock .term-chip").length, 0); assert.ok(acts(h, "102").includes("start")); assert.deepEqual(h.errors, []); h.close();
  const bad = await go({ vault: true }); last(bad).emit("exit", "2"); await bad.settle(); assert.ok(termOpen(bad)); bad.close();
  for (const q of ["sudo parolası kabul edilmedi\r\n\x1b[1mpve sudo parolası: \x1b[0m", "Are you sure (yes/no)?"]) { const g = await go({ vault: true }); last(g).emit("data", enc(q)); assert.equal(termOpen(g), false); g.timers.run(1000); assert.ok(termOpen(g), q); last(g).emit("exit", "0"); await g.settle(); assert.ok(termOpen(g), "açılmış pencere kendiliğinden kapanmaz"); g.close(); }
  const cut = await go({ vault: true }); last(cut).emit("data", enc("TASK [a:")); last(cut).emit("data", enc(" b]\r\n")); cut.timers.run(1000); assert.equal(termOpen(cut), false, "yarım gelen satır soru sayılmaz");
  await cut.click("#term-dock .term-chip-x"); await cut.click("#term-dock .term-chip-x"); assert.ok(acts(cut, "102").includes("start"), "görev kapatılınca kart serbest kalır"); cut.close();
});

test("snapshot: alma, geri dönme, silme; ad denetlenir, liste açık kalır", async () => {
  const snapshots = [{ name: "son", time: T - 3600, ram: true, ready: true }, { name: "yarim", time: 0, ram: false, ready: false }], guests = LIST.map(g => (g.id === "103" ? { ...g, snapshots } : g));
  const h = await open({ pve: W({ guests }) }, { vault: true }), box = id => card(h, id).querySelector('[data-panel="snap"]'), ops = (id, s) => [...box(id).querySelectorAll(s + " [data-pve]")].map(b => b.dataset.pve);
  assert.match(txt(box("103")), /^son 1 sa bellek dahil.*yarim yarım kalmış/); assert.deepEqual(ops("103", '[data-snap="son"]'), ["snapshot_rollback", "snapshot_delete"]); assert.deepEqual(ops("103", '[data-snap="yarim"]'), ["snapshot_delete"]);
  assert.equal(box("101"), null, "adı tanınmayan"); for (const id of ["105", "106"]) assert.equal(box(id), null, "kurulumu bitmemiş"); assert.ok(box("102") && box("107"));
  await press(h, "103", "snapshot"); assert.match(h.$("[data-pvesnap]").value, /^once-\d{8}-\d{4}$/);
  for (const bad of ["", "a", "1a", "a b", "--start", "çay", "Current", "son"]) { set(h, "[data-pvesnap]", bad); await press(h, "103", "yes"); assert.ok(txt(h.$("[data-pvemsg]")), bad); assert.equal(tasks(h).length, 0, bad); }
  set(h, "[data-pvesnap]", "yeni_1"); await press(h, "103", "yes"); assert.deepEqual(vars(h), [["guest", "vm 103 dosya"], ["snapshot", "yeni_1"]]); assert.deepEqual(tasks(h), [["web1", PKG, "snapshot", true]]); assert.equal(termOpen(h), false); assert.match(txt(card(h, "103")), /snapshot alınıyor…/); assert.deepEqual(ops("103", ""), []);
  await exit(h, "snapshot"); assert.deepEqual(vars(h).slice(2), [["guest", null], ["snapshot", null]]); assert.equal(tabOf(h), "snap", "iş bitince sonucu görünen sekmede kalınır"); await closeTerms(h);
  await press(h, "103", "snapshot_delete"); assert.match(txt(card(h, "103")), /Snapshot silinsin mi\?\s*son/); await press(h, "103", "no"); assert.equal(tasks(h).length, 1);
  await press(h, "103", "snapshot_delete"); await press(h, "103", "yes"); assert.deepEqual(tasks(h).at(-1), ["web1", PKG, "snapshot_delete", true]); await exit(h, "snapshot_delete"); await closeTerms(h);
  await press(h, "103", "snapshot_rollback"); await press(h, "103", "yes"); assert.deepEqual(vars(h).slice(-2), [["guest", "vm 103 dosya"], ["snapshot", "son"]]); assert.deepEqual(tasks(h).at(-1), ["web1", PKG, "snapshot_rollback", false]); assert.ok(termOpen(h), "sunucu adı terminalde"); assert.deepEqual(h.errors, []); h.close();
});

test("bölüm büyütme: yalnız açık ve kullanılmayan alanı olan KeyLab VM'inde, tek tıkla", async () => {
  const more = LIST.map(g => (["107", "109", "105"].includes(g.id) ? { ...g, unused: 20 } : g)), h = await open({ pve: W({ guests: more }) }, { vault: true });
  assert.match(txt(card(h, "107")), /Diskte kullanılmayan alan: 20 GB/); assert.ok(acts(h, "107").includes("grow")); for (const id of ["103", "105", "109"]) assert.ok(!acts(h, id).includes("grow"), id);
  await press(h, "107", "resize"); assert.match(txt(h.$(".vm-ask")), /içindeki bölüm de büyür/); await press(h, "107", "no"); await press(h, "103", "resize"); assert.match(txt(h.$(".vm-ask")), /kendiliğinden büyümez/); await press(h, "103", "no");
  await press(h, "107", "grow"); assert.deepEqual(vars(h), [["guest", "vm 107 web-1"], ["size", "bolum"]]); assert.deepEqual(tasks(h), [["web1", PKG, "resize", true]]); assert.match(txt(card(h, "107")), /bölüm büyüyor…/); assert.deepEqual(h.errors, []); h.close();
});

test("genel bakış: kullanım, depolar ve görevler; eksik okumada VM'ler yine görünür", async () => {
  const h = await open(), o = h.$(".pve-over"); assert.match(txt(o), /Proxmox VE 9\.1\.1.*açılış:/); assert.deepEqual(h.$$(".pve-meter > div").map(txt), ["İşlemci %13", "Bellek 8 / 32 GB", "Kök disk 85 / 90 GB", "local dir · 11 / 20 GB", "nas nfs · 87 / 90 GB"]); assert.match(txt(o), /eski<b> deposu etkin değil\./);
  assert.deepEqual(h.$$(".pve-meter progress").map(p => p.className), ["", "", "full", "", "full"]);
  const t = h.$('[data-fold="tasks"]'); assert.match(txt(t.querySelector("summary")), /^Son görevler 4 hatalı: 1$/);
  assert.deepEqual([...t.querySelectorAll("li")].map(l => txt(l).split(" ").slice(0, 3).join(" ")), ["sürüyor Yedek alma", "✔ Başlatma 103", "hata imgcopy 12", "uyarı Yedek alma"]); assert.match(txt(t), /bozuk <i>/); assert.deepEqual(h.errors, []); h.close();
  const g = await open({ pve: W({ node: null, storages: null, tasks: null }) }); assert.match(txt(g.$(".pve-over")), /Genel durum okunmamış.*ISO tutabilen etkin depo yok/); assert.equal(g.$$(".vm-grid .vm-card").length, LIST.length); assert.deepEqual(g.errors, []); g.close();
});

const setf = (h, v) => Object.entries(v).forEach(([k, x]) => { const e = h.$(`[data-pvef="${k}"]`); if (typeof x === "boolean") e.checked = x; else e.value = x; e.dispatchEvent(new h.win.Event("input", { bubbles: true })); });
const CTN = G("110", "ag", { kind: "ct", running: false, net: "192.0.2.60/24", gateway: "192.0.2.1", bridge: "vmbr0", onboot: true, disks: [{ name: "mp0", size: 20, path: "/mnt/a<b>" }] }), VMI = G("111", "isolu", { cd: ISO, series: { cpu: [10, -1, 50, 60], memory: [20, 20, 20, 20] } });

test("ayarlar: yalnız değişen yazılır; adres ve ISO", async () => {
  const h = await open({ pve: W({ guests: [CTN, VMI, MINE("105", "kur1", "installing")], cds: [ISO, "nas:iso/win.iso"] }) }), m = id => card(h, id);
  assert.match(txt(m("110")), /mp0 20 GB \/mnt\/a<b>.*başlar: Evet.*192\.0\.2\.60\/24/); assert.match(txt(m("111")), /başlar: Hayır.*Takılı ISO: local:iso/); assert.deepEqual(acts(h, "105"), ["console", "stop"], "kurulumu sürene dokunulmaz"); assert.equal(h.$('[data-pvetab="set"]'), null);
  await press(h, "110", "settings"); await press(h, "110", "yes"); assert.match(txt(h.$("[data-pvemsg]")), /Değişen bir şey yok/); setf(h, { ip: "192.0.2.300" }); await press(h, "110", "yes"); assert.match(txt(h.$("[data-pvemsg]")), /gibi yazılmalı/); assert.equal(tasks(h).length, 0);
  setf(h, { ip: "192.0.2.61", onboot: "0" }); await press(h, "110", "yes"); assert.deepEqual(vars(h), [["guest", "ct 110 ag"], ["setting", "acilis=0 ip=192.0.2.61/24 gw=192.0.2.1"]]); assert.deepEqual(tasks(h), [["web1", PKG, "settings", true]]); assert.match(txt(card(h, "110")), /ayar değişiyor…/);
  await exit(h, "settings"); assert.deepEqual(vars(h).slice(2), [["guest", null], ["setting", null]]); let v = vars(h).length;
  await press(h, "110", "settings"); setf(h, { addr: "dhcp" }); assert.equal(h.$('[data-pvef="ip"]'), null); await press(h, "110", "yes"); assert.deepEqual(vars(h)[v + 1], ["setting", "ip=dhcp"]); await exit(h, "settings"); v = vars(h).length;
  await press(h, "111", "settings"); setf(h, { cd: "" }); await press(h, "111", "yes"); assert.deepEqual(vars(h)[v + 1], ["setting", "iso=yok"]); await exit(h, "settings"); v = vars(h).length;
  await press(h, "111", "settings"); setf(h, { cd: "nas:iso/win.iso" }); await press(h, "111", "yes"); assert.deepEqual(vars(h)[v + 1], ["setting", "iso=nas:iso/win.iso"]); assert.deepEqual(h.errors, []); h.close();
});

test("ek disk ve kopya: istek, denetim; açık konuk kopyalanmaz", async () => {
  const h = await open({ pve: W({ guests: [CTN, VMI] }) }); assert.equal(card(h, "111").querySelector('[data-pve="clone"]'), null);
  await press(h, "110", "disk_add"); for (const [x, why] of [[{ size: "0" }, /pozitif/], [{ size: "5", path: "/etc" }, /\/mnt\/veri/], [{ path: "/mnt/../x" }, /\/mnt\/veri/]]) { setf(h, x); await press(h, "110", "yes"); assert.match(txt(h.$("[data-pvemsg]")), why); } assert.equal(tasks(h).length, 0);
  setf(h, { path: "/srv/b" }); await press(h, "110", "yes"); assert.deepEqual(vars(h), [["guest", "ct 110 ag"], ["size", "disk=5"], ["store", "local-lvm"], ["setting", "yol=/srv/b"]]); await exit(h, "disk_add"); let v = vars(h).length;
  await press(h, "111", "disk_add"); assert.equal(h.$('[data-pvef="path"]'), null); await press(h, "111", "yes"); assert.deepEqual(vars(h).slice(v), [["guest", "vm 111 isolu"], ["size", "disk=20"], ["store", "local-lvm"]]); await exit(h, "disk_add"); v = vars(h).length;
  await press(h, "110", "clone"); assert.equal(h.$('[data-pvef="name"]').value, "ag-2"); for (const [n, why] of [["isolu", /zaten kullanılıyor/], ["A b", /küçük harf/]]) { setf(h, { name: n }); await press(h, "110", "yes"); assert.match(txt(h.$("[data-pvemsg]")), why); }
  setf(h, { name: "ag-3" }); await press(h, "110", "yes"); assert.deepEqual(vars(h).slice(v), [["guest", "ct 110 ag"], ["setting", "ad=ag-3"], ["store", "local-lvm"]]); assert.deepEqual(tasks(h).at(-1), ["web1", PKG, "clone", true]); assert.deepEqual(h.errors, []); h.close();
});

test("ek disk silme: yalnız kapalıyken, sunucu adı terminalde sorulur", async () => {
  const d = { disks: [{ name: "scsi1", size: 500, path: "" }] }, h = await open({ pve: W({ guests: [CTN, G("112", "acik", d), G("113", "kapali", { ...d, running: false })] }) }), del = id => card(h, id).querySelector('[data-pve="disk_delete"]');
  assert.ok(del("112").disabled, "açıkken silinemez ama düğme yerinde durur"); assert.match(txt(del("112").parentElement), /500 GB Sil\s*Önce kapatın$/); await h.click(del("112")); assert.equal(h.$(".vm-ask"), null); assert.equal(del("113").disabled, false); assert.doesNotMatch(txt(del("113").parentElement), /Önce kapatın/); await press(h, "113", "disk_delete"); assert.match(txt(card(h, "113")), /Bu disk silinsin mi\?scsi1 500 GB.*fstab.*geri alınamaz|scsi1 500 GB.*geri alınamaz.*fstab/); await press(h, "113", "no"); assert.equal(tasks(h).length, 0);
  await press(h, "110", "disk_delete"); assert.doesNotMatch(txt(card(h, "110")), /fstab/); await press(h, "110", "yes"); assert.deepEqual(vars(h), [["guest", "ct 110 ag"], ["setting", "disk=mp0 gb=20"]]); assert.deepEqual(tasks(h), [["web1", PKG, "disk_delete", false]], "onay terminalde");
  assert.match(txt(card(h, "110")), /disk siliniyor…/); await exit(h, "disk_delete"); assert.deepEqual(vars(h).slice(2), [["guest", null], ["setting", null]]); assert.deepEqual(h.errors, []); h.close();
});

test("disk büyütme ve taşıma: istek denetlenir; container kapalıyken taşınır; İngilizce tamdır", async () => {
  const D = (path, x) => ({ root: { name: "scsi0", size: 80, path: "", store: "local-lvm" }, disks: [{ name: "scsi1", size: 20, path, store: "local-lvm", ...x }] }), ct = { kind: "ct", root: { name: "rootfs", size: 8, path: "", store: "kucuk" }, disks: [] };
  const P = { pve: W({ ctStores: [{ name: "kucuk", free: 7, total: 9 }], guests: [MINE("120", "web", "ready", D("/mnt/veri")), G("121", "eski", D("")), G("122", "dns", ct), G("123", "dns2", { ...ct, running: false }), G("124", "snapli", { ...D("", { size: 9 }), root: null, snapshots: [{ name: "ilk", time: T, ram: false, ready: true }] })] }) };
  const h = await open(P), b = (id, act, disk) => card(h, id).querySelector(`[data-pve="${act}"][data-disk="${disk}"]`), go = async (id, act, disk) => { await h.click(b(id, act, disk)); await h.settle(); };
  assert.match(txt(b("120", "disk_grow", "scsi1").parentElement), /scsi1 20 GB \/mnt\/veri local-lvm Büyüt ?Taşı ?Sil Silmek için önce kapatın$/); assert.equal(b("120", "disk_grow", "scsi0"), null, "açılış diski Boyut ile büyür"); assert.equal(b("122", "disk_move", "rootfs"), null, "taşınacak başka depo yok");
  await go("120", "disk_grow", "scsi1"); assert.match(txt(h.$(".vm-ask")), /Klasör de VM kapatılmadan büyür/); for (const v of ["19", "1.5", "", "-3"]) { setf(h, { size: v }); await press(h, "120", "yes"); assert.match(txt(h.$("[data-pvemsg]")), /büyük bir tam sayı/, v); } assert.equal(tasks(h).length, 0);
  setf(h, { size: "20" }); await press(h, "120", "yes"); assert.deepEqual(vars(h), [["guest", "vm 120 web"], ["setting", "disk=scsi1 gb=20 yeni=20"]], "yarım kalan klasör yinelenir"); assert.deepEqual(tasks(h), [["web1", PKG, "disk_grow", true]]); await exit(h, "disk_grow");
  await go("121", "disk_grow", "scsi1"); assert.match(txt(h.$(".vm-ask")), /kendiliğinden büyümez/); setf(h, { size: "20" }); await press(h, "121", "yes"); assert.match(txt(h.$("[data-pvemsg]")), /büyük bir tam sayı/); await press(h, "121", "no");
  const v = vars(h).length; await go("120", "disk_move", "scsi0"); assert.deepEqual([...h.$$('[data-pvef="store"] option')].map(o => o.value), ["kucuk"], "durduğu depo listede yok"); assert.match(txt(card(h, "120")), /boş yer diskin boyutundan az/); await press(h, "120", "yes");
  assert.deepEqual(vars(h).slice(v), [["guest", "vm 120 web"], ["setting", "disk=scsi0 gb=80"], ["store", "kucuk"]]); assert.match(txt(card(h, "120")), /disk taşınıyor…/); await exit(h, "disk_move"); assert.deepEqual(vars(h).slice(v + 3), [["guest", null], ["setting", null], ["store", null]]);
  await go("124", "disk_move", "scsi1"); assert.match(txt(card(h, "124")), /önce snapshot'ı silin/); await press(h, "124", "no"); assert.deepEqual(h.errors, []); h.close();
  const c = await open({ pve: W({ ctStores: [{ name: "local-lvm", free: 500, total: 600 }, { name: "kucuk", free: 7, total: 9 }], guests: P.pve.guests }) }), m = id => card(c, id).querySelector('[data-pve="disk_move"]');
  assert.ok(m("122").disabled); assert.match(txt(m("122").parentElement), /Taşı Önce kapatın$/); assert.equal(m("123").disabled, false); await c.click(m("123")); assert.doesNotMatch(txt(c.$(".vm-ask")), /VM açık/); assert.doesNotMatch(txt(card(c, "123")), /boş yer diskin/); c.close();
  const e = await open(P, { lang: "en" }), look = id => { const el = card(e, id); e.win.KeyLabI18n.translateTree(); assert.doesNotMatch(txt(el), /[çğışÇĞİŞ]|Büyü|Taşı|Silmek/, id); };
  for (const [id, act] of [["120", "disk_grow"], ["121", "disk_grow"], ["120", "disk_move"], ["124", "disk_move"]]) { await e.click(card(e, id).querySelector(`[data-pve="${act}"][data-disk="scsi1"]`)); await e.settle(); look(id); await press(e, id, "no"); } e.close();
});

test("NFS deposu ve güncellemeler: istek denetlenir; liste yalnız gösterilir; İngilizce tamdır", async () => {
  const U = { updates: [{ name: "pve-<b>", from: "1", to: "2" }, { name: "yeni", from: "", to: "3" }] }, h = await open({ pve: W(U) }), yes = async () => { await h.click('.pve-over [data-pve="yes"]'); await h.settle(); };
  assert.match(txt(h.$('[data-fold="updates"]')), /^Bekleyen güncellemeler 2.*pve-<b> 1 → 2yeni 3 Güncelle$/); assert.equal(txt(h.$('[data-fold="updates"] button')), "Güncelle");
  await h.click('[data-pve="storage_add"]'); const ok = { name: "nas2", host: "192.0.2.9", path: "/volume1/yedek" };
  for (const [x, why] of [[{ name: "" }, /Depo adı/], [{ name: "nas" }, /zaten/], [{ host: "a b" }, /Sunucu 192/], [{ path: "yedek" }, /Paylaşılan/], [{ path: "/a/../b" }, /Paylaşılan/], [{ backup: false }, /neyi tutacağını/]]) { setf(h, { ...ok, backup: true, ...x }); await yes(); assert.match(txt(h.$("[data-pvemsg]")), why, JSON.stringify(x)); } assert.equal(tasks(h).length, 0);
  setf(h, { ...ok, backup: true, iso: true, images: true }); await yes(); assert.deepEqual(vars(h), [["setting", "tur=nfs ad=nas2 sunucu=192.0.2.9 yol=/volume1/yedek icerik=backup,iso,images"]]); assert.deepEqual(tasks(h), [["web1", PKG, "storage_add", true]]); await exit(h, "storage_add"); assert.ok(h.$('[data-pve="storage_add"]')); assert.deepEqual(h.errors, []); h.close();
  const n = await open({ pve: W({ updates: null }) }); assert.equal(n.$('[data-fold="updates"]'), null); n.close();
  const e = await open({ pve: W({ ...U, guests: [CTN, G("113", "k", { running: false, disks: [{ name: "scsi1", size: 5, path: "" }] })] }) }, { lang: "en" }), tr = el => { e.win.KeyLabI18n.translateTree(); return txt(el()); };
  assert.match(tr(() => e.$('[data-fold="updates"]')), /^Pending updates 2Proxmox refreshes.*Update$/); await e.click('[data-pve="storage_add"]'); assert.doesNotMatch(tr(() => e.$(".vm-ask")), /[çğışÇĞİŞ]|Ekle|Yedek/); await e.click('.pve-over [data-pve="no"]');
  for (const id of ["110", "113"]) { await press(e, id, "disk_delete"); assert.match(tr(() => e.$(".vm-ask")), /^Delete this disk\?.*cannot be undone.*Delete diskCancel$/); await press(e, id, "no"); } e.close();
});

test("ağ kartları: ekleme, değiştirme, silme; yalnız değişen gönderilir", async () => {
  const N = (name, x) => ({ name, mac: "BC:24:11:AA:00:01", bridge: "vmbr0", vlan: 0, up: true, address: "", ...x }), nets = [N("net0", { bridge: "ovs9", vlan: 5 }), N("net1", { mac: "BC:24:11:AA:00:02", up: false })];
  const guests = [G("130", "ikikart", { nets }), G("131", "tek", { kind: "ct", nets: [N("net0", { address: "dhcp" })] }), MINE("105", "kur1", "installing", { nets })];
  const run = async (id, net, act, f, why) => { const h = await open({ pve: W({ guests }) }), c = card(h, id); if (net) await h.click(c.querySelector(`[data-net="${net}"] [data-pve="${act}"]`)); else await press(h, id, act); if (f) setf(h, f); const ask = txt(h.$(".vm-ask")); await press(h, id, "yes"); if (why) assert.match(txt(h.$("[data-pvemsg]")), why); const r = [vars(h).filter(v => v[0] === "setting").map(v => v[1])[0], ...(tasks(h)[0] || []).slice(2), ask]; assert.deepEqual(h.errors, []); h.close(); return r; };
  const h = await open({ pve: W({ guests }) }); assert.match(txt(card(h, "130").querySelector('[data-net="net0"]')), /net0 ovs9 VLAN 5 BC:24:11:AA:00:01 ?Değiştir ?Sil/); assert.match(txt(card(h, "130").querySelector('[data-net="net1"]')), /kablo kesik/); assert.equal(card(h, "105").querySelector('[data-net] button'), null, "kurulurken dokunulmaz"); h.close();
  assert.deepEqual((await run("130", "", "net_add", { bridge: "vmbr1", vlan: "20" })).slice(0, 3), ["ag=vmbr1 vlan=20", "net_add", true]); assert.equal((await run("131", "", "net_add"))[0], "ag=vmbr0 ip=dhcp"); assert.equal((await run("131", "", "net_add", { addr: "" }))[0], "ag=vmbr0");
  assert.equal((await run("130", "net0", "net_set", { bridge: "vmbr1", vlan: "" }))[0], "kart=net0 mac=BC:24:11:AA:00:01 ag=vmbr1 vlan=yok"); assert.deepEqual((await run("130", "net1", "net_set", { up: "1" })).slice(0, 2), ["kart=net1 mac=BC:24:11:AA:00:02 bagli=1", "net_set"]);
  for (const a of [["130", "net0", "net_set", null, /Değişen bir şey yok/], ["130", "net0", "net_set", { vlan: "4095" }, /1-4094/], ["130", "", "net_add", { vlan: "0" }, /1-4094/]]) assert.equal((await run(...a))[0], undefined);
  const two = await run("130", "net1", "net_delete"), one = await run("131", "net0", "net_delete"); assert.deepEqual(two.slice(0, 3), ["kart=net1 mac=BC:24:11:AA:00:02", "net_delete", true]); assert.match(one[3], /tek ağ kartı/); assert.doesNotMatch(two[3], /tek ağ kartı/);
  const fix = await open({ pve: W({ guests }) }); await press(fix, "131", "net_add"); setf(fix, { addr: "fixed" }); setf(fix, { ip: "10.0.0.5" }); await press(fix, "131", "yes"); assert.match(txt(fix.$("[data-pvemsg]")), /10\.0\.0\.5\/24/); setf(fix, { ip: "10.0.0.5/24" }); await press(fix, "131", "yes"); assert.deepEqual(vars(fix).at(-1), ["setting", "ag=vmbr0 ip=10.0.0.5/24"]); fix.close();
  const e = await open({ pve: W({ guests }) }, { lang: "en" }), clean = () => { e.win.KeyLabI18n.translateTree(); assert.doesNotMatch(txt(e.$(".vm-ask")), /[çğışÇĞİŞ]|Kablo|Kart/); };
  for (const id of ["130", "131"]) { await press(e, id, "net_add"); clean(); await press(e, id, "no"); for (const act of ["net_set", "net_delete"]) { await e.click(card(e, id).querySelector(`[data-net="net0"] [data-pve="${act}"]`)); clean(); await press(e, id, "no"); } } e.close();
});

test("sunucunun diskleri: boş olan hazırlanır, kullanılmayan sıfırlanır, kullanılana düğme yok", async () => {
  const D = (path, x) => ({ path, id: "0123456789abcdef", model: "M<b>", serial: "S-1", kind: "ssd", size: 931, health: "PASSED", used: "", where: [], guests: [], busy: false, ...x });
  const hostDisks = [D("/dev/sda", { used: "LVM", where: ["pve"], busy: true }), D("/dev/sdb"), D("/dev/sdc", { used: "ntfs", kind: "unknown", health: "FAILED!" }), D("/dev/sdd", { guests: ["101"] }), D("/dev/sde", { busy: true })], storages = [{ name: "disk1", type: "dir", active: true, iso: false, free: 1, total: 2 }];
  const at = async (path, act, f, opt) => { const h = await open({ pve: W({ hostDisks, storages }) }, { vault: true, ...opt }), row = () => h.$(`[data-hostdisk="${path}"]`); if (act) await h.click(row().querySelector(`[data-pve="${act}"]`)); if (f) setf(h, f); return { h, row, yes: async () => { await h.click(row().querySelector('[data-pve="yes"]')); await h.settle(); } }; };
  let o = await at("/dev/sda"); assert.deepEqual(o.h.$$("[data-hostdisk]").map(r => [...r.querySelectorAll("button")].map(b => b.dataset.pve).join()), ["", "host_disk_init", "host_disk_wipe", "", ""]);
  assert.match(txt(o.h.$('[data-fold="disks"] summary')), /^Sunucunun diskleri 5 boş: 1$/); assert.match(txt(o.row()), /^\/dev\/sda M<b> SSD · 931 GB kullanılıyor: LVM · pve$/); assert.match(txt(o.h.$('[data-hostdisk="/dev/sdc"]')), /M<b> 931 GB disk arızalı dolu, kullanılmıyor: ntfs/); assert.match(txt(o.h.$('[data-hostdisk="/dev/sdd"]')), /kullanan makine: 101$/); o.h.close();
  o = await at("/dev/sdb", "host_disk_init"); assert.match(txt(o.row()), /seri no: S-1.*tanımadığı bir veri/); assert.equal(o.h.$('[data-pvef="name"]').value, "disk2", "boştaki ilk ad"); setf(o.h, { kind: "zfs" }); assert.match(txt(o.row()), /ikinci bir boş disk gerekir/); assert.equal(o.h.$('[data-pvef="twin"]'), null); await o.yes();
  assert.deepEqual([vars(o.h), tasks(o.h), termOpen(o.h)], [[["setting", "disk=/dev/sdb kimlik=0123456789abcdef tur=zfs ad=disk2"]], [["web1", PKG, "host_disk_init", true]], false]); assert.match(txt(o.row()), /hazırlanıyor…/); o.h.close();
  for (const [name, why] of [["disk1", /zaten kullanılıyor/], ["1x", /harfle başlamalı/]]) { o = await at("/dev/sdb", "host_disk_init", { name }); await o.yes(); assert.match(txt(o.h.$("[data-pvemsg]")), why); assert.equal(tasks(o.h).length, 0); o.h.close(); }
  o = await at("/dev/sdc", "host_disk_wipe"); assert.match(txt(o.row()), /Geri alınamaz/); assert.equal(o.h.win.document.activeElement.dataset.pve, "no"); await o.yes(); assert.deepEqual([vars(o.h), tasks(o.h), termOpen(o.h)], [[["setting", "disk=/dev/sdc kimlik=0123456789abcdef"]], [["web1", PKG, "host_disk_wipe", false]], true], "sunucu adı terminalde sorulur"); assert.deepEqual(o.h.errors, []); o.h.close();
  const none = await open({ pve: W({ hostDisks: null }) }); assert.equal(none.$('[data-fold="disks"]'), null); none.close();
  for (const [path, act] of [["/dev/sdb", "host_disk_init"], ["/dev/sdc", "host_disk_wipe"]]) { o = await at(path, act, null, { lang: "en" }); for (const kind of act === "host_disk_init" ? ["ext4", "lvmthin", "zfs"] : [""]) { if (kind) setf(o.h, { kind }); o.h.win.KeyLabI18n.translateTree(); assert.doesNotMatch(txt(o.h.$('[data-fold="disks"]')), /[çğışÇĞİŞ]|Depo|Vazgeç/); } o.h.close(); }
});

test("ZFS disk uyarısı: sağlam havuzda yok; sorunlu diski, eşitlemeyi ve okunamayanı yazar", async () => {
  const P = (name, x) => ({ name, state: "ONLINE", resilver: -1, lost: false, bad: [], ...x }), B = (path, x) => ({ path, state: "ONLINE", errors: 0, disk: "", ...x });
  const hostDisks = [{ path: "/dev/sdc", id: "0123456789abcdef", model: "M<b>", serial: "S9", kind: "hdd", size: 931, bytes: 1, health: "", used: "ZFS", where: [], guests: [], busy: true }], zfs = [{ name: "ayna", type: "zfspool", active: true, iso: false, free: 5, total: 9, off: false, where: "", used: [], content: [], disks: [] }];
  const at = async (x, opt) => { const h = await open({ pve: W({ hostDisks, ...x }) }, opt); return { h, all: h.$$("[data-pool]").map(txt), side: txt(h.$(".pve-row.host")) }; };
  let { h, all, side } = await at({ pools: [P("rpool")] }); assert.deepEqual([all, /ZFS/.test(side)], [[], false]); h.close();
  ({ h, all, side } = await at({ pools: [P("rpool"), P("a<b>", { state: "DEGRADED", bad: [B("/dev/sdc1", { state: "FAULTED", errors: 12, disk: "/dev/sdc" }), B("/dev/sdb1", { state: "UNAVAIL" })] }), P("b", { bad: [B("/dev/sdc1", { errors: 3 })], lost: true }), P("c", { state: "DEGRADED", resilver: 45 }), P("d", { state: "SUSPENDED" })] }));
  assert.match(side, /ZFS uyarısı/); assert.equal(all.length, 4); assert.match(all[0], /^a<b> .*Veri duruyor.*\/dev\/sdc1 M<b> seri no: S9 arızalı hata sayısı: 12.*\/dev\/sdb1 bulunamıyor$/); assert.match(all[1], /yazma hatası verdi.*onarılamadı.*hata sayısı: 3/); assert.match(all[2], /eşitleniyor.*%45$/); assert.match(all[3], /ulaşılamıyor/);
  await h.click('[data-pick="101"]'); assert.match(txt(h.$(".pve-row.host")), /ZFS uyarısı/, "makine sayfasında da görünür"); assert.deepEqual(h.errors, []); h.close();
  const note = async x => { const r = await at(x), t = txt(r.h.$(".pve-over")); r.h.close(); return /durumu okunamadı/.test(t); };
  assert.deepEqual([await note({ pools: null, storages: zfs }), await note({ pools: null }), await note({ pools: [], storages: zfs })], [true, false, false]);
  ({ h } = await at({ pools: [...["FAULTED", "DEGRADED", "UNAVAIL", "REMOVED", "OFFLINE"].map((s, i) => P("h" + i, { state: "DEGRADED", bad: [B("/dev/sdx1", { state: s, errors: 1 })] })), P("i", { bad: [B("/dev/sdx1", { errors: 1 })], lost: true }), P("j", { resilver: 1 }), P("k", { state: "UNAVAIL" })] }, { lang: "en" })); h.win.KeyLabI18n.translateTree(); for (const r of h.$$("[data-pool]")) assert.doesNotMatch(txt(r), /[çğışöüÇĞİŞÖÜ]|disk sorunu/); h.close();
});

test("ZFS disk değiştirme: yalnız sorunlu disk ve yeterli boş disk; açılış havuzunda ve eşitlemede yok", async () => {
  const G = 1024 ** 3, D = (c, x) => ({ path: "/dev/sd" + c, id: c.repeat(16), model: "M" + c, serial: "S" + c, kind: "hdd", size: 931, bytes: 931 * G, health: "", used: "", where: [], guests: [], busy: false, ...x }), hostDisks = [D("a", { used: "ZFS", busy: true }), D("b", { bytes: 931 * G - 16 * 1024 ** 2 - 1 }), D("c"), D("d", { bytes: 999 * G }), D("e", { where: ["x"] })];
  const P = x => ({ name: "ayna", state: "DEGRADED", resilver: -1, lost: false, root: false, need: 931 * G, bad: [{ path: "/dev/sdx1", state: "UNAVAIL", errors: 0, disk: "", guid: "12345678901234567890" }], ...x });
  const at = async (pool, opt, disks = hostDisks) => { const h = await open({ pve: W({ hostDisks: disks, pools: [P(pool)] }) }, { vault: true, ...opt }), swap = () => h.$('[data-pve="pool_disk_replace"]'); return { h, swap, t: () => txt(h.$("[data-pool]")) }; };
  let { h, swap, t } = await at(); await h.click(swap()); assert.deepEqual([...h.$('[data-pvef="spare"]').options].map(x => x.value), ["/dev/sdc", "/dev/sdd"]);
  setf(h, { spare: "/dev/sdd" }); assert.match(t(), /\/dev\/sdd Md 931 GB seri no: Sd.*yerine geçer: \/dev\/sdx1/); await h.click('[data-pool] [data-pve="yes"]'); await h.settle();
  assert.deepEqual([vars(h), tasks(h)], [[["setting", `havuz=ayna eski=12345678901234567890 disk=/dev/sdd kimlik=${"d".repeat(16)}`]], [["web1", PKG, "pool_disk_replace", true]]]); assert.match(t(), /disk değiştiriliyor…/); assert.deepEqual(h.errors, []); h.close();
  for (const [pool, disks, want] of [[{ root: true }, hostDisks, /açılış havuzu/], [{}, [hostDisks[1]], /boş bir disk takıp/], [{ resilver: 3 }, hostDisks, /%3/], [{ state: "SUSPENDED" }, hostDisks, /ulaşılamıyor/], [{ bad: [{ ...P().bad[0], guid: "" }] }, hostDisks, /bulunamıyor/]]) {
    ({ h, swap, t } = await at(pool, {}, disks)); assert.equal(swap(), null); assert.match(t(), want); h.close();
  }
  for (const pool of [{}, { root: true }]) { ({ h, swap, t } = await at(pool, { lang: "en" })); if (swap()) await h.click(swap()); h.win.KeyLabI18n.translateTree(); assert.doesNotMatch(t(), /[çğışÇĞİŞ]|Yeni/); h.close(); }
  ({ h, t } = await at({}, { lang: "en" }, [])); h.win.KeyLabI18n.translateTree(); assert.doesNotMatch(t(), /[çğışÇĞİŞ]/); h.close();
});

test("ZFS aynası: yalnız eş boyutta boş disk sunulur, iki disk de gösterilir", async () => {
  const G931 = 931 * 1024 ** 3, D = (c, x) => ({ path: "/dev/sd" + c, id: c.repeat(16), model: "M" + c, serial: "S" + c, kind: "hdd", size: 931, bytes: G931, health: "", used: "", where: [], guests: [], busy: false, ...x });
  const hostDisks = [D("a"), D("b", { bytes: G931 + 16 * 1024 ** 2 }), D("c", { bytes: G931 + 16 * 1024 ** 2 + 1 }), D("d", { used: "ntfs" }), D("e", { guests: ["101"] }), D("f", { serial: "Sa" })];
  const at = async opt => { const h = await open({ pve: W({ hostDisks, storages: [] }) }, { vault: true, ...opt }), row = h.$('[data-hostdisk="/dev/sda"]'); await h.click(row.querySelector('[data-pve="host_disk_init"]')); return { h, t: () => txt(h.$('[data-hostdisk="/dev/sda"] .vm-ask')), yes: async () => { await h.click('[data-hostdisk="/dev/sda"] [data-pve="yes"]'); await h.settle(); } }; };
  let { h, t, yes } = await at(); assert.equal(h.$('[data-pvef="twin"]'), null, "yalnız ZFS'te"); setf(h, { kind: "zfs" }); assert.deepEqual([...h.$('[data-pvef="twin"]').options].map(x => x.value), ["", "/dev/sdb"]); assert.match(t(), /tek disk.*disk bozulunca veri gider/i);
  setf(h, { twin: "/dev/sdb" }); assert.match(t(), /\/dev\/sda Ma.*Sa.*\/dev\/sdb Mb.*Sb.*öbüründe durur.*İki disk de biçimlenir/); await yes(); assert.deepEqual([vars(h), tasks(h)], [[["setting", `disk=/dev/sda kimlik=${"a".repeat(16)} tur=zfs ad=disk1 disk2=/dev/sdb kimlik2=${"b".repeat(16)}`]], [["web1", PKG, "host_disk_init", true]]]); assert.deepEqual(h.errors, []); h.close();
  ({ h, t, yes } = await at()); setf(h, { kind: "zfs" }); setf(h, { twin: "/dev/sdb" }); setf(h, { kind: "ext4" }); assert.doesNotMatch(t(), /sdb/); await yes(); assert.deepEqual(vars(h), [["setting", `disk=/dev/sda kimlik=${"a".repeat(16)} tur=ext4 ad=disk1`]], "tür değişince ikinci disk düşer"); h.close();
  ({ h, t } = await at({ lang: "en" })); setf(h, { kind: "zfs" }); for (const twin of ["", "/dev/sdb"]) { setf(h, { twin }); h.win.KeyLabI18n.translateTree(); assert.doesNotMatch(t(), /[çğışÇĞİŞ]|Yok|Depo/); } h.close();
});

test("depoyu diskiyle silme: yalnız diskini tek başına kullanan depoda; yedek sayısı gönderilir, sunucu adı sorulur", async () => {
  const S = (name, x) => ({ name, type: "dir", active: true, iso: false, free: 5, total: 9, off: false, where: "", used: [], content: ["backup"], disks: ["/dev/sdb"], ...x }), B = (vol, x) => ({ vol, kind: "vm", id: "101", time: 1, size: 1, protected: false, notes: "", ...x });
  const storages = [S("disk1"), S("disk10"), S("korumali"), S("ortak", { disks: [] }), S("dolu", { used: ["101"] }), S("kapali", { active: false })], hostDisks = [{ path: "/dev/sdb", id: "0123456789abcdef", model: "M<b>", serial: "", kind: "hdd", size: 931, health: "", used: "ext4", where: [], guests: [], busy: true }];
  const backups = [B("disk1:backup/a"), B("disk1:backup/b"), B("disk10:backup/c"), B("korumali:backup/d", { protected: true })];
  const at = async (name, opt) => { const h = await open({ pve: W({ storages, hostDisks, backups }) }, { vault: true, ...opt }), row = () => h.$(`[data-store="${name}"]`); await h.click(row().querySelector('[data-pve="storage_destroy"]')); return { h, row }; };
  let { h, row } = await at("disk1"); assert.deepEqual(h.$$("[data-store]").filter(r => r.querySelector('[data-pve="storage_destroy"], [data-pve="yes"]')).map(r => r.dataset.store), ["disk1", "disk10", "korumali"]);
  assert.match(txt(row()), /\/dev\/sdb M<b> 931 GB.*Silinecek yedek: 2.*Geri alınamaz/); assert.equal(h.win.document.activeElement.dataset.pve, "no"); await h.click(row().querySelector('[data-pve="yes"]')); await h.settle();
  assert.deepEqual([vars(h), tasks(h), termOpen(h)], [[["setting", "ad=disk1 yedek=2"]], [["web1", PKG, "storage_destroy", false]], true]); assert.match(txt(row()), /diskiyle siliniyor…/); assert.deepEqual(h.errors, []); h.close();
  ({ h, row } = await at("korumali")); assert.match(txt(row()), /korumalı yedek var/); assert.equal(row().querySelector('[data-pve="yes"]').disabled, true); h.close();
  for (const name of ["disk1", "korumali"]) { ({ h, row } = await at(name, { lang: "en" })); h.win.KeyLabI18n.translateTree(); assert.doesNotMatch(txt(row()), /[çğışÇĞİŞ]|Depo|yedek/); h.close(); }
});

test("depo ekleme: SMB ve klasör; parola yalnız terminalde sorulur", async () => {
  const add = async (kind, f) => { const h = await open({}, { vault: true }); await h.click('[data-pve="storage_add"]'); setf(h, { kind }); setf(h, { name: "yeni", ...f }); await h.click('.pve-over [data-pve="yes"]'); await h.settle(); return h; };
  const last = h => [vars(h).filter(v => v[1]).at(-1), tasks(h).at(-1), termOpen(h)], smb = { host: "nas.ev", share: "yedek$" };
  let h = await add("smb", { ...smb, user: "ayse" }); assert.deepEqual(last(h), [["setting", "tur=smb ad=yeni sunucu=nas.ev paylasim=yedek$ kullanici=ayse icerik=backup"], ["web1", PKG, "storage_add_smb", true], true], "terminal açılır"); h.close();
  h = await add("smb", smb); assert.deepEqual(last(h), [["setting", "tur=smb ad=yeni sunucu=nas.ev paylasim=yedek$ icerik=backup"], ["web1", PKG, "storage_add", true], false]); h.close();
  h = await add("klasor", { path: "/mnt/disk1" }); assert.deepEqual(last(h)[0], ["setting", "tur=klasor ad=yeni yol=/mnt/disk1 icerik=backup"]); h.close();
  for (const [kind, f, why] of [["smb", { ...smb, share: "a b" }, /Paylaşım adı/], ["smb", { ...smb, user: "-x" }, /Kullanıcı adı/], ["klasor", { path: "disk" }, /Klasör \/mnt/]]) { h = await add(kind, f); assert.match(txt(h.$("[data-pvemsg]")), why); assert.equal(tasks(h).length, 0); h.close(); }
});

test("depo düzenleme ve kaldırma: kullanılan depo kaldırılamaz; yalnız değişen gönderilir", async () => {
  const S = (name, type, content, x) => ({ name, type, active: true, iso: false, free: 5, total: 9, off: false, where: "", used: [], content, ...x });
  const storages = [S("local", "dir", ["iso"]), S("lvm", "lvmthin", ["images"], { used: ["101", "103"] }), S("nas", "nfs", ["backup", "snippets"], { where: "192.0.2.9:/<b>" }), S("plan", "nfs", ["backup"]), S("kapali", "pbs", ["backup"], { active: false, off: true })];
  const one = async (name, act, f) => { const h = await open({ pve: W({ storages, schedules: [{ ...PLANS[0], store: "plan" }] }) }), row = () => h.$(`[data-store="${name}"]`); if (act) { await h.click(row().querySelector(`[data-pve="${act}"]`)); if (f) setf(h, f); } return { h, row, yes: async () => { await h.click(row().querySelector('[data-pve="yes"]')); await h.settle(); } }; };
  let o = await one("local"); const drop = n => o.h.$(`[data-store="${n}"] [data-pve="storage_remove"]`);
  assert.deepEqual(["local", "lvm", "nas", "plan", "kapali"].map(n => !!drop(n)), [false, false, true, false, true]); assert.match(txt(o.h.$('[data-store="lvm"]')), /VM diskleri.*kullanıyor: 101, 103/); assert.match(txt(o.h.$('[data-store="plan"]')), /Zamanlanmış yedek/); assert.match(txt(o.h.$('[data-store="nas"]')), /192\.0\.2\.9:\/<b> · Yedekler, snippets/); assert.match(txt(o.h.$('[data-store="kapali"]')), /^kapali kapalı/); o.h.close();
  o = await one("nas", "storage_remove"); assert.match(txt(o.row()), /dosyalar ve yedekler durur/); await o.yes(); assert.deepEqual([vars(o.h), tasks(o.h)], [[["setting", "ad=nas"]], [["web1", PKG, "storage_remove", true]]]); assert.match(txt(o.row()), /kaldırılıyor…/); o.h.close();
  o = await one("nas", "storage_set", {}); await o.yes(); assert.match(txt(o.h.$("[data-pvemsg]")), /Değişen bir şey yok/); setf(o.h, { backup: false }); await o.yes(); assert.match(txt(o.h.$("[data-pvemsg]")), /depoyu kapatın/); setf(o.h, { backup: true, iso: true }); await o.yes(); assert.deepEqual(vars(o.h), [["setting", "ad=nas icerik=backup,iso"]]); o.h.close();
  o = await one("lvm", "storage_set"); assert.deepEqual([...o.row().querySelectorAll("[data-pvef]")].map(i => i.dataset.pvef), ["images", "rootdir", "on"]); o.h.close();
  o = await one("kapali", "storage_set", { on: true }); await o.yes(); assert.deepEqual(vars(o.h), [["setting", "ad=kapali acik=1"]]); assert.deepEqual(o.h.errors, []); o.h.close();
  const e = await open({ pve: W({ storages, schedules: [] }) }, { lang: "en" }), tr = el => { e.win.KeyLabI18n.translateTree(); return txt(el()); };
  for (const kind of ["nfs", "smb", "klasor"]) { await e.click('[data-pve="storage_add"]'); setf(e, { kind }); assert.doesNotMatch(tr(() => e.$(".pve-over .vm-ask")), /[çğışÇĞİŞ]|Yedek|Depo/); await e.click('.pve-over [data-pve="no"]'); }
  for (const act of ["storage_set", "storage_remove"]) { await e.click(`[data-store="nas"] [data-pve="${act}"]`); assert.doesNotMatch(tr(() => e.$(".pve-over .vm-ask")), /[çğışÇĞİŞ]|Depo|Kaydet/); await e.click('.pve-over [data-pve="no"]'); } e.close();
});

const PLANS = [{ id: "keylab-1", on: true, when: "mon,wed 03:00", store: "nas", guests: ["101"], all: false, keep: 7, next: T + 60 }, { id: "backup-9", on: false, when: "*-*-1 <b>", store: "nas", guests: [], all: true, keep: 0, next: 0 }], BST = [{ name: "nas", free: 50, total: 90 }];
test("zamanlanmış yedek: liste, ekleme, silme; Proxmox'ta açılana dokunulmaz", async () => {
  const h = await open({ pve: W({ schedules: PLANS, backupStores: BST }) }), rows = h.$$("[data-plan]").map(txt); assert.match(rows[0], /^Pzt Çar 03:00 nas 101 saklanan: 7 sıradaki: .* Duraklat ?Sil$/); assert.match(rows[1], /^\*-\*-1 <b> nas Hepsi kapalı Proxmox'ta açılmış/);
  const yes = async () => { await h.click('[data-fold="plans"] [data-pve="yes"]'); await h.settle(); }; await h.click('[data-pve="backup_schedule"]');
  setf(h, { days: "sec" }); await yes(); assert.match(txt(h.$("[data-pvemsg]")), /bir gün/); setf(h, { tue: true, sun: true, who: "sec" }); assert.ok(h.$('[data-pvef="tue"]').checked); await yes(); assert.match(txt(h.$("[data-pvemsg]")), /bir VM/);
  setf(h, { g103: true, g107: true, keep: "0" }); await yes(); assert.match(txt(h.$("[data-pvemsg]")), /1-999/); setf(h, { keep: "3", time: "23:30" }); await yes();
  assert.deepEqual(vars(h), [["schedule", "gun=tue,sun saat=23:30 sakla=3 konuk=103,107"], ["store", "nas"]]); assert.deepEqual(tasks(h), [["web1", PKG, "backup_schedule", true]]); await exit(h, "backup_schedule"); const v = vars(h).length;
  await h.click('[data-pve="backup_schedule"]'); await yes(); assert.deepEqual(vars(h).slice(v, v + 1), [["schedule", "gun=her saat=03:00 sakla=7 konuk=hepsi"]]); await exit(h, "backup_schedule"); const n = vars(h).length;
  await h.click('[data-pve="backup_schedule_delete"]'); assert.match(txt(h.$('[data-plan="keylab-1"]')), /Alınmış yedekler durur/); await yes(); assert.deepEqual(vars(h).slice(n), [["schedule", "keylab-1"]]); assert.deepEqual(h.errors, []); h.close();
});

test("grafik ve görev günlüğü: boşlukta çizgi kesilir, metin kaçışlanır, İngilizcede Türkçe kalmaz", async () => {
  const x = { guests: [CTN, VMI, MINE("120", "acik", "ready")], backups: [{ vol: "nas:backup/a", kind: "ct", guest: "110", time: T, size: 9, note: "", protected: true }, { vol: "nas:backup/b", kind: "ct", guest: "110", time: T, size: 9, note: "", protected: false }], series: { cpu: [-1, -1], memory: [-1, 5] }, schedules: PLANS, backupStores: BST, tasks: [{ type: "vzdump", id: "1", user: "x", start: T, end: T, status: "hata", log: ["bir <i>", "iki"] }] };
  const h = await open({ pve: W(x) }), c = card(h, "111"); assert.equal(c.querySelectorAll("polyline.cpu").length, 2); assert.equal(c.querySelectorAll("polyline.mem").length, 1); assert.equal(card(h, "110").querySelector(".pve-chart"), null); host(h);
  assert.equal(h.$$(".pve-over .pve-chart polyline").length, 1); assert.equal(h.$(".pve-log").textContent, "bir <i>\niki"); assert.doesNotMatch(h.$(".pve-chart svg").innerHTML, /NaN|undefined/); assert.deepEqual(h.errors, []); h.close();
  const e = await open({ pve: W(x) }, { lang: "en" }), left = new Set();
  const look = () => { e.win.KeyLabI18n.translateTree(); const w = e.win.document.createTreeWalker(e.$("#srv-pve"), 4); while (w.nextNode()) { const t = w.currentNode.data.trim(); if (/[çğıöşüÇĞİÖŞÜ]|\b(yok|depo|kapal|sunucu|saat|bellek|silinsin|hepsi|adres|disk ekle|gibi)\b/i.test(t) && !w.currentNode.parentElement.closest("code, pre")) left.add(t); } };
  const every = h2 => { for (const r of h2.$$(".pve-row").map(b => b.dataset.pick)) { choose(h2, r); look(); if (r) { menu(h2, r); e.win.KeyLabI18n.translateTree(); menuItems(h2).forEach(i => { if (/[çğıöşüÇĞİÖŞÜ]|önce/i.test(txt(i))) left.add(txt(i)); }); } } };
  every(e); for (const [id, a] of [["110", "settings"], ["110", "disk_add"], ["110", "clone"], ["111", "settings"], ["111", "disk_add"], ["120", "disk_add"]]) { await press(e, id, a); look(); await press(e, id, "yes"); look(); if (tasks(e).length) break; await press(e, id, "no"); }
  const f = await open({ pve: W({ ...x, guests: [MINE("112", "m", "ready", { running: false })] }) }, { lang: "en" }); await press(f, "112", "clone"); f.win.KeyLabI18n.translateTree(); assert.match(txt(f.$(".vm-ask")), /new machine ID/); f.close();
  const g = await open({ pve: W(x) }, { lang: "en" }); await g.click('[data-pve="backup_schedule"]'); setf(g, { days: "sec", who: "sec" }); g.win.KeyLabI18n.translateTree(); assert.doesNotMatch(txt(g.$(".vm-ask")), /[çğışÇĞİŞ]/); assert.match(txt(g.$(".vm-ask")), /Mon.*Sun.*Proxmox server's time/); g.close();
  assert.deepEqual([...left], []); e.close();
});

test("ISO silme: önce sorulur, yalnız seçilen ISO gider, iş sürerken düğme yok", async () => {
  const two = ISO.replace("26.04", "24.04.4"), h = await open({ pve: W({ isos: [ISO, two] }) }), del = i => h.click(`[data-iso="${i}"] [data-pve="iso_delete"]`); assert.equal(h.$$('[data-pve="iso_delete"]').length, 2);
  await del(two); assert.match(txt(h.$(`[data-iso="${two}"]`)), /ISO silinsin mi\?.*Bir VM kullanıyorsa silinmez/); assert.equal(h.$$(".vm-ask").length, 1); assert.equal(tasks(h).length, 0);
  await h.click('[data-iso] [data-pve="no"]'); assert.equal(h.$(".vm-ask"), null); assert.equal(vars(h).length, 0);
  await del(two); await h.click('[data-iso] [data-pve="yes"]'); await h.settle(); assert.deepEqual(vars(h), [["iso", two]]); assert.deepEqual(tasks(h), [["web1", PKG, "iso_delete", true]]); assert.match(txt(h.$('[data-fold="isos"] summary')), /siliniyor…/); assert.equal(h.$('[data-pve="iso_delete"]'), null);
  await exit(h, "iso_delete"); assert.deepEqual(vars(h).slice(1), [["iso", null]]); assert.equal(h.$$('[data-pve="iso_delete"]').length, 2); assert.equal(h.$(".vm-ask"), null); assert.deepEqual(h.errors, []); h.close();
});

test("ISO indirme: sürüm ve depo yazılır, yer yetmezse başlamaz, bitince değişkenler silinir", async () => {
  const h = await open({ pve: W({ isos: [] }) }); assert.ok(h.$('[data-fold="isos"]').open, "ISO yoksa bölüm açık gelir"); assert.match(txt(h.$("#vm-stop")), /ISO indir/);
  const ask = () => h.click('[data-pve="iso_download"]'), pick = (k, v) => { const e = h.$(`[data-pve${k}]`); e.value = v; e.dispatchEvent(new h.win.Event("input", { bubbles: true })); };
  await ask(); await h.click('.pve-over [data-pve="no"]'); assert.equal(h.$(".vm-ask"), null); assert.equal(tasks(h).length, 0);
  await ask(); assert.equal(h.$("[data-pvestore]").value, "local"); pick("store", "nas"); await h.click('.pve-over [data-pve="yes"]'); assert.match(txt(h.$("[data-pvemsg]")), /en az 4 GB/); assert.equal(tasks(h).length, 0);
  pick("store", "local"); pick("ver", "24.04"); await h.click('.pve-over [data-pve="yes"]'); await h.settle();
  assert.deepEqual(vars(h), [["iso", "24.04"], ["store", "local"]]); assert.deepEqual(tasks(h), [["web1", PKG, "iso_download", true]]); assert.match(txt(h.$('[data-fold="isos"] summary')), /indiriliyor…/); assert.equal(h.$('[data-pve="iso_download"]'), null);
  await exit(h, "iso_download"); assert.deepEqual(vars(h).slice(2), [["iso", null], ["store", null]]); assert.ok(h.$('[data-pve="iso_download"]')); assert.deepEqual(h.errors, []); h.close();
});

test("yeni container: sade pencere, istek ve anahtar yazılır, VM penceresiyle karışmaz", async () => {
  const h = await open(); await h.click('[data-pve="newct"]');
  assert.equal(txt(h.$("#vm-title")), "Yeni container"); assert.equal(h.$('[data-vmf="iso"]'), null); assert.equal(h.$("[data-vmparts]"), null);
  assert.deepEqual(h.$$('[data-vmf="template"] option').map(o => [txt(o), o.selected]), [["debian-13 · indirilecek", false], ["ubuntu-26.04", true]]);
  for (const [v, why] of [[{ name: "Kötü" }, /Ad küçük harfle/], [{ name: "dns" }, /zaten var/], [{ name: "dns2", memory: 32 }, /en az 64/], [{ memory: 32768 }, /o kadar bellek yok/], [{ memory: 512, cores: 9 }, /çekirdeği yok/]]) { fill(h, v); await save(h); assert.match(msg(h), why); assert.equal(tasks(h).length, 0); }
  fill(h, { cores: 1, template: DEB, disk: 900 }); assert.match(txt(h.$("[data-vmwarn]")), /^Disk, depodaki boş yerden büyük\. Açılabilir/); fill(h, { disk: 4 }); assert.equal(txt(h.$("[data-vmwarn]")), "", "VM'in 5 GB uyarısı container'da çıkmaz"); await save(h);
  assert.deepEqual(vars(h), [["ct_spec", null], ["vm_key", PUB], ["ct_spec", `no=108 ad=dns2 kullanici=yonetici cekirdek=1 bellek=512 disk=4 depo=local-lvm sablon=${DEB} ag=vmbr0`]]);
  assert.deepEqual(tasks(h), [["web1", PKG, "ct_create", true]]); assert.equal(shown(h), false); assert.match(txt(h.$("[data-fresh]")), /^CTdns2açılıyor….*parolasını terminalde/);
  await exit(h, "ct_create", 1); assert.deepEqual(vars(h).slice(3), [["ct_spec", null], ["vm_key", null]]);
  await h.click('[data-pve="newct"]'); assert.equal(h.$('[data-vmf="name"]').value, "dns2", "hata olunca yazılanlar kalır"); await h.click("#vm-x"); await closeTerms(h);
  await openNew(h); assert.equal(txt(h.$("#vm-title")), "Yeni VM"); assert.equal(h.$('[data-vmf="name"]').value, ""); assert.ok(h.$('[data-vmf="iso"]')); assert.deepEqual(h.errors, []); h.close();
});

test("yeni container: sabit IP; geçit köprüden gelir, yanlış adres yazılmaz", async () => {
  const h = await open(); await h.click('[data-pve="newct"]'); const box = h.$("[data-vmfixed]"); assert.ok(box.hidden); fill(h, { name: "dns2", addr: "fixed" }); assert.equal(box.hidden, false); assert.equal(h.$('[data-vmf="gw"]').value, "192.0.2.1");
  for (const [v, why] of [[{ ip: "" }, /gibi yazılmalı/], [{ ip: "192.0.2.300" }, /gibi yazılmalı/], [{ ip: "192.0.2.9/31" }, /gibi yazılmalı/], [{ ip: "192.0.2.9 x=1" }, /gibi yazılmalı/], [{ ip: "192.0.2.255" }, /ayrılmış/], [{ ip: "192.0.2.1" }, /geçidi/], [{ ip: "198.51.100.9" }, /geçidi/], [{ ip: "192.0.2.50", gw: "x" }, /geçidi/]]) { fill(h, v); await save(h); assert.match(msg(h), why, JSON.stringify(v)); assert.equal(tasks(h).length, 0); }
  fill(h, { gw: "192.0.2.1", bridge: "vmbr1" }); assert.equal(h.$('[data-vmf="gw"]').value, "10.9.0.1", "geçidi olmayan köprüde Proxmox'un adresi"); fill(h, { gw: "10.9.0.7", bridge: "vmbr0" }); assert.equal(h.$('[data-vmf="gw"]').value, "10.9.0.7", "elle yazılan kalır");
  fill(h, { bridge: "vmbr1", ip: " 10.9.3.4 " }); await save(h); assert.match(vars(h).at(-1)[1], / ag=vmbr1 ip=10\.9\.3\.4\/16 gw=10\.9\.0\.7$/); assert.deepEqual(h.errors, []); h.close();
});

test("yeni container: engeller yalnız onu kapatır; yarım kalan container silinip yeniden açılır", async () => {
  const half = MINE("110", "yarim", "broken", { kind: "ct", running: false });
  const h = await open({ pve: W({ kvm: false, guests: [...LIST, half, { ...half, id: "111", name: "yarim2", target: "ct 111 yarim2", running: true }] }) }); assert.ok(h.$('[data-pve="new"]').disabled); assert.equal(h.$('[data-pve="newct"]').disabled, false, "container KVM istemez"); assert.equal(h.$("#ct-stop"), null);
  assert.match(txt(card(h, "110")), /yarım kaldı.*silin/); assert.deepEqual(acts(h, "110"), ["start", "delete"]); assert.deepEqual(acts(h, "111"), ["console", "reboot", "shutdown", "stop"]); h.close();
  for (const [x, why] of [[{ templates: null }, /şablonu bulunamadı/], [{ ctStores: [] }, /etkin depo yok/], [{ cluster: true }, /kümenin parçası/]]) { const g = await open({ pve: W(x) }); assert.ok(g.$('[data-pve="newct"]').disabled); assert.match(txt(g.$("#ct-stop")), why); g.close(); }
});

test("boyut: yalnız değişen değer yazılır, disk küçülmez, bekleyen değişiklik görünür", async () => {
  const h = await open({ pve: W({ guests: LIST.map(g => (g.id === "103" ? { ...g, pending: true } : g)) }) }, { vault: true }); assert.match(txt(card(h, "103")), /yeniden başlatınca geçerli olur/); assert.doesNotMatch(txt(card(h, "102")), /geçerli olur/);
  await press(h, "103", "resize"); const size = v => Object.entries(v).forEach(([k, x]) => set(h, `[data-pvesize="${k}"]`, String(x)));
  assert.deepEqual(h.$$("[data-pvesize]").map(i => i.value), ["2", "4096", "80"]); assert.match(txt(h.$(".vm-ask")), /bölüm kendiliğinden büyümez/);
  for (const [v, why] of [[{}, /Değişen bir değer yok/], [{ disk: 79 }, /yalnız büyütülebilir/], [{ disk: 80, cekirdek: 9 }, /çekirdeği yok/], [{ cekirdek: 2, bellek: 32 }, /en az 64/], [{ bellek: "1.5" }, /tam sayı/], [{ bellek: "" }, /tam sayı/]]) { size(v); await press(h, "103", "yes"); assert.match(txt(h.$("[data-pvemsg]")), why); assert.equal(tasks(h).length, 0); }
  size({ bellek: 8192, disk: 100 }); await press(h, "103", "yes"); assert.deepEqual(vars(h), [["guest", "vm 103 dosya"], ["size", "bellek=8192 disk=100"]]); assert.deepEqual(tasks(h), [["web1", PKG, "resize", true]]); assert.match(txt(card(h, "103")), /boyut değişiyor…/);
  await exit(h, "resize"); assert.deepEqual(vars(h).slice(2), [["guest", null], ["size", null]]); await closeTerms(h); await press(h, "102", "resize"); assert.match(txt(h.$(".vm-ask")), /hemen geçerli olur/); assert.deepEqual(h.errors, []); h.close();
});

test("yedek: alma, ayrı geri yükleme, üstüne yazma, silme; silinmiş konuğun yedeği ayrı listede", async () => {
  const V = (kind, id) => `nas:backup/vzdump-${kind}-${id}-2026_12_31-01_02_03.${kind === "lxc" ? "tar" : "vma"}.zst`, B = (kind, guest, x) => ({ vol: V(kind, guest), kind: kind === "lxc" ? "ct" : "vm", guest, time: T - 3600, size: 3072, note: "", protected: false, ...x });
  const pve = W({ ctStores: [{ name: "zfs", free: 9, total: 10 }], backupStores: [{ name: "local", free: 5, total: 9 }, { name: "nas", free: 50, total: 90 }], backups: [B("qemu", "103", { note: "dosya" }), B("lxc", "102", { note: "<b>", protected: true }), B("lxc", "777", { note: "eskict", size: 12 }), B("lxc", "103")] });
  const h = await open({ pve }, { vault: true }), box = id => card(h, id).querySelector(".vm-backs"), names = el => [...el.querySelectorAll("[data-pve]")].map(b => b.dataset.pve);
  assert.match(txt(box("103")), /^1 sa 3 GB · nas.*önce kapatın/); assert.doesNotMatch(txt(box("103")), /dosya/); assert.deepEqual(names(box("103")), ["backup_restore", "backup_protect", "backup_delete", "backup"], "açıkken üstüne yazılmaz");
  assert.match(txt(box("102")), /<b>.*korumalı/); assert.deepEqual(names(box("102")), ["backup_restore", "backup_overwrite", "backup_protect", "backup"], "korumalı silinmez"); for (const id of ["101", "105", "106"]) assert.equal(box(id), null);
  const old = () => { host(h); return h.$(".vm-orphans"); }; assert.match(txt(old()), /yedekleri 2.*CT 777 1 sa 12 MB · nas eskict.*CT 103/, "aynı numaralı VM'in yedeği sayılmaz");
  const go = async (root, act, want, task, shown2) => { const v = vars(h).length, t = tasks(h).length; await h.click(root().querySelector(`[data-pve="${act}"]`)); await h.settle(); if (shown2) shown2(); assert.equal(tasks(h).length, t); await h.click('.vm-ask [data-pve="yes"]'); await h.settle();
    assert.deepEqual(vars(h).slice(v), want); assert.deepEqual(tasks(h).slice(t), [["web1", PKG, act, task]]); assert.equal(termOpen(h), !task); assert.deepEqual(h.$$(".vm-snaps [data-pve]").length, 0, "iş sürerken düğme yok"); };
  const done = async act => { await exit(h, act); await closeTerms(h); };
  await go(() => box("103"), "backup", [["guest", "vm 103 dosya"], ["store", "local"]], true, () => { assert.equal(h.$("[data-pvestore]").value, "nas", "boş yeri çok olan önce"); const el = h.$("[data-pvestore]"); el.value = "local"; el.dispatchEvent(new h.win.Event("input", { bubbles: true })); }); assert.match(txt(card(h, "103")), /yedek alınıyor…/);
  await done("backup"); assert.deepEqual(vars(h).slice(-2), [["guest", null], ["store", null]]); box("103"); assert.equal(tabOf(h), "back");
  await go(() => box("103"), "backup_restore", [["backup", V("qemu", "103")], ["store", "local-lvm"]], true); await done("backup_restore");
  await go(() => box("102"), "backup_overwrite", [["guest", "ct 102 dns"], ["backup", V("lxc", "102")]], false); await done("backup_overwrite");
  await go(() => box("103"), "backup_delete", [["backup", V("qemu", "103")]], false); await done("backup_delete");
  await h.click(old().querySelector('[data-pve="backup_delete"]')); await h.settle(); await h.click('.vm-orphans [data-pve="no"]'); await h.settle(); assert.equal(h.$(".vm-ask"), null);
  await go(old, "backup_restore", [["backup", V("lxc", "777")], ["store", "zfs"]], true); assert.match(txt(old()), /geri yükleniyor…/); await done("backup_restore"); assert.ok(old().open); assert.deepEqual(h.errors, []); h.close();
  const g = await open({ pve: W({ backups: [B("lxc", "777")], ctStores: [] }) }); assert.match(txt(card(g, "103").querySelector(".vm-backs")), /Yedek tutabilen depo yok/); host(g); await g.click('.vm-orphans [data-pve="backup_restore"]'); await g.settle(); assert.match(txt(g.$(".vm-ask")), /Uygun depo yok/); assert.ok(g.$('.vm-ask [data-pve="yes"]').disabled); g.close();
});

test("sunucuyu güncelleme: kaldırılacaklar ve az yer yazılır, onay terminalde; sürerken ve sonra durum görünür", async () => {
  const up = { updates: [{ name: "pve-manager", from: "1", to: "2" }], updateRemoves: ["eski-a", "b"], node: { cpu: 1, memory: 4096, memoryUsed: 1, disk: 90, diskUsed: 88, uptime: 9, version: "9" } };
  const h = await open({ pve: W(up) }), o = () => h.$(".pve-over"); await h.click('[data-pve="host_update"]'); assert.match(txt(o().querySelector(".vm-ask")), /güncellensin mi\?.*yeniden başlatılmaz.*kaldırılacak: eski-a, b.*az yer var: 2 GB/); assert.equal(tasks(h).length, 0);
  await h.click('.vm-ask [data-pve="no"]'); assert.equal(h.$(".vm-ask"), null); await h.click('[data-pve="host_update"]'); await h.click('.vm-ask [data-pve="yes"]'); await h.settle();
  assert.deepEqual(vars(h), [["setting", "kaldir=eski-a,b"]]); assert.deepEqual(tasks(h), [["web1", PKG, "host_update", false]], "sunucu adı terminalde sorulur"); assert.match(txt(h.$('[data-fold="updates"] summary')), /güncelleniyor…/); assert.equal(h.$('[data-pve="host_update"]'), null);
  await exit(h, "host_update"); assert.deepEqual(vars(h).slice(1), [["setting", null]]); assert.deepEqual(h.errors, []); h.close();
  const n = await open({ pve: W({ updates: [], updateRemoves: null }) }); await n.click('[data-pve="host_update"]'); assert.doesNotMatch(txt(n.$(".vm-ask")), /kaldırılacak|az yer/); await n.click('.vm-ask [data-pve="yes"]'); await n.settle(); assert.deepEqual(vars(n), [["setting", "kaldir=yok"]]); n.close();
  const s = await open({ pve: W({ ...up, newKernel: "7.1-pve", update: { running: true, ok: false, end: 0, kept: [], log: [] } }) }); assert.match(txt(s.$(".pve-over")), /güncelleme sürüyor/); assert.equal(s.$('[data-pve="host_update"], [data-pve="host_reboot"]'), null);
  hostMenu(s); for (const a of ["host_update", "host_reboot"]) assert.ok(menuItems(s).find(b => b.dataset.act === a).getAttribute("aria-disabled")); s.close();
  const f = await open({ pve: W({ ...up, update: { running: false, ok: false, end: 5, kept: [], log: ["E: <b>"] } }) }); assert.match(txt(f.$(".pve-over")), /tamamlanamadı/); assert.equal(f.$(".pve-log").textContent, "E: <b>"); assert.ok(f.$('[data-pve="host_update"]')); f.close();
  const k = await open({ pve: W({ ...up, update: { running: false, ok: true, end: 5, kept: ["/etc/<i>"], log: [] } }) }); assert.match(txt(k.$(".pve-over")), /korunan ayar dosyalarınız: \/etc\/<i>/); k.close();
});

test("sunucuyu yeniden başlatma: kapanacaklar ve kendiliğinden açılacaklar yazılır, onay terminalde; yarıda kalanlar açılır", async () => {
  const h = await open({ pve: W({ newKernel: "7.1-<b>", guests: [G("101", "acik"), G("102", "kapali", { running: false }), G("103", "oto", { running: false, onboot: true })] }) });
  assert.match(txt(h.$(".pve-over")), /Yeni çekirdek.*7\.1-<b>/); await h.click('[data-pve="host_reboot"]'); const q = txt(h.$(".vm-ask")); assert.match(q, /yeniden açılacak: acik 101\s*Şimdi kapalı, sunucuyla birlikte açılacak: oto 103.*uzaktan kurtaramaz/); assert.doesNotMatch(q, /kapali/); assert.equal(h.win.document.activeElement.dataset.pve, "no"); assert.equal(tasks(h).length, 0);
  await h.click('.vm-ask [data-pve="yes"]'); await h.settle(); assert.deepEqual([vars(h), tasks(h)], [[], [["web1", PKG, "host_reboot", false]]]); assert.match(txt(h.$(".pve-over")), /sunucu yeniden başlatılıyor…/); assert.equal(h.$('[data-pve="host_reboot"]'), null); assert.deepEqual(h.errors, []); h.close();
  const b = await open({ pve: W({ reopen: [{ kind: "vm", id: "102", name: "x<b>" }] }) }); assert.match(txt(b.$(".pve-over")), /açıktı, şimdi kapalı: x<b> 102/); await b.click('[data-pve="host_resume"]'); await b.settle(); assert.deepEqual(tasks(b), [["web1", PKG, "host_resume", true]]); b.close();
  const i = await open({ pve: W({ guests: [MINE("105", "yeni", "installing")] }) }); hostMenu(i); await i.click(menuItems(i).find(x => x.dataset.act === "host_reboot")); assert.match(txt(i.$(".vm-ask")), /Kurulumu sürüyor, bitmesini bekleyin: yeni 105/); assert.ok(i.$('.vm-ask [data-pve="yes"]').disabled); i.close();
  const c = await open({ pve: W({ cluster: true, newKernel: "7.1" }) }); assert.equal(c.$('[data-pve="host_reboot"]'), null); hostMenu(c); assert.match(txt(menuItems(c).find(x => x.dataset.act === "host_reboot")), /Küme/); c.close();
  const e = await open({ pve: W({ newKernel: "7.1", updateRemoves: ["a"], updates: [], guests: [G("101", "a"), G("103", "o", { running: false, onboot: true }), MINE("105", "y", "installing")], reopen: [{ kind: "vm", id: "103", name: "o" }], node: { cpu: 1, memory: 1, memoryUsed: 1, disk: 9, diskUsed: 9, uptime: 9, version: "9" }, update: { running: false, ok: false, end: 1, kept: [], log: ["x"] } }) }, { lang: "en" });
  const clean = () => { e.win.KeyLabI18n.translateTree(); assert.doesNotMatch(txt(e.$(".pve-over")), /[çğışÇĞİŞ]|güncel|sunucu/i); }; clean(); for (const a of ["host_update", "host_reboot"]) { await e.click(`[data-pve="${a}"]`); clean(); await e.click('.vm-ask [data-pve="no"]'); } hostMenu(e); e.win.KeyLabI18n.translateTree(); assert.doesNotMatch(menuItems(e).map(txt).join(), /[çğışüÇĞİŞ]/); e.close();
});

test("menü: sağ tık, menü tuşu ve ⋯ aynı işlemleri açar; başka makinede seçilen işlem onun sorusunu açar", async () => {
  const h = await open(), row = id => h.$(`.pve-row[data-pick="${id}"]`), right = (el, x) => { const e = new h.win.MouseEvent("contextmenu", { bubbles: true, cancelable: true, ...x }); el.dispatchEvent(e); return e.defaultPrevented; };
  const key = k => h.win.document.activeElement.dispatchEvent(new h.win.KeyboardEvent("keydown", { key: k, bubbles: true, cancelable: true }));
  const want = acts(h, "103"); host(h); assert.ok(right(row("103"), { clientX: 20, clientY: 30 })); const pop = () => h.$(".pop-menu"); assert.equal(txt(pop().querySelector(".ctx-head")), "dosya (103)"); assert.deepEqual(menuItems(h).filter(b => !b.getAttribute("aria-disabled")).map(b => b.dataset.act), want);
  const off = menuItems(h).find(b => b.dataset.act === "clone"); assert.match(txt(off), /Kopyala\s*Önce kapatın/); await h.click(off); assert.ok(pop(), "soluk işlem menüyü kapatmaz"); assert.equal(h.$(".vm-ask"), null);
  assert.equal(h.win.document.activeElement.dataset.act, "console"); key("ArrowUp"); assert.equal(h.win.document.activeElement.dataset.act, "settings"); key("Home"); key("ArrowDown"); assert.equal(h.win.document.activeElement.dataset.act, "reboot"); key("Escape"); assert.equal(pop(), null); assert.equal(h.win.document.activeElement.dataset.pick, "103", "odak satıra döner");
  assert.equal(h.$(".pve-row[aria-current]").dataset.pick, "", "menü açmak seçimi değiştirmez"); right(row("103")); await h.click(menuItems(h).find(b => b.dataset.act === "shutdown")); assert.match(txt(h.$('[data-guest="103"] .vm-ask')), /Kapatılsın mı/); assert.equal(pop(), null); assert.equal(tasks(h).length, 0);
  right(row("102")); await h.click(menuItems(h).find(b => b.dataset.act === "resize")); assert.ok(h.$('[data-guest="102"] .vm-ask')); assert.equal(h.$('[data-guest="103"]'), null); assert.equal(tabOf(h), "hw"); await press(h, "102", "no");
  assert.ok(right(h.$("[data-pvehead]"))); assert.match(txt(pop()), /^dns/); pop().ownerDocument.body.dispatchEvent(new h.win.MouseEvent("pointerdown", { bubbles: true })); assert.equal(pop(), null, "dışarı basınca kapanır"); assert.equal(right(h.$(".pve-panel")), false, "metinde tarayıcının kendi menüsü kalır");
  right(row("")); assert.deepEqual(menuItems(h).map(b => b.dataset.act), ["iso_download", "backup_schedule", "storage_add", "new", "newct", "host_update", "host_reboot"]); await h.click(menuItems(h)[2]); assert.ok(h.$(".pve-over .vm-ask")); right(row("101")); assert.deepEqual(menuItems(h).map(b => b.dataset.act), ["console"]); assert.deepEqual(h.errors, []); h.close();
});

test("liste ve ayrıntı: seçim, sekme, arama yeniden okumada korunur; dar ekranda geri düğmesi", async () => {
  let guests = LIST; const h = await open(() => ({ pve: W({ guests }) })), cur = () => h.$(".pve-row[aria-current]").dataset.pick, lay = () => h.$(".pve-lay").classList.contains("in");
  assert.equal(cur(), ""); assert.ok(h.$(".pve-over")); assert.equal(h.$("[data-guest]"), null); assert.equal(lay(), false, "dar ekranda önce liste görünür"); assert.deepEqual(h.$$(".pve-side h3").map(txt), ["VM", "Container"]);
  await h.click('.vm-grid [data-pick="107"]'); assert.equal(cur(), "107"); assert.ok(lay()); assert.equal(h.$(".pve-over"), null); assert.equal(h.$$("[data-guest]").length, 1); assert.equal(tabOf(h), "sum");
  await h.click('[data-pvetab="hw"]'); assert.equal(tabOf(h), "hw"); assert.equal(h.win.document.activeElement.dataset.pvetab, "hw"); await h.click('.pve-row[data-pick="103"]'); assert.equal(tabOf(h), "hw", "sekme makine değişince kalır"); assert.equal(h.win.document.activeElement.dataset.pick, "103");
  const list = () => h.$$("[data-find]").filter(l => !l.hidden).map(l => l.querySelector("button").dataset.pick); set(h, "[data-pvefind]", "WEB"); assert.deepEqual(list(), ["107", "109"]); await exit(h, "status"); assert.deepEqual(list(), ["107", "109"]); assert.equal(h.$("[data-pvefind]").value, "WEB"); assert.equal(cur(), "103");
  set(h, "[data-pvefind]", "192.0.2.7"); assert.deepEqual(list(), ["107"]); set(h, "[data-pvefind]", "zzz"); assert.equal(h.$("[data-pvenone]").hidden, false); set(h, "[data-pvefind]", ""); assert.equal(list().length, LIST.length); assert.ok(h.$("[data-pvenone]").hidden);
  await h.click("[data-pveback]"); assert.equal(lay(), false); assert.equal(h.win.document.activeElement.dataset.pick, "103");
  await press(h, "103", "shutdown"); await h.click('.pve-row[data-pick="102"]'); await h.click('.pve-row[data-pick="103"]'); assert.equal(h.$(".vm-ask"), null, "soru başka makineye geçince kapanır");
  guests = LIST.filter(g => g.id !== "103"); await exit(h, "status"); assert.equal(cur(), "", "silinen makineden sunucu sayfasına dönülür"); assert.deepEqual(h.errors, []); h.close();
  const few = await open({ pve: W({ guests: LIST.slice(0, 2) }) }); assert.equal(few.$("[data-pvefind]"), null); few.close();
});

test("yedek koruma ve zamanlamayı duraklatma: tek tık, soru yok; duruma göre tersini yapar", async () => {
  const V = (k, id) => `nas:backup/vzdump-${k}-${id}-2026_12_31-01_02_03.zst`, B = (kind, guest, x) => ({ vol: V(kind, guest), kind, guest, time: T - 3600, size: 12, note: "", protected: false, ...x });
  const plan = (n, on) => ({ id: "keylab-" + n, on, when: "03:00", store: "nas", guests: [], all: true, keep: 7, next: on ? T + 60 : 0 });
  const h = await open({ pve: W({ backups: [B("vm", "103"), B("ct", "102", { protected: true }), B("ct", "777")], schedules: [plan(1, true), plan(2, false)] }) });
  const go = async (id, sel, label, act, want, shown) => { choose(h, id); const v = vars(h).length, t = tasks(h).length, b = h.$(sel); assert.equal(txt(b), label); await h.click(b); await h.settle(); assert.deepEqual(vars(h).slice(v), want); assert.deepEqual(tasks(h).slice(t), [["web1", PKG, act, true]]); assert.match(txt(h.$("#srv-pve")), shown); await exit(h, act); await closeTerms(h); };
  await go("103", '[data-guest="103"] [data-pve="backup_protect"]', "Koru", "backup_protect", [["backup", V("vm", "103")], ["setting", "koru=1"]], /koruma değişiyor…/);
  await go("102", '[data-guest="102"] [data-pve="backup_protect"]', "Korumayı kaldır", "backup_protect", [["backup", V("ct", "102")], ["setting", "koru=0"]], /koruma değişiyor…/);
  await go("", '.vm-orphans [data-pve="backup_protect"]', "Koru", "backup_protect", [["backup", V("ct", "777")], ["setting", "koru=1"]], /CT 777.*koruma değişiyor…/);
  await go("", '[data-plan="keylab-1"] [data-pve="backup_schedule_set"]', "Duraklat", "backup_schedule_set", [["schedule", "keylab-1"], ["setting", "acik=0"]], /duraklatılıyor…/);
  await go("", '[data-plan="keylab-2"] [data-pve="backup_schedule_set"]', "Sürdür", "backup_schedule_set", [["schedule", "keylab-2"], ["setting", "acik=1"]], /sürdürülüyor…/); assert.deepEqual(h.errors, []); h.close();
});

test("VM'e ek disk: klasör yalnız KeyLab'ın kurduğu açık VM'de sorulur ve boş bırakılabilir", async () => {
  const h = await open({ pve: W({ guests: [MINE("120", "acik", "ready"), MINE("121", "kapali", "ready", { running: false }), VMI] }) }), head = id => [["guest", `vm ${id} ${id === "120" ? "acik" : "kapali"}`], ["size", "disk=20"], ["store", "local-lvm"]];
  await press(h, "111", "disk_add"); assert.equal(h.$('[data-pvef="path"]'), null); assert.doesNotMatch(txt(h.$(".vm-ask")), /başlatın/); await press(h, "111", "no");
  await press(h, "121", "disk_add"); assert.equal(h.$('[data-pvef="path"]'), null); assert.match(txt(h.$(".vm-ask")), /önce VM'i başlatın/); await press(h, "121", "yes"); assert.deepEqual(vars(h), head("121")); await exit(h, "disk_add"); let v = vars(h).length;
  await press(h, "120", "disk_add"); assert.equal(h.$('[data-pvef="path"]').value, "/mnt/veri"); assert.match(txt(h.$(".vm-ask")), /biçimlendirilir/); setf(h, { path: "/etc" }); await press(h, "120", "yes"); assert.match(txt(h.$("[data-pvemsg]")), /\/mnt\/veri/); assert.equal(vars(h).length, v);
  setf(h, { path: "/mnt/veri" }); await press(h, "120", "yes"); assert.deepEqual(vars(h).slice(v), [...head("120"), ["setting", "yol=/mnt/veri"]]); await exit(h, "disk_add"); v = vars(h).length;
  await press(h, "120", "disk_add"); setf(h, { path: " " }); await press(h, "120", "yes"); assert.deepEqual(vars(h).slice(v), head("120")); assert.deepEqual(h.errors, []); h.close();
});

test("silme: VM'in adı birebir yazılmadan başlamaz; sunucu adı terminalde sorulur", async () => {
  const h = await open({}, { vault: true }); await press(h, "109", "delete");
  const yes = () => card(h, "109").querySelector('[data-pve="yes"]'); assert.ok(yes().disabled);
  for (const v of ["eski", "Eskiweb", "eskiweb "]) { set(h, "[data-pvename]", v); assert.ok(yes().disabled, v); } yes().dispatchEvent(new h.win.MouseEvent("click", { bubbles: true })); await h.settle(); assert.equal(tasks(h).length, 0);
  set(h, "[data-pvename]", "eskiweb"); await press(h, "109", "yes"); assert.deepEqual(vars(h), [["guest", "vm 109 eskiweb"]]); assert.deepEqual(tasks(h), [["web1", PKG, "delete", false]]); assert.ok(termOpen(h)); h.close();
});

test("bölüm önerisi her diskte sığar; küçük diskte tek bölüm önerilir, elle seçim korunur", async () => {
  const h = await open(); await openNew(h); assert.ok(shown(h));
  assert.deepEqual(parts(h), { root: 20, var: 35, log: 5, audit: 3, vartmp: 2, home: 5, swap: 2 }); assert.equal(txt(h.$("[data-vmfree]")), "5"); assert.equal(h.$("[data-vmparts]").hidden, false);
  for (const type of ["docker", "sunucu"]) for (const disk of [11, 12, 20, 29, 30, 45, 59, 60, 61, 79, 80, 120, 500, 2000]) {
    fill(h, { type, disk }); const p = parts(h), sum = Object.values(p).reduce((a, b) => a + b, 0);
    for (const k in p) assert.ok(p[k] >= 1 && Number.isInteger(p[k]), `${type} ${disk} ${k}=${p[k]}`); assert.ok(disk - 3 - sum >= 1, `${type} ${disk}`); assert.equal(Number(txt(h.$("[data-vmfree]"))), disk - 3 - sum);
    assert.equal(h.$('[data-vmf="layout"]').value, disk < 30 ? "tek" : "lvm"); assert.equal(h.$("[data-vmparts]").hidden, disk < 30);
  }
  fill(h, { type: "sunucu", disk: 80 }); assert.deepEqual(parts(h), { root: 30, var: 10, log: 5, audit: 3, vartmp: 2, home: 20, swap: 2 });
  set(h, '[data-vmp="home"]', "24"); assert.equal(txt(h.$("[data-vmfree]")), "1"); await h.click("[data-vmreset]"); assert.equal(parts(h).home, 20);
  fill(h, { layout: "tek" }); fill(h, { disk: 100 }); assert.equal(h.$('[data-vmf="layout"]').value, "tek"); h.close();
});

test("Kur: istek en son yazılır, pencere kapanır, kart görünür; hata olunca yazılanlar kalır", async () => {
  const h = await open(); await openNew(h); assert.equal(h.$('#vmmodal [type="password"]'), null);
  fill(h, { name: "web2", user: "ali", cores: 4, memory: 8, bridge: "vmbr1", key: FP("b") }); set(h, '[data-vmp="var"]', "36"); await save(h);
  const spec = `no=108 ad=web2 kullanici=ali tur=docker cekirdek=4 bellek=8 disk=80 depo=local-lvm iso=${ISO} ag=vmbr1 duzen=lvm root=20 var=36 log=5 audit=3 vartmp=2 home=5 swap=2`;
  assert.deepEqual(vars(h), [["vm_spec", null], ["vm_key", PUB + "B"], ["vm_spec", spec]]); assert.deepEqual(tasks(h), [["web1", PKG, "vm_create", true]]); assert.equal(shown(h), false); assert.ok(termOpen(h), "yeni VM'in parolası terminalde"); assert.match(txt(h.$("[data-fresh]")), /web2açılıyor/);
  await exit(h, "vm_create", 0, "db1"); assert.ok(h.$("[data-fresh]"), "başka sunucunun işi kartı kaldırmaz");
  await exit(h, "vm_create", 2); assert.equal(h.$("[data-fresh]"), null); assert.deepEqual(vars(h).slice(3), [["vm_spec", null], ["vm_key", null], ["vm_spec", null], ["vm_key", null]]);
  await openNew(h); assert.equal(h.$('[data-vmf="name"]').value, "web2"); await h.click("#vm-x"); await exit(h, "vm_create"); await openNew(h); assert.equal(h.$('[data-vmf="name"]').value, ""); h.close();
});

test("kapasite sınırı yok: 4 GB disk ve dolu depo yalnız uyarır; tek bölümde bölüm alanları gönderilmez", async () => {
  const h = await open(); await openNew(h); const w = () => txt(h.$("[data-vmwarn]")); assert.equal(w(), "");
  fill(h, { name: "mini", disk: 4, memory: 1, store: "kucuk" }); assert.match(w(), /5 GB disk.*1,5 GB bellek/); fill(h, { disk: 9 }); assert.match(w(), /boş yerden büyük/); fill(h, { disk: 4 }); await save(h);
  assert.equal(msg(h), ""); assert.equal(vars(h)[2][1], `no=108 ad=mini kullanici=yonetici tur=docker cekirdek=2 bellek=1 disk=4 depo=kucuk iso=${ISO} ag=vmbr0 duzen=tek`); h.close();
  const g = await open({ pve: W({ memory: 1, stores: [{ name: "a", free: 3, total: 9 }] }) }); assert.equal(g.$("#vm-stop"), null); await openNew(g); assert.deepEqual(["disk", "memory", "layout"].map(k => g.$(`[data-vmf="${k}"]`).value), ["4", "1", "tek"]); g.close();
});

test("geçersiz form hiçbir yere yazılmaz", async () => {
  const h = await open(); await openNew(h);
  const ok = { name: "web2", user: "ali", cores: 2, memory: 4, disk: 80, store: "local-lvm" };
  for (const [v, re] of [[{ name: "" }, /^Ad küçük/], [{ name: "Web" }, /^Ad küçük/], [{ name: "a b" }, /^Ad küçük/], [{ name: "a-" }, /^Ad küçük/], [{ name: "dns" }, /zaten var/], [{ user: "root" }, /Kullanıcı adı/], [{ user: "a;b" }, /Kullanıcı adı/], [{ cores: 9 }, /çekirdeği yok/], [{ cores: "1.5" }, /tam sayı/], [{ cores: "" }, /tam sayı/], [{ memory: 0 }, /tam sayı/], [{ disk: -4 }, /tam sayı/], [{ memory: 32 }, /bellek yok/]]) { fill(h, { ...ok, ...v }); await save(h); assert.match(msg(h), re, JSON.stringify(v)); }
  fill(h, ok); set(h, '[data-vmp="var"]', "40"); await save(h); assert.match(msg(h), /sığmıyor/); set(h, '[data-vmp="var"]', "0"); await save(h); assert.match(msg(h), /tam sayı/);
  assert.deepEqual([vars(h).length, tasks(h).length], [0, 0]); fill(h, { layout: "tek" }); await save(h); assert.equal(tasks(h).length, 1, "tek bölümde gizli bölüm değerleri denetlenmez"); h.close();
  const f = await open({}, { failVar: "proxmox_vm_key" }); await openNew(f); fill(f, { name: "web2" }); await save(f); assert.equal(tasks(f).length, 0); assert.match(msg(f), /✖/); assert.ok(shown(f)); assert.equal(vars(f).some(v => v[0] === "vm_spec" && v[1]), false); f.close();
  const n = await open({}, { noTask: true }); await openNew(n); fill(n, { name: "web2" }); await save(n); assert.ok(shown(n), "eylem başlamadıysa pencere kalır"); assert.equal(n.$("[data-fresh]"), null); n.close();
});

test("tamamlama yalnız hedefi yazar; KeyLab'a ekleme doğru anahtarla ve boş adla yapılır", async () => {
  const h = await open(); await press(h, "106", "finish"); assert.deepEqual(vars(h), [["guest", "vm 106 tam1"]]); assert.deepEqual(tasks(h), [["web1", PKG, "vm_finish", true]]);
  await exit(h, "vm_finish"); assert.deepEqual(vars(h).slice(1), [["guest", null]]); h.close();
  const add = async home => { const g = await open({}, { home }); await press(g, "107", "add"); const r = posts(g, "/api/server-create"); g.close(); return r; };
  assert.deepEqual(await add(), [{ name: "web_1", host: "192.0.2.7", user: "ayse", port: "22", os: "", key: "~/.ssh/pve" }]);
  const H = () => { const x = fixture("home"); x.servers.push({ ...x.servers[0], name: "web_1", host: "192.0.2.99" }); return x; }; assert.equal((await add(H))[0].name, "web_1_2");
  const K = () => { const x = fixture("home"); x.servers.push({ ...x.servers[0], name: "bizim", host: "192.0.2.7" }); return x; }, g = await open({}, { home: K }); assert.ok(acts(g, "107").includes("open") && !acts(g, "107").includes("add")); g.close();
  const n = await open({ keys: [KEYS[1]] }); assert.ok(!acts(n, "107").includes("add")); assert.match(txt(card(n, "107")), /bulunamadı/); n.close();
});

test("engeller: paket yok, okunmadı, bozuk dosya, KVM, küme, ISO; kapasite engel değildir", async () => {
  const at = async (d, re) => { const h = await open(d); assert.match(txt(h.$("#srv-pve")), re); const r = [!!h.$('[data-pve="read"]'), !!h.$('[data-pve="new"]:not(:disabled)')]; if (h.$("#vm-stop")) assert.ok(h.$('[data-pve="new"]:disabled'), "düğme görünür ama soluk"); h.close(); return r; };
  assert.deepEqual(await at({ action: "missing", pve: null }, /Paketler sayfasından kurun/), [false, false]); assert.deepEqual(await at({ action: "blocked" }, /okunamaz/), [false, false]); assert.deepEqual(await at({ pve: null }, /Önce "Sunucudan oku"/), [true, false]);
  await at({ pve: null, error: "<i>x" }, /Son okuma açılamadı: <i>x/); assert.deepEqual(await at({}, /Sanal makineler/), [true, true]);
  for (const [x, re] of [[{ kvm: false }, /KVM/], [{ cluster: true }, /küme/], [{ isos: [] }, /Listedeki Sunucu sayfasında "ISO indir"/], [{ stores: [] }, /depo yok/], [{ bridges: [] }, /köprüsü yok/], [{ next: "" }, /numarası/]]) assert.deepEqual(await at({ pve: W(x) }, re), [true, false]);
  assert.deepEqual(await at({ keys: [] }, /Sanal makineler/), [true, true], "anahtar yoksa formda üretilir");
  const all = await open({ pve: W({ kvm: false, cluster: true, isos: [] }) }); assert.equal(all.$$("#vm-stop li").length, 3); all.close();
  let n = 0; const h = await open(() => { n++; return {}; }); await h.click('[data-pve="read"]'); await h.settle(); assert.deepEqual(tasks(h), [["web1", PKG, "status", false]]); const was = n; await exit(h, "status"); assert.ok(n > was); h.close();
});

test("yeni anahtar: önce üretilir, bitince kurulum o anahtarla sürer; üretilmezse VM açılmaz", async () => {
  let keys = KEYS; const NEW = { path: "~/x/servers/web1/id_ed25519_vm_web2", type: "ED25519", fp: FP("n"), public: PUB + "N" };
  const made = async (h, code, server = "web1") => { h.win.dispatchEvent(new h.win.CustomEvent("keylab:taskexit", { detail: { server, pkg: "", action: "vm_key", code } })); await h.settle(); await h.settle(); };
  const h = await open(() => ({ keys })); await openNew(h); assert.equal(h.$('[data-vmf="key"]').value, FP("a"));
  await made(h, 0); assert.equal(tasks(h).length, 0, "istenmeden biten görev VM açmaz");
  fill(h, { name: "web2", memory: 3, key: "yeni" }); await save(h); assert.equal(shown(h), false);
  assert.deepEqual(posts(h, "/api/term/task").map(b => [b.server, b.task, b.key]), [["web1", "vm_key", "web2"]]); assert.deepEqual(vars(h), []);
  await made(h, 1); assert.ok(shown(h)); assert.match(msg(h), /üretilmedi/); assert.equal(vars(h).length, 0); keys = [...KEYS, NEW]; await made(h, 0); assert.equal(vars(h).length, 0, "başarısız denemeden sonra kendiliğinden sürmez");
  keys = KEYS; await exit(h, "status"); await save(h); await made(h, 0, "db1"); assert.equal(vars(h).length, 0); await made(h, 0); assert.match(msg(h), /okunamadı/); assert.equal(vars(h).length, 0);
  await save(h); keys = [...KEYS, NEW]; await made(h, 0);
  assert.equal(h.$('[data-vmf="key"]').value, FP("n")); assert.equal(h.$('[data-vmf="memory"]').value, "3"); assert.deepEqual(vars(h)[1], ["vm_key", PUB + "N"]); assert.equal(tasks(h).at(-1)[2], "vm_create"); assert.equal(shown(h), false);
  const n = tasks(h).length; await exit(h, "vm_create", 2); await openNew(h); fill(h, { key: "yeni" }); await save(h); assert.match(msg(h), /zaten var/); assert.equal(tasks(h).length, n); h.close();
  const g = await open({ keys: [] }, { noTask: true }); await openNew(g); assert.equal(g.$('[data-vmf="key"]').value, "yeni"); fill(g, { name: "web2" }); await save(g); assert.equal(tasks(g).length >= 1, true);
  await made(g, 0); assert.deepEqual([msg(g), vars(g).length], ["", 0], "terminal açılamadıysa anahtar beklenmez"); g.close();
});

test("İngilizce: sekmede ve pencerede Türkçe metin kalmaz", async () => {
  const left = new Set(), scan = h => { h.win.KeyLabI18n.translateTree(); for (const root of [h.$("#srv-pve"), h.$("#vmmodal")]) { const w = h.win.document.createTreeWalker(root, 4); while (w.nextNode()) { const s = w.currentNode.data.trim(); if (/[çğıöşüÇĞİÖŞÜ]|\b(yok|depo|kapal|oku|sunucu|kur|bellek|silinsin)\b/i.test(s) && !w.currentNode.parentElement.closest("code")) left.add(s); } } };
  const h = await open({}, { lang: "en" }); scan(h); for (const g of LIST) { choose(h, g.id); scan(h); }
  for (const [id, op] of [["103", "reboot"], ["103", "shutdown"], ["103", "stop"], ["109", "delete"]]) { await press(h, id, op); scan(h); await press(h, id, "no"); }
  await press(h, "103", "reboot"); await press(h, "103", "yes"); scan(h); await exit(h, "power"); await h.click('[data-pve="read"]'); await h.settle(); scan(h); await exit(h, "status"); await openNew(h); scan(h);
  const made = async code => { h.win.dispatchEvent(new h.win.CustomEvent("keylab:taskexit", { detail: { server: "web1", pkg: "", action: "vm_key", code } })); await h.settle(); await h.settle(); scan(h); };
  for (const c of [1, 0]) { fill(h, { name: "web2", key: "yeni" }); await save(h); await made(c); }
  await closeTerms(h); fill(h, { key: FP("a") });
  for (const v of [{ name: "" }, { name: "dns" }, { name: "web2", user: "root" }, { user: "ali", cores: 0 }, { cores: 9 }, { cores: 2, memory: 99 }, { memory: 1, disk: 4, store: "kucuk", layout: "lvm" }, { disk: 9 }]) { fill(h, v); await save(h); scan(h); }
  fill(h, { disk: 4, layout: "tek" }); await save(h); assert.ok(h.$("[data-fresh]")); scan(h); h.close();
  for (const d of [{ action: "missing" }, { action: "blocked" }, { pve: null, error: "x" }, { keys: [] }, { keys: [KEYS[1]] }, ...[{ kvm: false }, { cluster: true }, { isos: [] }, { stores: [] }, { bridges: [] }, { next: "" }, { guests: [], cut: true }].map(x => ({ pve: W(x) }))]) { const g = await open(d, { lang: "en" }); scan(g); g.close(); }
  assert.deepEqual([...left], []);
});
