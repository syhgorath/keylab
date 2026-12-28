/* KeyLab — şifreli kasa arayüzü (API: bkz. vault_api.go; çekirdek: internal/vault).
   - Açılışta kasa dosyası var ve kilitliyse tam ekran GİRİŞ perdesi (#vault-lock): ana parola doğruysa kasadaki passphrase'ler özel ajana yüklenir.
   - Oturum ortasında sunucu 423 verirse (boşta kilit / başka sekmeden kilit) perde yeniden iner; açık pencereler ve çalışan işler yerinde kalır.
   - Üst çubuktaki anahtar düğmesi kasa penceresini (#vault-modal) açar: kasa yoksa oluşturma formu, varsa her sunucu bir satır; hücreden ekle/değiştir/sil.
     Kayıtlı değer hiç gelmez: passphrase ve sudo hep aynı sayıda noktayla, knock dizisi sunucunun verdiği ipucuyla (ilk/son rakam) gösterilir.
   - Kilitleme penceredeki ve "Kilitle ve çık" menüsündeki düğmeyle; Ayarlar > Kasa kartı: ana parolayı değiştir, kasayı kaldır.
   - Misafir (USB) modda Keychain'in yerini tutar; normal modda isteğe bağlıdır (kasa yoksa Keychain).
   Bu GERÇEK bir kilittir (gizlilik perdesinden [privacy.js] farklı): ana parola olmadan kasadaki kayıtlar ve kasanın ajana yüklediği anahtarlar yoktur.
   Parolalar yalnız istek gövdesinde gider; alanlar her işlemden sonra temizlenir; yanıtlar sır içermez. */
import { $, esc, t, toast } from "../lib/util.js";
import { appState } from "../state.js";
import { knockSeqOK } from "./knock.js";

const post = async (path, body) => {
  const r = await fetch(path, { method: "POST", headers: { "X-Requested-With": "sshpocket" }, body: JSON.stringify(body || {}) });
  const txt = await r.text().catch(() => ""); let d = {};
  try { d = txt ? JSON.parse(txt) : {}; } catch (e) { d = { error: txt.trim() }; } // bazı uçlar (ör. /api/knock) düz metin hata döner
  return { ok: r.ok, status: r.status, data: d };
};
const get = async () => { const r = await fetch("/api/vault", { headers: { "X-Requested-With": "sshpocket" } }); if (!r.ok) throw new Error(r.status); return r.json(); };
const fmt = (s, o) => Object.keys(o).reduce((a, k) => a.split("{" + k + "}").join(o[k]), s);

