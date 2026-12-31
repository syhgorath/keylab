package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"keylab/internal/sftp"
)

// Aktarım kuralları:
//   - Var olan dosyanın üzerine yalnız kullanıcı "üzerine yaz" derse yazılır. "ask" ile başlayan iş, çakışma varsa HİÇBİR ŞEY kopyalamadan durur.
//     Taramadan sonra beliren dosya da ezilmez (hedefe geçiş "varsa başarısız ol" işlemiyledir).
//   - Dosya önce aynı klasörde geçici adla yazılır (.keylab-….part), tamamlanınca yerine geçer: yarıda kalan aktarım var olan dosyayı bozmaz.
//     KeyLab'ın sildiği tek şey kendi geçici dosyasıdır.
//   - Sembolik bağlar ve özel dosyalar aktarılmaz, sayılıp bildirilir. Klasör klasörün üstüne gelirse içerik birleşir, hedefteki fazlalık silinmez.

const (
	maxXferItems = 100000
	maxXferDepth = 64
	maxNotes     = 30
)

type xferReq struct {
	Server, From, To, Exists string
	Up                       bool
	Names                    []string
}

type xferItem struct {
	rel, src, dst string
	dir           bool
	size          int64
	perm          uint32
	mtime         time.Time
	info          os.FileInfo // yerel kaynak: açılan dosya taranan dosya mı
	exists        bool        // hedefte aynı adda dosya/klasör var
	oldPerm       uint32
}

type xferView struct {
	ID        string   `json:"id"`
	Server    string   `json:"server"`
	Up        bool     `json:"up"`
	To        string   `json:"to"`
	State     string   `json:"state"` // "" | scan | copy | conflict | done | cancelled | error
	Files     int      `json:"files"`
	Done      int      `json:"done"`
	Bytes     int64    `json:"bytes"`
	Sent      int64    `json:"sent"`
	Current   string   `json:"current"`
	Conflicts []string `json:"conflicts"` // ilk maxNotes ad
	ConflictN int      `json:"conflictN"`
	Skipped   int      `json:"skipped"` // var olduğu için atlanan
	Failed    int      `json:"failed"`
	Notes     []string `json:"notes"`
	NoteN     int      `json:"noteN"`
	Error     string   `json:"error"`
}

type xfer struct {
	id     string
	req    xferReq
	cancel context.CancelFunc
	ended  chan struct{}
	seq    int64

	mu sync.Mutex
	v  xferView
}

func (x *xfer) view() xferView {
	x.mu.Lock()
	defer x.mu.Unlock()
	v := x.v
	v.Conflicts, v.Notes = append([]string{}, v.Conflicts...), append([]string{}, v.Notes...)
	return v
}

func (x *xfer) set(fn func(v *xferView)) {
	x.mu.Lock()
	defer x.mu.Unlock()
	fn(&x.v)
}

func (x *xfer) note(rel, why string) {
	x.set(func(v *xferView) {
		v.NoteN++
		if len(v.Notes) < maxNotes {
			v.Notes = append(v.Notes, rel+": "+why)
		}
	})
}

func (x *xfer) running() bool {
	select {
	case <-x.ended:
		return false
	default:
		return true
	}
}

// over: sonuç ekrana yazıldı; geriye yalnız bağlantının kapanması kaldı (running bu kısa sürede hâlâ true'dur).
func (x *xfer) over() bool {
	s := x.view().State
	return s != "scan" && s != "copy"
}

// xferBy: koşula uyan en yeni iş.
func (a *App) xferBy(ok func(*xfer) bool) (best *xfer) {
	a.files.mu.Lock()
	defer a.files.mu.Unlock()
	for _, x := range a.files.jobs {
		if ok(x) && (best == nil || x.seq > best.seq) {
			best = x
		}
	}
	return best
}

// runningFiles: süren aktarım sayısı (çıkış, güncelleme ve sunucu silme kapıları).
func (a *App) runningFiles() int {
	a.files.mu.Lock()
	defer a.files.mu.Unlock()
	n := 0
	for _, x := range a.files.jobs {
		if x.running() {
			n++
		}
	}
	return n
}

