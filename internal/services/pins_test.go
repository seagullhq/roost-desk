package services

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"roost-desk/internal/engine"
)

func TestPins(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`CREATE TABLE users (name TEXT PRIMARY KEY); INSERT INTO users VALUES ('bob'), ('eve')`); err != nil {
		t.Fatal(err)
	}
	m, err := NewManager(db, t.TempDir(), &engine.Engine{Run: (&fakeEngine{}).run, Supported: true})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	m.Routes(mux, fakeGuard{})
	exec := func(query string) {
		t.Helper()
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	add := `INSERT INTO services (id, spec, secrets) VALUES ('a', '{}', '{}'), ('b', '{}', '{}')`
	exec(add)
	do := func(want int, method, path, user string) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(""))
		r.AddCookie(&http.Cookie{Name: "user", Value: user})
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d %q, want %d", method, path, w.Code, w.Body, want)
		}
		return w.Body.String()
	}
	// pinned values of the services a and b, as the user sees them
	pinned := func(user string) string {
		var out []string
		for _, found := range regexp.MustCompile(`"pinned":(\d+)`).FindAllStringSubmatch(do(200, "GET", "/api/services", user), -1) {
			out = append(out, found[1])
		}
		return strings.Join(out, " ")
	}

	do(204, "PUT", "/api/services/b/pin", "bob")
	do(204, "PUT", "/api/services/a/pin", "bob")
	do(204, "PUT", "/api/services/b/pin", "bob") // again: same position
	do(404, "PUT", "/api/services/zz/pin", "bob")
	if got := pinned("bob"); got != "2 1" {
		t.Fatal("order", got)
	}
	if got := pinned("eve"); got != "0 0" {
		t.Fatal("pins are personal", got)
	}
	do(204, "DELETE", "/api/services/b/pin", "eve")
	do(204, "DELETE", "/api/services/b/pin", "bob")
	do(204, "DELETE", "/api/services/b/pin", "bob")
	if got := pinned("bob"); got != "2 0" {
		t.Fatal("unpin", got)
	}

	// projects are pinned the same way
	exec(`INSERT INTO projects (id, name) VALUES (1, 'Shop')`)
	do(204, "PUT", "/api/projects/1/pin", "bob")
	do(404, "PUT", "/api/projects/9/pin", "bob")
	projects := func(user string) string { return strings.TrimSpace(do(200, "GET", "/api/projects", user)) }
	if got := projects("bob"); got != `[{"id":1,"name":"Shop","pinned":1}]` {
		t.Fatal(got)
	}
	if got := projects("eve"); got != `[{"id":1,"name":"Shop"}]` {
		t.Fatal(got)
	}
	do(204, "DELETE", "/api/projects/1/pin", "bob")
	do(204, "PUT", "/api/projects/1/pin", "bob")
	exec(`DELETE FROM projects; INSERT INTO projects (id, name) VALUES (1, 'Again')`)
	if got := projects("bob"); got != `[{"id":1,"name":"Again"}]` {
		t.Fatal("deleted project", got)
	}
	do(204, "PUT", "/api/projects/1/pin", "bob")

	// a service or user created again starts without pins
	exec(`DELETE FROM services`)
	exec(add)
	if got := pinned("bob"); got != "0 0" {
		t.Fatal("deleted service", got)
	}
	do(204, "PUT", "/api/services/a/pin", "bob")
	exec(`DELETE FROM users WHERE name = 'bob'`)
	if got := pinned("bob"); got != "0 0" {
		t.Fatal("deleted user", got)
	}
	if got := projects("bob"); got != `[{"id":1,"name":"Again"}]` {
		t.Fatal("deleted user", got)
	}
}
