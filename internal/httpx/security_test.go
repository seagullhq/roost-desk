package httpx

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSecureRefusesCrossSiteChanges(t *testing.T) {
	h := Secure(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }))
	for site, want := range map[string]int{"same-origin": 204, "cross-site": 403} {
		r := httptest.NewRequest("DELETE", "/api/users/bob", nil)
		r.Header.Set("Sec-Fetch-Site", site)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want || w.Header().Get("X-Frame-Options") != "DENY" {
			t.Fatal(site, w.Code, w.Header())
		}
	}
}
