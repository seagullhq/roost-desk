package services

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"roost-desk/internal/engine"
)

func TestTraefikRoutes(t *testing.T) {
	sites := siteList([]service{{ID: "blog", Spec: serviceSpec{Domain: "blog.example.com", HostPort: 20001}}}, nil)
	// with an email and a certificate: redirect, TLS router with the resolver
	got := string(traefikRoutes(sites, map[string]bool{"blog.example.com": true}, true, nil))
	for _, want := range []string{"rule: \"Host(`blog.example.com`)\"", "middlewares: [rd-blog-https]", "certResolver: letsencrypt",
		"url: \"http://127.0.0.1:20001\""} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	// without an email: no TLS router, so no redirect either
	got = string(traefikRoutes(sites, map[string]bool{"blog.example.com": true}, false, nil))
	if strings.Contains(got, "certResolver") || strings.Contains(got, "middlewares") {
		t.Errorf("TLS without email:\n%s", got)
	}
}

func TestTraefikCertificates(t *testing.T) {
	file := filepath.Join(t.TempDir(), "acme.json")
	if certs, err := traefikCertificates(file); err != nil || len(certs) != 0 {
		t.Fatal("missing file:", certs, err)
	}
	os.WriteFile(file, []byte(`{"letsencrypt":{"Certificates":[{"domain":{"main":"blog.example.com"}}]}}`), 0o600)
	certs, err := traefikCertificates(file)
	if err != nil || !certs["blog.example.com"] {
		t.Fatal(certs, err)
	}
}

// a restart that leaves Traefik stopped gives back the previous configuration
func TestTraefikRollsBack(t *testing.T) {
	base := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(base, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	traefikSettle = 0
	stopped, enabled := false, false
	run := func(_ context.Context, _ io.Writer, bin string, args ...string) error {
		if bin == "systemctl" && len(args) == 3 && args[0] == "is-active" && stopped {
			return errors.New("inactive")
		}
		if bin == "systemctl" && strings.Join(args, " ") == "enable traefik" {
			enabled = true
		}
		return nil
	}
	m, err := NewManager(db, filepath.Join(base, "services"), &engine.Engine{Run: run, Supported: true})
	if err != nil {
		t.Fatal(err)
	}
	m.etcDir = base
	if _, err := db.Exec(`INSERT INTO services (id, spec, secrets) VALUES ('a', '{"domain":"a.example.com","hostPort":20001}', '{}')`); err != nil {
		t.Fatal(err)
	}
	if err := m.updateTraefik(context.Background(), io.Discard); err != nil {
		t.Fatal(err)
	}
	if !enabled {
		t.Fatal("Traefik not enabled: it would not start at boot")
	}
	enabled = false
	before, _ := os.ReadFile(m.traefikDynamic())

	if _, err := db.Exec(`INSERT INTO services (id, spec, secrets) VALUES ('b', '{"domain":"b.example.com","hostPort":20002}', '{}')`); err != nil {
		t.Fatal(err)
	}
	stopped = true
	if err := m.updateTraefik(context.Background(), io.Discard); err == nil {
		t.Fatal("stopped Traefik accepted")
	}
	if enabled {
		t.Error("stopped Traefik enabled")
	}
	after, _ := os.ReadFile(m.traefikDynamic())
	if string(after) != string(before) {
		t.Errorf("configuration not restored:\n%s", after)
	}
}
