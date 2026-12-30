// Package sftp, dosya aktarımı için küçük bir SFTP (sürüm 3) istemcisidir. Bağlantıyı kendisi kurmaz: `ssh -s … sftp` sürecinin
// girdi/çıktısı üstünden konuşur; anahtar, host key ve ortak oturum bu yüzden KeyLab'ın diğer ssh çağrılarıyla aynıdır.
// `sftp` programının çıktısı ayrıştırılmaz: dosya adları olduğu gibi gelir, ilerleme ve "üzerine yazma" denetimi kesindir.
// Sunucudan gelen her uzunluk denetlenir; silme yalnız Remove iledir (çağıran yalnız kendi geçici dosyası için kullanır).
package sftp

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

const (
	pInit, pVersion                      = 1, 2
	pOpen, pClose, pRead, pWrite, pLstat = 3, 4, 5, 6, 7
	pFsetstat, pOpendir, pReaddir        = 10, 11, 12
	pRemove, pMkdir, pRealpath, pStat    = 13, 14, 16, 17
	pRename                              = 18
	pStatus, pHandle, pData, pName       = 101, 102, 103, 104
	pAttrs, pExtended                    = 105, 200
	aSize, aUIDGID, aPerm, aTime, aExt   = 1, 2, 4, 8, 1 << 31
	fRead, fWrite, fCreat, fExcl         = 1, 2, 8, 0x20
	maxPacket                            = 1 << 20
	chunk                                = 32 << 10 // bütün sunucuların kabul ettiği parça boyu
	window                               = 32       // yanıtı beklenmeden gönderilen parça sayısı
	posixRename                          = "posix-rename@openssh.com"
)

// ErrProtocol: sunucunun yanıtı SFTP'ye uymuyor.
var ErrProtocol = errors.New("sunucudan beklenmeyen SFTP yanıtı")

// StatusError: sunucunun reddi. Is ile os.ErrNotExist ve os.ErrPermission'a karşılık gelir.
type StatusError struct {
	Code uint32
	Msg  string
}

func (e *StatusError) Error() string {
	switch e.Code {
	case 2:
		return "sunucuda böyle bir dosya ya da klasör yok"
	case 3:
		return "sunucuda bu işlem için izin yok"
	}
	if e.Msg != "" && e.Msg != "Failure" {
		return "sunucu reddetti: " + e.Msg
	}
	return "sunucu işlemi yapamadı"
}

func (e *StatusError) Is(t error) bool {
	return e.Code == 2 && t == os.ErrNotExist || e.Code == 3 && t == os.ErrPermission
}

// Attr: dosya özellikleri; Mode POSIX st_mode'dur (tür + izin).
type Attr struct {
	Size  uint64
	Mode  uint32
	Mtime uint32
}

func (a Attr) IsDir() bool     { return a.Mode&0o170000 == 0o040000 }
func (a Attr) IsRegular() bool { return a.Mode&0o170000 == 0o100000 }
func (a Attr) IsLink() bool    { return a.Mode&0o170000 == 0o120000 }

// Entry: klasör listesindeki ad.
type Entry struct {
	Name string
	Attr
}

type reply struct {
	typ  byte
	body []byte
}

// Client, tek bağlantıdır; birden çok goroutine kullanabilir.
type Client struct {
	w     io.Writer
	close func() error
	ext   map[string]bool

	wmu  sync.Mutex
	mu   sync.Mutex
	next uint32
	wait map[uint32]chan reply
	err  error
	once sync.Once
}

// New, el sıkışmayı yapar. closeFn bağlantıyı (süreci) kapatır; hata olursa da çağrılır.
func New(r io.Reader, w io.Writer, closeFn func() error) (*Client, error) {
	c := &Client{w: w, close: closeFn, wait: map[uint32]chan reply{}, ext: map[string]bool{}}
	err := c.write([]byte{pInit, 0, 0, 0, 3})
	var p []byte
	if err == nil {
		p, err = readPacket(r)
	}
	if err == nil && (len(p) < 5 || p[0] != pVersion || binary.BigEndian.Uint32(p[1:]) < 3) {
		err = ErrProtocol
	}
	if err != nil {
		_ = c.Close()
		return nil, err
	}
	for d := (dec{b: p[5:]}); len(d.b) > 0 && !d.bad; {
		name := d.str()
		_ = d.str()
		c.ext[name] = true
	}
	go c.readLoop(r)
	return c, nil
}

