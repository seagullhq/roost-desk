package services

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
	_ "time/tzdata"
)

func TestTimezone(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	m, err := NewManager(db, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		zone, want string
		code       int
	}{
		{"Europe/Rome", "Europe/Rome", http.StatusNoContent},
		{"Mars/Base", "Europe/Rome", http.StatusBadRequest},
		{"Local", "Europe/Rome", http.StatusBadRequest},
		{"", "", http.StatusNoContent},
	} {
		r := httptest.NewRequest("PUT", "/", strings.NewReader(`{"timezone":"`+c.zone+`"}`))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		m.serveSetTimezone(w, r)
		if _, got, err := m.location(); err != nil || w.Code != c.code || got != c.want {
			t.Error(c.zone, w.Code, got, err)
		}
	}
}
