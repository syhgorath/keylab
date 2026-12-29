// Sunucu logları sayfası (js/ui/srvlogs.js) ve Özet sekmesindeki satırı
import test from "node:test";
import assert from "node:assert/strict";
import { boot, fixture, NOW } from "./harness.js";

const txt = el => el.textContent.replace(/\s+/g, " ").trim();
const T = Math.floor(NOW / 1000);
const R = (kind, last, count, subject, source, detail = "") => ({ kind, last: T - last, first: T - last - (count > 1 ? 50 : 0), count, subject, source, detail });
const LOGS = x => { const rows = [R("giris", 60, 2, "ali", "192.0.2.10", "publickey"), R("red", 30, 12, "root, <b>x</b>", "198.51.100.7"), R("engel", 90, 1, "sshd", "198.51.100.7", "active"), R("sudo", 100, 3, "ali", "", "ansible"), R("hata", 10, 1, "nginx", "", "kötü <img src=x>"), R("birim", 200, 1, "yedek.service", "", "yedek.service")];
  return { read: T - 7200, days: 7, oldest: T - 30 * 86400, cut: false, rows, counts: Object.fromEntries(rows.map(r => [r.kind, r.count])), ...x }; };
const open = (d, hash = "#v=srvlogs") => boot({ hash, overrides: {
  "/api/server-logs": u => { const r = { server: u.searchParams.get("server"), logs: null, action: "ready" }; return Object.assign(r, typeof d === "function" ? d(r.server) : d); },
  "/api/server": u => { const s = fixture("server-" + u.searchParams.get("name")); s.logs = (typeof d === "function" ? d(s.server.name) : d).logs || null; return s; },
  "/api/term/task": { id: "k1", kind: "task", title: "x" }, "/api/term/close": { ok: true }, "/api/term/resize": { ok: true }, "/api/term/input": { ok: true },
} });
const rows = h => h.$$("#slog-rows .frow").map(txt);

test("sunucu logları: yeniden eskiye, sayılar ve süzgeç; sunucudan gelen metin kaçışlanır", async () => {
  const h = await open({ logs: LOGS() });
  assert.equal(h.$("#view-srvlogs").hidden, false); assert.deepEqual(h.$$("#slog-rows .badge:not(.plain)").map(txt).slice(0, 3), ["hata", "reddedildi", "giriş"]);
  assert.match(rows(h)[1], /198\.51\.100\.7 root, <b>x<\/b> ×12/); assert.equal(h.$("#slog-rows img"), null); assert.match(rows(h).join("|"), /KeyLab ya da Ansible adımı/); assert.match(rows(h).join("|"), /hâlâ engelli olabilir/);
  assert.deepEqual(h.$$("#srvlogs-detail [data-k]").map(txt), ["Tümü", "Reddedilen girişler 12", "Girişler 2", "Engellenen adresler 1", "Hatalar 2", "sudo 3"], "boş tür çıkmaz");
  await h.click('#srvlogs-detail [data-k="red"]'); assert.equal(rows(h).length, 1); assert.equal(h.$('[data-k="red"]').getAttribute("aria-pressed"), "true");
  await h.click('#srvlogs-detail [data-k="all"]'); await h.type("#slog-q", "NGINX"); assert.equal(rows(h).length, 1); await h.type("#slog-q", "yokki"); assert.match(txt(h.$("#slog-rows")), /Eşleşen kayıt yok/);
  assert.doesNotMatch(txt(h.$("#srvlogs-detail")), /daha kısa|Kayıt çok fazla/); assert.deepEqual(h.errors, []); h.close();
});

test("sunucu logları: birim adı iki kez yazılmaz; logs eylemi Hardening sayfasında ayrı kart açmaz", async () => {
  const h = await open({ logs: LOGS() }); assert.equal(rows(h).filter(r => r.includes("yedek.service"))[0].match(/yedek\.service/g).length, 1); h.close();
  const { groupActions } = await import("../web/js/lib/actions.js"), g = groupActions("linux-hardening", ["audit", "preview", "logs"].map(id => ({ id })));
  assert.deepEqual(g.rest, []); assert.equal(g.groups[0].deck.some(a => a.id === "logs"), false);
});

