package services

import (
	"context"
	"crypto/x509"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"roost-desk/internal/engine"
)

func TestBalanced(t *testing.T) {
	for _, ok := range [][]string{nil, {"encode gzip"}, {"handle /a* {", "\trespond {path} 200", "}"}, {`respond "a { b"`, "# }"}} {
		if err := balanced(ok); err != nil {
			t.Error(ok, err)
		}
	}
	for _, bad := range [][]string{{"}"}, {"handle {"}, {"}", "evil.com {"}, {`respond "a`, `}"`}, {`respond "}"`},
		{"respond <<X"}, {`a \`}, {"a\nb"}} {
		if balanced(bad) == nil {
			t.Error("accepted", bad)
		}
	}
}

func TestSiteRoutes(t *testing.T) {
	services := []service{{ID: "blog", Spec: serviceSpec{Domain: "example.com", HostPort: 20001}}}
	options := defaultSite()
	options.Domain, options.ServiceID, options.WWW, options.HSTS = "example.com", "blog", wwwToWWW, true
	static := Site{Domain: "files.example.com", Kind: siteStatic, Root: "/srv/files", SPA: true, WWW: wwwNone}
	sites := siteList(services, []Site{options, static})
	if len(sites) != 2 || !sites[0].Primary || sites[0].Upstream != "127.0.0.1:20001" {
		t.Fatalf("%+v", sites)
	}
	got := string(caddyfile(sites, nil))
	for _, want := range []string{"www.example.com {\n\theader Strict-Transport-Security",
		"\nexample.com {\n\tredir https://www.example.com{uri} permanent",
		"http://files.example.com, https://files.example.com {", "try_files {path} /index.html"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	// Traefik skips static sites
	if len(routable(sites, "traefik")) != 1 {
		t.Error("static site routed")
	}
	traefik := string(traefikRoutes(sites, map[string]bool{"www.example.com": true}, true, nil))
	for _, want := range []string{"redirectRegex", "stsSeconds", "middlewares: [rd-blog-https]"} {
		if !strings.Contains(traefik, want) {
			t.Errorf("missing %q in:\n%s", want, traefik)
		}
	}
}

func TestRenamePrimary(t *testing.T) {
	row := func(d string) Site { return Site{Domain: d, ServiceID: "a", Certificate: 3} }
	rows := []Site{row("old.com"), row("more.com")}
	if got := renamePrimary(rows, "a", "old.com", "new.com", func(Site) bool { return false }); got[0].Domain != "new.com" || got[0].Certificate != 0 || rows[0].Domain != "old.com" {
		t.Fatal(got, rows)
	}
	for _, domain := range []string{"more.com", ""} {
		if got := renamePrimary(rows, "a", "old.com", domain, nil); len(got) != 1 || got[0].Domain != "more.com" {
			t.Fatal(domain, got)
		}
	}
}

func TestGlobalOptions(t *testing.T) {
	s := certificateSettings{"me@example.com", true}
	for _, main := range []string{"", "a.com {\n}\n", "# mine\n{\n\tdebug\n}\na.com {\n}\n"} {
		got := globalOptions(main, s)
		if !strings.Contains(got, "email me@example.com") || !strings.Contains(got, stagingCA) || globalOptions(got, s) != got {
			t.Fatal(got)
		}
		if back := globalOptions(got, certificateSettings{}); back != main {
			t.Fatalf("%q became %q", main, back)
		}
	}
	// the options of the user win
	if got := globalOptions("{\n\temail own@example.com\n}\n", s); strings.Contains(got, "me@example.com") || !strings.Contains(got, stagingCA) {
		t.Fatal(got)
	}
}

func domainManager(t *testing.T, run func(context.Context, io.Writer, string, ...string) error) *Manager {
	base := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(base, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	m, err := NewManager(db, filepath.Join(base, "services"), &engine.Engine{Run: run, Supported: true})
	if err != nil {
		t.Fatal(err)
	}
	m.caddyDir, m.certDir = base, filepath.Join(base, "live")
	if _, err := db.Exec(`INSERT INTO services (id, spec, secrets) VALUES ('a', '{"name":"a","domain":"a.example.com","hostPort":20001}', '{}')`); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestDomainAPI(t *testing.T) {
	reject := false
	var calls []string
	m := domainManager(t, func(_ context.Context, _ io.Writer, bin string, args ...string) error {
		calls = append(calls, bin+" "+strings.Join(args, " "))
		if reject && bin == "caddy" && args[0] == "validate" {
			return errors.New("bad")
		}
		return nil
	})
	mux := http.NewServeMux()
	m.domainRoutes(mux, fakeGuard{})
	do := func(want int, method, path, body string) {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(&http.Cookie{Name: "user", Value: "root"})
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		m.jobs.Wait()
		if w.Code != want {
			t.Fatalf("%s %s: got %d %q, want %d", method, path, w.Code, w.Body, want)
		}
	}
	count := func() int {
		rows, err := m.domainRows()
		if err != nil {
			t.Fatal(err)
		}
		return len(rows)
	}
	do(204, "POST", "/api/domains", `{"domain":"b.example.com","kind":"service","serviceId":"a"}`)
	do(409, "POST", "/api/domains", `{"domain":"a.example.com","kind":"service","serviceId":"a"}`)
	// the redirected name is taken too
	do(409, "POST", "/api/domains", `{"domain":"www.b.example.com","kind":"static","root":"/srv/x","www":"to-apex"}`)
	do(400, "POST", "/api/domains", `{"domain":"c.example.com","kind":"static","root":"/srv/x","extra":["}"]}`)
	do(409, "DELETE", "/api/domains/a.example.com", "")
	do(409, "PUT", "/api/domains/a.example.com", `{"domain":"z.example.com","kind":"service","serviceId":"a"}`)
	do(204, "PUT", "/api/domains/a.example.com", `{"domain":"a.example.com","kind":"service","serviceId":"a","hsts":true}`)
	reject = true
	do(400, "PUT", "/api/domains/b.example.com", `{"domain":"c.example.com","kind":"service","serviceId":"a"}`)
	reject = false
	if sites, _ := m.sites(); count() != 2 || sites[1].Domain != "b.example.com" {
		t.Fatal("not put back", sites)
	}
	// the certificate of a removed domain goes too, if the panel asked for it
	for _, d := range []string{"b.example.com", "manual.example.com"} {
		os.MkdirAll(filepath.Join(m.certDir, d), 0o700)
		os.WriteFile(m.certificate(d, "fullchain.pem"), nil, 0o600)
	}
	if err := m.ownCertificate("b.example.com"); err != nil {
		t.Fatal(err)
	}
	do(204, "POST", "/api/domains", `{"domain":"manual.example.com","kind":"service","serviceId":"a"}`)
	do(204, "DELETE", "/api/domains/manual.example.com", "")
	// a restore blocks the changes
	m.restoreMu.Lock()
	do(409, "DELETE", "/api/domains/b.example.com", "")
	m.restoreMu.Unlock()
	do(204, "DELETE", "/api/domains/b.example.com", "")
	if !slices.Contains(calls, "certbot delete --non-interactive --cert-name b.example.com") ||
		slices.ContainsFunc(calls, func(c string) bool { return strings.HasSuffix(c, "--cert-name manual.example.com") }) {
		t.Fatal(calls)
	}
	// a service can't take the domain of another site
	do(204, "POST", "/api/domains", `{"domain":"s.example.com","kind":"static","root":"/srv/x"}`)
	if taken, err := m.domainOwner("new", "", "s.example.com"); err != nil || taken == "" {
		t.Fatal(taken, err)
	}
	do(204, "DELETE", "/api/domains/s.example.com", "")
	// removing a service removes its domains
	if _, err := m.db.Exec(`DELETE FROM services`); err != nil || count() != 0 {
		t.Fatal(err, count())
	}
}

// a removal missed because the web server failed happens at the next update
func TestCertificateCleanupLater(t *testing.T) {
	fail := true
	var calls []string
	m := domainManager(t, func(_ context.Context, _ io.Writer, bin string, args ...string) error {
		calls = append(calls, bin+" "+strings.Join(args, " "))
		if fail && bin == "caddy" && args[0] == "validate" {
			return errors.New("bad")
		}
		return nil
	})
	os.MkdirAll(filepath.Join(m.certDir, "a.example.com"), 0o700)
	os.WriteFile(m.certificate("a.example.com", "fullchain.pem"), nil, 0o600)
	if err := m.ownCertificate("a.example.com"); err != nil {
		t.Fatal(err)
	}
	s, _, err := m.get("a")
	if err != nil {
		t.Fatal(err)
	}
	deleted := func() bool {
		return slices.Contains(calls, "certbot delete --non-interactive --cert-name a.example.com")
	}
	if err := m.remove(context.Background(), io.Discard, "docker", s); err != nil || deleted() {
		t.Fatal(err, calls)
	}
	fail = false
	if err := m.updateProxy(context.Background(), io.Discard, "docker"); err != nil || !deleted() {
		t.Fatal(err, calls)
	}
}

// a domain saved before the limit on its labels stays editable
func TestLongLabelUnchanged(t *testing.T) {
	m := domainManager(t, func(context.Context, io.Writer, string, ...string) error { return nil })
	long := strings.Repeat("a", 64) + ".example.com"
	if _, err := m.db.Exec(`UPDATE services SET spec = json_set(spec, '$.domain', ?)`, long); err != nil {
		t.Fatal(err)
	}
	spec, err := serviceSpec{Type: "image", Name: "a", Image: "nginx", Port: 80, Domain: long}.normalize()
	if err != nil {
		t.Fatal(err)
	}
	if err := m.checkService(context.Background(), spec, "a"); err != nil {
		t.Fatal(err)
	}
	spec.Domain = "b" + long[1:]
	if m.checkService(context.Background(), spec, "a") == nil {
		t.Fatal("new long label accepted")
	}
}

func TestCheckArchiveEntries(t *testing.T) {
	for target, want := range map[string]bool{
		"../../archive/a.com/cert1.pem": true, "cert1.pem": true, "./x/y": true,
		"/etc/passwd": false, "../../../etc": false, "x/../../..": false, "d/../x": false, "": false,
	} {
		if insideLink("live/a.com/cert.pem", target) != want {
			t.Error(target)
		}
	}
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "acme.json"), nil, 0o600)
	if err := checkTree(root, "acme.json"); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(root, "traefik.yml"), nil, 0o600)
	if checkTree(root, "acme.json") == nil {
		t.Fatal("other file accepted")
	}
	if err := os.Symlink("../outside", filepath.Join(root, "link")); err != nil {
		t.Skip("links can't be created here:", err)
	}
	if checkTree(root, ".") == nil {
		t.Fatal("link outside accepted")
	}
}

func TestDomainStatus(t *testing.T) {
	m := domainManager(t, func(context.Context, io.Writer, string, ...string) error { return nil })
	here := netip.MustParseAddr("203.0.113.10")
	m.serverIPs = func() []netip.Addr { return []netip.Addr{here} }
	found := []netip.Addr{here}
	m.lookup = func(context.Context, string) ([]netip.Addr, error) { return found, nil }
	now := time.Now()
	var served *x509.Certificate
	m.probe = func(context.Context, string) (*x509.Certificate, error) {
		if served == nil {
			return nil, errors.New("none")
		}
		return served, nil
	}
	sites, err := m.sites()
	if err != nil {
		t.Fatal(err)
	}
	state := func() string { return m.siteStatus(context.Background(), sites[0], true, nil).State }
	if got := state(); got != "pending" {
		t.Fatal(got)
	}
	found = []netip.Addr{netip.MustParseAddr("198.51.100.1")}
	if got := state(); got != "dns" {
		t.Fatal(got)
	}
	// of a lifetime of 90 days
	for want, left := range map[string]time.Duration{"active": 60, "expiring": 10, "expired": -1} {
		served = &x509.Certificate{NotBefore: now.Add((left - 90) * 24 * time.Hour), NotAfter: now.Add(left * 24 * time.Hour)}
		if got := state(); got != want {
			t.Fatal(want, got)
		}
	}
	// notified once
	served = &x509.Certificate{NotBefore: now.Add(-80 * 24 * time.Hour), NotAfter: now.Add(10 * 24 * time.Hour)}
	for range 2 {
		if err := m.checkCertificates(context.Background(), now); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	if err := m.db.QueryRow(`SELECT count(*) FROM notifications`).Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}
