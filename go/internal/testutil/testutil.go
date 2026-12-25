// Package testutil: birden çok paketin testlerinin paylaştığı yardımcılar (yalnız testlerden içe aktarılır).
package testutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Keypair: dir altında name adıyla parolasız ed25519 anahtar çifti üretir; özel anahtar yolunu ve "tür anahtar" biçiminde açık anahtarı verir.
func Keypair(t *testing.T, dir, name string) (priv, pub string) {
	t.Helper()
	priv = filepath.Join(dir, name)
	if o, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "", "-f", priv).CombinedOutput(); err != nil {
		t.Fatalf("keygen: %v %s", err, o)
	}
	b, _ := os.ReadFile(priv + ".pub")
	f := strings.Fields(string(b))
	return priv, f[0] + " " + f[1]
}

// FakeSecurity: PATH'in başına sahte bir macOS `security` komutu koyar. Her çağrının argümanları dönen günlük dosyasına satır satır yazılır; body betiğin geri kalanıdır.
func FakeSecurity(t *testing.T, body string) string {
	t.Helper()
	bin, log := t.TempDir(), filepath.Join(t.TempDir(), "calls.log")
	script := "#!/bin/bash\necho \"$*\" >> \"" + log + "\"\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(bin, "security"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	return log
}
