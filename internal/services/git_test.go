package services

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"roost-desk/internal/engine"
)

func TestGitBuild(t *testing.T) {
	base := serviceSpec{Type: "git", Name: "shop", Port: 3000, Repo: "https://github.com/a/b", Branch: "main"}
	// no build chosen: detected at each deploy
	if s, err := base.normalize(); err != nil || s.Build != "" || s.File != "" {
		t.Fatal(s, err)
	}
	for _, file := range []string{"../x", "/etc/x", "a/../../x", "-x", "a b"} {
		s := base
		s.File = file
		if _, err := s.normalize(); err == nil {
			t.Error("accepted", file)
		}
	}
	base.Build = "compose"
	spec, err := base.normalize()
	if err != nil || spec.File != "docker-compose.yml" {
		t.Fatal(spec, err)
	}

	// the clone brings only the Compose file
	run := func(_ context.Context, _ io.Writer, _ string, args ...string) error {
		next := args[len(args)-1]
		if err := os.MkdirAll(next, 0o700); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(next, "docker-compose.yml"), []byte("services: {}"), 0o600)
	}
	m := &Manager{engine: &engine.Engine{Run: run}}
	dir := t.TempDir()
	if err := m.clone(context.Background(), io.Discard, dir, spec); err != nil {
		t.Fatal(err)
	}
	// a missing file keeps the earlier source
	spec.File = "other.yml"
	if err := m.clone(context.Background(), io.Discard, dir, spec); err == nil {
		t.Fatal("missing file accepted")
	}
	if !fileExists(filepath.Join(dir, "source", "docker-compose.yml")) || fileExists(filepath.Join(dir, "source.next")) {
		t.Fatal("source not kept")
	}
	files, err := composeFiles("shop", spec, "docker", map[string]string{})
	if err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
}
