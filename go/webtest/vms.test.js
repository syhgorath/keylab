// "Sanal makineler" sekmesi: liste, yeni VM formu, bölüm önerisi, tamamlama ve KeyLab'a ekleme (js/ui/vms.js)
import test from "node:test";
import assert from "node:assert/strict";
import { boot, fixture, NOW } from "./harness.js";

const txt = el => el.textContent.replace(/\s+/g, " ").trim();
const T = Math.floor(NOW / 1000), PKG = "linux-hardening", FP = c => "SHA256:" + c.repeat(43), ISO = "local:iso/ubuntu-26.04-live-server-amd64.iso", PUB = "ssh-ed25519 " + "A".repeat(68);
const VM = (id, name, stage, x) => ({ id, name, running: true, stage, user: "ayse", ip: "", key: FP("a"), hostKey: "", checks: [], ...x });
const LIST = [VM("101", "<b>eski</b>", "yabanci"), VM("105", "kur1", "kuruluyor"), VM("106", "tam1", "tamamla", { running: false }),
  VM("107", "web-1", "hazir", { ip: "192.0.2.7", hostKey: FP("h"), checks: [{ id: "bolumler", result: "sorun", text: "/var <i>" }, { id: "ssh_parola", result: "tamam", text: "" }, { id: "servisler", result: "okunamadi", text: "" }] })];
const W = x => ({ read: T - 120, cut: false, kvm: true, cluster: false, cores: 8, memory: 31, next: "108", stores: [{ name: "kucuk", free: 70, total: 100 }, { name: "local-lvm", free: 500, total: 600 }], isos: [ISO], bridges: ["vmbr0", "vmbr1"], vms: LIST, ...x });
const KEYS = [{ path: "~/.ssh/pve", type: "ED25519", fp: FP("a"), public: PUB }, { path: "~/.ssh/iki", type: "ED25519", fp: FP("b"), public: PUB + "B" }];

async function open(d = {}, { platform = "proxmox-host", failVar = "", lang, home, noTask } = {}) {
  return boot({ ...(lang ? { lang } : {}), hash: "#s=web1&p=vm", overrides: {
    "/api/server": u => { const s = fixture("server-" + u.searchParams.get("name")); Object.assign(s.server, { platform, os: "linux" }); return s; },
    ...(home ? { "/api/home": home } : {}),
    "/api/vms": () => ({ server: "web1", vms: W(), keys: KEYS, action: "ready", ...(typeof d === "function" ? d() : d) }),
    "/api/vars": (u, o) => { const b = typeof o.body === "string" ? JSON.parse(o.body) : o.body; if (b && b.name === failVar) return { status: 500, body: "yazılamadı" }; return b ? { ok: true } : { vars: [] }; },
    "/api/server-create": { ok: true },
    "/api/term/task": () => (noTask ? { status: 409, body: "dolu" } : { id: "k1", kind: "task", title: "x" }), "/api/term/close": { ok: true }, "/api/term/resize": { ok: true }, "/api/term/input": { ok: true },
  } });
}
const posts = (h, path) => h.calls.filter(c => c.path === path && c.body).map(c => c.body);
const vars = h => posts(h, "/api/vars").map(b => [b.name.replace("hardening_vm_", ""), b.action === "set" ? b.value : null]);
const tasks = h => posts(h, "/api/term/task").map(b => [b.server, b.package, b.action]);
const exit = async (h, action, code = 0, server = "web1") => { h.win.dispatchEvent(new h.win.CustomEvent("keylab:taskexit", { detail: { server, pkg: PKG, action, code } })); await h.settle(); };
const set = (h, sel, v) => { const el = h.$(sel); el.value = v; el.dispatchEvent(new h.win.Event(el.tagName === "SELECT" ? "change" : "input", { bubbles: true })); };
const fill = (h, v) => Object.entries(v).forEach(([k, x]) => set(h, `[data-vmf="${k}"]`, String(x)));
const parts = h => Object.fromEntries(h.$$("[data-vmp]").map(i => [i.dataset.vmp, Number(i.value)]));
const msg = h => txt(h.$("[data-vmmsg]"));
const save = async h => { await h.click("[data-vmsave]"); if (!vars(h).length && !msg(h) && !tasks(h).length) h.$("[data-vmform]").dispatchEvent(new h.win.Event("submit", { bubbles: true, cancelable: true })); await h.settle(); };