// stopFiles: aktarımları iptal eder, geçici dosyalarını toplamaları için kısa süre bekler, gezinme bağlantılarını kapatır (çıkış).
func (a *App) stopFiles() {
	a.files.mu.Lock()
	var run []*xfer
	for _, x := range a.files.jobs {
		if x.running() {
			run = append(run, x)
		}
	}
	a.files.mu.Unlock()
	for _, x := range run {
		x.cancel()
	}
	limit := time.After(4 * time.Second)
	for _, x := range run {
		select {
		case <-x.ended:
		case <-limit:
			limit = time.After(0)
		}
	}
	a.closeFileConns()
}

func (a *App) startXfer(req xferReq) (*xfer, int, error) {
	bad := func(s string) (*xfer, int, error) { return nil, http.StatusBadRequest, errors.New(s) }
	if !reName.MatchString(req.Server) || len(req.Names) == 0 || len(req.Names) > maxListing {
		return bad("geçersiz istek")
	}
	if req.Exists != "ask" && req.Exists != "overwrite" && req.Exists != "skip" {
		return bad("geçersiz istek")
	}
	for _, n := range req.Names {
		if !safeName(n) {
			return bad("geçersiz dosya adı")
		}
	}
	local, remote := &req.From, req.To
	if !req.Up {
		local, remote = &req.To, req.From
	}
	if !path.IsAbs(remote) {
		return bad("geçersiz istek")
	}
	fence := a.localFence()
	dir, err := fence.resolve(*local)
	if err != nil {
		return nil, http.StatusConflict, err
	}
	*local = dir
	if code, err := a.requireSession(req.Server); err != nil {
		return nil, code, err
	}

	ctx, cancel := context.WithCancel(context.Background())
	x := &xfer{id: randHex(8), req: req, cancel: cancel, ended: make(chan struct{}), seq: time.Now().UnixNano()}
	x.v = xferView{ID: x.id, Server: req.Server, Up: req.Up, To: req.To, State: "scan"}
	a.files.mu.Lock()
	defer a.files.mu.Unlock()
	if a.files.jobs == nil {
		a.files.jobs = map[string]*xfer{}
	}
	for id, o := range a.files.jobs {
		if o.req.Server != req.Server {
			continue
		}
		if o.running() && !o.over() {
			cancel()
			return nil, http.StatusConflict, errors.New("bu sunucuda bir aktarım sürüyor; bitmesini bekleyin ya da iptal edin")
		}
		delete(a.files.jobs, id) // sunucu başına yalnız son iş tutulur
	}
	a.files.jobs[x.id] = x
	go a.runXfer(ctx, x, fence)
	return x, 0, nil
}

func (a *App) runXfer(ctx context.Context, x *xfer, fence *localFence) {
	defer close(x.ended)
	defer x.cancel()
	end := func(state string, err error) {
		x.set(func(v *xferView) {
			v.State, v.Current = state, ""
			if err != nil {
				v.Error = err.Error()
			}
		})
		ev, v := "files:download", x.view()
		if x.req.Up {
			ev = "files:upload"
		}
		if state != "conflict" { // dosya adları kayda yazılmaz
			a.auditTerm(ev, x.req.Server, fmt.Sprintf("%s %d/%d dosya", state, v.Done, v.Files))
		}
	}
	c, _, err := a.dialFiles(ctx, x.req.Server)
	if err != nil {
		if ctx.Err() != nil {
			end("cancelled", nil)
			return
		}
		end("error", err)
		return
	}
	defer c.Close()
	// iptal parçalar arasında görülür ve geçici dosya silinir; sunucu yanıt vermiyorsa bağlantı kesilir
	stop := context.AfterFunc(ctx, func() { time.AfterFunc(3*time.Second, func() { _ = c.Close() }) })
	defer stop()

	r := &xferRun{x: x, c: c.Client, ctx: ctx, fence: fence, seen: map[string]os.FileInfo{}}
	err = r.scan()
	if err == nil && x.req.Exists == "ask" && x.view().ConflictN > 0 {
		end("conflict", nil)
		return
	}
	if err == nil {
		x.set(func(v *xferView) { v.State = "copy" })
		err = r.copyAll()
	}
	switch {
	case ctx.Err() != nil:
		end("cancelled", nil)
	case err != nil:
		end("error", err)
	default:
		end("done", nil)
	}
}

