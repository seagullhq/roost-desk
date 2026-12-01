package services

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func TestNotifications(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	m, err := NewManager(db, t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	m.user = func(*http.Request) string { return "root" }
	for range keptNotifications {
		m.notify("Deploy of a", "/services/a", nil)
	}
	m.notify("Backup", "/backups", errors.New("disk full"))

	var out struct {
		Unread int
		Items  []notification
	}
	get := func() {
		w := httptest.NewRecorder()
		m.serveNotifications(w, httptest.NewRequest("GET", "/", nil))
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(w.Code, err)
		}
	}
	get()
	if out.Unread != keptNotifications || len(out.Items) != keptNotifications || out.Items[0].Title != "Backup failed" || out.Items[0].OK || out.Items[0].Detail != "disk full" {
		t.Fatal(out.Unread, len(out.Items), out.Items[0])
	}
	r := httptest.NewRequest("POST", "/", strings.NewReader(`{"upTo":`+"201}"))
	r.Header.Set("Content-Type", "application/json")
	m.serveReadNotifications(httptest.NewRecorder(), r)
	get()
	if out.Unread != 0 {
		t.Fatal(out.Unread)
	}
}
