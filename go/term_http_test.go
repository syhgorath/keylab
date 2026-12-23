//go:build !windows

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func termPost(h http.HandlerFunc, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)))
	return rec
}

func termGet(h http.HandlerFunc) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	return rec
}

func waitRing(t *testing.T, ts *TermSession, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		ts.mu.Lock()
		got := string(ts.ring)
		ts.mu.Unlock()
		if strings.Contains(got, want) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	ts.mu.Lock()
	defer ts.mu.Unlock()
	t.Fatalf("çıktıda %q yok: %q", want, ts.ring)
}

// Yöntem, gövde boyutu, biçim ve oturum denetimleri; girdi gerçekten sürece ulaşır; boyut değişikliği gerçekten pty'ye uygulanır.
func TestTermInputResizeCloseHandlers(t *testing.T) {
	a := &App{}
	ts := startTest(t, a, "read x; echo GELDI:$x; read y; stty size; sleep 30")
	defer ts.kill()
	id := ts.ID
	q := func(s string) string { return strings.ReplaceAll(s, "ID", id) }

	// girdi
	if rec := termGet(a.termInputHandler); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("girdi GET: %d", rec.Code)
	}
	for name, c := range map[string]struct {
		body string
		code int
	}{
		"bozuk JSON":       {`{`, 400},
		"çok büyük veri":   {`{"id":"` + id + `","data":"` + strings.Repeat("a", maxInBytes+1) + `"}`, 400},
		"gövde sınırı":     {`{"id":"` + id + `","data":"` + strings.Repeat("a", maxInBytes+2000) + `"}`, 400},
		"olmayan oturum":   {`{"id":"yok","data":"x"}`, 404},
		"kimliksiz":        {`{"data":"x"}`, 404},
		"sınırda geçerli":  {`{"id":"` + id + `","data":""}`, 200},
		"normal girdi (x)": {q(`{"id":"ID","data":"abc\n"}`), 200},
	} {
		if rec := termPost(a.termInputHandler, c.body); rec.Code != c.code {
			t.Errorf("girdi %s: kod %d, beklenen %d (%s)", name, rec.Code, c.code, strings.TrimSpace(rec.Body.String()))
		}
	}
	waitRing(t, ts, "GELDI:abc")

	// gövde sınırı: küçük veri + çok büyük ek alan → gövde reddedilir (veri uzunluğu denetimi tek başına bunu yakalamaz)
	if rec := termPost(a.termInputHandler, `{"id":"`+id+`","data":"x","pad":"`+strings.Repeat("p", maxInBytes+2000)+`"}`); rec.Code != 400 {
		t.Errorf("girdi: büyük gövde küçük veri: %d", rec.Code)
	}
	// tam sınır: maxInBytes baytlık veri kabul edilir (satırlara bölünmüş, cat tüketir)
	cat := startTest(t, a, "cat > /dev/null")
	defer cat.kill()
	line := strings.Repeat("a", 99) + "\n"
	exact := strings.Repeat(line, maxInBytes/len(line)) + strings.Repeat("b", maxInBytes%len(line)-1) + "\n"
	if len(exact) != maxInBytes {
		t.Fatalf("test verisi %d bayt, beklenen %d", len(exact), maxInBytes)
	}
	b, _ := json.Marshal(map[string]string{"id": cat.ID, "data": exact})
	if rec := termPost(a.termInputHandler, string(b)); rec.Code != 200 {
		t.Errorf("tam sınırdaki girdi kabul edilmeli: %d %s", rec.Code, strings.TrimSpace(rec.Body.String()))
	}

	// boyut
	if rec := termGet(a.termResizeHandler); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("boyut GET: %d", rec.Code)
	}
	for name, body := range map[string]string{
		"bozuk JSON":  `{`,
		"satır az":    q(`{"id":"ID","rows":3,"cols":80}`),
		"satır çok":   q(`{"id":"ID","rows":301,"cols":80}`),
		"sütun az":    q(`{"id":"ID","rows":24,"cols":9}`),
		"sütun çok":   q(`{"id":"ID","rows":24,"cols":601}`),
		"sıfır":       q(`{"id":"ID"}`),
		"büyük gövde": `{"id":"` + id + `","rows":24,"cols":80,"pad":"` + strings.Repeat("x", 2000) + `"}`,
	} {
		if rec := termPost(a.termResizeHandler, body); rec.Code != 400 {
			t.Errorf("boyut %s: kod %d, beklenen 400", name, rec.Code)
		}
	}
	if rec := termPost(a.termResizeHandler, `{"id":"yok","rows":30,"cols":100}`); rec.Code != 404 {
		t.Errorf("olmayan oturumun boyutu: %d", rec.Code)
	}
	for _, edge := range []string{`{"id":"` + id + `","rows":4,"cols":10}`, `{"id":"` + id + `","rows":300,"cols":600}`} {
		if rec := termPost(a.termResizeHandler, edge); rec.Code != 200 {
			t.Errorf("sınır değeri kabul edilmeli: %s → %d", edge, rec.Code)
		}
	}
	if rec := termPost(a.termResizeHandler, q(`{"id":"ID","rows":31,"cols":101}`)); rec.Code != 200 {
		t.Fatalf("boyut ayarlanamadı: %d", rec.Code)
	}
	termPost(a.termInputHandler, q(`{"id":"ID","data":"\n"}`)) // ikinci read: stty size yazdırır
	waitRing(t, ts, "31 101")

	// kapatma
	if rec := termGet(a.termCloseHandler); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("kapat GET: %d", rec.Code)
	}
	if rec := termPost(a.termCloseHandler, `{`); rec.Code != 400 {
		t.Errorf("kapat bozuk JSON: %d", rec.Code)
	}
	if rec := termPost(a.termCloseHandler, `{"id":"yok"}`); rec.Code != 404 {
		t.Errorf("olmayan oturumu kapat: %d", rec.Code)
	}
	if rec := termPost(a.termCloseHandler, q(`{"id":"ID"}`)); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("kapatılamadı: %d %s", rec.Code, rec.Body.String())
	}
	waitDone(t, ts, 8*time.Second)
	// kapalı oturuma girdi: 409
	if rec := termPost(a.termInputHandler, q(`{"id":"ID","data":"x"}`)); rec.Code != http.StatusConflict {
		t.Errorf("kapalı oturuma girdi: %d", rec.Code)
	}
}

