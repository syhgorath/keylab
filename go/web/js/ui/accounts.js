/* KeyLab — "Hesaplar ve sudo" ayar penceresinin üstündeki bölüm: sunucudaki hesaplar, SSH anahtarları, yönetici yetkisi, kilitleme ve silme.
   Veri linux-hardening `users_*` eylemlerinin son okumasıdır; pencere açılınca sunucuya bağlanılmaz. Değerler sunucudan gelir: hepsi kaçışlanır.
   Bağlanılan hesabı, onun anahtarını ve son yöneticiyi koruyan denetim pakettedir; burada yalnız düğmeler gizlenir. Testler: go/webtest/accounts.test.js */
import { $, esc, json, ago } from "../lib/util.js";

const PKG = "linux-hardening", READ = "users_status", CHANGE = "users_change";
const VARS = { op: "hardening_user_op", name: "hardening_user_name", key: "hardening_user_key", keyId: "hardening_user_key_id", sudo: "hardening_user_sudo" };
const NAME = /^[a-z][a-z0-9_-]{0,31}$/;
const KEY = /^(ssh-ed25519|ssh-rsa|ecdsa-sha2-nistp(?:256|384|521)|sk-ssh-ed25519@openssh\.com|sk-ecdsa-sha2-nistp256@openssh\.com) +([A-Za-z0-9+/]+={0,2})(?: +(.*))?$/;
const SHOWN = 12;

export const hasAccountSection = (pkg, card) => pkg === PKG && card === "hesaplar";

// yapıştırılan metin → sunucuya gidecek tek satır; geçersizse { error }. Açıklama sadeleşir: "{{ }}" gibi parçalar Ansible'a ulaşmaz.
export function keyLine(text) {
  const s = text.trim();
  if (/PRIVATE KEY/.test(s)) return { error: "Bu bir özel anahtar; onu kimseye göndermeyin. Adı .pub ile biten açık anahtarı yapıştırın." };
  const m = KEY.exec(s);
  if (!m) return { error: "SSH anahtarı 'ssh-ed25519 AAAA…' biçiminde tek satır olmalı (.pub dosyasının içeriği)." };
  const note = (m[3] || "").replace(/[^\p{L}\p{N}_.@:+ -]/gu, "").trim().slice(0, 80), line = [m[1], m[2], note].filter(Boolean).join(" ");
  return line.length > 1000 ? { error: "Bu anahtar çok uzun; ed25519 ya da en çok 4096 bit RSA kullanın." } : { key: line };
}

