package platform

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// Ping: makine ping'e yanıt veriyor mu. Yalnız knock'lı sunucunun SSH portu sessizken sorulur ("ayakta, knock bekliyor" ile "yanıt yok"
// ayrılsın). Sistemin ping komutu kullanılır (ham soket yetkisi gerekmez). "Hayır" bir şey kanıtlamaz: ping engellenmiş ya da komut yok olabilir.
func Ping(host string) bool {
	args := pingArgs(runtime.GOOS, host)
	if args == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	return exec.CommandContext(ctx, "ping", args...).Run() == nil
}

// pingArgs: tek paket, en çok 1 saniye bekleme (bekleme seçeneğinin adı ve birimi sisteme göre değişir).
func pingArgs(goos, host string) []string {
	if host == "" || strings.HasPrefix(host, "-") { // seçenek sanılmasın
		return nil
	}
	switch goos {
	case "windows":
		return []string{"-n", "1", "-w", "1000", host}
	case "darwin":
		return []string{"-n", "-c", "1", "-t", "1", host}
	}
	return []string{"-n", "-c", "1", "-W", "1", host}
}
