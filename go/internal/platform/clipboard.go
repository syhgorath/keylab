package platform

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// Clipboard: sistem panosu. Değer komuta ARGÜMAN olarak verilmez, standart girdiden gider.
type Clipboard struct{ CopyArgv, PasteArgv []string }

// DefaultClipboard: bu işletim sisteminin pano araçları (macOS pbcopy; Linux wl-copy ya da xclip).
func DefaultClipboard() (Clipboard, error) {
	return clipboardFor(runtime.GOOS, os.Getenv, exec.LookPath)
}

func clipboardFor(goos string, env func(string) string, look func(string) (string, error)) (Clipboard, error) {
	has := func(names ...string) bool {
		for _, n := range names {
			if _, err := look(n); err != nil {
				return false
			}
		}
		return true
	}
	switch {
	case goos == "darwin" && has("pbcopy", "pbpaste"):
		return Clipboard{[]string{"pbcopy"}, []string{"pbpaste"}}, nil
	case goos == "linux" && env("WAYLAND_DISPLAY") != "" && has("wl-copy", "wl-paste"):
		return Clipboard{[]string{"wl-copy"}, []string{"wl-paste", "-n"}}, nil
	case goos == "linux" && env("DISPLAY") != "" && has("xclip"):
		return Clipboard{[]string{"xclip", "-selection", "clipboard"}, []string{"xclip", "-selection", "clipboard", "-o"}}, nil
	}
	return Clipboard{}, errors.New("pano aracı bulunamadı (macOS: pbcopy; Linux: wl-clipboard ya da xclip)")
}

// Write: panoya yazar (boş değer panoyu boşaltır).
func (c Clipboard) Write(value string) error {
	cmd := exec.Command(c.CopyArgv[0], c.CopyArgv[1:]...)
	cmd.Stdin = strings.NewReader(value) // çıktı bağlanmaz: xclip/wl-copy arka planda kalır
	return cmd.Run()
}

// Read: panodaki metin.
func (c Clipboard) Read() (string, error) {
	out, err := exec.Command(c.PasteArgv[0], c.PasteArgv[1:]...).Output()
	return string(out), err
}
