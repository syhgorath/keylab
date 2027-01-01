// VM ekranı penceresi ve CT konsolu (js/ui/console.js): görev açılır, akış noVNC'ye bağlanır, girdi sırayla gider, pencere kapanınca görev biter
import test from "node:test";
import assert from "node:assert/strict";
import { boot, fixture, NOW } from "./harness.js";

const G = (kind, id, name, x) => ({ kind, id, name, target: `${kind} ${id} ${name}`, running: true, mine: false, stage: "", cores: 2, memory: 4096, memoryUsed: 1024, disk: 80, uptime: 60, user: "", ip: "", key: "", hostKey: "", checks: [], ...x });
const GUESTS = [G("vm", "103", "dosya"), G("vm", "104", "kapali", { running: false }), G("vm", "105", "kur1", { mine: true, stage: "installing" }), G("ct", "102", "dns")];
const txt = el => el.textContent.replace(/\s+/g, " ").trim();

async function open({ vault = true, lang, task, stream = {} } = {}) {
  let n = 0;
  const h = await boot({ ...(lang ? { lang } : {}), hash: "#s=web1&p=proxmox", overrides: {
    "/api/server": u => { const s = fixture("server-" + u.searchParams.get("name")); Object.assign(s.server, { platform: "proxmox-host", os: "linux" }); return s; },
    ...(vault ? { "/api/vault": { available: true, exists: true, unlocked: true, retryAfter: 0, idleMin: 15, stored: [], sudo: ["web1"] } } : {}),
    "/api/proxmox": { server: "web1", keys: [], action: "ready", pve: { read: Math.floor(NOW / 1000), cut: false, kvm: true, cluster: false, cores: 8, memory: 31, next: "108", stores: [], isos: [], bridges: [], guests: GUESTS } },
    "/api/term/task": () => task || { id: "k" + (++n), kind: "task", title: "dosya · konsol" }, "/api/term/open": { id: "t1", server: "web1", title: "CT dns" },
    "/api/term/close": { ok: true }, "/api/term/resize": { ok: true }, "/api/term/input": { ok: true }, "/api/console/input": () => ({ ok: true }),
  } });
  const w = h.win, real = w.fetch;
  h.rfb = []; h.push = null;
  w.FakeRFB = class extends w.EventTarget {
    constructor(el, ch, o) { super(); Object.assign(this, { el, ch, o, keys: [], got: [], cad: 0, focused: 0 }); h.rfb.push(this); ch.onmessage = e => this.got.push(...new Uint8Array(e.data)); ch.onclose = () => this.dispatchEvent(new w.Event("disconnect")); ch.onopen = ch.onerror = () => {}; }
    sendKey(...k) { this.keys.push(k); } sendCtrlAltDel() { this.cad++; } focus() { this.focused++; } disconnect() { this.ch.close(); }
  };
  w.fetch = async (u, o) => {
    if (!u.startsWith("/api/console/stream")) return real(u, o);
    h.calls.push({ method: o.method, path: u, body: null });
    if (stream.hold) await stream.hold;
    if (stream.status) return { ok: false, status: stream.status };
    const wait = []; let more = null, aborted = false;
    h.push = v => { wait.push(v); if (more) { more(); more = null; } };
    o.signal.addEventListener("abort", () => { aborted = true; h.push(null); });
    return { ok: true, headers: { get: k => (k === "X-Console-Key" ? "Ab3dEf9h" : null) }, body: { getReader: () => ({ read: async () => { while (!wait.length) await new Promise(r => { more = r; }); if (aborted) throw new Error("iptal"); const v = wait.shift(); return v ? { done: false, value: v } : { done: true }; } }) } };
  };
  return h;
}
const pick = (h, id) => h.$(`.pve-row[data-pick="${id}"]`).click();
const press = async (h, id, act = "console") => { pick(h, id); await h.click(h.$(`[data-guest="${id}"] [data-pve="${act}"]`)); await h.settle(); await h.settle(); };
const live = async h => { h.rfb.at(-1).dispatchEvent(new h.win.Event("connect")); await h.settle(); };
const shown = h => h.$("#conmodal").classList.contains("open"), termShown = h => h.$("#termmodal").classList.contains("open");
const paths = (h, p) => h.calls.filter(c => c.path.startsWith(p));

