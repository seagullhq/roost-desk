package services

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"roost-desk/internal/engine"
)

func TestProjects(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1) // as in the panel: a query inside a transaction would hang
	t.Cleanup(func() { db.Close() })

	// a database of the previous version: the project is a name inside the configuration
	_, err = db.Exec(`CREATE TABLE services (id TEXT PRIMARY KEY, spec TEXT NOT NULL, secrets TEXT NOT NULL, failed TEXT NOT NULL DEFAULT '');
		INSERT INTO services VALUES
		('a', '{"name":"a","type":"image","project":"Shop"}', '{}', ''),
		('b', '{"name":"b","type":"image","project":"shop "}', '{}', ''),
		('c', '{"name":"c","type":"image","project":"Default"}', '{}', ''),
		('d', '{"name":"d","type":"image"}', '{}', '')`)
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeEngine{}
	start := func() (*Manager, *http.ServeMux) {
		m, err := NewManager(db, t.TempDir(), &engine.Engine{Run: fake.run, Supported: true})
		if err != nil {
			t.Fatal(err)
		}
		mux := http.NewServeMux()
		m.Routes(mux, fakeGuard{})
		return m, mux
	}
	m, mux := start()
	do := func(want int, method, path, body, user string) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(&http.Cookie{Name: "user", Value: user})
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s %s: got %d %q, want %d", method, path, body, w.Code, w.Body, want)
		}
		return strings.TrimSpace(w.Body.String())
	}
	projects := func() map[string]string {
		out := map[string]string{}
		all, err := m.list()
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range all {
			out[s.ID] = s.Spec.Project
		}
		return out
	}

	if got := projects(); got["a"] != "Shop" || got["b"] != "Shop" || got["c"] != "" || got["d"] != "" {
		t.Fatal("migration", got)
	}
	if got := do(200, "GET", "/api/projects", "", "bob"); got != `[{"id":1,"name":"Shop"}]` {
		t.Fatal(got)
	}

	// only administrators change projects
	do(403, "POST", "/api/projects", `{"name":"Blog"}`, "bob")
	do(403, "PUT", "/api/projects/1", `{"name":"Blog"}`, "bob")
	do(403, "DELETE", "/api/projects/1", "", "bob")
	do(403, "PUT", "/api/services/c/project", `{"projectId":1}`, "bob")

	do(201, "POST", "/api/projects", `{"name":" Blog "}`, "root")
	do(409, "POST", "/api/projects", `{"name":"blog"}`, "root")
	for _, bad := range []string{`""`, `"default"`, `"Ungrouped"`, `"a\nb"`, `"` + strings.Repeat("é", 31) + `"`} {
		do(400, "POST", "/api/projects", `{"name":`+bad+`}`, "root")
	}
	do(409, "PUT", "/api/projects/2", `{"name":"SHOP"}`, "root")
	do(204, "PUT", "/api/projects/1", `{"name":"shop"}`, "root") // only the case
	do(404, "PUT", "/api/projects/99", `{"name":"x"}`, "root")

	// moving changes the label only: no command runs
	do(204, "PUT", "/api/services/c/project", `{"projectId":2}`, "root")
	do(400, "PUT", "/api/services/c/project", `{"projectId":99}`, "root")
	do(400, "PUT", "/api/services/c/project", `{}`, "root")
	do(404, "PUT", "/api/services/zz/project", `{"projectId":2}`, "root")
	if got := projects(); got["a"] != "shop" || got["c"] != "Blog" || len(fake.calls) != 0 {
		t.Fatal(got, fake.calls)
	}

	// deleting a project keeps its services
	do(204, "DELETE", "/api/projects/1", "", "root")
	do(404, "DELETE", "/api/projects/1", "", "root")
	if got := projects(); len(got) != 4 || got["a"] != "" || got["b"] != "" || got["c"] != "Blog" {
		t.Fatal(got)
	}

	// a restart doesn't migrate again, and ids are not reused
	m, mux = start()
	if got := projects(); got["a"] != "" || got["c"] != "Blog" {
		t.Fatal("restart", got)
	}
	if got := do(201, "POST", "/api/projects", `{"name":"New"}`, "root"); got != `{"id":3,"name":"New"}` {
		t.Fatal(got)
	}
}
