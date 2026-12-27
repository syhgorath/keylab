package main

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"keylab/internal/sshsession"
)

func hkKeygen(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("ssh-keygen yok")
	}
}

func hkKey(t *testing.T) (line, fp string) {
	t.Helper()
	k := filepath.Join(t.TempDir(), "k")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "", "-f", k).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v %s", err, out)
	}
	b, _ := os.ReadFile(k + ".pub")
	f := strings.Fields(string(b))
	o, _ := exec.Command("ssh-keygen", "-l", "-f", k+".pub").Output()
	for _, w := range strings.Fields(string(o)) {
		if strings.HasPrefix(w, "SHA256:") {
			fp = w
		}
	}
	return f[0] + " " + f[1], fp
}

// hkWorld: eski (Debian) kaydı olan bir known_hosts ve ssh'ın değişmiş anahtar için döndüreceği ChangE kaydı.
type hkWorld struct {
	file         string
	known        []string
	oldFP, newFP string
	ch           *sshsession.HostKeyChange
	other        string // dokunulmaması gereken ikinci kayıt
}

func newHKWorld(t *testing.T) *hkWorld {
	t.Helper()
	hkKeygen(t)
	oldLine, oldFP := hkKey(t)
	_, newFP := hkKey(t)
	otherLine, _ := hkKey(t)
	file := filepath.Join(t.TempDir(), "known_hosts")
	os.WriteFile(file, []byte("10.1.10.180 "+otherLine+"\n10.1.10.187 "+oldLine+"\n"), 0o600)
	w := &hkWorld{file: file, known: []string{"-o", "UserKnownHostsFile=" + file}, oldFP: oldFP, newFP: newFP, other: "10.1.10.180"}
	w.ch = &sshsession.HostKeyChange{File: file, Line: 2, KeyType: "ED25519", NewFP: newFP, Pattern: "10.1.10.187", OldFPs: sshsession.StoredFingerprints(file, "10.1.10.187")}
	return w
}

func hkIO(answer string, interactive bool) (hostKeyIO, *bytes.Buffer) {
	var errb bytes.Buffer
	return hostKeyIO{in: bufio.NewReader(strings.NewReader(answer)), out: &bytes.Buffer{}, errw: &errb, interactive: interactive}, &errb
}

func TestResolveHostKeyChangeAnswers(t *testing.T) {
	for _, c := range []struct {
		answer      string
		wantDeleted bool
	}{
		{"e\n", true}, {"E\n", true}, {"evet\n", true}, {"  Evet  \n", true},
		{"\n", false}, {"h\n", false}, {"hayır\n", false}, {"y\n", false}, {"yes\n", false}, {"ee\n", false}, {"", false}, {"evett\n", false},
	} {
		w := newHKWorld(t)
		h, errb := hkIO(c.answer, true)
		got := resolveHostKeyChange(h, w.ch, w.known)
		left := len(sshsession.StoredFingerprints(w.file, "10.1.10.187"))
		if got != c.wantDeleted || (left == 0) != c.wantDeleted {
			t.Errorf("cevap %q: dönüş=%v, kalan kayıt=%d (silinmesi beklenen: %v)", c.answer, got, left, c.wantDeleted)
		}
		if len(sshsession.StoredFingerprints(w.file, w.other)) != 1 {
			t.Errorf("cevap %q: başka sunucunun kaydına dokunuldu", c.answer)
		}
		out := errb.String()
		for _, want := range []string{w.oldFP, w.newFP, w.file, "SUNUCUNUN KONSOLUNDA", "ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub"} {
			if !strings.Contains(out, want) {
				t.Errorf("cevap %q: çıktıda %q yok", c.answer, want)
			}
		}
		if c.wantDeleted {
			if !strings.Contains(out, "Eski kayıt silindi") || !strings.Contains(out, w.newFP) {
				t.Errorf("silindikten sonra bilgi eksik: %s", out)
			}
			if _, err := os.Stat(w.file + ".old"); err != nil {
				t.Error("yedek yazılmadı")
			}
		} else if !strings.Contains(out, "ssh-keygen -R") {
			t.Errorf("silinmediğinde elle komut gösterilmeli: %s", out)
		}
	}
}

