// "Saldırı engelleme" penceresi: engelli adresler, engel kaldırma, sıkılık düzeyi ve servis kutucukları (js/ui/bans.js)
import test from "node:test";
import assert from "node:assert/strict";
import { boot, fixture, NOW } from "./harness.js";

const txt = el => el.textContent.replace(/\s+/g, " ").trim();
const T = Math.floor(NOW / 1000), PKG = "linux-hardening";
const B = (ip, end, jail = "sshd") => ({ ip, jail, start: T - 60, end });
const BANS = x => ({ read: T - 120, installed: true, running: true, cut: false, jails: [{ name: "sshd", banned: 2, maxretry: 5, findtime: 600, bantime: 600 }], bans: [B("198.51.100.7", T + 7200), B("2001:db8::1", 0, "<b>x</b>"), B("203.0.113.0/24", T + 600)], services: { nginx: true, apache: false }, ...x });
const V = (name, type, value, dflt, values) => ({ name, type, group: "Denetim", values, default: dflt, value, set: value !== "" });
const S = (id, name) => ({ id, label: id, card: "saldiri", var: name, description: "a", applyVia: ["fail2ban_apply"], desired: ["x"], actual: [], status: "unreadable" });

async function open(d, { level = "", services = "" } = {}) {
  const vars = [V("hardening_fail2ban_level", "enum", level, "ozel", ["ozel", "dengeli"]), V("hardening_fail2ban_services", "list[string]", services, "[]", ["nginx", "apache", "yeni"]), V("hardening_fail2ban_maxretry", "int", "", "5"), V("hardening_fail2ban_bantime", "string", "", "10m")];
  const h = await boot({ hash: "#s=web1&p=" + PKG, overrides: {
    "/api/server": u => { const s = fixture("server-" + u.searchParams.get("name")), p = s.packages.find(q => q.id === PKG), act = id => ({ ...p.actions[0], id, effects: [], destructive: false, applicable: true, runnable: false, terminal: true, missingVars: [] });
      p.actions.push(act("fail2ban_status"), act("fail2ban_apply"), act("fail2ban_unban")); p.settingCards = [{ id: "saldiri", label: "Saldırı engelleme", description: "a" }, { id: "b", label: "B" }];
      p.settings = [S("duzey", "hardening_fail2ban_level"), S("servis", "hardening_fail2ban_services"), S("deneme", "hardening_fail2ban_maxretry"), S("sure", "hardening_fail2ban_bantime"), { ...S("b1", "z"), card: "b" }]; return s; },
    "/api/bans": () => ({ server: "web1", bans: null, action: "ready", ...(typeof d === "function" ? d() : d) }), "/api/vars": (u, o) => (o.body ? { ok: true } : { vars: vars.map(v => ({ ...v })) }),
    "/api/term/task": { id: "k1", kind: "task", title: "x" }, "/api/term/close": { ok: true }, "/api/term/resize": { ok: true }, "/api/term/input": { ok: true },
  } });
  await h.click('[data-setopen="saldiri"]'); await h.settle();
  return h;
}
const posts = (h, path) => h.calls.filter(c => c.path === path && c.body).map(c => c.body);
const exit = async (h, action, server = "web1") => { h.win.dispatchEvent(new h.win.CustomEvent("keylab:taskexit", { detail: { server, pkg: PKG, action, code: 0 } })); await h.settle(); };

test("engelli adresler: kalan süre, süresiz ve kaçışlama; ağ için tek adres düğmesi yok", async () => {
  const h = await open({ bans: BANS() }), li = h.$$(".ban-list li").map(txt);
  assert.match(li[0], /198\.51\.100\.7 sshd 2 sa kaldı/); assert.match(li[1], /2001:db8::1 <b>x<\/b> süresiz/); assert.match(li[2], /10 dk kaldı/);
  assert.equal(h.$$("[data-unban]").length, 2); assert.match(txt(h.$("#set-bans")), /çalışıyor/); assert.equal(posts(h, "/api/term/task").length, 0, "pencere açılınca sunucuya bağlanılmaz"); assert.deepEqual(h.errors, []); h.close();
});

