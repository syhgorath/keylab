/* KeyLab — VM ekranı (#conmodal): Proxmox'taki VM'in klavye, fare ve görüntüsü. Görüntüyü noVNC çizer (vendor/novnc, yalnız pencere açılınca
   yüklenir); veri `vm_console` görevinden gelir: /api/console/stream ham akış, /api/console/input sıralı gönderim. Sudo parolası kasada yoksa
   görevin terminalinde sorulur: o sırada bu pencere açılmaz (boş ekran "gelmedi" sanılır), görüntü gelince terminalin yerini alır. Pencere kapanınca görev de biter. Testler: go/webtest/console.test.js */
import { $, toast } from "../lib/util.js";

export const TASK = "vm_console";
const H = { "X-Requested-With": "sshpocket", "Content-Type": "application/octet-stream" };
const MAXPOST = 60000;
const YES = [[0x79, "KeyY"], [0x65, "KeyE"], [0x73, "KeyS"], [0xff0d, "Enter"]];

// noVNC'nin beklediği WebSocket benzeri kanal
class Channel {
  constructor(id, body, abort) { this.binaryType = "arraybuffer"; this.protocol = ""; this.readyState = "open"; this.onopen = this.onmessage = this.onerror = this.onclose = null; this.id = id; this.body = body; this.abort = abort; this.queue = []; this.busy = false; }
  async pump() {
    const r = this.body.getReader();
    try {
      for (;;) {
        const { done, value } = await r.read();
        if (done || this.readyState !== "open") break;
        this.onmessage({ data: value.slice().buffer });
      }
    } catch { /* akış koptu ya da pencere kapandı */ }
    this.end();
  }
  send(data) { if (this.readyState !== "open") return; this.queue.push(new Uint8Array(data)); this.flush(); } // kopya: noVNC tamponunu yeniden kullanır
  async flush() {
    if (this.busy) return;
    this.busy = true;
    try {
      while (this.queue.length && this.readyState === "open") {
        const all = new Uint8Array(this.queue.reduce((n, q) => n + q.length, 0));
        let at = 0;
        for (const q of this.queue) { all.set(q, at); at += q.length; }
        this.queue = all.length > MAXPOST ? [all.slice(MAXPOST)] : [];
        const r = await fetch("/api/console/input?id=" + encodeURIComponent(this.id), { method: "POST", headers: H, body: all.slice(0, MAXPOST) });
        if (!r.ok) this.close();
      }
    } catch { this.close(); }
    this.busy = false;
  }
  end() { if (this.readyState === "closed") return; this.readyState = "closed"; if (this.onclose) this.onclose({ code: 1000, reason: "", wasClean: true }); }
  close() { this.abort.abort(); this.end(); }
}

let cur = null; // açık ekran: { server, id, name, installing, task, rfb, abort }
const term = () => window.KeyLabTerminal;
const isOpen = () => $("#conmodal").classList.contains("open"), reveal = on => $("#conmodal").classList.toggle("open", on);

function state(cls, text) { const el = $("#con-state"); el.className = "term-window-state" + (cls ? " " + cls : ""); el.textContent = text; }
function paint(live) {
  for (const b of ["con-yes", "con-cad"]) $("#" + b).disabled = !live;
  $("#con-yes").hidden = !(cur && cur.installing);
  $("#con-again").hidden = live || !!(cur && cur.opening);
}
// ekranı ve görevini bırakır; pencere açık kalır
function stop() {
  const c = cur;
  if (!c) return;
  const { rfb, task } = c;
  c.rfb = null; c.task = ""; c.opening = false;
  c.abort.abort();
  if (rfb) { try { rfb.disconnect(); } catch { /* zaten bitmiş */ } }
  if (task) term().end(task);
}
function ended(c, text) {
  if (cur !== c || c.over) return;
  c.over = true;
  stop(); state("bad", text); paint(false);
  if (!isOpen()) toast(text);
}

export async function openConsole(server, guest) {
  stop();
  const c = cur = { server, id: guest.id, name: guest.name, installing: guest.stage === "installing", opening: true, abort: new AbortController(), task: "", rfb: null, over: false };
  $("#con-title").textContent = `${guest.name} · ${server}`;
  $("#con-screen").replaceChildren();
  state("warn", "bağlanıyor…"); paint(false);
  const t = await term().openTask({ server, task: TASK, guest: guest.id }, true);
  if (cur !== c || c.over) { if (t.ok) term().end(t.id); return; }
  reveal(!t.ok || !!t.quiet);
  if (!t.ok) return ended(c, "✖ " + t.error);
  c.task = t.id;
  try {
    const [lib, res] = await Promise.all([import("../../vendor/novnc/core/rfb.js"),
      fetch("/api/console/stream?id=" + encodeURIComponent(t.id), { method: "POST", headers: H, signal: c.abort.signal })]);
    if (cur !== c || c.over) return;
    if (!res.ok) { c.task = ""; return ended(c, "Ekran açılamadı; nedeni terminalde yazar."); } // görev sekmesi nedeni göstersin diye kalır
    term().hide(t.id); reveal(true);
    const ch = new Channel(t.id, res.body, c.abort);
    const rfb = c.rfb = new lib.default($("#con-screen"), ch, { credentials: { password: res.headers.get("X-Console-Key") } });
    rfb.scaleViewport = true; rfb.background = "#000";
    rfb.addEventListener("connect", () => { if (cur !== c) return; c.opening = false; state("ok", "bağlı"); paint(true); rfb.focus(); });
    rfb.addEventListener("securityfailure", () => ended(c, "Proxmox ekran parolasını kabul etmedi."));
    rfb.addEventListener("disconnect", () => ended(c, "Ekran bağlantısı bitti. VM kapanmış olabilir."));
    ch.pump();
  } catch { ended(c, "Ekran açılamadı."); }
}

function shut() { stop(); cur = null; $("#con-screen").replaceChildren(); reveal(false); }

export function initConsole() {
  const act = (id, f) => $(id).addEventListener("click", f), live = f => () => { if (cur && cur.rfb) { f(cur.rfb); cur.rfb.focus(); } };
  act("#con-x", shut);
  act("#con-max", () => { const on = $("#con-window").classList.toggle("maximized"); $("#con-max").setAttribute("aria-pressed", String(on)); if (cur && cur.rfb) cur.rfb.focus(); });
  act("#con-cad", live(r => r.sendCtrlAltDel()));
  act("#con-yes", live(r => YES.forEach(([sym, code]) => r.sendKey(sym, code))));
  act("#con-again", () => { if (cur) openConsole(cur.server, { id: cur.id, name: cur.name, stage: cur.installing ? "installing" : "" }); });
  // görev sekmesi elle kapatıldı
  window.addEventListener("keylab:taskclosed", e => { if (e.detail.action === TASK && cur && cur.task === e.detail.id) { cur.task = ""; ended(cur, !cur.rfb ? "Terminal kapatıldığı için ekran açılmadı. Konsol'a yeniden basıp sudo parolasını terminale yazın." : "Ekran kapatıldı."); } });
}
