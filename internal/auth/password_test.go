package auth

import (
	"context"
	"crypto/pbkdf2"
	"crypto/sha256"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// a database of the previous version: no memory column, PBKDF2 hashes
func TestOldPasswordsAreUpgradedAtLogin(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "roost-desk.db"))
	if err != nil {
		t.Fatal(err)
	}
	salt := []byte("0123456789abcdef")
	hash, _ := pbkdf2.Key(sha256.New, "old password", salt, 1000, sha256.Size)
	_, err = db.Exec(`CREATE TABLE users (name TEXT PRIMARY KEY, role TEXT NOT NULL, salt BLOB NOT NULL, hash BLOB NOT NULL, iterations INTEGER NOT NULL)`)
	if err == nil {
		_, err = db.Exec(`INSERT INTO users VALUES ('root', 'admin', ?, ?, 1000)`, salt, hash)
	}
	if err != nil {
		t.Fatal(err)
	}
	db.Close()

	a, _ := testServer(t, dir)
	memory := func() (m int) {
		if err := a.store.db.QueryRow(`SELECT memory FROM users`).Scan(&m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	if _, ok, err := a.store.verify("root", "wrong password"); ok || err != nil || memory() != 0 {
		t.Fatal("wrong password", ok, err)
	}
	for range 2 { // with the old hash, then with the new one
		if _, ok, err := a.store.verify("root", "old password"); !ok || err != nil {
			t.Fatal(ok, err)
		}
		if memory() != int(a.store.params.memory) {
			t.Fatal("not upgraded to Argon2id")
		}
	}
}

func TestBreachedPasswordIsRefused(t *testing.T) {
	a, mux := testServer(t, t.TempDir())
	var down bool
	a.Breached = func(_ context.Context, password string) (bool, error) {
		if down {
			return false, errors.New("offline")
		}
		return password == "breached password", nil
	}
	setup := func(password string) int {
		r := httptest.NewRequest("POST", "/api/setup", strings.NewReader(`{"token":"`+a.SetupToken+`","name":"root","password":"`+password+`"}`))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w.Code
	}
	if got := setup("breached password"); got != http.StatusBadRequest {
		t.Fatal("breached:", got)
	}
	down = true // the panel keeps working without internet
	if got := setup("breached password"); got != http.StatusNoContent {
		t.Fatal("offline:", got)
	}
}
