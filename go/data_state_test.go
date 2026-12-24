package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func lynisPut(t *testing.T, state, server, day, json string) {
	t.Helper()
	srvPut(t, filepath.Join(state, "linux-hardening", server, "out", server, day, "summary.json"), json)
}

// Lynis geçmişi: tarih klasörü adına göre eskiden yeniye; bozuk/eksik özetler atlanır; son geçerli özet güncel değerdir; son 40 tutulur.
func TestLynisHistory(t *testing.T) {
	a := &App{stateDir: t.TempDir()}
	if a.lynis("web1") != nil {
		t.Fatal("ölçüm yokken nil beklenir")
	}
	lynisPut(t, a.stateDir, "web1", "2026-01-02", `{"hardening_index":61,"warnings":4,"suggestions":30,"date":"2026-01-02"}`)
	lynisPut(t, a.stateDir, "web1", "2026-01-01", `{"hardening_index":55,"warnings":9,"suggestions":40,"date":"2026-01-01"}`)
	lynisPut(t, a.stateDir, "web1", "2026-01-03", `{bozuk`)
	lynisPut(t, a.stateDir, "web1", ".gizli", `{"hardening_index":99,"warnings":0,"suggestions":0,"date":"x"}`)
	srvPut(t, filepath.Join(a.stateDir, "linux-hardening", "web1", "out", "web1", "2026-01-04", "baska.txt"), "özet yok")
	srvPut(t, filepath.Join(a.stateDir, "linux-hardening", "web1", "out", "web1", "dosya"), "klasör değil")
	l := a.lynis("web1")
	if l == nil {
		t.Fatal("özet okunamadı")
	}
	if fmt.Sprint(l.History) != "[55 61]" || fmt.Sprint(l.Dates) != "[2026-01-01 2026-01-02]" {
		t.Errorf("geçmiş eskiden yeniye ve yalnız geçerli özetler olmalı: %v %v", l.History, l.Dates)
	}
	if l.Score != 61 || l.Warnings != 4 || l.Suggestions != 30 || l.Date != "2026-01-02" {
		t.Errorf("güncel değerler son geçerli özetten gelmeli: %+v", l)
	}
	if a.lynis("baska") != nil {
		t.Error("başka sunucunun ölçümü karışmamalı")
	}

	// yalnız bozuk özetler: nil (boş Lynis değil)
	lynisPut(t, a.stateDir, "sadece_bozuk", "2026-02-01", `[]`)
	if a.lynis("sadece_bozuk") != nil {
		t.Error("geçerli özet yoksa nil beklenir")
	}

	// 40 sınırı: son 40 ölçüm, tarihlerle hizalı
	for i := 1; i <= 45; i++ {
		lynisPut(t, a.stateDir, "uzun", fmt.Sprintf("2026-03-%02d", i), fmt.Sprintf(`{"hardening_index":%d,"warnings":0,"suggestions":0,"date":"d%02d"}`, i, i))
	}
	u := a.lynis("uzun")
	if len(u.History) != 40 || len(u.Dates) != 40 || u.History[0] != 6 || u.History[39] != 45 || u.Dates[0] != "d06" || u.Score != 45 {
		t.Errorf("son 40 tutulmalı ve hizalı olmalı: %d %d ilk=%d son=%d tarih0=%s skor=%d", len(u.History), len(u.Dates), u.History[0], u.History[39], u.Dates[0], u.Score)
	}
	lynisPut(t, a.stateDir, "tam40", "2026-04-01", `{"hardening_index":1,"warnings":0,"suggestions":0,"date":"a"}`)
	for i := 2; i <= 40; i++ {
		lynisPut(t, a.stateDir, "tam40", fmt.Sprintf("2026-04-%02d", i), fmt.Sprintf(`{"hardening_index":%d,"warnings":0,"suggestions":0,"date":"a"}`, i))
	}
	if x := a.lynis("tam40"); len(x.History) != 40 || x.History[0] != 1 {
		t.Errorf("tam 40 ölçüm kesilmemeli: %d ilk=%d", len(x.History), x.History[0])
	}
	for i := 1; i <= 41; i++ {
		lynisPut(t, a.stateDir, "tam41", fmt.Sprintf("2026-05-%02d", i), fmt.Sprintf(`{"hardening_index":%d,"warnings":0,"suggestions":0,"date":"a"}`, i))
	}
	if x := a.lynis("tam41"); len(x.History) != 40 || x.History[0] != 2 || len(x.Dates) != 40 {
		t.Errorf("41 ölçümde en eskisi atılmalı: %d ilk=%d", len(x.History), x.History[0])
	}
}

func logPut(t *testing.T, state, rel string, mod time.Time) {
	t.Helper()
	p := filepath.Join(state, rel)
	srvPut(t, p, "satır\n")
	if err := os.Chtimes(p, mod, mod); err != nil {
		t.Fatal(err)
	}
}

