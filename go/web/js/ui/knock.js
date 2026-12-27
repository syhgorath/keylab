/* KeyLab — port knocking formu (sunucu sayfası > Özet > Port knocking…). app.js'ten çıkarıldı (refaktör 2c), kod birebir.
   Dizi Keychain'dedir (bu bilgisayara özgü; USB başka bir Mac'e takılırsa orada yeniden girilmelidir). Arayüz diziyi ASLA geri okumaz.
   (app.js'teki hiçbir yerde çağrılmayan knockText yardımcısı ölü koddu; taşınmadı.) */
import { $, t, esc, json, toast } from "../lib/util.js";
import { appState } from "../state.js";

export const knockSeqOK = v => /^[0-9]+(,[0-9]+){0,9}$/.test(v) && v.split(",").every(p => +p >= 1 && +p <= 65535);

// hooks: { openDlg, closeDlg } genel iletişim kutusu; { reloadServer } kayıttan sonra sunucu sayfasını yeniler
export function initKnock({ openDlg, closeDlg, reloadServer }) {
  async function openKnock(name) {
    let k;
    try { k = await json("/api/knock?name=" + encodeURIComponent(name)); }
    catch (e) { toast("Okunamadı: " + e.message); return; }
    // misafir (USB) modda dizi Keychain'de değil ŞİFRELİ KASADA tutulur (USB'de, ana parolayla şifreli); kasa açıkken kaydedilir ve kullanılır
    const where = appState.guest || (appState.vaultKnock || []).includes(name) ? t("kn_where_vault", "şifreli kasada") : t("kn_where_kc", "bu bilgisayarın Keychain'inde");
    const state = !k.enabled ? "" : k.hasSeq
      ? `<div class="notice ok sj-da12f2"><span class="ico" aria-hidden="true">✔</span><div>Knock <b>açık</b>: ${esc(k.proto)}, ${esc(k.delay)} ms. Dizi ${esc(where)} kayıtlı; güvenlik için tamamı gösterilmez${k.hint ? `, yalnızca her portun ilk ve son rakamı: <span class="mono sj-eed0f8">${esc(k.hint)}</span>` : ""}. Yeni bir dizi girerseniz eskisinin yerine geçer.</div></div>`
      : appState.guest
        ? `<div class="notice warn sj-da12f2"><span class="ico" aria-hidden="true">⚠</span><div>${esc(t("kn_guest_missing", "Bu sunucuda knock açık görünüyor ama dizi şifreli kasada yok. Diziyi burada girin (şifreli kasa açık olmalı; yoksa Ayarlar > Şifreli kasa'dan oluşturun)."))}</div></div>`
        : `<div class="notice warn sj-da12f2"><span class="ico" aria-hidden="true">⚠</span><div>Bu sunucuda knock <b>açık</b> görünüyor ama dizi <b>bu bilgisayarın</b> Keychain'inde yok. Dizi USB'ye değil, yazıldığı Mac'e kaydedilir; USB'yi başka bir Mac'e taktıysanız diziyi burada yeniden girin.</div></div>`;
    // dizi değişti ama sunucu henüz yenisini onaylamadı: bağlanırken önce yeni, port açılmazsa eski dizi denenir
    const kept = k.prevKept ? `<div class="notice warn sj-da12f2" id="kn-prev"><span class="ico" aria-hidden="true">⚠</span><div>${esc(t("kn_prev", "Dizi değişti. Yenisi sunucuda onaylanana dek eskisi de saklanır; bağlanırken önce yeni, port açılmazsa eski dizi denenir. Onaydan sonra eski dizi kendiliğinden silinir."))} <button class="btn sm" id="kn-forget" type="button">${esc(t("kn_forget", "Eski diziyi şimdi sil"))}</button></div></div>` : "";
    openDlg({
      title: "Port knocking", sub: name,
      body: `${state}${kept}<p class="small muted sj-249d01">SSH portu kapalıyken, sunucu yöneticisinin belirlediği port sırasına "vurarak" açtırma yöntemi. ${esc(t("kn_where_setup", "Burası yalnız KeyLab'ın göndereceği diziyi saklar; sunucuda knock'u kurmaz ve kapatmaz. Sunucudaki kurulum paket ayarlarından (Erişim koruması) ya da yönetici tarafından yapılır."))}</p>
        <div class="field"><label for="kn-seq">Dizi (port sırası)</label><input id="kn-seq" type="password" autocomplete="off" spellcheck="false" data-lpignore="true" data-1p-ignore="true" placeholder="${k.hasSeq ? "•••••• kayıtlı dizi korunur" : "ör. 7000,8000,9000"}" inputmode="numeric"><div class="hint" id="kn-hint">${k.hasSeq ? "Değiştirmek için yeni diziyi tam olarak yazın. Boş bırakırsanız kayıtlı dizi korunur ve yalnızca protokol ile bekleme güncellenir." : "Sunucu yöneticisinin verdiği PORT SIRASI: virgülle, boşluksuz, en çok 10 port. Adım numarasını değil, portları yazın."}</div>
</div>
        <div class="small sj-fe7b49"><label class="sj-8286c2"><input type="checkbox" id="kn-show"> Yazdıklarımı göster</label></div>
        <div class="row-flex sj-9d2d06">
          <div class="field sj-116966"><label for="kn-proto">Protokol</label><select class="sj-f4596f" id="kn-proto"><option value="tcp">tcp</option><option value="udp">udp</option></select></div>
          <div class="field sj-116966"><label for="kn-delay">Vuruşlar arası bekleme (ms)</label><input class="sj-607468" id="kn-delay" type="number" min="0" max="5000" step="50"></div></div>
        ${k.enabled ? `<div class="row-flex sj-bf0907">${k.hasSeq ? '<button class="btn sm" id="kn-send" type="button">Knock\'u şimdi gönder</button>' : ""}<button class="btn sm dangerbtn" id="kn-off" type="button">${esc(t("kn_drop", "KeyLab'daki diziyi sil"))}</button></div>` : ""}`,
      ok: "Kaydet",
      onOk: async () => {
        const seq = $("#kn-seq").value.trim(), delay = $("#kn-delay").value.trim();
        if (seq ? !knockSeqOK(seq) : !k.hasSeq) { $("#dlg-err").textContent = seq ? "Dizi 1-10 port olmalı: virgülle ayrılmış, her biri 1-65535, boşluksuz (örnek: 7000,8000,9000)." : "Dizi gerekli: bu bilgisayarda kayıtlı dizi yok (örnek: 7000,8000,9000)."; return; }
        if (!/^[0-9]+$/.test(delay) || +delay > 5000) { $("#dlg-err").textContent = "Bekleme 0 ile 5000 arasında bir sayı olmalı."; return; }
        $("#dlg-ok").disabled = true;
        try { await json("/api/knock", { name, action: "save", proto: $("#kn-proto").value, delay, seq }); }
        catch (e) { $("#dlg-ok").disabled = false; $("#dlg-err").textContent = "✖ " + e.message; return; }
        $("#kn-seq").value = "";
        closeDlg(); toast("Knock kaydedildi"); await reloadServer();
      },
    });
    $("#kn-proto").value = k.proto || "tcp"; $("#kn-delay").value = k.delay || "300";
    const seq = $("#kn-seq"), hint = $("#kn-hint");
    seq.addEventListener("input", () => { const v = seq.value.trim(); hint.classList.toggle("err", !!v && !knockSeqOK(v)); $("#dlg-err").textContent = ""; });
    seq.addEventListener("keydown", e => { if (e.key === "Enter") $("#dlg-ok").click(); });
    $("#kn-show").addEventListener("change", e => { seq.type = e.target.checked ? "text" : "password"; });
    $("#kn-send")?.addEventListener("click", async () => {
      try { await json("/api/knock", { name, action: "send" }); toast("Knock gönderildi"); } catch (e) { $("#dlg-err").textContent = "✖ " + e.message; }
    });
    let forget = false;
    $("#kn-forget")?.addEventListener("click", async e => {
      if (!forget) { forget = true; e.target.textContent = t("kn_forget_sure", "Sunucu yeni diziyle açılıyor mu? Silmek için tekrar tıklayın"); return; }
      try { await json("/api/knock", { name, action: "forget-prev" }); } catch (er) { $("#dlg-err").textContent = "✖ " + er.message; return; }
      $("#kn-prev").remove(); toast(t("kn_forgot", "Eski dizi silindi"));
    });
    let sure = false, force = false; // force: sunucu hâlâ knock istiyor (409); ancak uyarıdan sonraki tıklamayla
    $("#kn-off")?.addEventListener("click", async e => {
      if (!sure) { sure = true; e.target.textContent = "Emin misiniz? Tekrar tıklayın"; return; }
      try { await json("/api/knock", { name, action: "disable", ...(force ? { force } : {}) }); }
      catch (er) {
        $("#dlg-err").textContent = "✖ " + er.message;
        if (er.status === 409) { force = true; e.target.textContent = t("kn_drop_force", "Sunucuda kapalı, yine de sil"); }
        return;
      }
      closeDlg(); toast(t("kn_dropped", "Dizi silindi; KeyLab artık vuruş göndermez")); await reloadServer();
    });
    setTimeout(() => seq.focus(), 50);
  }
  return { open: openKnock };
}
