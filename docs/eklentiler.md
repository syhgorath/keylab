# Eklentiler

KeyLab'a bugün tek bir eklenti takılabilir: **MikroTik Manager** (router'ı görsel yönetme). Eklenti, paketlerden farklıdır: sunucuda değil bu bilgisayarda çalışan ayrı bir programdır.

## Kurma

1. Programın bilgisayarınıza uyan dosyasını veri klasöründeki `plugins/mikrotik/` içine koyun (klasör yoksa açın). Veri klasörü `servers/` ve `components/` klasörlerinin durduğu yerdir: USB'de KeyLab'ın yanı, kurulu kullanımda `~/.keylab`.

   | Bilgisayar | Dosya adı |
   |---|---|
   | Mac (Apple Silicon) | `mikrotikmanager-darwin-arm64` |
   | Mac (Intel) | `mikrotikmanager-darwin-amd64` |
   | Windows | `mikrotikmanager-windows-amd64.exe` |
   | Linux | `mikrotikmanager-linux-amd64` |

   USB'yi farklı bilgisayarlarda kullanıyorsanız dosyalar yan yana durabilir.
2. Mac ve Linux'ta dosyayı çalıştırılabilir yapın: `chmod +x <dosya>`.
3. KeyLab'ı yeniden açın; menüde **Ağ → MikroTik** görünür. Kaldırmak için dosyayı silin.

Cihaz listesi ve parolaları aynı klasörde `cihazlar.kasa` dosyasında şifreli durur ve **kendi ana parolasıyla** açılır; KeyLab'ın şifreli kasasından ayrıdır. KeyLab'ın envanter yedeğine girmez.

## Güvenlik

- **İmza denetimi yoktur.** KeyLab bu dosyayı indirmez, güncellemez ve imzasını doğrulamaz; klasördeki programı sizin yetkinizle çalıştırır. Yalnız güvendiğiniz dosyayı koyun.
- Program ilk kez menüden açılınca başlar, yalnız `127.0.0.1`'i dinler ve her istekte yalnız KeyLab'ın bildiği bir anahtarı ister.
- KeyLab'ın `Host`, oturum ve CSRF denetimleri eklentinin sayfasında da geçerlidir; şifreli kasa kilitliyken eklenti de açılmaz. Oturum çerezi eklentiye verilmez.
- KeyLab kapanınca eklenti de kapanır.

## Sözleşme (sürüm 1)

KeyLab dosyayı `-plugin -data <klasör>` ile başlatır. Program standart çıkışa tek satır JSON yazar: `{"plugin":1,"addr":"127.0.0.1:<port>","key":"<en az 16 karakter>"}`. Sonra `X-Plugin-Key` başlığı bu anahtarı taşıyan isteklere yanıt verir; standart girişi kapanınca durur. Arayüzü `/mikrotik/` altında, KeyLab sayfasının içinde bir çerçevede gösterilir; adresleri göreli olmalı, yazan istekleri `X-Requested-With: mtm` göndermelidir.
