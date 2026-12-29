/* KeyLab — "Güvenlik duvarı" ayar penceresinin üstündeki bölüm: sunucudaki ufw kuralları, kural ekleme / düzenleme / silme.
   Veri linux-hardening `firewall_*` eylemlerinin son okumasıdır; pencere açılınca sunucuya bağlanılmaz. Değerler sunucudan gelir: hepsi kaçışlanır,
   kural eyleme yalnız kimliğiyle verilir. SSH erişimini kesen değişikliği paket reddeder. Testler: go/webtest/fwrules.test.js */
import { $, esc, json, ago } from "../lib/util.js";

const PKG = "linux-hardening", READ = "firewall_status", CHANGE = "firewall_change";
const VARS = { add: "hardening_ufw_rule_add", note: "hardening_ufw_rule_comment", del: "hardening_ufw_rule_delete" };
const ACT = { allow: ["ok", "İzin"], limit: ["info", "Sınırlı izin"], deny: ["danger", "Engel"], reject: ["danger", "Ret"] };
const NOTE = /^[\p{L}\p{N}_ .,:/()+-]{0,60}$/u, ADDR = /^[0-9A-Fa-f:.]{2,45}(\/\d{1,3})?$/;
const FORM = { act: "allow", dir: "in", port: "", proto: "tcp", addr: "", note: "" };
const SHOWN = 12;

export const hasFwSection = (pkg, card) => pkg === PKG && card === "duvar";
const peer = r => (r.dir === "in" ? r.from : r.to);
// form yalnız karşı adresi sorar: öbür ucu da kısıtlı, çoklu portlu özel ya da port knocking'e ait kural burada düzenlenemez
const editable = r => !r.special && r.note !== "access2fa" && (r.dir === "in" ? r.to : r.from) === "any" && !r.port.includes(",");
const loopback = a => a.startsWith("127.") || a === "::1";

// form → eyleme verilecek kural metni; geçersizse { error }
export function ruleText(f) {
  const port = f.port.trim(), addr = f.addr.trim(), note = f.note.trim(), m = /^(\d{1,5})(?::(\d{1,5}))?$/.exec(port);
  if (port && !(m && +m[1] >= 1 && +m[1] <= 65535 && (!m[2] || (+m[2] > +m[1] && +m[2] <= 65535)))) return { error: "Port 1-65535 arasında bir sayı ya da 8000:8010 gibi bir aralık olmalı." };
  if (m && m[2] && f.proto === "any") return { error: "Aralık için TCP ya da UDP seçin." };
  if (addr && !(ADDR.test(addr) && /[:.]/.test(addr))) return { error: "Adres IPv4, IPv6 ya da 192.0.2.0/24 gibi bir ağ olmalı." };
  if (!port && !addr) return { error: "Portu ya da adresi yazın: ikisi de boşsa kural bütün trafiği kapsar." };
  if (f.act === "limit" && f.dir === "out") return { error: "Hız sınırı yalnız gelen trafik içindir." };
  if (!NOTE.test(note)) return { error: "Açıklama en çok 60 karakter olabilir; tırnak ve özel işaret kullanılamaz." };
  const a = addr || "any";
  return { note, rule: `${f.act} ${f.dir} from ${f.dir === "in" ? a : "any"} to ${f.dir === "in" ? "any" : a} port ${port || "any"} proto ${f.proto}` };
}

