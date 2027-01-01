/* KeyLab — Proxmox sunucusunun "Sanal makineler" sekmesi: VM listesi, "Yeni VM" formu (bölüm boyutlarıyla), kurulumu tamamlama ve kurulan VM'i
   sunucu listesine ekleme. Veri linux-hardening `vm_*` eylemlerinin son okumasıdır; sekme açılınca sunucuya bağlanılmaz. Değerler sunucudan ve
   VM'lerin içinden gelir: hepsi kaçışlanır. Asıl denetim pakettedir. Yeni VM'in parolası yalnız terminalde sorulur, buraya hiç gelmez.
   Testler: go/webtest/vms.test.js */
import { $, $$, esc, json, ago, toast } from "../lib/util.js";
import { appState } from "../state.js";

export const VMS_TAB = "vm";
const PKG = "linux-hardening", READ = "vm_status", CREATE = "vm_create", FINISH = "vm_finish";
const SPEC = "hardening_vm_spec", KEY = "hardening_vm_key", ID = "hardening_vm_id";
const KEYTASK = "vm_key", NEWKEY = "yeni"; // anahtar listesindeki "yeni üret" seçeneği
const NAME = /^[a-z]([a-z0-9-]{0,38}[a-z0-9])?$/, USER = /^[a-z][a-z0-9_-]{0,31}$/;
const MIN_MEMORY = 2, MIN_DISK = 60; // GB; paketteki denetimle aynı
const FIXED = 3; // EFI 1 GB + /boot 2 GB
export const PARTS = [["root", "/", 10], ["var", "/var", 8], ["log", "/var/log", 1], ["audit", "/var/log/audit", 1], ["vartmp", "/var/tmp", 1], ["home", "/home", 1], ["swap", "swap", 1]];

// önerilen boyutlar (GB). Docker: imajlar ve veriler /var altında durur, en büyük pay onundur. Normal sunucu: kök ve /home geniştir.
export function propose(type, disk) {
  const free = Math.floor(disk / 16), p = { log: 5, audit: 3, vartmp: 2, swap: 2 };
  if (type === "docker") { p.root = disk < 80 ? 15 : 20; p.home = 5; p.var = disk - 20 - p.root - free; }
  else { p.var = 10; const rest = disk - FIXED - 12 - p.var - free; p.root = Math.ceil(rest * 0.6); p.home = rest - p.root; }
  return p;
}
export const freeOf = (disk, p) => disk - FIXED - PARTS.reduce((n, [k]) => n + (Number(p[k]) || 0), 0);

export const hasVms = (s, pkgs) => s.valid && (s.platform === "proxmox-host" || s.os === "proxmox") && pkgs.some(p => p.id === PKG);

const STAGE = {
  kuruluyor: ["info", "kuruluyor", "Proxmox ekranında bu VM'in Console sayfasını açın. \"Continue with autoinstall?\" sorusu duruyorsa yes yazıp Enter'a basın. Kurulum bitince VM kendini kapatır; o zaman \"Sunucudan oku\" deyin."],
  tamamla: ["warn", "tamamlanmayı bekliyor", "Kurulum bitti gibi görünüyor. \"Kurulumu tamamla\" VM'i açar, kurulduğunu doğrular ve kurulum ISO'larını çıkarır."],
  hazir: ["ok", "kuruldu", ""],
};
const CHECK = { bolumler: "Bölümler", ssh_parola: "SSH yalnız anahtarla", servisler: "Servisler" };
const RESULT = { tamam: ["ok", "✔"], sorun: ["warn", "⚠"], okunamadi: ["plain", "okunamadı"] };

// VM adı → KeyLab sunucu adı (küçük harfle başlar; tire yerine alt çizgi)
export const serverName = vm => { const n = vm.toLowerCase().replace(/[^a-z0-9]+/g, "_").replace(/^_+|_+$/g, ""); return (/^[a-z]/.test(n) ? n : "vm_" + n).slice(0, 40); };

