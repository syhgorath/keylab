package platform

import (
	"errors"
	"reflect"
	"testing"
)

func TestClipboardChoice(t *testing.T) {
	for _, c := range []struct {
		goos  string
		env   map[string]string
		tools []string
		want  string
	}{
		{"darwin", nil, []string{"pbcopy", "pbpaste"}, "pbcopy"},
		{"darwin", nil, []string{"pbcopy"}, ""},
		{"linux", map[string]string{"WAYLAND_DISPLAY": "w"}, []string{"wl-copy", "wl-paste", "xclip"}, "wl-copy"},
		{"linux", map[string]string{"DISPLAY": ":0"}, []string{"wl-copy", "wl-paste", "xclip"}, "xclip"},
		{"linux", nil, []string{"wl-copy", "wl-paste", "xclip"}, ""},
		{"windows", map[string]string{"DISPLAY": ":0"}, []string{"pbcopy", "pbpaste", "xclip"}, ""},
	} {
		got, err := clipboardFor(c.goos, func(k string) string { return c.env[k] }, func(n string) (string, error) {
			for _, t := range c.tools {
				if t == n {
					return n, nil
				}
			}
			return "", errors.New("yok")
		})
		name := ""
		if err == nil {
			name = got.CopyArgv[0]
		}
		if name != c.want {
			t.Errorf("%s %v %v: %q (beklenen %q)", c.goos, c.env, c.tools, name, c.want)
		}
	}
}

// değer komuta argümanla değil standart girdiyle gider
func TestClipboardUsesStdin(t *testing.T) {
	c := Clipboard{CopyArgv: []string{"sh", "-c", `test "$#" = 0 && test "$(cat)" = gizli-deger`}, PasteArgv: []string{"printf", "okunan"}}
	if err := c.Write("gizli-deger"); err != nil {
		t.Fatal(err)
	}
	if got, err := c.Read(); err != nil || !reflect.DeepEqual(got, "okunan") {
		t.Fatalf("%q %v", got, err)
	}
}