test("sekme yalnız Proxmox sunucusunda; açılınca sunucuya bağlanılmaz", async () => {
  const h = await open(); assert.equal(txt(h.$('#srv-tabs [aria-selected="true"]')), "Sanal makineler"); assert.equal(tasks(h).length, 0); assert.deepEqual(h.errors, []); h.close();
  const g = await open({}, { platform: "generic" }); assert.equal(g.$("#tab-vm"), null); assert.equal(g.$("#srv-vms"), null); g.close();
});

test("liste: aşamaya göre açıklama ve düğme; başkasının VM'i yalnız gösterilir; metin kaçışlanır", async () => {
  const h = await open(), row = id => h.$(`[data-vm="${id}"]`);
  assert.match(txt(row("105")), /kuruluyor.*Continue with autoinstall/); assert.match(txt(row("106")), /tamamlanmayı bekliyor/); assert.match(txt(row("107")), /192\.0\.2\.7.*Bölümler ⚠.*\/var <i>.*SHA256:h/);
  assert.match(txt(row("101")), /<b>eski<\/b>/); assert.equal(row("101").querySelector("button"), null); assert.ok(row("101").closest("details"));
  assert.deepEqual(h.$$("[data-vmfinish]").map(b => b.dataset.vmfinish), ["106"]); assert.deepEqual(h.$$("[data-vmadd]").map(b => b.dataset.vmadd), ["107"]); h.close();
});

test("bölüm önerisi her diskte sığar ve en az değerleri tutar; tür ya da disk değişince yenilenir, elle değişiklik boş kalanı günceller", async () => {
  const h = await open(); await h.click("[data-vmnew]");
  assert.deepEqual(parts(h), { root: 20, var: 35, log: 5, audit: 3, vartmp: 2, home: 5, swap: 2 }); assert.equal(txt(h.$("[data-vmfree]")), "5");
  const MIN = { root: 10, var: 8, log: 1, audit: 1, vartmp: 1, home: 1, swap: 1 };
  for (const type of ["docker", "sunucu"]) for (const disk of [60, 61, 79, 80, 120, 500, 2000]) {
    fill(h, { type, disk }); const p = parts(h), sum = Object.values(p).reduce((a, b) => a + b, 0);
    for (const k in MIN) assert.ok(p[k] >= MIN[k], `${type} ${disk} ${k}=${p[k]}`);
    assert.equal(Number(txt(h.$("[data-vmfree]"))), disk - 3 - sum); assert.equal(disk - 3 - sum, Math.floor(disk / 16));
  }
  fill(h, { type: "sunucu", disk: 80 }); assert.deepEqual(parts(h), { root: 30, var: 10, log: 5, audit: 3, vartmp: 2, home: 20, swap: 2 });
  set(h, '[data-vmp="home"]', "24"); assert.equal(txt(h.$("[data-vmfree]")), "1"); await h.click("[data-vmreset]"); assert.equal(parts(h).home, 20); h.close();
});

test("Kur: istek en son yazılır, eylem açılır; parola istenmez; bitince değişkenler silinir ve form kapanır", async () => {
  const h = await open(); await h.click("[data-vmnew]"); assert.equal(h.$('#srv-vms [type="password"]'), null);
  fill(h, { name: "web2", user: "ali", cores: 4, memory: 8, bridge: "vmbr1", key: FP("b") }); set(h, '[data-vmp="var"]', "36"); await save(h);
  const spec = `no=108 ad=web2 kullanici=ali tur=docker cekirdek=4 bellek=8 disk=80 depo=local-lvm iso=${ISO} ag=vmbr1 root=20 var=36 log=5 audit=3 vartmp=2 home=5 swap=2`;
  assert.deepEqual(vars(h), [["spec", null], ["key", PUB + "B"], ["spec", spec]]); assert.deepEqual(tasks(h), [["web1", PKG, "vm_create"]]);
  await exit(h, "vm_create", 2); assert.equal(h.$('[data-vmf="name"]').value, "web2", "hata olunca form kalır"); assert.deepEqual(vars(h).slice(3), [["spec", null], ["key", null]]);
  await exit(h, "vm_create", 0, "db1"); assert.ok(h.$("[data-vmform]"), "başka sunucunun işi formu kapatmaz");
  await exit(h, "vm_create"); assert.equal(h.$("[data-vmform]"), null); h.close();
});

