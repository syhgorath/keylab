/* KeyLab — üretilen dosyayı İndirilenler klasörüne kaydeder (yedek, karşılaştırma, rapor). KeyLab'ın kendi penceresi tarayıcı indirmesini
   desteklemediği için dosyayı uygulama yazar (POST /api/save-file, bkz. savefile.go); ileti yalnız dosya gerçekten yazılınca çıkar. */
(function () {
  "use strict";
  const L = (tr, en) => (window.KeyLabI18n && window.KeyLabI18n.getLang() === "en" ? en : tr);
  // hooks: { json, toast }. note: iletinin sonuna eklenecek ayrıntı (isteğe bağlı). Kaydedildiyse true.
  async function save(hooks, name, text, note) {
    try {
      const r = await hooks.json("/api/save-file", { name, text });
      hooks.toast(L("İndirilenler klasörüne kaydedildi: ", "Saved to the Downloads folder: ") + r.name + (note ? ` · ${note}` : ""), 7000);
      return true;
    } catch (e) { hooks.toast(L("Kaydedilemedi: ", "Could not save: ") + e.message, 7000); return false; }
  }
  window.KeyLabSaveFile = { save };
})();