// hooks: { openAction(sunucu, paket, eylem) }  →  { mount(kutu, sunucu) }
export function initFwRules(hooks) {
  let box = null, srv = "", data = null, all = false, busy = false, turn = 0, form = null; // form: { id: düzenlenen kural | "", ...FORM }

  // kuralın portunu dışarıya açık dinleyen programlar; port belirtilmemişse null
  function listeners(r) {
    if (r.dir !== "in" || r.special || r.port === "any" || r.action === "deny" || r.action === "reject") return null;
    const ranges = r.port.split(",").map(p => p.split(":").map(Number));
    return [...new Set(data.firewall.listen.filter(l => !loopback(l.addr) && (r.proto === "any" || r.proto === l.proto) && ranges.some(([a, b]) => l.port >= a && l.port <= (b || a))).map(l => l.name || "?"))];
  }

  function rowHtml(r, can) {
    const [cls, name] = ACT[r.action], who = peer(r), on = listeners(r);
    const what = r.special ? `<b class="mono">${esc(r.text)}</b>`
      : `<b class="mono">${r.port === "any" ? "<span>bütün portlar</span>" : esc(r.port)}${r.proto === "any" ? "" : "/" + esc(r.proto)}</b> <span class="small muted"><span>${r.dir === "in" ? "gelen" : "giden"}</span> · ${who === "any" ? `<span>${r.dir === "in" ? "herkes" : "her yer"}</span>` : `<span class="mono">${esc(who)}</span>`}</span>`;
    const extra = [r.note ? `<span>${esc(r.note)}</span>` : "", on ? (on.length ? `<span class="mono">${esc(on.join(", "))}</span>` : "<span>dinleyen yok</span>") : ""].filter(Boolean).join(" · ");
    const marks = (r.protected ? '<span class="badge plain" title="sizin için korunuyor">🔒 <span>SSH erişiminiz</span></span>' : "") + (r.managed ? '<span class="badge plain">ayarlardan</span>' : "");
    return `<li><span class="badge ${cls}">${name}</span><span class="fw-info">${what} ${marks}${extra ? `<br><span class="small muted">${extra}</span>` : ""}</span>${can ? `${editable(r) ? `<button type="button" class="btn sm" data-fwedit="${esc(r.id)}">Düzenle</button>` : ""}${r.protected ? "" : `<button type="button" class="btn sm" data-fwdel="${esc(r.id)}">Sil</button>`}` : ""}</li>`;
  }

  const select = (key, list) => `<select data-fw="${key}">${list.map(([v, t]) => `<option value="${v}"${form[key] === v ? " selected" : ""}>${t}</option>`).join("")}</select>`;
  const formHtml = () => `<div class="fw-form" data-fwform><b class="fw-wide">${form.id ? "Kuralı düzenle" : "Yeni kural"}</b>
      <label><span class="small muted">Ne yapılsın</span>${select("act", [["allow", "İzin ver"], ["limit", "Hız sınırıyla izin ver"], ["deny", "Engelle (sessizce düşür)"], ["reject", "Reddet (haber ver)"]])}</label>
      <label><span class="small muted">Yön</span>${select("dir", [["in", "Gelen trafik"], ["out", "Giden trafik"]])}</label>
      <label><span class="small muted">Port</span><input type="text" data-fw="port" value="${esc(form.port)}" placeholder="443" autocomplete="off" spellcheck="false"></label>
      <label><span class="small muted">Protokol</span>${select("proto", [["tcp", "TCP"], ["udp", "UDP"], ["any", "TCP ve UDP"]])}</label>
      <label><span class="small muted">Karşı adres (boş: herkes)</span><input type="text" data-fw="addr" value="${esc(form.addr)}" placeholder="192.0.2.0/24" autocomplete="off" spellcheck="false"></label>
      <label><span class="small muted">Açıklama (isteğe bağlı)</span><input type="text" data-fw="note" value="${esc(form.note)}" maxlength="60" autocomplete="off"></label>
      <div class="small muted fw-wide">Engeller listenin başına, izinler sonuna eklenir; ilk eşleşen kural geçerlidir.</div>
      <div class="app-btns fw-wide"><button type="button" class="btn sm primary" data-fwsave>Sunucuya yaz</button><button type="button" class="btn sm" data-fwcancel>Vazgeç</button></div></div>`;

  function paint() {
    const w = data.firewall, ready = data.action === "ready", can = ready && !!w && w.active;
    const badge = !w ? '<span class="badge plain">okunmadı</span>' : !w.installed ? '<span class="badge warn">kurulu değil</span>' : w.active ? '<span class="badge ok">✔ çalışıyor</span>' : '<span class="badge danger">kapalı</span>';
    const why = data.action === "missing" ? "Kurulu linux-hardening sürümü kuralları okuyamıyor; Paketler sayfasından yeni sürüme geçin."
      : data.action === "blocked" ? "Bu sunucuda ufw kuralları okunamaz: yapılandırma geçersiz ya da sistem desteklenmiyor (Proxmox kendi güvenlik duvarını kullanır)."
        : w && !w.active ? "Güvenlik duvarı kapalı. 'Uygula' ile sertleştirme onu açar; kurallar o zaman düzenlenebilir." : "";
    const list = w ? w.rules : [], warn = t => `<div class="small set-warn">${t}</div>`;
    if (!can) form = null;
    box.innerHTML = `<div class="set-fhead"><span class="set-name">Sunucudaki kurallar</span>${w ? `<span class="badge plain">${list.length}</span>` : ""}<span class="grow"></span>${badge}</div>
      ${why ? warn(why) : ""}${data.error ? warn(`<span>Son okuma açılamadı:</span> ${esc(data.error)}`) : ""}
      ${w && w.incoming ? `<div class="small muted"><span>Kuralı olmayan gelen bağlantı:</span> <b>${w.incoming === "allow" ? "geçer" : "engellenir"}</b></div>` : ""}
      ${w ? (list.length ? `<ul class="ban-list">${(all ? list : list.slice(0, SHOWN)).map(r => rowHtml(r, can)).join("")}</ul>` : '<div class="small muted">Kural yok.</div>') : ""}
      ${list.length > SHOWN && !all ? '<div class="app-btns"><button type="button" class="btn sm" data-fwall>Hepsini göster</button></div>' : ""}
      ${w && w.cut ? warn("Liste çok uzun: yalnız bir bölümü gösteriliyor.") : ""}
      ${w && w.listen.some(l => l.name === "docker-proxy") ? warn("Bu sunucuda Docker çalışıyor: Docker'ın yayımladığı portlar bu kurallardan geçmez ve açık kalır.") : ""}
      ${can && list.some(r => r.managed) ? '<div class="small muted">Ayarlardan gelen bir kural silinirse sonraki sertleştirme onu geri ekler; önce ayardan çıkarın.</div>' : ""}
      ${form ? formHtml() : ""}
      <div class="app-btns">${can && !form ? '<button type="button" class="btn sm" data-fwadd>+ Kural ekle</button>' : ""}${ready ? '<button type="button" class="btn sm" data-fwread>Sunucudan oku</button>' : ""}${w ? `<span class="small muted"><span>okundu:</span> ${esc(ago(new Date(w.read * 1000).toISOString()))}</span>` : ""}</div>
      <div class="small set-warn" data-fwmsg role="status"></div>`;
  }

  const say = t => { const m = box && $("[data-fwmsg]", box); if (m) m.textContent = t; };

  async function mount(el, server) {
    if (server !== srv) { all = false; data = null; }
    if (server !== srv || el !== box) form = null;
    box = el; srv = server; busy = false;
    if (!box) return;
    const mine = ++turn;
    if (!box.innerHTML) box.innerHTML = '<div class="small muted">yükleniyor…</div>';
    try { const d = await json("/api/firewall?server=" + encodeURIComponent(server)); if (mine !== turn) return; data = d; }
    catch (e) { if (mine === turn) box.innerHTML = `<div class="small set-warn"><span>Yüklenemedi:</span> ${esc(e.message)}</div>`; return; }
    paint();
  }

  const setVar = (server, name, value) => json("/api/vars", { server, package: PKG, name, value, action: value ? "set" : "unset", ack: false });

  // Üç değişken de HER seferinde yazılır ya da silinir: önceki yarım kalmış değişiklikten kalan kimlik yeni kuralla birleşip başka kuralı silmesin.
  // İstenen kural en son yazılır; biri yazılamazsa eylem açılmaz.
  async function change({ add = "", note = "", del = "" }) {
    if (busy) return;
    busy = true;
    const mine = srv;
    try {
      for (const [k, v] of [["del", del], ["note", note], ["add", add]]) await setVar(mine, VARS[k], v);
      if (mine === srv) hooks.openAction(mine, PKG, CHANGE);
    } catch (e) { say("✖ " + e.message); }
    finally { busy = false; }
  }

  function save() {
    const t = ruleText(form);
    if (t.error) return say(t.error);
    say("");
    return change({ add: t.rule, note: t.note, del: form.id });
  }

  const readForm = e => { const k = e.target.dataset && e.target.dataset.fw; if (form && k && box && box.contains(e.target)) form[k] = e.target.value; };
  document.addEventListener("input", readForm);
  document.addEventListener("change", readForm);
  document.addEventListener("click", e => {
    if (!box || !box.isConnected || !box.contains(e.target)) return;
    const hit = n => e.target.closest(`[data-${n}]`), edit = hit("fwedit"), del = hit("fwdel");
    if (edit) {
      const r = data.firewall.rules.find(x => x.id === edit.dataset.fwedit);
      form = { id: r.id, act: r.action, dir: r.dir, port: r.port === "any" ? "" : r.port, proto: r.proto, addr: peer(r) === "any" ? "" : peer(r), note: r.note };
    } else if (del) return void change({ del: del.dataset.fwdel });
    else if (hit("fwadd")) form = { id: "", ...FORM };
    else if (hit("fwcancel")) form = null;
    else if (hit("fwall")) all = true;
    else if (hit("fwsave")) return void save();
    else if (hit("fwread")) return hooks.openAction(srv, PKG, READ);
    else return;
    paint();
    if (form && (edit || hit("fwadd"))) $('[data-fw="port"]', box).focus();
  });
  window.addEventListener("keylab:taskexit", e => {
    const d = e.detail || {};
    if (d.pkg !== PKG || (d.action !== READ && d.action !== CHANGE)) return;
    if (d.action === CHANGE) {
      Object.values(VARS).forEach(n => setVar(d.server, n, "").catch(() => { /* yalnız bu eylem okur; sonraki değişiklik üçünü de yeniden yazar */ }));
      if (d.server === srv && d.code === 0) form = null; // hata olursa yazılanlar formda kalır
    }
    if (box && box.isConnected && d.server === srv) mount(box, srv);
  });

  return { mount };
}
