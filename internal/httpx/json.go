// Package httpx holds the HTTP helpers shared by the other packages.
package httpx

import (
	"encoding/json"
	"mime"
	"net/http"
)

// ReadJSON accepts only JSON bodies: a cross-site form can't send this content type.
func ReadJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	return ReadJSONLimit(w, r, v, 4096)
}

func ReadJSONLimit(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	if ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); ct != "application/json" {
		http.Error(w, "expected application/json", http.StatusUnsupportedMediaType)
		return false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit)).Decode(v); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return false
	}
	return true
}

func WriteJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
