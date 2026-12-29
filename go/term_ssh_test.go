//go:build !windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"keylab/internal/platform"
	"keylab/internal/sshsession"
)

func TestIsTerminalOnPTY(t *testing.T) {
	ptmx, name, err := openPTY()
	if err != nil {
		t.Skip("pty açılamadı:", err)
	}
	defer ptmx.Close()
	slave, err := openSlaveTTY(name)
	if err != nil {
		t.Skip("slave açılamadı:", err)
	}
	defer slave.Close()
	if !platform.IsTerminal(slave) {
		t.Error("pty slave ucu terminal sayılmadı")
	}
	null, _ := os.Open(os.DevNull)
	defer null.Close()
	if platform.IsTerminal(null) {
		t.Error("/dev/null terminal sayıldı")
	}
}

func TestTermSSHFlow(t *testing.T) {
	mk := func(codes []int, took time.Duration) (func() (int, time.Duration), *int) {
		n := 0
		return func() (int, time.Duration) {
			c := codes[min(n, len(codes)-1)]
			n++
			return c, took
		}, &n
	}
	for _, c := range []struct {
		name       string
		codes      []int
		took       time.Duration
		change     bool   // yoklama değişmiş anahtar bulur mu
		answer     string // kullanıcının cevabı
		wantCode   int
		wantRuns   int
		wantDetect int
		wantGone   bool
	}{
		{"başarılı çıkış: yoklama yok", []int{0}, time.Second, true, "e\n", 0, 1, 0, false},
		{"başka çıkış kodu: yoklama yok", []int{1}, time.Second, true, "e\n", 1, 1, 0, false},
		{"Ctrl-C benzeri çıkış: yoklama yok", []int{130}, time.Second, true, "e\n", 130, 1, 0, false},
		{"uzun oturumun kopması (255): yoklama yok", []int{255}, termQuickExit, true, "e\n", 255, 1, 0, false},
		{"hızlı 255, sebep anahtar değil", []int{255}, time.Second, false, "e\n", 255, 1, 1, false},
		{"hızlı 255, anahtar değişmiş, cevap hayır", []int{255}, time.Second, true, "h\n", 255, 1, 1, false},
		{"hızlı 255, anahtar değişmiş, cevap boş", []int{255}, time.Second, true, "", 255, 1, 1, false},
		{"hızlı 255, anahtar değişmiş, evet, yeniden bağlanır", []int{255, 0}, time.Second, true, "e\n", 0, 2, 1, true},
		{"evet ama yine 255: döngü YOK", []int{255, 255}, time.Second, true, "e\n", 255, 2, 1, true},
		{"evet, ikinci deneme farklı kodla biter", []int{255, 7}, time.Second, true, "E\n", 7, 2, 1, true},
	} {
		w := newHKWorld(t)
		run, runs := mk(c.codes, c.took)
		detects := 0
		detect := func() *sshsession.HostKeyChange {
			detects++
			if c.change {
				return w.ch
			}
			return nil
		}
		h, _ := hkIO(c.answer, true)
		got := termSSHFlow(run, detect, h, w.known)
		gone := len(sshsession.StoredFingerprints(w.file, "10.1.10.187")) == 0
		if got != c.wantCode || *runs != c.wantRuns || detects != c.wantDetect || gone != c.wantGone {
			t.Errorf("%s: kod=%d (bekl. %d) çalıştırma=%d (bekl. %d) yoklama=%d (bekl. %d) silindi=%v (bekl. %v)",
				c.name, got, c.wantCode, *runs, c.wantRuns, detects, c.wantDetect, gone, c.wantGone)
		}
	}
}

