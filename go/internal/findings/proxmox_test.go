package findings

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func pveState(t *testing.T, body string) string {
	t.Helper()
	d := t.TempDir()
	p := filepath.Join(d, "proxmox", "pve", "out", "pve")
	if err := os.MkdirAll(p, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p, ProxmoxFile), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestLoadProxmox(t *testing.T) {
	fp, iso := "SHA256:"+strings.Repeat("a", 43), "local:iso/ubuntu-26.04-live-server-amd64.iso"
	vol, pbs := "nas:backup/vzdump-qemu-101-2026_12_31-01_02_03.vma.zst", "pbs:backup/ct/102/2026-12-31T01:02:03Z"
	body := `{"schema":1,"read":9,"yeni_alan":{"x":1},"kvm":true,"cores":8,"memory":31,"next":"106",
	 "stores":[{"name":"local-lvm","free":200,"total":300},{"name":"a b","free":1},{"name":"x,y"},{"name":"eksi","free":-5,"total":9}],
	 "pools":[{"name":"ayna","state":"DEGRADED","resilver":450,"lost":true,"root":true,"need":-3,"bad":[{"path":"/dev/sdb1","state":"FAULTED","errors":-4,"disk":"/dev/sdb","guid":"12345678901234567890"},{"path":"x","disk":"/dev/sdb;x","guid":"1 x"},{"path":""}]},{"name":"rpool","state":"ONLINE","resilver":-9},{"name":"","state":"ONLINE"},{"name":"bos"}],"isos":["` + iso + `","local:iso/../x.iso","local:iso/a b.iso"],"bridges":["vmbr0","--x"],"networks":[{"name":"vmbr0","cidr":"192.0.2.5/24","gateway":"192.0.2.1"},{"name":"vmbr1","cidr":"<b>","gateway":"::1"},{"name":"--x"}],"templates":[{"name":"debian-13-standard_13.1-2_amd64.tar.zst","ready":true},{"name":"../x_amd64.tar.zst"},{"name":"debian-13-standard_1 2_amd64.tar.zst"}],"node":{"cpu":130,"memory":64000,"memoryUsed":-1,"disk":90,"diskUsed":9,"uptime":5,"version":"9.1"},"storages":[{"name":"nfs","type":"nfs","free":-1,"total":9,"off":true,"where":"192.0.2.8:/<b>","content":["images","vm-vol","a b"],"used":["101","1;x"],"disks":["/dev/sdb","/dev/sdb;x"]},{"name":"local","type":"dir","active":true,"iso":true,"free":5,"total":9},{"name":"--x"}],"hostDisks":[{"path":"/dev/sdb","id":"0123456789abcdef","model":"<b>","serial":"S","kind":"hdd","size":-1,"bytes":-5,"health":"PASSED","used":"LVM","where":["pve",""],"guests":["101","1;x"],"busy":true},{"path":"/dev/nvme0n1","id":"0123456789abcdef","bytes":7},{"path":"/dev/sdb ad=x","id":"0123456789abcdef"},{"path":"/dev/sdc","id":"x tur=zfs"}],"tasks":[{"type":"vzdump","id":"101","user":"root@pam","start":5,"end":9,"status":"<b>"},{"type":"a b"},{"type":"qmstart","end":-1}],"ctStores":[{"name":"zfs","free":-1}],"backupStores":[{"name":"nas","free":5,"total":9},{"name":"--all"}],
	 "backups":[{"vol":"` + vol + `","kind":"vm","guest":"101","time":7,"size":2048,"note":"<b>","protected":true},{"vol":"` + pbs + `","kind":"ct","guest":"102","size":-1},{"vol":"nas:backup/../x.vma","kind":"vm","guest":"101"},{"vol":"--all","kind":"vm","guest":"101"},{"vol":"` + vol + `","kind":"x","guest":"101"},{"vol":"` + vol + `","kind":"vm","guest":"1;x"}],"guests":[
	 {"kind":"vm","id":"101","name":"<b>eski</b>","running":true,"cores":2,"memory":4096,"memoryUsed":1024,"disk":80,"uptime":90,"pending":true,"unused":7,"target":"vm 1 x","user":"ayse","ip":"192.0.2.9","stage":"ready","checks":[{"id":"services","result":"ok"}]},
	 {"kind":"ct","id":"102","name":"dns.ev","uptime":-3,"snapshots":[{"name":"son","time":200,"ram":true,"ready":true},{"name":"--start"},{"name":"a b"},{"name":"<b>"},{"name":"yarim","time":-1}]},
	 {"kind":"vm","id":"105","name":"web1","unused":20,"running":true,"mine":true,"stage":"ready","user":"ayse","ip":"192.0.2.7","key":"` + fp + `","hostKey":"` + fp + `","checks":[{"id":"partitions","result":"problem","text":"/var"},{"id":"baska","result":"ok"},{"id":"services","result":"<b>"}]},
	 {"kind":"vm","id":"105","name":"ikinci"},{"kind":"vm","id":"1; id","name":"x"},{"kind":"kvm","id":"107","name":"x"},{"kind":"vm","id":"108","name":"x","mine":true,"stage":"baska"},
	 {"kind":"vm","id":"109","name":"-x","mine":true,"stage":"finish","user":"Root;","ip":"evil.example","key":"MD5:x"},{"kind":"ct","id":"110","name":"yarim","mine":true,"stage":"broken"}]}`
	w, err := LoadProxmox(pveState(t, body), "proxmox", "pve")
	if err != nil || w == nil || w.Read < 1000 {
		t.Fatal(w, err)
	}
	w.Read = 0
	want := &Proxmox{CDs: []string{}, Schedules: []PVESchedule{}, Reopen: []PVERef{}, KVM: true, Cores: 8, Memory: 31, Next: "106", Stores: []PVEStore{{"local-lvm", 200, 300}, {"eksi", 0, 9}}, CTStores: []PVEStore{{"zfs", 0, 0}}, BackupStores: []PVEStore{{"nas", 5, 9}},
		Backups: []PVEBackup{{vol, "vm", "101", 7, 2048, "<b>", true}, {pbs, "ct", "102", 0, 0, "", false}}, ISOs: []string{iso}, Bridges: []string{"vmbr0"}, Networks: []PVENetwork{{"vmbr0", "192.0.2.5/24", "192.0.2.1"}, {"vmbr1", "", ""}}, Templates: []PVETemplate{{"debian-13-standard_13.1-2_amd64.tar.zst", true}}, Node: &PVENode{CPU: 100, Memory: 64000, Disk: 90, DiskUsed: 9, Uptime: 5, Version: "9.1"},
		Storages: []PVEStorage{{PVEStore{"nfs", 0, 9}, "nfs", false, false, true, "192.0.2.8:/<b>", []string{"images", "vm-vol"}, []string{"101"}, []string{"/dev/sdb"}}, {PVEStore{"local", 5, 9}, "dir", true, true, false, "", []string{}, []string{}, []string{}}}, HostDisks: []PVEHostDisk{{"/dev/sdb", "0123456789abcdef", "<b>", "S", "hdd", 0, 0, "PASSED", "LVM", []string{"pve"}, []string{"101"}, true}, {Path: "/dev/nvme0n1", ID: "0123456789abcdef", Bytes: 7, Where: []string{}, Guests: []string{}}}, Pools: []PVEPool{{"ayna", "DEGRADED", 100, true, true, 0, []PVEPoolBad{{"/dev/sdb1", "FAULTED", 0, "/dev/sdb", "12345678901234567890"}, {"x", "", 0, "", ""}}}, {"rpool", "ONLINE", -1, false, false, 0, []PVEPoolBad{}}}, Tasks: []PVETask{{"vzdump", "101", "root@pam", 5, 9, "<b>", []string{}}, {"qmstart", "", "", 0, 0, "", []string{}}}, Guests: []Guest{
			{Kind: "vm", ID: "101", Name: "<b>eski</b>", Running: true, Cores: 2, Memory: 4096, MemoryUsed: 1024, Disk: 80, Uptime: 90, Pending: true, Nets: []PVENet{}, Disks: []PVEDisk{}, Checks: []PVECheck{}, Snapshots: []PVESnapshot{}},
			{Kind: "ct", ID: "102", Name: "dns.ev", Target: "ct 102 dns.ev", Nets: []PVENet{}, Disks: []PVEDisk{}, Checks: []PVECheck{}, Snapshots: []PVESnapshot{{"son", 200, true, true}, {"yarim", 0, false, false}}},
			{Kind: "vm", ID: "105", Name: "web1", Target: "vm 105 web1", Unused: 20, Running: true, Mine: true, Stage: "ready", User: "ayse", IP: "192.0.2.7", Key: fp, HostKey: fp, Nets: []PVENet{}, Disks: []PVEDisk{}, Checks: []PVECheck{{"partitions", "problem", "/var"}}, Snapshots: []PVESnapshot{}},
			{Kind: "vm", ID: "109", Name: "-x", Mine: true, Stage: "finish", Nets: []PVENet{}, Disks: []PVEDisk{}, Checks: []PVECheck{}, Snapshots: []PVESnapshot{}},
			{Kind: "ct", ID: "110", Name: "yarim", Target: "ct 110 yarim", Mine: true, Stage: "broken", Nets: []PVENet{}, Disks: []PVEDisk{}, Checks: []PVECheck{}, Snapshots: []PVESnapshot{}}}}
	if !reflect.DeepEqual(w, want) {
		t.Errorf("\ngelen    %+v\nbeklenen %+v", w, want)
	}
}

func TestLoadProxmoxDaily(t *testing.T) {
	iso := "local:iso/debian-13.iso"
	w, err := LoadProxmox(pveState(t, `{"schema":1,"series":{"cpu":[-9,50,400],"memory":[1]},"updates":[{"name":"<b>","from":"1","to":"2"},{"to":"3"}],"updateRemoves":["libx:i386","a,b","--x"],"newKernel":"7.0.14-37-pve","update":{"running":false,"ok":false,"end":-5,"kept":["/etc/a",""],"log":["<i>"]},"reopen":[{"kind":"vm","id":"101","name":"a"},{"kind":"x","id":"1","name":"b"}],"cds":["`+iso+`","local:iso/../x.iso"],
	 "schedules":[{"id":"keylab-1","on":true,"when":"03:00","store":"nas","guests":["101","1;x"],"keep":-1,"next":5},{"id":"--x"},{"id":"backup-1","store":"a b","all":true}],
	 "tasks":[{"type":"vzdump","status":"x","log":["<b>"]}],"guests":[
	 {"kind":"ct","id":"101","name":"a","onboot":true,"net":"192.0.2.5/24","gateway":"192.0.2.1","bridge":"vmbr0","nets":[{"name":"net0","mac":"BC:24:11:00:00:01","bridge":"vmbr0","vlan":20,"up":true,"address":"dhcp"},{"name":"net1","mac":"BC:24:11:00:00:02","bridge":"<b>","vlan":9999},{"name":"net2","mac":"<b>"},{"name":"--x","mac":"BC:24:11:00:00:03"}],"disks":[{"name":"mp0","size":20,"path":"/mnt/veri","store":"local-lvm"},{"name":"<b>"},{"name":"scsi1","size":-1,"store":"a b"}],"root":{"name":"rootfs","size":8,"store":"nas"},"series":{"cpu":[3],"memory":null}},
	 {"kind":"ct","id":"102","name":"b","net":"dhcp"},{"kind":"vm","id":"103","name":"c","root":{"name":"<b>","size":1},"net":"x,hwaddr=1","gateway":"::1","bridge":"--x","cd":"`+iso+`"},{"kind":"vm","id":"104","name":"d","cd":"<b>"}]}`), "proxmox", "pve")
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string][2]any{
		"grafik":      {*w.Series, PVESeries{[]int64{-1, 50, 100}, []int64{1}}},
		"güncelleme":  {w.Updates, []PVEUpdate{{"<b>", "1", "2"}}},
		"kaldırma":    {w.Removes, []string{"libx:i386"}},
		"sunucu":      {*w.Upgrade, PVEUpgrade{false, false, 0, []string{"/etc/a"}, []string{"<i>"}}},
		"çekirdek":    {w.NewKernel, "7.0.14-37-pve"},
		"açılacak":    {w.Reopen, []PVERef{{"vm", "101", "a"}}},
		"iso":         {w.CDs, []string{iso}},
		"zaman":       {w.Schedules, []PVESchedule{{"keylab-1", true, "03:00", "nas", []string{"101"}, false, 0, 5}, {"backup-1", false, "", "", []string{}, true, 0, 0}}},
		"günlük":      {w.Tasks[0].Log, []string{"<b>"}},
		"ağ":          {[]string{w.Guests[0].Net, w.Guests[0].Gateway, w.Guests[0].Bridge, w.Guests[1].Net, w.Guests[2].Net, w.Guests[2].Gateway, w.Guests[2].Bridge}, []string{"192.0.2.5/24", "192.0.2.1", "vmbr0", "dhcp", "", "", ""}},
		"takılı":      {[]string{w.Guests[2].CD, w.Guests[3].CD}, []string{iso, ""}},
		"ağ kartları": {w.Guests[0].Nets, []PVENet{{"net0", "BC:24:11:00:00:01", "vmbr0", 20, true, "dhcp"}, {"net1", "BC:24:11:00:00:02", "", 0, false, ""}}},
		"diskler":     {w.Guests[0].Disks, []PVEDisk{{"mp0", 20, "/mnt/veri", "local-lvm"}, {"scsi1", 0, "", ""}}},
		"kök disk":    {[]any{*w.Guests[0].Root, w.Guests[1].Root == nil, w.Guests[2].Root == nil}, []any{PVEDisk{"rootfs", 8, "", "nas"}, true, true}},
		"konuk":       {*w.Guests[0].Series, PVESeries{[]int64{3}, []int64{}}},
		"açılış":      {[]bool{w.Guests[0].OnBoot, w.Guests[1].OnBoot}, []bool{true, false}},
		"grafiksiz":   {w.Guests[1].Series == nil, true},
	} {
		if !reflect.DeepEqual(c[0], c[1]) {
			t.Errorf("%s: gelen %+v, beklenen %+v", name, c[0], c[1])
		}
	}
}

