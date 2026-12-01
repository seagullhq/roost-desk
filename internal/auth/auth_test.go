package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testServer(t *testing.T, dir string) (*Auth, *http.ServeMux) {
	t.Helper()
	s, err := OpenStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.db.Close() })
	s.params = argonParams{time: 1, memory: 64} // fast tests
	a, err := New(s)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	a.Routes(mux)
	return a, mux
}

func TestAuth(t *testing.T) {
	dir := t.TempDir()
	a, mux := testServer(t, dir)

	// do sends a request and checks the status; it returns the new session cookie, if any
	do := func(want int, method, path, body string, session *http.Cookie) *http.Cookie {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		if session != nil {
			r.AddCookie(session)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d %q, want %d", method, path, w.Code, w.Body, want)
		}
		if c := w.Result().Cookies(); len(c) > 0 {
			return c[0]
		}
		return nil
	}
	setup := func(token string) string {
		return `{"token":"` + token + `","name":"root","password":"correct horse"}`
	}

	// setup: only with the code from the log, only once
	do(401, "GET", "/api/users", "", nil)
	do(401, "POST", "/api/setup", setup("guess"), nil)
	do(400, "POST", "/api/setup", `{"token":"`+a.SetupToken+`","name":"root","password":"short"}`, nil)
	token := a.SetupToken
	admin := do(204, "POST", "/api/setup", setup(token), nil)
	do(409, "POST", "/api/setup", setup(token), nil)
	do(200, "GET", "/api/users", "", admin)
	do(401, "GET", "/api/users", "", &http.Cookie{Name: sessionCookie, Value: "forged"})

	r := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{}`))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 415 {
		t.Fatal("content type:", w.Code)
	}

	// users and roles
	bob := `{"name":"bob","password":"bob password","role":"user","adminPassword":"correct horse"}`
	confirm := `{"password":"correct horse"}`
	// an open session is not enough to manage users
	do(403, "POST", "/api/users", `{"name":"eve","password":"eve password","role":"admin"}`, admin)
	do(201, "POST", "/api/users", bob, admin)
	do(409, "POST", "/api/users", bob, admin)
	do(400, "POST", "/api/users", `{"name":"Eve!","password":"eve password","role":"user","adminPassword":"correct horse"}`, admin)
	do(400, "POST", "/api/users", `{"name":"eve","password":"eve password","role":"root","adminPassword":"correct horse"}`, admin)
	do(401, "POST", "/api/login", `{"name":"bob","password":"wrong password"}`, nil)
	do(401, "POST", "/api/login", `{"name":"nobody","password":"bob password"}`, nil)
	login := `{"name":"bob","password":"bob password"}`
	first := do(204, "POST", "/api/login", login, nil)
	other := do(204, "POST", "/api/login", login, nil)
	do(403, "GET", "/api/users", "", first)
	do(403, "POST", "/api/users", bob, first)
	do(403, "DELETE", "/api/users/root", confirm, first)

	// a password change closes the other sessions
	do(403, "POST", "/api/password", `{"current":"wrong","password":"new password!"}`, first)
	renewed := do(204, "POST", "/api/password", `{"current":"bob password","password":"new password!"}`, first)
	for _, old := range []*http.Cookie{first, other} {
		do(401, "POST", "/api/password", `{}`, old)
	}
	do(403, "GET", "/api/users", "", renewed)
	do(401, "POST", "/api/login", login, nil)

	// deleting a user ends their sessions; nobody can delete themselves
	do(409, "DELETE", "/api/users/root", confirm, admin)
	do(404, "DELETE", "/api/users/nobody", confirm, admin)
	do(403, "DELETE", "/api/users/bob", `{"password":"guess guess"}`, admin)
	// keeping the other sessions is a choice; the current token always changes
	login = `{"name":"bob","password":"new password!"}`
	kept := do(204, "POST", "/api/login", login, nil)
	latest := do(204, "POST", "/api/password", `{"current":"new password!","password":"third password","signOutOthers":false}`, renewed)
	do(401, "GET", "/api/users", "", renewed)
	do(403, "GET", "/api/users", "", kept)
	do(204, "POST", "/api/logout-all", `{}`, latest)
	do(401, "GET", "/api/users", "", kept)
	do(401, "GET", "/api/users", "", latest)
	login = `{"name":"bob","password":"third password"}`
	last := do(204, "POST", "/api/login", login, nil)
	do(204, "DELETE", "/api/users/bob", confirm, admin)
	do(401, "GET", "/api/users", "", last)

	do(204, "POST", "/api/logout", "", admin)
	do(401, "GET", "/api/users", "", admin)
	persistent := do(204, "POST", "/api/login", `{"name":"root","password":"correct horse"}`, nil)

	// users and sessions survive a restart and the setup stays closed
	a.store.db.Close()
	again, mux2 := testServer(t, dir)
	mux = mux2
	if again.SetupToken != "" {
		t.Fatal("setup open again after restart")
	}
	do(200, "GET", "/api/users", "", persistent)
}