test("düğme yalnız çalışan konukta; ekran açılır, veri iki yönde akar, kapatınca görev biter", async () => {
  const h = await open();
  pick(h, "104"); assert.ok(h.$('[data-guest="104"]')); assert.equal(h.$('[data-pve="console"]'), null);
  await press(h, "103"); assert.ok(shown(h)); assert.equal(termShown(h), false, "sudo parolası kasada: terminal açılmaz");
  assert.deepEqual(paths(h, "/api/term/task").map(c => [c.body.server, c.body.task, c.body.guest]), [["web1", "vm_console", "103"]]);
  assert.equal(paths(h, "/api/console/stream")[0].path, "/api/console/stream?id=k1");
  const r = h.rfb[0]; assert.equal(r.o.credentials.password, "Ab3dEf9h"); assert.equal(r.scaleViewport, true); assert.equal(h.$("#con-cad").disabled, true);
  await live(h); assert.equal(txt(h.$("#con-state")), "bağlı"); assert.equal(h.$("#con-yes").hidden, true); assert.ok(r.focused);
  h.push(new Uint8Array([9, 1, 2]).subarray(1)); await h.settle(); assert.deepEqual(r.got, [1, 2]);
  const buf = new Uint8Array([5, 6]); r.ch.send(buf); buf[0] = 99; r.ch.send(new Uint8Array(70000).fill(7)); await h.settle(); await h.settle();
  const sent = paths(h, "/api/console/input").map(c => [...c.body]); assert.deepEqual(sent.map(x => x.length), [2, 60000, 10000]); assert.deepEqual(sent[0], [5, 6], "tampon kopyalanmalı");
  await h.click("#con-cad"); assert.equal(r.cad, 1);
  assert.equal(h.win.KeyLabTerminal.taskRunning("web1"), false, "açık ekran başka eylemi bekletmez");
  await h.click("#con-x"); assert.equal(shown(h), false); assert.deepEqual(paths(h, "/api/term/close").map(c => c.body.id), ["k1"]); assert.equal(h.$("#term-dock .term-chip"), null);
  assert.deepEqual(h.errors, []); h.close();
});

test("kurulumda yes düğmesi; VM kapanınca söylenir ve yeniden bağlanılır", async () => {
  const h = await open(); await press(h, "105"); await live(h);
  assert.equal(h.$("#con-yes").hidden, false); await h.click("#con-yes"); assert.deepEqual(h.rfb[0].keys.map(k => k[1]), ["KeyY", "KeyE", "KeyS", "Enter"]);
  h.push(null); await h.settle(); assert.match(txt(h.$("#con-state")), /VM kapanmış olabilir/); assert.ok(shown(h)); assert.equal(h.$("#con-yes").disabled, true); assert.equal(h.$("#con-again").hidden, false);
  await h.click("#con-again"); await h.settle(); await live(h); assert.equal(h.rfb.length, 2); assert.equal(txt(h.$("#con-state")), "bağlı"); assert.equal(h.$("#con-yes").hidden, false);
  await h.click("#con-max"); assert.equal(h.$("#con-max").getAttribute("aria-pressed"), "true"); await h.click("#con-x"); assert.deepEqual(h.errors, []); h.close();
});

test("kasada parola yoksa terminal sorar, ekran gelince küçülür; açılamayan ekranın nedeni yazar", async () => {
  const h = await open({ vault: false }); await press(h, "103"); assert.equal(termShown(h), false, "ekran geldi"); assert.ok(h.$("#term-dock .term-chip"));
  await h.click("#term-dock .term-chip-x"); assert.match(txt(h.$("#con-state")), /Ekran kapatıldı/); h.close();
  const g = await open({ vault: false, stream: { status: 502 } }); await press(g, "103"); assert.ok(termShown(g), "neden terminalde"); assert.match(txt(g.$("#con-state")), /nedeni terminalde/); assert.equal(g.rfb.length, 0); assert.equal(paths(g, "/api/term/close").length, 0); g.close();
  const k = await open({ task: { status: 409, body: "okuma yok" } }); await press(k, "103"); assert.match(txt(k.$("#con-state")), /okuma yok/); k.close();
});

test("parola beklenirken boş ekran gösterilmez; terminal kapatılırsa nedeni söylenir", async () => {
  let go; const h = await open({ vault: false, stream: { hold: new Promise(r => { go = r; }) } }); await press(h, "103");
  assert.ok(termShown(h)); assert.equal(shown(h), false); go(); await h.settle(); await h.settle(); assert.equal(termShown(h), false); assert.ok(shown(h)); await h.click("#con-x"); h.close();
  const g = await open({ vault: false, stream: { hold: new Promise(() => {}) } }); await press(g, "103"); await g.click("#term-tabs .term-chip-x");
  assert.equal(shown(g), false); assert.match(txt(g.$("#toast")), /sudo parolasını terminale yazın/); assert.deepEqual(g.errors, []); g.close();
});

test("container konsolu gömülü terminalde açılır", async () => {
  const h = await open(); await press(h, "102"); assert.ok(termShown(h)); assert.equal(shown(h), false);
  const b = paths(h, "/api/term/open")[0].body; assert.deepEqual([b.server, b.ct], ["web1", "102"]); assert.equal(txt(h.$("#term-title")), ">_ CT dns"); assert.match(txt(h.$("#toast")), /Ctrl\+a/); assert.equal(h.$("#term-note").hidden, true, "ipucu hata kutusunda çıkmaz"); assert.deepEqual(h.errors, []); h.close();
});

test("İngilizce: pencerede Türkçe kalmaz", async () => {
  const left = [], scan = h => { h.win.KeyLabI18n.translateTree(); const t = h.$("#conmodal").textContent + [...h.$$("#conmodal [title]")].map(e => e.title).join(" ") + h.$("#toast").textContent; if (/[çğışöüÇĞİŞÖÜ]|\b(yaz|ekran|kapat|konsol)\b/i.test(t)) left.push(t); };
  const h = await open({ lang: "en" }); scan(h); await press(h, "105"); await live(h); scan(h); h.push(null); await h.settle(); scan(h); await h.click("#con-x"); await press(h, "102"); scan(h); h.close();
  const g = await open({ lang: "en", stream: { status: 502 } }); await press(g, "103"); scan(g); g.close(); assert.deepEqual(left, []);
});
