package services

import (
	"archive/tar"
	"bytes"
	"context"
	"database/sql"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"roost-desk/internal/engine"
)

func TestBackups(t *testing.T) {
	base := t.TempDir()
	volume := filepath.Join(base, "volume")
	os.MkdirAll(volume, 0o700)
	var calls []string
	// tar only creates its output file
	run := func(_ context.Context, out io.Writer, name string, args ...string) error {
		call := name + " " + strings.Join(args, " ")
		calls = append(calls, call)
		switch {
		case name == "tar":
			if i := slices.Index(args, "-cf"); i >= 0 {
				return os.WriteFile(args[i+1], []byte("data"), 0o600)
			}
			if i := slices.Index(args, "-xpf"); i >= 0 && strings.HasSuffix(args[i+1], ".files.tar.zst") {
				return os.WriteFile(filepath.Join(args[i+3], "compose.yaml"), []byte("x"), 0o600)
			}
		case strings.Contains(call, "ps -q"):
			io.WriteString(out, "abc\n")
		case strings.Contains(call, "volume ls"):
			io.WriteString(out, "rd-shop_data\n")
		case strings.Contains(call, "volume inspect"):
			io.WriteString(out, "rd-shop|data|rd-shop_data|"+volume+"|local|\n")
		}
		return nil
	}
	db, err := sql.Open("sqlite", filepath.Join(base, "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE users (name TEXT PRIMARY KEY, role TEXT, salt BLOB, hash BLOB, iterations INTEGER, memory INTEGER);
		CREATE TABLE sessions (id TEXT);
		INSERT INTO users VALUES ('root', 'admin', x'00', x'00', 1, 1)`); err != nil {
		t.Fatal(err)
	}
	m, err := NewManager(db, filepath.Join(base, "services"), &engine.Engine{Run: run, Supported: true})
	if err != nil {
		t.Fatal(err)
	}
	m.caddyDir = t.TempDir()
	os.WriteFile(filepath.Join(m.caddyDir, "Caddyfile"), nil, 0o600)
	if _, err := db.Exec(`INSERT INTO services (id, spec, secrets) VALUES ('shop', '{"name":"shop","type":"image"}', '{}')`); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(m.dir, "shop"), 0o700)
	os.WriteFile(filepath.Join(m.dir, "shop", "compose.yaml"), []byte("x"), 0o600)
	all, err := m.list()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := m.save(ctx, "docker", kindBackup, "zstd", 0, all); err != nil {
		t.Fatal(err)
	}
	ran := func(part string) bool {
		return slices.ContainsFunc(calls, func(c string) bool { return strings.Contains(c, part) })
	}
	if !ran(" stop") || !ran(" start") {
		t.Fatal("service not stopped and started", calls)
	}
	entries, _ := os.ReadDir(m.backupDir())
	if len(entries) != 1 {
		t.Fatal(entries)
	}
	id := entries[0].Name()

	// download, then upload again
	r := httptest.NewRequest("GET", "/", nil)
	r.SetPathValue("id", id)
	w := httptest.NewRecorder()
	m.serveDownloadBackup(w, r)
	if err := m.receive(bytes.NewReader(w.Body.Bytes())); err != nil {
		t.Fatal(w.Code, err)
	}
	var evil bytes.Buffer
	out := tar.NewWriter(&evil)
	out.WriteHeader(&tar.Header{Name: "../x", Typeflag: tar.TypeReg})
	out.Close()
	if err := m.receive(&evil); err == nil {
		t.Fatal("path accepted")
	}

	// a restore replaces the volume, the service and the users
	os.WriteFile(filepath.Join(volume, "new"), []byte("x"), 0o600)
	db.Exec(`DELETE FROM services; DELETE FROM users; INSERT INTO sessions VALUES ('s')`)
	b, err := m.readManifest(id)
	if err != nil || b.check() != nil {
		t.Fatal(err, b.check())
	}
	if err := m.restore(ctx, "docker", b); err != nil {
		t.Fatal(err)
	}
	var services, users, sessions int
	db.QueryRow(`SELECT (SELECT count(*) FROM services), (SELECT count(*) FROM users), (SELECT count(*) FROM sessions)`).Scan(&services, &users, &sessions)
	if services != 1 || users != 1 || sessions != 0 || fileExists(filepath.Join(volume, "new")) || !ran("-xpf") || !ran("--zstd -cf") || !ran("up -d") {
		t.Fatal(services, users, sessions, calls)
	}
}