// Close bağlantıyı kapatır; bekleyen istekler hata ile döner.
func (c *Client) Close() (err error) {
	c.once.Do(func() { err = c.close() })
	c.fail(io.ErrClosedPipe)
	return err
}

// Err: bağlantı koptuysa nedeni.
func (c *Client) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

func (c *Client) fail(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err == nil {
		c.err = fmt.Errorf("bağlantı kapandı: %w", err)
	}
	for id, ch := range c.wait {
		delete(c.wait, id)
		close(ch)
	}
}

func readPacket(r io.Reader) ([]byte, error) {
	var h [4]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(h[:])
	if n < 1 || n > maxPacket {
		return nil, ErrProtocol
	}
	b := make([]byte, n)
	_, err := io.ReadFull(r, b)
	return b, err
}

func (c *Client) readLoop(r io.Reader) {
	for {
		p, err := readPacket(r)
		if err == nil && len(p) < 5 {
			err = ErrProtocol
		}
		if err != nil {
			c.fail(err)
			return
		}
		id := binary.BigEndian.Uint32(p[1:])
		c.mu.Lock()
		ch := c.wait[id]
		delete(c.wait, id)
		c.mu.Unlock()
		if ch != nil {
			ch <- reply{p[0], p[5:]} // tampon 1: beklemez
		}
	}
}

func (c *Client) write(body []byte) error {
	b := binary.BigEndian.AppendUint32(make([]byte, 0, len(body)+4), uint32(len(body)))
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_, err := c.w.Write(append(b, body...))
	return err
}

func str(b []byte, s string) []byte {
	return append(binary.BigEndian.AppendUint32(b, uint32(len(s))), s...)
}

// send isteği yollar; yanıt dönen kanaldan bir kez gelir (kanal kapanırsa bağlantı kopmuştur).
func (c *Client) send(typ byte, body []byte) (chan reply, error) {
	ch := make(chan reply, 1)
	c.mu.Lock()
	if c.err != nil {
		defer c.mu.Unlock()
		return nil, c.err
	}
	c.next++
	id := c.next
	c.wait[id] = ch
	c.mu.Unlock()
	if err := c.write(append(binary.BigEndian.AppendUint32([]byte{typ}, id), body...)); err != nil {
		c.fail(err)
		return nil, c.Err()
	}
	return ch, nil
}

func (c *Client) recv(ch chan reply) (reply, error) {
	r, ok := <-ch
	if !ok {
		return r, c.Err()
	}
	return r, nil
}

func (c *Client) call(typ byte, body []byte, want byte) (*dec, error) {
	ch, err := c.send(typ, body)
	if err != nil {
		return nil, err
	}
	return c.expect(ch, want)
}

func (c *Client) expect(ch chan reply, want byte) (*dec, error) {
	r, err := c.recv(ch)
	if err != nil {
		return nil, err
	}
	d := &dec{b: r.body}
	if r.typ == pStatus {
		code, msg := d.u32(), d.str()
		if d.bad && len(r.body) < 4 {
			return nil, ErrProtocol
		}
		if code == 1 {
			return nil, io.EOF
		}
		if code != 0 {
			return nil, &StatusError{code, clean(msg)}
		}
		if want == pStatus {
			return d, nil
		}
		return nil, ErrProtocol
	}
	if r.typ != want {
		return nil, ErrProtocol
	}
	return d, nil
}

// clean: sunucu iletisi arayüze gider; denetim karakterleri atılır, uzunluk sınırlanır.
func clean(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if r >= 32 && r != 127 && len(out) < 160 {
			out = append(out, r)
		}
	}
	return string(out)
}

type dec struct {
	b   []byte
	bad bool
}

func (d *dec) take(n uint32) []byte {
	if d.bad || uint64(n) > uint64(len(d.b)) {
		d.bad, d.b = true, nil
		return nil
	}
	v := d.b[:n]
	d.b = d.b[n:]
	return v
}

