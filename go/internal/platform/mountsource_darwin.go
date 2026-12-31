//go:build darwin

package platform

import "syscall"

// MountSource: yolun bağlı olduğu dosya sisteminin kaynağı (statfs f_mntfromname). App Translocation, uygulamayı gerçek konumundan
// bağladığı (nullfs) için geçici yoldan gerçek konum böyle okunur, ör. "/Volumes/USB/KeyLab.app". Okunamazsa "".
func MountSource(path string) string {
	var st syscall.Statfs_t
	if syscall.Statfs(path, &st) != nil {
		return ""
	}
	b := make([]byte, 0, len(st.Mntfromname))
	for _, c := range st.Mntfromname {
		if c == 0 {
			break
		}
		b = append(b, byte(c))
	}
	return string(b)
}
