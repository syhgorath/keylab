//go:build !windows

package main

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

// Kart akışı: adımlar arayüze gider; akışta terminal adımı varsa tek tık görevinin çıktısı saklanmaz.
func TestFlowCardChainTask(t *testing.T) {
	a := batchApp(t)
	pkg := `{"id":"demo","version":"0.2.0","sshpocket_api":1,"runner":"ansible","name":"Demo","description":"d",
	 "actions":{"durum":{"cmd":"x","effects":[],"outputs":{"format":"keyvalue-line","keys":["x"]}},
	   "kayit":{"cmd":"scripts/k.sh","effects":["changes-config"],"terminal":true},
	   "uygula":{"cmd":"x","effects":["changes-config"],"confirm":"yes-no"},
	   "duz":{"cmd":"x","effects":["changes-config"],"confirm":"yes-no"}},
	 "vars":[{"name":"demo_x","type":"string","default":"","group":"G","description":"x"},{"name":"demo_y","type":"string","default":"","group":"G","description":"y"}],
	 "setting_cards":[{"id":"erisim","label":"Erişim","flow":["kayit","uygula"]},{"id":"diger","label":"Diğer"}],
	 "settings":[{"id":"x","card":"erisim","label":"X","var":"demo_x","description":"d","apply_via":["uygula"],"state":{"action":"durum","key":"x"}},
	   {"id":"y","card":"diger","label":"Y","var":"demo_y","description":"d","apply_via":["duz"],"state":{"action":"durum","key":"x"}}]}`
	writePkg(t, a.compDir, "demo", "0.2.0", pkg)
	fakeJob(t, `echo calisti`)
	old := taskProgram
	taskProgram = func(string) string { return "echo" }
	t.Cleanup(func() { taskProgram = old })
	s, _ := a.findServerQuiet("s1")
	cards := map[string][]string{}
	for _, p := range a.packageInfosFor(s, "") {
		for _, c := range p.SettingCards {
			cards[c.ID] = c.Flow
		}
	}
	if !slices.Equal(cards["erisim"], []string{"kayit", "uygula"}) || cards["diger"] != nil {
		t.Fatalf("akış bilgisi: %v", cards)
	}
	for action, secret := range map[string]bool{"uygula": true, "duz": false} {
		server := map[string]string{"uygula": "s1", "duz": "s2"}[action]
		ts, code, err := a.openTaskX(true, server, "demo", action, "", "", 24, 80)
		if err != nil {
			t.Fatalf("%s: %d %v", action, code, err)
		}
		endTask(t, ts)
		waitDone(t, ts, 5*time.Second)
		ts.mu.Lock()
		got := ts.secret
		ts.mu.Unlock()
		if got != secret {
			t.Errorf("%s: saklanmama %v olmalıydı", action, secret)
		}
		if !strings.Contains(taskOutput(ts), "-chain") {
			t.Errorf("%s zincir olmalı: %q", action, taskOutput(ts))
		}
	}
}

// Ayarın kendi akışı: arayüze gider, motora -setting ile iletilir; gizlilik kararı o akışın adımlarına bakar (kartta terminal adımı olsa da).
func TestSettingFlowChainTask(t *testing.T) {
	a := batchApp(t)
	writePkg(t, a.compDir, "demo", "0.2.0", `{"id":"demo","version":"0.2.0","sshpocket_api":1,"runner":"ansible","name":"Demo","description":"d",
	 "actions":{"durum":{"cmd":"x","effects":[],"outputs":{"format":"keyvalue-line","keys":["x"]}},
	   "kayit":{"cmd":"scripts/k.sh","effects":["changes-config"],"terminal":true},"hazirla":{"cmd":"x","effects":["changes-config"],"confirm":"yes-no"},
	   "uygula":{"cmd":"x","effects":["changes-config"],"confirm":"yes-no"}},
	 "vars":[{"name":"demo_x","type":"string","default":"","group":"G","description":"x"},{"name":"demo_y","type":"string","default":"","group":"G","description":"y"}],
	 "setting_cards":[{"id":"erisim","label":"Erişim","flow":["hazirla","kayit","uygula"]}],
	 "settings":[{"id":"x","card":"erisim","label":"X","var":"demo_x","description":"d","apply_via":["uygula"],"state":{"action":"durum","key":"x"}},
	   {"id":"y","card":"erisim","label":"Y","var":"demo_y","description":"d","apply_via":["uygula"],"flow":["hazirla","uygula"],"state":{"action":"durum","key":"x"}}]}`)
	fakeJob(t, `echo calisti`)
	old := taskProgram
	taskProgram = func(string) string { return "echo" }
	t.Cleanup(func() { taskProgram = old })
	s, _ := a.findServerQuiet("s1")
	for _, p := range a.packageInfosFor(s, "") {
		for _, x := range p.Settings {
			if want := map[string][]string{"y": {"hazirla", "uygula"}}[x.ID]; !slices.Equal(x.Flow, want) {
				t.Errorf("%s akışı: %v", x.ID, x.Flow)
			}
		}
	}
	for i, c := range []struct {
		setting string
		secret  bool
	}{{"x", true}, {"y", false}} {
		ts, code, err := a.openTaskX(true, []string{"s1", "s2"}[i], "demo", "uygula", "", c.setting, 24, 80)
		if err != nil {
			t.Fatalf("%s: %d %v", c.setting, code, err)
		}
		endTask(t, ts)
		waitDone(t, ts, 5*time.Second)
		ts.mu.Lock()
		got := ts.secret
		ts.mu.Unlock()
		if got != c.secret || !strings.Contains(taskOutput(ts), "-chain -setting "+c.setting+" ") {
			t.Errorf("%s: gizli=%v %q", c.setting, got, taskOutput(ts))
		}
	}
	if _, code, err := a.openTaskX(true, "s1", "demo", "uygula", "", "yok", 24, 80); err == nil || code != http.StatusConflict || !strings.Contains(err.Error(), "o ayarın uygulama eylemi değil") {
		t.Errorf("bilinmeyen ayar: %d %v", code, err)
	}
	for _, body := range []string{`{"server":"s1","package":"demo","action":"uygula","setting":"y"}`, `{"server":"s1","package":"demo","action":"uygula","chain":true,"setting":"-x y"}`} {
		w := httptest.NewRecorder()
		a.termTaskHandler(w, httptest.NewRequest(http.MethodPost, "/api/term/task", strings.NewReader(body)))
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", body, w.Code)
		}
	}
}
