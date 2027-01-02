/* KeyLab — Proxmox sunucusunun "Proxmox" sekmesi: genel bakış (kullanım, depolar, son görevler, ISO indirme ve silme), sanal makineler (VM) ve container'lar (CT) kart olarak, güç düğmeleri, boyut, snapshot'lar, yedekler, silme, "Yeni VM" ve "Yeni container" penceresi
   (#vmmodal), kurulumu tamamlama ve kurulan VM'i sunucu listesine ekleme. Veri `proxmox` paketinin son okumasıdır; sekme açılınca sunucuya
   bağlanılmaz. Değerler sunucudan ve VM'lerin içinden gelir: hepsi kaçışlanır. Asıl denetim pakettedir. Yeni konuğun parolası yalnız terminalde
   sorulur, buraya hiç gelmez. Testler: go/webtest/proxmox.test.js */
import { $, $$, esc, json, ago, toast } from "../lib/util.js";
import { appState } from "../state.js";
import { initConsole, openConsole, TASK as SCREEN } from "./console.js";
import { openMenu, closeMenu } from "./pop-menu.js";

const PKG = "proxmox", READ = "status", POWER = "power", RESIZE = "resize", CREATE = "vm_create", CREATE_CT = "ct_create", FINISH = "vm_finish", DELETE = "delete", SNAP = "snapshot", BACK = "snapshot_rollback", UNSNAP = "snapshot_delete";
const BACKUP = "backup", RESTORE = "backup_restore", OVER = "backup_overwrite", UNBACK = "backup_delete", GETISO = "iso_download", DELISO = "iso_delete", SETTINGS = "settings", ADDDISK = "disk_add", CLONE = "clone", PLAN = "backup_schedule", UNPLAN = "backup_schedule_delete", DELDISK = "disk_delete", GROWDISK = "disk_grow", MOVEDISK = "disk_move", ADDSTORE = "storage_add", ADDSMB = "storage_add_smb", EDITSTORE = "storage_set", DROPSTORE = "storage_remove", ADDNET = "net_add", EDITNET = "net_set", DELNET = "net_delete", KILLSTORE = "storage_destroy", INITDISK = "host_disk_init", WIPEDISK = "host_disk_wipe", SWAPDISK = "pool_disk_replace", GUARD = "backup_protect", PAUSE = "backup_schedule_set", UPDATE = "host_update", REBOOT = "host_reboot", RESUME = "host_resume";
export const PVE_TAB = PKG;
const SPEC = "proxmox_vm_spec", CT_SPEC = "proxmox_ct_spec", KEY = "proxmox_vm_key", GUEST = "proxmox_guest", OP = "proxmox_power", SIZE = "proxmox_size", SNAPVAR = "proxmox_snapshot", VOL = "proxmox_backup", STORE = "proxmox_store", ISOVER = "proxmox_iso", SETVAR = "proxmox_setting", PLANVAR = "proxmox_schedule";
const USES = { [POWER]: [GUEST, OP], [RESIZE]: [GUEST, SIZE], [CREATE]: [SPEC, KEY], [CREATE_CT]: [CT_SPEC, KEY], [FINISH]: [GUEST], [DELETE]: [GUEST], [SNAP]: [GUEST, SNAPVAR], [BACK]: [GUEST, SNAPVAR], [UNSNAP]: [GUEST, SNAPVAR], [BACKUP]: [GUEST, STORE], [RESTORE]: [VOL, STORE], [OVER]: [GUEST, VOL], [UNBACK]: [VOL], [GETISO]: [ISOVER, STORE], [DELISO]: [ISOVER], [SETTINGS]: [GUEST, SETVAR], [ADDDISK]: [GUEST, SIZE, STORE, SETVAR], [CLONE]: [GUEST, SETVAR, STORE], [PLAN]: [PLANVAR, STORE], [UNPLAN]: [PLANVAR], [DELDISK]: [GUEST, SETVAR], [GROWDISK]: [GUEST, SETVAR], [MOVEDISK]: [GUEST, SETVAR, STORE], [ADDNET]: [GUEST, SETVAR], [EDITNET]: [GUEST, SETVAR], [DELNET]: [GUEST, SETVAR], [KILLSTORE]: [SETVAR], [SWAPDISK]: [SETVAR], [INITDISK]: [SETVAR], [WIPEDISK]: [SETVAR], [ADDSTORE]: [SETVAR], [ADDSMB]: [SETVAR], [EDITSTORE]: [SETVAR], [DROPSTORE]: [SETVAR], [GUARD]: [VOL, SETVAR], [PAUSE]: [PLANVAR, SETVAR], [UPDATE]: [SETVAR] }; // eylem bitince silinen değişkenler
const KEYTASK = "vm_key", NEWKEY = "yeni"; // anahtar listesindeki "yeni üret" seçeneği
const NAME = /^[a-z]([a-z0-9-]{0,38}[a-z0-9])?$/, USER = /^[a-z][a-z0-9_-]{0,31}$/;
const FIXED = 3; // ayrı bölümlerde EFI 1 GB + /boot 2 GB
const ONE_BELOW = 30; // bundan küçük diskte önerilen düzen tek bölümdür
export const PARTS = [["root", "/"], ["var", "/var"], ["log", "/var/log"], ["audit", "/var/log/audit"], ["vartmp", "/var/tmp"], ["home", "/home"], ["swap", "swap"]];

// önerilen bölümler (GB). Docker: imajlar ve veriler /var altında durur, en büyük pay onundur. Normal sunucu: kök ve /home geniştir.
export function propose(type, disk) {
  const free = Math.max(1, Math.floor(disk / 16));
  if (disk < 60) { // küçük disk: yan bölümler en küçükte, kalan kök ile /var arasında
    const s = disk >= 30 ? 2 : 1, rest = Math.max(2, disk - FIXED - free - 5 * s), root = Math.max(1, Math.round(rest * (type === "docker" ? 0.4 : 0.6)));
    return { root, var: Math.max(1, rest - root), log: s, audit: s, vartmp: s, home: s, swap: s };
  }
  const p = { log: 5, audit: 3, vartmp: 2, swap: 2 };
  if (type === "docker") { p.root = disk < 80 ? 15 : 20; p.home = 5; p.var = disk - 20 - p.root - free; }
  else { p.var = 10; const rest = disk - FIXED - 12 - p.var - free; p.root = Math.ceil(rest * 0.6); p.home = rest - p.root; }
  return p;
}
export const freeOf = (disk, p) => disk - FIXED - PARTS.reduce((n, [k]) => n + (Number(p[k]) || 0), 0);

// sabit IPv4: { ip (önekli), bad }. Önek yazılmadıysa köprününki kullanılır. Adresin boş olduğuna paket bakar.
const ipNum = s => (/^\d{1,3}(\.\d{1,3}){3}$/.test(s) && s.split(".").every(x => Number(x) < 256) ? s.split(".").reduce((n, x) => n * 256 + Number(x), 0) : NaN);
export function fixedAddress(ip, gw, cidr) {
  const [addr, bits = (cidr || "").split("/")[1] || "24"] = ip.trim().split("/"), a = ipNum(addr), g = ipNum(gw.trim()), len = Number(bits);
  if (Number.isNaN(a) || !/^\d{1,2}$/.test(bits) || len < 8 || len > 30) return { bad: "Sabit IP 192.168.1.50 ya da 192.168.1.50/24 gibi yazılmalı." };
  const size = 2 ** (32 - len), base = Math.floor(a / size) * size, usable = n => n > base && n < base + size - 1;
  if (!usable(a)) return { bad: "Bu adres ağın kendisine ayrılmış; başka bir adres yazın." };
  return usable(g) && g !== a ? { ip: `${addr}/${len}` } : { bad: "Ağ geçidi aynı ağda başka bir adres olmalı." };
}

// ayar penceresinden istek: { text, bad }. Yalnız değişen yazılır. f: { onboot, addr, ip, gw, cd }
export function settingsRequest(g, f, cidr) {
  const out = [], was = g.net === "dhcp" ? "dhcp" : g.net ? "fixed" : "";
  if (f.onboot !== (g.onboot ? "1" : "0")) out.push("acilis=" + f.onboot);
  if (g.kind === "ct" && f.addr === "dhcp" && was !== "dhcp") out.push("ip=dhcp");
  if (g.kind === "ct" && f.addr === "fixed") {
    const a = fixedAddress(f.ip, f.gw, was === "fixed" ? g.net : cidr);
    if (a.bad) return a;
    if (a.ip !== g.net || f.gw.trim() !== g.gateway) out.push(`ip=${a.ip} gw=${f.gw.trim()}`);
  }
  if (g.kind === "vm" && f.cd !== (g.cd || "")) out.push("iso=" + (f.cd || "yok"));
  return out.length ? { text: out.join(" ") } : { bad: "Değişen bir şey yok." };
}

// zamanlama isteği: { text, bad }. f: { days, mon…sun, time, keep, who, g<numara> }
export function planRequest(f, guests) {
  const days = f.days === "her" ? ["her"] : Object.keys(DAYS).filter(d => f[d]), who = f.who === "hepsi" ? ["hepsi"] : guests.filter(g => f["g" + g.id]).map(g => g.id);
  if (!days.length) return { bad: "En az bir gün seçin." };
  if (!who.length) return { bad: "En az bir VM ya da container seçin." };
  if (!/^([01]\d|2[0-3]):[0-5]\d$/.test(f.time)) return { bad: "Saat 03:00 gibi yazılmalı." };
  if (!/^[1-9]\d{0,2}$/.test(String(f.keep).trim())) return { bad: "Saklanacak yedek sayısı 1-999 olmalı." };
  return { text: `gun=${days.join(",")} saat=${f.time} sakla=${String(f.keep).trim()} konuk=${who.join(",")}` };
}

// Ağ kartı isteği: { text, bad }. n: değişen kart (yeni kartta yok); f: { bridge, vlan, up: "1"|"0", addr: ""|dhcp|fixed, ip }
export function netRequest(f, n) {
  const vlan = String(f.vlan).trim(), ip = (f.ip || "").trim();
  if (vlan && !(/^[1-9]\d{0,3}$/.test(vlan) && Number(vlan) <= 4094)) return { bad: "VLAN 1-4094 arasında olmalı; kullanmıyorsanız boş bırakın." };
  if (!n) {
    if (f.addr === "fixed" && !/^\d{1,3}(\.\d{1,3}){3}\/\d{1,2}$/.test(ip)) return { bad: "Adres 10.0.0.5/24 gibi olmalı." };
    return { text: `ag=${f.bridge}${vlan ? ` vlan=${vlan}` : ""}${f.addr ? ` ip=${f.addr === "fixed" ? ip : "dhcp"}` : ""}` };
  }
  const diff = [f.bridge !== n.bridge && `ag=${f.bridge}`, vlan !== String(n.vlan || "") && `vlan=${vlan || "yok"}`, (f.up === "1") !== n.up && `bagli=${f.up}`].filter(Boolean);
  return diff.length ? { text: `kart=${n.name} mac=${n.mac} ${diff.join(" ")}` } : { bad: "Değişen bir şey yok." };
}

// Depo içerikleri; dosya tutmayan türler (LVM, ZFS) yalnız disk saklar
const HOLDS = { backup: "Yedekler", iso: "ISO'lar", vztmpl: "Container şablonları", images: "VM diskleri", rootdir: "Container diskleri" };
const FILES = ["dir", "nfs", "cifs", "btrfs"], BLOCKS = ["lvm", "lvmthin", "zfspool", "rbd"];
const holdsOf = type => (FILES.includes(type) ? Object.keys(HOLDS) : BLOCKS.includes(type) ? ["images", "rootdir"] : []);
const picked = f => Object.keys(HOLDS).filter(k => f[k]);

// Depo ekleme isteği: { text, bad, secret }. f: { kind: nfs|smb|klasor, name, host, path, share, user, backup, … }; secret: parola terminalde sorulur
const STORENAME = /^[A-Za-z][A-Za-z0-9_.-]{0,38}[A-Za-z0-9]$/, BADNAME = "Depo adı harfle başlamalı; en az 2 karakter, harf, rakam, nokta, - ve _.";
export function storageRequest(f, stores) {
  const name = f.name.trim(), host = f.host.trim(), path = f.path.trim(), share = f.share.trim(), user = f.user.trim(), what = picked(f), net = f.kind !== "klasor";
  if (!STORENAME.test(name)) return { bad: BADNAME };
  if (stores.some(s => s.name === name)) return { bad: "Bu ad zaten kullanılıyor." };
  if (net && !/^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$/.test(host)) return { bad: "Sunucu 192.168.1.5 ya da nas.ev gibi olmalı." };
  if (f.kind !== "smb" && !/^(\/[A-Za-z0-9_][A-Za-z0-9._-]{0,80}){1,10}$/.test(path)) return { bad: net ? "Paylaşılan klasör /volume1/yedek gibi olmalı." : "Klasör /mnt/disk1 gibi olmalı." };
  if (f.kind === "smb" && !/^[A-Za-z0-9_][A-Za-z0-9_.$-]{0,79}$/.test(share)) return { bad: "Paylaşım adı yedek gibi olmalı; boşluk ve / kullanılamaz." };
  if (f.kind === "smb" && user && !/^[A-Za-z0-9_][A-Za-z0-9_.@-]{0,63}$/.test(user)) return { bad: "Kullanıcı adı geçersiz." };
  if (!what.length) return { bad: "Deponun neyi tutacağını seçin." };
  const place = f.kind === "smb" ? `sunucu=${host} paylasim=${share}${user ? ` kullanici=${user}` : ""}` : `${net ? `sunucu=${host} ` : ""}yol=${path}`;
  return { text: `tur=${f.kind} ad=${name} ${place} icerik=${what.join(",")}`, secret: f.kind === "smb" && !!user };
}

// son 24 saat: boşluklarda (-1) çizgi kesilir
function chart(s) {
  if (!s || !s.cpu.some(v => v >= 0) && !s.memory.some(v => v >= 0)) return "";
  const line = (list, cls) => list.map((v, i) => [i, v]).reduce((runs, [i, v]) => { if (v < 0) runs.push([]); else runs.at(-1).push(`${Math.round(i * 1000 / Math.max(1, list.length - 1)) / 10},${Math.round((31 - v * 0.3) * 10) / 10}`); return runs; }, [[]])
    .filter(r => r.length).map(r => `<polyline class="${cls}" points="${(r.length > 1 ? r : [r[0], r[0]]).join(" ")}"/>`).join("");
  return `<div class="pve-chart small muted"><svg viewBox="0 0 100 32" preserveAspectRatio="none" aria-hidden="true">${line(s.cpu, "cpu")}${line(s.memory, "mem")}</svg><div><span class="cpu">İşlemci</span> <span class="mem">Bellek</span> <span>son 24 saat</span></div></div>`;
}

export const isProxmox = s => !!s.valid && (s.platform === "proxmox-host" || s.os === "proxmox");

const CHECK = { partitions: "Bölümler", ssh_password: "SSH yalnız anahtarla", services: "Servisler" };
const RESULT = { ok: ["ok", "✔"], problem: ["warn", "⚠"], unreadable: ["plain", "okunamadı"] };
// güç işlemi: [düğme, sürerken, soru, açıklama]; sorusu olmayan hemen başlar
const OPS = {
  start: ["Başlat", "başlatılıyor…"],
  reboot: ["Yeniden başlat", "yeniden başlatılıyor…", "Yeniden başlatılsın mı?", "İçindeki servisler kısa süre durur."],
  shutdown: ["Kapat", "kapatılıyor…", "Kapatılsın mı?", "İşletim sistemi düzgünce kapatılır; en çok 2 dakika beklenir."],
  stop: ["Zorla durdur", "durduruluyor…", "Zorla durdurulsun mu?", "Fişi çekmek gibidir: kaydedilmemiş veri kaybolabilir. Yalnız Kapat işe yaramazsa kullanın."],
};

// soru açan işlemin sekmesi: iş bitince sonucu orada görünür
const TAB_OF = { [RESIZE]: "hw", [ADDDISK]: "hw", [DELDISK]: "hw", [GROWDISK]: "hw", [MOVEDISK]: "hw", [ADDNET]: "hw", [EDITNET]: "hw", [DELNET]: "hw", [SNAP]: "snap", [BACK]: "snap", [UNSNAP]: "snap", [BACKUP]: "back", [RESTORE]: "back", [OVER]: "back", [UNBACK]: "back", [GUARD]: "back", [SETTINGS]: "set" };
const MANY = 6; // bundan çok makinede arama kutusu çıkar

