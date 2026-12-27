/* KeyLab — "SSH komutunu kopyala" (sunucu kartı, sağ tık menüsü, sunucu sayfası). Misafir modda vuruş dizisi şifreli kasadadır ve kasayı yalnız
   bu uygulama açabilir: vuruş komuta eklenmez, kopyalamadan hemen sonra buradan gönderilir (yanıtta knock: true). */
import { t, json, toast } from "../lib/util.js";

export async function copySsh(name) {
  const r = await json("/api/action", { name, action: "cmd" });
  let copied = true;
  try { await navigator.clipboard.writeText(r.cmd); } catch { copied = false; }
  if (!r.knock) { if (copied) toast("Komut kopyalandı"); else prompt("Kopyalayın:", r.cmd); return; }
  toast(t("cp_knocking", "Knock gönderiliyor…"), 30000);
  try { await json("/api/knock", { name, action: "send" }); }
  catch (e) { toast("✖ " + t("cp_knock_err", "Knock gönderilemedi, komutu yapıştırmayın") + ": " + e.message, 10000); return; }
  if (copied) toast(t("cp_knocked", "🚪 Knock vuruldu. Komut kopyalandı: şimdi terminale yapıştırın (kapı kısa süre açık kalır, varsayılan 30 sn)."), 12000);
  else prompt(t("cp_knocked_prompt", "🚪 Knock vuruldu. Kopyalayıp hemen terminale yapıştırın:"), r.cmd);
}