test("geçersiz form hiçbir yere yazılmaz", async () => {
  const h = await open(); await h.click("[data-vmnew]");
  const ok = { name: "web2", user: "ali", cores: 2, memory: 4, disk: 80, store: "local-lvm" };
  for (const [v, re] of [[{ name: "" }, /VM adı/], [{ name: "Web" }, /VM adı/], [{ name: "a b" }, /VM adı/], [{ name: "a-" }, /VM adı/], [{ name: "kur1" }, /zaten var/], [{ user: "root" }, /Kullanıcı adı/], [{ user: "a;b" }, /Kullanıcı adı/], [{ cores: 9 }, /çekirdeği yok/], [{ cores: "1.5" }, /tam sayı/], [{ cores: "" }, /tam sayı/],
    [{ memory: 1 }, /en az 2/], [{ memory: 32 }, /bellek yok/], [{ disk: 59 }, /60 ile/], [{ disk: 2001 }, /60 ile/], [{ store: "kucuk" }, /yer yok/]]) { fill(h, { ...ok, ...v }); h.$("[data-vmform]").dispatchEvent(new h.win.Event("submit", { bubbles: true, cancelable: true })); await h.settle(); assert.match(msg(h), re, JSON.stringify(v)); }
  fill(h, ok); const sub = async () => { h.$("[data-vmform]").dispatchEvent(new h.win.Event("submit", { bubbles: true, cancelable: true })); await h.settle(); };
  set(h, '[data-vmp="var"]', "40"); await sub(); assert.match(msg(h), /sığmıyor/); set(h, '[data-vmp="var"]', "7"); await sub(); assert.match(msg(h), /\/var: en az 8/);
  assert.deepEqual([vars(h).length, tasks(h).length], [0, 0]); h.close();
  const f = await open({}, { failVar: "hardening_vm_key" }); await f.click("[data-vmnew]"); fill(f, { name: "web2" }); await save(f); assert.equal(tasks(f).length, 0); assert.match(msg(f), /✖/); assert.equal(vars(f).some(v => v[0] === "spec" && v[1]), false); f.close();
});

test("tamamlama yalnız numarayı yazar; KeyLab'a ekleme doğru anahtarla ve boş adla yapılır", async () => {
  const h = await open(); await h.click("[data-vmfinish]"); await h.settle(); assert.deepEqual(vars(h), [["id", "106"]]); assert.deepEqual(tasks(h), [["web1", PKG, "vm_finish"]]);
  await exit(h, "vm_finish"); assert.deepEqual(vars(h).slice(1), [["id", null]]); h.close();
  const add = async home => { const g = await open({}, { home }); await g.click("[data-vmadd]"); await g.settle(); const r = posts(g, "/api/server-create"); g.close(); return r; };
  assert.deepEqual(await add(), [{ name: "web_1", host: "192.0.2.7", user: "ayse", port: "22", os: "", key: "~/.ssh/pve" }]);
  const H = () => { const x = fixture("home"); x.servers.push({ ...x.servers[0], name: "web_1", host: "192.0.2.99" }); return x; }; assert.equal((await add(H))[0].name, "web_1_2");
  const K = () => { const x = fixture("home"); x.servers.push({ ...x.servers[0], name: "bizim", host: "192.0.2.7" }); return x; }, g = await open({}, { home: K }); assert.equal(g.$("[data-vmadd]"), null); assert.equal(g.$("[data-vmopen]").dataset.vmopen, "bizim"); g.close();
  const n = await open({ keys: [KEYS[1]] }); assert.equal(n.$("[data-vmadd]"), null); assert.match(txt(n.$('[data-vm="107"]')), /bulunamadı/); n.close();
});

