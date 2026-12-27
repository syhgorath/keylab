package platform

import (
	"slices"
	"testing"
)

func TestPingArgs(t *testing.T) {
	for goos, wait := range map[string][]string{"darwin": {"-t", "1"}, "linux": {"-W", "1"}, "windows": {"-w", "1000"}} {
		got := pingArgs(goos, "192.0.2.1")
		if got[len(got)-1] != "192.0.2.1" || !slices.Equal(got[len(got)-3:len(got)-1], wait) {
			t.Errorf("%s: %v", goos, got)
		}
	}
	if pingArgs("linux", "-f") != nil || pingArgs("darwin", "") != nil || Ping("-f") {
		t.Error("seçenek gibi görünen ad ping'e verilmemeli")
	}
}
