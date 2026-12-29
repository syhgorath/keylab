package sshsession

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Gerçek bir ekrandan alınan uyarı (OpenSSH 10).
const warnText = `@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@
@    WARNING: REMOTE HOST IDENTIFICATION HAS CHANGED!     @
@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@
IT IS POSSIBLE THAT SOMEONE IS DOING SOMETHING NASTY!
Someone could be eavesdropping on you right now (man-in-the-middle attack)!
It is also possible that a host key has just been changed.
The fingerprint for the ED25519 key sent by the remote host is
SHA256:+kgvXFhH0hdpVLUQhIONkSVLYUhaWKFtYx9A+gSh84M.
Please contact your system administrator.
Add correct host key in /Users/x/Developer/keylabtest/state/known_hosts to get rid of this message.
Offending ED25519 key in /Users/x/Developer/keylabtest/state/known_hosts:4
Host key for 10.1.10.187 has changed and you have requested strict checking.
Host key verification failed.
`

func TestParseHostKeyWarning(t *testing.T) {
	file, line, kt, fp, ok := ParseHostKeyWarning(warnText)
	if !ok || file != "/Users/x/Developer/keylabtest/state/known_hosts" || line != 4 || kt != "ED25519" || fp != "SHA256:+kgvXFhH0hdpVLUQhIONkSVLYUhaWKFtYx9A+gSh84M" {
		t.Fatalf("ayrıştırma: %q %d %q %q %v", file, line, kt, fp, ok)
	}
	// boşluklu yol ve RSA
	sp := strings.ReplaceAll(strings.ReplaceAll(warnText, "/Users/x/Developer/keylabtest/state/known_hosts:4", "/Volumes/My USB/state/known_hosts:12"), "ED25519", "RSA")
	if f, l, k, _, ok := ParseHostKeyWarning(sp); !ok || f != "/Volumes/My USB/state/known_hosts" || l != 12 || k != "RSA" {
		t.Errorf("boşluklu yol: %q %d %q %v", f, l, k, ok)
	}
	for name, s := range map[string]string{
		"boş":                        "",
		"yeni anahtar sorusu":        "The authenticity of host '10.0.0.1' can't be established.\nED25519 key fingerprint is SHA256:abc.\nAre you sure you want to continue connecting (yes/no)?",
		"kimlik doğrulama hatası":    "user@10.0.0.1: Permission denied (publickey).",
		"başlık var, satır yok":      strings.Replace(warnText, "Offending ED25519 key in /Users/x/Developer/keylabtest/state/known_hosts:4\n", "", 1),
		"başlık var, parmak izi yok": strings.Replace(warnText, "SHA256:+kgvXFhH0hdpVLUQhIONkSVLYUhaWKFtYx9A+gSh84M.", "(yok)", 1),
		"başlık yok":                 strings.Replace(warnText, "REMOTE HOST IDENTIFICATION HAS CHANGED", "SOMETHING ELSE", 1),
		"satır sıfır":                strings.Replace(warnText, "known_hosts:4", "known_hosts:0", 1),
	} {
		if _, _, _, _, ok := ParseHostKeyWarning(s); ok {
			t.Errorf("%s: kabul edilmemeliydi", name)
		}
	}
}

