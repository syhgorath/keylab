// Package shellgold: dondurulmuş eski-motor kayıtları ("altın dosya") için kayıt/oynatma.
//
// Eski kabuk/Python motoru emekliye ayrıldı (CI'da canlı karşılaştırma yok). Testler Go sonucunu testdata/*.json içindeki kayıtlarla
// karşılaştırır; bu kayıtlar eski motorun bir kez kaydedilmiş çıktılarıdır (iletiler KeyLab ifadesine çevrilmiştir) ve artık regresyon
// güvencesi olarak durur. Davranış bilerek değişirse ilgili kayıt elle güncellenir.
//
//	Oynatma (varsayılan, CI):  kayıttan okur; kayıt yoksa test başarısız olur (anahtar iletide).
//	Kayıt (yalnız tarihsel): KEYLAB_KAYIT_KABUK=1 go test ./internal/<paket> — eski motor gerekir: `git archive kabuk-referansi referans | tar -x`.
//	Yeniden kayıtta iletilerdeki "sshpocket" ifadeleri tekrar KeyLab'a çevrilmelidir.
//
// Anahtar, çağıranın ürettiği DETERMİNİSTİK metindir (girdi içeriği, argümanlar; geçici klasör yolu, rastgele değer YOK).
package shellgold

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"testing"
)

// Store: tek bir altın dosya.
type Store struct {
	path   string
	mu     sync.Mutex
	data   map[string]json.RawMessage
	record bool
	dirty  bool
	seq    map[string]int
}

// Open: testdata/<ad>.json dosyasını açar. Kayıt modunda test bitince değişiklikleri yazar.
func Open(t testing.TB, ad string) *Store {
	t.Helper()
	s := &Store{path: filepath.Join("testdata", ad+".json"), data: map[string]json.RawMessage{}, seq: map[string]int{}, record: os.Getenv("KEYLAB_KAYIT_KABUK") == "1"}
	b, err := os.ReadFile(s.path)
	if s.record {
		// kayıt modunda mevcut dosya yüklenir: aynı dosyayı paylaşan testler birbirini ezmez (eski kayıtları silmek için dosyayı silin)
		if err == nil {
			_ = json.Unmarshal(b, &s.data)
		}
	} else {
		if err != nil {
			t.Fatalf("altın dosya okunamadı (%v); kaydetmek için KEYLAB_KAYIT_KABUK=1 ile çalıştırın (eski motor gerekir: git checkout kabuk-referansi -- referans/kabuk)", err)
		}
		if err := json.Unmarshal(b, &s.data); err != nil {
			t.Fatalf("altın dosya bozuk: %v", err)
		}
	}
	t.Cleanup(func() { s.flush(t) })
	return s
}

// Do: kayıt modunda run()'ı çalıştırıp sonucu saklar; oynatmada kayıtlı sonucu döndürür.
func Do[T any](t testing.TB, s *Store, key string, run func() T) T {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.record {
		v := run()
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("kayıt serileştirilemedi: %v", err)
		}
		s.data[key] = b
		s.dirty = true
		s.flush(t) // kayıt modunda hemen yaz: alt testlerin Cleanup sırası ve paylaşılan paket düzeyi mağazalar için güvenli
		return v
	}
	raw, ok := s.data[key]
	if !ok {
		t.Fatalf("kayıtlı kabuk sonucu yok (anahtar %q); KEYLAB_KAYIT_KABUK=1 ile yeniden kaydedin", key)
	}
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("kayıt çözülemedi: %v", err)
	}
	return v
}

func (s *Store) flush(t testing.TB) {
	if !s.record || !s.dirty {
		return
	}
	keys := make([]string, 0, len(s.data))
	for k := range s.data {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	ordered := make([]byte, 0, 1024)
	ordered = append(ordered, "{\n"...)
	for i, k := range keys {
		kb, _ := json.Marshal(k)
		ordered = append(ordered, ' ', ' ')
		ordered = append(ordered, kb...)
		ordered = append(ordered, ": "...)
		ordered = append(ordered, s.data[k]...)
		if i < len(keys)-1 {
			ordered = append(ordered, ',')
		}
		ordered = append(ordered, '\n')
	}
	ordered = append(ordered, "}\n"...)
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		t.Errorf("testdata klasörü: %v", err)
		return
	}
	if err := os.WriteFile(s.path, ordered, 0o644); err != nil {
		t.Errorf("altın dosya yazılamadı: %v", err)
	}
}

// Next: aynı testte sırayla çağrılan kabuk çalışmaları için deterministik anahtar (test adı + sıra numarası).
// Testin çağrı sırası değişirse kayıt yeniden alınmalıdır.
func (s *Store) Next(t testing.TB) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	name := t.Name()
	if _, ok := s.seq[name]; !ok {
		// test bitince sayaç sıfırlanır (-count=N ya da paket düzeyi paylaşılan mağaza için)
		t.Cleanup(func() { s.mu.Lock(); delete(s.seq, name); s.mu.Unlock() })
	}
	s.seq[name]++
	return fmt.Sprintf("%s#%d", name, s.seq[name])
}

// KabukYok: kabuk/Python referansı olmadan atlanan (canlı eşlik) testlerin ortak atlama iletisi; nasıl açılacağını söyler.
const KabukYok = "kabuk motoru yok (canlı eşlik testi; açmak için depo kökünde: git archive kabuk-referansi referans | tar -x)"

// RequireEngine: depo kökünü (paket klasöründen ../../..) verir; referans motorun marker dosyası yoksa testi atlar.
func RequireEngine(t testing.TB, marker string) string {
	t.Helper()
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "referans/kabuk", marker)); err != nil {
		t.Skip(KabukYok)
	}
	return root
}

// Gold: tembel açılan altın dosya (paket başına bir tane; ad testdata/<ad>.json).
type Gold struct {
	name  string
	once  sync.Once
	store *Store
}

// NewGold: testdata/<ad>.json'u ilk kullanımda açacak altın dosya tanımı.
func NewGold(name string) *Gold { return &Gold{name: name} }

// GoldDo: g'nin altın dosyasında anahtar = test adı + sıra ile f'nin sonucunu oynatır (kayıt modunda f'yi koşturup yazar).
func GoldDo[T any](g *Gold, t *testing.T, f func() T) T {
	t.Helper()
	g.once.Do(func() { g.store = Open(t, g.name) })
	return Do(t, g.store, g.store.Next(t), f)
}

// KV, Ordered: harita gezintisini deterministik yapar (altın dosya anahtarı sıraya bağlıdır).
type KV[V any] struct {
	K string
	V V
}

func Ordered[V any](m map[string]V) []KV[V] {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]KV[V], 0, len(keys))
	for _, k := range keys {
		out = append(out, KV[V]{k, m[k]})
	}
	return out
}