// hooks: { openAction(sunucu, paket, eylem) }  →  { mount(kutu, sunucu) }
export function initAccounts(hooks) {
  let box = null, srv = "", data = null, all = false, busy = false, turn = 0, open = "", form = null; // open: ayrıntısı açık hesap; form: { name: "" yeni hesap | anahtar eklenecek hesap, user, key, sudo }

  const role = a => (a.sudo === "tam" ? '<span class="badge warn">yönetici</span>' : a.sudo === "sinirli" ? '<span class="badge plain">sınırlı sudo</span>' : a.sudo === "bilinmiyor" ? '<span class="badge plain">sudo okunamadı</span>' : "");
  const btn = (op, name, label, cls = "") => `<button type="button" class="btn sm ${cls}" data-accop="${op}" data-accname="${esc(name)}">${label}</button>`;

  function keyHtml(a, k, can) {
    return `<li><span class="fw-info"><b>${k.note ? `<code>${esc(k.note)}</code>` : "<span>açıklamasız anahtar</span>"}</b> ${k.protected ? '<span class="badge plain">🔒 <span>KeyLab bununla bağlanıyor</span></span>' : ""}${k.options ? '<span class="badge plain">kısıtlı</span>' : ""}<br><span class="small muted mono">${esc(k.type)} · ${esc(k.id)}</span></span>${can && !k.protected ? `<button type="button" class="btn sm" data-accop="anahtar_sil" data-accname="${esc(a.name)}" data-acckey="${esc(k.id)}">Anahtarı sil</button>` : ""}</li>`;
  }

  function detailHtml(a, can) {
    const free = can && !a.me, notes = [];
    if (a.me) notes.push("KeyLab bu hesapla bağlanıyor: kilitlenemez, silinemez, yetkisi alınamaz.");
    else if (a.lastAdmin) notes.push("Bu, sunucudaki tek yönetici hesap: önce başka bir hesaba yetki verin.");
    if (a.sudo === "tam" && a.sudoFrom === "kural") notes.push("Yetkisi sudoers dosyasındaki bir kuraldan geliyor; buradan alınamaz.");
    if (a.keysHidden) notes.push("SSH anahtarları okunamadı.");
    if (a.locked) notes.push("Kilitli: parolayla da anahtarla da girilemez. Dosyaları yerinde duruyor.");
    const pass = !a.me && !a.locked && a.sudo === "tam" && a.password !== "var";
    return `<div class="acc-detail">${notes.map(n => `<div class="small muted">${n}</div>`).join("")}
      ${pass ? `<div class="small set-warn"><span>Parolası yok: sudo parola sorarsa yetkisini kullanamaz. Parola vermek için sunucuda:</span> <code>sudo passwd ${esc(a.name)}</code></div>` : ""}
      ${a.keys.length ? `<ul class="ban-list">${a.keys.map(k => keyHtml(a, k, can)).join("")}</ul>` : a.keysHidden ? "" : '<div class="small muted">SSH anahtarı yok.</div>'}
      ${form && form.name === a.name ? formHtml() : `<div class="app-btns">${can && !a.keysHidden ? `<button type="button" class="btn sm" data-acckeyadd>+ SSH anahtarı ekle</button>` : ""}${free && !a.locked && a.sudo !== "tam" && data.accounts.sudo ? btn("sudo_ver", a.name, "Yönetici yap") : ""}${free && !a.lastAdmin && a.sudo === "tam" && a.sudoFrom === "grup" ? btn("sudo_al", a.name, "Yetkiyi al") : ""}${free && !a.locked && !a.lastAdmin ? btn("kilitle", a.name, "Kilitle") : ""}${free && a.locked ? btn("ac", a.name, "Kilidi aç") + btn("sil", a.name, "Hesabı sil", "dangerbtn") : ""}</div>
      ${free && !a.locked && !a.lastAdmin ? '<div class="small muted">Silmek için önce kilitleyin. Kilitlemek açık oturumları da kapatır ve geri alınabilir.</div>' : ""}${free && a.locked ? '<div class="small muted">Silinen hesabın ev klasörü sunucuda kalır; yalnız root açabilir.</div>' : ""}`}</div>`;
  }

  function rowHtml(a, can) {
    const person = a.kind === "kisi", on = open === a.name;
    const about = [a.last ? `<span>son giriş:</span> ${esc(ago(new Date(a.last * 1000).toISOString()))}` : "<span>son giriş bilinmiyor</span>", a.keysHidden ? "" : `<b>${a.keys.length}</b> <span>SSH anahtarı</span>`].filter(Boolean).join(" · ");
    const marks = (a.me ? '<span class="badge plain">🔒 <span>bağlı hesap</span></span>' : "") + (a.locked ? '<span class="badge danger">kilitli</span>' : "") + (person ? "" : `<span class="badge plain">${a.kind === "root" ? "root" : "sistem"}</span>`);
    return `<li><span class="fw-info"><b class="mono"><code>${esc(a.name)}</code></b> ${person ? role(a) : ""}${marks}<br><span class="small muted">${about}</span></span>${person ? `<button type="button" class="btn sm" data-accopen="${esc(a.name)}" aria-expanded="${on}">${on ? "Kapat" : "Yönet"}</button>` : ""}${on ? detailHtml(a, can) : ""}</li>`;
  }

  const formHtml = () => `<div class="fw-form" data-accform>${form.name ? "" : `<b class="fw-wide">Yeni hesap</b><label><span class="small muted">Hesap adı</span><input type="text" data-acc="user" value="${esc(form.user)}" maxlength="32" placeholder="ayse" autocomplete="off" autocapitalize="off" spellcheck="false"></label>`}
      <label class="fw-wide"><span class="small muted">SSH açık anahtarı (.pub dosyasının içeriği)</span><textarea data-acc="key" rows="3" placeholder="ssh-ed25519 AAAA…" autocomplete="off" spellcheck="false">${esc(form.key)}</textarea></label>
      ${form.name || !data.accounts.sudo ? "" : `<label class="acc-check fw-wide"><input type="checkbox" data-acc="sudo"${form.sudo ? " checked" : ""}> <span>Yönetici olsun (sudo)</span></label>`}
      ${form.name ? "" : '<div class="small muted fw-wide">Hesaba parola konmaz; yalnız bu anahtarla girilir.</div>'}
      <div class="app-btns fw-wide"><button type="button" class="btn sm primary" data-accsave>Sunucuya yaz</button><button type="button" class="btn sm" data-acccancel>Vazgeç</button></div></div>`;

  function paint() {
    const w = data.accounts, ready = data.action === "ready", can = ready && !!w, list = w ? w.accounts : [], warn = t => `<div class="small set-warn">${t}</div>`;
    const why = data.action === "missing" ? "Kurulu linux-hardening sürümü hesapları okuyamıyor; Paketler sayfasından yeni sürüme geçin."
      : data.action === "blocked" ? "Bu sunucuda okunamaz: yapılandırma geçersiz ya da sistem desteklenmiyor." : "";
    if (!can) form = null;
    if (!list.some(a => a.name === open)) { open = ""; if (form && form.name) form = null; }
    box.innerHTML = `<div class="set-fhead"><span class="set-name">Sunucudaki hesaplar</span>${w ? `<span class="badge plain">${list.filter(a => a.kind === "kisi").length}</span>` : ""}<span class="grow"></span>${w ? "" : '<span class="badge plain">okunmadı</span>'}</div>
      ${why ? warn(why) : ""}${data.error ? warn(`<span>Son okuma açılamadı:</span> ${esc(data.error)}`) : ""}
      ${w && w.twoStep ? warn("Bu sunucuda iki adımlı giriş açık: yeni hesap doğrulama kodunu kaydetmeden SSH ile giremez.") : ""}
      ${w && w.limited ? warn("SSH yalnız izin verilen hesapları kabul ediyor (AllowUsers ya da AllowGroups): yeni hesabı SSH girişi ayarlarına da ekleyin.") : ""}
      ${w ? `<ul class="ban-list">${(all ? list : list.slice(0, SHOWN)).map(a => rowHtml(a, can)).join("")}</ul>` : ""}
      ${list.length > SHOWN && !all ? '<div class="app-btns"><button type="button" class="btn sm" data-accall>Hepsini göster</button></div>' : ""}
      ${w && w.cut ? warn("Liste çok uzun: yalnız bir bölümü gösteriliyor.") : ""}
      ${form && !form.name ? formHtml() : ""}
      <div class="app-btns">${can && !form ? '<button type="button" class="btn sm" data-accadd>+ Hesap ekle</button>' : ""}${ready ? '<button type="button" class="btn sm" data-accread>Sunucudan oku</button>' : ""}${w ? `<span class="small muted"><span>okundu:</span> ${esc(ago(new Date(w.read * 1000).toISOString()))}</span>` : ""}</div>
      <div class="small set-warn" data-accmsg role="status"></div>`;
  }

  const say = t => { const m = box && $("[data-accmsg]", box); if (m) m.textContent = t; };

  async function mount(el, server) {
    if (server !== srv) { all = false; data = null; open = ""; }
    if (server !== srv || el !== box) form = null;
    box = el; srv = server; busy = false;
    if (!box) return;
    const mine = ++turn;
    if (!box.innerHTML) box.innerHTML = '<div class="small muted">yükleniyor…</div>';
    try { const d = await json("/api/accounts?server=" + encodeURIComponent(server)); if (mine !== turn) return; data = d; }
    catch (e) { if (mine === turn) box.innerHTML = `<div class="small set-warn"><span>Yüklenemedi:</span> ${esc(e.message)}</div>`; return; }
    paint();
  }

  const setVar = (server, name, value) => json("/api/vars", { server, package: PKG, name, value, action: value ? "set" : "unset", ack: false });

  // Beş değişken de HER seferinde yazılır ya da silinir: yarım kalmış önceki değişikliğin adı ya da anahtarı yenisiyle birleşmesin.
  // İşlem en son yazılır; biri yazılamazsa eylem açılmaz.
  async function change(v) {
    if (busy) return;
    busy = true;
    const mine = srv;
    try {
      await setVar(mine, VARS.op, "");
      for (const k of ["name", "key", "keyId", "sudo", "op"]) await setVar(mine, VARS[k], v[k] || "");
      if (mine === srv) hooks.openAction(mine, PKG, CHANGE);
    } catch (e) { say("✖ " + e.message); }
    finally { busy = false; }
  }

  function save() {
    const name = form.name || form.user.trim(), k = keyLine(form.key);
    if (!NAME.test(name)) return say("Hesap adı küçük harfle başlamalı; küçük harf, rakam, - ve _ kullanılabilir (en çok 32).");
    if (!form.name && data.accounts.accounts.some(a => a.name === name)) return say("Bu adda bir hesap zaten var.");
    if (k.error) return say(k.error);
    say("");
    return change({ op: form.name ? "anahtar_ekle" : "ekle", name, key: k.key, sudo: !form.name && form.sudo ? "true" : "" });
  }

  const readForm = e => { const k = e.target.dataset && e.target.dataset.acc; if (form && k && box && box.contains(e.target)) form[k] = k === "sudo" ? e.target.checked : e.target.value; };
  document.addEventListener("input", readForm);
  document.addEventListener("change", readForm);
  document.addEventListener("click", e => {
    if (!box || !box.isConnected || !box.contains(e.target)) return;
    const hit = n => e.target.closest(`[data-${n}]`), op = hit("accop"), row = hit("accopen");
    if (op) return void change({ op: op.dataset.accop, name: op.dataset.accname, keyId: op.dataset.acckey });
    if (row) { open = open === row.dataset.accopen ? "" : row.dataset.accopen; form = null; }
    else if (hit("accadd")) { form = { name: "", user: "", key: "", sudo: false }; open = ""; }
    else if (hit("acckeyadd")) form = { name: open, user: "", key: "", sudo: false };
    else if (hit("acccancel")) form = null;
    else if (hit("accall")) all = true;
    else if (hit("accsave")) return void save();
    else if (hit("accread")) return hooks.openAction(srv, PKG, READ);
    else return;
    paint();
    if (form) $(form.name ? '[data-acc="key"]' : '[data-acc="user"]', box).focus();
  });
  window.addEventListener("keylab:taskexit", e => {
    const d = e.detail || {};
    if (d.pkg !== PKG || (d.action !== READ && d.action !== CHANGE)) return;
    if (d.action === CHANGE) {
      Object.values(VARS).forEach(n => setVar(d.server, n, "").catch(() => { /* yalnız bu eylem okur; sonraki değişiklik beşini de yeniden yazar */ }));
      if (d.server === srv && d.code === 0) form = null; // hata olursa yazılanlar formda kalır
    }
    if (box && box.isConnected && d.server === srv) mount(box, srv);
  });

  return { mount };
}