export function initVault({ getServers = () => [], reloadPage = () => location.reload(), reloadData = () => {}, openSettings = () => {}, setTimer = (f, ms) => setTimeout(f, ms) } = {}) {
  let st = { available: false }, startedLocked = false, curtainOn = false, from = null, waitTimer = 0;
  let edit = null, hints = {}; // edit: { s: sunucu, k: "pp"|"knock"|"sudo", mode: "menu"|"sure"|"input" }

  const setInert = on => {
    for (const el of Array.from(document.body.children)) {
      if (el.id === "vault-lock" || el.tagName === "SCRIPT") continue;
      if (on) el.setAttribute("inert", ""); else el.removeAttribute("inert");
    }
  };

  /* ---------------- giriş perdesi ---------------- */
  function showCurtain(msg) {
    const el = $("#vault-lock"); if (!el) return;
    closeModal(); // yarım yazılmış sır perdenin arkasında kalmasın
    if (!curtainOn) { from = document.activeElement; curtainOn = true; el.hidden = false; setInert(true); }
    $("#vault-lock-err").textContent = msg || "";
    $("#vault-lock-pw").value = "";
    $("#vault-lock-pw").focus();
  }
  function hideCurtain() {
    const el = $("#vault-lock"); if (!el || !curtainOn) return;
    curtainOn = false; el.hidden = true; setInert(false);
    if (window.KeyLabModalTrap) window.KeyLabModalTrap.sync();
    if (from && from.isConnected && from.focus) from.focus();
    from = null;
  }
  // base: bekleme mesajının önüne konan açıklama (ör. "Ana parola yanlış."); süre bitince ekranda yalnız o kalır
  function countdown(n, base = "") {
    clearTimeout(waitTimer);
    const btn = $("#vault-lock-go");
    if (n <= 0) { btn.disabled = false; $("#vault-lock-err").textContent = base; return; }
    btn.disabled = true;
    $("#vault-lock-err").textContent = (base ? base + " " : "") + fmt(t("vault_wait", "Çok fazla yanlış deneme; {n} sn bekleyin."), { n });
    waitTimer = setTimer(() => countdown(n - 1, base), 1000);
  }
  async function submitUnlock(e) {
    e.preventDefault();
    const pw = $("#vault-lock-pw").value; if (!pw) return;
    const btn = $("#vault-lock-go"); btn.disabled = true;
    let r;
    try { r = await post("/api/vault/unlock", { password: pw }); } catch (err) { r = { ok: false, status: 0, data: { error: String(err.message || err) } }; }
    $("#vault-lock-pw").value = "";
    if (r.ok) {
      const failed = r.data.failed || [];
      hideCurtain(); await refresh();
      if (startedLocked) { reloadPage(); return; } // sayfa kilitliyken yüklendi: eksik başlangıç istekleri için tam yenile
      reloadData();
      toast(fmt(t("vault_opened", "Kasa açıldı: {n} anahtar ajana yüklendi."), { n: (r.data.loaded || []).length }) + (failed.length ? " " + fmt(t("vault_failed", "Yüklenemeyen: {names}"), { names: failed.join(", ") }) : ""));
      return;
    }
    btn.disabled = false;
    if (r.status === 429) { countdown(r.data.retryAfter || 1); return; }
    const msg = r.status === 401 ? t("vault_wrong", "Ana parola yanlış.") : (r.data.error || t("vault_err", "Kasa açılamadı."));
    $("#vault-lock-err").textContent = msg;
    if (r.data.retryAfter > 0) countdown(r.data.retryAfter, msg);
    $("#vault-lock-pw").focus();
  }

  /* ---------------- durum ---------------- */
  async function refresh() {
    try { st = await get(); } catch (e) { st = { available: false }; }
    paint();
    return st;
  }
  function paint() {
    const card = $("#vault-card"); if (!card) return;
    // sunucu sayfası "kasada kayıtlı" rozetini buradan okur; değişince sayfa yeniden çizilsin
    const was = (appState.vaultStored || []).join(","), now = st.available && st.unlocked ? (st.stored || []) : [];
    appState.vaultStored = now; appState.vaultKnock = st.available && st.unlocked ? (st.knock || []) : [];
    window.dispatchEvent(new CustomEvent("keylab:vaultsudo", { detail: st.available && st.unlocked ? (st.sudo || []) : [] })); // terminal: "Kasadan gönder" düğmesi
    if (now.join(",") !== was) window.dispatchEvent(new CustomEvent("keylab:vaultstate"));
    card.hidden = !st.available;
    $("#vault-btn").hidden = !st.available;
    const open = !!(st.available && st.exists && st.unlocked);
    $("#vault-lock-btn").hidden = $("#vault-lock-now").hidden = !open;
    if (!st.available) return;
    $("#vault-new").hidden = st.exists;
    $("#vault-open").hidden = $("#vault-entries").hidden = !open;
    $("#vault-kc").hidden = !!st.private || st.exists; $("#vault-foot-kc").hidden = !!st.private;
    $("#vault-go").textContent = st.exists ? t("vault_go", "Kasa penceresini aç") : t("vault_create", "Kasa oluştur");
    $("#vault-state").textContent = !st.exists ? t("vault_s_none", "kasa yok") : st.unlocked ? t("vault_s_open", "açık") : t("vault_s_locked", "kilitli");
    if (!open) { $("#vault-idle").textContent = ""; $("#vault-rows").textContent = ""; edit = null; return; }
    if (!(edit && edit.mode === "input")) drawRows(); // yazarken gelen arka plan yenilemesi alanı silmesin
    $("#vault-del-desc").textContent = st.private ? t("vault_del_desc_usb", "Kasa dosyası silinir ve geri getirilemez. Kasada knock dizisi varsa silinmez: önce dizileri not edip kasadan silin.") : t("vault_del_desc", "Kasa dosyası silinir ve geri getirilemez. Knock dizileri önce Keychain'e taşınır; passphrase ve sudo parolaları taşınmaz, yeniden sorulur.");
    $("#vault-idle").textContent = st.idleMin > 0 ? fmt(t("vault_idle_n", "{n} dk işlem yapılmazsa kilitlenir"), { n: st.idleMin }) : t("vault_idle_off", "otomatik kilit kapalı");
  }
  /* ---------------- kasa penceresi: satırlar ---------------- */
  const DOTS = "••••••••"; // hep 8: gerçek uzunluğu ele vermez
  const KINDS = {
    pp: { list: "stored", name: () => t("vault_c_pp", "Passphrase"), ph: () => t("vault_pp_ph", "Anahtar passphrase'i") },
    knock: { list: "knock", name: () => t("vault_c_knock", "Knock dizisi"), ph: () => t("vault_knock_ph", "ör. 7000,8000,9000") },
    sudo: { list: "sudo", name: () => t("vault_c_sudo", "Sudo parolası"), ph: () => t("vault_c_sudo", "Sudo parolası") },
  };
  const has = (s, k) => (st[KINDS[k].list] || []).includes(s);
  function cell(s, k) {
    const e = edit && edit.s === s && edit.k === k ? edit.mode : "", what = esc(`${s}: ${KINDS[k].name()}`);
    if (e === "input") return `<form class="vault-edit" autocomplete="off"><input type="password" autocomplete="off" spellcheck="false" data-lpignore="true" data-1p-ignore="true" placeholder="${esc(KINDS[k].ph())}" aria-label="${what}"><span class="vault-acts"><button class="btn sm primary" type="submit">${esc(t("vault_save", "Kaydet"))}</button><button class="btn sm" type="button" data-act="cancel">${esc(t("vault_cancel", "Vazgeç"))}</button></span></form>`;
    if (!has(s, k)) return `<button class="vault-plus" type="button" data-act="input" aria-label="${what}, ${esc(t("vault_plus", "Ekle"))}">+ ${esc(t("vault_plus", "Ekle"))}</button>`;
    const val = `<button class="vault-val mono" type="button" data-act="menu" aria-expanded="${!!e}" aria-label="${what}, ${esc(t("vault_has", "kayıtlı; değiştir ya da sil"))}">${esc((k === "knock" && hints[s]) || DOTS)}</button>`;
    return !e ? val : `${val}<span class="vault-acts"><button class="btn sm" type="button" data-act="input">${esc(t("vault_change", "Değiştir"))}</button><button class="btn sm dangerbtn" type="button" data-act="rm">${esc(e === "sure" ? t("vault_sure", "Emin misiniz?") : t("vault_rm", "Sil"))}</button></span>`;
  }
  function drawRows() {
    const names = [...new Set([...getServers(), ...(st.stored || []), ...(st.knock || []), ...(st.sudo || [])])];
    $("#vault-rows").innerHTML = names.map(s => `<tr data-s="${esc(s)}"><th scope="row" class="mono">${esc(s)}</th>${Object.keys(KINDS).map(k => `<td data-k="${k}">${cell(s, k)}</td>`).join("")}</tr>`).join("")
      || `<tr><td colspan="4" class="muted small">${esc(t("vault_no_srv", "Henüz sunucu yok. Önce sunucu ekleyin."))}</td></tr>`;
    // sudo parolası eklenirken: sunucuda iki adımlı giriş işaretli değilse uyarı (eklemeyi engellemez)
    const w = $("#vault-sudo-warn"); w.hidden = !(edit && edit.mode === "input" && edit.k === "sudo" && (st.no2fa || []).includes(edit.s));
    w.textContent = w.hidden ? "" : "⚠ " + fmt(t("vault_sudo_warn", "{s}: iki adımlı giriş işaretli değil. Kasa açıkken bu bilgisayarı ele geçiren biri sunucuda hem oturum hem root yetkisi alır. Önce iki adımlı girişi kurmanız önerilir."), { s: edit.s });
  }
  const cellOf = (s, k) => [...$("#vault-rows").children].find(r => r.dataset.s === s)?.querySelector(`td[data-k="${k}"]`);
  function setEdit(next, at = next) { // at: çizimden sonra odağın kalacağı hücre
    edit = next; drawRows();
    const c = at && cellOf(at.s, at.k); if (!c) return;
    (c.querySelector("input") || (next && next.mode === "sure" && c.querySelector('[data-act="rm"]')) || c.querySelector("button")).focus();
  }
  async function loadHints() { // knock ipucu Port knocking penceresindekiyle aynı uçtan gelir (dizinin kendisi gelmez)
    const next = {};
    await Promise.all((st.knock || []).map(async s => { try { const r = await fetch("/api/knock?name=" + encodeURIComponent(s), { headers: { "X-Requested-With": "sshpocket" } }); if (r.ok) next[s] = (await r.json()).hint || ""; } catch (e) { /* noktayla gösterilir */ } }));
    hints = next;
    if (isOpen() && !edit && st.unlocked) drawRows();
  }
  const isOpen = () => $("#vault-modal").classList.contains("open");
  async function openModal() {
    msg("", false); edit = null; paint(); $("#vault-modal").classList.add("open");
    if (!st.exists) { $("#vault-new-pw").focus(); return; }
    await refresh(); await loadHints();
  }
  function closeModal() {
    if (!isOpen()) return;
    $("#vault-modal").classList.remove("open"); edit = null; $("#vault-rows").textContent = "";
    $("#vault-new-pw").value = ""; $("#vault-new-pw2").value = "";
  }

  const say = id => (text, bad) => { const el = $(id); el.textContent = text || ""; el.classList.toggle("bad", !!bad); };
  const msg = say("#vault-msg"), setMsg = say("#vault-set-msg"); // pencere / Ayarlar kartı
  const errText = r => r.status === 401 ? t("vault_wrong", "Ana parola yanlış.") : r.status === 429 ? fmt(t("vault_wait", "Çok fazla yanlış deneme; {n} sn bekleyin."), { n: r.data.retryAfter || 1 }) : (r.data.error || t("vault_err", "İşlem başarısız."));

  async function lockNow() {
    const r = await post("/api/vault/lock");
    if (!r.ok) { toast(errText(r)); return; }
    await refresh(); startedLocked = false; showCurtain("");
  }

  /* ---------------- ayarlar kartı ---------------- */
  async function create() {
    const a = $("#vault-new-pw").value, b = $("#vault-new-pw2").value;
    if (a !== b) { msg(t("vault_mismatch", "Parolalar aynı değil."), true); return; }
    if ([...a].length < 8) { msg(t("vault_short", "Ana parola en az 8 karakter olmalı."), true); return; }
    const r = await post("/api/vault/create", { password: a });
    $("#vault-new-pw").value = ""; $("#vault-new-pw2").value = "";
    if (!r.ok) { msg(errText(r), true); return; }
    msg(t("vault_created", "Kasa oluşturuldu ve açık. Kayıtlarınızı aşağıdan ekleyin."), false); await refresh();
  }
  // Hücreye yazılanı kaydeder. Passphrase önce gerçek ssh-add ile doğrulanır; knock dizisi mevcut Port knocking yoluyla (POST /api/knock) kasaya
  // yazılır ve protokol/bekleme mevcut ayarla korunur. Alan her denemeden sonra boşaltılır.
  async function save(s, k, input) {
    const v = k === "knock" ? input.value.trim() : input.value; if (!v) return;
    if (k === "knock" && !knockSeqOK(v)) { msg(t("vault_knock_bad", "Knock dizisi 1-10 port olmalı: virgülle ayrılmış, her biri 1-65535, boşluksuz (örnek: 7000,8000,9000)."), true); return; }
    const b = input.form.querySelector('[type="submit"]'); b.disabled = true; input.value = "";
    let r;
    try {
      if (k === "pp") r = await post("/api/vault/passphrase", { server: s, passphrase: v });
      else if (k === "sudo") r = await post("/api/vault/sudo", { server: s, sudo: v });
      else {
        let proto = "tcp", delay = "300";
        try { const c = await (await fetch("/api/knock?name=" + encodeURIComponent(s), { headers: { "X-Requested-With": "sshpocket" } })).json(); proto = c.proto || proto; delay = c.delay || delay; } catch (e) { /* varsayılanlar */ }
        r = await post("/api/knock", { name: s, action: "save", proto, delay, seq: v });
      }
    } catch (e) { r = { ok: false, status: 0, data: { error: String(e.message || e) } }; }
    b.disabled = false;
    if (!r.ok) { msg(`${s}: ${errText(r)}`, true); if (input.isConnected) input.focus(); return; }
    const done = { pp: t("vault_done_pp", "passphrase eklendi ve anahtar ajana yüklendi"), knock: t("vault_done_knock", "knock dizisi eklendi"), sudo: t("vault_done_sudo", "sudo parolası eklendi (ilk işlemde sunucuda denenir)") }[k];
    msg(`${s}: ${done}.`, false);
    await changed(s, k);
  }
  async function remove(s, k) {
    const r = k === "knock" ? await post("/api/knock", { name: s, action: "disable" }) : await post(k === "pp" ? "/api/vault/passphrase/delete" : "/api/vault/sudo/delete", { server: s });
    if (!r.ok) { msg(`${s}: ${errText(r)}`, true); setEdit(null, { s, k }); return; }
    msg(fmt({ pp: t("vault_removed", "{s}: passphrase kasadan silindi."), knock: t("vault_knock_removed", "{s}: knock dizisi kasadan silindi; KeyLab artık vuruş göndermez."), sudo: t("vault_sudo_removed", "{s}: sudo parolası kasadan silindi; artık terminalde sorulur.") }[k], { s }), false);
    await changed(s, k);
  }
  async function changed(s, k) {
    if (edit && edit.s === s && edit.k === k) edit = null; // bu arada başka hücre açıldıysa ona dokunma
    await refresh(); if (k === "knock") await loadHints();
    if (isOpen() && !edit && st.unlocked) setEdit(null, { s, k });
    if (k === "knock") window.dispatchEvent(new CustomEvent("keylab:vaultstate")); // sunucu sayfasındaki knock satırı güncellensin
  }
  async function destroy() {
    const password = $("#vault-del-pw").value; if (!password) return;
    const r = await post("/api/vault/destroy", { password });
    $("#vault-del-pw").value = "";
    if (!r.ok) { setMsg(errText(r), true); return; }
    setMsg(t("vault_deleted", "Kasa silindi."), false); await refresh();
    window.dispatchEvent(new CustomEvent("keylab:vaultstate"));
  }
  async function change() {
    const o = $("#vault-old-pw").value, n = $("#vault-chg-pw").value, n2 = $("#vault-chg-pw2").value;
    if (n !== n2) { setMsg(t("vault_mismatch", "Parolalar aynı değil."), true); return; }
    if ([...n].length < 8) { setMsg(t("vault_short", "Ana parola en az 8 karakter olmalı."), true); return; }
    const r = await post("/api/vault/password", { password: o, newPassword: n });
    for (const id of ["#vault-old-pw", "#vault-chg-pw", "#vault-chg-pw2"]) $(id).value = "";
    if (!r.ok) { setMsg(errText(r), true); return; }
    setMsg(t("vault_changed", "Ana parola değiştirildi."), false);
  }

  /* ---------------- bağlama ---------------- */
  $("#vault-lock-form").addEventListener("submit", submitUnlock);
  $("#vault-lock-btn").addEventListener("click", lockNow);
  $("#vault-lock-now").addEventListener("click", lockNow);
  $("#vault-create").addEventListener("click", create);
  $("#vault-chg-go").addEventListener("click", change);
  $("#vault-del-go").addEventListener("click", destroy);
  window.addEventListener("keylab:homeloaded", paint); // sunucu listesi (home) kasa durumundan sonra yüklenebilir
  window.addEventListener("keylab:vaultopen", openModal); // sunucu sayfası ve ekleme sihirbazı: "Kasaya git"
  $("#vault-btn").addEventListener("click", openModal); $("#vault-go").addEventListener("click", openModal);
  $("#vault-x").addEventListener("click", closeModal);
  $("#vault-settings").addEventListener("click", () => { closeModal(); openSettings(); $("#vault-card").scrollIntoView?.({ block: "center" }); });
  $("#vault-modal").addEventListener("click", e => { if (e.target.id === "vault-modal") closeModal(); });
  for (const id of ["#vault-new-pw", "#vault-new-pw2"]) $(id).addEventListener("keydown", e => { if (e.key === "Enter") create(); });
  // Esc önce açık hücreyi, sonra pencereyi kapatır (arkadaki pencere açık kalır)
  document.addEventListener("keydown", e => {
    if (e.key !== "Escape" || !isOpen() || curtainOn) return;
    e.preventDefault(); e.stopImmediatePropagation();
    if (edit) setEdit(null, { s: edit.s, k: edit.k }); else closeModal();
  }, true);
  $("#vault-rows").addEventListener("click", e => {
    const b = e.target.closest("button[data-act]"); if (!b) return;
    const s = b.closest("tr").dataset.s, k = b.closest("td").dataset.k, act = b.dataset.act, same = edit && edit.s === s && edit.k === k;
    if (act === "rm" && edit.mode === "sure") { remove(s, k); return; }
    msg("", false);
    setEdit(act === "cancel" || (act === "menu" && same) ? null : { s, k, mode: act === "rm" ? "sure" : act }, { s, k });
  });
  $("#vault-rows").addEventListener("submit", e => { e.preventDefault(); save(e.target.closest("tr").dataset.s, e.target.closest("td").dataset.k, e.target.querySelector("input")); });
  // gerçek kullanıcı girdisi (fare/klavye) boşta sayacını sıfırlar; en çok 30 sn'de bir bildirilir. Arka plan yoklamaları (GET) sayılmaz.
  let lastBeat = 0;
  const beat = () => {
    if (!(st.available && st.unlocked) || curtainOn) return;
    const n = Date.now(); if (n - lastBeat < 30000) return; lastBeat = n;
    post("/api/vault/touch").catch(() => {});
  };
  for (const ev of ["pointerdown", "keydown"]) window.addEventListener(ev, beat, { capture: true, passive: true });
  window.addEventListener("keylab:vaultlocked", () => { if (!curtainOn) { refresh(); showCurtain(t("vault_relocked", "Kasa kilitlendi (boşta kalma ya da elle). Devam etmek için ana parolayı yazın.")); } });

  return refresh().then(s => {
    if (s.available && s.exists && !s.unlocked) { startedLocked = true; showCurtain(""); }
    return s;
  });
}