test("engeller: eski paket, okunmadı, bozuk dosya, KVM, küme, ISO, anahtar", async () => {
  const at = async (d, re) => { const h = await open(d); assert.match(txt(h.$("#srv-vms")), re); const r = [!!h.$("[data-vmread]"), !!h.$("[data-vmnew]:not(:disabled)")]; if (h.$("#vm-stop")) assert.ok(h.$("[data-vmnew]:disabled"), "düğme görünür ama soluk"); h.close(); return r; };
  assert.deepEqual(await at({ action: "missing" }, /yeni sürüme geçin/), [false, false]); assert.deepEqual(await at({ action: "blocked" }, /okunamaz/), [false, false]); assert.deepEqual(await at({ vms: null }, /önce "Sunucudan oku"/), [true, false]);
  await at({ vms: null, error: "<i>x" }, /Son okuma açılamadı: <i>x/); assert.deepEqual(await at({}, /Sanal makineler/), [true, true]);
  for (const [x, re] of [[{ kvm: false }, /KVM/], [{ cluster: true }, /küme/], [{ isos: [] }, /Download from URL/], [{ stores: [] }, /depo yok/], [{ bridges: [] }, /köprüsü yok/], [{ next: "" }, /numarası/], [{ memory: 1 }, /en az 2 GB.*1 GB/], [{ stores: [{ name: "a", free: 9, total: 9 }, { name: "b", free: 60, total: 99 }] }, /61 GB.*b · 60 GB/]]) assert.deepEqual(await at({ vms: W(x) }, re), [true, false]);
  assert.deepEqual(await at({ keys: [] }, /Sanal makineler/), [true, true], "anahtar yoksa formda üretilir");
  let n = 0; const h = await open(() => { n++; return {}; }); await h.click("[data-vmread]"); await h.settle(); assert.deepEqual(tasks(h), [["web1", PKG, "vm_status"]]); const was = n; await exit(h, "vm_status"); assert.ok(n > was); h.close();
});

test("engellerin hepsi birlikte yazılır; eşikte düğme açılır ve önerilen disk depoya sığar", async () => {
  const st = free => [{ name: "local-lvm", free, total: 99 }];
  const h = await open({ vms: W({ kvm: false, memory: 1, stores: st(12), isos: [] }) }); assert.deepEqual(h.$$("#vm-stop li").map(l => txt(l).split(/[ :]/)[0]), ["Bu", "Bellek", "Depoda", "Ubuntu"]);
  h.$("[data-vmnew]").dispatchEvent(new h.win.MouseEvent("click", { bubbles: true })); await h.settle(); assert.deepEqual([h.$("[data-vmform]"), h.errors], [null, []]); h.close();
  const g = await open({ vms: W({ memory: 2, stores: st(61) }) }); assert.equal(g.$("#vm-stop"), null); await g.click("[data-vmnew]"); assert.equal(g.$('[data-vmf="disk"]').value, "60"); fill(g, { name: "web2" }); await save(g); assert.equal(tasks(g).length, 1); g.close();
  const k = await open({ vms: W({ memory: 0 }) }); assert.equal(k.$("#vm-stop"), null, "okunamayan bellek engel sayılmaz"); k.close();
});

