package services

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"roost-desk/internal/engine"
)

func TestSwitchProxy(t *testing.T) {
	base := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(base, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var calls []string
	broken := false
	run := func(_ context.Context, _ io.Writer, name string, args ...string) error {
		call := name + " " + strings.Join(args, " ")
		calls = append(calls, call)
		if call == "apache2ctl -v" || broken && call == "systemctl reload-or-restart nginx" {
			return errors.New("no")
		}
		return nil
	}
	m, err := NewManager(db, filepath.Join(base, "services"), &engine.Engine{Run: run, Supported: true})
	if err != nil {
		t.Fatal(err)
	}
	m.etcDir, m.caddyDir, m.acmeDir = base, base, filepath.Join(base, "acme")
	os.MkdirAll(filepath.Join(base, "nginx", "conf.d"), 0o700)
	ran := func(call string) bool { return slices.Contains(calls, call) }

	if err := m.switchProxy(context.Background(), io.Discard, "docker", "nginx"); err != nil {
		t.Fatal(err, calls)
	}
	if !ran("systemctl disable --now caddy") || !ran("systemctl enable --now nginx") || ran("systemctl disable --now apache2") {
		t.Fatal(calls)
	}
	// Caddy is the running one for the fake: a failure brings it back
	broken, calls = true, nil
	err = m.switchProxy(context.Background(), io.Discard, "docker", "nginx")
	if err == nil || !strings.Contains(err.Error(), "still using caddy") || !ran("systemctl enable --now caddy") {
		t.Fatal(err, calls)
	}
}
