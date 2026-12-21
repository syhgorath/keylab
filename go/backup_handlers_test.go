package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Yedek uçlarının HTTP katmanı: yöntem, gövde sınırı, bozuk JSON, seçim sınırı. (İçerik mantığı backup_test.go'da.)
func TestBackupHandlersRejectWrongMethod(t *testing.T) {
	a := backupApp(t)
	for name, h := range map[string]http.HandlerFunc{"export": a.backupExportHandler, "import": a.backupImportHandler} {
		for _, m := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
			w := httptest.NewRecorder()
			h(w, httptest.NewRequest(m, "/api/backup/"+name, nil))
			if w.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s %s: %d (405 beklenirdi)", name, m, w.Code)
			}
		}
	}
}

func TestBackupExportHandlerWritesJSONWithoutSecrets(t *testing.T) {
	a := backupApp(t)
	writeVars(t, a, "vm1", "demo", "demo_db_password=cok-gizli\ndemo_secim=b\n")
	w := httptest.NewRecorder()
	a.backupExportHandler(w, httptest.NewRequest(http.MethodPost, "/api/backup/export", nil))
	if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("durum/başlık: %d %q", w.Code, w.Header().Get("Content-Type"))
	}
	body := w.Body.String()
	if strings.Contains(body, "cok-gizli") || strings.Contains(body, "demo_db_password") {
		t.Errorf("yanıtta gizli değişken olmamalı:\n%s", body)
	}
	if !strings.Contains(body, `"omittedSecrets":1`) {
		t.Errorf("dışarıda kalan gizli sayısı bildirilmeli:\n%s", body)
	}
}

func TestBackupImportHandlerValidatesRequest(t *testing.T) {
	a := backupApp(t)
	post := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		a.backupImportHandler(w, httptest.NewRequest(http.MethodPost, "/api/backup/import", strings.NewReader(body)))
		return w
	}
	if w := post("{bozuk"); w.Code != http.StatusBadRequest {
		t.Errorf("bozuk JSON: %d", w.Code)
	}
	pick := `"` + strings.Repeat(`a","`, backupMaxServers) + `a"`
	if w := post(`{"file":{},"pick":[` + pick + `]}`); w.Code != http.StatusBadRequest {
		t.Errorf("seçim sınırı aşıldı: %d", w.Code)
	}
	if w := post(`{"file":{"format":"yok","version":1}}`); w.Code != http.StatusBadRequest {
		t.Errorf("geçersiz biçim: %d", w.Code)
	}
	// gövde 2 MiB'ı aşarsa okunamaz → 400 (bellek şişmesi yok)
	// (aksi hâlde geçerli bir dosya: yalnız boyut yüzünden reddedilmeli)
	big := `{"file":{"format":"` + backupFormat + `","version":1,"servers":[{"name":"b1","host":"192.0.2.8","user":"x"}],"ek":"` + strings.Repeat("x", 3<<20) + `"}}`
	if w := post(big); w.Code != http.StatusBadRequest {
		t.Errorf("büyük gövde: %d", w.Code)
	}
	// geçerli önizleme: yazmaz
	before, _ := os.ReadDir(a.serversDir)
	ok := `{"file":{"format":"` + backupFormat + `","version":1,"servers":[{"name":"yeni1","host":"192.0.2.7","user":"x"}]},"apply":false}`
	w := post(ok)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"applied":false`) {
		t.Fatalf("önizleme: %d %s", w.Code, w.Body.String())
	}
	if _, err := os.Stat(filepath.Join(a.serversDir, "yeni1")); err == nil {
		t.Error("önizleme sunucu oluşturmamalı")
	}
	if after, _ := os.ReadDir(a.serversDir); len(after) != len(before) {
		t.Errorf("önizleme klasörü değiştirdi: %d → %d", len(before), len(after))
	}
}