test("yeni anahtar: önce üretilir, bitince kurulum o anahtarla sürer; üretilmezse VM açılmaz", async () => {
  let keys = KEYS; const NEW = { path: "~/x/servers/web1/id_ed25519_vm_web2", type: "ED25519", fp: FP("n"), public: PUB + "N" };
  const made = async (h, code, server = "web1") => { h.win.dispatchEvent(new h.win.CustomEvent("keylab:taskexit", { detail: { server, pkg: "", action: "vm_key", code } })); await h.settle(); await h.settle(); };
  const h = await open(() => ({ keys })); await h.click("[data-vmnew]"); assert.equal(h.$('[data-vmf="key"]').value, FP("a"));
  await made(h, 0); assert.equal(tasks(h).length, 0, "istenmeden biten görev VM açmaz");
  fill(h, { name: "web2", memory: 3, key: "yeni" }); await save(h);
  assert.deepEqual(posts(h, "/api/term/task").map(b => [b.server, b.task, b.key]), [["web1", "vm_key", "web2"]]); assert.deepEqual(vars(h), []);
  await made(h, 1); assert.match(msg(h), /üretilmedi/); assert.equal(vars(h).length, 0); keys = [...KEYS, NEW]; await made(h, 0); assert.equal(vars(h).length, 0, "başarısız denemeden sonra kendiliğinden sürmez");
  keys = KEYS; await exit(h, "vm_status"); await save(h); await made(h, 0, "db1"); assert.equal(vars(h).length, 0); await made(h, 0); assert.match(msg(h), /okunamadı/); assert.equal(vars(h).length, 0);
  await save(h); keys = [...KEYS, NEW]; await made(h, 0);
  assert.equal(h.$('[data-vmf="key"]').value, FP("n")); assert.equal(h.$('[data-vmf="memory"]').value, "3"); assert.deepEqual(vars(h)[1], ["key", PUB + "N"]); assert.equal(tasks(h).at(-1)[2], "vm_create");
  const n = tasks(h).length; await exit(h, "vm_create", 2); fill(h, { key: "yeni" }); await save(h); assert.match(msg(h), /zaten var/); assert.equal(tasks(h).length, n); h.close();
  const g = await open({ keys: [] }, { noTask: true }); await g.click("[data-vmnew]"); assert.equal(g.$('[data-vmf="key"]').value, "yeni"); fill(g, { name: "web2" }); await save(g); assert.equal(tasks(g).length >= 1, true);
  await made(g, 0); assert.deepEqual([msg(g), vars(g).length], ["", 0], "terminal açılamadıysa anahtar beklenmez"); g.close();
});

test("İngilizce: sekmede Türkçe metin kalmaz", async () => {
  const left = new Set(), scan = h => { h.win.KeyLabI18n.translateTree(); const w = h.win.document.createTreeWalker(h.$("#srv-vms"), 4); while (w.nextNode()) { const s = w.currentNode.data.trim(); if (/[çğıöşüÇĞİÖŞÜ]|\b(yok|depo|kapal|oku|sunucu|kur|disk boyutu)\b/i.test(s) && !w.currentNode.parentElement.closest("code")) left.add(s); } };
  const h = await open({}, { lang: "en" }); scan(h); await h.click("[data-vmnew]"); scan(h);
  const made = async code => { h.win.dispatchEvent(new h.win.CustomEvent("keylab:taskexit", { detail: { server: "web1", pkg: "", action: "vm_key", code } })); await h.settle(); await h.settle(); scan(h); };
  for (const c of [1, 0]) { fill(h, { name: "web2", key: "yeni" }); h.$("[data-vmform]").dispatchEvent(new h.win.Event("submit", { bubbles: true, cancelable: true })); await h.settle(); assert.equal(posts(h, "/api/term/task").length, 2 - c); await made(c); }
  fill(h, { key: FP("a") });
  for (const v of [{ name: "" }, { name: "kur1" }, { name: "web2", user: "root" }, { user: "ali", cores: 0 }, { cores: 9 }, { cores: 2, memory: 1 }, { memory: 99 }, { memory: 4, disk: 10 }, { disk: 80, store: "kucuk" }]) { fill(h, v); h.$("[data-vmform]").dispatchEvent(new h.win.Event("submit", { bubbles: true, cancelable: true })); await h.settle(); scan(h); }
  fill(h, { store: "local-lvm" }); set(h, '[data-vmp="var"]', "40"); h.$("[data-vmform]").dispatchEvent(new h.win.Event("submit", { bubbles: true, cancelable: true })); await h.settle(); scan(h); h.close();
  for (const d of [{ action: "missing" }, { action: "blocked" }, { vms: null, error: "x" }, { keys: [] }, { keys: [KEYS[1]] }, ...[{ kvm: false }, { cluster: true }, { isos: [] }, { stores: [] }, { bridges: [] }, { next: "" }, { memory: 1 }, { stores: [{ name: "a", free: 9, total: 9 }] }, { vms: [], cut: true }].map(x => ({ vms: W(x) }))]) { const g = await open(d, { lang: "en" }); scan(g); g.close(); }
  assert.deepEqual([...left], []);
});
