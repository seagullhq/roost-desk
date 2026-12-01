package files

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestSaveKeepsTheFile(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	New(root).Routes(mux, openGuard{})
	do := func(method, name, body, match string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/api/files/content?path="+url.QueryEscape(filepath.Join(root, name)), strings.NewReader(body))
		if match != "" {
			r.Header.Set("If-Match", match)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	file := filepath.Join(root, "a.conf")
	os.WriteFile(file, []byte("one"), 0o640)
	attributes := unix.Setxattr(file, "user.note", []byte("kept"), 0) == nil

	// same size and time, other content: still another version
	tag := do("GET", "a.conf", "", "").Header().Get("ETag")
	info, _ := os.Stat(file)
	time.Sleep(20 * time.Millisecond)
	os.WriteFile(file, []byte("two"), 0o640)
	os.Chtimes(file, info.ModTime(), info.ModTime())
	if w := do("PUT", "a.conf", "lost", tag); w.Code != http.StatusPreconditionFailed {
		t.Fatal("overwritten", w.Code)
	}

	tag = do("GET", "a.conf", "", "").Header().Get("ETag")
	if w := do("PUT", "a.conf", "new", tag); w.Code != http.StatusNoContent {
		t.Fatal(w.Code, w.Body)
	}
	if attributes {
		value := make([]byte, 16)
		if n, err := unix.Getxattr(file, "user.note", value); err != nil || string(value[:n]) != "kept" {
			t.Fatal("attribute lost", err)
		}
	}

	// saving through a link changes the target and keeps the link
	os.Symlink("a.conf", filepath.Join(root, "link"))
	tag = do("GET", "link", "", "").Header().Get("ETag")
	if w := do("PUT", "link", "via", tag); w.Code != http.StatusNoContent {
		t.Fatal(w.Code, w.Body)
	}
	if target, err := os.Readlink(filepath.Join(root, "link")); err != nil || target != "a.conf" {
		t.Fatal("link replaced", err)
	}
	if got, _ := os.ReadFile(file); string(got) != "via" {
		t.Fatal(string(got))
	}

	os.Link(file, filepath.Join(root, "other"))
	tag = do("GET", "a.conf", "", "").Header().Get("ETag")
	if w := do("PUT", "a.conf", "split", tag); w.Code != http.StatusConflict {
		t.Fatal("hard link", w.Code)
	}
	if w := do("PUT", "b.txt", "SQLite format 3\x00", ""); w.Code != http.StatusForbidden {
		t.Fatal("database content", w.Code)
	}
}
