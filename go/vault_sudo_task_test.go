//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Sudo parolası görev sürecine yalnız boruyla gider: argümanda ve ortamda yoktur; kasada yoksa hiç verilmez. Knock dizisiyle birlikte de doğru
// tanıtıcıya düşer.
func TestSavedSudoReachesTaskThroughPipe(t *testing.T) {
	a, f, dir := secretTaskFx(t)
	gorev := `d=$(dirname "$0"); echo "$*" > "$d/argv"; env > "$d/env"; : > "$d/fd3"
while :; do case "$1" in -knock-fd) printf 'k:' >> "$d/fd3"; cat <&$2 >> "$d/fd3" ;; -sudo-fd) printf 's:' >> "$d/fd3"; cat <&$2 >> "$d/fd3" ;; *) break ;; esac; shift 2; done
echo "$*" > "$d/kalan"; echo tamam > "$d/bitti"
`
	os.WriteFile(filepath.Join(dir, "gorev.sh"), []byte(gorev), 0o755)
	if _, _, got := runTask(t, a, dir, false, "kur"); got != "" {
		t.Fatalf("kasada yokken verilmemeli: %q", got)
	}
	if err := f.m.setSudo("web1", kanaryaSudo); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		chain        bool
		action, want string
	}{{false, "kur", "s:" + kanaryaSudo + "\n"}, {true, "sade", "s:" + kanaryaSudo + "\n"}, {true, "kur", "s:" + kanaryaSudo + "\nk:" + kanaryaDizi + "\n"}} {
		argv, env, got := runTask(t, a, dir, c.chain, c.action)
		if got != c.want || strings.Contains(argv+env, kanaryaSudo) {
			t.Errorf("%+v: %q (argv %q)", c, got, argv)
		}
		if rest, _ := os.ReadFile(filepath.Join(dir, "kalan")); !strings.HasSuffix(strings.TrimSpace(string(rest)), "demo "+c.action+" web1") {
			t.Errorf("%+v: kalan argümanlar %q", c, rest)
		}
	}
}

// "Parolayı kopyala" görevi de kasadaki sudo parolasını alır.
func TestSavedSudoReachesCopySecret(t *testing.T) {
	a, f, _ := secretTaskFx(t)
	f.m.setSudo("web1", kanaryaSudo)
	args, pipe, err := a.sudoArg("web1", []string{"-servers", "x"}, 0)
	if err != nil || pipe == nil || strings.Join(args, " ") != "-sudo-fd 3 -servers x" {
		t.Fatalf("%v %v", args, err)
	}
	pipe.Close()
	if args, pipe, _ := a.sudoArg("db1", []string{"x"}, 0); pipe != nil || len(args) != 1 {
		t.Fatalf("başka sunucuya verilmemeli: %v", args)
	}
}
