package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"keylab/internal/sftp"
)

const maxListing = 5000

type fileRow struct {
	Name    string `json:"name"`
	Dir     bool   `json:"dir"`
	Link    bool   `json:"link,omitempty"`
	Other   bool   `json:"other,omitempty"`   // aygıt, soket…: aktarılmaz
	Blocked bool   `json:"blocked,omitempty"` // KeyLab açmaz (bkz. localFence)
	Size    int64  `json:"size"`
	Mtime   int64  `json:"mtime"`
}

type fileList struct {
	Path    string    `json:"path"`
	Parent  string    `json:"parent"` // kökte boş
	Entries []fileRow `json:"entries"`
	More    bool      `json:"more"`            // liste kesildi
	BadName int       `json:"badName"`         // adı okunamayan (UTF-8 olmayan) öğe sayısı
	Roots   []string  `json:"roots,omitempty"` // bu bilgisayar: açılabilen kökler; ilki ev klasörü
}

func (l *fileList) add(r fileRow) {
	if !utf8.ValidString(r.Name) {
		l.BadName++
		return
	}
	l.Entries = append(l.Entries, r)
}

func (l *fileList) sort() {
	sort.SliceStable(l.Entries, func(i, j int) bool {
		x, y := l.Entries[i], l.Entries[j]
		if x.Dir != y.Dir {
			return x.Dir
		}
		if a, b := strings.ToLower(x.Name), strings.ToLower(y.Name); a != b {
			return a < b
		}
		return x.Name < y.Name
	})
}

func (a *App) listLocal(p string) (*fileList, error) {
	if p == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return nil, errors.New("ev klasörü bulunamadı")
		}
		p = h
	}
	fence := a.localFence()
	dir, err := fence.resolve(p)
	if err != nil {
		return nil, err
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, localErr(err)
	}
	l := &fileList{Path: dir, Entries: []fileRow{}}
	if up := filepath.Dir(dir); up != dir {
		if up, err := fence.within(up); err == nil {
			l.Parent = up
		}
	}
	for i, r := range fence.roots {
		if i != 1 { // 1: ev klasörünün bağları çözülmemiş yazımı
			l.Roots = append(l.Roots, r)
		}
	}
	if len(ents) > maxListing {
		ents, l.More = ents[:maxListing], true
	}
	for _, e := range ents {
		full := filepath.Join(dir, e.Name())
		st, err := e.Info()
		if err != nil {
			continue // listelenirken silinmiş
		}
		r := fileRow{Name: e.Name(), Link: st.Mode()&os.ModeSymlink != 0, Blocked: fence.is(full)}
		if r.Link {
			if t, err := os.Stat(full); err == nil {
				st = t
				if _, err := fence.resolve(full); err != nil && t.IsDir() { // yasak ya da açık köklerin dışında
					r.Blocked = true
				}
			}
		}
		r.Dir, r.Size, r.Mtime = st.IsDir(), st.Size(), st.ModTime().Unix()
		r.Other = !r.Dir && !st.Mode().IsRegular()
		l.add(r)
	}
	l.sort()
	return l, nil
}

func listRemote(c *sftp.Client, p string) (*fileList, error) {
	if p == "" {
		p = "."
	}
	dir, err := c.RealPath(p)
	if err != nil {
		return nil, err
	}
	ents, more, err := c.ReadDir(dir, maxListing)
	if err != nil {
		return nil, err
	}
	l := &fileList{Path: dir, Entries: []fileRow{}, More: more}
	if up := path.Dir(dir); up != dir {
		l.Parent = up
	}
	links := 0
	for _, e := range ents {
		if !safeName(e.Name) {
			l.BadName++
			continue
		}
		r := fileRow{Name: e.Name, Link: e.IsLink()}
		at := e.Attr
		if r.Link && links < 200 { // bağın hedefi klasör mü: ayrı istek ister, sayısı sınırlı
			links++
			if t, err := c.Stat(path.Join(dir, e.Name)); err == nil {
				at = t
			}
		}
		r.Dir, r.Other = at.IsDir(), !at.IsDir() && !at.IsRegular()
		r.Size, r.Mtime = int64(at.Size), int64(at.Mtime)
		l.add(r)
	}
	l.sort()
	return l, nil
}

