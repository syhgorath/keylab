package main

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"keylab/internal/findings"
	"keylab/internal/platform"
	"keylab/internal/servers"
)

// Proxmox sunucusunun "Sanal makineler" sekmesi. Bütün işi proxmox paketinin eylemleri yapar; burada yalnız son okuma, VM'e konabilecek
// SSH anahtarları ve kurulan VM'in sunucu listesine eklenmesi vardır.
const proxmoxPkg = "proxmox"

// isProxmox: proxmox paketi yalnız bu sunucularda görünür.
func (s Server) isProxmox() bool { return s.OS == "proxmox" || s.Platform == "proxmox-host" }

// yalnız tür ve gövde: açıklama (ad, bilgisayar adı) VM'e gitmez
var rePublicKey = regexp.MustCompile(`^((?:ssh-ed25519|ssh-rsa|ecdsa-sha2-nistp(?:256|384|521)|sk-ssh-ed25519@openssh\.com|sk-ecdsa-sha2-nistp256@openssh\.com) [A-Za-z0-9+/]{40,}={0,3})(?:\s|$)`)

// vmKey: yeni VM'e konabilecek anahtar.
type vmKey struct {
	keyInfo
	Public string `json:"public"`
}

// publicFP: "tür gövde" satırının parmak izi; gövde bozuksa boş.
func publicFP(line string) string {
	_, body, _ := strings.Cut(line, " ")
	b, err := base64.StdEncoding.DecodeString(body)
	if err != nil {
		return ""
	}
	h := sha256.Sum256(b)
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(h[:])
}

// vmKeys: bu sunucunun kendi anahtarı önce, sonra seçilebilecek diğerleri. Yanında okunur bir .pub dosyası olmayan anahtar
// listelenmez (özel anahtarın içeriği okunmaz); aynı anahtar iki dosyadaysa bir kez görünür.
func (a *App) vmKeys(s Server) []vmKey {
	st, out, seen := a.keyStateOf(s), []vmKey{}, map[string]bool{}
	for _, k := range append([]keyInfo{st.Current}, st.Keys...) {
		p, err := chosenKey(a.serversDir, k.Path)
		if err != nil || k.Weak || k.FP == "" || seen[k.FP] {
			continue
		}
		b, err := os.ReadFile(p + ".pub")
		if err != nil || len(b) > 8<<10 {
			continue
		}
		m := rePublicKey.FindStringSubmatch(string(b))
		if m == nil || strings.Contains(strings.TrimSpace(string(b)), "\n") || publicFP(m[1]) != k.FP {
			continue
		}
		seen[k.FP] = true
		out = append(out, vmKey{k, m[1]})
	}
	return out
}

// GET /api/proxmox?server= → {server, pve|null, keys, error?, action}
func (a *App) proxmoxHandler(w http.ResponseWriter, r *http.Request) {
	name, action, ok := a.readTarget(w, r, proxmoxPkg, "status")
	if !ok {
		return
	}
	out := map[string]any{"server": name, "pve": nil, "keys": []vmKey{}, "action": action}
	if s, found := a.findServerQuiet(name); found && action == "ready" {
		out["keys"] = a.vmKeys(s)
	}
	if l, err := findings.LoadProxmox(a.stateDir, proxmoxPkg, name); err != nil {
		out["error"] = err.Error()
	} else if l != nil {
		out["pve"] = l
	}
	writeJSON(w, out)
}

// VM adı (paketteki kuralla aynı); anahtar dosyasının adına girer.
var reVMName = regexp.MustCompile(`^[a-z]([a-z0-9-]{0,38}[a-z0-9])?$`)

// openVMKey: kurulacak VM için yeni ed25519 (görev terminalinde; passphrase'i ssh-keygen sorar). Dosya Proxmox sunucusunun klasöründe
// id_ed25519_vm_<ad> olarak durur ve VM listeye eklenince onun klasörüne kopyalanır. Var olan dosyanın üzerine yazılmaz.
func (a *App) openVMKey(server, vm string, rows, cols uint16) (*TermSession, int, error) {
	if !platform.DefaultPTY().TerminalSupported() {
		return nil, http.StatusNotImplemented, errors.New("Windows'ta gömülü terminal henüz yok (WSL 2 kullanabilirsiniz)")
	}
	if !reVMName.MatchString(vm) {
		return nil, http.StatusBadRequest, errors.New("geçersiz VM adı")
	}
	s, ok := a.findServerQuiet(server)
	if !ok || !s.Valid {
		return nil, http.StatusNotFound, errors.New("sunucu yok ya da yapılandırması geçersiz")
	}
	dir, file := filepath.Join(a.serversDir, s.Name), "id_ed25519_vm_"+vm
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, http.StatusInternalServerError, errors.New("sunucu klasörü okunamadı")
	}
	for _, e := range ents {
		if e.Name() == file || e.Name() == file+".pub" {
			return nil, http.StatusConflict, errors.New("bu VM adı için anahtar zaten var (üzerine yazılmaz); listeden seçin ya da başka ad verin")
		}
	}
	return a.startTask(s.Name, "", "vm_key", vm+" · yeni SSH anahtarı", "server:vm_key", "ssh-keygen",
		[]string{"-t", "ed25519", "-a", "100", "-C", vm, "-f", dir + string(os.PathSeparator) + file}, a.engineRoot(), rows, cols)
}

// createServerWithKey: createServer + var olan anahtar. Başka bir sunucunun klasöründeki anahtar yeni sunucunun klasörüne kopyalanır: o sunucu
// silinir ya da yeniden adlandırılırsa buna giriş kaybolmasın. Dışarıdaki anahtarın yalnız yolu yazılır.
func (a *App) createServerWithKey(name, host, user, port, osID, key string) (int, error) {
	if key == "" {
		return a.createServer(name, host, user, port, osID)
	}
	src, err := chosenKey(a.serversDir, key)
	if err != nil {
		return http.StatusBadRequest, err
	}
	if code, err := a.createServer(name, host, user, port, osID); err != nil {
		return code, err
	}
	// yol, istekteki addan değil sunucu listesinden (klasörün kendisinden) kurulur
	s, ok := a.findServerQuiet(name)
	if !ok {
		return http.StatusInternalServerError, fmt.Errorf("sunucu eklendi ama listede bulunamadı; SSH girişi ayarından anahtarını seçin")
	}
	dir := filepath.Join(a.serversDir, s.Name)
	if strings.HasPrefix(src, filepath.Clean(a.serversDir)+string(os.PathSeparator)) {
		err = copyKey(src, filepath.Join(dir, "id_ed25519_"+s.Name))
	} else {
		err = servers.Set(dir, "KEY", tildePath(src))
	}
	if err != nil {
		return http.StatusInternalServerError, fmt.Errorf("sunucu eklendi ama anahtarı yazılamadı; SSH girişi ayarından seçin: %w", err)
	}
	return 0, nil
}

func copyKey(src, dst string) error {
	for _, ext := range []string{"", ".pub"} {
		b, err := os.ReadFile(src + ext)
		if errors.Is(err, os.ErrNotExist) && ext != "" {
			return nil
		}
		if err != nil {
			return err
		}
		f, err := os.OpenFile(dst+ext, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		_, err = f.Write(b)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
	}
	return nil
}
