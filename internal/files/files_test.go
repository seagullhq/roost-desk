package files

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func get(h http.HandlerFunc, path string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", "/?path="+url.QueryEscape(path), nil)
	for _, c := range cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	h(w, r)
	return w
}

func TestFileBrowser(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "site")
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(base, "secret.txt")
	os.WriteFile(secret, []byte("secret"), 0o644)
	os.WriteFile(filepath.Join(root, "a.html"), []byte("<b>hi</b>"), 0o644)
	b := New(root)

	var l listing
	w := get(b.List, root)
	if err := json.Unmarshal(w.Body.Bytes(), &l); err != nil {
		t.Fatal(w.Code, w.Body, err)
	}
	if len(l.Entries) != 2 || l.Entries[0].Name != "sub" || l.Entries[1].Name != "a.html" || l.Parent != "" {
		t.Fatalf("unexpected listing %+v", l)
	}

	w = get(b.Content, filepath.Join(root, "a.html"))
	if w.Body.String() != "<b>hi</b>" || w.Header().Get("Content-Type") != "application/octet-stream" ||
		!strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal(w.Code, w.Header(), w.Body)
	}

	outside := []string{secret, base, root + "/../secret.txt", "secret.txt", ""}
	// creating symlinks needs extra rights on Windows
	link := filepath.Join(root, "link")
	if os.Symlink(secret, link) == nil {
		outside = append(outside, link)
	}
	for _, p := range outside {
		if w := get(b.Content, p); w.Code == http.StatusOK || strings.Contains(w.Body.String(), "secret\n") || w.Body.String() == "secret" {
			t.Errorf("content %q: %d %q", p, w.Code, w.Body)
		}
	}
	if w := get(b.List, base); w.Code != http.StatusForbidden {
		t.Errorf("listing outside the root: %d", w.Code)
	}
}

func TestExtraRoots(t *testing.T) {
	volume := t.TempDir()
	os.WriteFile(filepath.Join(volume, "a.txt"), []byte("data"), 0o644)
	b := New("")
	b.Extra = func(r *http.Request) []Root {
		if _, err := r.Cookie("admin"); err != nil {
			return nil
		}
		return []Root{{"shop / data", volume, "shop"}}
	}
	admin := &http.Cookie{Name: "admin", Value: "1"}

	var l listing
	w := get(b.List, "", admin)
	if err := json.Unmarshal(w.Body.Bytes(), &l); err != nil || len(l.Entries) != 1 || l.Entries[0].Name != "shop / data" {
		t.Fatal(err, w.Body)
	}
	if w := get(b.Content, filepath.Join(volume, "a.txt"), admin); w.Body.String() != "data" {
		t.Fatal(w.Code, w.Body)
	}
	if w := get(b.Content, filepath.Join(volume, "a.txt")); w.Code != http.StatusForbidden {
		t.Fatal("volume open to others:", w.Code)
	}
}