func (d *dec) u32() uint32 {
	if v := d.take(4); v != nil {
		return binary.BigEndian.Uint32(v)
	}
	return 0
}
func (d *dec) str() string { return string(d.take(d.u32())) }

func (d *dec) attr() (a Attr) {
	f := d.u32()
	if f&aSize != 0 {
		if v := d.take(8); v != nil {
			a.Size = binary.BigEndian.Uint64(v)
		}
	}
	if f&aUIDGID != 0 {
		d.take(8)
	}
	if f&aPerm != 0 {
		a.Mode = d.u32()
	}
	if f&aTime != 0 {
		d.u32()
		a.Mtime = d.u32()
	}
	if f&aExt != 0 {
		for n := d.u32(); n > 0 && !d.bad; n-- {
			_, _ = d.str(), d.str()
		}
	}
	return a
}

func (c *Client) attrOf(typ byte, p string) (Attr, error) {
	d, err := c.call(typ, str(nil, p), pAttrs)
	if err != nil {
		return Attr{}, err
	}
	a := d.attr()
	if d.bad {
		return Attr{}, ErrProtocol
	}
	return a, nil
}

func (c *Client) Stat(p string) (Attr, error)  { return c.attrOf(pStat, p) }
func (c *Client) Lstat(p string) (Attr, error) { return c.attrOf(pLstat, p) }

// RealPath: "." giriş yapılan klasördür.
func (c *Client) RealPath(p string) (string, error) {
	d, err := c.call(pRealpath, str(nil, p), pName)
	if err != nil {
		return "", err
	}
	n, name := d.u32(), d.str()
	if d.bad || n < 1 || name == "" {
		return "", ErrProtocol
	}
	return name, nil
}

func (c *Client) handle(typ byte, body []byte) (string, error) {
	d, err := c.call(typ, body, pHandle)
	if err != nil {
		return "", err
	}
	h := d.str()
	if d.bad {
		return "", ErrProtocol
	}
	return h, nil
}

func (c *Client) closeHandle(h string) error {
	_, err := c.call(pClose, str(nil, h), pStatus)
	return err
}

// ReadDir en çok max ad okur ("." ve ".." hariç); more: liste kesildi.
func (c *Client) ReadDir(p string, max int) (out []Entry, more bool, err error) {
	h, err := c.handle(pOpendir, str(nil, p))
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = c.closeHandle(h) }()
	for {
		d, err := c.call(pReaddir, str(nil, h), pName)
		if err == io.EOF {
			return out, false, nil
		}
		if err != nil {
			return nil, false, err
		}
		n := d.u32()
		if n == 0 {
			return nil, false, ErrProtocol // boş yanıt sonsuz döngü olurdu
		}
		for ; n > 0; n-- {
			e := Entry{Name: d.str()}
			_ = d.str() // "ls -l" satırı: kullanılmaz
			e.Attr = d.attr()
			if d.bad {
				return nil, false, ErrProtocol
			}
			if e.Name == "." || e.Name == ".." {
				continue
			}
			if len(out) >= max {
				return out, true, nil
			}
			out = append(out, e)
		}
	}
}

// Mkdir yeni klasör açar (izinleri sunucunun umask'i belirler).
func (c *Client) Mkdir(p string) error {
	_, err := c.call(pMkdir, binary.BigEndian.AppendUint32(str(nil, p), 0), pStatus)
	return err
}

func (c *Client) Remove(p string) error {
	_, err := c.call(pRemove, str(nil, p), pStatus)
	return err
}

// Rename: hedef varsa BAŞARISIZ olur (SFTP 3 kuralı).
func (c *Client) Rename(from, to string) error {
	_, err := c.call(pRename, str(str(nil, from), to), pStatus)
	return err
}

// CanReplace: sunucu var olan dosyanın yerine tek adımda geçmeyi destekliyor mu.
func (c *Client) CanReplace() bool { return c.ext[posixRename] }

// Replace: from, to'nun yerine tek adımda geçer.
func (c *Client) Replace(from, to string) error {
	_, err := c.call(pExtended, str(str(str(nil, posixRename), from), to), pStatus)
	return err
}

