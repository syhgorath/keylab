package main

import (
	"testing"
	"time"
)

func TestRollbackInfo(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	type run struct {
		id, result string
		ago        int // sn
		keys       map[string]string
	}
	mk := func(runs ...run) []ActionInfo {
		chg := []string{"changes-config"}
		out := []ActionInfo{{ID: "rollback_status", OutKeys: []string{"armed", "remaining_seconds"}}, {ID: "rollback_disarm", Effects: chg}, {ID: "rollback_now", Effects: chg},
			{ID: "apply", Effects: chg, Requires: []string{"preview"}}, {ID: "ikili", Effects: chg, Requires: []string{"o"}, OutKeys: []string{"pending", "remaining_seconds"}},
			{ID: "onay", Effects: chg, Fresh: true, OutKeys: []string{"pending"}}, {ID: "durum", OutKeys: []string{"pending"}}, {ID: "kayit", Effects: chg}}
		for _, r := range runs {
			for i := range out {
				if out[i].ID == r.id {
					out[i].LastTime, out[i].LastResult, out[i].Keys = now.Add(-time.Duration(r.ago)*time.Second).Format(time.RFC3339), r.result, r.keys
				}
			}
		}
		return out
	}
	armed := map[string]string{"armed": "yes", "remaining_seconds": "200"}
	pend := map[string]string{"pending": "yes", "remaining_seconds": "600"}
	done := map[string]string{"pending": "no"}
	for name, c := range map[string]struct {
		runs    []run
		left    int // beklenen kalan sn; 0 = şerit yok
		confirm string
		maybe   bool
	}{
		"hiç koşu yok":                      {},
		"sayaç okundu":                      {[]run{{"rollback_status", "ok", 50, armed}}, 150, "rollback_disarm", false},
		"okunan sayaç doldu":                {[]run{{"rollback_status", "ok", 201, armed}}, 0, "", false},
		"kalan süre bilinmiyor":             {[]run{{"rollback_status", "ok", 60, map[string]string{"armed": "yes", "remaining_seconds": "unknown"}}}, 540, "", true},
		"okuma başarısız, eski değer sayma": {[]run{{"rollback_status", "fail", 50, armed}}, 0, "", false},
		"2FA onay bekliyor":                 {[]run{{"ikili", "ok", 100, pend}}, 500, "onay", false},
		"2FA onaylandı":                     {[]run{{"ikili", "ok", 100, pend}, {"onay", "ok", 40, done}}, 0, "", false},
		"2FA onayı reddedildi":              {[]run{{"ikili", "ok", 100, pend}, {"onay", "fail", 40, nil}}, 500, "onay", false},
		"kart durumu sayacı bilmez":         {[]run{{"ikili", "ok", 100, pend}, {"durum", "ok", 40, done}}, 500, "onay", false},
		"geri alındı":                       {[]run{{"ikili", "ok", 100, pend}, {"rollback_now", "ok", 40, nil}}, 0, "", false},
		"geri alma başarısız":               {[]run{{"ikili", "ok", 100, pend}, {"rollback_now", "fail", 40, nil}}, 500, "onay", false},
		"uygulama yarıda kaldı":             {[]run{{"apply", "fail", 100, nil}}, 500, "", true},
		"yarıda kaldı, sonra okundu":        {[]run{{"apply", "fail", 100, nil}, {"rollback_status", "ok", 10, map[string]string{"armed": "no"}}}, 0, "", false},
		"uygulama tamam":                    {[]run{{"apply", "ok", 100, nil}}, 0, "", false},
		"sayaçsız adım başarısız":           {[]run{{"kayit", "fail", 100, nil}}, 0, "", false},
	} {
		r := rollbackInfo(mk(c.runs...), now)
		if (r == nil) != (c.left == 0) {
			t.Errorf("%s: %+v", name, r)
			continue
		}
		if r == nil {
			continue
		}
		until, _ := time.Parse(time.RFC3339, r.Until)
		if int(until.Sub(now).Seconds()) != c.left || r.Confirm != c.confirm || r.Maybe != c.maybe || r.Now != "rollback_now" || r.Read != "rollback_status" {
			t.Errorf("%s: %+v (kalan %v)", name, r, until.Sub(now))
		}
	}
	if r := rollbackInfo(mk(run{"rollback_status", "ok", 50, armed})[:2], now); r != nil {
		t.Errorf("geri alma eylemi olmayan pakette şerit olmaz: %+v", r)
	}
}

// Karta bağlı ama önizlemeden sonra soran eylem, listede "Önizle ve uygula" düğmesini korur; sormayan yitirir.
func TestAskAfterKeepsReviewButton(t *testing.T) {
	for ask, want := range map[string]bool{"true": true, "false": false} {
		comp := t.TempDir()
		writePkg(t, comp, "demo", "0.1.0", `{"id":"demo","version":"0.1.0","runner":"ansible","actions":{"preview":{"effects":[],"confirm":"none"},
		 "apply":{"effects":["changes-config"],"requires":["preview"],"confirm":"yes-no","ask_after_preview":`+ask+`}},
		 "vars":[{"name":"demo_x","type":"string","default":""}],"settings":[{"id":"x","label":"X","var":"demo_x","apply_via":["apply"]}]}`)
		a := &App{serversDir: t.TempDir(), compDir: comp, stateDir: t.TempDir()}
		for _, x := range a.packageInfos(Server{Name: "web1"})[0].Actions {
			if x.ID == "apply" && (x.Review != want || x.AskAfter != want) {
				t.Errorf("ask=%s: %+v", ask, x)
			}
		}
	}
}
