package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"keylab/internal/sshsession"
)

// batchApp: 3 geçerli sunucu (s1..s3) + salt okunur "durum", yazan "kur" ve sudo'lu "tara" eylemli paket.
func batchApp(t *testing.T) *App {
	t.Helper()
	comp, srvs, state := t.TempDir(), t.TempDir(), t.TempDir()
	writePkg(t, comp, "demo", "0.1.0", `{"id":"demo","version":"0.1.0","name":"Demo","description":"d",
	 "actions":{"durum":{"effects":[],"requires_sudo":false,"confirm":"none"},
	            "kur":{"effects":["installs-package"],"requires_sudo":true,"confirm":"yes-no"},
	            "tara":{"effects":[],"requires_sudo":true,"confirm":"none"}},
	 "vars":[]}`)
	for _, n := range []string{"s1", "s2", "s3"} {
		d := filepath.Join(srvs, n)
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(d, "server.env"), []byte("IP=10.0.0.1\nUSER=root\nPORT=22\n"), 0o600)
	}
	a := &App{serversDir: srvs, compDir: comp, stateDir: state, jobs: map[string]*Job{}, up: map[string]bool{}}
	return a
}

// fakeJob: sunucu adına göre davranan sahte komut (son argüman sunucu adıdır)
func fakeJob(t *testing.T, script string) {
	t.Helper()
	old := jobArgv
	jobArgv = func(exe, servers, comps, state, pkg, action, server, itemVar, item string) []string {
		return []string{"bash", "-c", `s="$1"; ` + script, "x", server}
	}
	oldProg := taskProgram
	taskProgram = func(string) string { return "bash" }
	t.Cleanup(func() { jobArgv = old; taskProgram = oldProg })
}

func needScript(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("script"); err != nil {
		t.Skip("script yok")
	}
}

