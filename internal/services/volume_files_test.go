package services

import (
	"context"
	"database/sql"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"roost-desk/internal/engine"
)

func TestFileVolumesHideDatabases(t *testing.T) {
	dir := t.TempDir()
	// name in the engine, and a file inside the volume
	volumes := map[string]string{
		"rd-blog_site": "index.php", "rd-blog_database": "",
		"rd-shop_uploads": "a.png", "rd-shop_pg": "18/docker/PG_VERSION", "rd-shop_sql": "ibdata1",
		"rd-cache_data": "",
		// not initialised yet: only folders; and a database of another kind
		"rd-shop_new": "18/docker/", "rd-shop_mongo": "WiredTiger.wt",
	}
	var names, details []string
	for full, file := range volumes {
		path := filepath.Join(dir, full)
		os.MkdirAll(filepath.Join(path, filepath.Dir(file)), 0o755)
		if file != "" && !strings.HasSuffix(file, "/") {
			os.WriteFile(filepath.Join(path, file), nil, 0o644)
		}
		project, _, _ := strings.Cut(full, "_")
		names = append(names, full)
		// no volume label, as podman-compose does
		details = append(details, project+"||"+full+"|"+path+"|local|")
	}
	run := func(_ context.Context, out io.Writer, _ string, args ...string) error {
		switch strings.Join(args[:min(2, len(args))], " ") {
		case "volume ls":
			io.WriteString(out, strings.Join(names, "\n"))
		case "volume inspect":
			io.WriteString(out, strings.Join(details, "\n"))
		}
		return nil
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	m, err := NewManager(db, t.TempDir(), &engine.Engine{Run: run, Supported: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO services (id, spec, secrets) VALUES
		('blog', '{"type":"template","template":"wordpress"}', '{}'),
		('shop', '{"type":"compose"}', '{}'),
		('cache', '{"type":"template","template":"redis"}', '{}')`); err != nil {
		t.Fatal(err)
	}
	want := []FileVolume{
		{"blog", "Site files", filepath.Join(dir, "rd-blog_site")},
		{"shop", "uploads", filepath.Join(dir, "rd-shop_uploads")},
	}
	if got := m.FileVolumes(context.Background()); !slices.Equal(got, want) {
		t.Fatalf("got %+v", got)
	}
}
