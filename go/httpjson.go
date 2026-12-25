package main

import (
	"encoding/json"
	"net/http"
)

// writeJSON: 200 ile JSON yanıtı yazar (Content-Type: application/json). Başka durum kodu ya da ek başlık gerekiyorsa
// (örn. vaultJSON'daki no-store) çağıran başlıkları kendisi koyar; burası yalnız en sık kalıbı tek yerde toplar.
func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