func waitBatch(t *testing.T, a *App) *Batch {
	t.Helper()
	end := time.Now().Add(20 * time.Second)
	for time.Now().Before(end) {
		if b := a.batchSnapshot(); b != nil && b.Done {
			return b
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("toplu işlem bitmedi")
	return nil
}

func states(b *Batch) string {
	var out []string
	for _, it := range b.Items {
		out = append(out, it.Server+"="+it.State)
	}
	return strings.Join(out, " ")
}

func TestBatchOptionsOnlyRunnable(t *testing.T) {
	a := batchApp(t)
	opts := a.batchOptions([]string{"s1", "s2", "yok"})
	if len(opts) != 1 || opts[0].Action != "durum" || opts[0].OK != 2 || opts[0].Total != 3 {
		t.Fatalf("yalnız salt okunur 'durum' (2/3) beklenir: %+v", opts)
	}
}

func TestBatchRefusesWriteAndSudoAndUnknown(t *testing.T) {
	a := batchApp(t)
	for _, act := range []string{"kur", "tara", "olmayan"} {
		if ok, _ := a.batchEligible("s1", "demo", act); ok {
			t.Errorf("%s toplu çalıştırılabilir sayıldı", act)
		}
		if _, code, err := a.startBatch("demo", act, []string{"s1", "s2"}, false, 1); err == nil || code != http.StatusConflict {
			t.Errorf("%s: toplu işlem başlamamalı (kod %d, err %v)", act, code, err)
		}
		if a.batchActive() {
			t.Errorf("%s: reddedilen toplu işlem bayrağı açık bıraktı", act)
		}
	}
	if ok, _ := a.batchEligible("s1", "demo", "durum"); !ok {
		t.Error("durum uygun olmalı")
	}
	if ok, _ := a.batchEligible("yok", "demo", "durum"); ok {
		t.Error("olmayan sunucu uygun sayıldı")
	}
}

func TestBatchRunsSequentiallyAndContinuesOnFail(t *testing.T) {
	needScript(t)
	a := batchApp(t)
	fakeJob(t, `echo run-$s; [ "$s" = s2 ] && exit 3; exit 0`)
	b, _, err := a.startBatch("demo", "durum", []string{"s1", "s2", "s3", "s3"}, false, 1) // tekrar eden ad bir kez
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Items) != 4 { // startBatch tekilleştirmez: handler cleanServers ile yapar
		t.Logf("not: %d öğe", len(b.Items))
	}
	done := waitBatch(t, a)
	if got := states(done); !strings.Contains(got, "s1=ok") || !strings.Contains(got, "s2=fail") || !strings.Contains(got, "s3=ok") {
		t.Errorf("hatada devam etmeli: %s", got)
	}
	if a.batchActive() {
		t.Error("bitince bayrak kapanmalı")
	}
	if _, err := a.newJob("s", "p", "a"); err != nil {
		t.Errorf("bitince tek iş başlatılabilmeli: %v", err)
	}
}

func TestBatchStopOnFail(t *testing.T) {
	needScript(t)
	a := batchApp(t)
	fakeJob(t, `[ "$s" = s1 ] && exit 2; exit 0`)
	if _, _, err := a.startBatch("demo", "durum", []string{"s1", "s2", "s3"}, true, 1); err != nil {
		t.Fatal(err)
	}
	got := states(waitBatch(t, a))
	if got != "s1=fail s2=cancelled s3=cancelled" {
		t.Errorf("ilk hatada durmalı: %s", got)
	}
}

func TestBatchBlocksOtherJobsWhileRunningAndOnlyOneBatch(t *testing.T) {
	needScript(t)
	a := batchApp(t)
	fakeJob(t, `sleep 1; exit 0`)
	if _, _, err := a.startBatch("demo", "durum", []string{"s1", "s2"}, false, 1); err != nil {
		t.Fatal(err)
	}
	// işler arasındaki boşlukta bile tek tek iş başlatılamaz
	for i := 0; i < 30; i++ {
		if _, err := a.newJob("s", "p", "a"); err == nil {
			t.Fatal("toplu iş sürerken tek iş başlatılabildi")
		}
		time.Sleep(60 * time.Millisecond)
	}
	if _, code, err := a.startBatch("demo", "durum", []string{"s3"}, false, 1); err == nil || code != http.StatusConflict {
		t.Errorf("ikinci toplu işlem reddedilmeli: %d %v", code, err)
	}
	waitBatch(t, a)
}

func TestBatchRefusedWhenJobRunning(t *testing.T) {
	a := batchApp(t)
	if _, err := a.newJob("s1", "demo", "durum"); err != nil {
		t.Fatal(err)
	}
	if _, code, err := a.startBatch("demo", "durum", []string{"s1"}, false, 1); err == nil || code != http.StatusConflict {
		t.Errorf("çalışan iş varken toplu işlem başlamamalı: %d %v", code, err)
	}
	if a.batchActive() {
		t.Error("reddedilen toplu işlem bayrağı açık bıraktı")
	}
}

func TestBatchCancel(t *testing.T) {
	needScript(t)
	a := batchApp(t)
	fakeJob(t, `echo basladi; sleep 60`)
	if _, _, err := a.startBatch("demo", "durum", []string{"s1", "s2", "s3"}, false, 1); err != nil {
		t.Fatal(err)
	}
	end := time.Now().Add(5 * time.Second)
	for time.Now().Before(end) {
		if b := a.batchSnapshot(); b != nil && b.Items[0].State == "running" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	rec := httptest.NewRecorder()
	a.batchCancelHandler(rec, httptest.NewRequest(http.MethodPost, "/api/batch/cancel", nil))
	if rec.Code != 200 {
		t.Fatalf("iptal: %d", rec.Code)
	}
	got := states(waitBatch(t, a))
	if got != "s1=cancelled s2=cancelled s3=cancelled" {
		t.Errorf("iptalde hepsi cancelled olmalı: %s", got)
	}
	rec = httptest.NewRecorder()
	a.batchCancelHandler(rec, httptest.NewRequest(http.MethodPost, "/api/batch/cancel", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("biten işi iptal: %d", rec.Code)
	}
}

func TestBatchHandlerValidationAndAuth(t *testing.T) {
	a := batchApp(t)
	a.host, a.token = "127.0.0.1:9999", "jeton"
	post := func(h http.HandlerFunc, body string) int {
		req := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(body))
		rec := httptest.NewRecorder()
		h(rec, req)
		return rec.Code
	}
	if c := post(a.batchHandler, `{"package":"demo","action":"durum","servers":["../x"]}`); c != 400 {
		t.Errorf("yol kaçışı adı: %d", c)
	}
	if c := post(a.batchHandler, `{"package":"demo","action":"durum","servers":[]}`); c != 400 {
		t.Errorf("boş liste: %d", c)
	}
	if c := post(a.batchHandler, `{"package":"../d","action":"durum","servers":["s1"]}`); c != 400 {
		t.Errorf("kötü paket: %d", c)
	}
	big := make([]string, maxBatchServers+1)
	for i := range big {
		big[i] = "s" + strings.Repeat("a", i%5) + string(rune('a'+i%26)) + string(rune('a'+(i/26)%26))
	}
	if _, err := cleanServers(big); err == nil {
		t.Error("üst sınır aşıldı ama kabul edildi")
	}
	if got, err := cleanServers([]string{"a", "b", "a"}); err != nil || len(got) != 2 {
		t.Errorf("tekilleştirme: %v %v", got, err)
	}
	// çerezsiz istek reddedilir
	h := a.guard(a.batchHandler)
	req := httptest.NewRequest(http.MethodGet, "/api/batch", nil)
	req.Host = "127.0.0.1:9999"
	rec := httptest.NewRecorder()
	h(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("çerezsiz: %d", rec.Code)
	}
}

func addBatchServers(t *testing.T, a *App, names ...string) {
	t.Helper()
	for _, n := range names {
		d := filepath.Join(a.serversDir, n)
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(d, "server.env"), []byte("IP=10.0.0.1\nUSER=root\nPORT=22\n"), 0o600)
	}
}

func TestBatchParallelRunsConcurrentlyAndQueues(t *testing.T) {
	needScript(t)
	a := batchApp(t)
	addBatchServers(t, a, "s4")
	fakeJob(t, `sleep 1.2; exit 0`)
	start := time.Now()
	b, _, err := a.startBatch("demo", "durum", []string{"s1", "s2", "s3", "s4"}, false, 2)
	if err != nil {
		t.Fatal(err)
	}
	if b.Parallel != 2 {
		t.Fatalf("parallel 2 olmalı: %d", b.Parallel)
	}
	maxRun, sawQueued := 0, false
	for {
		sn := a.batchSnapshot()
		run, pend := 0, 0
		for _, it := range sn.Items {
			switch it.State {
			case "running":
				run++
			case "pending":
				pend++
			}
		}
		if run > maxRun {
			maxRun = run
		}
		if run == 2 && pend > 0 {
			sawQueued = true // fazlası sırada bekliyor
		}
		if sn.Done {
			break
		}
		if time.Since(start) > 15*time.Second {
			t.Fatal("zaman aşımı")
		}
		time.Sleep(30 * time.Millisecond)
	}
	if maxRun != 2 {
		t.Errorf("aynı anda tam 2 çalışmalı, en çok görülen %d", maxRun)
	}
	if !sawQueued {
		t.Error("2 çalışırken diğerleri 'pending' (kuyrukta) görünmeli")
	}
	if got := states(a.batchSnapshot()); got != "s1=ok s2=ok s3=ok s4=ok" {
		t.Errorf("hepsi tamamlanmalı: %s", got)
	}
	// 4 iş × 1,2 sn sıralı ≥ 4,8 sn; 2'li paralel ≈ 2,4 sn
	if el := time.Since(start); el > 4*time.Second {
		t.Errorf("paralel çalışmadı: %v", el)
	}
}

func TestBatchParallelClampedToMaxJobs(t *testing.T) {
	a := batchApp(t)
	a.maxJobsN.Store(2)
	// salt okunur olmayan eylemle başlatma reddedilir ama parallel sınırı startBatch'te uygulanır; geçerli eylemle dene
	fakeJob(t, `exit 0`)
	b, _, err := a.startBatch("demo", "durum", []string{"s1", "s2", "s3"}, false, 9)
	if err != nil {
		t.Fatal(err)
	}
	if b.Parallel != 2 {
		t.Errorf("parallel Ayarlar sınırına (2) kırpılmalı: %d", b.Parallel)
	}
	waitBatch(t, a)
	b2, _, err := a.startBatch("demo", "durum", []string{"s1"}, false, 0)
	if err != nil || b2.Parallel != 1 {
		t.Errorf("parallel<1 için 1 olmalı: %v %v", b2, err)
	}
	waitBatch(t, a)
}

func TestBatchParallelStopOnFail(t *testing.T) {
	needScript(t)
	a := batchApp(t)
	addBatchServers(t, a, "s4")
	fakeJob(t, `[ "$s" = s1 ] && exit 2; sleep 1; exit 0`)
	if _, _, err := a.startBatch("demo", "durum", []string{"s1", "s2", "s3", "s4"}, true, 2); err != nil {
		t.Fatal(err)
	}
	got := states(waitBatch(t, a))
	if got != "s1=fail s2=ok s3=cancelled s4=cancelled" {
		t.Errorf("ilk hatada kuyruktakiler iptal olmalı, çalışan biten bitmeli: %s", got)
	}
}

func TestBatchParallelCancel(t *testing.T) {
	needScript(t)
	a := batchApp(t)
	addBatchServers(t, a, "s4")
	fakeJob(t, `echo basladi; sleep 60`)
	if _, _, err := a.startBatch("demo", "durum", []string{"s1", "s2", "s3", "s4"}, false, 2); err != nil {
		t.Fatal(err)
	}
	end := time.Now().Add(5 * time.Second)
	for time.Now().Before(end) {
		sn := a.batchSnapshot()
		if sn.Items[0].State == "running" && sn.Items[1].State == "running" {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	rec := httptest.NewRecorder()
	a.batchCancelHandler(rec, httptest.NewRequest(http.MethodPost, "/api/batch/cancel", nil))
	got := states(waitBatch(t, a))
	if got != "s1=cancelled s2=cancelled s3=cancelled s4=cancelled" {
		t.Errorf("iptalde çalışan ve sıradakiler iptal olmalı: %s", got)
	}
}

// Satırdaki neden: eylem hiç başlamadıysa ve sebep değişmiş sunucu anahtarıysa bu yazılır; başlamış eylemin çıktısına bakılmaz.
func TestBatchReasonChangedHostKey(t *testing.T) {
	needScript(t)
	a := batchApp(t)
	fakeJob(t, `case $s in s1) echo "`+sshsession.HostKeyChangedTitle+`"; exit 190 ;; s2) echo "`+sshsession.HostKeyChangedTitle+`"; exit 2 ;; esac; exit 190`)
	if _, _, err := a.startBatch("demo", "durum", []string{"s1", "s2", "s3"}, false, 1); err != nil {
		t.Fatal(err)
	}
	b := waitBatch(t, a)
	if got := states(b); got != "s1=fail s2=fail s3=fail" {
		t.Fatal(got)
	}
	if !strings.Contains(b.Items[0].Reason, "SSH anahtarı değişmiş") || b.Items[1].Reason != "çıkış kodu 2" || b.Items[2].Reason != "çıkış kodu 190" {
		t.Fatalf("%q %q %q", b.Items[0].Reason, b.Items[1].Reason, b.Items[2].Reason)
	}
}
