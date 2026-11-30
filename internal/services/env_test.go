package services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnvironment(t *testing.T) {
	base := serviceSpec{Type: "image", Name: "shop", Image: "nginx", Port: 80}
	base.Env = "# note\r\nA=1=$x\r\n\r\nB=\r\n"
	spec, err := base.normalize()
	if err != nil {
		t.Fatal(err)
	}
	files, err := composeFiles("shop", spec, "docker", map[string]string{})
	if got := string(files["compose.yaml"]); err != nil || !strings.Contains(got, `"A": "1=$$x"`) || !strings.Contains(got, `"B": ""`) || strings.Contains(got, "note") {
		t.Fatal(err, got)
	}
	base.Env = "secret value"
	if _, err := base.normalize(); err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatal(err)
	}

	source := t.TempDir()
	os.MkdirAll(filepath.Join(source, "deploy"), 0o700)
	repo := serviceSpec{File: "deploy/compose.yaml", Env: "A=1\n"}
	if err := writeRepoEnv(source, repo); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(source, "deploy", ".env")); err != nil || string(b) != "A=1\n" {
		t.Fatal(err, string(b))
	}
}
