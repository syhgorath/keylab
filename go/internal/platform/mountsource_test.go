package platform

import (
	"runtime"
	"testing"
)

func TestMountSource(t *testing.T) {
	if got := MountSource("/yok/boyle/bir/yol"); got != "" {
		t.Errorf("olmayan yol: %q", got)
	}
	if got := MountSource("/dev"); runtime.GOOS == "darwin" && got != "devfs" {
		t.Errorf("/dev kaynağı %q (devfs beklenirdi)", got)
	}
}
