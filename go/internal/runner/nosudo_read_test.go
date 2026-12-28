//go:build !windows

package runner

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"keylab/internal/manifest"
)

// Paket `--ask-become-pass`'i bütün eylemlere eklese de sudo istemeyen eylemde parola sorulmaz: arka plandaki okumada soruyu yanıtlayacak
// kimse yoktur ve iş, zaman aşımına (45 dk) kadar asılı kalıp sunucuyu meşgul ederdi. Sudo isteyen eylemde bayrak bir kez kalır.
func TestNoSudoActionNeverAsksPassword(t *testing.T) {
	for action, sorar := range map[string]bool{"durum": false, "onizle": true} {
		for _, saved := range []string{"", "KANARYA-OKUMA"} {
			w := newWorld(t)
			os.WriteFile(filepath.Join(w.bin, "ansible-playbook"), []byte("#!/bin/bash\necho \"ARGS $*\"\n"), 0o755)
			dir := t.TempDir()
			os.WriteFile(filepath.Join(dir, "component.json"), []byte(`{"id":"demo","version":"0.1.0","sshpocket_api":1,"runner":"ansible",
			 "profiles":[{"id":"ubuntu-26.04","status":"supported"}],
			 "invoke":{"append":[{"arg":"--ask-become-pass","required":true,"interactive":true},{"arg":"--diff"}]},
			 "actions":{"durum":{"cmd":"ansible-playbook d.yml","effects":[],"requires_sudo":false,"confirm":"none"},
			            "onizle":{"cmd":"ansible-playbook o.yml","effects":[],"requires_sudo":true,"confirm":"none"}},"vars":[]}`), 0o600)
			info, errs, code := manifest.ValidateFile(filepath.Join(dir, "component.json"), "demo", "0.1.0")
			if code != 0 {
				t.Fatalf("paket geçersiz: %v", errs)
			}
			var out bytes.Buffer
			ec := &ExecCtx{PkgDir: dir, BinDir: w.bin, Server: "srv", Host: "10.0.0.5", User: "deploy", Port: "22", Key: w.key, Prefix: "SRV", Profile: "ubuntu-26.04",
				Gates: &Gates{StateDir: t.TempDir()}, KnownHosts: w.known, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &out, Ctx: context.Background(), savedSudo: saved}
			res := ExecAction(ec, info, "demo", "0.1.0", action)
			o := out.String()
			if res.RC != 0 || strings.Count(o, "--diff") != 1 {
				t.Fatalf("%s: rc=%d\n%s", action, res.RC, o)
			}
			// kasadaki parola da yalnız gerekirken denenir
			asked := strings.Contains(o, "Sudo parolası istenecek") || strings.Contains(o, "kasadan alındı") || strings.Contains(o, "become-pass")
			if asked != sorar || strings.Count(o, "--ask-become-pass") > 1 {
				t.Fatalf("%s (kasada: %v): parola işi=%v\n%s", action, saved != "", asked, o)
			}
		}
	}
}
