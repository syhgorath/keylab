package sftp

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Gerçek OpenSSH sftp-server ile (ağ yok: süreç doğrudan başlatılır).
func realServer(t *testing.T) *Client {
	t.Helper()
	bin := ""
	for _, p := range []string{"/usr/libexec/sftp-server", "/usr/lib/openssh/sftp-server", "/usr/libexec/openssh/sftp-server", "/usr/lib/ssh/sftp-server"} {
		if _, err := os.Stat(p); err == nil {
			bin = p
		}
	}
	if bin == "" {
		t.Skip("sftp-server yok")
	}
	cmd := exec.Command(bin)
	in, _ := cmd.StdinPipe()
	out, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	c, err := New(out, in, func() error { _ = in.Close(); _ = cmd.Process.Kill(); _ = cmd.Wait(); return nil })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func none(int) error { return nil }

func TestRealServerRoundTrip(t *testing.T) {
	c, dir := realServer(t), t.TempDir()
	for _, size := range []int{0, 1, chunk - 1, chunk, chunk + 1, chunk*window*3 + 7} {
		data := make([]byte, size)
		for i := range data {
			data[i] = byte(i * 31 >> 3)
		}
		p, sent := filepath.Join(dir, "a b'ğ\n"+string(rune('a'+size%7))+time.Now().Format("150405.000000000")), 0
		when := time.Unix(1700000000, 0)
		if made, err := c.Upload(p, bytes.NewReader(data), 0o640, when, func(n int) error { sent += n; return nil }); err != nil || !made || sent != size {
			t.Fatalf("%d bayt yükleme: made=%v sent=%d err=%v", size, made, sent, err)
		}
		st, err := os.Stat(p)
		if err != nil || st.Mode().Perm() != 0o640 || !st.ModTime().Equal(when) {
			t.Fatalf("izin/zaman: %v %v", st, err)
		}
		for _, claim := range []uint64{uint64(size), 0, uint64(size) * 2} { // boyut yanlış bildirilse de içerik tam
			var b bytes.Buffer
			if err := c.Download(p, claim, &b, none); err != nil || !bytes.Equal(b.Bytes(), data) {
				t.Fatalf("%d bayt indirme (bildirilen %d): %d geldi, err=%v", size, claim, b.Len(), err)
			}
		}
	}
	ents, more, err := c.ReadDir(dir, 3)
	if err != nil || !more || len(ents) != 3 {
		t.Errorf("liste sınırı: %d %v %v", len(ents), more, err)
	}
}

func TestRealServerNeverOverwrites(t *testing.T) {
	c, dir := realServer(t), t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	_ = os.WriteFile(a, []byte("eski"), 0o600)
	_ = os.WriteFile(b, []byte("yeni"), 0o600)
	if made, err := c.Upload(a, strings.NewReader("x"), 0o600, time.Time{}, none); err == nil || made {
		t.Error("var olan dosyaya yazıldı")
	}
	if err := c.Rename(b, a); err == nil {
		t.Error("Rename var olanı ezdi")
	}
	if got, _ := os.ReadFile(a); string(got) != "eski" {
		t.Fatalf("içerik değişti: %q", got)
	}
	if !c.CanReplace() || c.Replace(b, a) != nil {
		t.Fatal("Replace çalışmadı")
	}
	if got, _ := os.ReadFile(a); string(got) != "yeni" {
		t.Errorf("Replace içeriği: %q", got)
	}
	if _, err := c.Stat(b); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("yok hatası: %v", err)
	}
	stop := errors.New("dur")
	if made, err := c.Upload(b, bytes.NewReader(make([]byte, chunk*200)), 0o600, time.Time{}, func(int) error { return stop }); !made || err != stop {
		t.Errorf("iptal: %v %v", made, err)
	}
	if err := c.Remove(b); err != nil {
		t.Error(err)
	}
}

