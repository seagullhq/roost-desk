package services

import (
	"context"
	"crypto/x509"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestFileSites(t *testing.T) {
	m := &Manager{acmeDir: "/var/www/acme"}
	static := Site{Domain: "s.example.com", Kind: siteStatic, Root: "/srv/my site", SPA: true, SecurityHeaders: true, id: "rd-_site0"}
	php := Site{Domain: "p.example.com", Kind: sitePHP, Root: "/var/www/wp", PHPUpstream: "unix//run/php/fpm.sock", BlockXMLRPC: true, id: "rd-_site1"}
	checked := Site{Domain: "h.example.com", Kind: siteService, HealthURI: "/health?x=1", port: 20001, id: "rd-a", ServiceID: "a"}
	sites := []Site{static, php, checked}
	for _, c := range []struct {
		config string
		wants  []string
	}{
		{string(nginxConfig(m, routable(sites, "nginx"), nil)), []string{`root "/srv/my site";`, "try_files $uri $uri/ /index.html;", "X-Frame-Options",
			"fastcgi_pass unix:/run/php/fpm.sock;", "/index.php$is_args$args", `^/xmlrpc\.php(/|$)`, "try_files $fastcgi_script_name =404;"}},
		{string(apacheConfig(m, routable(sites, "apache"), nil)), []string{`DocumentRoot "/srv/my site"`, "FallbackResource /index.html",
			"FallbackResource /index.php", `SetHandler "proxy:unix:/run/php/fpm.sock|fcgi://localhost"`, "hcmethod=GET hcuri=/health?x=1", `^/+xmlrpc\.php(/|$)`}},
		{string(traefikRoutes(routable(sites, "traefik"), nil, false, nil)), []string{"rd-a-health:", `path: "/health?x=1"`}},
	} {
		for _, want := range c.wants {
			if !strings.Contains(c.config, want) {
				t.Errorf("missing %q in:\n%s", want, c.config)
			}
		}
	}
	// what each web server skips
	for proxy, want := range map[string]int{"caddy": 3, "apache": 3, "nginx": 3, "traefik": 1} {
		if got := len(routable(sites, proxy)); got != want {
			t.Error(proxy, got)
		}
	}
	static.Extra = []string{"basic_auth {", "}"}
	if len(routable([]Site{static}, "nginx")) != 0 {
		t.Error("served without its extra lines")
	}
}

func TestFieldInjection(t *testing.T) {
	for _, root := range []string{"/srv/$host", "/srv/a;b", "/srv/a\"b", "/srv/a\nb", "/srv/{x}", "/srv/*", "/srv/<x>", `/srv/a\b`, "/srv/[a]", "relative", "/"} {
		s := Site{Domain: "a.com", Kind: siteStatic, Root: root}
		if _, err := s.normalize(); err == nil {
			t.Errorf("root %q accepted", root)
		}
		// also when it comes from a restored backup
		if len(routable([]Site{s}, "nginx")) != 0 {
			t.Errorf("root %q written", root)
		}
	}
	for _, php := range []string{"127.0.0.1:9000;", "unix//run/a b.sock", "unix//run/a|b", "$x:1", "a:1\nb"} {
		if _, err := (Site{Domain: "a.com", Kind: sitePHP, Root: "/srv/x", PHPUpstream: php}).normalize(); err == nil {
			t.Errorf("php %q accepted", php)
		}
	}
	for _, health := range []string{"/a b", "/a\"", "/$x", "/a\nb", "/{x}"} {
		if _, err := (Site{Domain: "a.com", Kind: siteService, HealthURI: health}).normalize(); err == nil {
			t.Errorf("health %q accepted", health)
		}
	}
}

func TestIssuanceLog(t *testing.T) {
	caddy := parseIssuance([]byte(`not json
{"level":"error","ts":1000.5,"logger":"tls.obtain","msg":"could not get certificate from issuer","identifier":"a.com","issuer":"acme","error":"denied"}
{"level":"error","ts":1000.5,"logger":"tls.renew","msg":"could not get certificate from issuer","identifier":"b.com","issuer":"acme","error":"denied"}
{"level":"info","ts":2000,"logger":"tls.renew","msg":"certificate renewed successfully","identifier":"b.com"}
`), caddyIssuance)
	if caddy["a.com"].error != "denied" || caddy["b.com"].error != "" {
		t.Fatal(caddy)
	}
	traefik := parseIssuance([]byte(`{"level":"error","providerName":"letsencrypt.acme","error":"denied","domains":["a.com"],"time":"2026-12-01T10:00:00Z","message":"Unable to obtain ACME certificate for domains"}
{"level":"error","error":"late","time":"2026-12-01T10:00:00+01:00","message":"Error renewing ACME certificate: {b.com []}"}
`), traefikIssuance)
	if traefik["a.com"].error != "denied" || traefik["b.com"].error != "late" || traefik["a.com"].at.IsZero() {
		t.Fatal(traefik)
	}
	m := &Manager{retried: map[string]time.Time{}}
	s := Site{Domain: "a.com"}
	if got := m.loggedError(s, traefik, nil); got != "a.com: denied" {
		t.Fatal(got)
	}
	// issued after the error
	if got := m.loggedError(s, traefik, &x509.Certificate{NotBefore: traefik["a.com"].at}); got != "" {
		t.Fatal(got)
	}
	m.forgetLogged("a.com", time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC))
	if got := m.loggedError(s, traefik, nil); got != "" {
		t.Fatal(got)
	}
}

