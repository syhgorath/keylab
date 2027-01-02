package platform

import "testing"

func TestPluginBinary(t *testing.T) {
	for _, c := range [][3]string{{"darwin", "arm64", "x-darwin-arm64"}, {"windows", "amd64", "x-windows-amd64.exe"}} {
		if got := pluginBinary("x", c[0], c[1]); got != c[2] {
			t.Errorf("%v: %s", c, got)
		}
	}
}
