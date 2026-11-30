//go:build !windows

package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Terminal eylemi: arka plan işi olamaz, görev terminalinde açılır ve çıktısı bitince bellekte tutulmaz; sıradan görevde tutulur.
func TestTerminalActionStaysInTerminalAndIsForgotten(t *testing.T) {
	a := batchApp(t)
	fakeJob(t, `read -r x; echo "GIZLI-$x"`)
	writePkg(t, a.compDir, "demo", "0.1.0", `{"id":"demo","version":"0.1.0","name":"Demo","description":"d",
	 "actions":{"durum":{"effects":[],"requires_sudo":false,"confirm":"none"},
	            "kayit":{"cmd":"scripts/kayit.sh","effects":[],"requires_sudo":false,"confirm":"none","terminal":true}},
	 "vars":[]}`)
	s, _ := a.findServerQuiet("s1")
	seen := 0
	for _, p := range a.packageInfosFor(s, "") {
		for _, x := range p.Actions {
			switch x.ID {
			case "kayit":
				seen++
				if !x.Live || x.Runnable || !x.Terminal || x.Review {
					t.Fatalf("terminal eylemi: %+v", x)
				}
			case "durum":
				seen++
				if x.Live || !x.Runnable {
					t.Fatalf("sıradan eylem: %+v", x)
				}
			}
		}
	}
	if seen != 2 {
		t.Fatalf("eylemler listelenmeli: %d", seen)
	}
	if _, code, err := a.startJob("s1", "demo", "kayit", "", false, "", false); err == nil || code != http.StatusConflict {
		t.Fatalf("arka plan işi olmamalı: %d %v", code, err)
	}
	for action, kept := range map[string]bool{"kayit": false, "durum": true} {
		server := map[string]string{"kayit": "s1", "durum": "s2"}[action]
		ts, code, err := a.openTask(server, "demo", action, "", 24, 80)
		if err != nil {
			t.Fatalf("%s: %d %v", action, code, err)
		}
		endTask(t, ts)
		ch, _, _, _, ok := ts.subscribe()
		if !ok {
			t.Fatal("abone olunamadı")
		}
		if _, err := ts.write([]byte("7319\n")); err != nil {
			t.Fatal(err)
		}
		waitDone(t, ts, 5*time.Second)
		live := ""
		for len(ch) > 0 {
			if ev := <-ch; ev.Kind == "data" {
				live += ev.Data
			}
		}
		if live == "" {
			t.Fatalf("%s: izleyici çıktıyı canlı almalı", action)
		}
		ts.unsubscribe(ch)
		if got := taskOutput(ts) != ""; got != kept {
			t.Fatalf("%s: bellekte çıktı kalması %v olmalıydı: %q", action, kept, taskOutput(ts))
		}
	}
	// hiç izleyici bağlanmadan biten adımın çıktısı ilk bağlanana bir kez verilir
	ts, _, err := a.openTask("s3", "demo", "kayit", "", 24, 80)
	if err != nil {
		t.Fatal(err)
	}
	endTask(t, ts)
	ts.write([]byte("1\n"))
	waitDone(t, ts, 5*time.Second)
	_, first, _, _, _ := ts.subscribe()
	_, second, _, _, _ := ts.subscribe()
	if len(first) == 0 || len(second) != 0 {
		t.Fatalf("bir kez verilmeli: %d %d", len(first), len(second))
	}
}

// Yeni giriş isteyen adım: arka planda olmaz; terminalde, önceden ortak oturum İSTENMEDEN açılır (yoksa kod iki kez sorulurdu).
func TestFreshLoginActionGates(t *testing.T) {
	a := batchApp(t)
	fakeJob(t, `echo calisti`)
	sessionDir(t)
	os.WriteFile(filepath.Join(a.serversDir, "s1", "server.env"), []byte("IP=10.0.0.1\nUSER=root\nPORT=22\nTWOFA=yes\n"), 0o600)
	writePkg(t, a.compDir, "demo", "0.1.0", `{"id":"demo","version":"0.1.0","name":"Demo","description":"d",
	 "actions":{"durum":{"effects":[],"requires_sudo":false,"confirm":"none"},
	            "onayla":{"effects":[],"requires_sudo":false,"confirm":"none","fresh_login":true}},
	 "vars":[]}`)
	s, _ := a.findServerQuiet("s1")
	found := false
	for _, p := range a.packageInfosFor(s, "") {
		for _, x := range p.Actions {
			if x.ID == "onayla" {
				found = true
				if !x.Fresh || x.Live || x.Runnable || !x.Terminal || x.Review {
					t.Fatalf("yeni giriş eylemi: %+v", x)
				}
			}
		}
	}
	if !found {
		t.Fatal("eylem listelenmeli")
	}
	if _, code, err := a.startJob("s1", "demo", "onayla", "", false, "", false); err == nil || code != http.StatusConflict || !strings.Contains(err.Error(), "terminalde") {
		t.Fatalf("arka plan işi olmamalı: %d %v", code, err)
	}
	if _, code, err := a.openTask("s1", "demo", "durum", "", 24, 80); err == nil || code != http.StatusPreconditionRequired {
		t.Fatalf("sıradan eylem oturum istemeli: %d %v", code, err)
	}
	ts, code, err := a.openTask("s1", "demo", "onayla", "", 24, 80)
	if err != nil {
		t.Fatalf("oturum istenmeden açılmalı: %d %v", code, err)
	}
	endTask(t, ts)
	waitDone(t, ts, 5*time.Second)
	if ts.secret {
		t.Fatal("yeni giriş adımının çıktısı saklanır")
	}
}
