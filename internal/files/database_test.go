package files

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDatabaseFilesAreLocked(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(root, "app", "data"), 0o755)
	os.WriteFile(filepath.Join(root, "app", "data", "kuma.db"), []byte("secret"), 0o644)
	// recognised by its content, whatever the name
	os.WriteFile(filepath.Join(root, "store"), []byte("SQLite format 3\x00secret"), 0o644)
	os.WriteFile(filepath.Join(root, "store-wal"), []byte("secret"), 0o644)
	os.WriteFile(filepath.Join(root, "notes.txt"), []byte("hi"), 0o644)
	os.Symlink(filepath.Join(root, "store"), filepath.Join(root, "alias"))
	mux := http.NewServeMux()
	New(root).Routes(mux, openGuard{})
	do := func(method, url, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, url, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	q := func(name string) string { return "?path=" + url.QueryEscape(filepath.Join(root, name)) }
	rename := func(name, to string) *httptest.ResponseRecorder {
		return do("POST", "/api/files/rename", `{"path":"`+filepath.ToSlash(filepath.Join(root, name))+`","name":"`+to+`"}`)
	}

	for _, name := range []string{"app/data/kuma.db", "store", "store-wal", "alias"} {
		if w := do("GET", "/api/files/content"+q(name), ""); w.Code != http.StatusForbidden || strings.Contains(w.Body.String(), "secret") {
			t.Error("read", name, w.Code, w.Body)
		}
	}
	// the file, its journals (also new ones) and every folder that contains it
	for _, name := range []string{"app/data/kuma.db", "app/data/kuma.db-journal", "store", "store-wal", "new.sqlite"} {
		if w := do("PUT", "/api/files/content"+q(name)+"&overwrite=1", "x"); w.Code != http.StatusForbidden {
			t.Error("write", name, w.Code, w.Body)
		}
	}
	for _, name := range []string{"app", "app/data", "app/data/kuma.db", "store", "store-wal"} {
		if w := do("DELETE", "/api/files"+q(name), ""); w.Code != http.StatusForbidden {
			t.Error("delete", name, w.Code, w.Body)
		}
		if w := rename(name, "moved"); w.Code != http.StatusForbidden {
			t.Error("rename", name, w.Code, w.Body)
		}
	}
	if w := rename("notes.txt", "x.db"); w.Code != http.StatusForbidden {
		t.Error("rename onto a database name", w.Code)
	}
	if w := do("GET", "/api/files"+q(""), ""); strings.Count(w.Body.String(), `"type":"database"`) != 3 {
		t.Error("listing", w.Body)
	}
	if w := do("DELETE", "/api/files"+q("notes.txt"), ""); w.Code != http.StatusNoContent {
		t.Error("other files", w.Code, w.Body)
	}
}
