// "Güvenlik duvarı" penceresi: sunucudaki kurallar, ekleme / düzenleme / silme (js/ui/fwrules.js)
import test from "node:test";
import assert from "node:assert/strict";
import { boot, fixture, NOW } from "./harness.js";

const txt = el => el.textContent.replace(/\s+/g, " ").trim();
const T = Math.floor(NOW / 1000), PKG = "linux-hardening", ID = n => String(n).padStart(12, "0");
const R = (n, x) => ({ id: ID(n), action: "allow", dir: "in", from: "any", to: "any", port: "443", proto: "tcp", note: "", text: "allow x", protected: false, managed: false, special: false, ...x });
const RULES = [R(1, { from: "198.51.100.0/24", port: "22", protected: true, managed: true }), R(2, { note: "<b>web</b>" }), R(3, { special: true, text: "route allow <i>" }), R(4, { action: "deny", from: "203.0.113.0/24", port: "any", proto: "any" }),
  R(5, { port: "80,8080" }), R(6, { dir: "out", to: "192.0.2.9/32", port: "53", proto: "udp" }), R(7, { port: "22", proto: "any", note: "access2fa", protected: true })];
const FW = x => ({ read: T - 120, installed: true, active: true, cut: false, incoming: "deny", outgoing: "allow", rules: RULES, listen: [{ addr: "0.0.0.0", port: 443, proto: "tcp", name: "nginx" }, { addr: "127.0.0.1", port: 8080, proto: "tcp", name: "ic" }], ...x });
const V = n => ({ name: n, type: "string", group: "Ağ", default: "", value: "", set: false });

async function open(d, failVar = "") {
  const h = await boot({ hash: "#s=web1&p=" + PKG, overrides: {
    "/api/server": u => { const s = fixture("server-" + u.searchParams.get("name")), p = s.packages.find(q => q.id === PKG), act = id => ({ ...p.actions[0], id, effects: [], destructive: false, applicable: true, runnable: false, terminal: true, missingVars: [] });
      p.actions.push(act("firewall_status"), act("firewall_change")); p.settingCards = [{ id: "duvar", label: "Güvenlik duvarı", description: "a" }, { id: "b", label: "B" }];
      p.settings = [{ id: "port", label: "Açık portlar", card: "duvar", var: "z", description: "a", applyVia: ["apply"], desired: ["x"], actual: [], status: "unreadable" }, { id: "b1", label: "b1", card: "b", var: "y", description: "a", applyVia: ["apply"], desired: ["x"], actual: [], status: "unreadable" }]; return s; },
    "/api/firewall": () => ({ server: "web1", firewall: null, action: "ready", ...(typeof d === "function" ? d() : d) }),
    "/api/vars": (u, o) => { if (o.body && failVar && JSON.parse(typeof o.body === "string" ? o.body : JSON.stringify(o.body)).name === failVar) throw new Error("yazılamadı"); return o.body ? { ok: true } : { vars: [V("z"), V("y")] }; },
    "/api/term/task": { id: "k1", kind: "task", title: "x" }, "/api/term/close": { ok: true }, "/api/term/resize": { ok: true }, "/api/term/input": { ok: true },
  } });
  await h.click('[data-setopen="duvar"]'); await h.settle();
  return h;
}
const posts = (h, path) => h.calls.filter(c => c.path === path && c.body).map(c => c.body);
const vars = h => posts(h, "/api/vars").map(b => [b.name.replace("hardening_ufw_rule_", ""), b.action === "set" ? b.value : null]);
const tasks = h => posts(h, "/api/term/task").map(b => [b.server, b.package, b.action]);
const exit = async (h, action, code = 0, server = "web1") => { h.win.dispatchEvent(new h.win.CustomEvent("keylab:taskexit", { detail: { server, pkg: PKG, action, code } })); await h.settle(); };
const fill = (h, v) => Object.entries(v).forEach(([k, x]) => { const el = h.$(`[data-fw="${k}"]`); el.value = x; el.dispatchEvent(new h.win.Event(el.tagName === "SELECT" ? "change" : "input", { bubbles: true })); });
const msg = h => txt(h.$("[data-fwmsg]"));

test("liste: ne, kime, dinleyen program, işaretler; sunucudan gelen metin kaçışlanır; pencere açılınca bağlanılmaz", async () => {
  const h = await open({ firewall: FW() }), li = h.$$("#set-fw li"), t = li.map(txt);
  assert.match(t[0], /^İzin ?22\/tcp gelen · 198\.51\.100\.0\/24 🔒 SSH erişiminiz ?ayarlardan ?dinleyen yok/); assert.match(t[1], /443\/tcp gelen · herkes ?<b>web<\/b> · nginx/); assert.match(t[2], /route allow <i>/);
  assert.match(t[3], /^Engel ?bütün portlar gelen · 203/); assert.doesNotMatch(t[3], /dinleyen/); assert.match(t[4], /80,8080\/tcp.*dinleyen yok/, "yalnız kendi içini dinleyen sayılmaz"); assert.match(t[5], /53\/udp giden · 192\.0\.2\.9\/32/);
  assert.deepEqual(li.map(x => [!!x.querySelector("[data-fwedit]"), !!x.querySelector("[data-fwdel]")]), [[true, false], [true, true], [false, true], [true, true], [false, true], [true, true], [false, false]]);
  assert.match(txt(h.$("#set-fw")), /Kuralı olmayan gelen bağlantı: engellenir/); assert.equal(tasks(h).length, 0); assert.deepEqual(h.errors, []); h.close();
});

