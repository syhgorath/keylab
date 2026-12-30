package servers

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// sahteKapi: SSH portu (22) kapalı bir sunucu; beklenen sıra vurulunca açılır.
type sahteKapi struct {
	want  string // "tcp:7,8,9"
	open  bool
	knock []string
	log   []string
	lose  int // ilk bu kadar vuruş paketi kaybolur
}

func (k *sahteKapi) dial(network, addr string, _ time.Duration) (net.Conn, error) {
	_, port, _ := net.SplitHostPort(addr)
	if port == "22" {
		k.log = append(k.log, "yokla")
		if k.open {
			a, b := net.Pipe()
			b.Close()
			return a, nil
		}
		return nil, errors.New("zaman aşımı")
	}
	k.log = append(k.log, port)
	if k.lose > 0 {
		k.lose--
		return nil, errors.New("zaman aşımı")
	}
	k.knock = append(k.knock, port)
	if strings.HasSuffix(network+":"+strings.Join(k.knock, ","), strings.TrimPrefix(k.want, network+":")) && strings.HasPrefix(k.want, network+":") {
		k.open = true
	}
	return nil, errors.New("zaman aşımı")
}

func TestKnockOpenTriesNewThenPrevious(t *testing.T) {
	old := dialTimeout
	t.Cleanup(func() { dialTimeout = old })
	for name, c := range map[string]struct {
		env, prev, want, log string
		open, proven, opened bool
		kapali               bool // ErrKnockClosed beklenir
		lose                 int
	}{
		"ilk vuruş tutar":                  {env: "KNOCK=keychain\n", want: "tcp:4,5", log: "4 5 yokla", opened: true},
		"ilk vuruş kaybolur: yinelenir":    {env: "KNOCK=keychain\n", want: "tcp:4,5", log: "4 5 yokla 4 5 yokla", opened: true, lose: 1},
		"iki tur kaybolur: üçüncüsü açar":  {env: "KNOCK=keychain\n", want: "tcp:4,5", log: "4 5 yokla 4 5 yokla 4 5 yokla", opened: true, lose: 3},
		"sunucu yanıt vermiyor":            {env: "KNOCK=keychain\n", want: "tcp:9", log: "4 5 yokla 4 5 yokla 4 5 yokla", kapali: true},
		"yeni dizi ikinci turda açar":      {env: "KNOCK=keychain\nKNOCK_PREV=keychain\n", prev: "tcp:0:7,8", want: "tcp:4,5", log: "yokla 4 5 yokla 7 8 yokla 4 5 yokla", proven: true, opened: true, lose: 1},
		"hiçbiri açmaz: iki turda durur":   {env: "KNOCK=keychain\nKNOCK_PREV=keychain\n", prev: "tcp:0:7,8", want: "tcp:9", log: "yokla 4 5 yokla 7 8 yokla 4 5 yokla 7 8 yokla", kapali: true},
		"işaretsiz eski kayıt kullanılmaz": {env: "KNOCK=keychain\n", prev: "tcp:0:7,8", want: "tcp:7,8", log: "4 5 yokla 4 5 yokla 4 5 yokla", kapali: true},
		"yeni dizi geçerli":                {env: "KNOCK=keychain\nKNOCK_PREV=keychain\n", prev: "tcp:0:7,8", want: "tcp:4,5", log: "yokla 4 5 yokla", proven: true, opened: true},
		"sunucuda hâlâ eskisi":             {env: "KNOCK=keychain\nKNOCK_PREV=keychain\n", prev: "udp:0:7,8", want: "udp:7,8", log: "yokla 4 5 yokla 7 8 yokla", opened: true},
		"port zaten açık: kanıt sayılmaz":  {env: "KNOCK=keychain\nKNOCK_PREV=keychain\n", prev: "tcp:0:7,8", want: "tcp:7,8", log: "yokla 4 5 yokla", open: true, opened: true},
		"bozuk eski kayıt yok sayılır":     {env: "KNOCK=keychain\nKNOCK_PREV=keychain\n", prev: "tcp:0:x", want: "tcp:7,8", log: "4 5 yokla 4 5 yokla 4 5 yokla", kapali: true},
		"knock kapalı":                     {env: "KNOCK_PREV=keychain\n", prev: "tcp:0:7,8", want: "tcp:7,8"},
	} {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "server.env"), []byte("PORT=22\nKNOCK_DELAY_MS=0\n"+c.env), 0o600)
		kc := &fakeSecrets{data: map[string]string{"USBMonitor_WEB1_Knock": "4,5"}}
		if c.prev != "" {
			kc.data["USBMonitor_WEB1_KnockPrev"] = c.prev
		}
		k := &sahteKapi{want: c.want, open: c.open, lose: c.lose}
		dialTimeout = k.dial
		proven, err := KnockOpen(context.Background(), kc, dir, "WEB1", "192.0.2.1", "22")
		if errors.Is(err, ErrKnockClosed) != c.kapali || !c.kapali && err != nil || proven != c.proven || k.open != c.opened || strings.Join(k.log, " ") != c.log {
			t.Errorf("%s: proven=%v açık=%v sıra=%q hata=%v", name, proven, k.open, strings.Join(k.log, " "), err)
		}
	}
	// süre dolduysa portun durumu bilinmez: "açılmadı" denmez
	bitti, iptal := context.WithCancel(context.Background())
	iptal()
	k0 := &sahteKapi{want: "tcp:9"}
	dialTimeout = k0.dial
	d0 := t.TempDir()
	os.WriteFile(filepath.Join(d0, "server.env"), []byte("KNOCK=keychain\nKNOCK_DELAY_MS=0\n"), 0o600)
	if _, err := KnockOpen(bitti, &fakeSecrets{data: map[string]string{"USBMonitor_WEB1_Knock": "4,5"}}, d0, "WEB1", "192.0.2.1", "22"); err != nil {
		t.Errorf("süre dolunca hata beklenmez: %v", err)
	}
	// PreConnect aynı yolu server.env'deki portla kullanır
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "server.env"), []byte("KNOCK=keychain\nKNOCK_PREV=keychain\nKNOCK_DELAY_MS=0\n"), 0o600)
	k := &sahteKapi{want: "tcp:7,8"}
	dialTimeout = k.dial
	kc := &fakeSecrets{data: map[string]string{"USBMonitor_WEB1_Knock": "4,5", "USBMonitor_WEB1_KnockPrev": "tcp:0:7,8"}}
	if err := PreConnect(context.Background(), kc, dir, "WEB1", "192.0.2.1"); err != nil || !k.open || strings.Join(k.log, " ") != "yokla 4 5 yokla 7 8 yokla" {
		t.Errorf("PreConnect eski diziyle açmalı: %v %v", err, k.log)
	}
	delete(kc.data, "USBMonitor_WEB1_Knock")
	if err := PreConnect(context.Background(), kc, dir, "WEB1", "192.0.2.1"); !errors.Is(err, ErrKnockSeqMissing) {
		t.Errorf("geçerli dizi yoksa bağlanılmaz: %v", err)
	}
}

