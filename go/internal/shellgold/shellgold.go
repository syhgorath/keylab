// Package shellgold: dondurulmuş eski-motor kayıtları ("altın dosya") için oynatma.
//
// Eski kabuk/Python motoru emekliye ayrıldı. Testler Go sonucunu testdata/*.json içindeki kayıtlarla karşılaştırır; bu kayıtlar
// eski motorun bir kez kaydedilmiş çıktılarıdır (iletiler KeyLab ifadesine çevrilmiştir) ve regresyon güvencesi olarak durur.
// Bu kayıtları oynatan testlerin adı *MatchesRecording ile biter; hata iletilerindeki "kayıt=" kayıtlı eski-motor sonucudur, "go=" bugünkü Go sonucudur.
// Yeni kayıt alınmaz: davranış bilerek değişirse ilgili kayıt elle güncellenir. Eski motorun kendisi `kabuk-referansi` etiketinde durur.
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
	mu   sync.Mutex
	data map[string]json.RawMessage
	seq  map[string]int
}

// Open: testdata/<ad>.json dosyasını açar.
func Open(t testing.TB, ad string) *Store {
	t.Helper()
	s := &Store{data: map[string]json.RawMessage{}, seq: map[string]int{}}
	b, err := os.ReadFile(filepath.Join("testdata", ad+".json"))
	if err != nil {
		t.Fatalf("altın dosya okunamadı: %v", err)
	}
	if err := json.Unmarshal(b, &s.data); err != nil {
		t.Fatalf("altın dosya bozuk: %v", err)
	}
	return s
}

// Get: anahtarın kayıtlı sonucunu döndürür; kayıt yoksa test başarısız olur.
func Get[T any](t testing.TB, s *Store, key string) T {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, ok := s.data[key]
	if !ok {
		t.Fatalf("kayıtlı sonuç yok (anahtar %q); kayıt dosyası elle güncellenmeli", key)
	}
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("kayıt çözülemedi: %v", err)
	}
	return v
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

// Gold: tembel açılan altın dosya (paket başına bir tane; ad testdata/<ad>.json).
type Gold struct {
	name  string
	once  sync.Once
	store *Store
}

// NewGold: testdata/<ad>.json'u ilk kullanımda açacak altın dosya tanımı.
func NewGold(name string) *Gold { return &Gold{name: name} }

// GoldGet: g'nin altın dosyasında anahtar = test adı + sıra ile kayıtlı sonucu döndürür.
func GoldGet[T any](g *Gold, t *testing.T) T {
	t.Helper()
	g.once.Do(func() { g.store = Open(t, g.name) })
	return Get[T](t, g.store, g.store.Next(t))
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