func TestHostKeyHelpers(t *testing.T) {
	if HostKeyPattern("10.0.0.1", "22") != "10.0.0.1" || HostKeyPattern("10.0.0.1", "") != "10.0.0.1" || HostKeyPattern("10.0.0.1", "2222") != "[10.0.0.1]:2222" {
		t.Error("HostKeyPattern")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	if got := KnownHostsFile(nil); got != filepath.Join(home, ".ssh", "known_hosts") {
		t.Errorf("varsayılan: %q", got)
	}
	if got := KnownHostsFile([]string{"-o", "UserKnownHostsFile=/x/kh"}); got != "/x/kh" {
		t.Errorf("seçenek: %q", got)
	}
	if got := KnownHostsFile([]string{"-o", `UserKnownHostsFile="/Volumes/USB DISK/kh"`}); got != "/Volumes/USB DISK/kh" {
		t.Errorf("tırnaklı yol: %q", got)
	}
	if got := KnownHostsFile([]string{"-o", "ServerAliveInterval=30", "-o", "UserKnownHostsFile=~/kh2"}); got != filepath.Join(home, "kh2") {
		t.Errorf("~ açılmalı: %q", got)
	}
	if got := KnownHostsFile([]string{"-o", "UserKnownHostsFileX=/y/kh"}); got != filepath.Join(home, ".ssh", "known_hosts") {
		t.Errorf("benzer adlı seçenek dosya sayılmamalı: %q", got)
	}
	if !SameFile("/a/b/../b/kh", "/a/b/kh") || !SameFile("~/kh", filepath.Join(home, "kh")) || SameFile("/a/kh", "/b/kh") || SameFile("", "") || SameFile("/a", "") {
		t.Error("SameFile")
	}
	a := ProbeArgs("u", "h", "2222", "/k", []string{"-o", "UserKnownHostsFile=/x/kh"})
	j := strings.Join(a, " ")
	for _, want := range []string{"BatchMode=yes", "StrictHostKeyChecking=yes", "PreferredAuthentications=none", "ControlPath=none", "ControlMaster=no", "UserKnownHostsFile=/x/kh", "-i /k -p 2222 u@h true"} {
		if !strings.Contains(j, want) {
			t.Errorf("yoklama argümanlarında %q yok: %s", want, j)
		}
	}
	if k := strings.Join(ProbeArgs("u", "h", "22", "", nil), " "); strings.Contains(k, "-i") || !strings.Contains(k, "-p 22 u@h true") {
		t.Errorf("anahtarsız yoklamada -i olmamalı: %s", k)
	}
	if strings.Contains(j, "StrictHostKeyChecking=no") || strings.Contains(j, "accept-new") {
		t.Error("yoklama anahtarı kabul etmemeli")
	}
}

// ---- gerçek ssh-keygen ile kayıt dosyası işlemleri

func needKeygen(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("ssh-keygen yok")
	}
}

// pubLine, yeni bir ed25519 anahtarının "tür base64" kısmı ve parmak izidir.
func pubLine(t *testing.T) (line, fp string) {
	t.Helper()
	k := filepath.Join(t.TempDir(), "k")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "", "-f", k).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v %s", err, out)
	}
	b, _ := os.ReadFile(k + ".pub")
	f := strings.Fields(string(b))
	o, err := exec.Command("ssh-keygen", "-l", "-f", k+".pub").Output()
	if err != nil {
		t.Fatal(err)
	}
	return f[0] + " " + f[1], reFP.FindString(string(o))
}

func TestStoredFingerprintsAndForget(t *testing.T) {
	needKeygen(t)
	a, fa := pubLine(t)
	b, fb := pubLine(t)
	file := filepath.Join(t.TempDir(), "known_hosts")
	os.WriteFile(file, []byte("10.0.0.1 "+a+"\n10.0.0.2 "+b+"\n[10.0.0.3]:2222 "+a+"\n10.0.0.3 "+b+"\n"), 0o600)

	if got := StoredFingerprints(file, "10.0.0.1"); len(got) != 1 || got[0] != fa {
		t.Errorf("10.0.0.1: %v (beklenen %s)", got, fa)
	}
	if got := StoredFingerprints(file, "[10.0.0.3]:2222"); len(got) != 1 || got[0] != fa {
		t.Errorf("port kalıbı: %v", got)
	}
	if got := StoredFingerprints(file, "10.0.0.3"); len(got) != 1 || got[0] != fb {
		t.Errorf("port 22 kaydı port 2222'ye karışmamalı: %v", got)
	}
	if got := StoredFingerprints(file, "10.9.9.9"); len(got) != 0 {
		t.Errorf("olmayan kayıt: %v", got)
	}
	if got := StoredFingerprints(filepath.Join(t.TempDir(), "yok"), "10.0.0.1"); len(got) != 0 {
		t.Errorf("olmayan dosya: %v", got)
	}

	// yalnız istenen ana makine silinir, yedek yazılır
	if err := ForgetHostKey(file, "10.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if len(StoredFingerprints(file, "10.0.0.1")) != 0 {
		t.Error("10.0.0.1 silinmedi")
	}
	for _, keep := range []struct{ pat, fp string }{{"10.0.0.2", fb}, {"[10.0.0.3]:2222", fa}, {"10.0.0.3", fb}} {
		if g := StoredFingerprints(file, keep.pat); len(g) != 1 || g[0] != keep.fp {
			t.Errorf("%s'e dokunulmamalıydı: %v", keep.pat, g)
		}
	}
	if _, err := os.Stat(file + ".old"); err != nil {
		t.Error("yedek (.old) yazılmadı")
	}
	// port'lu kalıp yalnız o kaydı siler
	if err := ForgetHostKey(file, "[10.0.0.3]:2222"); err != nil {
		t.Fatal(err)
	}
	if len(StoredFingerprints(file, "[10.0.0.3]:2222")) != 0 || len(StoredFingerprints(file, "10.0.0.3")) != 1 {
		t.Error("port'lu silme yanlış kaydı etkiledi")
	}
	// geçersiz kalıplar reddedilir ve dosya değişmez
	before, _ := os.ReadFile(file)
	for _, bad := range []string{"", "-f", "-R x", "10.0.0.2 10.0.0.1", "a\nb"} {
		if err := ForgetHostKey(file, bad); err == nil {
			t.Errorf("%q kabul edildi", bad)
		}
	}
	if err := ForgetHostKey("", "10.0.0.2"); err == nil {
		t.Error("boş dosya kabul edildi")
	}
	after, _ := os.ReadFile(file)
	if string(before) != string(after) {
		t.Error("geçersiz çağrılar dosyayı değiştirdi")
	}
}