// Ad, vuruştan önce bir kez çözülür (çözme süresi vuruşun kısa beklemesini tüketmesin); IPv4 yeğlenir.
func TestKnockSendResolvesNameFirst(t *testing.T) {
	oldDial, oldLookup := dialTimeout, knockLookup
	t.Cleanup(func() { dialTimeout, knockLookup = oldDial, oldLookup })
	for name, c := range map[string]struct {
		host, want string
		addrs      []string
		err        error
		lookups    int
	}{
		"ad: IPv4 yeğlenir": {host: "web1.example.com", addrs: []string{"2001:db8::1", "192.0.2.7"}, want: "192.0.2.7", lookups: 1},
		"ad: yalnız IPv6":   {host: "web1.example.com", addrs: []string{"2001:db8::1"}, want: "2001:db8::1", lookups: 1},
		"ad çözülemedi":     {host: "web1.example.com", err: errors.New("yok"), want: "web1.example.com", lookups: 1},
		"adres: çözülmez":   {host: "192.0.2.1", want: "192.0.2.1"},
	} {
		lookups := 0
		knockLookup = func(context.Context, string) ([]string, error) { lookups++; return c.addrs, c.err }
		var got []string
		dialTimeout = func(_, addr string, _ time.Duration) (net.Conn, error) {
			got = append(got, addr)
			return nil, errors.New("zaman aşımı")
		}
		KnockSend(context.Background(), c.host, "7000,8000", "tcp", 0)
		want := net.JoinHostPort(c.want, "7000") + " " + net.JoinHostPort(c.want, "8000")
		if strings.Join(got, " ") != want || lookups != c.lookups {
			t.Errorf("%s: %v (çözme %d), beklenen %s", name, got, lookups, want)
		}
	}
}