// Kalıcı günlükler: <durum>/<paket>/<sunucu>/{*.log, logs/*.log}; yeniden eskiye; en çok 200; yalnız düzenli .log dosyaları.
func TestLogsListing(t *testing.T) {
	a := &App{stateDir: t.TempDir()}
	if got := a.logs(); got == nil || len(got) != 0 {
		t.Fatalf("günlük yokken boş (nil olmayan) dilim beklenir: %v", got)
	}
	base := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	logPut(t, a.stateDir, "utility/web1/eski.log", base)
	logPut(t, a.stateDir, "utility/web1/logs/yeni.log", base.Add(2*time.Hour))
	logPut(t, a.stateDir, "kurulum/db1/orta.log", base.Add(time.Hour))
	logPut(t, a.stateDir, "utility/web1/not.txt", base.Add(5*time.Hour))           // .log değil
	logPut(t, a.stateDir, "utility/web1/logs/derin/ic.log", base.Add(6*time.Hour)) // yalnız bir seviye
	logPut(t, a.stateDir, ".gizli/web1/x.log", base.Add(7*time.Hour))              // geçersiz paket adı
	logPut(t, a.stateDir, "utility/.gizli/x.log", base.Add(8*time.Hour))           // geçersiz sunucu adı
	if err := os.MkdirAll(filepath.Join(a.stateDir, "utility", "web1", "klasor.log"), 0o755); err != nil {
		t.Fatal(err)
	}
	dis := filepath.Join(t.TempDir(), "dis.log")
	srvPut(t, dis, "dışarıdaki")
	if err := os.Symlink(dis, filepath.Join(a.stateDir, "utility", "web1", "link.log")); err != nil {
		t.Fatal(err)
	}
	srvPut(t, filepath.Join(a.stateDir, "dosya_paket"), "klasör değil")

	got := a.logs()
	var names []string
	for _, l := range got {
		names = append(names, l.Package+"/"+l.Server+"/"+l.File)
	}
	want := "utility/web1/logs/yeni.log,kurulum/db1/orta.log,utility/web1/eski.log"
	if strings.Join(names, ",") != want {
		t.Fatalf("liste/sıra yanlış:\n got %v\nwant %s", names, want)
	}
	if got[0].Size != int64(len("satır\n")) || got[0].Mtime != base.Add(2*time.Hour).Format(time.RFC3339) {
		t.Errorf("boyut/zaman yanlış: %+v", got[0])
	}

	// 200 sınırı: en yeni 200 kalır
	b := &App{stateDir: t.TempDir()}
	for i := 0; i < 205; i++ {
		logPut(t, b.stateDir, fmt.Sprintf("utility/web1/g%03d.log", i), base.Add(time.Duration(i)*time.Minute))
	}
	l := b.logs()
	if len(l) != 200 || l[0].File != "g204.log" || l[199].File != "g005.log" {
		t.Errorf("200 sınırı: %d ilk=%s son=%s", len(l), l[0].File, l[len(l)-1].File)
	}
	c := &App{stateDir: t.TempDir()}
	for i := 0; i < 200; i++ {
		logPut(t, c.stateDir, fmt.Sprintf("utility/web1/g%03d.log", i), base.Add(time.Duration(i)*time.Minute))
	}
	if len(c.logs()) != 200 {
		t.Errorf("tam 200 günlük kesilmemeli: %d", len(c.logs()))
	}
	logPut(t, c.stateDir, "utility/web1/g200.log", base.Add(200*time.Minute))
	if l := c.logs(); len(l) != 200 || l[0].File != "g200.log" || l[199].File != "g001.log" {
		t.Errorf("201 günlükte en eskisi atılmalı: %d ilk=%s son=%s", len(l), l[0].File, l[len(l)-1].File)
	}
}

// Bulgular: denetim raporundan alanlar sırayla eşlenir; rapor klasörünün adı döner; geçersiz satırlar atlanır.
func TestFindingsMapping(t *testing.T) {
	a := &App{stateDir: t.TempDir()}
	hdr := strings.Join([]string{"kimlik", "risk", "tur", "aciklama", "ayrinti", "oneri", "alan", "deger", "kapanir_varsayilan", "platform"}, "\t")
	rows := []string{
		"b1\torta\toneri\tAçıklama B\tAyrıntı B\tÖneri B\talan_b\tV_B=2\thayir\tubuntu",
		"a1\tyuksek\tuyari\tAçıklama A\tAyrıntı A\tÖneri A\talan_a\tV_A=1\tevet\thepsi",
		"kotu\tbilinmeyen_risk\tuyari\tx\ty\tz\t\t\t\tubuntu", // geçersiz risk: atlanır
	}
	srvPut(t, filepath.Join(a.stateDir, "linux-hardening", "web1", "out", "web1", "2026-05-06", "bulgular.tsv"), hdr+"\n"+strings.Join(rows, "\n")+"\n")
	report, list := a.findings("web1")
	if report != "2026-05-06" {
		t.Errorf("rapor klasörü adı: %q", report)
	}
	if len(list) != 2 {
		t.Fatalf("2 geçerli bulgu beklenir: %+v", list)
	}
	f := list[0] // yüksek risk önce
	if f.ID != "a1" || f.Risk != "yuksek" || f.Kind != "uyari" || f.Text != "Açıklama A" || f.Detail != "Ayrıntı A" || f.Suggestion != "Öneri A" ||
		f.Area != "alan_a" || f.Value != "V_A=1" || f.ClosesByDefault != "evet" {
		t.Errorf("alanlar yanlış eşlendi: %+v", f)
	}
	if list[1].ID != "b1" || list[1].ClosesByDefault != "hayir" {
		t.Errorf("ikinci bulgu: %+v", list[1])
	}
	// bozuk başlık: boş (nil olmayan) sonuç
	srvPut(t, filepath.Join(a.stateDir, "linux-hardening", "web2", "out", "web2", "2026-05-06", "bulgular.tsv"), "yanlış\tbaşlık\n")
	if r, l := a.findings("web2"); r != "" || l == nil || len(l) != 0 {
		t.Errorf("bozuk başlık: %q %v", r, l)
	}
}
