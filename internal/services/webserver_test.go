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

func TestWebServers(t *testing.T) {
	for name, web := range webServers {
		base := t.TempDir()
		db, err := sql.Open("sqlite", filepath.Join(base, "test.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		db.SetMaxOpenConns(1)
		var calls []string
		reject, noCertbot := false, true
		var m *Manager
		run := func(_ context.Context, _ io.Writer, bin string, args ...string) error {
			calls = append(calls, bin+" "+strings.Join(args, " "))
			switch {
			case bin == "caddy" || bin == "nginx" && name != "nginx" && args[0] == "-v":
				return errors.New("not installed")
			case bin == web.check[0] && args[0] == web.check[1] && reject:
				return errors.New("bad")
			case bin == "certbot" && args[0] == "--version":
				if noCertbot {
					return errors.New("not found")
				}
			case bin == "apt-get" && noCertbot:
				return errors.New("no network")
			case bin == "certbot":
				// domains can change while it runs
				if !m.proxyMu.TryLock() {
					t.Error("proxy locked during certbot")
				} else {
					m.proxyMu.Unlock()
				}
				d := args[slices.Index(args, "--domain")+1]
				os.MkdirAll(filepath.Join(m.certDir, d), 0o700)
				os.WriteFile(m.certificate(d, "fullchain.pem"), nil, 0o600)
				return os.WriteFile(m.certificate(d, "privkey.pem"), nil, 0o600)
			}
			return nil
		}
		if m, err = NewManager(db, filepath.Join(base, "services"), &engine.Engine{Run: run, Supported: true}); err != nil {
			t.Fatal(err)
		}
		m.etcDir, m.certDir, m.acmeDir = base, filepath.Join(base, "live"), filepath.Join(base, "acme")
		file := filepath.Join(base, filepath.FromSlash(web.file))
		os.MkdirAll(filepath.Dir(file), 0o700)
		if _, err := db.Exec(`INSERT INTO services (id, spec, secrets) VALUES ('a', '{"domain":"a.example.com","hostPort":20001}', '{}')`); err != nil {
			t.Fatal(err)
		}
		update := func() string {
			if err := m.updateProxy(context.Background(), io.Discard, "docker"); err != nil {
				t.Fatal(name, err, calls)
			}
			b, _ := os.ReadFile(file)
			return string(b)
		}
		// without an email there is no certificate
		first := update()
		if !strings.Contains(first, "127.0.0.1:20001") || strings.Contains(first, "443") {
			t.Fatal(name, first)
		}
		db.Exec(`INSERT INTO settings (name, value) VALUES ('certificate_email', 'me@example.com')`)
		// without certbot, and unable to install it, that is the reported reason
		update()
		if got := m.certificateError(Site{Domain: "a.example.com"}); !strings.Contains(got, "certbot is not installed") ||
			!slices.Contains(calls, "apt-get install -y certbot") {
			t.Fatal(name, got, calls)
		}
		noCertbot = false
		secured := update()
		if !strings.Contains(secured, "443") || !strings.Contains(secured, "privkey.pem") || !strings.Contains(secured, "https://") {
			t.Fatal(name, secured, calls)
		}
		if owned, err := m.setting(ownedCertificate + "a.example.com"); err != nil || owned == "" {
			t.Fatal(name, "certificate not recorded", err)
		}
		// a check reloads the web server after putting the file back
		sites, err := m.sites()
		if err != nil {
			t.Fatal(err)
		}
		if err := m.checkRoutes(context.Background(), io.Discard, name, sites); err != nil ||
			calls[len(calls)-1] != "systemctl try-reload-or-restart "+web.unit {
			t.Fatal(name, err, calls)
		}
		reject = true
		db.Exec(`UPDATE services SET spec = '{"domain":"b.example.com","hostPort":20002}'`)
		if err := m.updateProxy(context.Background(), io.Discard, "docker"); err == nil {
			t.Fatal(name, "rejected configuration accepted")
		}
		if after, _ := os.ReadFile(file); string(after) != secured {
			t.Fatal(name, "not rolled back", string(after))
		}
	}
}
