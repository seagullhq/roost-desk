package services

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUploads(t *testing.T) {
	for _, name := range []string{"", ".", "..", "../x", "/x", "a//b", "a/../b", "a b", `a\b`} {
		if validUpload(name) {
			t.Error("accepted", name)
		}
	}
	m := &Manager{dir: t.TempDir()}
	root, err := m.openUploads("shop")
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, content := range []string{"old", "new"} {
		if err := saveUpload(root, "conf/app.conf", strings.NewReader(content)); err != nil {
			t.Fatal(err)
		}
	}
	if list, err := listUploads(root); err != nil || len(list) != 1 || list[0] != (upload{"conf/app.conf", 3}) {
		t.Fatal(list, err)
	}

	source := filepath.Join(m.dir, "shop", "source")
	if err := os.MkdirAll(filepath.Join(source, "deploy"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := m.copyUploads(service{ID: "shop", Spec: serviceSpec{File: "deploy/compose.yaml"}}); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(source, "deploy", "files", "conf", "app.conf")); err != nil || string(b) != "new" {
		t.Fatal(string(b), err)
	}
}