// safeName: tek bir dosya adı (yol ayracı, "." ve ".." yok). Sunucudan gelen ad da denetlenir: "../x" gönderen bir sunucu seçilen klasörün
// dışına yazdıramaz.
func safeName(n string) bool {
	return n != "" && n != "." && n != ".." && len(n) <= 255 && !strings.ContainsAny(n, "/\x00") && !strings.ContainsRune(n, filepath.Separator) &&
		utf8.ValidString(n) && filepath.IsLocal(n)
}

func filesDecode(w http.ResponseWriter, r *http.Request, v any) bool {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return false
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 512<<10)).Decode(v) != nil {
		http.Error(w, "geçersiz istek", http.StatusBadRequest)
		return false
	}
	return true
}

// POST /api/files/list {side:"local"|"remote", server, path}: yollar adres satırına yazılmaz
func (a *App) filesListHandler(w http.ResponseWriter, r *http.Request) {
	var req struct{ Side, Server, Path string }
	if !filesDecode(w, r, &req) {
		return
	}
	var l *fileList
	code, err := http.StatusConflict, error(nil)
	switch {
	case req.Side == "local":
		l, err = a.listLocal(req.Path)
	case req.Side == "remote" && reName.MatchString(req.Server) && (req.Path == "" || path.IsAbs(req.Path)):
		code, err = a.browse(r.Context(), req.Server, func(c *sftp.Client) (e error) { l, e = listRemote(c, req.Path); return })
	default:
		code, err = http.StatusBadRequest, errors.New("geçersiz istek")
	}
	if err != nil {
		http.Error(w, err.Error(), code)
		return
	}
	writeJSON(w, l)
}

// POST /api/files/mkdir {side, server, path, name}
func (a *App) filesMkdirHandler(w http.ResponseWriter, r *http.Request) {
	var req struct{ Side, Server, Path, Name string }
	if !filesDecode(w, r, &req) {
		return
	}
	if !safeName(req.Name) {
		http.Error(w, "bu ad klasör adı olamaz", http.StatusBadRequest)
		return
	}
	code, err := http.StatusConflict, error(nil)
	switch {
	case req.Side == "local":
		fence, dir := a.localFence(), ""
		if dir, err = fence.resolve(req.Path); err == nil {
			p, e := fence.within(filepath.Join(dir, req.Name))
			if err = e; err != nil {
				break
			}
			if fence.is(p) {
				err = errBlocked
			} else if err = os.Mkdir(p, 0o755); errors.Is(err, os.ErrExist) {
				err = errors.New("bu adda bir öğe zaten var")
			} else if err != nil {
				err = localErr(err)
			}
		}
	case req.Side == "remote" && reName.MatchString(req.Server) && path.IsAbs(req.Path):
		code, err = a.browse(r.Context(), req.Server, func(c *sftp.Client) error {
			p := path.Join(req.Path, req.Name)
			if _, err := c.Lstat(p); err == nil {
				return errors.New("bu adda bir öğe zaten var")
			}
			return c.Mkdir(p)
		})
	default:
		code, err = http.StatusBadRequest, errors.New("geçersiz istek")
	}
	if err != nil {
		http.Error(w, err.Error(), code)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

// POST /api/files/copy {server, up, from, to, names, exists:"ask"|"overwrite"|"skip"} → iş
func (a *App) filesCopyHandler(w http.ResponseWriter, r *http.Request) {
	var req xferReq
	if !filesDecode(w, r, &req) {
		return
	}
	x, code, err := a.startXfer(req)
	if err != nil {
		http.Error(w, err.Error(), code)
		return
	}
	writeJSON(w, x.view())
}

// GET /api/files/job?server= (son iş; yoksa state boş) · POST {id} iptal eder
func (a *App) filesJobHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var req struct{ ID string }
		if !filesDecode(w, r, &req) {
			return
		}
		x := a.xferBy(func(x *xfer) bool { return x.id == req.ID })
		if x == nil {
			http.Error(w, "iş yok", http.StatusNotFound)
			return
		}
		x.cancel()
		writeJSON(w, x.view())
		return
	}
	server := r.URL.Query().Get("server")
	x := a.xferBy(func(x *xfer) bool { return x.req.Server == server })
	if x == nil {
		writeJSON(w, xferView{})
		return
	}
	writeJSON(w, x.view())
}