type xferRun struct {
	x     *xfer
	c     *sftp.Client
	ctx   context.Context
	fence *localFence
	items []xferItem
	seen  map[string]os.FileInfo // indirirken hedefte bulunanlar (küçük harfli yol →)
}

// fatal: tek dosyanın değil bütün aktarımın hatası mı (iptal, kopan bağlantı, dolu disk).
func (r *xferRun) fatal(err error) error {
	switch {
	case r.ctx.Err() != nil:
		return r.ctx.Err()
	case r.c.Err() != nil:
		return errors.New("sunucuyla bağlantı koptu; sunucuda .keylab- ile başlayan yarım bir dosya kalmış olabilir")
	case errors.Is(err, syscall.ENOSPC):
		return errors.New("bu bilgisayarda disk dolu")
	}
	return nil
}

func (r *xferRun) scan() error {
	for _, n := range r.x.req.Names {
		var err error
		if r.x.req.Up {
			err = r.scanLocal(n, filepath.Join(r.x.req.From, n), path.Join(r.x.req.To, n), true, 0)
		} else {
			src := path.Join(r.x.req.From, n)
			at, e := r.c.Lstat(src)
			if e != nil {
				if err = r.fatal(e); err == nil {
					r.failed(n, e)
				}
			} else {
				err = r.scanRemote(n, src, filepath.Join(r.x.req.To, n), at, true, 0)
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (r *xferRun) failed(rel string, err error) {
	r.x.set(func(v *xferView) { v.Failed++ })
	r.x.note(rel, err.Error())
}

// add: öğeyi listeye koyar; false ise atlandı (nedeni yazıldı). at: hedefte bulunan.
func (r *xferRun) add(it xferItem, found, foundDir, foundFile bool) (bool, error) {
	if err := r.fatal(nil); err != nil {
		return false, err
	}
	if len(r.items) >= maxXferItems {
		return false, fmt.Errorf("seçim çok büyük (%d öğeden fazla); daha küçük parçalarla aktarın", maxXferItems)
	}
	if found && (it.dir && !foundDir || !it.dir && !foundFile) {
		r.failed(it.rel, errors.New("hedefte aynı adda başka türde bir öğe var"))
		return false, nil
	}
	it.exists = found
	clash := found && !it.dir
	if clash && r.x.req.Exists == "skip" {
		r.x.set(func(v *xferView) { v.Skipped++ })
		return false, nil
	}
	r.items = append(r.items, it)
	r.x.set(func(v *xferView) {
		if clash {
			v.ConflictN++
			if len(v.Conflicts) < maxNotes {
				v.Conflicts = append(v.Conflicts, it.rel)
			}
		}
		if !it.dir {
			v.Files++
			v.Bytes += it.size
		}
	})
	return true, nil
}

func (r *xferRun) scanLocal(rel, src, dst string, probe bool, depth int) error {
	if depth > maxXferDepth {
		return errors.New("klasörler çok iç içe")
	}
	src, err := r.fence.within(src)
	if err != nil {
		r.failed(rel, err)
		return nil
	}
	st, err := os.Lstat(src)
	switch {
	case err != nil:
		r.failed(rel, localErr(err))
		return nil
	case st.Mode()&os.ModeSymlink != 0:
		r.x.note(rel, "sembolik bağ, aktarılmadı")
		return nil
	case !st.IsDir() && !st.Mode().IsRegular():
		r.x.note(rel, "özel dosya, aktarılmadı")
		return nil
	case r.fence.is(src):
		r.failed(rel, errBlocked)
		return nil
	}
	it := xferItem{rel: rel, src: src, dst: dst, dir: st.IsDir(), size: st.Size(), perm: uint32(st.Mode().Perm()), mtime: st.ModTime(), info: st}
	var at sftp.Attr
	found := false
	if probe { // üst klasör sunucuda yoksa altında da bir şey yoktur
		if at, err = r.c.Lstat(dst); err == nil {
			found = true
			if at.IsLink() { // bağın gösterdiği yere yazılır; bağ yerinde kalır
				if p, e := r.c.RealPath(dst); e == nil {
					if t, e := r.c.Stat(p); e == nil {
						at, it.dst = t, p
					}
				}
			}
			it.oldPerm = at.Mode & 0o777
		} else if !errors.Is(err, os.ErrNotExist) {
			if e := r.fatal(err); e != nil {
				return e
			}
			r.failed(rel, err)
			return nil
		}
	}
	ok, err := r.add(it, found, at.IsDir(), at.IsRegular())
	if err != nil || !ok || !it.dir {
		return err
	}
	ents, err := os.ReadDir(src)
	if err != nil {
		r.failed(rel, localErr(err))
		return nil
	}
	for _, e := range ents {
		if !safeName(e.Name()) {
			r.x.note(rel, "adı okunamayan bir öğe atlandı")
			continue
		}
		if err := r.scanLocal(rel+"/"+e.Name(), filepath.Join(src, e.Name()), path.Join(it.dst, e.Name()), found, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func (r *xferRun) scanRemote(rel, src, dst string, at sftp.Attr, probe bool, depth int) error {
	if depth > maxXferDepth {
		return errors.New("klasörler çok iç içe")
	}
	dst, err := r.fence.within(dst)
	if err != nil {
		r.failed(rel, err)
		return nil
	}
	switch {
	case at.IsLink():
		r.x.note(rel, "sembolik bağ, aktarılmadı")
		return nil
	case !at.IsDir() && !at.IsRegular():
		r.x.note(rel, "özel dosya, aktarılmadı")
		return nil
	case r.fence.is(dst):
		r.failed(rel, errBlocked)
		return nil
	}
	it := xferItem{rel: rel, src: src, dst: dst, dir: at.IsDir(), size: int64(at.Size), perm: at.Mode & 0o777, mtime: time.Unix(int64(at.Mtime), 0)}
	found, isDir, isFile := false, false, false
	if probe {
		if st, err := os.Lstat(dst); err == nil {
			found = true
			// büyük/küçük harf ayırmayan diskte "A" ve "a" aynı dosyadır: ikincisi birincinin üstüne inmesin
			k := strings.ToLower(dst)
			if old := r.seen[k]; old != nil && os.SameFile(old, st) {
				r.failed(rel, errors.New("bu klasörde yalnız büyük/küçük harfi farklı bir ad daha var"))
				return nil
			}
			r.seen[k] = st
			if st.Mode()&os.ModeSymlink != 0 {
				p, err := r.fence.resolve(dst)
				if err != nil {
					r.failed(rel, err)
					return nil
				}
				if st, err = os.Stat(p); err != nil {
					r.failed(rel, localErr(err))
					return nil
				}
				it.dst = p
			}
			isDir, isFile, it.oldPerm = st.IsDir(), st.Mode().IsRegular(), uint32(st.Mode().Perm())
		} else if !errors.Is(err, os.ErrNotExist) {
			r.failed(rel, localErr(err))
			return nil
		}
	}
	ok, err := r.add(it, found, isDir, isFile)
	if err != nil || !ok || !it.dir {
		return err
	}
	ents, more, err := r.c.ReadDir(src, maxXferItems)
	if err != nil {
		if e := r.fatal(err); e != nil {
			return e
		}
		r.failed(rel, err)
		return nil
	}
	if more {
		return errors.New("klasörde çok fazla dosya var")
	}
	for _, e := range ents {
		if !safeName(e.Name) { // sunucunun verdiği ad hedef klasörün dışını gösteremez
			r.x.note(rel, "adı okunamayan bir öğe atlandı")
			continue
		}
		if err := r.scanRemote(rel+"/"+e.Name, path.Join(src, e.Name), filepath.Join(it.dst, e.Name), e.Attr, found, depth+1); err != nil {
			return err
		}
	}
	return nil
}

func (r *xferRun) copyAll() error {
	var lost []string // açılamayan klasörler: altındakiler denenmez
next:
	for _, it := range r.items {
		if err := r.fatal(nil); err != nil {
			return err
		}
		for _, d := range lost {
			if strings.HasPrefix(it.rel, d+"/") {
				r.x.set(func(v *xferView) {
					if !it.dir {
						v.Failed++
					}
				})
				continue next
			}
		}
		r.x.set(func(v *xferView) { v.Current = it.rel })
		var err error
		before := r.x.view().Sent
		switch {
		case it.dir && it.exists:
		case it.dir && r.x.req.Up:
			err = r.c.Mkdir(it.dst)
		case it.dir:
			var p string
			if p, err = r.fence.within(it.dst); err == nil {
				err = os.Mkdir(p, 0o755)
			}
		case r.x.req.Up:
			err = r.upload(it)
		default:
			err = r.download(it)
		}
		if err != nil {
			if e := r.fatal(err); e != nil {
				return e
			}
			if it.dir {
				lost = append(lost, it.rel)
			}
			r.failed(it.rel, localErr(err))
		}
		if !it.dir { // dosya aktarılırken büyüse/küçülse de çubuk toplamla uyuşur
			r.x.set(func(v *xferView) {
				v.Sent = before + it.size
				if err == nil {
					v.Done++
				}
			})
		}
	}
	return nil
}

func (r *xferRun) progress(n int) error {
	r.x.set(func(v *xferView) { v.Sent = min(v.Sent+int64(n), v.Bytes) })
	return r.ctx.Err()
}

var errAppeared = errors.New("hedefte aynı adda (ya da yalnız büyük/küçük harfi farklı) bir dosya var; üzerine yazılmadı")

// newPerm: hedefte olmayan dosyaya kaynağın izni verilir; başkalarına yazma izni taşınmaz.
func (it xferItem) newPerm() uint32 {
	if it.exists {
		return it.oldPerm
	}
	return it.perm&^0o022 | 0o400
}

func (r *xferRun) upload(it xferItem) error {
	src, err := r.fence.within(it.src)
	if err != nil {
		return err
	}
	f, err := os.Open(src)
	if err != nil {
		return localErr(err)
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || !os.SameFile(st, it.info) {
		return errors.New("dosya bu sırada değişti")
	}
	if it.exists && !r.c.CanReplace() {
		return errors.New("bu sunucu var olan dosyanın yerine geçmeyi desteklemiyor")
	}
	tmp := path.Join(path.Dir(it.dst), ".keylab-"+randHex(6)+".part")
	made, err := r.c.Upload(tmp, f, it.newPerm(), it.mtime, r.progress)
	if err == nil {
		if it.exists {
			err = r.c.Replace(tmp, it.dst)
		} else if err = r.c.Rename(tmp, it.dst); err != nil {
			if _, e := r.c.Lstat(it.dst); e == nil {
				err = errAppeared
			}
		}
	}
	if err != nil && made {
		_ = r.c.Remove(tmp)
	}
	return err
}

func (r *xferRun) download(it xferItem) (err error) {
	dst, err := r.fence.within(it.dst)
	if err != nil {
		return err
	}
	tmp := filepath.Join(filepath.Dir(dst), ".keylab-"+randHex(6)+".part")
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		_ = f.Close()
		if err != nil {
			_ = os.Remove(tmp)
		}
	}()
	if err = r.c.Download(it.src, uint64(it.size), io.Writer(f), r.progress); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	_ = os.Chmod(tmp, os.FileMode(it.newPerm()|0o200))
	_ = os.Chtimes(tmp, it.mtime, it.mtime)
	if it.exists {
		return os.Rename(tmp, dst)
	}
	// os.Link var olanın üzerine yazmaz; bağ desteklemeyen disklerde (exFAT USB) denetleyip taşı
	if err = os.Link(tmp, dst); err == nil {
		_ = os.Remove(tmp)
		return nil
	}
	if _, e := os.Lstat(dst); e == nil {
		return errAppeared
	}
	return os.Rename(tmp, dst)
}
