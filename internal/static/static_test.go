package static

import (
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestHandler(t *testing.T) {
	h := Handler(fstest.MapFS{
		"index.html":     {Data: []byte("page")},
		"assets/a.js":    {Data: []byte("code")},
		"assets/a.js.br": {Data: []byte("br!")},
	})
	for _, c := range []struct{ path, accept, body, encoding, cache string }{
		{"/", "", "page", "", "no-cache"},
		{"/services/api", "", "page", "", "no-cache"}, // SPA fallback
		{"/../../etc/passwd", "", "page", "", "no-cache"},
		{"/assets/a.js", "br, gzip", "br!", "br", "public, max-age=31536000, immutable"},
		{"/assets/a.js", "gzip", "code", "", "public, max-age=31536000, immutable"},
	} {
		r := httptest.NewRequest("GET", c.path, nil)
		r.Header.Set("Accept-Encoding", c.accept)
		w := httptest.NewRecorder()
		h(w, r)
		got := w.Header()
		if w.Code != 200 || w.Body.String() != c.body || got.Get("Content-Encoding") != c.encoding || got.Get("Cache-Control") != c.cache {
			t.Error(c.path, w.Code, w.Body, got)
		}
	}
}
