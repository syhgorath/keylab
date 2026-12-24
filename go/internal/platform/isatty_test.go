//go:build darwin || linux

package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsTerminalFalseForNonTerminals(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	reg := filepath.Join(t.TempDir(), "f")
	os.WriteFile(reg, []byte("x"), 0o600)
	f, _ := os.Open(reg)
	defer f.Close()
	for name, file := range map[string]*os.File{"boru (okuma)": r, "boru (yazma)": w, "/dev/null": null, "düzenli dosya": f} {
		if IsTerminal(file) {
			t.Errorf("%s terminal sayıldı", name)
		}
	}
}