func TestUnusedCertbot(t *testing.T) {
	var calls []string
	m := domainManager(t, func(_ context.Context, _ io.Writer, bin string, args ...string) error {
		calls = append(calls, bin+" "+strings.Join(args, " "))
		return nil
	})
	m.etcDir = t.TempDir()
	m.caddyDir = filepath.Join(m.etcDir, "caddy")
	// a.example.com is the domain of a service
	for _, n := range []string{"a.example.com", "old.com", "named.com", "owned.com"} {
		os.MkdirAll(filepath.Join(m.certDir, n), 0o700)
		os.WriteFile(m.certificate(n, chainFile), nil, 0o600)
	}
	if err := m.ownCertificate("owned.com"); err != nil {
		t.Fatal(err)
	}
	conf := filepath.Join(m.etcDir, "nginx", "sites-enabled")
	os.MkdirAll(conf, 0o700)
	os.WriteFile(filepath.Join(conf, "mine"), []byte("ssl_certificate /etc/letsencrypt/live/named.com/fullchain.pem;"), 0o600)
	unused, err := m.unusedCertbot()
	if err != nil || len(unused) != 1 || unused[0].Name != "old.com" {
		t.Fatal(unused, err)
	}
	do := func(name string) int {
		r := httptest.NewRequest("DELETE", "/", nil)
		r.SetPathValue("name", name)
		w := httptest.NewRecorder()
		m.serveDeleteCertbot(w, r)
		return w.Code
	}
	if do("named.com") != http.StatusConflict || do("a.example.com") != http.StatusConflict || len(calls) != 0 {
		t.Fatal(calls)
	}
	if do("old.com") != http.StatusNoContent || !slices.Contains(calls, "certbot delete --non-interactive --cert-name old.com") {
		t.Fatal(calls)
	}
	// a path with a variable can name any of them
	os.WriteFile(filepath.Join(conf, "any"), []byte("ssl_certificate /etc/letsencrypt/live/$ssl_server_name/fullchain.pem;"), 0o600)
	if unused, err := m.unusedCertbot(); err != nil || len(unused) != 0 {
		t.Fatal(unused, err)
	}
}

func TestPublicIPs(t *testing.T) {
	if ips, err := parsePublicIPs([]string{" 203.0.113.10 ", "", "2001:db8::1", "203.0.113.10"}); err != nil || len(ips) != 2 {
		t.Fatal(ips, err)
	}
	for _, bad := range []string{"10.0.0.1", "127.0.0.1", "example.com", "fe80::1%eth0", "0.0.0.0"} {
		if _, err := parsePublicIPs([]string{bad}); err == nil {
			t.Error(bad, "accepted")
		}
	}
}

// removing or changing the main domain keeps the others and a fitting certificate
func TestPrimaryChange(t *testing.T) {
	m := domainManager(t, func(context.Context, io.Writer, string, ...string) error { return nil })
	id, err := m.insertCertificate([]string{"*.example.com"}, sourceUpload, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"a.example.com", "more.example.com"} {
		if err := saveRow(m.db, Site{Domain: d, Kind: siteService, ServiceID: "a", Certificate: id}); err != nil {
			t.Fatal(err)
		}
	}
	if next, err := m.nextDomain("a", "a.example.com"); err != nil || next != "more.example.com" {
		t.Fatal(next, err)
	}
	rename := func(old, domain string) int64 {
		t.Helper()
		spec := serviceSpec{Name: "a", Domain: domain, HostPort: 20001}
		if err := m.saveSpec("a", old, spec); err != nil {
			t.Fatal(err)
		}
		sites, err := m.sites()
		if err != nil || len(sites) == 0 || sites[0].Domain != domain {
			t.Fatal(sites, err)
		}
		return sites[0].Certificate
	}
	if got := rename("a.example.com", "b.example.com"); got != id {
		t.Fatal("covering certificate lost", got)
	}
	// the promoted domain keeps its options
	if got := rename("b.example.com", "more.example.com"); got != id {
		t.Fatal(got)
	}
	if got := rename("more.example.com", "b.other.com"); got != 0 {
		t.Fatal("certificate of another name kept", got)
	}
}
