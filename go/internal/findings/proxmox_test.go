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
	 "isos":["` + iso + `","local:iso/../x.iso","local:iso/a b.iso"],"bridges":["vmbr0","--x"],"networks":[{"name":"vmbr0","cidr":"192.0.2.5/24","gateway":"192.0.2.1"},{"name":"vmbr1","cidr":"<b>","gateway":"::1"},{"name":"--x"}],"templates":[{"name":"debian-13-standard_13.1-2_amd64.tar.zst","ready":true},{"name":"../x_amd64.tar.zst"},{"name":"debian-13-standard_1 2_amd64.tar.zst"}],"node":{"cpu":130,"memory":64000,"memoryUsed":-1,"disk":90,"diskUsed":9,"uptime":5,"version":"9.1"},"storages":[{"name":"nfs","type":"nfs","free":-1,"total":9},{"name":"local","type":"dir","active":true,"iso":true,"free":5,"total":9},{"name":"--x"}],"tasks":[{"type":"vzdump","id":"101","user":"root@pam","start":5,"end":9,"status":"<b>"},{"type":"a b"},{"type":"qmstart","end":-1}],"ctStores":[{"name":"zfs","free":-1}],"backupStores":[{"name":"nas","free":5,"total":9},{"name":"--all"}],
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
	want := &Proxmox{KVM: true, Cores: 8, Memory: 31, Next: "106", Stores: []PVEStore{{"local-lvm", 200, 300}, {"eksi", 0, 9}}, CTStores: []PVEStore{{"zfs", 0, 0}}, BackupStores: []PVEStore{{"nas", 5, 9}},
		Backups: []PVEBackup{{vol, "vm", "101", 7, 2048, "<b>", true}, {pbs, "ct", "102", 0, 0, "", false}}, ISOs: []string{iso}, Bridges: []string{"vmbr0"}, Networks: []PVENetwork{{"vmbr0", "192.0.2.5/24", "192.0.2.1"}, {"vmbr1", "", ""}}, Templates: []PVETemplate{{"debian-13-standard_13.1-2_amd64.tar.zst", true}}, Node: &PVENode{CPU: 100, Memory: 64000, Disk: 90, DiskUsed: 9, Uptime: 5, Version: "9.1"},
		Storages: []PVEStorage{{PVEStore{"nfs", 0, 9}, "nfs", false, false}, {PVEStore{"local", 5, 9}, "dir", true, true}}, Tasks: []PVETask{{"vzdump", "101", "root@pam", 5, 9, "<b>"}, {"qmstart", "", "", 0, 0, ""}}, Guests: []Guest{
			{Kind: "vm", ID: "101", Name: "<b>eski</b>", Running: true, Cores: 2, Memory: 4096, MemoryUsed: 1024, Disk: 80, Uptime: 90, Pending: true, Checks: []PVECheck{}, Snapshots: []PVESnapshot{}},
			{Kind: "ct", ID: "102", Name: "dns.ev", Target: "ct 102 dns.ev", Checks: []PVECheck{}, Snapshots: []PVESnapshot{{"son", 200, true, true}, {"yarim", 0, false, false}}},
			{Kind: "vm", ID: "105", Name: "web1", Target: "vm 105 web1", Unused: 20, Running: true, Mine: true, Stage: "ready", User: "ayse", IP: "192.0.2.7", Key: fp, HostKey: fp, Checks: []PVECheck{{"partitions", "problem", "/var"}}, Snapshots: []PVESnapshot{}},
			{Kind: "vm", ID: "109", Name: "-x", Mine: true, Stage: "finish", Checks: []PVECheck{}, Snapshots: []PVESnapshot{}},
			{Kind: "ct", ID: "110", Name: "yarim", Target: "ct 110 yarim", Mine: true, Stage: "broken", Checks: []PVECheck{}, Snapshots: []PVESnapshot{}}}}
	if !reflect.DeepEqual(w, want) {
		t.Errorf("\ngelen    %+v\nbeklenen %+v", w, want)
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
