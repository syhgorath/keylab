package main

import (
	"strings"
	"testing"

	"keylab/internal/servers"
)

// Uygulamanın sunucu adı kuralı (kök reName) ile servers.DirNameSafe aynı olmalı: ayrışırsa listede görünen bir sunucu
// knock/terminal açılışında "geçersiz sunucu adı" ile düşer.
func TestServerNameRulesDoNotDrift(t *testing.T) {
	corpus := []string{"", ".", "..", "-x", "_x", "x", "web1", "Web1", "web-1", "web_1", "web.1", "a b", "a/b", "../a", "a\n", "ü", "ç1", ".gizli", "a" + strings.Repeat("b", 63), "a" + strings.Repeat("b", 64), "9x", "A", "lima-ubuntu", "lima_ubuntu"}
	for _, c := range corpus {
		if got, want := servers.DirNameSafe(c), reName.MatchString(c); got != want {
			t.Errorf("%q: servers.DirNameSafe=%v kök reName=%v", c, got, want)
		}
	}
	// sıkı kural (knock hesabı) gevşek kuralın alt kümesi (64 karakter sınırı yalnız gevşek kuralda)
	for _, c := range corpus {
		if len(c) <= 64 && servers.NameValid(c) && !servers.DirNameSafe(c) {
			t.Errorf("%q: NameValid doğru ama DirNameSafe yanlış", c)
		}
	}
}