test("ekleme: kural metni değişkene yazılır, eski kimlik silinir, eylem açılır; bitince üçü de silinir ve liste yenilenir", async () => {
  let n = 0; const h = await open(() => ({ firewall: FW(n++ ? { rules: [] } : {}) }));
  await h.click("[data-fwadd]"); fill(h, { port: "8443", addr: "192.0.2.0/24", note: "yönetim paneli" }); await h.click("[data-fwsave]"); await h.settle();
  assert.deepEqual(vars(h), [["delete", null], ["comment", "yönetim paneli"], ["add", "allow in from 192.0.2.0/24 to any port 8443 proto tcp"]]); assert.deepEqual(tasks(h), [["web1", PKG, "firewall_change"]]);
  await exit(h, "firewall_change"); assert.deepEqual(vars(h).slice(3).map(v => v[1]), [null, null, null]); assert.equal(h.$("[data-fwform]"), null); assert.match(txt(h.$("#set-fw")), /Kural yok/); h.close();
});

test("düzenleme formu dolu gelir ve kimlikle birlikte yazılır; hata olursa yazılanlar kalır; silme yalnız kimliği verir", async () => {
  const h = await open({ firewall: FW() }); await h.click(`[data-fwedit="${ID(6)}"]`);
  assert.deepEqual(["act", "dir", "port", "proto", "addr", "note"].map(k => h.$(`[data-fw="${k}"]`).value), ["allow", "out", "53", "udp", "192.0.2.9/32", ""]);
  fill(h, { port: "54" }); await h.click("[data-fwsave]"); await h.settle(); assert.deepEqual(vars(h), [["delete", ID(6)], ["comment", null], ["add", "allow out from any to 192.0.2.9/32 port 54 proto udp"]]);
  await exit(h, "firewall_change", 2); assert.equal(h.$('[data-fw="port"]').value, "54"); await h.click("[data-fwcancel]"); assert.equal(h.$("[data-fwform]"), null);
  const was = vars(h).length; await h.click(`[data-fwdel="${ID(4)}"]`); await h.settle(); assert.deepEqual(vars(h).slice(was), [["delete", ID(4)], ["comment", null], ["add", null]]); h.close();
});

test("geçersiz girdi sunucuya gitmez ve nedeni söylenir", async () => {
  const h = await open({ firewall: FW() }); await h.click("[data-fwadd]");
  const base = { act: "allow", dir: "in", port: "443", proto: "tcp", addr: "", note: "" };
  for (const [v, re] of [[{ port: "" }, /Portu ya da adresi/], [{ port: "0" }, /Port 1-65535/], [{ port: "70000" }, /Port 1-65535/], [{ port: "9:8" }, /Port 1-65535/], [{ port: "22;id" }, /Port 1-65535/], [{ port: "8:9", proto: "any" }, /Aralık için/], [{ addr: "ev" }, /Adres IPv4/], [{ addr: "1234" }, /Adres IPv4/],
    [{ act: "limit", dir: "out" }, /Hız sınırı/], [{ note: "{{ lookup('pipe','id') }}" }, /Açıklama en çok/], [{ note: "it's" }, /Açıklama en çok/]]) { fill(h, { ...base, ...v }); await h.click("[data-fwsave]"); await h.settle(); assert.match(msg(h), re, JSON.stringify(v)); }
  assert.deepEqual([vars(h).length, tasks(h).length], [0, 0]); fill(h, base); await h.click("[data-fwsave]"); await h.settle(); assert.equal(tasks(h).length, 1); h.close();
});

test("değişken yazılamazsa eylem açılmaz; kuralın kendisi en son yazılır", async () => {
  const h = await open({ firewall: FW() }, "hardening_ufw_rule_comment"); await h.click("[data-fwadd]"); fill(h, { port: "1" }); await h.click("[data-fwsave]"); await h.settle();
  assert.equal(tasks(h).length, 0); assert.match(msg(h), /✖/); assert.equal(vars(h).some(v => v[0] === "add"), false); h.close();
});

test("durumlar: eski paket, Proxmox, okunmadı, kapalı duvar, Docker, uzun liste; ilgisiz eylem yenilemez", async () => {
  const at = async (d, re) => { const h = await open(d); assert.match(txt(h.$("#set-fw")), re); const r = [!!h.$("[data-fwread]"), !!h.$("[data-fwadd]"), h.$$("[data-fwdel]").length]; h.close(); return r; };
  assert.deepEqual(await at({ action: "missing", firewall: FW() }, /yeni sürüme geçin/), [false, false, 0]); assert.deepEqual(await at({ action: "blocked" }, /Proxmox/), [false, false, 0]);
  assert.deepEqual(await at({}, /okunmadı/), [true, false, 0]); assert.deepEqual(await at({ firewall: FW({ active: false }) }, /Güvenlik duvarı kapalı/), [true, false, 0]);
  await at({ error: "<i>x" }, /Son okuma açılamadı: <i>x/); await at({ firewall: FW({ listen: [{ addr: "0.0.0.0", port: 80, proto: "tcp", name: "docker-proxy" }] }) }, /Docker'ın yayımladığı/); await at({ firewall: FW({ incoming: "allow" }) }, /bağlantı: geçer/);
  let n = 0; const h = await open(() => { n++; return { firewall: FW({ rules: Array.from({ length: 15 }, (_, i) => R(i, {})) }) }; }); assert.equal(h.$$("#set-fw li").length, 12); await h.click("[data-fwall]"); assert.equal(h.$$("#set-fw li").length, 15);
  await h.click("[data-fwread]"); await h.settle(); assert.deepEqual(tasks(h), [["web1", PKG, "firewall_status"]]); const was = n; await exit(h, "audit"); await exit(h, "firewall_status", 0, "db1"); assert.equal(n, was); await exit(h, "firewall_status"); assert.equal(n, was + 1); h.close();
});
