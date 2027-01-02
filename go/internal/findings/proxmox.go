package findings

import (
	"encoding/json"
	"errors"
	"net"
	"regexp"
)

// Proxmox'un son okuması: sunucunun genel durumu, VM'ler, container'lar ve yeni VM için gerekenler (proxmox paketinin bütün eylemleri yazar; şema: o paketin docs/sema.md).
// Dosya sunucudan gelir ve GÜVENİLMEZ: desene uymayan depo, ISO, köprü ve konuk atlanır; eyleme yalnız bunlar geri gönderilir.

const (
	ProxmoxFile   = "proxmox.json"
	proxmoxSchema = 1
	maxGuests     = 500
	maxBackups    = 1000
	maxPVEOpts    = 200 // depo, ISO, köprü, konuk başına snapshot
)

var (
	pveStoreRe    = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{0,99}$`)
	pveISORe      = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{0,99}:iso/[A-Za-z0-9_.+-]{1,200}\.iso$`)
	pveTplRe      = regexp.MustCompile(`^[a-z]+-[0-9.]+-standard_[A-Za-z0-9.+~-]{1,60}_amd64\.tar\.(zst|gz|xz)$`)
	pveBridgeRe   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{0,14}$`)
	pveIDRe       = regexp.MustCompile(`^[1-9][0-9]{2,8}$`)
	pveNameRe     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{0,99}$`)
	pveSnapRe     = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{1,39}$`)
	pveBackupRe   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{0,99}:backup/(vzdump-(qemu|lxc)-[1-9][0-9]{2,8}-[0-9_-]{19}\.(vma|tar)(\.(zst|gz|lzo|bz2))?|(vm|ct)/[1-9][0-9]{2,8}/[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9:]{8}Z)$`)
	pveJobRe      = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{1,60}$`)
	pveDiskRe     = regexp.MustCompile(`^(?:rootfs|(scsi|virtio|sata|ide|mp)[0-9]{1,3})$`)
	pveNetRe      = regexp.MustCompile(`^net[0-9]{1,2}$`)
	pveMACRe      = regexp.MustCompile(`^([0-9A-F]{2}:){5}[0-9A-F]{2}$`)
	pveHostDiskRe = regexp.MustCompile(`^/dev/(([hsv]|xv)d[a-z]+|nvme[0-9]+n[0-9]+)$`)
	pveHostIDRe   = regexp.MustCompile(`^[0-9a-f]{16}$`)
	pveGUIDRe     = regexp.MustCompile(`^[0-9]{1,20}$`)
	pveTaskRe     = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)
	debNameRe     = regexp.MustCompile(`^[a-z0-9][a-z0-9+.:-]{0,99}$`)
	pveUserRe     = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
)

// ErrProxmoxFile: dosya beklenen şemada değil.
var ErrProxmoxFile = errors.New("Proxmox okuması tanınmadı; yeniden okuyun")

type PVEStore struct {
	Name  string `json:"name"`
	Free  int64  `json:"free"` // GB
	Total int64  `json:"total"`
}

// PVENetwork: ağ köprüsü ve sunucunun ondaki adresi; sabit IP önerisi buradan çıkar.
type PVENetwork struct {
	Name    string `json:"name"`
	CIDR    string `json:"cidr"`
	Gateway string `json:"gateway"`
}

// PVETemplate: container şablonu; Ready değilse açılırken indirilir.
type PVETemplate struct {
	Name  string `json:"name"`
	Ready bool   `json:"ready"`
}

// PVENode: sunucunun son ölçümü.
type PVENode struct {
	CPU        int64  `json:"cpu"`    // %
	Memory     int64  `json:"memory"` // MB
	MemoryUsed int64  `json:"memoryUsed"`
	Disk       int64  `json:"disk"` // kök disk, GB
	DiskUsed   int64  `json:"diskUsed"`
	Uptime     int64  `json:"uptime"` // sn
	Version    string `json:"version"`
}

// PVEStorage: genel bakıştaki depo; etkin olmayanlar da listelenir.
type PVEStorage struct {
	PVEStore
	Type    string   `json:"type"`
	Active  bool     `json:"active"`
	ISO     bool     `json:"iso"`     // ISO tutabilir
	Off     bool     `json:"off"`     // Proxmox'ta kapatılmış
	Where   string   `json:"where"`   // paylaşım ya da klasör
	Content []string `json:"content"` // tuttuğu içerik türleri
	Used    []string `json:"used"`    // diski, ISO'su ya da snapshot'ı burada olan konuklar
	Disks   []string `json:"disks"`   // depo diskini tek başına kullanıyorsa diskleri; yalnız böylesi diskiyle silinir
}

// PVESeries: son 24 saat, yarım saatlik yüzdeler; ölçüm yoksa -1.
type PVESeries struct {
	CPU    []int64 `json:"cpu"`
	Memory []int64 `json:"memory"`
}

// PVESchedule: zamanlanmış yedek; yalnız "keylab-" ile başlayanlar KeyLab'dan silinir.
type PVESchedule struct {
	ID     string   `json:"id"`
	On     bool     `json:"on"`
	When   string   `json:"when"`
	Store  string   `json:"store"`
	Guests []string `json:"guests"`
	All    bool     `json:"all"`
	Keep   int64    `json:"keep"` // son kaç yedek; 0: belirtilmemiş
	Next   int64    `json:"next"` // Unix sn
}

// PVEUpdate: Proxmox'un bekleyen paketi.
type PVEUpdate struct {
	Name string `json:"name"`
	From string `json:"from"` // kurulu sürüm; yeni pakette boş
	To   string `json:"to"`
}

// PVEUpgrade: KeyLab'dan başlatılan son sunucu güncellemesi.
type PVEUpgrade struct {
	Running bool     `json:"running"`
	OK      bool     `json:"ok"`
	End     int64    `json:"end"`  // Unix sn
	Kept    []string `json:"kept"` // korunan ayar dosyaları
	Log     []string `json:"log"`  // yalnız hatada, son satırlar
}

// PVERef: sunucu yeniden başlamadan önce açık olup şimdi kapalı duran konuk.
type PVERef struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	Name string `json:"name"`
}

// PVEDisk: konuğun diski; Path bağlı olduğu klasör (bilinmiyorsa boş).
type PVEDisk struct {
	Name  string `json:"name"`
	Size  int64  `json:"size"` // GB
	Path  string `json:"path"`
	Store string `json:"store"` // durduğu depo; eski pakette boş
}

func (d *PVEDisk) clean() bool {
	d.Size, d.Path = max(0, d.Size), clip(d.Path, 200)
	if !pveStoreRe.MatchString(d.Store) {
		d.Store = ""
	}
	return pveDiskRe.MatchString(d.Name)
}

// PVEPool: ZFS havuzunun sağlığı
type PVEPool struct {
	Name     string       `json:"name"`
	State    string       `json:"state"`    // ONLINE | DEGRADED | FAULTED …
	Resilver int64        `json:"resilver"` // eşitleme yüzdesi; sürmüyorsa -1
	Lost     bool         `json:"lost"`     // kalıcı veri hatası
	Root     bool         `json:"root"`     // sunucunun açılış havuzu
	Need     int64        `json:"need"`     // yeni diskin en az boyutu (bayt); bilinmiyorsa 0
	Bad      []PVEPoolBad `json:"bad"`
}

// PVEPoolBad: havuzun çalışmayan ya da hata veren diski
type PVEPoolBad struct {
	Path   string `json:"path"`
	State  string `json:"state"`
	Errors int64  `json:"errors"`
	Disk   string `json:"disk"` // HostDisks'teki yolu; disk yerinde değilse boş
	GUID   string `json:"guid"` // ZFS'in disk numarası; değiştirilemeyen diskte boş
}

// PVEHostDisk: sunucunun fiziksel diski
type PVEHostDisk struct {
	Path   string   `json:"path"`
	ID     string   `json:"id"` // disk ya da içeriği değişince değişir; işten önce sunucuda yeniden karşılaştırılır
	Model  string   `json:"model"`
	Serial string   `json:"serial"`
	Kind   string   `json:"kind"` // hdd | ssd | nvme | usb | unknown
	Size   int64    `json:"size"` // GB
	Bytes  int64    `json:"bytes"`
	Health string   `json:"health"`
	Used   string   `json:"used"`   // boşsa disk boş
	Where  []string `json:"where"`  // bağlı yer, LVM grubu
	Guests []string `json:"guests"` // diski doğrudan kullanan konuklar
	Busy   bool     `json:"busy"`   // çekirdek kullanıyor
}

// PVENet: konuğun ağ kartı
type PVENet struct {
	Name    string `json:"name"` // net0…
	MAC     string `json:"mac"`
	Bridge  string `json:"bridge"`
	VLAN    int64  `json:"vlan"`    // 0: yok
	Up      bool   `json:"up"`      // kablo bağlı
	Address string `json:"address"` // container: dhcp ya da önekli adres
}

// PVETask: Proxmox'un görev kaydı; Status boşsa sürüyor.
type PVETask struct {
	Type   string   `json:"type"`
	ID     string   `json:"id"`
	User   string   `json:"user"`
	Start  int64    `json:"start"` // Unix sn
	End    int64    `json:"end"`
	Status string   `json:"status"`
	Log    []string `json:"log"` // yalnız sorunlu görevlerde, son satırlar
}

type PVECheck struct {
	ID     string `json:"id"`     // partitions | ssh_password | services
	Result string `json:"result"` // ok | problem | unreadable
	Text   string `json:"text"`
}

type PVESnapshot struct {
	Name  string `json:"name"`
	Time  int64  `json:"time"`  // Unix sn
	RAM   bool   `json:"ram"`   // belleği de kayıtlı
	Ready bool   `json:"ready"` // yarım kalmamış
}

// PVEBackup: bir yedek; Vol geri yükleme ve silme eylemlerinin hedefidir.
type PVEBackup struct {
	Vol       string `json:"vol"`
	Kind      string `json:"kind"`  // vm | ct
	Guest     string `json:"guest"` // alındığı konuğun numarası
	Time      int64  `json:"time"`  // Unix sn
	Size      int64  `json:"size"`  // MB
	Note      string `json:"note"`
	Protected bool   `json:"protected"`
}

// Guest: bir VM ya da container. Target boş değilse güç, tamamlama, snapshot ve silme eylemlerinin hedefidir ("vm 105 web1").
type Guest struct {
	Kind       string        `json:"kind"` // vm | ct
	ID         string        `json:"id"`
	Name       string        `json:"name"`
	Target     string        `json:"target"`
	Running    bool          `json:"running"`
	Mine       bool          `json:"mine"`  // KeyLab açtı
	Stage      string        `json:"stage"` // yalnız Mine: installing | finish | ready | broken (yarım kalmış container)
	Cores      int64         `json:"cores"`
	Memory     int64         `json:"memory"` // MB
	MemoryUsed int64         `json:"memoryUsed"`
	Disk       int64         `json:"disk"`    // GB
	Uptime     int64         `json:"uptime"`  // sn
	Pending    bool          `json:"pending"` // yeniden başlatınca geçerli olacak ayar var
	Unused     int64         `json:"unused"`  // açık KeyLab VM'inde bölüme katılmamış disk alanı, GB
	User       string        `json:"user"`
	IP         string        `json:"ip"`
	Key        string        `json:"key"`     // VM'e konan SSH anahtarının parmak izi
	HostKey    string        `json:"hostKey"` // sunucu anahtarının parmak izi
	Checks     []PVECheck    `json:"checks"`
	Snapshots  []PVESnapshot `json:"snapshots"`
	OnBoot     bool          `json:"onboot"` // sunucuyla birlikte başlar
	Net        string        `json:"net"`    // container: dhcp ya da önekli adres
	Gateway    string        `json:"gateway"`
	Bridge     string        `json:"bridge"`
	CD         string        `json:"cd"` // VM'e takılı ISO
	Disks      []PVEDisk     `json:"disks"`
	Root       *PVEDisk      `json:"root"` // açılış diski; anlaşılamadıysa nil
	Nets       []PVENet      `json:"nets"`
	Series     *PVESeries    `json:"series"`
}

type Proxmox struct {
	Read         int64         `json:"read"`
	Cut          bool          `json:"cut"`
	KVM          bool          `json:"kvm"`
	Cluster      bool          `json:"cluster"`
	Cores        int64         `json:"cores"`
	Memory       int64         `json:"memory"` // GB
	Next         string        `json:"next"`   // boş ilk konuk numarası
	Stores       []PVEStore    `json:"stores"`
	CTStores     []PVEStore    `json:"ctStores"`
	BackupStores []PVEStore    `json:"backupStores"`
	Backups      []PVEBackup   `json:"backups"`
	ISOs         []string      `json:"isos"`
	Bridges      []string      `json:"bridges"`
	Networks     []PVENetwork  `json:"networks"`
	Templates    []PVETemplate `json:"templates"`
	Node         *PVENode      `json:"node"` // okunamadıysa nil
	Storages     []PVEStorage  `json:"storages"`
	HostDisks    []PVEHostDisk `json:"hostDisks"` // okunamadıysa nil
	Pools        []PVEPool     `json:"pools"`     // okunamadıysa nil
	Tasks        []PVETask     `json:"tasks"`
	Series       *PVESeries    `json:"series"`
	CDs          []string      `json:"cds"` // VM'e takılabilen ISO'lar
	Schedules    []PVESchedule `json:"schedules"`
	Updates      []PVEUpdate   `json:"updates"`       // okunamadıysa nil
	Removes      []string      `json:"updateRemoves"` // güncelleme kurulursa kaldırılacak paketler; hesaplanamadıysa nil
	Upgrade      *PVEUpgrade   `json:"update"`        // hiç yoksa nil
	NewKernel    string        `json:"newKernel"`     // yeniden başlatma bekleyen çekirdek
	Reopen       []PVERef      `json:"reopen"`
	Guests       []Guest       `json:"guests"`
}

// LoadProxmox: <state>/<pkg>/<server> altındaki en yeni okuma. Dosya yoksa (nil, nil).
func LoadProxmox(state, pkg, server string) (*Proxmox, error) {
	if !nameRe.MatchString(pkg) || !nameRe.MatchString(server) {
		return nil, ErrBadArgs
	}
	path, mtime, found := newestFile(state, pkg, server, ProxmoxFile)
	if !found {
		return nil, nil
	}
	raw, ok := readCapped(path)
	if !ok {
		return nil, nil
	}
	var in struct {
		Schema int `json:"schema"`
		Proxmox
	}
	if len(raw) > maxBytes || json.Unmarshal(raw, &in) != nil || in.Schema != proxmoxSchema {
		return nil, ErrProxmoxFile
	}
	p := in.Proxmox
	p.Read, p.Cut = int64(mtime), len(p.Guests) > maxGuests
	p.Cores, p.Memory = max(0, p.Cores), max(0, p.Memory)
	if !pveIDRe.MatchString(p.Next) {
		p.Next = ""
	}
	for _, l := range []*[]PVEStore{&p.Stores, &p.CTStores, &p.BackupStores} {
		*l = keep(*l, maxPVEOpts, func(s *PVEStore) bool {
			s.Free, s.Total = max(0, s.Free), max(0, s.Total)
			return pveStoreRe.MatchString(s.Name)
		})
	}
	p.Backups = keep(p.Backups, maxBackups, func(b *PVEBackup) bool {
		b.Time, b.Size, b.Note = max(0, b.Time), max(0, b.Size), clip(b.Note, 100)
		return pveBackupRe.MatchString(b.Vol) && oneOf(b.Kind, "vm ct") && pveIDRe.MatchString(b.Guest)
	})
	p.ISOs = keep(p.ISOs, maxPVEOpts, func(s *string) bool { return pveISORe.MatchString(*s) })
	p.Networks = keep(p.Networks, maxPVEOpts, func(n *PVENetwork) bool {
		if ip, _, err := net.ParseCIDR(n.CIDR); err != nil || ip.To4() == nil {
			n.CIDR = ""
		}
		if ip := net.ParseIP(n.Gateway); ip == nil || ip.To4() == nil {
			n.Gateway = ""
		}
		return pveBridgeRe.MatchString(n.Name)
	})
	p.Templates = keep(p.Templates, maxPVEOpts, func(t *PVETemplate) bool { return pveTplRe.MatchString(t.Name) })
	p.Bridges = keep(p.Bridges, maxPVEOpts, func(s *string) bool { return pveBridgeRe.MatchString(*s) })
	if n := p.Node; n != nil {
		for _, v := range []*int64{&n.CPU, &n.Memory, &n.MemoryUsed, &n.Disk, &n.DiskUsed, &n.Uptime} {
			*v = max(0, *v)
		}
		n.CPU, n.Version = min(100, n.CPU), clip(n.Version, 40)
	}
	p.Storages = keep(p.Storages, maxPVEOpts, func(s *PVEStorage) bool {
		s.Free, s.Total, s.Type, s.Where = max(0, s.Free), max(0, s.Total), clip(s.Type, 30), clip(s.Where, 300)
		s.Content = keep(s.Content, 20, func(c *string) bool { return pveTaskRe.MatchString(*c) })
		s.Used = keep(s.Used, maxGuests, func(n *string) bool { return pveIDRe.MatchString(*n) })
		s.Disks = keep(s.Disks, 100, func(d *string) bool { return pveHostDiskRe.MatchString(*d) })
		return pveStoreRe.MatchString(s.Name)
	})
	if p.HostDisks != nil {
		p.HostDisks = keep(p.HostDisks, 100, func(d *PVEHostDisk) bool {
			d.Model, d.Serial, d.Kind, d.Health, d.Used, d.Size = clip(d.Model, 100), clip(d.Serial, 100), clip(d.Kind, 20), clip(d.Health, 40), clip(d.Used, 40), max(0, d.Size)
			d.Bytes = max(0, d.Bytes)
			d.Where = keep(d.Where, 20, func(s *string) bool { *s = clip(*s, 200); return *s != "" })
			d.Guests = keep(d.Guests, maxGuests, func(s *string) bool { return pveIDRe.MatchString(*s) })
			return pveHostDiskRe.MatchString(d.Path) && pveHostIDRe.MatchString(d.ID)
		})
	}
	if p.Pools != nil {
		p.Pools = keep(p.Pools, maxPVEOpts, func(h *PVEPool) bool {
			h.Name, h.State, h.Resilver = clip(h.Name, 100), clip(h.State, 20), min(100, max(-1, h.Resilver))
			h.Need = max(0, h.Need)
			h.Bad = keep(h.Bad, 100, func(b *PVEPoolBad) bool {
				b.Path, b.State, b.Errors = clip(b.Path, 200), clip(b.State, 20), max(0, b.Errors)
				if !pveHostDiskRe.MatchString(b.Disk) {
					b.Disk = ""
				}
				if !pveGUIDRe.MatchString(b.GUID) {
					b.GUID = ""
				}
				return b.Path != ""
			})
			return h.Name != "" && h.State != ""
		})
	}
	p.Tasks = keep(p.Tasks, 50, func(t *PVETask) bool {
		t.Start, t.End = max(0, t.Start), max(0, t.End)
		t.ID, t.User, t.Status = clip(t.ID, 60), clip(t.User, 60), clip(t.Status, 200)
		t.Log = keep(t.Log, 20, func(l *string) bool { *l = clip(*l, 300); return true })
		return pveTaskRe.MatchString(t.Type)
	})
	p.Series.clean()
	if p.Updates != nil {
		p.Updates = keep(p.Updates, 300, func(u *PVEUpdate) bool {
			u.Name, u.From, u.To = clip(u.Name, 100), clip(u.From, 100), clip(u.To, 100)
			return u.Name != ""
		})
	}
	if p.Removes != nil {
		p.Removes = keep(p.Removes, 100, func(s *string) bool { return debNameRe.MatchString(*s) })
	}
	if u := p.Upgrade; u != nil {
		u.End = max(0, u.End)
		u.Kept = keep(u.Kept, 50, func(s *string) bool { *s = clip(*s, 200); return *s != "" })
		u.Log = keep(u.Log, 20, func(s *string) bool { *s = clip(*s, 300); return true })
	}
	p.NewKernel = clip(p.NewKernel, 60)
	p.Reopen = keep(p.Reopen, maxGuests, func(r *PVERef) bool {
		r.Name = clip(r.Name, 60)
		return oneOf(r.Kind, "vm ct") && pveIDRe.MatchString(r.ID)
	})
	p.CDs = keep(p.CDs, maxPVEOpts, func(s *string) bool { return pveISORe.MatchString(*s) })
	p.Schedules = keep(p.Schedules, maxPVEOpts, func(j *PVESchedule) bool {
		j.When, j.Keep, j.Next = clip(j.When, 100), max(0, j.Keep), max(0, j.Next)
		j.Guests = keep(j.Guests, maxGuests, func(s *string) bool { return pveIDRe.MatchString(*s) })
		if !pveStoreRe.MatchString(j.Store) {
			j.Store = ""
		}
		return pveJobRe.MatchString(j.ID)
	})
	seen := map[string]bool{}
	p.Guests = keep(p.Guests, maxGuests, func(g *Guest) bool {
		ok := !seen[g.ID] && g.clean()
		seen[g.ID] = seen[g.ID] || ok
		return ok
	})
	return &p, nil
}

// keep: geçerli öğeler, en çok n tane (hiç nil dönmez).
func keep[T any](in []T, n int, ok func(*T) bool) []T {
	out := []T{}
	for i := range in {
		if len(out) < n && ok(&in[i]) {
			out = append(out, in[i])
		}
	}
	return out
}

func (s *PVESeries) clean() {
	if s == nil {
		return
	}
	for _, l := range []*[]int64{&s.CPU, &s.Memory} {
		*l = keep(*l, 100, func(v *int64) bool { *v = min(100, max(-1, *v)); return true })
	}
}

func (g *Guest) clean() bool {
	if !oneOf(g.Kind, "vm ct") || !pveIDRe.MatchString(g.ID) || g.Mine && !oneOf(g.Stage, "installing finish ready broken") {
		return false
	}
	g.Target = ""
	if pveNameRe.MatchString(g.Name) {
		g.Target = g.Kind + " " + g.ID + " " + g.Name
	}
	g.Name = clip(g.Name, 100)
	for _, n := range []*int64{&g.Cores, &g.Memory, &g.MemoryUsed, &g.Disk, &g.Uptime, &g.Unused} {
		*n = max(0, *n)
	}
	if !g.Mine {
		g.Unused = 0
		g.Stage, g.User, g.IP, g.Key, g.HostKey, g.Checks = "", "", "", "", "", nil
	}
	if !pveUserRe.MatchString(g.User) {
		g.User = ""
	}
	if ip := net.ParseIP(g.IP); ip == nil || ip.To4() == nil {
		g.IP = ""
	}
	for _, k := range []*string{&g.Key, &g.HostKey} {
		if !accKeyRe.MatchString(*k) {
			*k = ""
		}
	}
	if ip, _, err := net.ParseCIDR(g.Net); g.Net != "dhcp" && (err != nil || ip.To4() == nil) {
		g.Net = ""
	}
	if ip := net.ParseIP(g.Gateway); ip == nil || ip.To4() == nil {
		g.Gateway = ""
	}
	if !pveBridgeRe.MatchString(g.Bridge) {
		g.Bridge = ""
	}
	if !pveISORe.MatchString(g.CD) {
		g.CD = ""
	}
	g.Series.clean()
	g.Disks = keep(g.Disks, 50, (*PVEDisk).clean)
	if g.Root != nil && !g.Root.clean() {
		g.Root = nil
	}
	g.Nets = keep(g.Nets, 32, func(n *PVENet) bool {
		if !pveBridgeRe.MatchString(n.Bridge) {
			n.Bridge = ""
		}
		if n.VLAN < 0 || n.VLAN > 4094 {
			n.VLAN = 0
		}
		n.Address = clip(n.Address, 40)
		return pveNetRe.MatchString(n.Name) && pveMACRe.MatchString(n.MAC)
	})
	g.Snapshots = keep(g.Snapshots, maxPVEOpts, func(s *PVESnapshot) bool {
		s.Time = max(0, s.Time)
		return pveSnapRe.MatchString(s.Name)
	})
	g.Checks = keep(g.Checks, 10, func(c *PVECheck) bool {
		c.Text = clip(c.Text, 200)
		return oneOf(c.ID, "partitions ssh_password services") && oneOf(c.Result, "ok problem unreadable")
	})
	return true
}