// Akış: tek kullanımlık bilet, doğru oturum, abone sınırı; geçmiş çıktı ve çıkış olayı sırayla gelir.
func TestTermStreamHandler(t *testing.T) {
	a := &App{}
	ts := startTest(t, a, "echo MERHABA; exit 7")
	waitDone(t, ts, 5*time.Second)
	time.Sleep(100 * time.Millisecond)
	stream := func(ticket, id string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second) // bitmiş oturumda işleyici hemen döner; dönmezse test takılmasın
		defer cancel()
		a.termStreamHandler(rec, httptest.NewRequest(http.MethodGet, "/api/term/stream?ticket="+ticket+"&id="+id, nil).WithContext(ctx))
		return rec
	}
	if rec := stream("", ts.ID); rec.Code != http.StatusForbidden {
		t.Errorf("biletsiz: %d", rec.Code)
	}
	if rec := stream("uydurma", ts.ID); rec.Code != http.StatusForbidden {
		t.Errorf("sahte bilet: %d", rec.Code)
	}
	// başka oturumun bileti: reddedilir ve YANAR
	tk := a.issueTermTicket("baska-oturum")
	if rec := stream(tk, ts.ID); rec.Code != http.StatusForbidden {
		t.Errorf("başka oturum için bilet: %d", rec.Code)
	}
	if rec := stream(tk, "baska-oturum"); rec.Code != http.StatusForbidden {
		t.Errorf("yanmış bilet yeniden kullanıldı: %d", rec.Code)
	}
	// geçerli bilet ama oturum yok
	tk = a.issueTermTicket("yok")
	if rec := stream(tk, "yok"); rec.Code != http.StatusNotFound {
		t.Errorf("olmayan oturum: %d", rec.Code)
	}
	// süresi dolmuş bilet
	now := time.Now()
	a.clock = func() time.Time { return now }
	tk = a.issueTermTicket(ts.ID)
	a.clock = func() time.Time { return now.Add(termTicketTTL + time.Second) }
	if rec := stream(tk, ts.ID); rec.Code != http.StatusForbidden {
		t.Errorf("süresi dolmuş bilet: %d", rec.Code)
	}
	a.clock = nil

	// geçerli: geçmiş çıktı olayı, sonra exit; bilet tek kullanımlık
	tk = a.issueTermTicket(ts.ID)
	rec := stream(tk, ts.ID)
	body := rec.Body.String()
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "text/event-stream" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("akış başlıkları: %d %v", rec.Code, rec.Header())
	}
	di, ei := strings.Index(body, "event: data\n"), strings.Index(body, "event: exit\ndata: 7\n")
	if di < 0 || ei < 0 || di > ei {
		t.Errorf("olay sırası/biçimi yanlış (data önce, exit sonra olmalı): %q", body)
	}
	if rec := stream(tk, ts.ID); rec.Code != http.StatusForbidden {
		t.Errorf("bilet ikinci kez geçti: %d", rec.Code)
	}

	// abone sınırı → 429
	live := startTest(t, a, "sleep 30")
	defer live.kill()
	var chans []chan termEvent
	for i := 0; i < maxSubs; i++ {
		ch, _, _, _, ok := live.subscribe()
		if !ok {
			t.Fatalf("%d. abone reddedildi", i)
		}
		chans = append(chans, ch)
	}
	if rec := stream(a.issueTermTicket(live.ID), live.ID); rec.Code != http.StatusTooManyRequests {
		t.Errorf("abone sınırı: %d", rec.Code)
	}
	_ = chans
}