func TestDetectHostKeyChange(t *testing.T) {
	needKeygen(t)
	a, fa := pubLine(t)
	file := filepath.Join(t.TempDir(), "known_hosts")
	os.WriteFile(file, []byte("10.1.10.187 "+a+"\n"), 0o600)
	old := Probe
	defer func() { Probe = old }()
	var gotArgs []string
	Probe = func(args []string) string {
		gotArgs = args
		return strings.ReplaceAll(warnText, "/Users/x/Developer/keylabtest/state/known_hosts", file)
	}
	ch := DetectHostKeyChange("u", "10.1.10.187", "22", "/k", []string{"-o", "UserKnownHostsFile=" + file})
	if ch == nil || ch.File != file || ch.Line != 4 || ch.KeyType != "ED25519" || ch.Pattern != "10.1.10.187" ||
		ch.NewFP != "SHA256:+kgvXFhH0hdpVLUQhIONkSVLYUhaWKFtYx9A+gSh84M" || len(ch.OldFPs) != 1 || ch.OldFPs[0] != fa {
		t.Fatalf("algılama: %+v", ch)
	}
	if !strings.Contains(strings.Join(gotArgs, " "), "BatchMode=yes") {
		t.Errorf("yoklama etkileşimsiz olmalı: %v", gotArgs)
	}
	// başka sebepler: algılanmaz
	for _, out := range []string{"", "ssh: connect to host 10.1.10.187 port 22: Operation timed out", "u@10.1.10.187: Permission denied (none).", "Host key verification failed."} {
		Probe = func([]string) string { return out }
		if DetectHostKeyChange("u", "10.1.10.187", "22", "/k", nil) != nil {
			t.Errorf("%q değişmiş anahtar sayıldı", out)
		}
	}
}

// ssh-keygen -R başarılı dönse bile kayıt dosyada kalmışsa (örneğin özetlenmiş ad) silme başarılı SAYILMAMALI.
func TestForgetHostKeyVerifiesRemoval(t *testing.T) {
	needKeygen(t)
	real, _ := exec.LookPath("ssh-keygen")
	a, _ := pubLine(t)
	file := filepath.Join(t.TempDir(), "known_hosts")
	os.WriteFile(file, []byte("10.0.0.1 "+a+"\n"), 0o600)
	bin := t.TempDir()
	script := "#!/bin/sh\nfor x in \"$@\"; do [ \"$x\" = \"-R\" ] && exit 0; done\nexec " + real + " \"$@\"\n"
	os.WriteFile(filepath.Join(bin, "ssh-keygen"), []byte(script), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	if err := ForgetHostKey(file, "10.0.0.1"); err == nil {
		t.Error("kayıt dosyada kalmışken silme başarılı sayıldı")
	}
}
