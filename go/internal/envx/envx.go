// Package envx: kullanıcıya açık ortam değişkenleri. Yeni ad KEYLAB_<AD>, eski ad SSHPOCKET_<AD> geriye uyumlu yedek olarak okunur
// (yeni ad doluysa o kazanır). Paket sözleşmesi değişkenleri (SSHPOCKET_SERVER/ACTION/PROFILE/VAR_*, PROGRESS/RESULT/STATUS) buraya GİRMEZ.
package envx

import (
	"os"
	"strings"
)

// Get: KEYLAB_<ad>, boşsa SSHPOCKET_<ad>.
func Get(ad string) string {
	if v := os.Getenv("KEYLAB_" + ad); v != "" {
		return v
	}
	return os.Getenv("SSHPOCKET_" + ad)
}

// PickDir: durum/günlük klasörü adı için seçim: yeni klasör varsa o, yoksa eskisi varsa eskisi (veri taşınmaz), ikisi de yoksa yeni.
func PickDir(yeni, eski string) string {
	if st, err := os.Stat(yeni); err == nil && st.IsDir() {
		return yeni
	}
	if st, err := os.Stat(eski); err == nil && st.IsDir() {
		return eski
	}
	return yeni
}

// KnownHostsOption: ssh'a verilecek known_hosts seçeneği. KEYLAB_KNOWN_HOSTS (ya da eski SSHPOCKET_KNOWN_HOSTS) doluysa
// ["-o", "UserKnownHostsFile=<yol>"] (boşluklu yol tırnaklanır, bkz. KnownHostsArg), boşsa nil (ssh kendi varsayılanı ~/.ssh/known_hosts). Taşınabilir (USB) modda KeyLab bu değişkeni durum
// klasöründeki known_hosts'a ayarlar: kabul edilen host key'ler bilgisayara değil USB'ye yazılır.
func KnownHostsOption() []string {
	if p := Get("KNOWN_HOSTS"); p != "" {
		return []string{"-o", KnownHostsArg(p)}
	}
	return nil
}

const knownHostsKey = "UserKnownHostsFile="

var (
	khEscape   = strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	khUnescape = strings.NewReplacer(`\\`, `\`, `\"`, `"`)
)

// KnownHostsArg: ssh'ın -o değeri olarak "UserKnownHostsFile=<yol>". ssh bu değeri boşluktan bölüp birden çok dosya sayar; boşluklu yol
// (ör. /Volumes/USB DISK/...) bu yüzden değerin İÇİNDE çift tırnaklanır. Boşluksuz yol olduğu gibi kalır.
func KnownHostsArg(path string) string {
	if !strings.ContainsAny(path, " \t") {
		return knownHostsKey + path
	}
	return knownHostsKey + `"` + khEscape.Replace(path) + `"`
}

// KnownHostsPath: KnownHostsArg'ın tersi (tırnaksız dosya yolu); başka bir seçenekse ok=false.
func KnownHostsPath(arg string) (path string, ok bool) {
	v, ok := strings.CutPrefix(arg, knownHostsKey)
	if ok && len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
		return khUnescape.Replace(v[1 : len(v)-1]), true
	}
	return v, ok
}