test("engeli kaldır: adres değişkene yazılır, eylem terminalde açılır, bitince değişken silinir ve liste yenilenir", async () => {
  let n = 0; const h = await open(() => ({ bans: BANS(n++ ? { bans: [] } : {}) }));
  await h.click('[data-unban="198.51.100.7"]'); await h.settle();
  assert.deepEqual(posts(h, "/api/vars").map(b => [b.name, b.value, b.action]), [["hardening_fail2ban_unban", "198.51.100.7", "set"]]);
  assert.deepEqual(posts(h, "/api/term/task").map(b => [b.server, b.package, b.action]), [["web1", PKG, "fail2ban_unban"]]);
  await exit(h, "fail2ban_unban"); assert.deepEqual(posts(h, "/api/vars").at(-1).action, "unset"); assert.match(txt(h.$("#set-bans")), /Engelli adres yok/); h.close();
});

test("okuma düğmesi; başka sunucunun ya da ilgisiz eylemin bitişi yenilemez", async () => {
  let n = 0; const h = await open(() => { n++; return { bans: null }; }); assert.match(txt(h.$("#set-bans")), /okunmadı/);
  await h.click("[data-banread]"); await h.settle(); assert.equal(posts(h, "/api/term/task")[0].action, "fail2ban_status");
  const was = n; await exit(h, "audit"); await exit(h, "fail2ban_status", "db1"); assert.equal(n, was); await exit(h, "fail2ban_status"); assert.equal(n, was + 1); h.close();
});

test("durumlar: eski paket, çalışmıyor, kurulu değil, okunamayan dosya, uzun liste", async () => {
  const at = async (d, re) => { const h = await open(d), t = txt(h.$("#set-bans")); assert.match(t, re); const r = [!!h.$("[data-banread]"), h.$$("[data-unban]").length]; h.close(); return r; };
  assert.deepEqual(await at({ action: "missing", bans: BANS() }, /yeni sürüme geçin/), [false, 0]);
  assert.deepEqual(await at({ bans: BANS({ running: false }) }, /çalışmıyor/), [true, 0]);
  await at({ bans: BANS({ installed: false, running: false }) }, /kurulu değil/); await at({ error: "<i>x" }, /Son okuma açılamadı: <i>x/);
  const h = await open({ bans: BANS({ bans: Array.from({ length: 12 }, (_, i) => B("192.0.2." + i, T + 600)) }) }); assert.equal(h.$$(".ban-list li").length, 8); await h.click("[data-banall]"); assert.equal(h.$$(".ban-list li").length, 12); h.close();
});

test("servis kutucukları: seçim virgüllü listeye yazılır; bulunamayan servis söylenir; bilinmeyen seçenek adıyla durur", async () => {
  const h = await open({ bans: BANS() }, { services: "nginx" }), opt = n => h.$(`[data-opt="${n}"]`);
  assert.deepEqual(["nginx", "apache", "yeni"].map(n => opt(n).checked), [true, false, false]); assert.match(txt(opt("apache").parentElement), /bu sunucuda bulunamadı/); assert.doesNotMatch(txt(opt("nginx").parentElement), /bulunamadı/); assert.match(txt(opt("yeni").parentElement), /^yeni/);
  opt("apache").click(); await h.settle(); assert.equal(h.$("#set-acts [data-save]").disabled, false);
  await h.click("#set-acts [data-save]"); await h.settle(); assert.deepEqual(posts(h, "/api/vars").map(b => [b.name, b.value]), [["hardening_fail2ban_services", "nginx,apache"]]); assert.deepEqual(h.errors, []); h.close();
});

test("sıkılık: hazır düzeyde kendi değerleri kapanır, 'ozel'de açılır; Uygula yalnız fail2ban eylemini koşar", async () => {
  const h = await open({ bans: BANS() }, { level: "dengeli" }), f = n => h.$(`#set-body [data-var="hardening_fail2ban_${n}"]`); assert.deepEqual([f("maxretry").disabled, f("bantime").disabled], [true, true]);
  const s = f("level"); s.value = "ozel"; s.dispatchEvent(new h.win.Event("change", { bubbles: true })); await h.settle(); assert.deepEqual([f("maxretry").disabled, f("bantime").disabled], [false, false]);
  assert.deepEqual(h.$$("#set-acts [data-chain]").map(b => b.dataset.action), ["fail2ban_apply"]); assert.equal(h.$("[data-whole]"), null); h.close();
});
