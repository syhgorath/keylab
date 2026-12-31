package main

// POST /api/save-file: arayüzün ürettiği dosyayı (envanter yedeği, karşılaştırma, rapor) kullanıcının İndirilenler klasörüne yazar.
// KeyLab'ın kendi penceresi (WKWebView) tarayıcı indirmesini desteklemez: <a download> sessizce hiçbir şey yapmaz. Bu yüzden dosyayı ikili yazar
// ve yazılan yolu döndürür; arayüz "kaydedildi" iletisini yalnız bu yanıttan sonra gösterir.
// Ad sıkı bir kalıba uymalıdır (yol ayracı ve gizli dosya olamaz); var olan dosyanın üstüne yazılmaz, sıradaki boş ad (-2, -3…) kullanılır.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	saveFileMax   = 16 << 20 // istek gövdesi (JSON kaçışları dahil)
	saveFileTries = 99
)

var reSaveName = regexp.MustCompile(`^keylab-[a-z0-9-]{1,60}\.(json|csv|md)$`)

// saveDownload: metni dir içine 0600 izinle yazar; ad doluysa -2, -3… dener. Yarım kalan kendi dosyasını bırakmaz.
func saveDownload(dir, name, text string) (string, error) {
	if !reSaveName.MatchString(name) {
		return "", errors.New("geçersiz dosya adı")
	}
	if !isDir(dir) {
		return "", errors.New("İndirilenler klasörü bulunamadı: " + dir)
	}
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	for i := 1; i <= saveFileTries; i++ {
		n := name
		if i > 1 {
			n = fmt.Sprintf("%s-%d%s", base, i, ext)
		}
		p := filepath.Join(dir, n)
		f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if errors.Is(err, os.ErrPermission) {
			return "", errors.New("İndirilenler klasörüne yazma izni yok (Sistem Ayarları > Gizlilik ve Güvenlik > Dosyalar ve Klasörler)")
		}
		if err != nil {
			return "", err
		}
		_, err = f.WriteString(text)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			_ = os.Remove(p)
			return "", err
		}
		return p, nil
	}
	return "", errors.New("bu adla çok fazla dosya var, eskilerini silin: " + name)
}

func (a *App) saveFileHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Name string `json:"name"`
		Text string `json:"text"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, saveFileMax)).Decode(&req) != nil {
		http.Error(w, "geçersiz istek ya da dosya çok büyük", http.StatusBadRequest)
		return
	}
	if !reSaveName.MatchString(req.Name) {
		http.Error(w, "geçersiz dosya adı", http.StatusBadRequest)
		return
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		http.Error(w, "ev klasörü bilinmiyor", http.StatusInternalServerError)
		return
	}
	p, err := saveDownload(filepath.Join(home, "Downloads"), req.Name, req.Text)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"path": p, "name": filepath.Base(p)})
}