// Sahte sunucu: el sıkışmadan sonra her isteğe answer'ın verdiği paketi (tür + gövde) yollar.
func fake(t *testing.T, answer func(typ byte, body []byte) []byte) *Client {
	t.Helper()
	cr, sw := io.Pipe()
	sr, cw := io.Pipe()
	put := func(p []byte) { _, _ = sw.Write(append(binary.BigEndian.AppendUint32(nil, uint32(len(p))), p...)) }
	go func() {
		if _, err := readPacket(sr); err != nil {
			return
		}
		put([]byte{pVersion, 0, 0, 0, 3})
		for {
			p, err := readPacket(sr)
			if err != nil {
				return
			}
			r := answer(p[0], p[5:])
			if r == nil {
				_ = sw.Close()
				return
			}
			put(append(append([]byte{r[0]}, p[1:5]...), r[1:]...))
		}
	}()
	c, err := New(cr, cw, func() error { _ = cw.Close(); return cr.Close() })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestHostileReplies(t *testing.T) {
	u := func(n uint32) []byte { return binary.BigEndian.AppendUint32(nil, n) }
	handle := append([]byte{pHandle}, str(nil, "h")...)
	for name, bad := range map[string][]byte{
		"boş liste":           append([]byte{pName}, u(0)...),
		"uydurma ad sayısı":   append([]byte{pName}, u(1<<31)...),
		"taşan ad uzunluğu":   append(append([]byte{pName}, u(1)...), u(0xffffffff)...),
		"yanlış tür":          append([]byte{pData}, str(nil, "x")...),
		"kısa durum":          {pStatus, 0},
		"liste yerine başarı": append([]byte{pStatus}, u(0)...),
	} {
		c := fake(t, func(typ byte, _ []byte) []byte {
			if typ == pOpendir {
				return handle
			}
			return bad
		})
		if _, _, err := c.ReadDir("/", 10); err == nil {
			t.Errorf("%s: hata bekleniyordu", name)
		}
	}
	// istenenden uzun veri yazılmaz
	c := fake(t, func(typ byte, _ []byte) []byte {
		if typ == pOpen {
			return handle
		}
		return append([]byte{pData}, str(nil, strings.Repeat("x", chunk+1))...)
	})
	var b bytes.Buffer
	if err := c.Download("/x", 10, &b, none); err == nil || b.Len() != 0 {
		t.Errorf("uzun veri: err=%v, %d bayt yazıldı", err, b.Len())
	}
	// bağlantı koparsa istek asılı kalmaz ve Err dolar
	c = fake(t, func(byte, []byte) []byte { return nil })
	if _, err := c.Stat("/"); err == nil || c.Err() == nil {
		t.Errorf("kopuk bağlantı: %v %v", err, c.Err())
	}
	if _, err := New(strings.NewReader("\xff\xff\xff\xffHoşgeldiniz"), io.Discard, func() error { return nil }); err == nil {
		t.Error("SFTP olmayan karşılama kabul edildi")
	}
	if s := (&StatusError{4, clean("a\x1b[2J\nb")}).Error(); strings.ContainsAny(s, "\x1b\n") {
		t.Errorf("denetim karakteri geçti: %q", s)
	}
}

// Kısa yanıt veren sunucu: eksik kalan ayrıca istenir, sıra bozulmaz.
func TestDownloadShortReads(t *testing.T) {
	src := bytes.Repeat([]byte("0123456789abcdef"), 5000)
	c := fake(t, func(typ byte, body []byte) []byte {
		if typ != pRead {
			return append([]byte{pHandle}, str(nil, "h")...)
		}
		d := dec{b: body}
		_ = d.str()
		off, n := binary.BigEndian.Uint64(d.take(8)), d.u32()
		if off >= uint64(len(src)) {
			return append([]byte{pStatus}, binary.BigEndian.AppendUint32(nil, 1)...)
		}
		part := src[off:min(uint64(len(src)), off+uint64(min(n, 5001)))]
		return append([]byte{pData}, str(nil, string(part))...)
	})
	var b bytes.Buffer
	if err := c.Download("/x", uint64(len(src)), &b, none); err != nil || !bytes.Equal(b.Bytes(), src) {
		t.Fatalf("%d/%d bayt, err=%v", b.Len(), len(src), err)
	}
}