// Açılış: yöntem/gövde denetimi ve hata kodlarının aktarılması; oturum sayısı sınırı (bitmişler önce temizlenir).
func TestTermOpenHandlerAndSlotLimit(t *testing.T) {
	a := &App{serversDir: t.TempDir(), stateDir: t.TempDir()}
	if rec := termGet(a.termOpenHandler); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET: %d", rec.Code)
	}
	for name, body := range map[string]string{
		"bozuk JSON":    `{`,
		"büyük gövde":   `{"server":"x","pad":"` + strings.Repeat("a", 3000) + `"}`,
		"yanlış tür":    `{"server":5}`,
		"negatif satır": `{"server":"x","rows":-1}`,
	} {
		if rec := termPost(a.termOpenHandler, body); rec.Code != 400 {
			t.Errorf("%s: kod %d, beklenen 400", name, rec.Code)
		}
	}
	if rec := termPost(a.termOpenHandler, `{"server":"yok","rows":1,"cols":1}`); rec.Code != 404 {
		t.Errorf("olmayan sunucu: %d", rec.Code)
	}
	if rec := termPost(a.termOpenHandler, `{"server":"../etc"}`); rec.Code != 400 {
		t.Errorf("geçersiz sunucu adı: %d", rec.Code)
	}

	// yer sınırı: dolu ve canlı → hata; bitmişler varsa temizlenip yer açılır
	b := &App{}
	b.terms = map[string]*TermSession{}
	for i := 0; i < maxTerms; i++ {
		b.terms[string(rune('a'+i))] = &TermSession{}
	}
	if err := b.termSlotCheck(); err == nil || !strings.Contains(err.Error(), "4") {
		t.Errorf("dolu canlı oturumlar: hata bekleniyordu, gelen %v", err)
	}
	b.terms["a"].done, b.terms["b"].done = true, true
	if err := b.termSlotCheck(); err != nil || len(b.terms) != maxTerms-2 {
		t.Errorf("bitmişler temizlenmeli: hata %v, kalan %d", err, len(b.terms))
	}
	if b.closeTerm("yok") {
		t.Error("olmayan oturum kapatıldı")
	}
}
