package files

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

type openGuard struct{}

func (openGuard) Require(h http.HandlerFunc) http.HandlerFunc      { return h }
func (openGuard) RequireAdmin(h http.HandlerFunc) http.HandlerFunc { return h }
func (openGuard) User(*http.Request) string                        { return "bob" }

func TestChangesStayInside(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root, outside := filepath.Join(base, "site"), filepath.Join(base, "outside")
	jroot := filepath.ToSlash(root) // the backslashes of Windows are not valid in JSON
	data := filepath.Join(root, "panel-data")
	for _, dir := range []string{root, outside, data, filepath.Join(root, ".ssh")} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(outside, "secret"), []byte("secret"), 0o600)
	os.WriteFile(filepath.Join(data, "db"), []byte("secret"), 0o600)
	os.Symlink(outside, filepath.Join(root, "out"))
	os.Symlink(data, filepath.Join(root, "alias"))
	b := New(root)
	b.Hidden = []string{data}
	mux := http.NewServeMux()
	b.Routes(mux, openGuard{})
	do := func(want int, method, url, body string, header ...string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, url, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if len(header) > 0 {
			r.Header.Set("If-Match", header[0])
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s %s: got %d %q, want %d", method, url, body, w.Code, w.Body, want)
		}
		return w
	}
	q := func(parts ...string) string { return "?path=" + url.QueryEscape(filepath.Join(parts...)) }
	content := func(path, want string) {
		t.Helper()
		if got, err := os.ReadFile(filepath.Join(root, path)); err != nil || string(got) != want {
			t.Fatal(path, string(got), err)
		}
	}

	// nothing outside, protected or reserved can be read or changed
	for _, p := range []string{"../outside/secret", "out/secret", "panel-data/db", "alias/db", ".ssh/authorized_keys", ".roost-trash/x"} {
		for _, method := range []string{"GET", "PUT"} {
			r := httptest.NewRequest(method, "/api/files/content"+q(root, p)+"&overwrite=1", strings.NewReader("x"))
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			if w.Code < 400 {
				t.Fatal(method, p, w.Code)
			}
		}
	}
	for _, p := range []string{root, base, outside, data, root + "/out/secret"} {
		do(403, "DELETE", "/api/files"+q(p), "")
	}
	content("panel-data/db", "secret")

	// upload, then replace only on request or from the current version
	file := "/api/files/content" + q(root, "a.txt")
	do(204, "PUT", file, "one")
	do(409, "PUT", file, "two")
	do(204, "PUT", file+"&overwrite=1", "two")
	tag := do(200, "GET", file, "").Header().Get("ETag")
	do(412, "PUT", file, "lost", `"old"`)
	do(204, "PUT", file, "three", tag)
	content("a.txt", "three")

	do(204, "POST", "/api/files/folder", `{"path":"`+jroot+`","name":"docs"}`)
	do(409, "POST", "/api/files/folder", `{"path":"`+jroot+`","name":"docs"}`)
	for _, bad := range []string{"..", "a/b", ".ssh", ""} {
		do(400, "POST", "/api/files/folder", `{"path":"`+jroot+`","name":"`+bad+`"}`)
	}
	do(409, "POST", "/api/files/rename", `{"path":"`+jroot+`/a.txt","name":"docs"}`)
	do(204, "POST", "/api/files/rename", `{"path":"`+jroot+`/a.txt","name":"b.txt"}`)

	// delete, restore without replacing, delete for good
	list := func() (out []trashed) {
		json.Unmarshal(do(200, "GET", "/api/files/trash", "").Body.Bytes(), &out)
		return out
	}
	do(204, "DELETE", "/api/files"+q(root, "b.txt"), "")
	items := list()
	if len(items) != 1 || items[0].Name != "b.txt" {
		t.Fatal(items)
	}
	// the root must be written as the panel lists it: escaped, not with other slashes
	listed, _ := json.Marshal(items[0].Root)
	restore := `{"root":` + string(listed) + `,"id":"` + items[0].ID + `"}`
	do(204, "PUT", "/api/files/content"+q(root, "b.txt"), "new")
	do(409, "POST", "/api/files/trash", restore)
	os.Remove(filepath.Join(root, "b.txt"))
	do(204, "POST", "/api/files/trash", restore)
	content("b.txt", "three")
	do(204, "DELETE", "/api/files"+q(root, "b.txt"), "")
	do(204, "DELETE", "/api/files/trash?root="+url.QueryEscape(root)+"&id="+list()[0].ID, "")
	if len(list()) != 0 {
		t.Fatal("not purged")
	}
	if w := do(200, "GET", "/api/files"+q(root), ""); strings.Contains(w.Body.String(), ".roost") || strings.Contains(w.Body.String(), `"panel-data"`) {
		t.Fatal(w.Body)
	}
}

func TestConfiguredRoots(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := Migrate(db); err != nil {
		t.Fatal(err)
	}
	b := New("")
	b.DB = db
	b.Hidden = []string{filepath.Join(dir, "data")}
	b.Confirm = func(w http.ResponseWriter, _ *http.Request, password string) bool {
		if password != "right" {
			w.WriteHeader(http.StatusForbidden)
		}
		return password == "right"
	}
	os.Mkdir(filepath.Join(dir, "shop"), 0o755)
	add := func(path, password string, want int) {
		t.Helper()
		r := httptest.NewRequest("POST", "/", strings.NewReader(`{"name":"Shop","path":"`+filepath.ToSlash(path)+`","password":"`+password+`"}`))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		b.AddRoot(w, r)
		if w.Code != want {
			t.Fatal(path, w.Code, w.Body)
		}
	}
	add(dir+"/shop", "wrong", 403)
	// system folders, their parents, and anything containing the data of the panel
	for _, bad := range []string{"/", "/etc", "/var", dir} {
		add(bad, "right", 400)
	}
	add(dir+"/shop", "right", 204)
	var l listing
	json.Unmarshal(get(b.List, "").Body.Bytes(), &l)
	if len(l.Entries) != 1 || l.Entries[0].Name != "Shop" {
		t.Fatal(l)
	}
}
