/* KeyLab — Evidence adaptörü. Evidence (ayrı, isteğe bağlı uygulama) açıksa üst çubukta "Hata bildir" düğmesi görünür;
   düğme ya da ⌃⌥B, KeyLab'ın içeriden bağlamını (açık sayfa, sunucu adı, sekme, son konsol hataları ve başarısız istekler)
   arka uca (/api/evidence/report) gönderir; arka uç sürümü ekleyip Evidence'a iletir, Evidence bölge seçtirip formu açar.
   Toplayıcılar (konsol hataları, başarısız fetch'ler) modül yüklenince kurulur ve yalnız son 30 kaydı bellekte tutar;
   hiçbir şey kendiliğinden gönderilmez. İstek gövdeleri, başlıklar ve sorgu dizeleri tutulmaz. */
import { $, api, toast } from "../lib/util.js";
import { appState } from "../state.js";

const MAX = 30;
export const evidenceBuffers = { console: [], requests: [] };

const clock = () => new Date().toTimeString().slice(0, 8);
const push = (buf, line) => { buf.push(String(line).slice(0, 300)); if (buf.length > MAX) buf.shift(); };
const short = f => String(f || "").split("/").slice(-1)[0];

function fmt(v) {
  if (v instanceof Error) return `${v.name}: ${v.message}`;
  if (typeof v === "string") return v;
  try { return JSON.stringify(v).slice(0, 200); } catch { return String(v); }
}

// pathOf: istek adresinin yalnız yolu (sorgu dizesi ve kök atılır).
function pathOf(input) {
  try { return new URL(typeof input === "string" ? input : input.url, location.href).pathname; } catch { return "?"; }
}

// installCollectors: konsol hatalarını ve başarısız istekleri halka tampona yazar (bir kez kurulur).
export function installCollectors(win = window) {
  if (win.__keylabEvidence) return;
  win.__keylabEvidence = true;
  const err = win.console.error.bind(win.console);
  win.console.error = (...a) => { push(evidenceBuffers.console, `${clock()} ${a.map(fmt).join(" ")}`); err(...a); };
  win.addEventListener("error", e => push(evidenceBuffers.console, `${clock()} ${e.message} (${short(e.filename)}:${e.lineno})`));
  win.addEventListener("unhandledrejection", e => push(evidenceBuffers.console, `${clock()} yakalanmamış: ${fmt(e.reason)}`));
  if (typeof win.fetch !== "function") return;
  const orig = win.fetch.bind(win);
  win.fetch = async (input, init) => {
    const t0 = performance.now(), method = (init && init.method) || "GET", path = pathOf(input);
    try {
      const r = await orig(input, init);
      if (!r.ok && !path.startsWith("/api/evidence")) push(evidenceBuffers.requests, `${clock()} ${method} ${path} → ${r.status} (${Math.round(performance.now() - t0)} ms)`);
      return r;
    } catch (e) {
      push(evidenceBuffers.requests, `${clock()} ${method} ${path} → ağ hatası: ${e.message}`);
      throw e;
    }
  };
}

installCollectors();

// evidenceReport: arka uca giden bağlam (sunucu adresi/kullanıcı değil, yalnız sunucu adı).
export function evidenceReport() {
  return {
    view: appState.view, server: appState.srvName || "", tab: appState.srvTab || "", url: location.href,
    viewport: `${innerWidth}×${innerHeight}`, console: [...evidenceBuffers.console], requests: [...evidenceBuffers.requests],
  };
}

export function initEvidence() {
  const btn = $("#evidence-btn");
  let lastCheck = 0;
  async function check() {
    if (Date.now() - lastCheck < 10000) return;
    lastCheck = Date.now();
    try { btn.hidden = !(await (await api("/api/evidence")).json()).available; } catch { btn.hidden = true; }
  }
  async function report() {
    if (btn.hidden) return;
    try {
      await api("/api/evidence/report", evidenceReport());
      toast("Evidence: bölgeyi seçin, sonra formu tamamlayın");
    } catch (e) { toast(e.message); }
  }
  btn.addEventListener("click", report);
  document.addEventListener("keydown", e => {
    if (e.code === "KeyB" && e.ctrlKey && e.altKey && !e.metaKey && !e.shiftKey) { e.preventDefault(); report(); }
  });
  window.addEventListener("focus", check);
  check();
  return { check, report };
}
