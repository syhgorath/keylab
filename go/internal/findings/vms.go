package findings

import (
	"errors"
	"net"
	"regexp"
	"strconv"
	"strings"
)

// Proxmox'taki sanal makineler (linux-hardening `vm_status|create|finish` eylemleri; şema: o paketin docs/sanal-makine-sema.md).
// Dosya sunucudan gelir ve GÜVENİLMEZ: bozuk satır atlanır; eyleme yalnız desene uyan depo, ISO, köprü ve numara geri gönderilir.

const (
	VMsFile   = "sanal-makineler.tsv"
	vmsHeader = "tur\tad\tdeger\tek\tdurum\tasama\tmetin"
	maxVMs    = 500
	maxVMOpts = 200 // depo, ISO, köprü
)

var (
	vmStoreRe  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{0,99}$`)
	vmISORe    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{0,99}:iso/[A-Za-z0-9_.+-]{1,200}\.iso$`)
	vmBridgeRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{0,14}$`)
	vmIDRe     = regexp.MustCompile(`^[1-9][0-9]{2,8}$`)
	vmUserRe   = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
)

// ErrVMsHeader: başlık satırı beklenen şema değil.
var ErrVMsHeader = errors.New("sanal makine listesi başlığı tanınmadı")

type VMStore struct {
	Name  string `json:"name"`
	Free  int64  `json:"free"` // GB
	Total int64  `json:"total"`
}

type VMCheck struct {
	ID     string `json:"id"`     // bolumler | ssh_parola | servisler
	Result string `json:"result"` // tamam | sorun | okunamadi
	Text   string `json:"text"`
}

type VM struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Running bool      `json:"running"`
	Stage   string    `json:"stage"` // yabanci | kuruluyor | tamamla | hazir
	User    string    `json:"user"`
	IP      string    `json:"ip"`
	Key     string    `json:"key"`     // VM'e konan SSH anahtarının parmak izi
	HostKey string    `json:"hostKey"` // sunucu anahtarının parmak izi
	Checks  []VMCheck `json:"checks"`
}

type VMs struct {
	Read    int64     `json:"read"`
	Cut     bool      `json:"cut"`
	KVM     bool      `json:"kvm"`
	Cluster bool      `json:"cluster"`
	Cores   int64     `json:"cores"`
	Memory  int64     `json:"memory"` // GB
	Next    string    `json:"next"`   // boş ilk VM numarası
	Stores  []VMStore `json:"stores"`
	ISOs    []string  `json:"isos"`
	Bridges []string  `json:"bridges"`
	VMs     []VM      `json:"vms"`
}

// LoadVMs: <state>/<pkg>/<server> altındaki en yeni okuma. Dosya yoksa (nil, nil).
func LoadVMs(state, pkg, server string) (*VMs, error) {
	if !validArgs(pkg, server, VMsFile) {
		return nil, ErrBadArgs
	}
	path, mtime, found := newestFile(state, pkg, server, VMsFile)
	if !found {
		return nil, nil
	}
	raw, ok := readCapped(path)
	if !ok {
		return nil, nil
	}
	out := &VMs{Read: int64(mtime), Stores: []VMStore{}, ISOs: []string{}, Bridges: []string{}, VMs: []VM{}}
	if len(raw) > maxBytes {
		raw, out.Cut = raw[:maxBytes], true
	}
	lines := strings.Split(pyDecode(raw), "\n")
	if strings.TrimRight(lines[0], "\r") != vmsHeader {
		return nil, ErrVMsHeader
	}
	at := map[string]int{}
	for _, l := range lines[1:] {
		if f := strings.Split(strings.TrimRight(l, "\r"), "\t"); len(f) == 7 {
			out.add(f, at)
		}
	}
	return out, nil
}

func vmNumber(s string) int64 {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func (w *VMs) add(f []string, at map[string]int) {
	i, known := at[f[1]]
	switch f[0] {
	case "meta":
		switch f[1] {
		case "kvm":
			w.KVM = f[2] == "1"
		case "kume":
			w.Cluster = f[2] == "1"
		case "cekirdek":
			w.Cores = vmNumber(f[2])
		case "bellek":
			w.Memory = vmNumber(f[2])
		case "sonraki":
			if vmIDRe.MatchString(f[2]) {
				w.Next = f[2]
			}
		}
	case "depo":
		if vmStoreRe.MatchString(f[1]) && len(w.Stores) < maxVMOpts {
			w.Stores = append(w.Stores, VMStore{f[1], vmNumber(f[2]), vmNumber(f[3])})
		}
	case "iso":
		if vmISORe.MatchString(f[1]) && len(w.ISOs) < maxVMOpts {
			w.ISOs = append(w.ISOs, f[1])
		}
	case "ag":
		if vmBridgeRe.MatchString(f[1]) && len(w.Bridges) < maxVMOpts {
			w.Bridges = append(w.Bridges, f[1])
		}
	case "vm":
		if _, twice := at[f[2]]; twice || !vmIDRe.MatchString(f[2]) || !oneOf(f[5], "yabanci kuruluyor tamamla hazir") {
			return
		}
		if len(w.VMs) == maxVMs {
			w.Cut = true
			return
		}
		v := VM{ID: f[2], Name: clip(f[1], 100), Running: f[4] == "running", Stage: f[5], Checks: []VMCheck{}}
		if vmUserRe.MatchString(f[3]) {
			v.User = f[3]
		}
		if ip := net.ParseIP(f[6]); ip != nil && ip.To4() != nil {
			v.IP = ip.String()
		}
		at[f[2]] = len(w.VMs)
		w.VMs = append(w.VMs, v)
	case "anahtar":
		if known && accKeyRe.MatchString(f[2]) {
			w.VMs[i].Key = f[2]
		}
	case "parmakizi":
		if known && accKeyRe.MatchString(f[2]) {
			w.VMs[i].HostKey = f[2]
		}
	case "kontrol":
		if known && len(w.VMs[i].Checks) < 10 && oneOf(f[2], "bolumler ssh_parola servisler") && oneOf(f[3], "tamam sorun okunamadi") {
			w.VMs[i].Checks = append(w.VMs[i].Checks, VMCheck{f[2], f[3], clip(f[6], 200)})
		}
	}
}
