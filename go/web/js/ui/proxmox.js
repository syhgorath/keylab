/* KeyLab — Proxmox sunucusunun "Proxmox" sekmesi: genel bakış (kullanım, depolar, son görevler, ISO indirme ve silme), sanal makineler (VM) ve container'lar (CT) kart olarak, güç düğmeleri, boyut, snapshot'lar, yedekler, silme, "Yeni VM" ve "Yeni container" penceresi
   (#vmmodal), kurulumu tamamlama ve kurulan VM'i sunucu listesine ekleme. Veri `proxmox` paketinin son okumasıdır; sekme açılınca sunucuya
   bağlanılmaz. Değerler sunucudan ve VM'lerin içinden gelir: hepsi kaçışlanır. Asıl denetim pakettedir. Yeni konuğun parolası yalnız terminalde
   sorulur, buraya hiç gelmez. Testler: go/webtest/proxmox.test.js */
import { $, $$, esc, json, ago, toast } from "../lib/util.js";
import { appState } from "../state.js";
import { initConsole, openConsole, TASK as SCREEN } from "./console.js";

const PKG = "proxmox", READ = "status", POWER = "power", RESIZE = "resize", CREATE = "vm_create", CREATE_CT = "ct_create", FINISH = "vm_finish", DELETE = "delete", SNAP = "snapshot", BACK = "snapshot_rollback", UNSNAP = "snapshot_delete";
const BACKUP = "backup", RESTORE = "backup_restore", OVER = "backup_overwrite", UNBACK = "backup_delete", GETISO = "iso_download", DELISO = "iso_delete";
export const PVE_TAB = PKG;
const SPEC = "proxmox_vm_spec", CT_SPEC = "proxmox_ct_spec", KEY = "proxmox_vm_key", GUEST = "proxmox_guest", OP = "proxmox_power", SIZE = "proxmox_size", SNAPVAR = "proxmox_snapshot", VOL = "proxmox_backup", STORE = "proxmox_store", ISOVER = "proxmox_iso";
const USES = { [POWER]: [GUEST, OP], [RESIZE]: [GUEST, SIZE], [CREATE]: [SPEC, KEY], [CREATE_CT]: [CT_SPEC, KEY], [FINISH]: [GUEST], [DELETE]: [GUEST], [SNAP]: [GUEST, SNAPVAR], [BACK]: [GUEST, SNAPVAR], [UNSNAP]: [GUEST, SNAPVAR], [BACKUP]: [GUEST, STORE], [RESTORE]: [VOL, STORE], [OVER]: [GUEST, VOL], [UNBACK]: [VOL], [GETISO]: [ISOVER, STORE], [DELISO]: [ISOVER] }; // eylem bitince silinen değişkenler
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
  const unfolded = new Set(); // açık snapshot ve yedek listeleri: yeniden çizilince açık kalır
  let work = null; // süren eylem: { action, id, text } (id "" ise yeni VM)

  let cleaning = null;

  const isOpen = () => modal.classList.contains("open"), shut = () => modal.classList.remove("open");
  const known = g => (appState.home.servers || []).find(s => g.ip && s.host === g.ip);
  const badge = (cls, text) => `<span class="badge ${cls}">${text}</span>`;
  const warn = t => `<div class="small set-warn">${t}</div>`;
  const btn = (act, text, cls = "") => `<button type="button" class="btn sm${cls ? " " + cls : ""}" data-pve="${act}">${text}</button>`;

  /* ---- kartlar ---- */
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

  function buttonsHtml(g, can) {
    const have = known(g), key = data.keys.find(k => k.fp === g.key), out = [];
    if (data.action === "ready" && g.running) out.push(btn("console", "Konsol", g.stage === "installing" ? "primary" : ""));
    if (can && g.target) {
      if (g.stage === "installing") out.push(btn("stop", OPS.stop[0]));
      else if (g.stage === "finish" && !g.running) out.push(btn("finish", "Kurulumu tamamla", "primary"));
      else if (g.running) out.push(...["reboot", "shutdown", "stop"].map(op => btn(op, OPS[op][0])));
      else out.push(btn("start", OPS.start[0], "primary"));
      if (g.unused && g.running && g.stage === "ready") out.push(btn("grow", "Bölümü büyüt", "primary"));
      if (!g.mine || g.stage === "ready") out.push(btn(RESIZE, "Boyut"));
      if (g.mine && !g.running) out.push(btn("delete", "Sil"));
    }
    if (have) out.push(btn("open", "Sunucuyu aç"));
    else if (g.stage === "ready" && g.ip && g.user && key) out.push(btn("add", "KeyLab'a ekle", "primary"));
    return out.length ? `<div class="app-btns">${out.join("")}</div>` : "";
  }

  // kurulumu bitmemiş VM'de snapshot alınmaz: paket de reddeder
  function snapsHtml(g, can) {
    const list = g.snapshots || [], take = can && g.target && (!g.mine || g.stage === "ready");
    if (!list.length && !take) return "";
    return `<details class="vm-snaps small" data-fold="snap:${esc(g.id)}"${unfolded.has("snap:" + g.id) ? " open" : ""}><summary>Snapshot'lar <b>${list.length}</b></summary>${list.length ? `<ul>${list.map(s => `<li data-snap="${esc(s.name)}"><code>${esc(s.name)}</code> <span class="muted">${when(s.time)}</span>${s.ram ? ` ${badge("plain", "bellek dahil")}` : ""}${s.ready ? "" : ` ${badge("warn", "yarım kalmış")}`}
      ${can && g.target ? `<span class="app-btns">${s.ready ? btn(BACK, SNAPS[BACK][0]) : ""}${btn(UNSNAP, "Sil")}</span>` : ""}</li>`).join("")}</ul>` : '<div class="muted">Snapshot yok.</div>'}${take ? btn(SNAP, SNAPS[SNAP][0]) : ""}</details>`;
  }

  const dumpHtml = (b, name = "") => `<b>${when(b.time)}</b> <span class="muted">${size(b.size)} · ${esc(b.vol.split(":")[0])}</span>${b.note && b.note !== name ? ` <code>${esc(b.note)}</code>` : ""}${b.protected ? ` ${badge("plain", "korumalı")}` : ""}`;
  const dumpRow = (b, name, acts) => `<li data-vol="${esc(b.vol)}">${dumpHtml(b, name)}${acts.length ? `<span class="app-btns">${acts.join("")}</span>` : ""}</li>`;
  const dumpActs = (b, can, over) => (can ? [btn(RESTORE, BACKS[RESTORE][0]), over ? btn(OVER, BACKS[OVER][0]) : "", b.protected ? "" : btn(UNBACK, "Sil")] : []);

  function backupsHtml(g, can) {
    const list = (data.pve.backups || []).filter(b => b.kind === g.kind && b.guest === g.id), take = can && g.target && (!g.mine || g.stage === "ready");
    if (!list.length && !take) return "";
    return `<details class="vm-snaps vm-backs small" data-fold="back:${esc(g.id)}"${unfolded.has("back:" + g.id) ? " open" : ""}><summary>Yedekler <b>${list.length}</b></summary>${list.length ? `<ul>${list.map(b => dumpRow(b, g.name, dumpActs(b, can, g.target && !g.running))).join("")}</ul>` : '<div class="muted">Yedek yok.</div>'}
      ${list.length && can && g.running ? "<div class=\"muted\">Yedeği bunun üstüne yazmak için önce kapatın.</div>" : ""}${!take ? "" : (data.pve.backupStores || []).length ? btn(BACKUP, BACKS[BACKUP][0]) : '<div class="muted">Yedek tutabilen depo yok. Proxmox\'ta Datacenter > Storage altında bir deponun Content listesine Backup ekleyin.</div>'}</details>`;
  }

  // listede konuğu kalmamış yedekler
  const orphans = w => (w.backups || []).filter(b => !w.guests.some(g => g.id === b.guest && g.kind === b.kind));
  function orphansHtml(w, can) {
    const list = orphans(w);
    return list.length ? `<details class="vm-snaps vm-orphans small" data-fold="orphans"${unfolded.has("orphans") ? " open" : ""}><summary>Silinmiş VM ve container'ların yedekleri <b>${list.length}</b></summary><ul>${list.map(b => (ask && !ask.id && ask.vol === b.vol && can ? `<li data-vol="${esc(b.vol)}">${backAskHtml()}</li>`
      : `<li data-vol="${esc(b.vol)}"><span class="tag">${b.kind === "ct" ? "CT" : "VM"}</span> <span class="mono">${esc(b.guest)}</span> ${dumpHtml(b)}${work && work.vol === b.vol ? ` ${badge("info", work.text)}` : ""}${can && !work ? `<span class="app-btns">${dumpActs(b, can, false).join("")}</span>` : ""}</li>`)).join("")}</ul></details>` : "";
  }

  function cardHtml(g, can) {
    const on = work && work.id === g.id, state = on ? ["info", work.text] : g.stage === "installing" ? ["info", "kuruluyor"] : g.stage === "finish" ? ["warn", "tamamlanmayı bekliyor"] : g.stage === "broken" ? ["warn", "yarım kaldı"] : g.running ? ["ok", "çalışıyor"] : ["plain", "kapalı"];
    const lostKey = g.stage === "ready" && g.ip && g.user && !known(g) && !data.keys.some(k => k.fp === g.key);
    return `<li class="vm-card${g.running ? "" : " off"}" data-guest="${esc(g.id)}"><div class="vm-name"><span class="tag">${g.kind === "ct" ? "CT" : "VM"}</span><b>${esc(g.name)}</b>${badge(state[0], state[1])}</div>
      <div class="small muted"><span class="mono">${esc(g.id)}</span> · ${esc(g.cores)} <span>çekirdek</span> · <span>disk</span> ${esc(g.disk)} GB${g.ip ? ` · <code>${esc(g.ip)}</code>` : ""}</div>
      ${g.running && g.memory && g.stage !== "installing" ? `<div class="small muted"><span>bellek</span> ${gb(g.memoryUsed)} / ${gb(g.memory)} GB<progress max="${esc(g.memory)}" value="${esc(Math.min(g.memory, g.memoryUsed))}"></progress></div>` : `<div class="small muted"><span>bellek</span> ${gb(g.memory)} GB</div>`}
      ${g.running && g.uptime ? `<div class="small muted"><span>açılış:</span> ${esc(ago(new Date((data.pve.read - g.uptime) * 1000).toISOString()))}</div>` : ""}
      ${g.pending ? warn("Yeni işlemci ya da bellek değeri bekliyor: yeniden başlatınca geçerli olur.") : ""}
      ${g.unused ? `<div class="small set-warn"><span>Diskte kullanılmayan alan:</span> ${esc(g.unused)} GB</div>` : ""}
      ${g.stage === "installing" ? "<ol class=\"small\"><li>Konsol'u açın.</li><li>\"Continue with autoinstall?\" sorusu duruyorsa \"yes yaz\" düğmesine basın.</li><li>Kurulum bitince VM kendini kapatır; o zaman \"Sunucudan oku\" deyin.</li></ol>" : ""}
      ${g.stage === "broken" ? warn("Kurulumu yarım kaldı: kapatıp silin, sonra yeniden açın.") : ""}
      ${g.stage === "finish" ? '<div class="small muted">Kurulum bitti gibi görünüyor. "Kurulumu tamamla" VM\'i açar, kurulduğunu doğrular ve kurulum ISO\'larını çıkarır.</div>' : ""}
      ${g.checks.length ? `<div class="set-badges">${g.checks.map(c => `<span class="badge ${RESULT[c.result][0]}"${c.text ? ` title="${esc(c.text)}"` : ""}><span>${CHECK[c.id]}</span> <span>${RESULT[c.result][1]}</span></span>`).join("")}</div>` : ""}
      ${g.checks.filter(c => c.result === "problem" && c.text).map(c => `<div class="small set-warn"><span>${CHECK[c.id]}:</span> <code>${esc(c.text)}</code></div>`).join("")}
      ${g.hostKey && !known(g) ? `<details class="small muted"><summary>Sunucu anahtarı</summary><span>İlk bağlantıda bununla karşılaştırın:</span> <code>${esc(g.hostKey)}</code></details>` : ""}
      ${lostKey ? warn("İçine konan SSH anahtarı bu bilgisayarda bulunamadı. Sunucuyu \"Sunucu ekle\" sayfasından ekleyip anahtarını seçin.") : ""}
      ${ask && ask.id === g.id && can ? "" : snapsHtml(g, can && !work) + backupsHtml(g, can && !work)}
      ${on ? (g.running && g.kind === "vm" && work.action === FINISH ? `<div class="app-btns">${btn("console", "Konsol")}</div>` : "") : ask && ask.id === g.id && can ? askHtml(g) : buttonsHtml(g, can && !work)}</li>`;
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

  function taskHtml(t) {
    const state = !t.status ? ["info", "sürüyor"] : t.status === "OK" ? ["ok", "✔"] : t.status.startsWith("WARNINGS") ? ["warn", "uyarı"] : ["warn", "hata"];
    return `<li>${badge(state[0], state[1])} <span>${esc(TASKS[t.type] || t.type)}</span>${t.id ? ` <span class="mono">${esc(t.id)}</span>` : ""} <span class="muted">${when(t.start)}</span> <span class="muted">${esc(t.user)}</span>${state[1] === "hata" ? `<div><code>${esc(t.status)}</code></div>` : ""}</li>`;
  }

  function overviewHtml(w, can) {
    const n = w.node, all = w.storages || [], tasks = w.tasks || [], failed = tasks.filter(t => t.status && t.status !== "OK" && !t.status.startsWith("WARNINGS")).length;
    return `<section class="card pve-over"><div class="card-head"><h2>Genel bakış</h2><div class="spacer"></div>${n ? `<span class="small muted">Proxmox VE ${esc(n.version)}</span>${n.uptime ? ` <span class="small muted"><span>açılış:</span> ${when(w.read - n.uptime)}</span>` : ""}` : ""}</div>
      <div class="card-body">${n ? `<div class="pve-meters">${meter("<b>İşlemci</b>", `%${esc(n.cpu)}`, n.cpu, 100)}${meter("<b>Bellek</b>", `${gb(n.memoryUsed)} / ${gb(n.memory)} GB`, n.memoryUsed, n.memory)}${meter("<b>Kök disk</b>", `${esc(n.diskUsed)} / ${esc(n.disk)} GB`, n.diskUsed, n.disk)}</div>` : '<div class="small muted">Genel durum okunmamış. "Sunucudan oku" deyin.</div>'}
        ${all.length ? `<h3 class="small muted">Depolar</h3><div class="pve-meters">${all.filter(s => s.active).map(s => meter(`<code>${esc(s.name)}</code>`, `${esc(s.type)} · ${esc(s.total - s.free)} / ${esc(s.total)} GB`, s.total - s.free, s.total)).join("")}</div>` : ""}
        ${all.filter(s => !s.active).map(s => `<div class="small set-warn"><code>${esc(s.name)}</code> <span>deposu etkin değil.</span></div>`).join("")}
        ${isosHtml(w, can)}
        ${tasks.length ? `<details class="vm-snaps small" data-fold="tasks"${unfolded.has("tasks") ? " open" : ""}><summary>Son görevler <b>${tasks.length}</b>${failed ? ` ${badge("warn", `<span>hatalı:</span> ${failed}`)}` : ""}</summary><ul>${tasks.map(taskHtml).join("")}</ul></details>` : ""}</div></section>`;
  }

  const newCard = () => `<li class="vm-card" data-guest=""><div class="vm-name"><span class="tag">${work.action === CREATE_CT ? "CT" : "VM"}</span><b>${esc(work.name)}</b>${badge("info", work.text)}</div><div class="small muted">${work.action === CREATE_CT ? "Container'ın parolasını terminalde belirleyin; gerisi kendiliğinden kurulur." : "VM'in parolasını terminalde belirleyin; sonra VM açılır ve kurulum başlar."}</div></li>`;

  // Yeni VM'i engelleyen her şey; boşsa açılabilir. Kapasite engel değildir, pencerede uyarı olarak yazılır.
  const blockers = w => [
    !w.kvm && "Bu Proxmox'ta donanım sanallaştırması (KVM) kapalı. Proxmox'un kendisi bir VM ise dış tarafta iç içe sanallaştırmayı açın.",
    w.cluster && "Bu Proxmox bir kümenin parçası; yeni VM yalnız tek sunuculu Proxmox'ta açılır.",
    !w.stores.length && "VM diski tutabilen etkin depo yok.",
    !w.isos.length && "Ubuntu Server ISO'su yok. Genel bakış bölümünde \"ISO indir\" deyin.",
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
    if (ask && ask.op !== GETISO && !(ask.op === DELISO ? w && w.isos.includes(ask.vol) : ask.id ? guests.some(g => g.id === ask.id) : orphans(w).some(b => b.vol === ask.vol))) ask = null;
    box.innerHTML = `${w ? overviewHtml(w, can) : ""}<section class="card"><div class="card-head"><h2>Sanal makineler ve container'lar</h2><div class="spacer"></div>${w ? `<span class="small muted"><span>okundu:</span> ${esc(ago(new Date(w.read * 1000).toISOString()))}</span>` : badge("plain", "okunmadı")}
        ${ready ? `<button type="button" class="btn sm" data-pve="read"${work ? " disabled" : ""}>${work && work.action === READ ? "okunuyor…" : "Sunucudan oku"}</button>` : ""}${can ? `<button type="button" class="btn sm primary" data-pve="new"${stop.length ? ' disabled aria-describedby="vm-stop"' : work ? " disabled" : ""}>+ Yeni VM</button> <button type="button" class="btn sm primary" data-pve="newct"${ctStop.length ? ' disabled aria-describedby="ct-stop"' : work ? " disabled" : ""}>+ Yeni container</button>` : ""}</div>
      <div class="card-body">${why ? warn(why) : ""}${data.error ? warn(`<span>Son okuma açılamadı:</span> ${esc(data.error)}`) : ""}${stopHtml("vm-stop", "Yeni VM şu an açılamaz:", stop)}${stopHtml("ct-stop", "Yeni container şu an açılamaz:", ctStop)}
        ${ready && !w ? '<div class="small muted">Önce "Sunucudan oku" deyin: VM\'ler, container\'lar, depolar ve ISO\'lar okunur, hiçbir şey değişmez.</div>' : ""}
        <div class="small set-warn" data-pvemsg role="status"></div>
        ${guests.length || (work && work.name) ? `<ul class="vm-grid">${work && work.name ? newCard() : ""}${guests.map(g => cardHtml(g, can)).join("")}</ul>` : ""}
        ${w && !guests.length ? '<div class="small muted">Bu Proxmox\'ta sanal makine ya da container yok.</div>' : ""}${w && w.cut ? warn("Liste çok uzun: yalnız bir bölümü gösteriliyor.") : ""}${w ? orphansHtml(w, can) : ""}</div></section>`;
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
    if (server !== srv) { form = null; data = null; making = ""; ask = null; work = null; unfolded.clear(); shut(); }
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
      work = { action, ...job }; ask = null; paint(); // biten eylemin olayı açma yanıtından önce gelebilir: durum önce yazılır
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
    if (!box || !ask || !box.contains(e.target)) return;
    if (e.target.matches("[data-pvesnap]")) ask.snap = e.target.value.trim();
    if (e.target.matches("[data-pvesize]")) ask.size[e.target.dataset.pvesize] = e.target.value;
    if (e.target.matches("[data-pvever]")) ask.ver = e.target.value;
    if (e.target.matches("[data-pvestore]")) ask.store = e.target.value;
    if (!e.target.matches("[data-pvename]")) return;
    $('[data-pve="yes"]', e.target.closest("li")).disabled = e.target.value !== data.pve.guests.find(g => g.id === ask.id).name;
  });
  document.addEventListener("click", e => {
    const b = box && box.isConnected && box.contains(e.target) ? e.target.closest("[data-pve]") : null;
    if (!b || b.disabled) return;
    const act = b.dataset.pve, li = b.closest("[data-guest]"), g = li && data.pve.guests.find(x => x.id === li.dataset.guest);
    if (act === "read") return void start(READ, [], { id: null }, { quiet: true });
    if (act === "new") return newVM();
    if (act === "newct") return newCT();
    if (act === "no") { ask = null; return paint(); }
    if (BACKS[act]) {
      const row = b.closest("[data-vol]"), id = g ? g.id : "";
      ask = { id, op: act, vol: row ? row.dataset.vol : "" };
      ask.store = (storesFor(act, dump())[0] || {}).name;
      unfolded.add(g ? "back:" + id : "orphans"); paint(); $(".vm-ask [data-pve=no]", box).focus(); return;
    }
    if (act === GETISO) { ask = { id: "", op: act, ver: UBUNTUS[0], store: isoStores(data.pve)[0].name }; paint(); $("[data-pvever]", box).focus(); return; }
    if (act === "yes" && ask && ask.op === GETISO) {
      const room = isoStores(data.pve).find(s => s.name === ask.store).free >= ISO_ROOM;
      note(room ? "" : "Bu depoda yer yetmiyor: ISO için en az 4 GB boş yer gerekir.");
      return void (room && start(GETISO, [[ISOVER, ask.ver], [STORE, ask.store]], { id: null, text: "indiriliyor…" }, IN_APP));
    }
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
    if (SNAPS[act]) { unfolded.add("snap:" + g.id); ask = { id: g.id, op: act, snap: act === SNAP ? stamp(new Date()) : b.closest("[data-snap]").dataset.snap }; paint(); $(`[data-guest="${g.id}"] ${act === SNAP ? "[data-pvesnap]" : '[data-pve="no"]'}`, box).focus(); return; }
    if (act === RESIZE) { ask = { id: g.id, op: act, size: Object.fromEntries(SIZES.map(([k, from]) => [k, String(g[from])])) }; paint(); $(`[data-guest="${g.id}"] [data-pvesize]`, box).focus(); return; }
    if (act !== "yes") { ask = { id: g.id, op: act }; paint(); $(`[data-guest="${g.id}"] ${act === "delete" ? "[data-pvename]" : '[data-pve="no"]'}`, box).focus(); return; }
    if (ask.op === "delete") return void start(DELETE, [[GUEST, g.target]], { id: g.id, text: "siliniyor…" });
    if (SNAPS[ask.op]) return snapshot(g);
    if (ask.op === RESIZE) return resize(g);
    power(g, ask.op);
  });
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