func TestResolveHostKeyChangeRefusesToDeleteWhenUnsafe(t *testing.T) {
	// terminal değil: hiç sorulmaz, silinmez
	w := newHKWorld(t)
	h, errb := hkIO("e\n", false)
	if resolveHostKeyChange(h, w.ch, w.known) || len(sshsession.StoredFingerprints(w.file, "10.1.10.187")) != 1 || !strings.Contains(errb.String(), "terminal değil") {
		t.Errorf("etkileşimsiz: silindi ya da ileti yok: %s", errb.String())
	}
	// uyarıdaki dosya bu uygulamanın dosyası değil
	w = newHKWorld(t)
	h, errb = hkIO("e\n", true)
	if resolveHostKeyChange(h, w.ch, []string{"-o", "UserKnownHostsFile=" + filepath.Join(t.TempDir(), "baska")}) || len(sshsession.StoredFingerprints(w.file, "10.1.10.187")) != 1 || !strings.Contains(errb.String(), "kullandığı kayıt dosyası değil") {
		t.Errorf("başka dosya: silindi ya da ileti yok: %s", errb.String())
	}
	// kayıt bu ad altında bulunamadı (OldFPs boş)
	w = newHKWorld(t)
	w.ch.OldFPs = nil
	h, errb = hkIO("e\n", true)
	if resolveHostKeyChange(h, w.ch, w.known) || len(sshsession.StoredFingerprints(w.file, "10.1.10.187")) != 1 || !strings.Contains(errb.String(), "bulunamadı") {
		t.Errorf("kayıt yok: silindi ya da ileti yok: %s", errb.String())
	}
	// silme başarısız (dosyanın klasörü yazılamaz): hata gösterilir, true dönmez
	w = newHKWorld(t)
	dir := filepath.Dir(w.file)
	os.Chmod(dir, 0o500)
	defer os.Chmod(dir, 0o700)
	h, errb = hkIO("e\n", true)
	if resolveHostKeyChange(h, w.ch, w.known) {
		t.Error("silme başarısızken true döndü")
	}
	if !strings.Contains(errb.String(), "silinemedi") && !strings.Contains(errb.String(), "Eski kayıt silinemedi") {
		t.Errorf("silme hatası gösterilmedi: %s", errb.String())
	}
}

func TestOpenWithHostKeyRecoveryFlow(t *testing.T) {
	// ilk deneme başarılı: yoklama hiç yapılmaz
	w := newHKWorld(t)
	opens, detects := 0, 0
	h, _ := hkIO("e\n", true)
	r := openWithHostKeyRecovery(func() bool { opens++; return true }, func() *sshsession.HostKeyChange { detects++; return w.ch }, h, w.known)
	if r != sessionOK || opens != 1 || detects != 0 {
		t.Errorf("başarılı: sonuç=%v açma=%d yoklama=%d", r, opens, detects)
	}
	// başarısız, sebep anahtar değil: genel hata, tek deneme
	opens, detects = 0, 0
	r = openWithHostKeyRecovery(func() bool { opens++; return false }, func() *sshsession.HostKeyChange { detects++; return nil }, h, w.known)
	if r != sessionFailed || opens != 1 || detects != 1 {
		t.Errorf("genel hata: sonuç=%v açma=%d yoklama=%d", r, opens, detects)
	}
	// anahtar değişmiş, kullanıcı hayır dedi: yeniden denenmez
	opens = 0
	h, _ = hkIO("h\n", true)
	r = openWithHostKeyRecovery(func() bool { opens++; return false }, func() *sshsession.HostKeyChange { return w.ch }, h, w.known)
	if r != sessionHostKey || opens != 1 || len(sshsession.StoredFingerprints(w.file, "10.1.10.187")) != 1 {
		t.Errorf("hayır: sonuç=%v açma=%d", r, opens)
	}
	// anahtar değişmiş, kullanıcı evet dedi, kayıt silindikten sonra açılır: tam bir yeniden deneme
	w = newHKWorld(t)
	opens = 0
	h, _ = hkIO("e\n", true)
	r = openWithHostKeyRecovery(func() bool {
		opens++
		// gerçek ssh gibi: kayıt hâlâ varsa ve anahtar farklıysa reddeder
		return len(sshsession.StoredFingerprints(w.file, "10.1.10.187")) == 0
	}, func() *sshsession.HostKeyChange { return w.ch }, h, w.known)
	if r != sessionOK || opens != 2 {
		t.Errorf("evet: sonuç=%v açma=%d (2 bekleniyordu)", r, opens)
	}
	// silindikten sonra da açılmazsa: genel hata ve DÖNGÜ YOK (toplam 2 deneme)
	w = newHKWorld(t)
	opens = 0
	h, _ = hkIO("e\n", true)
	r = openWithHostKeyRecovery(func() bool { opens++; return false }, func() *sshsession.HostKeyChange { return w.ch }, h, w.known)
	if r != sessionFailed || opens != 2 {
		t.Errorf("silindikten sonra başarısız: sonuç=%v açma=%d (2 bekleniyordu)", r, opens)
	}
}

// hkCapture: f çalışırken os.Stderr'i yakalar (sessionOpenCommand doğrudan ona yazar).
func hkCapture(t *testing.T, f func() (int, bool)) (rc int, handled bool, stdout, stderr string) {
	t.Helper()
	oldOut, oldErr := os.Stdout, os.Stderr
	ro, wo, _ := os.Pipe()
	re, we, _ := os.Pipe()
	os.Stdout, os.Stderr = wo, we
	outC, errC := make(chan string), make(chan string)
	go func() { b, _ := io.ReadAll(ro); outC <- string(b) }()
	go func() { b, _ := io.ReadAll(re); errC <- string(b) }()
	defer func() { os.Stdout, os.Stderr = oldOut, oldErr }()
	rc, handled = f()
	wo.Close()
	we.Close()
	os.Stdout, os.Stderr = oldOut, oldErr
	return rc, handled, <-outC, <-errC
}

