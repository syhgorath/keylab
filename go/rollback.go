package main

import (
	"slices"
	"strconv"
	"time"
)

// RollbackInfo: geri alma sayacı çalışırken (ya da çalışıyor olabilirken) sunucu sayfasının üstünde duran şerit. Yalnız kayıtlı sonuçlardan
// hesaplanır, sunucuya bağlanmaz. Paket `rollback_status`, `rollback_disarm` ve `rollback_now` eylemlerini bildirmiyorsa yoktur.
type RollbackInfo struct {
	Until   string `json:"until"`             // en geç bu anda biter (sayaç değişiklikten önce başlar, sonuç sonra yazılır); RFC3339
	Maybe   bool   `json:"maybe,omitempty"`   // yarıda kalan uygulama: sayaç çalışıyor OLABİLİR, durum okunmadı
	Confirm string `json:"confirm,omitempty"` // değişikliği onaylayan eylem
	Now     string `json:"now"`
	Read    string `json:"read"`
}

// rollbackMaybe: yarıda kalan uygulamadan sonra şeridin en çok duracağı süre.
const rollbackMaybe = 10 * time.Minute

func rollbackInfo(actions []ActionInfo, now time.Time) *RollbackInfo {
	byID := map[string]ActionInfo{}
	for _, x := range actions {
		byID[x.ID] = x
	}
	read, okR := byID["rollback_status"]
	_, okD := byID["rollback_disarm"]
	_, okN := byID["rollback_now"]
	if !okR || !okD || !okN || !slices.Contains(read.OutKeys, "armed") {
		return nil
	}
	var last time.Time
	var out *RollbackInfo
	for _, x := range actions {
		t, err := time.Parse(time.RFC3339, x.LastTime)
		if err != nil || t.Before(last) {
			continue
		}
		r, known := x.rollbackAfter(t)
		if !known {
			continue
		}
		last, out = t, r
	}
	if out == nil {
		return nil
	}
	if until, err := time.Parse(time.RFC3339, out.Until); err != nil || !until.After(now) {
		return nil
	}
	out.Read, out.Now = "rollback_status", "rollback_now"
	if out.Confirm == "" && !out.Maybe {
		out.Confirm = "rollback_disarm"
	}
	if out.Confirm == "pending" { // değişiklik yeni girişle onaylanır: sayacı doğrudan durdurmak o denetimi atlardı
		out.Confirm = ""
		for _, x := range actions {
			if x.Fresh && slices.Contains(x.OutKeys, "pending") {
				out.Confirm = x.ID
			}
		}
	}
	return out
}

// rollbackAfter: eylemin son koşusu sayaç hakkında ne söylüyor. known=false: bir şey söylemiyor.
func (x ActionInfo) rollbackAfter(t time.Time) (r *RollbackInfo, known bool) {
	ok := x.LastResult == "ok"
	until := func(d time.Duration) string { return t.Add(d).UTC().Format(time.RFC3339) }
	left, err := strconv.Atoi(x.Keys["remaining_seconds"])
	counting := err == nil && left > 0 && left <= 3600
	switch {
	case x.ID == "rollback_disarm" || x.ID == "rollback_now":
		return nil, ok
	case x.ID == "rollback_status":
		if ok && x.Keys["armed"] == "yes" {
			if counting {
				return &RollbackInfo{Until: until(time.Duration(left) * time.Second)}, true
			}
			return &RollbackInfo{Until: until(rollbackMaybe), Maybe: true}, true
		}
		return nil, ok && x.Keys["armed"] == "no"
	case slices.Contains(x.OutKeys, "pending"):
		if ok && x.Keys["pending"] == "yes" && counting {
			return &RollbackInfo{Until: until(time.Duration(left) * time.Second), Confirm: "pending"}, true
		}
		return nil, ok && x.Keys["pending"] == "no" && len(x.Effects) > 0
	case x.LastResult == "fail" && len(x.Requires) > 0 && slices.Contains(x.Effects, "changes-config"):
		return &RollbackInfo{Until: until(rollbackMaybe), Maybe: true}, true
	case ok && len(x.Requires) > 0 && slices.Contains(x.Effects, "changes-config"):
		return nil, true // tamamlanan uygulama sayacı kendi kapatır
	}
	return nil, false
}