// hooks: { openAction(sunucu, paket, eylem), openTask(sunucu, görev, ipucu, ek), openServer(ad), load() }  →  { render(kutu, sunucu) }
export function initVms(hooks) {
  let box = null, srv = "", data = null, form = null, busy = false, turn = 0, making = ""; // making: anahtarı üretilen VM'in adı

  const known = v => (appState.home.servers || []).find(s => v.ip && s.host === v.ip);
  const badge = (cls, text) => `<span class="badge ${cls}">${text}</span>`;

  function rowHtml(v, can) {
    const st = STAGE[v.stage], have = known(v), key = data.keys.find(k => k.fp === v.key);
    const about = [`<span class="mono">${esc(v.id)}</span>`, v.running ? "<span>çalışıyor</span>" : "<span>kapalı</span>", v.ip ? `<code>${esc(v.ip)}</code>` : ""].filter(Boolean).join(" · ");
    const add = v.stage === "hazir" && v.ip && v.user && !have;
    return `<li data-vm="${esc(v.id)}"><span class="fw-info"><b><code>${esc(v.name)}</code></b> ${st ? badge(st[0], st[1]) : ""}<br><span class="small muted">${about}</span></span>
      ${can && v.stage === "tamamla" ? `<button type="button" class="btn sm primary" data-vmfinish="${esc(v.id)}">Kurulumu tamamla</button>` : ""}
      ${add && key ? `<button type="button" class="btn sm primary" data-vmadd="${esc(v.id)}">KeyLab'a ekle</button>` : ""}${have ? `<button type="button" class="btn sm" data-vmopen="${esc(have.name)}">Sunucuyu aç</button>` : ""}
      ${st && (st[2] || v.checks.length || v.hostKey) ? `<div class="acc-detail">${st[2] ? `<div class="small muted">${st[2]}</div>` : ""}
        ${v.checks.length ? `<div class="set-badges">${v.checks.map(c => `<span class="badge ${RESULT[c.result][0]}"${c.text ? ` title="${esc(c.text)}"` : ""}><span>${CHECK[c.id]}</span> <span>${RESULT[c.result][1]}</span></span>`).join("")}</div>` : ""}
        ${v.checks.filter(c => c.result === "sorun" && c.text).map(c => `<div class="small set-warn"><span>${CHECK[c.id]}:</span> <code>${esc(c.text)}</code></div>`).join("")}
        ${v.hostKey ? `<div class="small muted"><span>Sunucu anahtarı (ilk bağlantıda bununla karşılaştırın):</span> <code>${esc(v.hostKey)}</code></div>` : ""}
        ${add && !key ? '<div class="small set-warn">VM\'e konan SSH anahtarı bu bilgisayarda bulunamadı. Sunucuyu "Sunucu ekle" sayfasından ekleyip anahtarını seçin.</div>' : ""}</div>` : ""}</li>`;
  }

  const opt = (v, text, on) => `<option value="${esc(v)}"${on ? " selected" : ""}>${esc(text)}</option>`;
  const field = (label, inner, cls = "") => `<label${cls ? ` class="${cls}"` : ""}><span class="small muted">${label}</span>${inner}</label>`;
  const num = (k, min, max) => `<input type="number" data-vmf="${k}" value="${esc(form[k])}" min="${min}" max="${max}" step="1" inputmode="numeric">`;

  function formHtml(w) {
    return `<form class="fw-form" data-vmform novalidate autocomplete="off"><b class="fw-wide">Yeni VM</b>
      ${field("Kullanım", `<select data-vmf="type">${opt("docker", "Docker", form.type === "docker")}${opt("sunucu", "Normal sunucu", form.type === "sunucu")}</select>`)}
      ${field("VM adı", `<input type="text" data-vmf="name" value="${esc(form.name)}" maxlength="40" placeholder="web1" autocapitalize="off" spellcheck="false">`)}
      ${field("Kullanıcı adı", `<input type="text" data-vmf="user" value="${esc(form.user)}" maxlength="32" autocapitalize="off" spellcheck="false">`)}
      ${field("İşlemci çekirdeği", num("cores", 1, w.cores || 512))}
      ${field("Bellek (GB)", num("memory", MIN_MEMORY, w.memory || 4096))}
      ${field("Disk (GB)", num("disk", MIN_DISK, 2000))}
      ${field("Depo", `<select data-vmf="store">${w.stores.map(s => opt(s.name, `${s.name} · ${s.free} GB`, s.name === form.store)).join("")}</select>`)}
      ${field("Ağ", `<select data-vmf="bridge">${w.bridges.map(b => opt(b, b, b === form.bridge)).join("")}</select>`)}
      ${field("Ubuntu ISO'su", `<select data-vmf="iso">${w.isos.map(i => opt(i, i, i === form.iso)).join("")}</select>`, "fw-wide")}
      ${field("SSH anahtarı (VM'e yalnız bununla girilir)", `<select data-vmf="key">${data.keys.map(k => opt(k.fp, `${k.path} · ${k.type}`, k.fp === form.key)).join("")}${opt(NEWKEY, "Bu VM için yeni anahtar üret", form.key === NEWKEY)}</select>`, "fw-wide")}
      <div class="fw-wide vm-parts"><div class="set-fhead"><b>Bölümler (GB)</b><span class="grow"></span><button type="button" class="linkbtn" data-vmreset>Önerilene dön</button></div>
        <div class="fw-form">${PARTS.map(([k, path, min]) => `<label><span class="small muted"><code>${path}</code></span><input type="number" data-vmp="${k}" value="${esc(form.parts[k])}" min="${min}" step="1" inputmode="numeric"></label>`).join("")}</div>
        <div class="small muted"><code>/boot/efi</code> 1 · <code>/boot</code> 2 · <span>boş kalan:</span> <b data-vmfree></b></div></div>
      <div class="small muted fw-wide">Yeni VM'in parolası terminalde sorulur. Kurulum başlayınca Proxmox konsolunda bir kez yes yazmanız gerekir. Docker ve sertleştirme kendiliğinden kurulmaz.</div>
      <div class="app-btns fw-wide"><button type="submit" class="btn sm primary" data-vmsave>Kur</button><button type="button" class="btn sm" data-vmcancel>Vazgeç</button></div></form>`;
  }

  // Yeni VM'i engelleyen her şey; boşsa açılabilir
  function blockers(w) {
    const big = w.stores.reduce((a, b) => (a && a.free >= b.free ? a : b), null), have = t => ` <span>Bu sunucuda olan:</span> <b>${t}</b>`;
    return [
      !w.kvm && "Bu Proxmox'ta donanım sanallaştırması (KVM) kapalı. Proxmox'un kendisi bir VM ise dış tarafta iç içe sanallaştırmayı açın.",
      w.cluster && "Bu Proxmox bir kümenin parçası; yeni VM yalnız tek sunuculu Proxmox'ta açılır.",
      w.memory > 0 && w.memory < MIN_MEMORY && `<span>Bellek yetmiyor: yeni VM'e en az 2 GB gerekir.</span>${have(`${esc(w.memory)} GB`)}`,
      !big ? "VM diski tutabilen etkin depo yok." : big.free < MIN_DISK + 1 && `<span>Depoda yer yetmiyor: en küçük VM için 61 GB boş yer gerekir.</span>${have(`${esc(big.name)} · ${esc(big.free)} GB`)}`,
      !w.isos.length && "Ubuntu Server ISO'su yok. Proxmox ekranında local > ISO Images > Download from URL ile Ubuntu live-server amd64 ISO'sunu ekleyin, sonra \"Sunucudan oku\" deyin.",
      !w.bridges.length && "Ağ köprüsü yok.",
      !w.next && "Boş VM numarası okunamadı.",
    ].filter(Boolean);
  }

  function paint() {
    const w = data.vms, ready = data.action === "ready", can = ready && !!w, warn = t => `<div class="small set-warn">${t}</div>`;
    const why = data.action === "missing" ? "Kurulu linux-hardening sürümü sanal makineleri tanımıyor; Paketler sayfasından yeni sürüme geçin."
      : data.action === "blocked" ? "Bu sunucuda okunamaz: yapılandırma geçersiz ya da Hardening ayarlarında platform Proxmox değil." : "";
    const stop = can ? blockers(w) : [];
    if (!can || stop.length) form = null;
    const mine = w ? w.vms.filter(v => v.stage !== "yabanci") : [], other = w ? w.vms.filter(v => v.stage === "yabanci") : [];
    box.innerHTML = `<section class="card"><div class="card-head"><h2>Sanal makineler</h2><div class="spacer"></div>${w ? `<span class="small muted"><span>okundu:</span> ${esc(ago(new Date(w.read * 1000).toISOString()))}</span>` : badge("plain", "okunmadı")}
        ${ready ? `<button type="button" class="btn sm" data-vmread>Sunucudan oku</button>` : ""}${can && !form ? `<button type="button" class="btn sm primary" data-vmnew${stop.length ? ' disabled aria-describedby="vm-stop"' : ""}>+ Yeni VM</button>` : ""}</div>
      <div class="card-body">${why ? warn(why) : ""}${data.error ? warn(`<span>Son okuma açılamadı:</span> ${esc(data.error)}`) : ""}${stop.length ? `<div class="small set-warn" id="vm-stop"><b>Yeni VM şu an açılamaz:</b><ul class="vm-stop">${stop.map(t => `<li>${t}</li>`).join("")}</ul></div>` : ""}
        ${ready && !w ? '<div class="small muted">Yeni VM açmak için önce "Sunucudan oku" deyin: depolar, ağ ve ISO\'lar okunur, hiçbir şey değişmez.</div>' : ""}
        ${form ? formHtml(w) : ""}<div class="small set-warn" data-vmmsg role="status"></div>
        ${mine.length ? `<ul class="ban-list">${mine.map(v => rowHtml(v, can)).join("")}</ul>` : ""}
        ${other.length ? `<details class="set-adv"><summary><b>Diğer VM'ler</b> ${badge("plain", other.length)}</summary><div class="small muted">Bunları KeyLab açmadı; yalnız gösterilir.</div><ul class="ban-list">${other.map(v => rowHtml(v, false)).join("")}</ul></details>` : ""}
        ${w && !w.vms.length ? '<div class="small muted">Bu Proxmox\'ta sanal makine yok.</div>' : ""}${w && w.cut ? warn("Liste çok uzun: yalnız bir bölümü gösteriliyor.") : ""}</div></section>`;
    paintFree();
  }

  const say = t => { const m = box && $("[data-vmmsg]", box); if (m) m.textContent = t; };
  const whole = v => /^[1-9][0-9]{0,5}$/.test(String(v).trim());

  function paintFree() {
    const el = box && $("[data-vmfree]", box);
    if (!el || !form) return;
    const n = freeOf(Number(form.disk) || 0, form.parts);
    el.textContent = String(n); el.classList.toggle("set-warn", n < 1);
  }

  // formdaki ilk hata; yoksa boş
  function problem(w) {
    if (!NAME.test(form.name.trim())) return "VM adı küçük harfle başlamalı; küçük harf, rakam ve - kullanılabilir (en çok 40).";
    if (w.vms.some(v => v.name === form.name.trim())) return "Bu adda bir VM zaten var.";
    if (!USER.test(form.user.trim()) || ["root", "admin"].includes(form.user.trim())) return "Kullanıcı adı küçük harfle başlamalı; root ve admin kullanılamaz.";
    if (![form.cores, form.memory, form.disk, ...PARTS.map(([k]) => form.parts[k])].every(whole)) return "Sayılar pozitif tam sayı olmalı.";
    if (w.cores && Number(form.cores) > w.cores) return "Bu sunucuda o kadar işlemci çekirdeği yok.";
    if (Number(form.memory) < 2) return "Ubuntu kurulumu için en az 2 GB bellek gerekir.";
    if (w.memory && Number(form.memory) > w.memory) return "Bu sunucuda o kadar bellek yok.";
    if (Number(form.disk) < 60 || Number(form.disk) > 2000) return "Disk 60 ile 2000 GB arasında olmalı.";
    if (w.stores.find(s => s.name === form.store).free < Number(form.disk) + 1) return "Seçilen depoda bu disk için yer yok.";
    const small = PARTS.find(([k, , min]) => Number(form.parts[k]) < min);
    if (small) return `${small[1]}: en az ${small[2]} GB`;
    return freeOf(Number(form.disk), form.parts) < 1 ? "Bölümler diske sığmıyor: en az 1 GB boş kalmalı." : "";
  }

  async function mount() {
    const mine = ++turn;
    if (!box.innerHTML) box.innerHTML = '<div class="small muted">yükleniyor…</div>';
    try { const d = await json("/api/vms?server=" + encodeURIComponent(srv)); if (mine !== turn) return; data = d; }
    catch (e) { if (mine === turn && box) box.innerHTML = `<div class="small set-warn"><span>Yüklenemedi:</span> ${esc(e.message)}</div>`; return; }
    paint();
  }

  function render(el, server) {
    if (server === srv && data && box && el.contains(box)) return form ? undefined : mount(); // sayfa yeniden çizilirken yazılan form ve imleç yerinde kalır
    if (server !== srv) { form = null; data = null; making = ""; }
    el.innerHTML = '<div id="srv-vms"></div>';
    box = $("#srv-vms", el); srv = server; busy = false;
    return mount();
  }

  const setVar = (server, name, value) => json("/api/vars", { server, package: PKG, name, value, action: value ? "set" : "unset", ack: false });

  // eylemin değişkenleri yazılır, sonra eylem açılır; biri yazılamazsa eylem açılmaz. İsteğin kendisi en son yazılır.
  async function start(action, vars) {
    if (busy) return;
    busy = true;
    const mine = srv;
    try {
      for (const [name, value] of vars) await setVar(mine, name, value);
      if (mine === srv) hooks.openAction(mine, PKG, action);
    } catch (e) { say("✖ " + e.message); }
    finally { busy = false; }
  }

  const keyOf = vm => data.keys.find(k => k.path.endsWith("/id_ed25519_vm_" + vm));
  // önce anahtar üretilir (passphrase'i terminalde sorulur); görev başarıyla bitince kurulum kendiliğinden sürer
  async function makeKey(vm) {
    if (keyOf(vm)) return say("Bu VM adı için anahtar zaten var: listeden onu seçin ya da başka ad verin.");
    if (busy) return;
    busy = true;
    const mine = srv;
    try { if (await hooks.openTask(mine, KEYTASK, "yeni VM'in SSH anahtarı üretiliyor; passphrase'ini terminalde belirleyin", { key: vm }) && mine === srv) making = vm; }
    finally { busy = false; }
  }
  async function keyDone(code) {
    const vm = making;
    making = "";
    if (!vm || !form) return;
    if (code !== 0) return say("Anahtar üretilmedi, VM açılmadı.");
    await mount();
    const key = form && data.vms && keyOf(vm);
    if (!key) return say("Üretilen anahtar okunamadı, VM açılmadı.");
    form.key = key.fp;
    paint();
    if (form.name.trim() === vm) save();
  }

  function save() {
    const w = data.vms, bad = problem(w), key = data.keys.find(k => k.fp === form.key);
    say(bad);
    if (bad) return undefined;
    if (form.key === NEWKEY) return makeKey(form.name.trim());
    if (!key) return undefined;
    const spec = { no: w.next, ad: form.name.trim(), kullanici: form.user.trim(), tur: form.type, cekirdek: form.cores, bellek: form.memory, disk: form.disk, depo: form.store, iso: form.iso, ag: form.bridge, ...Object.fromEntries(PARTS.map(([k]) => [k, form.parts[k]])) };
    return start(CREATE, [[SPEC, ""], [KEY, key.public], [SPEC, Object.entries(spec).map(([k, v]) => `${k}=${String(v).trim()}`).join(" ")]]);
  }

  async function add(id) {
    const v = data.vms.vms.find(x => x.id === id), key = v && data.keys.find(k => k.fp === v.key);
    if (!key || busy) return;
    busy = true;
    const taken = new Set((appState.home.servers || []).map(s => s.name)), base = serverName(v.name);
    let name = base;
    for (let i = 2; taken.has(name); i++) name = `${base.slice(0, 36)}_${i}`;
    try {
      await json("/api/server-create", { name, host: v.ip, user: v.user, port: "22", os: "", key: key.path });
      toast("Sunucu eklendi");
      await hooks.load();
      hooks.openServer(name);
    } catch (e) { say("✖ " + e.message); }
    finally { busy = false; }
  }

  function edit(e) {
    const d = e.target.dataset;
    if (!form || !d || !box || !box.contains(e.target)) return;
    if (d.vmp) form.parts[d.vmp] = e.target.value;
    else if (d.vmf) {
      form[d.vmf] = e.target.value;
      if (d.vmf === "type" || d.vmf === "disk") suggest();
    } else return;
    paintFree();
  }
  function suggest() {
    const n = Number(form.disk);
    if (!whole(form.disk) || n < 60 || n > 2000) return;
    form.parts = propose(form.type, n);
    $$("[data-vmp]", box).forEach(i => { i.value = form.parts[i.dataset.vmp]; });
  }
  document.addEventListener("input", edit);
  document.addEventListener("change", e => { if (e.target.tagName === "SELECT") edit(e); });
  document.addEventListener("submit", e => { if (box && box.contains(e.target) && e.target.matches("[data-vmform]")) { e.preventDefault(); save(); } });
  document.addEventListener("click", e => {
    if (!box || !box.isConnected || !box.contains(e.target)) return;
    const hit = n => e.target.closest(`[data-${n}]`);
    if (hit("vmread")) return void hooks.openAction(srv, PKG, READ);
    if (hit("vmfinish")) return void start(FINISH, [[ID, hit("vmfinish").dataset.vmfinish]]);
    if (hit("vmadd")) return void add(hit("vmadd").dataset.vmadd);
    if (hit("vmopen")) return void hooks.openServer(hit("vmopen").dataset.vmopen);
    if (hit("vmreset")) { suggest(); return paintFree(); }
    if (hit("vmcancel")) { form = null; return paint(); }
    if (!hit("vmnew") || hit("vmnew").disabled) return;
    const w = data.vms, big = [...w.stores].sort((a, b) => b.free - a.free)[0], disk = Math.min(80, big.free - 1);
    form = { type: "docker", name: "", user: "yonetici", cores: Math.min(2, w.cores || 2), memory: Math.max(2, Math.min(4, w.memory || 4)), disk, store: big.name, bridge: w.bridges.includes("vmbr0") ? "vmbr0" : w.bridges[0], iso: w.isos[0], key: data.keys.length ? data.keys[0].fp : NEWKEY, parts: propose("docker", disk) };
    paint(); $('[data-vmf="name"]', box).focus();
  });
  window.addEventListener("keylab:taskexit", e => {
    const d = e.detail || {};
    if (!d.pkg && d.action === KEYTASK && d.server === srv && box && box.isConnected) return void keyDone(d.code);
    if (d.pkg !== PKG || ![READ, CREATE, FINISH].includes(d.action)) return;
    if (d.action !== READ) (d.action === CREATE ? [SPEC, KEY] : [ID]).forEach(n => setVar(d.server, n, "").catch(() => { /* yalnız bu eylem okur; sonraki istek yeniden yazar */ }));
    if (d.server !== srv) return;
    if (d.action === CREATE && d.code === 0) form = null; // hata olursa yazılanlar formda kalır
    if (box && box.isConnected) mount();
  });

  return { render };
}
