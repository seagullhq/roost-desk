package services

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"roost-desk/internal/engine"
)

func TestEditedRepoFile(t *testing.T) {
	run := func(_ context.Context, _ io.Writer, _ string, args ...string) error {
		next := args[len(args)-1]
		if err := os.MkdirAll(next, 0o700); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(next, "Dockerfile"), []byte("FROM a"), 0o600)
	}
	m := &Manager{engine: &engine.Engine{Run: run}}
	dir := t.TempDir()
	source := filepath.Join(dir, "source")
	for _, c := range []struct{ edited, want string }{{"FROM b", "FROM b"}, {"", "FROM a"}} {
		if err := m.clone(context.Background(), io.Discard, dir, serviceSpec{File: "Dockerfile", Content: c.edited}); err != nil {
			t.Fatal(err)
		}
		if got, err := readRepoFile(source, "Dockerfile"); err != nil || got != c.want {
			t.Fatal(got, err)
		}
	}
	os.WriteFile(filepath.Join(dir, "secret"), []byte("x"), 0o600)
	if _, err := readRepoFile(source, "../secret"); err == nil {
		t.Fatal("read outside the repository")
	}
	// an edit never creates a file the repository doesn't have
	if err := m.clone(context.Background(), io.Discard, dir, serviceSpec{File: "other", Content: "x"}); err == nil {
		t.Fatal("missing file accepted")
	}
}