// Upload, r'nin tamamını YENİ bir dosyaya yazar (varsa hata). perm: izin bitleri; mtime 0 değilse değiştirilme zamanı.
// progress her onaylanan parçada çağrılır; hata dönerse aktarım durur. created: dosya açıldı (hata durumunda çağıran silmeli).
func (c *Client) Upload(p string, r io.Reader, perm uint32, mtime time.Time, progress func(n int) error) (created bool, err error) {
	b := binary.BigEndian.AppendUint32(str(nil, p), fWrite|fCreat|fExcl)
	b = binary.BigEndian.AppendUint32(b, aPerm)
	b = binary.BigEndian.AppendUint32(b, 0o600)
	h, err := c.handle(pOpen, b)
	if err != nil {
		return false, err
	}
	closed := false
	defer func() {
		if !closed {
			_ = c.closeHandle(h)
		}
	}()
	type part struct {
		ch chan reply
		n  int
	}
	var q []part
	ack := func() error {
		x := q[0]
		q = q[1:]
		if _, err := c.expect(x.ch, pStatus); err != nil {
			if err == io.EOF {
				err = ErrProtocol
			}
			return err
		}
		return progress(x.n)
	}
	buf, off := make([]byte, chunk), uint64(0)
	for {
		n, rerr := io.ReadFull(r, buf)
		if n > 0 {
			b := binary.BigEndian.AppendUint64(str(nil, h), off)
			ch, err := c.send(pWrite, str(b, string(buf[:n])))
			if err != nil {
				return true, err
			}
			off += uint64(n)
			q = append(q, part{ch, n})
		}
		if rerr != nil && rerr != io.EOF && rerr != io.ErrUnexpectedEOF {
			return true, rerr
		}
		for len(q) > 0 && (len(q) >= window || rerr != nil) {
			if err := ack(); err != nil {
				return true, err
			}
		}
		if rerr != nil {
			break
		}
	}
	// izin ve zaman en sonda; bazı sunucular desteklemez: içerik tamamsa aktarım başarılıdır
	flags := uint32(aPerm)
	if !mtime.IsZero() {
		flags |= aTime
	}
	b = binary.BigEndian.AppendUint32(str(nil, h), flags)
	b = binary.BigEndian.AppendUint32(b, perm&0o777)
	if !mtime.IsZero() {
		b = binary.BigEndian.AppendUint32(b, uint32(mtime.Unix()))
		b = binary.BigEndian.AppendUint32(b, uint32(mtime.Unix()))
	}
	if _, err := c.call(pFsetstat, b, pStatus); err != nil && c.Err() != nil {
		return true, err
	}
	closed = true
	return true, c.closeHandle(h) // dolu disk/kota bazen yalnız kapanışta görünür
}

// Download, dosyayı sırayla w'ye yazar. size yalnız kaç parça isteneceğini belirler; dosya sonuna kadar okunur.
func (c *Client) Download(p string, size uint64, w io.Writer, progress func(n int) error) error {
	h, err := c.handle(pOpen, binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint32(str(nil, p), fRead), 0))
	if err != nil {
		return err
	}
	defer func() { _ = c.closeHandle(h) }()
	read := func(off uint64, n uint32) (chan reply, error) {
		return c.send(pRead, binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint64(str(nil, h), off), n))
	}
	type part struct {
		ch  chan reply
		off uint64
	}
	var q []part
	next, pos := uint64(0), uint64(0)
	for {
		for len(q) < window && (len(q) == 0 || next < size) {
			ch, err := read(next, chunk)
			if err != nil {
				return err
			}
			q = append(q, part{ch, next})
			next += chunk
		}
		x := q[0]
		q = q[1:]
		for got := uint32(0); got < chunk; {
			d, err := c.expect(x.ch, pData)
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return err
			}
			data := d.take(d.u32())
			if d.bad || len(data) == 0 || uint32(len(data)) > chunk-got {
				return ErrProtocol
			}
			if _, err := w.Write(data); err != nil {
				return err
			}
			got += uint32(len(data))
			pos += uint64(len(data))
			if err := progress(len(data)); err != nil {
				return err
			}
			if got < chunk { // kısa yanıt: parçanın kalanı ayrıca istenir
				if x.ch, err = read(pos, chunk-got); err != nil {
					return err
				}
			}
		}
	}
}
