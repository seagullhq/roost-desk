package services

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// testPair is a self-signed certificate and its key.
func testPair(t *testing.T, until time.Time, names ...string) (chain, key string) {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test CA"},
		NotBefore: until.Add(-90 * 24 * time.Hour), NotAfter: until, DNSNames: names}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: encoded}))
}

func TestParseCertificate(t *testing.T) {
	now := time.Now()
	chain, key := testPair(t, now.Add(time.Hour), "a.example.com")
	// a key pasted with the chain stays out of it
	p, err := parseCertificate([]byte(key+chain), []byte(key), now)
	if err != nil || strings.Contains(string(p.chain), "PRIVATE") {
		t.Fatal(err, string(p.chain))
	}
	_, other := testPair(t, now.Add(time.Hour), "a.example.com")
	expired, expiredKey := testPair(t, now.Add(-time.Hour), "a.example.com")
	unnamed, unnamedKey := testPair(t, now.Add(time.Hour))
	for _, bad := range [][2]string{{chain, other}, {expired, expiredKey}, {unnamed, unnamedKey}, {"x", key}, {chain, "x"}} {
		if _, err := parseCertificate([]byte(bad[0]), []byte(bad[1]), now); err == nil {
			t.Error("accepted", bad[0])
		}
	}
	for domain, want := range map[string]bool{"example.com": true, "a.example.com": true, "b.a.example.com": false, "other.com": false} {
		if coversName([]string{"example.com", "*.example.com"}, domain) != want {
			t.Error(domain)
		}
	}
}

func TestCertificateAPI(t *testing.T) {
	var calls []string
	m := domainManager(t, func(_ context.Context, _ io.Writer, bin string, args ...string) error {
		calls = append(calls, bin+" "+strings.Join(args, " "))
		return nil
	})
	mux := http.NewServeMux()
	m.certificateRoutes(mux, fakeGuard{})
	m.domainRoutes(mux, fakeGuard{})
	do := func(want int, method, path string, body any) string {
		t.Helper()
		b, _ := json.Marshal(body)
		r := httptest.NewRequest(method, path, strings.NewReader(string(b)))
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(&http.Cookie{Name: "user", Value: "root"})
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		m.jobs.Wait()
		if w.Code != want {
			t.Fatalf("%s %s: got %d %q, want %d", method, path, w.Code, w.Body, want)
		}
		return w.Body.String()
	}
	type obj = map[string]any

	chain, key := testPair(t, time.Now().Add(time.Hour), "a.example.com")
	got := do(200, "POST", "/api/certificates", obj{"certificate": chain, "key": key})
	if strings.Contains(got, "PRIVATE") {
		t.Fatal("key returned", got)
	}
	site := obj{"domain": "a.example.com", "kind": "service", "serviceId": "a", "certificate": 9}
	do(400, "PUT", "/api/domains/a.example.com", site) // unknown
	site["certificate"], site["www"] = 1, "to-www"
	do(400, "PUT", "/api/domains/a.example.com", site) // www is not covered
	site["www"] = "none"
	do(204, "PUT", "/api/domains/a.example.com", site)
	_, keyPath, ok := m.certFiles(1)
	if !ok || !slices.ContainsFunc(calls, func(c string) bool {
		return strings.HasPrefix(c, "chown caddy:caddy ") && strings.HasSuffix(c, keyPath)
	}) {
		t.Fatal(ok, calls)
	}
	do(409, "DELETE", "/api/certificates/1", nil)
	do(409, "POST", "/api/certificates/1/renew", obj{}) // uploaded

	dns := obj{"domains": []string{"*.example.org", "example.org"}, "provider": "cloudflare", "token": "secret-token"}
	do(409, "POST", "/api/certificates/dns", dns) // no email
	if _, err := m.db.Exec(`INSERT INTO settings (name, value) VALUES ('certificate_email', 'me@example.org'), ('certificate_staging', '1')`); err != nil {
		t.Fatal(err)
	}
	fail := true
	requests := 0
	m.obtain = func(_ context.Context, s certificateSettings, token string, names []string) ([]byte, []byte, error) {
		requests++
		if !s.Staging || s.Email != "me@example.org" {
			t.Error(s)
		}
		if fail {
			return nil, nil, errors.New("refused " + token)
		}
		c, k := testPair(t, time.Now().Add(90*24*time.Hour), names...)
		return []byte(c), []byte(k), nil
	}
	do(202, "POST", "/api/certificates/dns", dns)
	// the same names, in any order, queue no other order
	do(409, "POST", "/api/certificates/dns", obj{"domains": []string{"example.org", "*.EXAMPLE.org"}, "provider": "cloudflare", "token": "other"})
	list := do(200, "GET", "/api/certificates", nil)
	if strings.Contains(list, "secret-token") || !strings.Contains(list, "refused [token]") {
		t.Fatal(list)
	}
	// not before the pause, and a repeated failure is notified once
	now := time.Now()
	for _, later := range []time.Duration{time.Hour, 13 * time.Hour} {
		if err := m.renewCertificates(context.Background(), now.Add(later)); err != nil {
			t.Fatal(err)
		}
	}
	var notified int
	if err := m.db.QueryRow(`SELECT count(*) FROM notifications`).Scan(&notified); err != nil || notified != 1 || requests != 2 {
		t.Fatal(err, notified, requests)
	}
	fail = false
	do(202, "POST", "/api/certificates/2/renew", obj{})
	if _, _, ok := m.certFiles(2); !ok {
		t.Fatal("no files", do(200, "GET", "/api/certificates", nil))
	}
	// renewed when less than a third of the lifetime is left
	for later, want := range map[time.Duration]int{50 * 24 * time.Hour: 3, 70 * 24 * time.Hour: 4} {
		requests = 3
		if err := m.renewCertificates(context.Background(), now.Add(later)); err != nil || requests != want {
			t.Fatal(later, err, requests)
		}
	}
	do(204, "DELETE", "/api/certificates/2", nil)
	if _, err := os.Stat(m.certificateFolder(2)); !os.IsNotExist(err) {
		t.Fatal("files stayed", err)
	}
}
