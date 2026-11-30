package runner

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// ServerTarget: sunucunun bağlantı bilgisi, yürütücünün eylemlerde kullandığı kurallarla (ortak oturum aynı hedefi görmeli).
func ServerTarget(serversDir, server string) (user, host, port, key string, err error) {
	if !reServerName.MatchString(server) {
		return "", "", "", "", errors.New("geçersiz sunucu adı")
	}
	dir := filepath.Join(serversDir, server)
	prefix := strings.ToUpper(server)
	host, _ = serverGet(dir, prefix, "IP")
	user, _ = serverGet(dir, prefix, "USER")
	port, _ = serverGet(dir, prefix, "PORT")
	if port == "" {
		port = "22"
	}
	key, _ = serverGet(dir, prefix, "KEY")
	if key == "" {
		key = filepath.Join(dir, "id_ed25519_"+server)
	} else if key[0] == '~' {
		key = os.Getenv("HOME") + key[1:]
	}
	if !validTarget(host, user, port) {
		return "", "", "", "", errors.New("Sunucu bilgisi eksik/geçersiz (IP, kullanıcı, port).")
	}
	return user, host, port, key, nil
}
