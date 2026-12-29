// SSH girişi penceresindeki SSH anahtarı bölümü (js/ui/sshkey.js) ve Özet'teki giriş düğmesi
import test from "node:test";
import assert from "node:assert/strict";
import { boot, fixture } from "./harness.js";

const txt = el => el.textContent.replace(/\s+/g, " ").trim();
const tasks = h => h.calls.filter(c => c.path === "/api/term/task").map(c => c.body);
const K = (path, type = "ED25519") => ({ path, type, fp: "SHA256:" + path, weak: false });
const state = x => ({ name: "web1", current: K("~/a/id_ed25519_web1"), exists: true, external: false, tested: true, portable: false, keys: [K("~/.ssh/<b>is</b>"), K("~/.ssh/eski", "RSA 4096")], ...x });
async function open(x, hash = "#s=web1&p=linux-hardening") {
  let n = 0;
  const h = await boot({ hash, overrides: { "/api/firewall": { server: "web1", firewall: null, action: "ready" },
    "/api/server": u => { const d = fixture("server-" + u.searchParams.get("name")), p = d.packages.find(q => q.id === "linux-hardening"); d.server.up = true;
      p.settingCards = [{ id: "ssh", label: "SSH girişi", icon: "🔑", description: "" }, { id: "duvar", label: "Duvar", icon: "🧱", description: "" }];
      p.settings = ["ssh", "duvar"].map(c => ({ id: "x" + c, card: c, label: c, var: "h_" + c, applyVia: ["apply"], desired: ["1"], actual: [], status: "unreadable" })); return d; },
    "/api/vars": () => ({ vars: ["h_ssh", "h_duvar"].map(name => ({ name, type: "int", default: "3", value: "", set: false })) }),
    "/api/server-key": () => { n++; return typeof x === "function" ? x(n) : state(x); },
    "/api/term/task": { id: "k1", kind: "task", title: "x" }, "/api/term/close": { ok: true }, "/api/term/resize": { ok: true }, "/api/term/input": { ok: true },
  } });
  return h;
}

test("anahtar bölümü: şimdiki anahtar, denendi rozeti, kaçışlı seçenekler; yalnız SSH girişi kartında", async () => {
  const h = await open({}); await h.click('[data-setopen="ssh"]');
  const b = h.$("#set-key"); assert.match(txt(b), /✔ giriş denendi/); assert.match(txt(b), /~\/a\/id_ed25519_web1/); assert.match(txt(b), /SHA256:/);
  assert.equal(b, h.$("#set-body").firstElementChild, "ayarların üstünde"); assert.doesNotMatch(txt(b), /dışarıda kalabilirsiniz|USB'de değil/);
  assert.equal(b.querySelector("select b"), null); assert.equal(b.querySelector("option").value, "~/.ssh/<b>is</b>"); assert.match(txt(b.querySelectorAll("option")[1]), /RSA 4096/);
  await h.click("#set-x"); await h.click('[data-setopen="duvar"]'); assert.equal(h.$("#set-key"), null); assert.deepEqual(h.errors, []); h.close();
});

test("anahtar bölümü: denenmemiş anahtarda parola girişi uyarısı; USB'de dış anahtar notu; anahtar yoksa seçim açık gelir", async () => {
  const h = await open({ tested: false, external: true, portable: true }); await h.click('[data-setopen="ssh"]');
  assert.match(txt(h.$("#set-key")), /giriş denenmedi.*Parola girişini kapatmadan önce/); assert.match(txt(h.$("#set-key")), /USB'de değil/); assert.equal(h.$("#set-key .key-change").open, false); h.close();
  const n = await open({ exists: false, tested: false, keys: [] }); await n.click('[data-setopen="ssh"]');
  assert.match(txt(n.$("#set-key")), /anahtar yok/); assert.equal(n.$("[data-keytest]"), null); assert.equal(n.$(".key-change").open, true); assert.equal(n.$("[data-keypath]").hidden, false);
  await n.click("[data-keyuse]"); assert.deepEqual(tasks(n), []); assert.match(txt(n.$("[data-keymsg]")), /yolunu yazın/); n.close();
});

test("anahtar bölümü: dene, seçilene geç, başka dosya ve yeni üret doğru görevi açar", async () => {
  const want = [["[data-keytest]", "key_test", undefined], ["[data-keyuse]", "key_use", "~/.ssh/<b>is</b>"], ["[data-keynew]", "key_new", undefined]];
  for (const [sel, task, key] of want) { const h = await open({}); await h.click('[data-setopen="ssh"]'); await h.click(sel); assert.deepEqual(tasks(h).map(t => [t.server, t.task, t.key]), [["web1", task, key]]); assert.deepEqual(h.errors, []); h.close(); }
  const h = await open({}); await h.click('[data-setopen="ssh"]'); const s = h.$("[data-keysel]"), p = h.$("[data-keypath]"); assert.equal(p.hidden, true);
  s.value = s.options[s.options.length - 1].value; s.dispatchEvent(new h.win.Event("change", { bubbles: true })); assert.equal(p.hidden, false);
  p.value = " ~/baska/k "; await h.click("[data-keyuse]"); assert.equal(tasks(h)[0].key, "~/baska/k"); h.close();
});

test("anahtar bölümü: görev bitince yeniden okunur; okuma hatası bölümde kalır, ayarlar çalışır", async () => {
  const h = await open(n => state({ tested: n > 1 })); await h.click('[data-setopen="ssh"]'); assert.match(txt(h.$("#set-key")), /giriş denenmedi/);
  h.win.dispatchEvent(new h.win.CustomEvent("keylab:taskexit", { detail: { server: "web1", pkg: "", action: "key_test", code: 0 } })); await h.settle();
  assert.match(txt(h.$("#set-key")), /✔ giriş denendi/); h.close();
  const e = await open(() => { throw new Error("bozuk"); }); await e.click('[data-setopen="ssh"]'); assert.match(txt(e.$("#set-key")), /okunamadı|yükleniyor/); assert.ok(e.$('#set-body [data-var="h_ssh"]')); e.close();
});

test("Özet: SSH anahtarı satırındaki düğme aynı pencereyi açar", async () => {
  const h = await open({}, "#s=web1"), b = h.$('.prep [data-setopen="ssh"], #srv-body [data-setopen="ssh"]'); assert.ok(b); assert.match(txt(b), /Değiştir…|Var olanı kullan…/);
  b.click(); await h.settle(); assert.ok(h.$("#set-key")); h.close();
});