// boyut alanları: [istekteki ad, konuktaki değer, etiket]
const SIZES = [["cekirdek", "cores", "İşlemci çekirdeği"], ["bellek", "memory", "Bellek (MB)"], ["disk", "disk", "Disk (GB)"]];
// snapshot işi: [düğme, sürerken, soru, açıklama]
const SNAPS = {
  [SNAP]: ["Snapshot al", "snapshot alınıyor…", "Snapshot alınsın mı?", "Disklerin ve ayarların şu anki hâli saklanır; konuk kapanmaz, bellek kaydedilmez. Yedek değildir: aynı depoda durur."],
  [BACK]: ["Geri dön", "geri dönülüyor…", "Bu snapshot'a dönülsün mü?", "Snapshot'tan sonra yapılan her değişiklik silinir; geri alınamaz. Çalışıyorsa durdurulur, dönüş bitince yeniden başlatılır. Terminalde Proxmox sunucusunun adı sorulur."],
  [UNSNAP]: ["Snapshot'ı sil", "snapshot siliniyor…", "Snapshot silinsin mi?", "Şimdiki hâli değişmez; yalnız o ana bir daha dönülemez."],
};
// yedek işi: [düğme, sürerken, soru, açıklama, sunucu adı terminalde sorulur mu]
const BACKS = {
  [BACKUP]: ["Yedek al", "yedek alınıyor…", "Yedek alınsın mı?", "Bütün diskleri tek dosyada saklar; kapatılmaz, eski yedekler silinmez. Büyük diskte uzun sürer: bitene kadar KeyLab'ı kapatmayın."],
  [RESTORE]: ["Ayrı geri yükle", "geri yükleniyor…", "Yedek ayrı olarak geri yüklensin mi?", "Var olan hiçbir şeye dokunulmaz; geri yüklenen kapalı gelir. Aslı duruyorsa ikisini aynı anda çalıştırmayın: adresleri çakışabilir. Bitene kadar KeyLab'ı kapatmayın."],
  [OVER]: ["Üstüne yaz", "geri yükleniyor…", "Yedek bunun üstüne yazılsın mı?", "Şimdiki diskleri ve snapshot'ları silinir, yerine yedektekiler gelir; geri alınamaz. Terminalde Proxmox sunucusunun adı sorulur.", true],
  [UNBACK]: ["Yedeği sil", "yedek siliniyor…", "Yedek silinsin mi?", "Yedek depodan silinir; geri alınamaz. Terminalde Proxmox sunucusunun adı sorulur.", true],
};
const UBUNTUS = ["26.04", "24.04"], ISO_ROOM = 4; // indirilebilen Ubuntu sürümleri; paketin istediği en az boş yer (GB)
// Proxmox'un görev türleri; listede olmayan kendi adıyla yazılır
const TASKS = { vzdump: "Yedek alma", download: "İndirme", vncproxy: "Konsol", vncshell: "Sunucu konsolu", aptupdate: "Paket listesi yenileme", startall: "Toplu başlatma", stopall: "Toplu kapatma", imgdel: "Dosya silme", resize: "Disk büyütme",
  ...Object.fromEntries(Object.entries({ create: "Oluşturma", start: "Başlatma", stop: "Zorla durdurma", shutdown: "Kapatma", reboot: "Yeniden başlatma", destroy: "Silme", snapshot: "Snapshot alma", rollback: "Snapshot'a dönme", delsnapshot: "Snapshot silme", restore: "Geri yükleme", config: "Ayar değişikliği", migrate: "Taşıma" }).flatMap(([k, v]) => [["qm" + k, v], ["vz" + k, v]])) };
const DAYS = { mon: "Pzt", tue: "Sal", wed: "Çar", thu: "Per", fri: "Cum", sat: "Cmt", sun: "Paz" };
const MOUNT = /^\/(mnt|srv|opt|media|data|home|var\/lib)(\/[A-Za-z0-9_][A-Za-z0-9._-]{0,60}){1,4}$/; // container diskinin bağlanabileceği klasörler
const SNAPNAME = /^[A-Za-z][A-Za-z0-9_-]{1,39}$/, SNAPOWN = ["current", "pending", "vzdump"]; // Proxmox'un kendi adları
const two = n => String(n).padStart(2, "0");
const stamp = d => `once-${d.getFullYear()}${two(d.getMonth() + 1)}${two(d.getDate())}-${two(d.getHours())}${two(d.getMinutes())}`;

// VM adı → KeyLab sunucu adı (küçük harfle başlar; tire yerine alt çizgi)
export const serverName = vm => { const n = vm.toLowerCase().replace(/[^a-z0-9]+/g, "_").replace(/^_+|_+$/g, ""); return (/^[a-z]/.test(n) ? n : "vm_" + n).slice(0, 40); };
const gb = mb => String(Math.round(mb / 102.4) / 10);
const whole = v => /^[1-9][0-9]{0,5}$/.test(String(v).trim());

