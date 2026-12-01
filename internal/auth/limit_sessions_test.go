package auth

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLoginIsBlockedAfterTooManyFailures(t *testing.T) {
	a, mux := testServer(t, t.TempDir())
	if err := a.store.create("root", "correct horse", roleAdmin); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	a.limiter.now = func() time.Time { return now }

	login := func(password, addr string) int {
		r := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"name":"root","password":"`+password+`"}`))
		r.Header.Set("Content-Type", "application/json")
		r.RemoteAddr = addr
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w.Code
	}
	for range userAttempts {
		if got := login("wrong password", "10.0.0.1:1"); got != 401 {
			t.Fatal("before the limit:", got)
		}
	}
	if got := login("correct horse", "10.0.0.1:2"); got != 429 {
		t.Fatal("blocked address:", got)
	}
	if got := login("correct horse", "10.0.0.2:1"); got != 204 {
		t.Fatal("another address must not be locked out:", got)
	}
	now = now.Add(firstBlock + time.Second)
	if got := login("correct horse", "10.0.0.1:3"); got != 204 {
		t.Fatal("after the block:", got)
	}
}

func TestSessionExpires(t *testing.T) {
	a, _ := testServer(t, t.TempDir())
	start := time.Unix(1_000_000, 0)
	create := func() string {
		token, err := a.store.createSession("root", start)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	valid := func(token string, after time.Duration) bool {
		_, ok, err := a.store.validateSession(token, start.Add(after))
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}

	token := create()
	id, _, _ := strings.Cut(token, ".")
	if !valid(token, 0) || valid(id+".AAAA", 0) || valid(id, 0) || valid("", 0) {
		t.Fatal("only the whole token opens the session")
	}
	var stored []byte
	if err := a.store.db.QueryRow(`SELECT secret_hash FROM sessions WHERE id = ?`, id).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if len(stored) != 32 || strings.Contains(token, string(stored)) {
		t.Fatal("the secret must be stored hashed")
	}

	// activity keeps it open until the maximum length
	for after := sessionIdle / 2; after < sessionTTL; after += sessionIdle / 2 {
		if !valid(token, after) {
			t.Fatal("closed while active after", after)
		}
	}
	if valid(token, sessionTTL) {
		t.Fatal("maximum length ignored")
	}
	if idle := create(); valid(idle, sessionIdle) || valid(idle, 0) {
		t.Fatal("an idle session must be deleted")
	}
}
