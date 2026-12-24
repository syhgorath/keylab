# Üretimde çağrılmayan ("ölü") kod envanteri

Bu belge, `deadcode ./...` (golang.org/x/tools) çıktısına göre **üretim girişlerinden (main) ulaşılamayan** ama bilerek **silinmemiş** kodu listeler.
Kod yerinde durur; bu belge neden durduğunu, hangi testlerin onu koruduğunu ve silmek/canlandırmak gerekirse neye dokunulacağını söyler.

- **Tarih:** 2026-12-21, `main` üzerinde `deadcode ./...` (test hariç). Test dahil (`deadcode -test ./...`) bu işlevlerin hepsi ulaşılabilir görünür; yani bugün yalnız testler çağırır.
- **Karar (bakımcı):** silinmesin; ileride gerekebilir. Kaldırılırsa ilgili eşlik testi de birlikte gider.
- **Yenilemek için:** `go install golang.org/x/tools/cmd/deadcode@latest && cd go && deadcode ./...` (araç depoya eklenmez).

## Neden var?

Bu işlevlerin çoğu, eski kabuk/Python motorunun Go karşılığıdır ("Kabuktan Go'ya geçiş", `docs/arsiv/TASIMA-PLANI.md`). Eski motorla yan yana koşan **eşlik (parite) testleri** onları doğrular; arayüz ve komut satırı ise bugün başka (kapsamlı/yeni) yolları kullanır. Yani kod "yarım kalmış bir taşıma" ya da "hazır ama bağlanmamış" durumundadır.

## Envanter

| Paket / dosya | İşlev | Ne yapar | Onu çağıran testler |
|---|---|---|---|
| `jobs.go` | `App.authorizeRun` | Eylem arayüzden çalıştırılabilir mi, onaylar tamam mı (öğe kapsamsız hâli; üretim `authorizeRunItem` kullanır) | `item_run_test.go`, `main_test.go` |
| `term_task.go` | `App.openTask` | Eylemi görev terminali olarak açar (zincirsiz sarmalayıcı; üretim `openTaskX` kullanır) | `terminal_action_test.go`, `term_task_test.go`, `chain_task_test.go`, `flow_task_test.go` |
| `internal/findings/findings.go` | `Result.Format` | Bulguları Python çıktısı biçiminde (`#\x1f…`) yazar | `internal/findings/findings_test.go` |
| `internal/findings/scores.go` | `Scores`, `FormatScores` (+ `number`, `parseEpoch`, `decodeLenient`) | `component_scores.py`'nin Go karşılığı: paket/sunucu puan geçmişi | `scores_test.go`, `real_test.go` |
| `internal/manifest/net.go` | `NetAdd`, `NetValid`, `NetPrefix`, `NetSuggest` (+ `isV4`, `subnetOf`, `addrInt`) | `comp_net_*` kabuk işlevlerinin karşılığı: ağ listesi ekleme, adres/önek doğrulama, CIDR önerisi | `vars_diff_test.go`, `shell_diff_test.go` |
| `internal/manifest/varsfile.go` | `VarsSave`, `NetSuggestFor` | Değişken dosyasına doğrulayarak yazma; `comp_net_suggest` karşılığı | `shell_diff_test.go` |
| `internal/runner/exec.go` | `ProgressParse`, `ProgressRow.TSV`, `LastResult` | `SSHPOCKET_PROGRESS` satırlarından alan başına durum; son sonuç kaydı | `exec_test.go` |
| `internal/runner/gates.go` | `Gates.Record`, `Gates.Requires`, `Gates.RequiresAge`, `Gates.RequiresAgeScoped` | Önkoşul kaydı/denetimi/yaşı; kapsamsız eski imzalar (üretim `…Scoped` ailesini kullanır) | `gates_test.go`, `scope_test.go` |
| `internal/servers/knock.go` | `PortOpen`, `Status` | `ssh_port_open`, `ssh_module_status`: TCP açık mı, sunucu durumu (green/red/lock/unset) | `servers_test.go` |
| `internal/servers/servers.go` | `Summary` | `server_summary`: `kullanıcı@ip[:port]` | `servers_test.go` |
| `internal/servers/servers.go` | `joinDir`, `fileExists` | Küçük yol/dosya yardımcıları; yalnız `Status` (yukarıda) çağırır, o da ulaşılamaz olduğu için bunlar da ulaşılamaz görünür | `Status` üzerinden `servers_test.go` |

`internal/shellgold` ve `internal/testutil` paketleri yalnız testlerden içe aktarılır; "ölü" değil, test altyapısıdır.

## Dikkat

- `joinDir` ve `fileExists` bağımsız ölü kod DEĞİL: `Status` (`knock.go`) onları çağırır. Yalnız `Status` silinirse (ve `servers_test.go`'daki testi) bunlar da silinebilir; tek başlarına silinirse derleme bozulur. (Belgenin ilk sürümü "hiçbir yerde kullanılmıyor" diyordu, yanlıştı; 2026-12-23'te düzeltildi.)
- Canlı eşlik testleri CI'da koşmaz (kabuk motoru depoda yok; `esdeger` CI işi kaldırıldı, makine yükünü ikiye katlıyordu). Kayıtlı altın dosyalar `go` işinde oynatılmaya devam eder. Yerelde canlı eşlik için depo kökünde:
  `git archive kabuk-referansi referans | tar -x` ve ardından `go test ./...` (macOS'ta `LC_ALL=C`). Bu koşuda eşlik testleri çalışır ve yukarıdaki işlevleri gerçekten doğrular.
- Bir işlevi **üretime bağlamak** istenirse önce eşlik testinin geçtiğini (motor geri yüklüyken) doğrulayın.
- Bir işlevi **silmek** istenirse aynı değişiklikte onu çağıran eşlik testini de silin; `go vet ./...` ve `go test ./...` yeşil kalmalı.