test("sunucu logları: kısa günlük ve kesilen özet söylenir; uzun liste parça parça açılır", async () => {
  const many = Array.from({ length: 150 }, (_, i) => R("red", i, 1, "root", "192.0.2." + i)), h = await open({ logs: LOGS({ oldest: T - 86400, cut: true, rows: many, counts: { red: 150 } }) });
  assert.match(txt(h.$("#srvlogs-detail")), /günlüğü daha kısa/); assert.match(txt(h.$("#srvlogs-detail")), /Kayıt çok fazla/);
  assert.equal(rows(h).length, 100); assert.equal(h.$("#slog-more").hidden, false); await h.click("#slog-more"); assert.equal(rows(h).length, 150); assert.equal(h.$("#slog-more").hidden, true); h.close();
});

test("sunucu logları: okuma düğmesi eylemi terminalde açar; bitince sayfa yenilenir", async () => {
  let done = false; const h = await open(() => ({ logs: done ? LOGS() : null })), n = h.$('#srvlogs-pick [aria-selected="true"]').dataset.n;
  assert.match(txt(h.$("#srvlogs-detail")), /Henüz okunmadı/); assert.equal(h.calls.some(c => c.path === "/api/term/task"), false, "sayfa açılınca sunucuya bağlanılmaz");
  await h.click("#slog-read"); assert.deepEqual(h.calls.filter(c => c.path === "/api/term/task").map(c => [c.body.server, c.body.package, c.body.action]), [[n, "linux-hardening", "logs"]]);
  done = true; h.win.dispatchEvent(new h.win.CustomEvent("keylab:taskexit", { detail: { server: n, pkg: "linux-hardening", action: "logs", code: 0 } })); await h.settle(); assert.equal(rows(h).length, 6); h.close();
});

test("sunucu logları: eski paket, engelli sunucu ve okunamayan dosyada düğme yerine neden yazar", async () => {
  const old = await open({ action: "missing" }); assert.equal(old.$("#slog-read"), null); assert.match(txt(old.$("#srvlogs-detail")), /yeni sürüme geçin/); old.close();
  const no = await open({ action: "blocked", logs: LOGS() }); assert.equal(no.$("#slog-read"), null); assert.equal(rows(no).length, 6); no.close();
  const bad = await open({ error: "başlık <i>" }); assert.match(txt(bad.$("#srvlogs-detail")), /Son okuma açılamadı: başlık <i>/); assert.ok(bad.$("#slog-read")); bad.close();
});

test("sunucu logları: başka sunucu seçilince süzgeç sıfırlanır", async () => {
  const h = await open(() => ({ logs: LOGS() })); await h.click('[data-k="red"]'); const other = h.$('#srvlogs-pick [aria-selected="false"]'), n = other.dataset.n;
  await h.click(other); assert.equal(h.$('#srvlogs-pick [aria-selected="true"]').dataset.n, n); assert.equal(rows(h).length, 6); assert.match(txt(h.$("#srvlogs-detail h2")), new RegExp(n)); h.close();
});

test("Özet: son okumanın sayıları loglar sayfasını o sunucuyla açar; okuma yoksa satır yok", async () => {
  const h = await open({ logs: LOGS() }, "#s=web1"), b = h.$("[data-go-srvlogs]"); assert.equal(txt(b), "Loglar: 12 reddedilen giriş · 2 hata");
  await h.click(b); assert.equal(h.$("#view-srvlogs").hidden, false); assert.equal(h.$('#srvlogs-pick [aria-selected="true"]').dataset.n, "web1"); assert.deepEqual(h.errors, []); h.close();
  const n = await open({}, "#s=web1"); assert.equal(n.$("[data-go-srvlogs]"), null); n.close();
});
