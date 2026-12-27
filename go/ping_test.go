package main

import (
	"net"
	"slices"
	"testing"
)

// Ping yalnız knock'lı ve portu sessiz sunucuya atılır; yanıt "ayakta" demektir ama sunucu "çevrimiçi" sayılmaz.
func TestProbePingsOnlySilentKnockServers(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip("yerel dinleme kurulamadı:", err)
	}
	defer ln.Close()
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	old := pingHost
	t.Cleanup(func() { pingHost = old })
	for _, answer := range []bool{true, false} {
		asked := make(chan string, 8)
		pingHost = func(h string) bool { asked <- h; return answer }
		a := &App{up: map[string]bool{}, compDir: t.TempDir()}
		a.probe([]Server{{Name: "sessiz", Host: "192.0.2.1", Port: "9", Valid: true, Knock: true}, {Name: "knocksuz", Host: "192.0.2.2", Port: "9", Valid: true},
			{Name: "acik", Host: "127.0.0.1", Port: port, Valid: true, Knock: true}})
		close(asked)
		var got []string
		for h := range asked {
			got = append(got, h)
		}
		want := map[bool]string{true: "ping", false: "down"}[answer]
		if !slices.Equal(got, []string{"192.0.2.1"}) || a.conn["sessiz"] != want || a.up["sessiz"] || a.conn["knocksuz"] != "down" || a.conn["acik"] != "up" {
			t.Errorf("ping=%v: soruldu %v, %v %v", answer, got, a.conn, a.up)
		}
	}
}