// sessionOpenCommand'ın uçtan uca bağlantısı (sahte ssh): yoklama değişmiş anahtar uyarısı verirse özel ileti, başka bir hata verirse eski genel ipucu.
func TestSessionOpenCommandPicksTheRightMessage(t *testing.T) {
	hkKeygen(t)
	sockDir, err := os.MkdirTemp("/tmp", "kl-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(sockDir)
	t.Setenv("KEYLAB_SSH_SESSIONS", sockDir)

	bin := t.TempDir()
	probeOut := filepath.Join(t.TempDir(), "probe.txt")
	script := "#!/bin/sh\nfor a in \"$@\"; do [ \"$a\" = \"BatchMode=yes\" ] && cat \"$FAKE_PROBE_OUT\" >&2; done\nexit 255\n"
	os.WriteFile(filepath.Join(bin, "ssh"), []byte(script), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("FAKE_PROBE_OUT", probeOut)

	oldLine, oldFP := hkKey(t)
	kh := filepath.Join(t.TempDir(), "known_hosts")
	os.WriteFile(kh, []byte("10.1.10.187 "+oldLine+"\n"), 0o600)
	t.Setenv("KEYLAB_KNOWN_HOSTS", kh)

	servers := t.TempDir()
	os.MkdirAll(filepath.Join(servers, "ubuntutest"), 0o700)
	keyFile := filepath.Join(servers, "ubuntutest", "id_ed25519_ubuntutest")
	os.WriteFile(keyFile, []byte("x"), 0o600)
	os.WriteFile(filepath.Join(servers, "ubuntutest", "server.env"), []byte("IP=10.1.10.187\nUSER=syhgorath\nPORT=22\nKEY="+keyFile+"\n"), 0o600)

	warn := strings.ReplaceAll(`@    WARNING: REMOTE HOST IDENTIFICATION HAS CHANGED!     @
The fingerprint for the ED25519 key sent by the remote host is
SHA256:+kgvXFhH0hdpVLUQhIONkSVLYUhaWKFtYx9A+gSh84M.
Offending ED25519 key in KH:1
Host key verification failed.
`, "KH", kh)
	os.WriteFile(probeOut, []byte(warn), 0o600)
	rc, _, _, errOut := hkCapture(t, func() (int, bool) { return sessionOpenCommand([]string{servers, "ubuntutest"}), true })
	if rc != 1 {
		t.Errorf("rc=%d", rc)
	}
	for _, want := range []string{"SSH anahtarı değişmiş", oldFP, "SHA256:+kgvXFhH0hdpVLUQhIONkSVLYUhaWKFtYx9A+gSh84M", "sunucunun SSH anahtarı kayıtlıdan farklı"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("çıktıda %q yok:\n%s", want, errOut)
		}
	}
	if strings.Contains(errOut, "knock ayarını kontrol") {
		t.Errorf("anahtar hatasında yanıltıcı genel ipucu çıkmamalı:\n%s", errOut)
	}
	if len(sshsession.StoredFingerprints(kh, "10.1.10.187")) != 1 {
		t.Error("terminal olmadan kayıt silindi")
	}

	// başka bir sebep (zaman aşımı): eski genel ipucu, anahtar bloğu yok
	os.WriteFile(probeOut, []byte("ssh: connect to host 10.1.10.187 port 22: Operation timed out\n"), 0o600)
	rc, _, _, errOut = hkCapture(t, func() (int, bool) { return sessionOpenCommand([]string{servers, "ubuntutest"}), true })
	if rc != 1 || !strings.Contains(errOut, "knock ayarını kontrol") || strings.Contains(errOut, "SSH anahtarı değişmiş") {
		t.Errorf("genel hata yolu: rc=%d\n%s", rc, errOut)
	}
}

// Silinen anahtar kaydı denetim dosyasına parmak izleriyle geçer; "hayır" denirse hiçbir şey yazılmaz.
func TestHostKeyRemovalIsAudited(t *testing.T) {
	for _, answer := range []string{"h\n", "e\n"} {
		w := newHKWorld(t)
		log := filepath.Join(t.TempDir(), "state", "terminal-audit.log")
		h, _ := hkIO(answer, true)
		h.removed = stdHostKeyIO(log, "web1").removed
		ok := resolveHostKeyChange(h, w.ch, w.known)
		b, _ := os.ReadFile(log)
		if !ok && len(b) != 0 {
			t.Errorf("silinmeden yazıldı: %s", b)
		}
		if want := "\thostkey-removed\tweb1\t10.1.10.187 " + w.oldFP + " -> " + w.newFP + "\n"; ok && !strings.HasSuffix(string(b), want) {
			t.Errorf("denetim satırı yanlış: %q", b)
		}
		if ok != (answer == "e\n") {
			t.Errorf("%q -> %v", answer, ok)
		}
	}
	stdHostKeyIO("", "web1").removed(&sshsession.HostKeyChange{}) // durum klasörü yok: sessizce geçer
}