func TestLoadProxmoxEdges(t *testing.T) {
	if w, err := LoadProxmox(t.TempDir(), "proxmox", "pve"); w != nil || err != nil {
		t.Error("dosya yokken nil beklenir", w, err)
	}
	if _, err := LoadProxmox(t.TempDir(), "proxmox", "../x"); !errors.Is(err, ErrBadArgs) {
		t.Error("kötü ad", err)
	}
	for _, bad := range []string{"", "baska", `{"schema":2}`, `{}`, `{"schema":1,"guests":"x"}`, `{"schema":1,"x":"` + strings.Repeat("a", maxBytes) + `"}`} {
		if _, err := LoadProxmox(pveState(t, bad), "proxmox", "pve"); !errors.Is(err, ErrProxmoxFile) {
			t.Errorf("%.30q: %v", bad, err)
		}
	}
	w, err := LoadProxmox(pveState(t, `{"schema":1}`), "proxmox", "pve")
	if err != nil || w.Stores == nil || w.CTStores == nil || w.BackupStores == nil || w.Backups == nil || w.ISOs == nil || w.Bridges == nil || w.Guests == nil {
		t.Error("boş listeler null olmamalı", w, err)
	}
	many := `{"kind":"vm","id":"100"}`
	for i := 101; i < 700; i++ {
		many += `,{"kind":"ct","id":"` + strconv.Itoa(i) + `"}`
	}
	if w, err := LoadProxmox(pveState(t, `{"schema":1,"guests":[`+many+`]}`), "proxmox", "pve"); err != nil || len(w.Guests) != maxGuests || !w.Cut {
		t.Error("sınır", err)
	}
}