// Gerçek sarmalayıcı süreci (test ikilisi yeniden çalıştırılır): sahte ssh ile çıkış kodu aktarımı, argümanların aynen geçmesi,
// hızlı 255'te yoklama (BatchMode) ve terminal olmayan girdide HİÇBİR ŞEYİN silinmemesi.
func TestTermSSHWrapperProcess(t *testing.T) {
	hkKeygen(t)
	bin, log := t.TempDir(), filepath.Join(t.TempDir(), "args.log")
	probeOut := filepath.Join(t.TempDir(), "probe.txt")
	script := "#!/bin/sh\nfor a in \"$@\"; do [ \"$a\" = \"BatchMode=yes\" ] && { echo \"PROBE $*\" >> \"$FAKE_LOG\"; cat \"$FAKE_PROBE_OUT\" >&2; exit 255; }; done\n[ \"$FAKE_EXIT\" = kill ] && kill -9 $$\necho \"RUN $*\" >> \"$FAKE_LOG\"\nexit ${FAKE_EXIT:-0}\n"
	os.WriteFile(filepath.Join(bin, "ssh"), []byte(script), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("FAKE_LOG", log)
	t.Setenv("FAKE_PROBE_OUT", probeOut)

	oldLine, _ := hkKey(t)
	kh := filepath.Join(t.TempDir(), "known_hosts")
	os.WriteFile(kh, []byte("10.1.10.187 "+oldLine+"\n"), 0o600)
	warn := "@    WARNING: REMOTE HOST IDENTIFICATION HAS CHANGED!     @\nThe fingerprint for the ED25519 key sent by the remote host is\nSHA256:+kgvXFhH0hdpVLUQhIONkSVLYUhaWKFtYx9A+gSh84M.\nOffending ED25519 key in " + kh + ":1\nHost key verification failed.\n"
	os.WriteFile(probeOut, []byte(warn), 0o600)

	runWrapper := func(exit string, extra ...string) (code int, out string, logged string) {
		os.Remove(log)
		args := append([]string{"term-ssh", "-user", "admin", "-host", "10.1.10.187", "-port", "22", "-known", kh}, extra...)
		args = append(args, "--", "-tt", "-p", "22", "admin@10.1.10.187")
		cmd := exec.Command(os.Args[0], args...)
		cmd.Env = append(os.Environ(), "FAKE_EXIT="+exit)
		b, err := cmd.CombinedOutput()
		code = 0
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		}
		l, _ := os.ReadFile(log)
		return code, string(b), string(l)
	}
	// çıkış kodu aynen aktarılır, ssh argümanları aynen geçer, yoklama yapılmaz
	if code, _, logged := runWrapper("0"); code != 0 || !strings.Contains(logged, "RUN -tt -p 22 admin@10.1.10.187") || strings.Contains(logged, "PROBE") {
		t.Errorf("başarılı: kod=%d günlük=%q", code, logged)
	}
	if code, _, logged := runWrapper("7"); code != 7 || strings.Contains(logged, "PROBE") {
		t.Errorf("çıkış kodu 7: kod=%d günlük=%q", code, logged)
	}
	// hızlı 255: yoklama yapılır, uyarı gösterilir; girdi terminal olmadığı için SİLİNMEZ ve yeniden denenmez
	code, out, logged := runWrapper("255", "-key", "/anahtar/yolu")
	if code != 255 || strings.Count(logged, "RUN") != 1 || strings.Count(logged, "PROBE") != 1 {
		t.Errorf("255: kod=%d günlük=%q", code, logged)
	}
	// yoklama hedefe ve kayıt dosyasına bakar, anahtarı ve kimlik doğrulamasız etkileşimsiz seçenekleri taşır
	for _, want := range []string{"BatchMode=yes", "StrictHostKeyChecking=yes", "PreferredAuthentications=none", "UserKnownHostsFile=" + kh, "-i /anahtar/yolu", "-p 22 admin@10.1.10.187 true"} {
		if !strings.Contains(logged, want) {
			t.Errorf("yoklama argümanlarında %q yok: %q", want, logged)
		}
	}
	// boşluklu kayıt yolu yoklamaya tırnaklı gider (yoksa ssh iki dosya sayar)
	{
		os.Remove(log)
		cmd := exec.Command(os.Args[0], "term-ssh", "-user", "admin", "-host", "10.1.10.187", "-known", "/USB DISK/kh", "--", "-tt", "admin@10.1.10.187")
		cmd.Env = append(os.Environ(), "FAKE_EXIT=255")
		cmd.CombinedOutput()
		if l, _ := os.ReadFile(log); !strings.Contains(string(l), `-o UserKnownHostsFile="/USB DISK/kh" `) {
			t.Errorf("boşluklu -known tırnaklanmadı: %q", l)
		}
	}
	// sinyalle öldürülen ssh: kod 1, yoklama YOK (uygulama terminali kapatırken fazladan bağlantı denenmemeli)
	if code, _, logged := runWrapper("kill"); code != 1 || strings.Contains(logged, "PROBE") {
		t.Errorf("sinyalle ölme: kod=%d günlük=%q", code, logged)
	}
	// -port verilmezse 22 varsayılır (yoklama -p 22 ile yapılır)
	{
		os.Remove(log)
		cmd := exec.Command(os.Args[0], "term-ssh", "-user", "admin", "-host", "10.1.10.187", "-known", kh, "--", "-tt", "admin@10.1.10.187")
		cmd.Env = append(os.Environ(), "FAKE_EXIT=255")
		cmd.CombinedOutput()
		if l, _ := os.ReadFile(log); !strings.Contains(string(l), "-p 22 admin@10.1.10.187 true") {
			t.Errorf("varsayılan port 22 olmalı: %q", l)
		}
	}
	// ssh bulunamıyor: 127 ve açıklama
	{
		os.Remove(log)
		cmd := exec.Command(os.Args[0], "term-ssh", "-user", "admin", "-host", "10.1.10.187", "-port", "22", "--", "-tt", "admin@10.1.10.187")
		cmd.Env = []string{"PATH=" + t.TempDir()}
		b, err := cmd.CombinedOutput()
		if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 127 || !strings.Contains(string(b), "ssh çalıştırılamadı") {
			t.Errorf("ssh yok: %v %s", err, b)
		}
	}
	for _, want := range []string{"SSH anahtarı değişmiş", "+kgvXFhH0hdpVLUQhIONkSVLYUhaWKFtYx9A+gSh84M", "terminal değil", "ssh-keygen -R"} {
		if !strings.Contains(out, want) {
			t.Errorf("çıktıda %q yok:\n%s", want, out)
		}
	}
	if len(sshsession.StoredFingerprints(kh, "10.1.10.187")) != 1 {
		t.Error("terminal olmadan kayıt silindi")
	}
	// geçersiz hedef ve eksik argüman: kullanım hatası (2), ssh hiç çalışmaz
	os.Remove(log)
	for _, args := range [][]string{
		{"term-ssh"},
		{"term-ssh", "-user", "admin", "-host", "10.1.10.187", "-port", "22"},                   // ssh argümanı yok
		{"term-ssh", "-user", "ad min", "-host", "10.1.10.187", "-port", "22", "--", "-tt"},     // geçersiz kullanıcı
		{"term-ssh", "-user", "admin", "-host", "-oProxyCommand=x", "-port", "22", "--", "-tt"}, // seçenek gibi ana makine
		{"term-ssh", "-user", "admin", "-host", "10.1.10.187", "-port", "99999", "--", "-tt"},   // geçersiz port
	} {
		if out, err := exec.Command(os.Args[0], args...).CombinedOutput(); err == nil {
			t.Errorf("%v: hata beklenirdi: %s", args, out)
		} else if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 2 {
			t.Errorf("%v: çıkış kodu 2 beklenirdi: %v", args, err)
		}
	}
	if l, _ := os.ReadFile(log); strings.Contains(string(l), "RUN") {
		t.Errorf("geçersiz girdide ssh çalıştı: %q", l)
	}
}

