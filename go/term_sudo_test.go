//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSudoPrompt(t *testing.T) {
	for in, want := range map[string]bool{
		"$ sudo ls\r\n[sudo] password for ayse: ":                  true, // sudo
		"\x1b[?2004l\r[sudo: authenticate] Password: ":             true, // sudo-rs (Ubuntu 26.04)
		"x\n[sudo] ayse için parola: ":                             true,
		"x\n[sudo] Passwort für ayse: ":                            true,
		"x\n\x1b[1m[sudo] password for ayse:\x1b[0m ":              true,
		"Sorry, try again.\r\n[sudo] password for ayse: ":          true,
		"[sudo] password for root: ":                               false, // başka kullanıcı
		"[sudo] password for ayse2: ":                              false,
		"[sudo] password for ayse: \r\n":                           false, // yanıtlandı
		"[sudo: authenticate] Password: ***":                       false, // yazılıyor
		"echo [sudo] password for ayse: ":                          false,
		"ayse@10.0.0.5's password: ":                               false,
		"Password: ":                                               false,
		"[sudo] password for ayse: x: ":                            false,
		strings.Repeat("a", 9000) + "\n[sudo] password for ayse: ": true,
		"$ sudo ls\r\n\x1b[?2004l\r\x1b]3008;start=34e5;type=command;user=ayse;cwd=/home/ayse\x1b\\[sudo: authenticate] Password: ": true, // Ubuntu 26.04 bash
		"\x1b]0;ayse@web1: ~\x07[sudo] password for ayse: ":                                                                         true,
		"": false,
	} {
		if got := sudoPrompt([]byte(in), "ayse"); got != want {
			t.Errorf("%q: %v", in[max(0, len(in)-60):], got)
		}
	}
	if sudoPrompt([]byte("[sudo] password for : "), "") {
		t.Error("kullanıcısız eşleşmemeli")
	}
}

func waitAsk(t *testing.T, ts *TermSession, want bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		ts.mu.Lock()
		got := ts.sudoAsk
		ts.mu.Unlock()
		if got == want {
			return
		}
	}
	t.Fatalf("istem durumu %v olmadı", want)
}

// Parola yalnız istem ekrandayken, istem başına bir kez, düğmeyle gider; yanıta ve denetim kaydına yazılmaz.
func TestTermSudoSendsSavedPasswordOnce(t *testing.T) {
	a, f, dir := secretTaskFx(t)
	out := filepath.Join(t.TempDir(), "gelen")
	ask := `printf '[sudo] password for ayse: '; read -r x; echo; echo "$x" >> ` + out + `; `
	ts := startTest(t, nil, `stty -echo; read -r basla; `+ask+`echo 'Sorry, try again.'; `+ask+ask+`stty echo; echo BITTI; read -r y; echo "kabuk:$y"`)
	defer ts.kill()
	ts.Server = "web1"
	ts.mu.Lock()
	ts.sudoUser = "ayse"
	ts.mu.Unlock()
	a.tmu.Lock()
	a.terms = map[string]*TermSession{ts.ID: ts}
	a.tmu.Unlock()
	send := func() (int, string) {
		r := termPost(a.termSudoHandler, `{"id":"`+ts.ID+`"}`)
		if strings.Contains(r.Body.String(), kanaryaSudo) {
			t.Fatal("yanıtta parola")
		}
		return r.Code, r.Body.String()
	}
	f.m.setSudo("web1", kanaryaSudo)
	if c, b := send(); c != 409 || !strings.Contains(b, "sormuyor") {
		t.Fatalf("istem yokken: %d %s", c, b)
	}
	ch, _, _, _, _ := ts.subscribe()
	ts.write([]byte("\n"))
	waitAsk(t, ts, true)
	for ev := range ch {
		if ev.Kind == "sudo" {
			if ev.Data != "1" {
				t.Fatalf("olay %+v", ev)
			}
			break
		}
	}
	f.m.removeSudo("web1")
	if c, b := send(); c != 409 || !strings.Contains(b, "kasada yok") {
		t.Fatalf("kasada yokken: %d %s", c, b)
	}
	f.m.setSudo("web1", kanaryaSudo)
	if c, b := send(); c != 200 {
		t.Fatalf("%d %s", c, b)
	}
	waitRing(t, ts, "Sorry")
	waitAsk(t, ts, true) // yanlış parola: yeniden sorulunca yeniden gönderilebilir
	if c, _ := send(); c != 200 {
		t.Fatal(c)
	}
	waitAsk(t, ts, true)
	ts.write([]byte("elle")) // elle yazılmaya başlandı
	if c, _ := send(); c != 409 {
		t.Fatalf("yazılanın ardına eklendi: %d", c)
	}
	ts.write([]byte("\n"))
	waitRing(t, ts, "BITTI")
	if c, _ := send(); c != 409 {
		t.Fatalf("kabuğa düştü: %d", c)
	}
	got, _ := os.ReadFile(out)
	if string(got) != kanaryaSudo+"\n"+kanaryaSudo+"\nelle\n" {
		t.Fatalf("gelen %q", got)
	}
	log, _ := os.ReadFile(a.auditFile())
	if strings.Count(string(log), "sudo-kasadan\tweb1") != 2 || strings.Contains(string(log), kanaryaSudo) {
		t.Fatalf("denetim kaydı %q (%s)", log, dir)
	}
}

// Çift basış: ikinci istek, sudo daha yanıt vermemişken de reddedilir (parola kabuğa komut olarak düşmesin).
func TestTermSudoDoubleClick(t *testing.T) {
	ts := startTest(t, nil, `stty -echo; read -r b; printf '[sudo: authenticate] Password: '; sleep 30`)
	defer ts.kill()
	ts.mu.Lock()
	ts.sudoUser = "ayse"
	ts.mu.Unlock()
	ts.write([]byte("\n"))
	waitAsk(t, ts, true)
	var ok atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range 64 { // aynı anda gelen istekler
		wg.Go(func() {
			<-start
			if ts.sendSudo("p") == nil {
				ok.Add(1)
			}
		})
	}
	close(start)
	wg.Wait()
	if ok.Load() != 1 {
		t.Fatalf("%d kez gönderildi", ok.Load())
	}
	if err := ts.sendSudo("p"); err != errNoSudoAsk {
		t.Fatalf("ikinci basış: %v", err)
	}
}

// Paket görevlerinde (sudoUser boş) istem izlenmez; uç nokta yöntem/oturum denetimi yapar.
func TestTermSudoOnlyForSSH(t *testing.T) {
	a := &App{}
	ts := startTest(t, a, `printf '[sudo: authenticate] Password: '; echo HAZIR >&2; printf '[sudo: authenticate] Password: '; sleep 30`)
	defer ts.kill()
	waitRing(t, ts, "HAZIR")
	time.Sleep(100 * time.Millisecond)
	waitAsk(t, ts, false)
	if c := termGet(a.termSudoHandler).Code; c != 405 {
		t.Error(c)
	}
	if c := termPost(a.termSudoHandler, `{"id":"yok"}`).Code; c != 404 {
		t.Error(c)
	}
	if c := termPost(a.termSudoHandler, `{`).Code; c != 400 {
		t.Error(c)
	}
}