// hooks: { openAction(sunucu, paket, eylem, seçenek) → başladı mı, openTask(sunucu, görev, ipucu, ek), openServer(ad), load() }  →  { render(kutu, sunucu) }
export function initProxmox(hooks) {
  initConsole();
  const modal = $("#vmmodal"), body = $("#vm-body");
  let box = null, srv = "", data = null, form = null, busy = false, turn = 0;
  let making = ""; // anahtarı üretilen VM'in adı
  let ask = null; // karttaki soru: { id, op, snap, vol, store, size, ver } (op: güç işlemi, "resize", "delete", snapshot ya da yedek işi; size: yazılan boyutlar; id "": silinmiş konuğun yedeği ya da ISO indirme/silme, ver: Ubuntu sürümü)
  const unfolded = new Set(); // sunucu sayfasında açık bölümler: yeniden çizilince açık kalır
  let sel = "", tab = "sum", find = "", inside = false; // seçili makine ("": sunucu sayfası), sekmesi, arama; inside: dar ekranda ayrıntı önde
  let work = null; // süren eylem: { action, id, text } (id "" ise yeni VM)

  let cleaning = null;

  const isOpen = () => modal.classList.contains("open"), shut = () => modal.classList.remove("open");
  const known = g => (appState.home.servers || []).find(s => g.ip && s.host === g.ip);
  const badge = (cls, text) => `<span class="badge ${cls}">${text}</span>`;
  const warn = t => `<div class="small set-warn">${t}</div>`;
  const btn = (act, text, cls = "") => `<button type="button" class="btn sm${cls ? " " + cls : ""}" data-pve="${act}">${text}</button>`;

  /* ---- sorular ---- */
  const when = sec => (sec ? esc(ago(new Date(sec * 1000).toISOString())) : "");
  const size = mb => (mb >= 1024 ? `${gb(mb)} GB` : `${esc(mb)} MB`);
  const dump = () => (data.pve.backups || []).find(b => b.vol === ask.vol);
  // işin depo seçenekleri, boş yeri çok olan önce
  const storesFor = (op, b) => [...(op === BACKUP ? data.pve.backupStores : op !== RESTORE ? [] : b.kind === "ct" ? data.pve.ctStores : data.pve.stores) || []].sort((x, y) => y.free - x.free);

  function backAskHtml() {
    const [label, , question, note] = BACKS[ask.op], b = dump(), stores = storesFor(ask.op, b), need = ask.op === BACKUP || ask.op === RESTORE;
    return `<div class="vm-ask"><b>${question}</b>${b ? `<div class="small">${dumpHtml(b)}</div>` : ""}
      ${need ? (stores.length ? `<label class="small"><span class="muted">${ask.op === BACKUP ? "Yedeğin deposu" : "Diskin deposu"}</span> <select data-pvestore>${stores.map(s => `<option value="${esc(s.name)}"${s.name === ask.store ? " selected" : ""}>${esc(`${s.name} · ${s.free} GB`)}</option>`).join("")}</select></label>` : warn("Uygun depo yok.")) : ""}
      <div class="small muted">${note}</div><div class="app-btns"><button type="button" class="btn sm ${BACKS[ask.op][4] ? "dangerbtn" : "primary"}" data-pve="yes"${need && !stores.length ? " disabled" : ""}>${label}</button>${btn("no", "Vazgeç")}</div></div>`;
  }

  function askHtml(g) {
    if (BACKS[ask.op]) return backAskHtml();
    if ([SETTINGS, ADDDISK, CLONE].includes(ask.op)) return moreAskHtml(g);
    if ([ADDNET, EDITNET, DELNET].includes(ask.op)) return netAskHtml(g);
    if (ask.op === GROWDISK || ask.op === MOVEDISK) return diskAskHtml(g);
    if (ask.op === DELDISK) return `<div class="vm-ask"><b>Bu disk silinsin mi?</b><div class="small"><code>${esc(ask.disk.name)}</code> ${esc(ask.disk.size)} GB${ask.disk.path ? ` <code>${esc(ask.disk.path)}</code>` : ""}</div><div class="small muted">${g.kind === "ct" ? "İçindeki bütün veriler silinir; geri alınamaz. Terminalde Proxmox sunucusunun adı sorulur." : "İçindeki bütün veriler silinir; geri alınamaz. VM'in /etc/fstab dosyasında yazılıysa önce oradan çıkarın, yoksa VM açılmayabilir. Terminalde Proxmox sunucusunun adı sorulur."}</div>
      <div class="app-btns"><button type="button" class="btn sm dangerbtn" data-pve="yes">Diski sil</button>${btn("no", "Vazgeç")}</div></div>`;
    if (ask.op === RESIZE) return `<div class="vm-ask"><b>Yeni boyut</b><div class="vm-size">${SIZES.map(([k, , label]) => `<label class="small"><span class="muted">${label}</span><input type="number" data-pvesize="${k}" value="${esc(ask.size[k])}" min="1" step="1" inputmode="numeric"></label>`).join("")}</div>
      <div class="small muted">${g.kind === "ct" ? "Değişiklik hemen geçerli olur. Disk yalnız büyür, geri küçültülemez." : g.mine ? "Çalışan VM'de işlemci ve bellek yeniden başlatınca geçerli olur. Disk yalnız büyür, geri küçültülemez. VM açıksa içindeki bölüm de büyür." : "Çalışan VM'de işlemci ve bellek yeniden başlatınca geçerli olur. Disk yalnız büyür, geri küçültülemez; VM'in içindeki bölüm kendiliğinden büyümez."}</div>
      <div class="app-btns"><button type="button" class="btn sm primary" data-pve="yes">Uygula</button>${btn("no", "Vazgeç")}</div></div>`;
    if (SNAPS[ask.op]) {
      const [label, , question, note] = SNAPS[ask.op];
      return `<div class="vm-ask"><b>${question}</b>${ask.op === SNAP ? `<input type="text" data-pvesnap aria-label="Snapshot'ın adı" value="${esc(ask.snap)}" maxlength="40" autocomplete="off" autocapitalize="off" spellcheck="false">` : `<code>${esc(ask.snap)}</code>`}
        <div class="small muted">${note}</div><div class="app-btns"><button type="button" class="btn sm ${ask.op === SNAP ? "primary" : "dangerbtn"}" data-pve="yes">${label}</button>${btn("no", "Vazgeç")}</div></div>`;
    }
    const del = ask.op === "delete", [label, , question, note] = del ? ["Sil", "", "Silinsin mi?", "Diskleri ve snapshot'ları da silinir; geri alınamaz. Onaylamak için adını yazın; terminalde ayrıca Proxmox sunucusunun adı sorulur."] : OPS[ask.op];
    return `<div class="vm-ask"><b>${question}</b><div class="small muted">${note}</div>${del && known(g) ? '<div class="small muted">KeyLab\'daki sunucu kaydı silinmez; onu ayrıca silin.</div>' : ""}
      ${del ? `<input type="text" data-pvename aria-label="${g.kind === "ct" ? "Container'ın adı" : "VM'in adı"}" placeholder="${esc(g.name)}" autocomplete="off" autocapitalize="off" spellcheck="false">` : ""}
      <div class="app-btns"><button type="button" class="btn sm ${del || ask.op === "stop" ? "dangerbtn" : "primary"}" data-pve="yes"${del ? " disabled" : ""}>${label}</button>${btn("no", "Vazgeç")}</div></div>`;
  }

  // kurulumu bitmemiş VM'de yalnız güç işlemleri açıktır: paket de ötekileri reddeder
  const settled = (g, can) => can && g.target && (!g.mine || g.stage === "ready");

  // konukta şu an yapılabilecek her şey, menüdeki gruplarıyla. main: ayrıntının başında düğmesi de olur ("primary" öne çıkar)
  function actionsFor(g, can) {
    const may = can && g.target, done = settled(g, can), boot = g.stage === "installing", first = { off: true, hint: "Önce kapatın" };
    const op = (act, main) => ({ act, label: OPS[act][0], main });
    return [[
      data.action === "ready" && g.running && { act: "console", label: "Konsol", main: boot ? "primary" : "yes" },
      ...(!may ? [] : boot ? [op("stop", "yes")] : g.stage === "finish" && !g.running ? [{ act: "finish", label: "Kurulumu tamamla", main: "primary" }] : g.running ? [op("reboot"), op("shutdown", "yes"), op("stop")] : [op("start", "primary")]),
    ], [
      done && { act: SNAP, label: SNAPS[SNAP][0] },
      done && (data.pve.backupStores || []).length > 0 && { act: BACKUP, label: BACKS[BACKUP][0] },
      done && { act: CLONE, label: "Kopyala", ...(g.running ? first : {}) },
    ], [
      done && { act: RESIZE, label: "Boyut" },
      done && g.unused && g.running && g.stage === "ready" && { act: "grow", label: "Bölümü büyüt", main: "primary" },
      done && { act: ADDDISK, label: "Disk ekle" },
      done && data.pve.bridges.length > 0 && { act: ADDNET, label: "Ağ kartı ekle" },
      done && { act: SETTINGS, label: "Ayarları değiştir" },
    ], [
      known(g) ? { act: "open", label: "Sunucuyu aç", main: "yes" } : g.stage === "ready" && g.ip && g.user && data.keys.some(k => k.fp === g.key) && { act: "add", label: "KeyLab'a ekle", main: "primary" },
    ], [
      may && g.mine && !boot && { act: "delete", label: "Sil", danger: true, ...(g.running ? first : {}) },
    ]].map(list => list.filter(Boolean));
  }
  const hostActions = can => (!can ? [] : [[
    { act: GETISO, label: "ISO indir", off: !isoStores(data.pve).length }, { act: PLAN, label: "Yedek zamanla" }, { act: ADDSTORE, label: "Depo ekle" },
  ], [
    { act: "new", label: "Yeni VM", off: blockers(data.pve).length > 0 }, { act: "newct", label: "Yeni container", off: ctBlockers(data.pve).length > 0 },
  ], [
    { act: UPDATE, label: "Sunucuyu güncelle", off: upgrading() }, { act: REBOOT, label: "Sunucuyu yeniden başlat", danger: true, ...(data.pve.cluster ? { off: true, hint: "Küme" } : { off: upgrading() }) },
  ]]);
  const upgrading = () => !!(data.pve.update && data.pve.update.running);

  function buttonsHtml(g, can) {
    const list = actionsFor(g, can).flat();
    return list.length ? `<div class="app-btns">${list.filter(i => i.main).map(i => btn(i.act, i.label, i.main === "primary" ? "primary" : "")).join("")}<button type="button" class="btn sm" data-pvemenu aria-haspopup="menu" aria-label="Bütün işlemler">⋯</button></div>` : "";
  }

  function snapsHtml(g, can) {
    const list = g.snapshots || [], take = settled(g, can);
    if (!list.length && !take) return "";
    return `<div class="vm-snaps small">${list.length ? `<ul>${list.map(s => `<li data-snap="${esc(s.name)}"><code>${esc(s.name)}</code> <span class="muted">${when(s.time)}</span>${s.ram ? ` ${badge("plain", "bellek dahil")}` : ""}${s.ready ? "" : ` ${badge("warn", "yarım kalmış")}`}
      ${can && g.target ? `<span class="app-btns">${s.ready ? btn(BACK, SNAPS[BACK][0]) : ""}${btn(UNSNAP, "Sil")}</span>` : ""}</li>`).join("")}</ul>` : '<div class="muted">Snapshot yok.</div>'}${take ? btn(SNAP, SNAPS[SNAP][0]) : ""}</div>`;
  }

  const choose = (name, list, label) => `<label class="small"><span class="muted">${label}</span> <select data-pvef="${name}">${list.map(([v, t]) => opt(v, t, v === String(ask.f[name]))).join("")}</select></label>`;
  const type = (name, label, more = "") => `<label class="small"><span class="muted">${label}</span> <input data-pvef="${name}" value="${esc(ask.f[name])}" autocomplete="off" autocapitalize="off" spellcheck="false" ${more}></label>`;
  const tick = (name, label) => `<label class="small"><input type="checkbox" data-pvef="${name}"${ask.f[name] ? " checked" : ""}> ${label}</label>`;
  const diskStores = kind => [...(kind === "ct" ? data.pve.ctStores : data.pve.stores) || []].sort((x, y) => y.free - x.free);
  const storeSelect = (list, label) => (list.length ? choose("store", list.map(s => [s.name, `${s.name} · ${s.free} GB`]), label) : warn("Uygun depo yok."));
  const frame = (title, fields, note, label, ok = true) => `<div class="vm-ask"><b>${title}</b><div class="vm-size">${fields}</div><div class="small muted">${note}</div><div class="app-btns"><button type="button" class="btn sm primary" data-pve="yes"${ok ? "" : " disabled"}>${label}</button>${btn("no", "Vazgeç")}</div></div>`;

  const mounts = g => g.kind === "ct" || g.mine && g.running; // VM'de diski yalnız KeyLab'ın kurduğu açık VM'in içine bağlayabiliriz

  function moreAskHtml(g) {
    const ct = g.kind === "ct", f = ask.f;
    if (ask.op === SETTINGS) return frame("Ayarlar", `${choose("onboot", [["1", "Evet"], ["0", "Hayır"]], "Sunucuyla birlikte başlasın")}${ct ? `${choose("addr", [...(g.net ? [] : [["", "Ayarlı değil"]]), ["dhcp", "Otomatik (DHCP)"], ["fixed", "Sabit IP"]], "Adres")}${f.addr === "fixed" ? type("ip", "IP adresi", 'maxlength="18" placeholder="192.168.1.50"') + type("gw", "Ağ geçidi", 'maxlength="15" placeholder="192.168.1.1"') : ""}`
      : choose("cd", [["", "Yok"], ...[...new Set([...(data.pve.cds || []), ...(g.cd ? [g.cd] : [])])].map(i => [i, i])], "Takılı ISO")}`,
    ct ? "Adres hemen değişir; eski adresten ulaşılamaz. Bu container KeyLab'da sunucu olarak kayıtlıysa oradaki adresi de değiştirin." : "Kurulu VM açılış sırasını değiştirmez; ISO'dan açmak için Konsol'da açılış menüsünü kullanın.", "Uygula");
    const stores = diskStores(g.kind);
    if (ask.op === ADDDISK) return frame("Yeni disk", `${type("size", "Disk (GB)", 'type="number" min="1" step="1" inputmode="numeric"')}${storeSelect(stores, "Diskin deposu")}${mounts(g) ? type("path", "Bağlanacağı klasör", 'maxlength="200" placeholder="/mnt/veri"') : ""}`,
      ct ? "Klasör boş olmalı; yoksa açılır. Ek diski olan container'ın yedeği üstüne yazılamaz, yalnız ayrı geri yüklenir." : mounts(g) ? "Yeni disk biçimlendirilir ve bu klasöre bağlanır; VM açılırken kendiliğinden bağlanır. Klasör boş olmalı; yoksa açılır. Alanı boş bırakırsanız disk biçimlendirilmeden eklenir."
        : g.mine ? "VM'in içinde boş bir disk olarak görünür; biçimlendirip bağlamak size kalır. KeyLab'ın bir klasöre bağlaması için önce VM'i başlatın." : "VM'in içinde boş bir disk olarak görünür; biçimlendirip bağlamak size kalır.", "Disk ekle", stores.length > 0);
    return frame("Kopyala", `${type("name", "Kopyanın adı", 'maxlength="40"')}${storeSelect(stores, "Diskin deposu")}`,
      g.mine ? "Bütün diskleri kopyalanır, aslı değişmez. Kopyanın makine kimliği ve SSH sunucu anahtarı yenilenir; kapalı gelir. Bitene kadar KeyLab'ı kapatmayın." : "Bütün diskleri kopyalanır, aslı değişmez; kopya kapalı gelir. KeyLab kurmadığı için içindeki SSH sunucu anahtarı ve ayarlar aslıyla aynı kalır. Bitene kadar KeyLab'ı kapatmayın.", "Kopyala", stores.length > 0);
  }

  const CUT = "Ağ bağlantısı bir an kesilir. KeyLab'a ya da internete bu makine üzerinden ulaşıyorsanız (sanal yönlendirici, VPN) erişiminiz kopabilir.";
  function netAskHtml(g) {
    const ct = g.kind === "ct", n = ask.net, f = ask.f;
    if (ask.op === DELNET) return `<div class="vm-ask"><b>Ağ kartı silinsin mi?</b><div class="small"><code>${esc(n.name)}</code> ${esc(n.bridge)} <code>${esc(n.mac)}</code></div><div class="small muted">${g.nets.length === 1 ? "Bu, makinenin tek ağ kartı: silinince ağdan ulaşılamaz." : "Makineye bu kartın ağından ulaşılamaz."} <span>${CUT}</span></div>
      <div class="app-btns"><button type="button" class="btn sm dangerbtn" data-pve="yes">Kartı sil</button>${btn("no", "Vazgeç")}</div></div>`;
    const bridges = [...new Set([...data.pve.bridges, ...(n && n.bridge ? [n.bridge] : [])])].map(b => [b, b]);
    const common = `${choose("bridge", bridges, "Ağ köprüsü")}${type("vlan", "VLAN (yoksa boş)", 'type="number" min="1" max="4094" step="1" inputmode="numeric"')}`;
    if (ask.op === EDITNET) return frame("Ağ kartını değiştir", `${common}${choose("up", [["1", "Bağlı"], ["0", "Kesik"]], "Kablo")}`, CUT, "Uygula");
    return frame("Yeni ağ kartı", `${common}${ct ? `${choose("addr", [["dhcp", "Otomatik (DHCP)"], ["fixed", "Sabit IP"], ["", "Adressiz"]], "Adres")}${f.addr === "fixed" ? type("ip", "IP adresi", 'maxlength="18" placeholder="10.0.0.5/24"') : ""}` : ""}`,
      ct ? "Ağ geçidi yalnız ilk kartta ayarlanır. Container açıksa kart hemen takılır." : "VM'in içinde yeni kartı ayrıca ayarlamanız gerekebilir; KeyLab içindeki ağ ayarına dokunmaz.", "Kartı ekle");
  }
  const netHtml = (n, edit) => `<li data-net="${esc(n.name)}"><span class="muted">Ağ kartı:</span> <code>${esc(n.name)}</code> ${esc(n.bridge)}${n.vlan ? ` <span class="muted">VLAN ${esc(n.vlan)}</span>` : ""}${n.address ? ` <code>${esc(n.address)}</code>` : ""} <code class="muted">${esc(n.mac)}</code>${n.up ? "" : ` ${badge("warn", "kablo kesik")}`}${edit ? ` ${btn(EDITNET, "Değiştir")}${btn(DELNET, "Sil")}` : ""}</li>`;

  const growsInside = (g, d) => g.mine && g.running && !!d.path; // KeyLab'ın bağladığı disk: klasör de büyür
  const targets = (g, d) => diskStores(g.kind).filter(s => s.name !== d.store);
  const allDisks = g => [...(g.root ? [g.root] : []), ...(g.disks || [])];
  function diskAskHtml(g) {
    const d = ask.disk, ct = g.kind === "ct", which = `<code>${esc(d.name)}</code> ${esc(d.size)} GB${d.path ? ` <code>${esc(d.path)}</code>` : ""}`;
    if (ask.op === GROWDISK) return frame("Diski büyüt", `<span>${which}</span>${type("size", "Yeni boyut (GB)", `type="number" min="${esc(d.size)}" step="1" inputmode="numeric"`)}`,
      ct ? "Disk yalnız büyür, geri küçültülemez. Klasör de hemen büyür." : growsInside(g, d) ? "Disk yalnız büyür, geri küçültülemez. Klasör de VM kapatılmadan büyür." : "Disk yalnız büyür, geri küçültülemez. VM'in içindeki dosya sistemi kendiliğinden büyümez.", "Büyüt");
    const list = targets(g, d), to = list.find(s => s.name === ask.f.store);
    return `${frame("Diski taşı", `<span>${which} <span class="muted">${esc(d.store)}</span></span>${storeSelect(list, "Yeni depo")}`,
      ct ? "Taşıma bitince eski kopya silinir. Büyük diskte uzun sürer; bitene kadar KeyLab'ı kapatmayın." : "VM açık kalabilir. Taşıma bitince eski kopya silinir. Büyük diskte uzun sürer; bitene kadar KeyLab'ı kapatmayın.", "Taşı", list.length > 0)}${to && to.free < d.size ? warn("Depodaki boş yer diskin boyutundan az. Depo dolarsa taşıma yarıda kalır, aynı depodaki makineler de etkilenebilir.") : ""}${(g.snapshots || []).length ? '<div class="small muted">Snapshot\'ta geçen disk taşınmaz; önce snapshot\'ı silin.</div>' : ""}`;
  }
  function diskBtns(g, d, extra) {
    const one = (act, label, off) => `<button type="button" class="btn sm" data-pve="${act}" data-disk="${esc(d.name)}"${off ? " disabled" : ""}>${label}</button>`, ct = g.kind === "ct", move = d.store && targets(g, d).length > 0;
    return ` ${extra && d.store ? one(GROWDISK, "Büyüt") : ""}${move ? one(MOVEDISK, "Taşı", ct && g.running) : ""}${extra ? one(DELDISK, "Sil", g.running) : ""}${g.running && (extra || move && ct) ? ` <span class="muted">${ct && move ? extra ? "Taşımak ve silmek için önce kapatın" : "Önce kapatın" : d.store ? "Silmek için önce kapatın" : "Önce kapatın"}</span>` : ""}`;
  }
  const where = d => `${d.path ? ` <code>${esc(d.path)}</code>` : ""}${d.store ? ` <span class="muted">${esc(d.store)}</span>` : ""}`;

  const fact = (label, value) => `<li><span class="muted">${label}</span> ${value}</li>`;
  function hardwareHtml(g, can) {
    const edit = settled(g, can);
    return `<div class="vm-snaps small"><ul>${fact("İşlemci çekirdeği", `<b>${esc(g.cores)}</b>`)}${fact("Bellek", `<b>${gb(g.memory)} GB</b>`)}${fact("Disk", `<b>${esc(g.disk)} GB</b>${g.root ? where(g.root) + (edit ? diskBtns(g, g.root, false) : "") : ""}`)}
      ${(g.disks || []).map(d => fact("Ek disk:", `<code>${esc(d.name)}</code> ${esc(d.size)} GB${where(d)}${edit ? diskBtns(g, d, true) : ""}`)).join("")}
      ${(g.nets || []).map(n => netHtml(n, edit)).join("")}</ul>
      ${edit ? `<span class="app-btns">${btn(RESIZE, "Boyut")}${btn(ADDDISK, "Disk ekle")}${data.pve.bridges.length ? btn(ADDNET, "Ağ kartı ekle") : ""}</span>` : ""}</div>`;
  }
  function settingsHtml(g, can) {
    const edit = settled(g, can);
    if (!edit && !g.onboot && !g.cd && !g.net) return "";
    return `<div class="vm-snaps small"><ul>${fact("Sunucuyla birlikte başlar:", `<b>${g.onboot ? "Evet" : "Hayır"}</b>`)}
      ${g.net ? fact("Adres:", g.net === "dhcp" ? "<span>Otomatik (DHCP)</span>" : `<code>${esc(g.net)}</code>`) : ""}${g.cd ? fact("Takılı ISO:", `<code>${esc(g.cd)}</code>`) : ""}</ul>
      ${edit ? btn(SETTINGS, "Değiştir") : ""}</div>`;
  }

  const dumpHtml = (b, name = "") => `<b>${when(b.time)}</b> <span class="muted">${size(b.size)} · ${esc(b.vol.split(":")[0])}</span>${b.note && b.note !== name ? ` <code>${esc(b.note)}</code>` : ""}${b.protected ? ` ${badge("plain", "korumalı")}` : ""}`;
  const dumpRow = (b, name, acts) => `<li data-vol="${esc(b.vol)}">${dumpHtml(b, name)}${acts.length ? `<span class="app-btns">${acts.join("")}</span>` : ""}</li>`;
  const dumpActs = (b, can, over) => (can ? [btn(RESTORE, BACKS[RESTORE][0]), over ? btn(OVER, BACKS[OVER][0]) : "", btn(GUARD, b.protected ? "Korumayı kaldır" : "Koru"), b.protected ? "" : btn(UNBACK, "Sil")] : []);

  function backupsHtml(g, can) {
    const list = (data.pve.backups || []).filter(b => b.kind === g.kind && b.guest === g.id), take = settled(g, can);
    if (!list.length && !take) return "";
    return `<div class="vm-snaps vm-backs small">${list.length ? `<ul>${list.map(b => dumpRow(b, g.name, dumpActs(b, can, g.target && !g.running))).join("")}</ul>` : '<div class="muted">Yedek yok.</div>'}
      ${list.length && can && g.running ? "<div class=\"muted\">Yedeği bunun üstüne yazmak için önce kapatın.</div>" : ""}${!take ? "" : (data.pve.backupStores || []).length ? btn(BACKUP, BACKS[BACKUP][0]) : '<div class="muted">Yedek tutabilen depo yok. Proxmox\'ta Datacenter > Storage altında bir deponun Content listesine Backup ekleyin.</div>'}</div>`;
  }

  // listede konuğu kalmamış yedekler
  const orphans = w => (w.backups || []).filter(b => !w.guests.some(g => g.id === b.guest && g.kind === b.kind));
  function orphansHtml(w, can) {
    const list = orphans(w);
    return list.length ? `<details class="vm-snaps vm-orphans small" data-fold="orphans"${unfolded.has("orphans") ? " open" : ""}><summary>Silinmiş VM ve container'ların yedekleri <b>${list.length}</b></summary><ul>${list.map(b => (ask && !ask.id && ask.vol === b.vol && can ? `<li data-vol="${esc(b.vol)}">${backAskHtml()}</li>`
      : `<li data-vol="${esc(b.vol)}"><span class="tag">${b.kind === "ct" ? "CT" : "VM"}</span> <span class="mono">${esc(b.guest)}</span> ${dumpHtml(b)}${work && work.vol === b.vol ? ` ${badge("info", work.text)}` : ""}${can && !work ? `<span class="app-btns">${dumpActs(b, can, false).join("")}</span>` : ""}</li>`)).join("")}</ul></details>` : "";
  }

  const stateOf = g => (work && work.id === g.id ? ["info", work.text] : g.stage === "installing" ? ["info", "kuruluyor"] : g.stage === "finish" ? ["warn", "tamamlanmayı bekliyor"] : g.stage === "broken" ? ["warn", "yarım kaldı"] : g.running ? ["ok", "çalışıyor"] : ["plain", "kapalı"]);
  const memory = g => (g.running && g.memory && g.stage !== "installing" ? `<span>bellek</span> ${gb(g.memoryUsed)} / ${gb(g.memory)} GB<progress max="${esc(g.memory)}" value="${esc(Math.min(g.memory, g.memoryUsed))}"></progress>` : `<span>bellek</span> ${gb(g.memory)} GB`);

  function summaryHtml(g) {
    return `<div class="small muted"><span class="mono">${esc(g.id)}</span> · ${esc(g.cores)} <span>çekirdek</span> · <span>disk</span> ${esc(g.disk)} GB</div>
      <div class="small muted">${memory(g)}</div>
      ${g.running && g.uptime ? `<div class="small muted"><span>açılış:</span> ${esc(ago(new Date((data.pve.read - g.uptime) * 1000).toISOString()))}</div>` : ""}
      ${g.running ? chart(g.series) : ""}
      ${g.checks.length ? `<div class="set-badges">${g.checks.map(c => `<span class="badge ${RESULT[c.result][0]}"${c.text ? ` title="${esc(c.text)}"` : ""}><span>${CHECK[c.id]}</span> <span>${RESULT[c.result][1]}</span></span>`).join("")}</div>` : ""}
      ${g.checks.filter(c => c.result === "problem" && c.text).map(c => `<div class="small set-warn"><span>${CHECK[c.id]}:</span> <code>${esc(c.text)}</code></div>`).join("")}
      ${g.hostKey && !known(g) ? `<details class="small muted"><summary>Sunucu anahtarı</summary><span>İlk bağlantıda bununla karşılaştırın:</span> <code>${esc(g.hostKey)}</code></details>` : ""}`;
  }

  // seçilen makine: ad, düğmeler (ya da sorulan soru), uyarılar, sekmeler
  function detailHtml(g, can) {
    const on = work && work.id === g.id, state = stateOf(g), asking = ask && ask.id === g.id && can, free = can && !work && !asking;
    const lostKey = g.stage === "ready" && g.ip && g.user && !known(g) && !data.keys.some(k => k.fp === g.key), count = n => ` <b>${n}</b>`;
    const tabs = [["sum", "Özet", summaryHtml(g)], ["hw", "Donanım", hardwareHtml(g, free)], ["snap", `<span>Snapshot'lar</span>${count((g.snapshots || []).length)}`, snapsHtml(g, free)],
      ["back", `<span>Yedekler</span>${count((data.pve.backups || []).filter(b => b.kind === g.kind && b.guest === g.id).length)}`, backupsHtml(g, free)], ["set", "Ayarlar", settingsHtml(g, free)]].filter(t => t[2]), now = tabs.some(t => t[0] === tab) ? tab : "sum";
    return `<section class="card vm-detail${g.running ? "" : " off"}" data-guest="${esc(g.id)}"><div class="card-head" data-pvehead><div class="vm-name"><span class="tag">${g.kind === "ct" ? "CT" : "VM"}</span><b>${esc(g.name)}</b>${badge(state[0], state[1])}</div>${g.ip ? `<code class="small">${esc(g.ip)}</code>` : ""}</div>
      <div class="card-body">
      ${on ? (g.running && g.kind === "vm" && work.action === FINISH ? `<div class="app-btns">${btn("console", "Konsol")}</div>` : "") : asking ? askHtml(g) : buttonsHtml(g, can && !work)}
      ${g.pending ? warn("Yeni bir ayar bekliyor: yeniden başlatınca geçerli olur.") : ""}
      ${g.unused ? `<div class="small set-warn"><span>Diskte kullanılmayan alan:</span> ${esc(g.unused)} GB</div>` : ""}
      ${g.stage === "installing" ? "<ol class=\"small\"><li>Konsol'u açın.</li><li>\"Continue with autoinstall?\" sorusu duruyorsa \"yes yaz\" düğmesine basın.</li><li>Kurulum bitince VM kendini kapatır; o zaman \"Sunucudan oku\" deyin.</li></ol>" : ""}
      ${g.stage === "broken" ? warn("Kurulumu yarım kaldı: kapatıp silin, sonra yeniden açın.") : ""}
      ${g.stage === "finish" ? '<div class="small muted">Kurulum bitti gibi görünüyor. "Kurulumu tamamla" VM\'i açar, kurulduğunu doğrular ve kurulum ISO\'larını çıkarır.</div>' : ""}
      ${lostKey ? warn("İçine konan SSH anahtarı bu bilgisayarda bulunamadı. Sunucuyu \"Sunucu ekle\" sayfasından ekleyip anahtarını seçin.") : ""}
      <div class="tabs pve-tabs" role="tablist">${tabs.map(([id, label]) => `<button type="button" role="tab" data-pvetab="${id}" aria-selected="${id === now}">${label}</button>`).join("")}</div>
      ${tabs.map(([id, , html]) => `<div class="pve-panel" role="tabpanel" data-panel="${id}"${id === now ? "" : " hidden"}>${html}</div>`).join("")}</div></section>`;
  }

  // sunucu sayfasındaki küçük kart: tıklayınca ayrıntı açılır
  function miniHtml(g) {
    const state = stateOf(g);
    return `<li class="vm-card mini${g.running ? "" : " off"}"><button type="button" data-pick="${esc(g.id)}"><span class="vm-name"><span class="tag">${g.kind === "ct" ? "CT" : "VM"}</span><b>${esc(g.name)}</b>${badge(state[0], state[1])}</span><span class="small muted">${g.ip ? `<code>${esc(g.ip)}</code>` : `<span class="mono">${esc(g.id)}</span>`}</span><span class="small muted">${memory(g)}</span></button></li>`;
  }

  function sideHtml(w) {
    const row = g => { const st = stateOf(g); return `<li data-find="${esc(`${g.name} ${g.id} ${g.ip}`.toLowerCase())}"><button type="button" class="pve-row${g.running ? " on" : ""}" data-pick="${esc(g.id)}"${g.id === sel ? ' aria-current="true"' : ""}><span class="dot" aria-hidden="true"></span><span class="pve-rname">${esc(g.name)}<small>${st[1]}</small></span><span class="mono muted">${esc(g.id)}</span></button></li>`; };
    const group = (title, list) => (list.length ? `<h3 class="small muted">${title}</h3><ul>${list.map(row).join("")}</ul>` : "");
    return `<nav class="card pve-side" aria-label="Makineler">${w.guests.length >= MANY ? `<input type="search" data-pvefind value="${esc(find)}" placeholder="Makine ara…" aria-label="Makine ara…" autocomplete="off" spellcheck="false">` : ""}
      <div class="pve-list"><ul><li><button type="button" class="pve-row host" data-pick=""${sel ? "" : ' aria-current="true"'}><span class="pve-rname">Sunucu<small>depolar, yedekler, görevler</small></span>${sickPools(w).length ? badge("warn", "ZFS uyarısı") : ""}</button></li></ul>${group("VM", w.guests.filter(g => g.kind !== "ct"))}${group("Container", w.guests.filter(g => g.kind === "ct"))}<div class="small muted" data-pvenone hidden>Eşleşen makine yok.</div></div></nav>`;
  }
  // arama satırları gizler, yeniden çizmez: yazarken odak yerinde kalır
  function filter() {
    const rows = [...box.querySelectorAll("[data-find]")], q = find.trim().toLowerCase();
    for (const li of rows) li.hidden = !li.dataset.find.includes(q);
    const none = $("[data-pvenone]", box);
    if (none) none.hidden = !rows.length || rows.some(li => !li.hidden);
  }
  /* ---- genel bakış ---- */
  const meter = (label, value, used, total) => `<div class="pve-meter small"><div>${label} <span class="muted">${value}</span></div><progress max="${esc(total || 1)}" value="${esc(Math.min(used, total || 1))}"${total && used / total >= 0.9 ? ' class="full"' : ""}></progress></div>`;
  const isoStores = w => (w.storages || []).filter(s => s.iso).sort((a, b) => b.free - a.free);

  function isosHtml(w, can) {
    const stores = isoStores(w), asking = can && ask && ask.op === GETISO, on = work && [GETISO, DELISO].includes(work.action);
    const row = i => `<li data-iso="${esc(i)}"><code>${esc(i)}</code>${!can ? "" : ask && ask.op === DELISO && ask.vol === i ? `<div class="vm-ask"><b>ISO silinsin mi?</b><div class="small muted">Depodan silinir; gerekirse en yeni sürümü yeniden indirirsiniz. Bir VM kullanıyorsa silinmez.</div><div class="app-btns"><button type="button" class="btn sm primary" data-pve="yes">Sil</button>${btn("no", "Vazgeç")}</div></div>` : work ? "" : ` ${btn(DELISO, "Sil")}`}</li>`;
    return `<details class="vm-snaps small" data-fold="isos"${unfolded.has("isos") || !w.isos.length || asking || on || (ask && ask.op === DELISO) ? " open" : ""}><summary>Ubuntu Server ISO'ları <b>${w.isos.length}</b>${on ? ` ${badge("info", work.text)}` : ""}</summary>${w.isos.length ? `<ul>${w.isos.map(row).join("")}</ul>` : ""}
      ${asking ? `<div class="vm-ask"><b>Ubuntu Server ISO'su indirilsin mi?</b><label class="small"><span class="muted">Sürüm</span> <select data-pvever>${UBUNTUS.map(v => opt(v, `Ubuntu ${v}`, v === ask.ver)).join("")}</select></label>
        <label class="small"><span class="muted">Depo</span> <select data-pvestore>${stores.map(s => opt(s.name, `${s.name} · ${s.free} GB`, s.name === ask.store)).join("")}</select></label>
        <div class="small muted">3-4 GB, releases.ubuntu.com'dan doğrudan Proxmox sunucusuna iner ve özeti doğrulanır. Bitene kadar KeyLab'ı kapatmayın.</div><div class="app-btns"><button type="button" class="btn sm primary" data-pve="yes">İndir</button>${btn("no", "Vazgeç")}</div></div>`
      : !can || work ? "" : stores.length ? btn(GETISO, "ISO indir") : '<div class="muted">ISO tutabilen etkin depo yok. Proxmox\'ta Datacenter > Storage altında bir deponun Content listesine ISO image ekleyin.</div>'}</details>`;
  }

  const whenHtml = w => { // "mon,wed 03:00" ya da "03:00"; başka biçim olduğu gibi yazılır
    const m = /^(?:((?:mon|tue|wed|thu|fri|sat|sun)(?:,(?:mon|tue|wed|thu|fri|sat|sun))*) )?(\d{2}:\d{2})$/.exec(w);
    return m ? `${m[1] ? m[1].split(",").map(d => `<span>${DAYS[d]}</span>`).join(" ") : "<span>Her gün</span>"} <b>${m[2]}</b>` : `<code>${esc(w)}</code>`;
  };
  const clock = sec => { const d = new Date(sec * 1000); return `${two(d.getDate())}.${two(d.getMonth() + 1)} ${two(d.getHours())}:${two(d.getMinutes())}`; };
  const own = j => /^keylab-[1-9]\d{0,3}$/.test(j.id);

  function planAskHtml(w) {
    const stores = w.backupStores || [], f = ask.f;
    return `<div class="vm-ask"><b>Yeni zamanlanmış yedek</b><div class="vm-size">${choose("days", [["her", "Her gün"], ["sec", "Seçtiğim günler"]], "Gün")}${type("time", "Saat", 'type="time"')}${type("keep", "Saklanacak yedek", 'type="number" min="1" max="999" step="1" inputmode="numeric"')}${storeSelect(stores, "Yedeğin deposu")}${choose("who", [["hepsi", "Hepsi"], ["sec", "Seçtiklerim"]], "Hangileri")}</div>
      ${f.days === "sec" ? `<div class="app-btns">${Object.entries(DAYS).map(([d, t]) => tick(d, `<span>${t}</span>`)).join("")}</div>` : ""}${f.who === "sec" ? `<div class="app-btns">${w.guests.map(g => tick("g" + g.id, `<span class="mono">${esc(g.id)}</span> <span>${esc(g.name)}</span>`)).join("")}</div>` : ""}
      <div class="small muted">Her yedekten sonra bu depoda VM ya da container başına yalnız son yedekler kalır: elle aldığınız eski yedekler de silinir. Saklamak istediğiniz yedekte Koru düğmesine basın. Saat, Proxmox sunucusunun saatidir.</div><div class="app-btns"><button type="button" class="btn sm primary" data-pve="yes"${stores.length ? "" : " disabled"}>Zamanla</button>${btn("no", "Vazgeç")}</div></div>`;
  }

  function plansHtml(w, can) {
    const list = w.schedules || [], on = work && [PLAN, UNPLAN, PAUSE].includes(work.action), asking = can && ask && [PLAN, UNPLAN].includes(ask.op);
    if (!list.length && !can) return "";
    return `<details class="vm-snaps small" data-fold="plans"${unfolded.has("plans") || asking || on ? " open" : ""}><summary>Zamanlanmış yedekler <b>${list.length}</b>${on ? ` ${badge("info", work.text)}` : ""}</summary>${list.length ? `<ul>${list.map(j => `<li data-plan="${esc(j.id)}">${whenHtml(j.when)} <span class="muted">${esc(j.store)}</span> ${j.all ? "<span>Hepsi</span>" : `<span class="mono">${esc(j.guests.join(", "))}</span>`}${j.keep ? ` <span class="muted"><span>saklanan:</span> ${esc(j.keep)}</span>` : ""}${j.on ? (j.next ? ` <span class="muted"><span>sıradaki:</span> ${clock(j.next)}</span>` : "") : ` ${badge("plain", "kapalı")}`}
      ${!own(j) ? '<div class="muted">Proxmox\'ta açılmış; oradan değiştirilir.</div>' : asking && ask.op === UNPLAN && ask.vol === j.id ? `<div class="vm-ask"><b>Zamanlama silinsin mi?</b><div class="small muted">Alınmış yedekler durur.</div><div class="app-btns"><button type="button" class="btn sm primary" data-pve="yes">Sil</button>${btn("no", "Vazgeç")}</div></div>` : can && !work ? ` ${btn(PAUSE, j.on ? "Duraklat" : "Sürdür")}${btn(UNPLAN, "Sil")}` : ""}</li>`).join("")}</ul>` : '<div class="muted">Zamanlanmış yedek yok.</div>'}
      ${asking && ask.op === PLAN ? planAskHtml(w) : can && !work ? btn(PLAN, "Yedek zamanla") : ""}</details>`;
  }

  const ticks = list => `<div class="app-btns">${list.map(k => tick(k, `<span>${HOLDS[k]}</span>`)).join("")}</div>`;
  const askBtns = (text, no = "Vazgeç") => `<div class="app-btns"><button type="button" class="btn sm primary" data-pve="yes">${text}</button>${btn("no", no)}</div>`;
  const STORE_WHERE = {
    nfs: () => type("host", "Sunucu", 'maxlength="253" placeholder="192.168.1.5"') + type("path", "Paylaşılan klasör", 'maxlength="200" placeholder="/volume1/yedek"'),
    smb: () => type("host", "Sunucu", 'maxlength="253" placeholder="192.168.1.5"') + type("share", "Paylaşım adı", 'maxlength="80" placeholder="yedek"') + type("user", "Kullanıcı (yoksa boş)", 'maxlength="64"'),
    klasor: () => type("path", "Sunucudaki klasör", 'maxlength="200" placeholder="/mnt/disk1"'),
  };
  const STORE_NOTE = {
    nfs: "Paylaşımda Proxmox sunucusunun adresine yazma izni verin. Oradaki dosyalara dokunulmaz; bağlanamazsa depo eklenmez.",
    smb: "Windows ya da NAS paylaşımı. Kullanıcı yazarsanız parolası terminalde sorulur ve KeyLab'da saklanmaz. Oradaki dosyalara dokunulmaz; bağlanamazsa depo eklenmez.",
    klasor: "Klasör sunucuda var olmalı. Ayrı bir diskteyse disk takılı değilken Proxmox bu depoya yazmaz. İçindeki dosyalara dokunulmaz.",
  };
  // depo satırı: doluluk, yeri, içeriği; düzenleme ve kaldırma sorusu aynı satırda açılır
  const backupsIn = (w, name) => (w.backups || []).filter(b => b.vol.startsWith(name + ":"));
  // depo, içindekiler ve diski: yalnız diskini tek başına kullanan depoda
  function killHtml(s, w) {
    const list = backupsIn(w, s.name), kept = list.some(b => b.protected), disks = s.disks.map(p => hostDisk(p) || { path: p, model: "", size: 0 });
    return `<div class="vm-ask"><b>Depo diskiyle birlikte silinsin mi?</b><div class="small"><span>Boşaltılacak disk:</span> ${disks.map(d => `<code>${esc(d.path)}</code> ${esc(d.model)}${d.size ? ` <span class="muted">${esc(d.size)} GB</span>` : ""}`).join(", ")}</div>${list.length ? `<div class="small"><span>Silinecek yedek:</span> <b>${list.length}</b></div>` : ""}
      ${kept ? warn("İçinde korumalı yedek var. Önce yedeğin korumasını kaldırın.") : warn("Depodaki her şey silinir: yedekler, ISO'lar ve kendi koyduğunuz dosyalar. Geri alınamaz.")}
      <div class="app-btns"><button type="button" class="btn sm dangerbtn" data-pve="yes"${kept ? " disabled" : ""}>Depoyu ve diski sil</button>${btn("no", "Vazgeç")}</div></div>`;
  }
  function storeHtml(s, w, can) {
    const q = can && ask && ask.vol === s.name && [EDITSTORE, DROPSTORE, KILLSTORE].includes(ask.op) ? ask.op : "", on = work && work.store === s.name, used = s.used || [], plan = (w.schedules || []).some(j => j.store === s.name), held = used.length > 0 || plan;
    const why = used.length ? `<span>Şu makineler kullanıyor:</span> <span class="mono">${esc(used.join(", "))}</span>` : plan ? "Zamanlanmış yedek bu depoya yazıyor." : "";
    const kinds = (s.content || []).map(c => `<span>${HOLDS[c] || esc(c)}</span>`).join(", ");
    return `<li data-store="${esc(s.name)}"${q ? ' class="asking"' : ""}>${s.active ? meter(`<code>${esc(s.name)}</code>`, `${esc(s.type)} · ${esc(s.total - s.free)} / ${esc(s.total)} GB`, s.total - s.free, s.total) : `<div class="small${s.off ? "" : " set-warn"}"><code>${esc(s.name)}</code> ${s.off ? badge("plain", "kapalı") : "<span>deposu etkin değil.</span>"}</div>`}
      ${s.where || kinds ? `<div class="small muted">${s.where ? `<code>${esc(s.where)}</code>` : ""}${s.where && kinds ? " · " : ""}${kinds}</div>` : ""}
      ${q === EDITSTORE ? `<div class="vm-ask"><b>Depoyu düzenle</b>${holdsOf(s.type).length ? ticks(holdsOf(s.type)) : ""}<div class="app-btns">${tick("on", "<span>Depo açık</span>")}</div>${why ? `<div class="small muted">${why} <span>Kullanılan içerik çıkarılamaz, depo kapatılamaz.</span></div>` : ""}${askBtns("Kaydet")}</div>`
      : q === DROPSTORE ? `<div class="vm-ask"><b>Depo kaldırılsın mı?</b><div class="small muted">Yalnız Proxmox'taki kaydı silinir; içindeki dosyalar ve yedekler durur. Yeniden ekleyince geri görünürler.</div>${askBtns("Kaldır")}</div>`
      : q === KILLSTORE ? killHtml(s, w)
      : on ? badge("info", work.text) : can && !work ? `<div class="app-btns">${btn(EDITSTORE, "Düzenle")}${s.name === "local" ? "" : held ? `<button type="button" class="btn sm" disabled>Kaldır</button> <span class="small muted">${why}</span>` : `${btn(DROPSTORE, "Kaldır")}${s.active && (s.disks || []).length ? btn(KILLSTORE, "Diskiyle sil") : ""}`}</div>` : ""}</li>`;
  }
  function storesHtml(w, can) {
    const all = w.storages || [], adding = can && ask && ask.op === ADDSTORE, f = adding && ask.f;
    return `${all.length ? `<h3 class="small muted">Depolar</h3><ul class="pve-meters">${[...all].sort((x, y) => y.active - x.active).map(s => storeHtml(s, w, can)).join("")}</ul>` : ""}
      ${adding ? `<div class="vm-ask"><b>Depo ekle</b><div class="vm-size">${choose("kind", [["nfs", "NFS"], ["smb", "SMB / CIFS"], ["klasor", "Sunucudaki klasör"]], "Tür")}${type("name", "Depo adı", 'maxlength="40" placeholder="nas"')}${STORE_WHERE[f.kind]()}</div>${ticks(Object.keys(HOLDS))}
      <div class="small muted">${STORE_NOTE[f.kind]}</div>${askBtns("Ekle")}</div>` : work && [ADDSTORE, ADDSMB].includes(work.action) ? badge("info", work.text) : can && !work ? `<div>${btn(ADDSTORE, "Depo ekle")}</div>` : ""}`;
  }

  const DISKTYPES = [["ext4", "Dosya deposu (ext4)"], ["lvmthin", "VM diskleri (LVM-thin)"], ["zfs", "VM diskleri (ZFS)"]];
  const DISKNOTE = { ext4: "Yedekler, ISO'lar ve şablonlar için. VM diski de tutar.", lvmthin: "VM ve container diskleri için; snapshot destekler. Yedek ve ISO tutmaz.", zfs: "VM ve container diskleri için; snapshot destekler, bozulan veriyi fark eder ama daha çok bellek kullanır." };
  const MIRRORGAP = 16 * 1024 ** 2; // zpool, boyutu bundan çok farklı diskleri aynalamaz
  const isFree = d => !d.used && !d.busy && !d.guests.length;
  const twins = d => (data.pve.hostDisks || []).filter(x => x.path !== d.path && isFree(x) && !(d.serial && x.serial === d.serial) && Math.abs(x.bytes - d.bytes) <= MIRRORGAP);
  const mirrorOf = d => (ask.f.kind === "zfs" && twins(d).find(x => x.path === ask.f.twin)) || null;
  // ZFS'te ikinci disk sorusu ve aynanın ne sağladığı
  const mirrorNote = d => (mirrorOf(d) ? "İki diske aynı veri yazılır: biri bozulursa veri öbüründe durur. Kapasite tek disk kadardır; yedek yerine geçmez." : twins(d).length ? "Tek diskle kurulursa disk bozulunca veri gider." : "Tek diskle kurulur; disk bozulursa veri gider. Ayna için aynı boyutta ikinci bir boş disk gerekir.");
  const hostDisk = path => (data.pve.hostDisks || []).find(d => d.path === path);
  // sunucunun fiziksel diskleri: boş olan depo yapılır, kullanılmayan sıfırlanır
  function diskHtml(d, can) {
    const q = can && ask && ask.vol === d.path && [INITDISK, WIPEDISK].includes(ask.op) ? ask.op : "", on = work && work.disk === d.path, held = d.busy || d.guests.length > 0;
    const one = x => `<div class="small"><code>${esc(x.path)}</code> ${esc(x.model)} <span class="muted">${esc(x.size)} GB</span>${x.serial ? ` <span class="muted">seri no:</span> <code>${esc(x.serial)}</code>` : ""}</div>`, which = one(d), twin = q === INITDISK && mirrorOf(d);
    const no = '<button type="button" class="btn sm" data-pve="no">Vazgeç</button>';
    return `<li data-hostdisk="${esc(d.path)}"${q ? ' class="asking"' : ""}><code>${esc(d.path)}</code> ${esc(d.model)} <span class="muted">${d.kind === "unknown" ? "" : `${esc(d.kind.toUpperCase())} · `}${esc(d.size)} GB</span>${/^FAIL/.test(d.health) ? ` ${badge("warn", "disk arızalı")}` : ""} ${d.guests.length ? `<span class="muted">Doğrudan kullanan makine:</span> <span class="mono">${esc(d.guests.join(", "))}</span>` : !d.used && !d.busy ? badge("ok", "boş") : `<span class="muted">${d.busy ? "kullanılıyor:" : "dolu, kullanılmıyor:"}</span> ${esc([d.used, ...d.where].filter(Boolean).join(" · "))}`}
      ${q === INITDISK ? `<div class="vm-ask"><b>Disk depo yapılsın mı?</b>${which}${twin ? one(twin) : ""}<div class="vm-size">${choose("kind", DISKTYPES, "Ne için")}${ask.f.kind === "zfs" && twins(d).length ? choose("twin", [["", "Yok, tek disk"], ...twins(d).map(x => [x.path, `${x.path} ${x.model}`])], "İkinci disk (ayna)") : ""}${type("name", "Depo adı", 'maxlength="40"')}</div><div class="small muted"><span>${DISKNOTE[ask.f.kind]}</span>${ask.f.kind === "zfs" ? ` <span>${mirrorNote(d)}</span>` : ""}</div>${warn(twin ? "İki disk de biçimlenir. Proxmox bu diskleri boş görüyor; tanımadığı bir veri varsa o da silinir." : "Disk biçimlenir. Proxmox bu diski boş görüyor; tanımadığı bir veri varsa o da silinir.")}${askBtns("Hazırla")}</div>`
      : q === WIPEDISK ? `<div class="vm-ask"><b>Disk sıfırlansın mı?</b>${which}${warn("Bu diskteki her şey silinir. Geri alınamaz.")}<div class="app-btns"><button type="button" class="btn sm dangerbtn" data-pve="yes">Diski sıfırla</button>${no}</div></div>`
      : on ? badge("info", work.text) : can && !work && !held ? (d.used ? btn(WIPEDISK, "Sıfırla") : btn(INITDISK, "Hazırla")) : ""}</li>`;
  }
  function disksHtml(w, can) {
    const list = w.hostDisks;
    if (!list || !list.length) return "";
    const free = list.filter(isFree).length, open = unfolded.has("disks") || (ask && [INITDISK, WIPEDISK].includes(ask.op)) || (work && work.disk);
    return `<details class="vm-snaps small" data-fold="disks"${open ? " open" : ""}><summary>Sunucunun diskleri <b>${list.length}</b>${free ? ` ${badge("ok", `<span>boş:</span> ${free}`)}` : ""}</summary><ul>${list.map(d => diskHtml(d, can)).join("")}</ul></details>`;
  }

  const names = list => list.map(g => `<b>${esc(g.name)}</b> <span class="mono muted">${esc(g.id)}</span>`).join(", ");
  const ROOM = 5; // GB; kök diskte bundan az yer varsa güncellemeden önce uyarılır
  function updatesHtml(w, can) {
    const list = w.updates, gone = w.updateRemoves || [], asking = can && ask && ask.op === UPDATE, on = work && work.action === UPDATE, room = w.node ? w.node.disk - w.node.diskUsed : ROOM;
    if (!list) return "";
    return `<details class="vm-snaps small" data-fold="updates"${unfolded.has("updates") || asking || on ? " open" : ""}><summary>Bekleyen güncellemeler <b>${list.length}</b>${on ? ` ${badge("info", work.text)}` : ""}</summary><div class="muted">Listeyi Proxmox günde bir yeniler; "Güncelle" kurmadan önce kendisi de yeniler.</div>
      ${list.length ? `<ul>${list.map(u => `<li><code>${esc(u.name)}</code> <span class="muted">${u.from ? `${esc(u.from)} → ` : ""}${esc(u.to)}</span></li>`).join("")}</ul>` : ""}
      ${asking ? `<div class="vm-ask"><b>Proxmox sunucusu güncellensin mi?</b><div class="small muted">Bekleyen paketlerin hepsi kurulur, sunucu yeniden başlatılmaz. VM'ler ve container'lar açık kalır. Değiştirdiğiniz ayar dosyaları korunur. Bağlantı kopsa da kurulum sunucuda sürer. Önemli makinelerin yedeğini önceden alın.</div>
        ${gone.length ? warn(`<span>Şu paketler kaldırılacak:</span> ${gone.map(p => `<code>${esc(p)}</code>`).join(", ")}`) : ""}${room < ROOM ? warn(`<span>Kök diskte az yer var:</span> ${esc(Math.max(0, room))} GB`) : ""}
        <div class="app-btns"><button type="button" class="btn sm primary" data-pve="yes">Güncelle</button>${btn("no", "Vazgeç")}</div></div>` : can && !work && !upgrading() ? btn(UPDATE, "Güncelle") : ""}</details>`;
  }

  function rebootAskHtml(w) {
    const on = w.guests.filter(g => g.running), auto = w.guests.filter(g => !g.running && g.onboot), busyOnes = on.filter(g => g.stage === "installing");
    return `<div class="vm-ask"><b>Proxmox sunucusu yeniden başlatılsın mı?</b>${on.length ? `<div class="small"><span>Kapatılıp sonra yeniden açılacak:</span> ${names(on)}</div>` : '<div class="small">Açık VM ya da container yok.</div>'}${auto.length ? `<div class="small"><span>Şimdi kapalı, sunucuyla birlikte açılacak:</span> ${names(auto)}</div>` : ""}
      <div class="small muted">O sürede hiçbirine ulaşılamaz. Biri düzgünce kapanmazsa sunucu yeniden başlatılmaz. Bitene kadar KeyLab'ı kapatmayın; birkaç dakika sürer.</div>${warn("Sunucu geri gelmezse KeyLab uzaktan kurtaramaz: sunucunun başına geçmeniz ya da uzak konsolunuz olmalı.")}${busyOnes.length ? warn(`<span>Kurulumu sürüyor, bitmesini bekleyin:</span> ${names(busyOnes)}`) : ""}
      <div class="app-btns"><button type="button" class="btn sm dangerbtn" data-pve="yes"${busyOnes.length ? " disabled" : ""}>Yeniden başlat</button>${btn("no", "Vazgeç")}</div></div>`;
  }

  // sunucunun kendisini ilgilendiren uyarılar ve yeniden başlatma
  function hostStateHtml(w, can) {
    const u = w.update, back = w.reopen || [], free = can && !work;
    if (can && ask && ask.op === REBOOT) return rebootAskHtml(w);
    return `${work && [REBOOT, RESUME].includes(work.action) ? badge("info", work.text) : ""}${back.length ? `${warn(`<span>Sunucu yeniden başlamadan önce açıktı, şimdi kapalı:</span> ${names(back)}`)}${free ? `<div>${btn(RESUME, "Bunları aç", "primary")}</div>` : ""}` : ""}
      ${u && u.running ? warn('Sunucuda güncelleme sürüyor. Bir süre sonra "Sunucudan oku" deyin.') : u && !u.ok ? `${warn('Son güncelleme tamamlanamadı. Yeniden "Güncelle" demek kaldığı yerden sürdürür.')}${u.log.length ? `<details class="small"><summary>Son satırlar</summary><pre class="pve-log">${esc(u.log.join("\n"))}</pre></details>` : ""}` : u && u.kept.length ? `<div class="small muted"><span>Son güncellemede korunan ayar dosyalarınız:</span> ${u.kept.map(f => `<code>${esc(f)}</code>`).join(", ")}</div>` : ""}
      ${w.newKernel && !upgrading() ? `${warn(`<span>Yeni çekirdek yeniden başlatınca devreye girer:</span> <code>${esc(w.newKernel)}</code>`)}${free && !w.cluster ? `<div>${btn(REBOOT, "Yeniden başlat")}</div>` : ""}` : ""}`;
  }

  function taskHtml(t) {
    const state = !t.status ? ["info", "sürüyor"] : t.status === "OK" ? ["ok", "✔"] : t.status.startsWith("WARNINGS") ? ["warn", "uyarı"] : ["warn", "hata"];
    return `<li>${badge(state[0], state[1])} <span>${esc(TASKS[t.type] || t.type)}</span>${t.id ? ` <span class="mono">${esc(t.id)}</span>` : ""} <span class="muted">${when(t.start)}</span> <span class="muted">${esc(t.user)}</span>${state[1] === "hata" ? `<div><code>${esc(t.status)}</code></div>` : ""}${t.log && t.log.length ? `<details><summary>Son satırlar</summary><pre class="pve-log">${esc(t.log.join("\n"))}</pre></details>` : ""}</li>`;
  }

  // ZFS havuzu sorunları; Proxmox deposu "etkin" kaldığı için depo listesinden anlaşılmaz
  const BADDISK = { FAULTED: "arızalı", DEGRADED: "çok hata veriyor", UNAVAIL: "bulunamıyor", REMOVED: "yerinden çıkmış", OFFLINE: "kapatılmış" };
  const sickPools = w => (w.pools || []).filter(p => p.state !== "ONLINE" || p.bad.length || p.lost || p.resilver >= 0);
  const poolText = p => (!["ONLINE", "DEGRADED"].includes(p.state) ? "ZFS havuzuna ulaşılamıyor."
    : p.resilver >= 0 ? "ZFS havuzunun diskleri eşitleniyor. Bitene kadar disk çıkarmayın."
    : p.state === "DEGRADED" ? "ZFS havuzunda disk sorunu var. Veri duruyor ama bir disk daha bozulursa kaybolabilir. Önce yedek alın, sonra sorunlu diski değiştirin."
    : p.bad.length ? "ZFS havuzunun diski okuma ya da yazma hatası verdi. Yedek alın, kabloyu ve diski kontrol edin." : "");
  const badDisk = guid => { for (const pool of data.pve.pools || []) for (const bad of pool.bad) if (guid && bad.guid === guid) return { pool, bad }; return null; };
  const canSwap = p => !p.root && p.resilver < 0 && ["ONLINE", "DEGRADED"].includes(p.state) && p.bad.some(b => b.guid);
  const spares = p => (data.pve.hostDisks || []).filter(d => isFree(d) && !d.where.length && d.bytes >= p.need - MIRRORGAP);
  function swapHtml(p, b) {
    const list = spares(p), d = list.find(x => x.path === ask.f.spare);
    return `<div class="vm-ask"><b>Disk değiştirilsin mi?</b><div class="vm-size">${choose("spare", list.map(x => [x.path, `${x.path} ${x.model}`]), "Yeni disk")}</div><div class="small"><code>${esc(d.path)}</code> ${esc(d.model)} <span class="muted">${esc(d.size)} GB</span>${d.serial ? ` <span class="muted">seri no:</span> <code>${esc(d.serial)}</code>` : ""}</div>${warn(`<span>Yeni disk biçimlenir ve şunun yerine geçer:</span> <code>${esc(b.path)}</code>. <span>Eşitleme saatler sürebilir; bitene kadar havuzun disklerini çıkarmayın.</span>`)}${askBtns("Diski değiştir")}</div>`;
  }
  function poolHtml(p, can) {
    const swap = can && canSwap(p), some = spares(p).length > 0, busy = work && work.pool === p.name;
    const act = b => (!swap || !b.guid || !some ? "" : ask && ask.op === SWAPDISK && ask.vol === b.guid ? swapHtml(p, b) : work ? "" : ` ${btn(SWAPDISK, "Diski değiştir")}`);
    const how = busy ? badge("info", work.text) : p.root && p.bad.length ? '<div>Bu, sunucunun açılış havuzu: yeni diske açılış bölümü de gerekir, KeyLab değiştirmez. Proxmox belgesindeki "Changing a failed bootable device" adımlarını izleyin.</div>' : swap && !some ? '<div>Değiştirmek için en az aynı boyutta boş bir disk takıp "Sunucudan oku" deyin.</div>' : "";
    const disk = b => { const d = b.disk && hostDisk(b.disk); return `<li data-bad="${esc(b.guid)}"><code>${esc(b.path)}</code>${d ? ` ${esc(d.model)}${d.serial ? ` <span>seri no:</span> <code>${esc(d.serial)}</code>` : ""}` : ""}${b.state === "ONLINE" ? "" : ` <b>${esc(BADDISK[b.state] || b.state)}</b>`}${b.errors ? ` <span>hata sayısı:</span> ${esc(b.errors)}` : ""}${act(b)}</li>`; };
    return `<div class="small set-warn" data-pool="${esc(p.name)}"><code>${esc(p.name)}</code> <span>${poolText(p)}</span>${p.resilver >= 0 ? ` <b>%${esc(p.resilver)}</b>` : ""}${p.lost ? " <span>Bazı veriler onarılamadı; sağlam bir yedekten geri yükleyin.</span>" : ""}${p.bad.length ? `<ul class="vm-stop">${p.bad.map(disk).join("")}</ul>` : ""}${how}</div>`;
  }
  const poolsHtml = (w, can) => (!w.pools && (w.storages || []).some(s => s.type === "zfspool") ? warn("ZFS havuzlarının durumu okunamadı.") : sickPools(w).map(p => poolHtml(p, can)).join(""));

  function overviewHtml(w, can) {
    const n = w.node, tasks = w.tasks || [], failed = tasks.filter(t => t.status && t.status !== "OK" && !t.status.startsWith("WARNINGS")).length;
    return `<section class="card pve-over"><div class="card-head"><h2>Genel bakış</h2><div class="spacer"></div>${n ? `<span class="small muted">Proxmox VE ${esc(n.version)}</span>${n.uptime ? ` <span class="small muted"><span>açılış:</span> ${when(w.read - n.uptime)}</span>` : ""}` : ""}</div>
      <div class="card-body">${poolsHtml(w, can)}${hostStateHtml(w, can)}${n ? `<div class="pve-meters">${meter("<b>İşlemci</b>", `%${esc(n.cpu)}`, n.cpu, 100)}${meter("<b>Bellek</b>", `${gb(n.memoryUsed)} / ${gb(n.memory)} GB`, n.memoryUsed, n.memory)}${meter("<b>Kök disk</b>", `${esc(n.diskUsed)} / ${esc(n.disk)} GB`, n.diskUsed, n.disk)}</div>` : '<div class="small muted">Genel durum okunmamış. "Sunucudan oku" deyin.</div>'}
        ${storesHtml(w, can)}
        ${disksHtml(w, can)}
        ${chart(w.series)}
        ${isosHtml(w, can)}
        ${plansHtml(w, can)}
        ${updatesHtml(w, can)}
        ${tasks.length ? `<details class="vm-snaps small" data-fold="tasks"${unfolded.has("tasks") ? " open" : ""}><summary>Son görevler <b>${tasks.length}</b>${failed ? ` ${badge("warn", `<span>hatalı:</span> ${failed}`)}` : ""}</summary><ul>${tasks.map(taskHtml).join("")}</ul></details>` : ""}</div></section>`;
  }

  const hostHtml = (w, can) => `${overviewHtml(w, can)}<section class="card"><div class="card-body">${w.guests.length || (work && work.name) ? `<ul class="vm-grid">${work && work.name ? newCard() : ""}${w.guests.map(miniHtml).join("")}</ul>` : '<div class="small muted">Bu Proxmox\'ta sanal makine ya da container yok.</div>'}${orphansHtml(w, can)}</div></section>`;
  const newCard = () => `<li class="vm-card" data-fresh><div class="vm-name"><span class="tag">${work.action === CREATE_CT ? "CT" : "VM"}</span><b>${esc(work.name)}</b>${badge("info", work.text)}</div><div class="small muted">${work.action === CREATE_CT ? "Container'ın parolasını terminalde belirleyin; gerisi kendiliğinden kurulur." : "VM'in parolasını terminalde belirleyin; sonra VM açılır ve kurulum başlar."}</div></li>`;

  // Yeni VM'i engelleyen her şey; boşsa açılabilir. Kapasite engel değildir, pencerede uyarı olarak yazılır.
  const blockers = w => [
    !w.kvm && "Bu Proxmox'ta donanım sanallaştırması (KVM) kapalı. Proxmox'un kendisi bir VM ise dış tarafta iç içe sanallaştırmayı açın.",
    w.cluster && "Bu Proxmox bir kümenin parçası; yeni VM yalnız tek sunuculu Proxmox'ta açılır.",
    !w.stores.length && "VM diski tutabilen etkin depo yok.",
    !w.isos.length && "Ubuntu Server ISO'su yok. Listedeki Sunucu sayfasında \"ISO indir\" deyin.",
    !w.bridges.length && "Ağ köprüsü yok.",
    !w.next && "Boş VM numarası okunamadı.",
  ].filter(Boolean);

  const ctBlockers = w => [
    w.cluster && "Bu Proxmox bir kümenin parçası; yeni container yalnız tek sunuculu Proxmox'ta açılır.",
    !(w.ctStores || []).length && "Container diski tutabilen etkin depo yok.",
    !(w.templates || []).length && "Container şablonu bulunamadı. \"Sunucudan oku\" deyin; yine yoksa Proxmox ekranında local > CT Templates > Templates ile bir Debian ya da Ubuntu şablonu indirin.",
    !w.bridges.length && "Ağ köprüsü yok.",
    !w.next && "Boş container numarası okunamadı.",
  ].filter(Boolean);
  const stopHtml = (id, title, list) => (list.length ? `<div class="small set-warn" id="${id}"><b>${title}</b><ul class="vm-stop">${list.map(t => `<li>${t}</li>`).join("")}</ul></div>` : "");

  function paint() {
    if (!box) return;
    const w = data.pve, ready = data.action === "ready", can = ready && !!w, stop = can ? blockers(w) : [], ctStop = can ? ctBlockers(w) : [], guests = w ? w.guests : [];
    const why = data.action === "missing" ? "Proxmox paketi kurulu değil ya da eski; Paketler sayfasından kurun."
      : data.action === "blocked" ? "Bu sunucuda okunamaz: sunucunun yapılandırması geçersiz." : "";
    if (ask && ![GETISO, PLAN, ADDSTORE, UPDATE, REBOOT].includes(ask.op) && !(ask.op === SWAPDISK ? w && badDisk(ask.vol) && canSwap(badDisk(ask.vol).pool) && spares(badDisk(ask.vol).pool).some(d => d.path === ask.f.spare) : [INITDISK, WIPEDISK].includes(ask.op) ? w && hostDisk(ask.vol) : [EDITSTORE, DROPSTORE, KILLSTORE].includes(ask.op) ? w && (w.storages || []).some(s => s.name === ask.vol) : ask.op === UNPLAN ? w && (w.schedules || []).some(j => j.id === ask.vol) : ask.op === DELISO ? w && w.isos.includes(ask.vol) : ask.id ? guests.some(g => g.id === ask.id) : orphans(w).some(b => b.vol === ask.vol))) ask = null;
    if (sel && !guests.some(g => g.id === sel)) sel = "";
    const g = guests.find(x => x.id === sel), at = ($(".pve-list", box) || {}).scrollTop || 0;
    const info = `${why ? warn(why) : ""}${data.error ? warn(`<span>Son okuma açılamadı:</span> ${esc(data.error)}`) : ""}${stopHtml("vm-stop", "Yeni VM şu an açılamaz:", stop)}${stopHtml("ct-stop", "Yeni container şu an açılamaz:", ctStop)}${ready && !w ? '<div class="small muted">Önce "Sunucudan oku" deyin: VM\'ler, container\'lar, depolar ve ISO\'lar okunur, hiçbir şey değişmez.</div>' : ""}${w && w.cut ? warn("Liste çok uzun: yalnız bir bölümü gösteriliyor.") : ""}`;
    closeMenu();
    box.innerHTML = `<section class="card pve-top"><div class="card-head"><h2>Sanal makineler ve container'lar</h2><div class="spacer"></div>${w ? `<span class="small muted"><span>okundu:</span> ${esc(ago(new Date(w.read * 1000).toISOString()))}</span>` : badge("plain", "okunmadı")}
        ${ready ? `<button type="button" class="btn sm" data-pve="read"${work ? " disabled" : ""}>${work && work.action === READ ? "okunuyor…" : "Sunucudan oku"}</button>` : ""}${can ? `<button type="button" class="btn sm primary" data-pve="new"${stop.length ? ' disabled aria-describedby="vm-stop"' : work ? " disabled" : ""}>+ Yeni VM</button> <button type="button" class="btn sm primary" data-pve="newct"${ctStop.length ? ' disabled aria-describedby="ct-stop"' : work ? " disabled" : ""}>+ Yeni container</button>` : ""}</div>
      ${info ? `<div class="card-body">${info}</div>` : ""}</section>
      ${w ? `<div class="pve-wrap"><div class="pve-lay${inside ? " in" : ""}">${sideHtml(w)}<div class="pve-main"><button type="button" class="btn sm pve-back" data-pveback>← Makineler</button><div class="small set-warn" data-pvemsg role="status"></div>${g ? detailHtml(g, can) : hostHtml(w, can)}</div></div></div>` : '<div class="small set-warn" data-pvemsg role="status"></div>'}`;
    filter();
    if (at) $(".pve-list", box).scrollTop = at;
  }
  // ask başka makineye geçince kapanır: yazılan, görünmeyen bir soruda kalmasın
  function pick(id) {
    if (id !== sel) { sel = id; ask = null; }
    inside = true; paint();
  }
  function popup(from, x, y, id) {
    const g = id && data.pve.guests.find(v => v.id === id), can = data.action === "ready" && !work;
    openMenu({ x, y, from, title: g ? `${g.name} (${g.id})` : srv, groups: g ? actionsFor(g, can) : hostActions(can), onPick: act => run(act, g || null, null) });
  }
  const note = t => { const m = box && $("[data-pvemsg]", box); if (m) m.textContent = t; };

  /* ---- Yeni VM penceresi ---- */
  const opt = (v, text, on) => `<option value="${esc(v)}"${on ? " selected" : ""}>${esc(text)}</option>`;
  const field = (label, inner, cls = "") => `<label${cls ? ` class="${cls}"` : ""}><span class="small muted">${label}</span>${inner}</label>`;
  const num = (k, attr, v) => `<input type="number" ${attr}="${k}" value="${esc(v)}" min="1" step="1" inputmode="numeric">`;
  const text = (k, max, hint = "") => `<input type="text" data-vmf="${k}" value="${esc(form[k])}" maxlength="${max}"${hint ? ` placeholder="${hint}"` : ""} autocapitalize="off" spellcheck="false">`;
  const say = t => { $("#vm-msg").textContent = t; };

  const keyField = (label, fresh) => field(label, `<select data-vmf="key">${data.keys.map(k => opt(k.fp, `${k.path} · ${k.type}`, k.fp === form.key)).join("")}${opt(NEWKEY, fresh, form.key === NEWKEY)}</select>`, "fw-wide");
  const storeField = list => field("Depo", `<select data-vmf="store">${list.map(s => opt(s.name, `${s.name} · ${s.free} GB`, s.name === form.store)).join("")}</select>`);
  const bridgeField = w => field("Ağ", `<select data-vmf="bridge">${w.bridges.map(b => opt(b, b, b === form.bridge)).join("")}</select>`);

  function openModal(msg = "") {
    const more = !!$("details[open]", body);
    $("#vm-title").textContent = form.ct ? "Yeni container" : "Yeni VM";
    $("#vm-sub").textContent = `${srv} · ${form.ct ? "Debian / Ubuntu" : "Ubuntu Server"}`;
    body.innerHTML = form.ct ? ctFormHtml(data.pve, more) : vmFormHtml(data.pve, more);
    say(msg); follow();
    modal.classList.add("open");
  }

  const network = name => (data.pve.networks || []).find(n => n.name === name) || { cidr: "", gateway: "" };
  const gatewayOf = name => network(name).gateway || network(name).cidr.split("/")[0]; // geçidi olmayan köprüde (NAT) geçit Proxmox'un kendisidir
  const ctFormHtml = (w, more) => `<div class="fw-form">
        ${field("Container adı", text("name", 40, "dns"))}
        ${field("Şablon", `<select data-vmf="template">${w.templates.map(t => opt(t.name, t.name.split("_")[0].replace("-standard", "") + (t.ready ? "" : " · indirilecek"), t.name === form.template)).join("")}</select>`, "fw-wide")}
        ${field("Disk (GB)", num("disk", "data-vmf", form.disk))}${field("Bellek (MB)", num("memory", "data-vmf", form.memory))}${field("İşlemci çekirdeği", num("cores", "data-vmf", form.cores))}
        ${field("Adres", `<select data-vmf="addr">${opt("dhcp", "Otomatik (DHCP)", form.addr === "dhcp")}${opt("fixed", "Sabit IP", form.addr === "fixed")}</select>`, "fw-wide")}
        <div class="fw-form fw-wide" data-vmfixed>${field("IP adresi", text("ip", 18, "192.168.1.50"))}${field("Ağ geçidi", text("gw", 15, "192.168.1.1"))}</div>
        ${keyField("SSH anahtarı (container'a yalnız bununla girilir)", "Bu container için yeni anahtar üret")}</div>
      <div class="small set-warn" data-vmwarn role="status"></div>
      <details class="set-adv"${more ? " open" : ""}><summary><b>Ayrıntılar</b> <span class="small muted" data-vmsum></span></summary><div class="fw-form">
        ${field("Kullanıcı adı", text("user", 32))}${storeField(w.ctStores)}${bridgeField(w)}</div></details>
      <div class="small muted">Yeni container'ın parolası terminalde sorulur; konsolda başka bir şey yapmanız gerekmez. Sabit IP'yi modeminizin dağıttığı aralığın dışından seçin. Kurulumda internete çıkması gerekebilir. Docker kullanacaksanız VM açın.</div>`;

  const vmFormHtml = (w, more) => `<div class="fw-form">
        ${field("VM adı", text("name", 40, "web1"))}
        ${field("Kullanım", `<select data-vmf="type">${opt("docker", "Docker", form.type === "docker")}${opt("sunucu", "Normal sunucu", form.type === "sunucu")}</select>`)}
        ${field("Disk (GB)", num("disk", "data-vmf", form.disk))}${field("Bellek (GB)", num("memory", "data-vmf", form.memory))}${field("İşlemci çekirdeği", num("cores", "data-vmf", form.cores))}
        ${keyField("SSH anahtarı (VM'e yalnız bununla girilir)", "Bu VM için yeni anahtar üret")}</div>
      <div class="small set-warn" data-vmwarn role="status"></div>
      <details class="set-adv"${more ? " open" : ""}><summary><b>Ayrıntılar</b> <span class="small muted" data-vmsum></span></summary><div class="fw-form">
        ${field("Kullanıcı adı", text("user", 32))}
        ${storeField(w.stores)}${bridgeField(w)}
        ${field("Ubuntu ISO'su", `<select data-vmf="iso">${w.isos.map(i => opt(i, i, i === form.iso)).join("")}</select>`, "fw-wide")}
        ${field("Disk düzeni", `<select data-vmf="layout">${opt("tek", "Tek bölüm (küçük diskler için)", form.layout === "tek")}${opt("lvm", "Ayrı bölümler (/var, /home, loglar)", form.layout === "lvm")}</select>`, "fw-wide")}</div>
        <div data-vmparts><div class="fw-form">${PARTS.map(([k, path]) => `<label><span class="small muted"><code>${path}</code></span>${num(k, "data-vmp", form.parts[k])}</label>`).join("")}</div>
          <div class="small muted"><code>/boot/efi</code> 1 · <code>/boot</code> 2 · <span>boş kalan:</span> <b data-vmfree></b> · <button type="button" class="linkbtn" data-vmreset>Önerilene dön</button></div></div></details>
      <div class="small muted">Yeni VM'in parolası terminalde sorulur. Kurulum başlayınca Konsol'u açıp bir kez yes yazmanız gerekir. Docker ve sertleştirme kendiliğinden kurulmaz.</div>`;

  // engellemeyen kapasite uyarıları
  function cautions(w) {
    const disk = Number(form.disk), store = (form.ct ? w.ctStores : w.stores).find(s => s.name === form.store);
    return [
      !form.ct && whole(form.disk) && disk < 5 && "Ubuntu kurulumu genelde en az 5 GB disk ister; kurulum yarıda kalabilir.",
      !form.ct && whole(form.memory) && Number(form.memory) < 2 && "Ubuntu kurulumu genelde en az 1,5 GB bellek ister; kurulum başlamayabilir.",
      whole(form.disk) && store && disk > store.free && "Disk, depodaki boş yerden büyük. Açılabilir ama depo dolarsa durur.",
    ].filter(Boolean);
  }
  // formun yazılan değerlere bağlı kısımları
  function follow() {
    if (form.ct) $("[data-vmfixed]", body).hidden = form.addr !== "fixed";
    else {
      const free = freeOf(Number(form.disk) || 0, form.parts), el = $("[data-vmfree]", body);
      $("[data-vmparts]", body).hidden = form.layout !== "lvm";
      el.textContent = String(free); el.classList.toggle("set-warn", free < 1);
    }
    $("[data-vmsum]", body).textContent = `${form.user} · ${form.store} · ${form.bridge}`;
    $("[data-vmwarn]", body).innerHTML = cautions(data.pve).map(t => `<div>${t}</div>`).join("");
  }
  function suggest() {
    if (form.ct || !whole(form.disk)) return;
    form.parts = propose(form.type, Number(form.disk));
    $$("[data-vmp]", body).forEach(i => { i.value = form.parts[i.dataset.vmp]; });
    if (!form.picked) { form.layout = Number(form.disk) < ONE_BELOW ? "tek" : "lvm"; $('[data-vmf="layout"]', body).value = form.layout; }
  }
  // formdaki ilk hata; yoksa boş
  function problem(w) {
    if (!NAME.test(form.name.trim())) return "Ad küçük harfle başlamalı; küçük harf, rakam ve - kullanılabilir (en çok 40).";
    if (w.guests.some(g => g.name === form.name.trim())) return "Bu adda bir VM ya da container zaten var.";
    if (!USER.test(form.user.trim()) || ["root", "admin"].includes(form.user.trim())) return "Kullanıcı adı küçük harfle başlamalı; root ve admin kullanılamaz.";
    if (![form.cores, form.memory, form.disk, ...(form.layout === "lvm" ? PARTS.map(([k]) => form.parts[k]) : [])].every(whole)) return "Sayılar pozitif tam sayı olmalı.";
    if (w.cores && Number(form.cores) > w.cores) return "Bu sunucuda o kadar işlemci çekirdeği yok.";
    if (form.ct && form.addr === "fixed") { const { bad } = fixedAddress(form.ip, form.gw, network(form.bridge).cidr); if (bad) return bad; }
    if (form.ct && Number(form.memory) < 64) return "Bellek en az 64 MB olmalı.";
    if (w.memory && Number(form.memory) > (form.ct ? (w.memory + 1) * 1024 - 1 : w.memory)) return "Bu sunucuda o kadar bellek yok.";
    return form.layout === "lvm" && freeOf(Number(form.disk), form.parts) < 1 ? "Bölümler diske sığmıyor: en az 1 GB boş kalmalı. Küçük diskte tek bölüm seçin." : "";
  }

  /* ---- okuma ve çizim ---- */
  async function mount() {
    const mine = ++turn;
    if (!box.innerHTML) box.innerHTML = '<div class="small muted">yükleniyor…</div>';
    try { const d = await json("/api/proxmox?server=" + encodeURIComponent(srv)); if (mine !== turn) return; data = d; }
    catch (e) { if (mine === turn && box) box.innerHTML = `<div class="small set-warn"><span>Yüklenemedi:</span> ${esc(e.message)}</div>`; return; }
    paint();
  }
  function render(el, server) {
    if (server === srv && data && box && el.contains(box)) return ask ? undefined : mount(); // sayfa yeniden çizilirken karttaki soru ve yazılan ad yerinde kalır
    if (server !== srv) { form = null; data = null; making = ""; ask = null; work = null; unfolded.clear(); sel = ""; tab = "sum"; find = ""; inside = false; shut(); }
    el.innerHTML = '<div id="srv-pve"></div>';
    box = $("#srv-pve", el); srv = server;
    return mount();
  }

  /* ---- eylemler ---- */
  const setVar = (server, name, value) => json("/api/vars", { server, package: PKG, name, value, action: value ? "set" : "unset", ack: false });

  // Değişkenler yazılır, sonra eylem açılır; biri yazılamazsa eylem açılmaz. job: kartta görünen durum. Başladıysa true.
  async function start(action, vars, job, opts) {
    if (busy || work) return false;
    busy = true;
    const mine = srv;
    try {
      await cleaning; // önceki eylemin değişkenleri silinirken yazılan yeni istek kaybolmasın
      for (const [name, value] of vars) await setVar(mine, name, value);
      if (mine !== srv) return false;
      work = { action, ...job }; ask = null;
      if (job.name) { sel = ""; inside = true; } // açılan makinenin kartı sunucu sayfasındadır
      paint(); // biten eylemin olayı açma yanıtından önce gelebilir: durum önce yazılır
      const now = work, ok = await hooks.openAction(mine, PKG, action, opts);
      if (!ok && work === now) { work = null; paint(); }
      return !!ok;
    } catch (e) { (isOpen() ? say : note)("✖ " + e.message); return false; }
    finally { busy = false; }
  }
  const IN_APP = { approved: true, quiet: true }; // soru kartta soruldu; sudo parolası kasadaysa terminal açılmaz
  const power = (g, op) => start(POWER, [[GUEST, g.target], [OP, op]], { id: g.id, text: OPS[op][1] }, IN_APP);

  function snapshot(g) {
    const { op, snap } = ask, bad = op !== SNAP ? "" : !SNAPNAME.test(snap) || SNAPOWN.includes(snap.toLowerCase()) ? "Snapshot adı harfle başlamalı; 2-40 karakter, yalnız harf, rakam, - ve _ kullanılabilir."
      : (g.snapshots || []).some(s => s.name === snap) ? "Bu adda bir snapshot zaten var." : "";
    note(bad);
    if (!bad) start(op, [[GUEST, g.target], [SNAPVAR, snap]], { id: g.id, text: SNAPS[op][1] }, op === BACK ? undefined : IN_APP); // geri dönüşte sunucu adı terminalde sorulur
  }

  function resize(g) {
    const w = data.pve, v = ask.size, changed = SIZES.filter(([k, from]) => v[k].trim() !== String(g[from]));
    const bad = !changed.length ? "Değişen bir değer yok." : !SIZES.every(([k]) => /^[1-9][0-9]{0,7}$/.test(v[k].trim())) ? "Sayılar pozitif tam sayı olmalı."
      : Number(v.disk) < g.disk ? "Disk yalnız büyütülebilir." : w.cores && changed.some(([k]) => k === "cekirdek") && Number(v.cekirdek) > w.cores ? "Bu sunucuda o kadar işlemci çekirdeği yok."
      : changed.some(([k]) => k === "bellek") && Number(v.bellek) < 64 ? "Bellek en az 64 MB olmalı." : "";
    note(bad);
    if (!bad) start(RESIZE, [[GUEST, g.target], [SIZE, changed.map(([k]) => `${k}=${v[k].trim()}`).join(" ")]], { id: g.id, text: "boyut değişiyor…" }, IN_APP);
  }

  function backup(g) {
    const { op, vol, store } = ask, vars = { [GUEST]: g && g.target, [VOL]: vol, [STORE]: store };
    start(op, USES[op].map(n => [n, vars[n]]), { id: g ? g.id : null, vol, text: BACKS[op][1] }, BACKS[op][4] ? undefined : IN_APP);
  }

  const keyOf = vm => data.keys.find(k => k.path.endsWith("/id_ed25519_vm_" + vm));
  // önce anahtar üretilir (passphrase'i terminalde sorulur); görev başarıyla bitince kurulum kendiliğinden sürer
  async function makeKey(vm) {
    if (keyOf(vm)) return say("Bu ad için anahtar zaten var: listeden onu seçin ya da başka ad verin.");
    if (busy) return;
    busy = true;
    const mine = srv;
    making = vm;
    try { if (await hooks.openTask(mine, KEYTASK, "yeni SSH anahtarı üretiliyor; passphrase'ini terminalde belirleyin", { key: vm })) shut(); else making = ""; }
    finally { busy = false; }
  }
  async function keyDone(code) {
    const vm = making;
    making = "";
    if (!vm || !form) return;
    if (code !== 0) return openModal("Anahtar üretilmedi, hiçbir şey açılmadı.");
    await mount();
    const key = form && data.pve && keyOf(vm);
    if (!key) return data.pve ? openModal("Üretilen anahtar okunamadı, hiçbir şey açılmadı.") : undefined;
    form.key = key.fp;
    openModal();
    await save();
  }

  async function save() {
    const w = data.pve, bad = problem(w), key = data.keys.find(k => k.fp === form.key);
    say(bad);
    if (bad) return undefined;
    if (form.key === NEWKEY) return makeKey(form.name.trim());
    if (!key) return undefined;
    const ct = form.ct, [action, name] = ct ? [CREATE_CT, CT_SPEC] : [CREATE, SPEC];
    const spec = ct ? { no: w.next, ad: form.name, kullanici: form.user, cekirdek: form.cores, bellek: form.memory, disk: form.disk, depo: form.store, sablon: form.template, ag: form.bridge, ...(form.addr === "fixed" ? { ip: fixedAddress(form.ip, form.gw, network(form.bridge).cidr).ip, gw: form.gw } : {}) }
      : { no: w.next, ad: form.name, kullanici: form.user, tur: form.type, cekirdek: form.cores, bellek: form.memory, disk: form.disk, depo: form.store, iso: form.iso, ag: form.bridge, duzen: form.layout, ...(form.layout === "lvm" ? Object.fromEntries(PARTS.map(([k]) => [k, form.parts[k]])) : {}) };
    const ok = await start(action, [[name, ""], [KEY, key.public], [name, Object.entries(spec).map(([k, v]) => `${k}=${String(v).trim()}`).join(" ")]], { id: "", name: form.name.trim(), text: "açılıyor…" }, { approved: true });
    if (ok) shut();
    return ok;
  }

  async function add(g) {
    const key = data.keys.find(k => k.fp === g.key);
    if (!key || busy) return;
    busy = true;
    const taken = new Set((appState.home.servers || []).map(s => s.name)), base = serverName(g.name);
    let name = base;
    for (let i = 2; taken.has(name); i++) name = `${base.slice(0, 36)}_${i}`;
    try {
      await json("/api/server-create", { name, host: g.ip, user: g.user, port: "22", os: "", key: key.path });
      toast("Sunucu eklendi");
      await hooks.load();
      hooks.openServer(name);
    } catch (e) { note("✖ " + e.message); }
    finally { busy = false; }
  }

  function newVM() {
    const w = data.pve, big = [...w.stores].sort((a, b) => b.free - a.free)[0], disk = Math.max(4, Math.min(80, big.free));
    if (!form || form.ct) form = { type: "docker", name: "", user: "yonetici", cores: Math.min(2, w.cores || 2), memory: Math.max(1, Math.min(4, w.memory || 4)), disk, store: "", bridge: "", iso: "", key: data.keys.length ? data.keys[0].fp : NEWKEY, layout: disk < ONE_BELOW ? "tek" : "lvm", picked: false, parts: propose("docker", disk) };
    // önceki denemeden kalan seçim artık yoksa ilkine döner
    if (!w.isos.includes(form.iso)) form.iso = w.isos[0];
    showNew(w, w.stores, big);
  }
  function newCT() {
    const w = data.pve, big = [...w.ctStores].sort((a, b) => b.free - a.free)[0];
    if (!form || !form.ct) form = { ct: true, name: "", user: "yonetici", cores: 1, memory: 512, disk: Math.max(1, Math.min(8, big.free)), store: "", bridge: "", template: "", addr: "dhcp", ip: "", gw: "", key: data.keys.length ? data.keys[0].fp : NEWKEY };
    if (!w.templates.some(t => t.name === form.template)) form.template = (w.templates.find(t => t.ready) || w.templates[0]).name;
    showNew(w, w.ctStores, big);
  }
  function showNew(w, stores, big) {
    if (!stores.some(s => s.name === form.store)) form.store = big.name;
    if (!w.bridges.includes(form.bridge)) form.bridge = w.bridges.includes("vmbr0") ? "vmbr0" : w.bridges[0];
    if (form.ct && !form.gw) form.gw = gatewayOf(form.bridge);
    if (form.key !== NEWKEY && !data.keys.some(k => k.fp === form.key)) form.key = data.keys.length ? data.keys[0].fp : NEWKEY;
    openModal();
    $('[data-vmf="name"]', body).focus();
  }

  function edit(e) {
    const d = e.target.dataset;
    if (!form || !d) return;
    if (d.vmp) form.parts[d.vmp] = e.target.value;
    else if (d.vmf) {
      if (form.ct && d.vmf === "bridge" && form.gw === gatewayOf(form.bridge)) form.gw = $('[data-vmf="gw"]', body).value = gatewayOf(e.target.value); // elle yazılan geçide dokunulmaz
      form[d.vmf] = e.target.value;
      if (d.vmf === "layout") form.picked = true;
      if (d.vmf === "type" || d.vmf === "disk") suggest();
    } else return;
    follow();
  }
  body.addEventListener("input", edit);
  body.addEventListener("change", e => { if (e.target.tagName === "SELECT") edit(e); });
  body.addEventListener("submit", e => { e.preventDefault(); if (form) save(); });
  body.addEventListener("click", e => { if (form && e.target.closest("[data-vmreset]")) { suggest(); follow(); } });
  $("#vm-x").addEventListener("click", shut);
  $("#vm-cancel").addEventListener("click", () => { form = null; shut(); });
  document.addEventListener("keydown", e => { if (e.key === "Escape" && isOpen() && !$("#termmodal").classList.contains("open")) shut(); });

  document.addEventListener("input", e => {
    if (!box || !box.contains(e.target)) return;
    if (e.target.matches("[data-pvefind]")) { find = e.target.value; return filter(); }
    if (!ask) return;
    if (e.target.matches("[data-pvesnap]")) ask.snap = e.target.value.trim();
    if (e.target.matches("[data-pvesize]")) ask.size[e.target.dataset.pvesize] = e.target.value;
    if (e.target.matches("[data-pvef]")) {
      const k = e.target.dataset.pvef;
      ask.f[k] = e.target.type === "checkbox" ? e.target.checked : e.target.value;
      if (["addr", "days", "who", "kind", "twin", "spare"].includes(k) || k === "store" && ask.op === MOVEDISK) { paint(); $(`[data-pvef="${k}"]`, box).focus(); }
    }
    if (e.target.matches("[data-pvever]")) ask.ver = e.target.value;
    if (e.target.matches("[data-pvestore]")) ask.store = e.target.value;
    if (!e.target.matches("[data-pvename]")) return;
    $('[data-pve="yes"]', e.target.closest(".vm-ask")).disabled = e.target.value !== data.pve.guests.find(g => g.id === ask.id).name;
  });
  function more(g) {
    const { op, f } = ask, ct = g.kind === "ct", to = [GUEST, g.target];
    if (op === SETTINGS) {
      const r = settingsRequest(g, f, network(g.bridge).cidr);
      note(r.bad || "");
      return void (!r.bad && start(op, [to, [SETVAR, r.text]], { id: g.id, text: "ayar değişiyor…" }, IN_APP));
    }
    const path = mounts(g) && op === ADDDISK ? f.path.trim() : "", bad = op === CLONE ? (!NAME.test(f.name) ? "Ad küçük harfle başlamalı; yalnız küçük harf, rakam ve tire içerebilir." : data.pve.guests.some(x => x.name === f.name) ? "Bu ad zaten kullanılıyor." : "")
      : !whole(f.size) ? "Disk boyutu pozitif bir tam sayı olmalı." : (ct || path) && !MOUNT.test(path) ? "Klasör /mnt/veri gibi olmalı." : "";
    note(bad);
    if (bad) return;
    if (op === CLONE) return void start(op, [to, [SETVAR, "ad=" + f.name], [STORE, f.store]], { id: g.id, text: "kopyalanıyor…" }, IN_APP);
    start(op, [to, [SIZE, "disk=" + String(f.size).trim()], [STORE, f.store], ...(path ? [[SETVAR, "yol=" + path]] : [])], { id: g.id, text: "disk ekleniyor…" }, IN_APP);
  }

  const mine = e => !!box && box.isConnected && box.contains(e.target) && !!data;
  document.addEventListener("click", e => {
    if (!mine(e)) return;
    const b = e.target.closest("[data-pve],[data-pick],[data-pvetab],[data-pvemenu],[data-pveback]");
    if (!b || b.disabled) return;
    const d = b.dataset, li = b.closest("[data-guest]"), g = li && data.pve.guests.find(x => x.id === li.dataset.guest);
    if (d.pick !== undefined) { const row = b.matches(".pve-row"); pick(d.pick); return void (row ? $(`.pve-row[data-pick="${d.pick}"]`, box) : $("[data-pvetab][aria-selected=true]", box)).focus(); }
    if (d.pvetab) { tab = d.pvetab; paint(); return void $(`[data-pvetab="${tab}"]`, box).focus(); }
    if (d.pvemenu !== undefined) { const r = b.getBoundingClientRect(); return popup(b, r.left, r.bottom + 4, g.id); }
    if (d.pveback !== undefined) { inside = false; paint(); return void $(".pve-row[aria-current]", box).focus(); }
    run(d.pve, g, b);
  });
  document.addEventListener("contextmenu", e => {
    const at = mine(e) ? e.target.closest("[data-pick],[data-pvehead]") : null;
    if (!at) return;
    e.preventDefault();
    const r = at.getBoundingClientRect(), key = !e.clientX && !e.clientY; // menü tuşu: fare konumu yok
    popup(at.matches("button") ? at : null, key ? r.left + 12 : e.clientX, key ? r.bottom : e.clientY, at.matches("button") ? at.dataset.pick : sel);
  });

  // b: basılan düğme; menüden gelen işlemde yoktur
  function run(act, g, b) {
    if (act !== "yes" && act !== "no" && !["console", "open", "add"].includes(act)) {
      if (g || !b) { if (sel !== (g ? g.id : "")) { sel = g ? g.id : ""; ask = null; } inside = true; }
      if (g && TAB_OF[act]) tab = TAB_OF[act];
    }
    if (act === "read") return void start(READ, [], { id: null }, { quiet: true });
    if (act === "new") return newVM();
    if (act === "newct") return newCT();
    if (act === "no") { ask = null; return paint(); }
    if (BACKS[act]) {
      const row = b && b.closest("[data-vol]"), id = g ? g.id : "";
      ask = { id, op: act, vol: row ? row.dataset.vol : "" };
      ask.store = (storesFor(act, dump())[0] || {}).name;
      if (!g) unfolded.add("orphans");
      paint(); $(".vm-ask [data-pve=no]", box).focus(); return;
    }
    if (act === GETISO) { ask = { id: "", op: act, ver: UBUNTUS[0], store: isoStores(data.pve)[0].name }; paint(); $("[data-pvever]", box).focus(); return; }
    if (act === "yes" && ask && ask.op === GETISO) {
      const room = isoStores(data.pve).find(s => s.name === ask.store).free >= ISO_ROOM;
      note(room ? "" : "Bu depoda yer yetmiyor: ISO için en az 4 GB boş yer gerekir.");
      return void (room && start(GETISO, [[ISOVER, ask.ver], [STORE, ask.store]], { id: null, text: "indiriliyor…" }, IN_APP));
    }
    if (act === ADDSTORE) { ask = { id: "", op: act, f: { kind: "nfs", name: "", host: "", path: "", share: "", user: "", backup: true } }; paint(); $("[data-pvef]", box).focus(); return; }
    if (act === "yes" && ask && ask.op === ADDSTORE) {
      const r = storageRequest(ask.f, data.pve.storages || []);
      note(r.bad || "");
      return void (!r.bad && start(r.secret ? ADDSMB : ADDSTORE, [[SETVAR, r.text]], { id: null, text: "depo ekleniyor…" }, r.secret ? { approved: true } : IN_APP)); // SMB parolası terminalde sorulur
    }
    if (act === SWAPDISK) {
      const guid = b.closest("[data-bad]").dataset.bad;
      ask = { id: "", op: act, vol: guid, f: { spare: spares(badDisk(guid).pool)[0].path } };
      paint(); $('[data-pvef="spare"]', box).focus(); return;
    }
    if (act === "yes" && ask && ask.op === SWAPDISK) {
      const { pool } = badDisk(ask.vol), d = hostDisk(ask.f.spare);
      return void start(SWAPDISK, [[SETVAR, `havuz=${pool.name} eski=${ask.vol} disk=${d.path} kimlik=${d.id}`]], { id: null, pool: pool.name, text: "disk değiştiriliyor…" }, IN_APP);
    }
    if (act === INITDISK || act === WIPEDISK) {
      const taken = (data.pve.storages || []).map(s => s.name);
      let n = 1;
      while (taken.includes("disk" + n)) n++;
      ask = { id: "", op: act, vol: b.closest("[data-hostdisk]").dataset.hostdisk, f: { kind: "ext4", name: "disk" + n, twin: "" } };
      unfolded.add("disks");
      paint(); $(`[data-hostdisk] ${act === INITDISK ? "[data-pvef]" : '.vm-ask [data-pve="no"]'}`, box).focus(); return;
    }
    if (act === "yes" && ask && [INITDISK, WIPEDISK].includes(ask.op)) {
      const d = hostDisk(ask.vol), twin = mirrorOf(d), to = `disk=${d.path} kimlik=${d.id}`, name = ask.f.name.trim();
      if (ask.op === WIPEDISK) return void start(WIPEDISK, [[SETVAR, to]], { id: null, disk: d.path, text: "sıfırlanıyor…" }); // sunucu adı terminalde sorulur
      const bad = !STORENAME.test(name) ? BADNAME : (data.pve.storages || []).some(s => s.name === name) ? "Bu ad zaten kullanılıyor." : "";
      note(bad);
      return void (!bad && start(INITDISK, [[SETVAR, `${to} tur=${ask.f.kind} ad=${name}${twin ? ` disk2=${twin.path} kimlik2=${twin.id}` : ""}`]], { id: null, disk: d.path, text: "hazırlanıyor…" }, IN_APP));
    }
    if ([EDITSTORE, DROPSTORE, KILLSTORE].includes(act)) {
      const s = (data.pve.storages || []).find(x => x.name === b.closest("[data-store]").dataset.store);
      ask = { id: "", op: act, vol: s.name, f: { on: !s.off, ...Object.fromEntries((s.content || []).map(c => [c, true])) } };
      paint(); $(act === EDITSTORE ? "[data-store] [data-pvef]" : '[data-store] .vm-ask [data-pve="no"]', box).focus(); return;
    }
    if (act === "yes" && ask && ask.op === KILLSTORE) return void start(KILLSTORE, [[SETVAR, `ad=${ask.vol} yedek=${backupsIn(data.pve, ask.vol).length}`]], { id: null, store: ask.vol, text: "diskiyle siliniyor…" }); // sunucu adı terminalde sorulur
    if (act === "yes" && ask && ask.op === DROPSTORE) return void start(DROPSTORE, [[SETVAR, `ad=${ask.vol}`]], { id: null, store: ask.vol, text: "kaldırılıyor…" }, IN_APP);
    if (act === "yes" && ask && ask.op === EDITSTORE) {
      const s = data.pve.storages.find(x => x.name === ask.vol), can = holdsOf(s.type), now = can.filter(k => ask.f[k]), was = can.filter(k => (s.content || []).includes(k));
      const kinds = now.join() !== was.join(), power = ask.f.on === !!s.off, bad = can.length && !now.length ? "Deponun neyi tutacağını seçin. Kullanmayacaksanız depoyu kapatın." : !kinds && !power ? "Değişen bir şey yok." : "";
      note(bad);
      return void (!bad && start(EDITSTORE, [[SETVAR, `ad=${ask.vol}${kinds ? ` icerik=${now.join(",")}` : ""}${power ? ` acik=${ask.f.on ? 1 : 0}` : ""}`]], { id: null, store: ask.vol, text: "kaydediliyor…" }, IN_APP));
    }
    if (act === UPDATE || act === REBOOT) { ask = { id: "", op: act }; if (act === UPDATE) unfolded.add("updates"); paint(); $('.pve-over .vm-ask [data-pve="no"]', box).focus(); return; }
    // ikisinde de sunucu adı terminalde sorulur
    if (act === "yes" && ask && ask.op === UPDATE) return void start(UPDATE, [[SETVAR, "kaldir=" + ((data.pve.updateRemoves || []).join(",") || "yok")]], { id: null, text: "güncelleniyor…" });
    if (act === "yes" && ask && ask.op === REBOOT) return void start(REBOOT, [], { id: null, text: "sunucu yeniden başlatılıyor…" });
    if (act === RESUME) return void start(RESUME, [], { id: null, text: "açılıyor…" }, IN_APP);
    if (act === PLAN) { ask = { id: "", op: act, f: { days: "her", time: "03:00", keep: "7", who: "hepsi", store: (storesFor(BACKUP)[0] || {}).name } }; unfolded.add("plans"); paint(); $("[data-pvef]", box).focus(); return; }
    if (act === PAUSE) {
      const id = b.closest("[data-plan]").dataset.plan, on = data.pve.schedules.find(j => j.id === id).on;
      unfolded.add("plans");
      return void start(PAUSE, [[PLANVAR, id], [SETVAR, "acik=" + (on ? "0" : "1")]], { id: null, text: on ? "duraklatılıyor…" : "sürdürülüyor…" }, IN_APP);
    }
    if (act === GUARD) {
      const vol = b.closest("[data-vol]").dataset.vol, on = data.pve.backups.find(x => x.vol === vol).protected;
      return void start(GUARD, [[VOL, vol], [SETVAR, "koru=" + (on ? "0" : "1")]], { id: g ? g.id : null, vol, text: "koruma değişiyor…" }, IN_APP);
    }
    if (act === UNPLAN) { ask = { id: "", op: act, vol: b.closest("[data-plan]").dataset.plan }; paint(); $('[data-plan] [data-pve="no"]', box).focus(); return; }
    if (act === "yes" && ask && ask.op === PLAN) {
      const r = planRequest(ask.f, data.pve.guests);
      note(r.bad || "");
      return void (!r.bad && start(PLAN, [[PLANVAR, r.text], [STORE, ask.f.store]], { id: null, text: "zamanlanıyor…" }, IN_APP));
    }
    if (act === "yes" && ask && ask.op === UNPLAN) return void start(UNPLAN, [[PLANVAR, ask.vol]], { id: null, text: "siliniyor…" }, IN_APP);
    if (act === DELISO) { ask = { id: "", op: act, vol: b.closest("[data-iso]").dataset.iso }; paint(); $('[data-iso] [data-pve="no"]', box).focus(); return; }
    if (act === "yes" && ask && ask.op === DELISO) return void start(DELISO, [[ISOVER, ask.vol]], { id: null, text: "siliniyor…" }, IN_APP);
    if (act === "yes" && ask && BACKS[ask.op]) return backup(g);
    if (!g) return;
    if (act === "console") return void (g.kind === "ct" ? window.KeyLabTerminal.open(srv, g.id) : openConsole(srv, g));
    if (act === "open") return void hooks.openServer(known(g).name);
    if (act === "add") return void add(g);
    if (act === "finish") return void start(FINISH, [[GUEST, g.target]], { id: g.id, text: "tamamlanıyor…" }, IN_APP);
    if (act === "start") return void power(g, act);
    if (act === "grow") return void start(RESIZE, [[GUEST, g.target], [SIZE, "bolum"]], { id: g.id, text: "bölüm büyüyor…" }, IN_APP);
    if (SNAPS[act]) { ask = { id: g.id, op: act, snap: act === SNAP ? stamp(new Date()) : b.closest("[data-snap]").dataset.snap }; paint(); $(`[data-guest="${g.id}"] ${act === SNAP ? "[data-pvesnap]" : '[data-pve="no"]'}`, box).focus(); return; }
    if (act === GROWDISK || act === MOVEDISK) {
      const d = allDisks(g).find(x => x.name === b.dataset.disk);
      ask = { id: g.id, op: act, disk: d, f: act === GROWDISK ? { size: d.size + 10 } : { store: targets(g, d)[0].name } };
      paint(); $(`[data-guest="${g.id}"] [data-pvef]`, box).focus(); return;
    }
    if (act === DELDISK) { ask = { id: g.id, op: act, disk: g.disks.find(d => d.name === b.dataset.disk) }; paint(); $(`[data-guest="${g.id}"] [data-pve="no"]`, box).focus(); return; }
    if ([ADDNET, EDITNET, DELNET].includes(act)) {
      const n = act === ADDNET ? null : g.nets.find(x => x.name === b.closest("[data-net]").dataset.net);
      ask = { id: g.id, op: act, net: n, f: n ? { bridge: n.bridge, vlan: n.vlan || "", up: n.up ? "1" : "0" } : { bridge: data.pve.bridges[0], vlan: "", addr: g.kind === "ct" ? "dhcp" : "", ip: "" } };
      paint(); $(`[data-guest="${g.id}"] ${act === DELNET ? '[data-pve="no"]' : "[data-pvef]"}`, box).focus(); return;
    }
    if ([SETTINGS, ADDDISK, CLONE].includes(act)) {
      const fixed = (g.net || "").includes("/"), names = new Set(data.pve.guests.map(x => x.name)), base = g.name.toLowerCase().replace(/[^a-z0-9-]/g, "-").slice(0, 30).replace(/^-+|-+$/g, "");
      let n = 2;
      while (names.has(`${base}-${n}`)) n++;
      const f = { store: (diskStores(g.kind)[0] || {}).name };
      if (act === SETTINGS) Object.assign(f, { onboot: g.onboot ? "1" : "0", addr: fixed ? "fixed" : g.net || "", ip: fixed ? g.net : "", gw: fixed ? g.gateway : gatewayOf(g.bridge), cd: g.cd || "" });
      else Object.assign(f, act === ADDDISK ? { size: "20", path: "/mnt/veri" } : { name: `${base}-${n}` });
      ask = { id: g.id, op: act, f }; paint(); $(`[data-guest="${g.id}"] [data-pvef]`, box).focus(); return;
    }
    if (act === RESIZE) { ask = { id: g.id, op: act, size: Object.fromEntries(SIZES.map(([k, from]) => [k, String(g[from])])) }; paint(); $(`[data-guest="${g.id}"] [data-pvesize]`, box).focus(); return; }
    if (act !== "yes") { ask = { id: g.id, op: act }; paint(); $(`[data-guest="${g.id}"] ${act === "delete" ? "[data-pvename]" : '[data-pve="no"]'}`, box).focus(); return; }
    if (ask.op === "delete") return void start(DELETE, [[GUEST, g.target]], { id: g.id, text: "siliniyor…" });
    if (SNAPS[ask.op]) return snapshot(g);
    if (ask.op === DELDISK) return void start(DELDISK, [[GUEST, g.target], [SETVAR, `disk=${ask.disk.name} gb=${ask.disk.size}`]], { id: g.id, text: "disk siliniyor…" });
    if (ask.op === MOVEDISK) return void start(MOVEDISK, [[GUEST, g.target], [SETVAR, `disk=${ask.disk.name} gb=${ask.disk.size}`], [STORE, ask.f.store]], { id: g.id, text: "disk taşınıyor…" }, IN_APP);
    if (ask.op === GROWDISK) {
      const d = ask.disk, n = Number(ask.f.size), ok = whole(ask.f.size) && (n > d.size || n === d.size && growsInside(g, d)); // aynı boyut: yarım kalan klasör büyütmesi yinelenir
      note(ok ? "" : "Yeni boyut şimdikinden büyük bir tam sayı olmalı.");
      return void (ok && start(GROWDISK, [[GUEST, g.target], [SETVAR, `disk=${d.name} gb=${d.size} yeni=${n}`]], { id: g.id, text: "disk büyüyor…" }, IN_APP));
    }
    if (ask.op === DELNET) return void start(DELNET, [[GUEST, g.target], [SETVAR, `kart=${ask.net.name} mac=${ask.net.mac}`]], { id: g.id, text: "ağ kartı siliniyor…" }, IN_APP);
    if (ask.op === ADDNET || ask.op === EDITNET) {
      const r = netRequest(ask.f, ask.net);
      note(r.bad || "");
      return void (!r.bad && start(ask.op, [[GUEST, g.target], [SETVAR, r.text]], { id: g.id, text: ask.net ? "ağ kartı değişiyor…" : "ağ kartı ekleniyor…" }, IN_APP));
    }
    if (ask.f) return more(g);
    if (ask.op === RESIZE) return resize(g);
    power(g, ask.op);
  }
  document.addEventListener("toggle", e => { // toggle yukarı çıkmaz: yakalama aşamasında dinlenir
    if (box && box.contains(e.target) && e.target.matches("[data-fold]")) unfolded[e.target.open ? "add" : "delete"](e.target.dataset.fold);
  }, true);
  window.addEventListener("keylab:taskexit", e => {
    const d = e.detail || {};
    if (!d.pkg && d.action === KEYTASK && d.server === srv) return void keyDone(d.code);
    if (d.pkg !== PKG) return;
    cleaning = Promise.all((USES[d.action] || []).map(n => setVar(d.server, n, "").catch(() => { /* yalnız bu eylem okur; sonraki istek yeniden yazar */ })));
    if (d.server !== srv) return;
    if (work && work.action === d.action) work = null;
    if ((d.action === CREATE || d.action === CREATE_CT) && d.code === 0) form = null; // hata olursa yazılanlar formda kalır
    if (box && box.isConnected) mount();
  });

  // görev sekmesi bitmeden kapatıldı: çıkış olayı gelmez
  window.addEventListener("keylab:taskclosed", e => {
    if (e.detail.server !== srv || e.detail.action === SCREEN) return;
    making = ""; work = null;
    if (data) paint();
  });

  return { render };
}