// openTerm, ssh'ı doğrudan değil term-ssh sarmalayıcısıyla başlatır ve ssh argümanlarını (anahtar, known_hosts dahil) aynen taşır.
func TestOpenTermUsesTermSSHWrapper(t *testing.T) {
	bin, log := t.TempDir(), filepath.Join(t.TempDir(), "args.log")
	os.WriteFile(filepath.Join(bin, "ssh"), []byte("#!/bin/bash\necho \"$*\" >> \""+log+"\"\nsleep 0.2\n"), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	srvs := t.TempDir()
	os.MkdirAll(filepath.Join(srvs, "kvm"), 0o700)
	keyFile := filepath.Join(srvs, "kvm", "id_ed25519_kvm")
	os.WriteFile(keyFile, []byte("x"), 0o600)
	os.WriteFile(filepath.Join(srvs, "kvm", "server.env"), []byte("IP=192.0.2.10\nUSER=admin\nPORT=2222\n"), 0o600)
	a := &App{serversDir: srvs, compDir: filepath.Join(t.TempDir(), "components"), stateDir: t.TempDir(), jobs: map[string]*Job{}, up: map[string]bool{}}
	kh := filepath.Join(t.TempDir(), "state", "known_hosts")
	t.Setenv("KEYLAB_KNOWN_HOSTS", kh)
	ts, code, err := a.openTerm("kvm", 24, 80)
	if err != nil {
		t.Fatalf("açılamadı (%d): %v", code, err)
	}
	waitDone(t, ts, 5*time.Second)
	args := strings.Join(ts.cmd.Args[1:], " ")
	for _, want := range []string{"term-ssh -server kvm -audit " + filepath.Join(a.stateDir, "terminal-audit.log") + " -user admin -host 192.0.2.10 -port 2222 -key " + keyFile + " -known " + kh + " -- -tt -o ServerAliveInterval=30 -o UserKnownHostsFile=" + kh + " -i " + keyFile + " -p 2222 admin@192.0.2.10"} {
		if !strings.Contains(args, want) {
			t.Errorf("sarmalayıcı argümanları yanlış:\n got %s\nwant %s", args, want)
		}
	}
	got, _ := os.ReadFile(log)
	if g := strings.TrimSpace(string(got)); g != "-tt -o ServerAliveInterval=30 -o UserKnownHostsFile="+kh+" -i "+keyFile+" -p 2222 admin@192.0.2.10" {
		t.Errorf("ssh'a giden argümanlar değişti: %q", g)
	}
	// boşluklu yol: sarmalayıcı dosya yolunu TIRNAKSIZ alır (tırnağı ssh seçeneğini kurarken kendisi ekler)
	kh = filepath.Join(t.TempDir(), "USB DISK", "known_hosts")
	t.Setenv("KEYLAB_KNOWN_HOSTS", kh)
	ts, code, err = a.openTerm("kvm", 24, 80)
	if err != nil {
		t.Fatalf("açılamadı (%d): %v", code, err)
	}
	waitDone(t, ts, 5*time.Second)
	if i := slices.Index(ts.cmd.Args, "-known"); i < 0 || ts.cmd.Args[i+1] != kh {
		t.Errorf("boşluklu yolda -known yanlış: %q", ts.cmd.Args)
	}
}

// Gerçek pty'de (kullanıcının gördüğü gibi): değişmiş anahtar uyarısı → [e/H] sorusu → cevap → silme → yeniden bağlanma.
func TestTermSSHWrapperInteractiveOnPTY(t *testing.T) {
	hkKeygen(t)
	bin, log := t.TempDir(), filepath.Join(t.TempDir(), "args.log")
	kh := filepath.Join(t.TempDir(), "known_hosts")
	probeOut := filepath.Join(t.TempDir(), "probe.txt")
	// sahte ssh (yollar betiğe gömülür: termEnv ortamı süzer): kayıt dosyada durdukça reddeder (255) ve yoklamada uyarıyı basar; kayıt silinince bağlanır (0)
	script := "#!/bin/sh\nKH='" + kh + "'; LOG='" + log + "'; PO='" + probeOut + "'\n" +
		"grep -q '^10.1.10.187 ' \"$KH\" && stale=1 || stale=0\n" +
		"for a in \"$@\"; do [ \"$a\" = \"BatchMode=yes\" ] && { echo PROBE >> \"$LOG\"; [ $stale = 1 ] && cat \"$PO\" >&2; exit 255; }; done\n" +
		"echo RUN >> \"$LOG\"\n[ $stale = 1 ] && exit 255\necho BAGLANDI\nexit 0\n"
	os.WriteFile(filepath.Join(bin, "ssh"), []byte(script), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))

	run := func(answer string) (ring string, entryLeft bool, runs int) {
		oldLine, _ := hkKey(t)
		os.WriteFile(kh, []byte("10.1.10.187 "+oldLine+"\n"), 0o600)
		os.Remove(log)
		os.WriteFile(probeOut, []byte("@    WARNING: REMOTE HOST IDENTIFICATION HAS CHANGED!     @\nThe fingerprint for the ED25519 key sent by the remote host is\nSHA256:+kgvXFhH0hdpVLUQhIONkSVLYUhaWKFtYx9A+gSh84M.\nOffending ED25519 key in "+kh+":1\nHost key verification failed.\n"), 0o600)
		args := []string{"term-ssh", "-user", "admin", "-host", "10.1.10.187", "-port", "22", "-known", kh, "--", "-tt", "-p", "22", "admin@10.1.10.187"}
		ts, err := startTermProcess(selfExe(), args, t.TempDir(), termEnv(), 24, 80)
		if err != nil {
			t.Fatal(err)
		}
		ts.Server = "test"
		go ts.readLoop()
		go ts.waitLoop(nil)
		defer ts.kill()
		get := func() string { ts.mu.Lock(); defer ts.mu.Unlock(); return string(ts.ring) }
		for i := 0; i < 250 && !strings.Contains(get(), "[e/H]"); i++ {
			time.Sleep(20 * time.Millisecond)
		}
		if !strings.Contains(get(), "[e/H]") {
			t.Fatalf("soru gelmedi:\n%s", get())
		}
		if ok, err := ts.write([]byte(answer)); !ok || err != nil {
			t.Fatalf("cevap yazılamadı: %v %v", ok, err)
		}
		waitDone(t, ts, 8*time.Second)
		time.Sleep(100 * time.Millisecond)
		l, _ := os.ReadFile(log)
		return get(), len(sshsession.StoredFingerprints(kh, "10.1.10.187")) > 0, strings.Count(string(l), "RUN")
	}

	// evet: eski kayıt silinir, ssh yeniden çalışır ve bağlanır
	ring, left, runs := run("e\n")
	for _, want := range []string{"SSH anahtarı değişmiş", "+kgvXFhH0hdpVLUQhIONkSVLYUhaWKFtYx9A+gSh84M", "Eski kayıt silindi", "BAGLANDI"} {
		if !strings.Contains(ring, want) {
			t.Errorf("evet: çıktıda %q yok:\n%s", want, ring)
		}
	}
	if left || runs != 2 {
		t.Errorf("evet: kayıt kaldı=%v, ssh çalışma=%d (kayıt silinmeli, 2 çalışma)", left, runs)
	}
	// hayır (Enter): hiçbir şey silinmez, yeniden denenmez
	ring, left, runs = run("\n")
	if !left || runs != 1 || strings.Contains(ring, "BAGLANDI") || !strings.Contains(ring, "Silinmedi") {
		t.Errorf("hayır: kayıt kaldı=%v, ssh çalışma=%d\n%s", left, runs, ring)
	}
}
