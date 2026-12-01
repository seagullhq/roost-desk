package services

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func TestUploadLimit(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	m, err := NewManager(db, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if mb, err := m.uploadLimit(); err != nil || mb != 0 {
		t.Fatal(mb, err)
	}
	for _, c := range []struct {
		body       string
		code       int
		wantStored int64
	}{
		{`{"maxMb":5}`, http.StatusNoContent, 5},
		{`{"maxMb":10}`, http.StatusNoContent, 10},
		{`{"maxMb":-1}`, http.StatusBadRequest, 10},
		{`{"maxMb":0}`, http.StatusNoContent, 0},
	} {
		r := httptest.NewRequest("PUT", "/", strings.NewReader(c.body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		m.serveSetUploadLimit(w, r)
		if mb, err := m.uploadLimit(); w.Code != c.code || err != nil || mb != c.wantStored {
			t.Error(c.body, w.Code, mb, err)
		}
	}
}
