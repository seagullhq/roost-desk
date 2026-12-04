package services

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"roost-desk/internal/httpx"
)

// Certificates of the panel: uploaded ones, and those it asks for through the DNS (see
// acme.go). Their files are in panelCertDir, one folder per certificate, and the web
// server in use reads them from there.

const (
	sourceUpload = "upload"
	sourceDNS    = "dns"

	providerCloudflare = "cloudflare"

	chainFile = "fullchain.pem"
	keyFile   = "privkey.pem"

	// time between two attempts of a certificate that failed: the authority limits them
	retryDNS = 12 * time.Hour
)

// certificate of the panel, as listed. The token of the DNS provider is never part of it.
type panelCertificate struct {
	ID       int64    `json:"id"`
	Names    []string `json:"names"`
	Issuer   string   `json:"issuer"`
	NotAfter int64    `json:"notAfter"` // 0: not issued yet
	Source   string   `json:"source"`   // upload or dns
	Error    string   `json:"error"`    // of the last request

	notBefore, attempted int64
}

func migratePanelCertificates(db *sql.DB) error {
	// AUTOINCREMENT: a new certificate must not take the folder or the sites of a deleted one
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS certificates (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		names      TEXT NOT NULL,
		issuer     TEXT NOT NULL DEFAULT '',
		not_before INTEGER NOT NULL DEFAULT 0,
		not_after  INTEGER NOT NULL DEFAULT 0,
		source     TEXT NOT NULL,
		token      TEXT NOT NULL DEFAULT '',
		error      TEXT NOT NULL DEFAULT '',
		attempted  INTEGER NOT NULL DEFAULT 0
	)`)
	return err
}

// CertificateDir holds private keys: nothing else may show it.
func (m *Manager) CertificateDir() string { return m.panelCertDir }

func (m *Manager) certificateFolder(id int64) string {
	return filepath.Join(m.panelCertDir, strconv.FormatInt(id, 10))
}

// panelCertFiles returns the files of a certificate, if it has them.
func (m *Manager) panelCertFiles(id int64) (cert, key string, ok bool) {
	dir := m.certificateFolder(id)
	cert, key = filepath.Join(dir, chainFile), filepath.Join(dir, keyFile)
	return cert, key, fileExists(cert) && fileExists(key)
}

// traversableDir creates a folder whose files can be opened by name, but not listed:
// the user of Caddy reaches its keys through it.
func traversableDir(dir string) error {
	if err := os.MkdirAll(dir, 0o711); err != nil {
		return err
	}
	return os.Chmod(dir, 0o711) // whatever the umask
}

// replaceFile writes a file whole, with the given permissions, before it takes its name.
func replaceFile(path string, content []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".new-*") // 0600
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // fails after the rename
	_, err = f.Write(content)
	if err = errors.Join(err, f.Chmod(mode), f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func (m *Manager) writeCertificate(id int64, chain, key []byte) error {
	dir := m.certificateFolder(id)
	if err := errors.Join(traversableDir(m.panelCertDir), traversableDir(dir)); err != nil {
		return err
	}
	if err := replaceFile(filepath.Join(dir, keyFile), key, 0o600); err != nil {
		return err
	}
	return replaceFile(filepath.Join(dir, chainFile), chain, 0o644)
}

// giveKeysToCaddy makes the keys of the sites readable by Caddy, which doesn't run as
// root, unlike the other web servers. The error only means there is no such user.
func (m *Manager) giveKeysToCaddy(ctx context.Context, sites []Site) {
	for _, s := range sites {
		if s.Certificate == 0 {
			continue
		}
		if _, key, ok := m.certFiles(s.Certificate); ok {
			m.engine.Run(ctx, io.Discard, "chown", "caddy:caddy", key)
		}
	}
}

// parsedCertificate is a checked pair of PEM files.
type parsedCertificate struct {
	chain, key []byte // only the blocks that belong to each file
	leaf       *x509.Certificate
}

// parseCertificate checks that the key matches the first certificate of the chain, which
// must name domains and not be expired. The errors never quote the input.
func parseCertificate(chain, key []byte, now time.Time) (out parsedCertificate, err error) {
	// rebuilt: a key pasted with the chain must not end in the readable file
	for rest := chain; ; {
		var block *pem.Block
		if block, rest = pem.Decode(rest); block == nil {
			break
		}
		if block.Type == "CERTIFICATE" {
			if _, err := x509.ParseCertificate(block.Bytes); err != nil {
				return out, errors.New("the chain has an invalid certificate")
			}
			out.chain = append(out.chain, pem.EncodeToMemory(block)...)
		}
	}
	if out.chain == nil {
		return out, errors.New("the certificate is not in PEM format")
	}
	for rest := key; ; {
		var block *pem.Block
		if block, rest = pem.Decode(rest); block == nil {
			break
		}
		if strings.HasSuffix(block.Type, "PRIVATE KEY") {
			out.key = pem.EncodeToMemory(block)
			break
		}
	}
	if out.key == nil {
		return out, errors.New("the private key is not in PEM format")
	}
	pair, err := tls.X509KeyPair(out.chain, out.key)
	if err != nil {
		return out, errors.New("the private key does not match the certificate, or it is encrypted or not supported")
	}
	if out.leaf, err = x509.ParseCertificate(pair.Certificate[0]); err != nil {
		return out, errors.New("invalid certificate")
	}
	if !now.Before(out.leaf.NotAfter) {
		return out, errors.New("the certificate is expired")
	}
	if len(out.leaf.DNSNames) == 0 {
		return out, errors.New("the certificate names no domain (subject alternative name)")
	}
	return out, nil
}

func issuerName(c *x509.Certificate) string {
	name := c.Issuer.CommonName
	if len(c.Issuer.Organization) > 0 {
		name = strings.TrimSpace(c.Issuer.Organization[0] + " " + name)
	}
	return name
}

// coversName reports whether a certificate is valid for a domain: the same name, or a
// wildcard over its first label.
func coversName(names []string, domain string) bool {
	_, parent, _ := strings.Cut(domain, ".")
	return slices.ContainsFunc(names, func(n string) bool {
		wild, ok := strings.CutPrefix(n, "*.")
		return strings.EqualFold(n, domain) || ok && strings.EqualFold(wild, parent)
	})
}

func (m *Manager) panelCertificates() ([]panelCertificate, error) {
	rows, err := m.db.Query(`SELECT id, names, issuer, not_before, not_after, source, error, attempted FROM certificates ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []panelCertificate{}
	for rows.Next() {
		var c panelCertificate
		var names string
		if err := rows.Scan(&c.ID, &names, &c.Issuer, &c.notBefore, &c.NotAfter, &c.Source, &c.Error, &c.attempted); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(names), &c.Names); err != nil {
			return nil, fmt.Errorf("certificate %d: %w", c.ID, err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (m *Manager) panelCertificate(id int64) (panelCertificate, bool, error) {
	all, err := m.panelCertificates()
	i := slices.IndexFunc(all, func(c panelCertificate) bool { return c.ID == id })
	if err != nil || i < 0 {
		return panelCertificate{}, false, err
	}
	return all[i], true, nil
}

// checkCertificate refuses a site whose certificate doesn't exist or lacks one of its names.
func (m *Manager) checkCertificate(s Site) error {
	if s.Certificate == 0 {
		return nil
	}
	c, ok, err := m.panelCertificate(s.Certificate)
	if err != nil {
		return err
	}
	if !ok {
		return httpError{http.StatusBadRequest, "certificate not found"}
	}
	for _, n := range s.served() {
		if !coversName(c.Names, n) {
			return httpError{http.StatusBadRequest, "the certificate does not cover " + n}
		}
	}
	return nil
}

func (m *Manager) certificateRoutes(mux *http.ServeMux, a httpx.Guard) {
	mux.HandleFunc("GET /api/certificates", a.RequireAdmin(m.serveCertificateList))
	mux.HandleFunc("POST /api/certificates", a.RequireAdmin(m.serveUploadCertificate))
	mux.HandleFunc("POST /api/certificates/dns", a.RequireAdmin(m.serveRequestCertificate))
	mux.HandleFunc("POST /api/certificates/{id}/renew", a.RequireAdmin(m.serveRenewCertificate))
	mux.HandleFunc("DELETE /api/certificates/{id}", a.RequireAdmin(m.serveDeleteCertificate))
}

func (m *Manager) serveCertificateList(w http.ResponseWriter, _ *http.Request) {
	all, err := m.panelCertificates()
	if err != nil {
		internalError(w, err)
		return
	}
	httpx.WriteJSON(w, all)
}

func (m *Manager) insertCertificate(names []string, source, token string) (int64, error) {
	encoded, err := json.Marshal(names)
	if err != nil {
		return 0, err
	}
	res, err := m.db.Exec(`INSERT INTO certificates (names, source, token) VALUES (?, ?, ?)`, string(encoded), source, token)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// sameNames compares two lists of names, whatever their order.
func sameNames(a, b []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
}

// insertDNSCertificate refuses names that have a DNS certificate: each request is an
// order to the authority, which limits them.
func (m *Manager) insertDNSCertificate(names []string, token string) (int64, error) {
	// no other request may insert them meanwhile
	m.mu.Lock()
	defer m.mu.Unlock()
	all, err := m.panelCertificates()
	if err != nil {
		return 0, err
	}
	if slices.ContainsFunc(all, func(c panelCertificate) bool { return c.Source == sourceDNS && sameNames(c.Names, names) }) {
		return 0, httpError{http.StatusConflict, "a certificate for these domains exists already: renew it, or delete it first"}
	}
	return m.insertCertificate(names, sourceDNS, token)
}

// storeCertificate writes the files of a certificate and then what its row says about them.
func (m *Manager) storeCertificate(id int64, p parsedCertificate) error {
	names, err := json.Marshal(p.leaf.DNSNames)
	if err != nil {
		return err
	}
	if err := m.writeCertificate(id, p.chain, p.key); err != nil {
		return err
	}
	_, err = m.db.Exec(`UPDATE certificates SET names = ?, issuer = ?, not_before = ?, not_after = ?, error = '' WHERE id = ?`,
		string(names), issuerName(p.leaf), p.leaf.NotBefore.Unix(), p.leaf.NotAfter.Unix(), id)
	return err
}

func (m *Manager) serveUploadCertificate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Certificate string `json:"certificate"`
		Key         string `json:"key"`
	}
	if !httpx.ReadJSONLimit(w, r, &body, 256*1024) || !m.holdRestore(w) {
		return
	}
	defer m.restoreMu.RUnlock()
	p, err := parseCertificate([]byte(body.Certificate), []byte(body.Key), time.Now())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	id, err := m.insertCertificate(p.leaf.DNSNames, sourceUpload, "")
	if err != nil {
		internalError(w, err)
		return
	}
	if err := m.storeCertificate(id, p); err != nil {
		_, e := m.db.Exec(`DELETE FROM certificates WHERE id = ?`, id)
		internalError(w, errors.Join(err, e, os.RemoveAll(m.certificateFolder(id))))
		return
	}
	c, _, err := m.panelCertificate(id)
	if err != nil {
		internalError(w, err)
		return
	}
	httpx.WriteJSON(w, c)
}

// dnsNames cleans the names of a request; wildcards are allowed.
func dnsNames(domains []string) ([]string, bool) {
	var out []string
	for _, d := range domains {
		name, wildcard := strings.CutPrefix(strings.TrimSpace(d), "*.")
		name, ok := cleanDomain(name)
		if !ok {
			return nil, false
		}
		if wildcard {
			name = "*." + name
		}
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	// the most Let's Encrypt puts in one certificate
	return out, len(out) > 0 && len(out) <= 100
}

func (m *Manager) serveRequestCertificate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Domains  []string `json:"domains"`
		Provider string   `json:"provider"`
		Token    string   `json:"token"`
	}
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	names, ok := dnsNames(body.Domains)
	if !ok {
		http.Error(w, "enter from 1 to 100 valid domains", http.StatusBadRequest)
		return
	}
	if body.Provider != providerCloudflare {
		http.Error(w, "the only DNS provider is cloudflare", http.StatusBadRequest)
		return
	}
	token := strings.TrimSpace(body.Token)
	if token == "" || len(token) > 500 || strings.ContainsFunc(token, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		http.Error(w, "enter the API token", http.StatusBadRequest)
		return
	}
	if !m.hasCertificateEmail(w) || !m.holdRestore(w) {
		return
	}
	defer m.restoreMu.RUnlock()
	id, err := m.insertDNSCertificate(names, token)
	if err != nil {
		writeError(w, err)
		return
	}
	m.requestLater(id)
	w.WriteHeader(http.StatusAccepted)
}

// hasCertificateEmail answers the request if the email is missing: saving it accepts the
// terms of the authority.
func (m *Manager) hasCertificateEmail(w http.ResponseWriter) bool {
	email, err := m.certificateEmail()
	if err != nil {
		internalError(w, err)
		return false
	}
	if email == "" {
		http.Error(w, "set the certificate email in Server Settings first", http.StatusConflict)
		return false
	}
	return true
}

func (m *Manager) serveRenewCertificate(w http.ResponseWriter, r *http.Request) {
	var body struct{}
	if !httpx.ReadJSON(w, r, &body) || !m.holdRestore(w) {
		return
	}
	defer m.restoreMu.RUnlock()
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	c, ok, err := m.panelCertificate(id)
	switch {
	case err != nil:
		internalError(w, err)
	case !ok:
		http.Error(w, "certificate not found", http.StatusNotFound)
	case c.Source != sourceDNS:
		http.Error(w, "an uploaded certificate can't be renewed: upload the new one", http.StatusConflict)
	case m.hasCertificateEmail(w):
		// asked by hand: a new failure is notified again
		if _, err := m.db.Exec(`UPDATE certificates SET error = '' WHERE id = ?`, id); err != nil {
			internalError(w, err)
			return
		}
		m.requestLater(id)
		w.WriteHeader(http.StatusAccepted)
	}
}

func (m *Manager) serveDeleteCertificate(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if !m.holdRestore(w) {
		return
	}
	defer m.restoreMu.RUnlock()
	// no site may choose it meanwhile
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok, err := m.panelCertificate(id); err != nil {
		internalError(w, err)
		return
	} else if !ok {
		http.Error(w, "certificate not found", http.StatusNotFound)
		return
	}
	rows, err := m.domainRows()
	if err != nil {
		internalError(w, err)
		return
	}
	if i := slices.IndexFunc(rows, func(s Site) bool { return s.Certificate == id }); i >= 0 {
		http.Error(w, rows[i].Domain+" uses this certificate", http.StatusConflict)
		return
	}
	if _, err := m.db.Exec(`DELETE FROM certificates WHERE id = ?`, id); err != nil {
		internalError(w, err)
		return
	}
	if err := os.RemoveAll(m.certificateFolder(id)); err != nil {
		internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// requestLater asks for a DNS certificate in the background.
func (m *Manager) requestLater(id int64) {
	m.background(func(ctx context.Context) {
		m.requestCertificate(ctx, id, time.Now())
	})
}

// requestCertificate gets a new certificate for a DNS one and reloads the web server if a
// site uses it. A failure is recorded and notified once, until a success or a request by hand.
func (m *Manager) requestCertificate(ctx context.Context, id int64, now time.Time) {
	// one at a time: they share the account of the authority
	m.acmeMu.Lock()
	defer m.acmeMu.Unlock()
	c, ok, err := m.panelCertificate(id)
	if err != nil || !ok {
		if err != nil {
			m.notify("DNS certificate", "/domains", err)
		}
		return
	}
	title := "Certificate for " + strings.Join(c.Names, ", ")
	used, err := m.issueCertificate(ctx, c, now)
	if err != nil {
		var previous string
		// no row: deleted meanwhile
		if m.db.QueryRow(`SELECT error FROM certificates WHERE id = ?`, id).Scan(&previous) != nil {
			return
		}
		_, e := m.db.Exec(`UPDATE certificates SET error = ? WHERE id = ?`, err.Error(), id)
		if previous == "" {
			m.notify(title, "/domains", errors.Join(err, e))
		}
		return
	}
	if used && m.engine.Proxy(ctx) != "" {
		if err := m.refreshProxy(ctx, io.Discard); err != nil {
			m.notify(title+": reload of the web server", "/domains", err)
		}
	}
}

// issueCertificate obtains and stores the certificate, and reports whether a site uses it.
func (m *Manager) issueCertificate(ctx context.Context, c panelCertificate, now time.Time) (used bool, err error) {
	if _, err := m.db.Exec(`UPDATE certificates SET attempted = ? WHERE id = ?`, now.Unix(), c.ID); err != nil {
		return false, err
	}
	var token string
	if err := m.db.QueryRow(`SELECT token FROM certificates WHERE id = ?`, c.ID).Scan(&token); err != nil {
		return false, err
	}
	settings, err := m.certificateSettings()
	if err != nil {
		return false, err
	}
	if settings.Email == "" {
		return false, errors.New("set the certificate email in Server Settings")
	}
	chain, key, err := m.obtain(ctx, settings, token, c.Names)
	if err != nil {
		// the error of a provider must not carry the token
		if token != "" {
			err = errors.New(strings.ReplaceAll(err.Error(), token, "[token]"))
		}
		return false, err
	}
	p, err := parseCertificate(chain, key, now)
	if err != nil {
		return false, err
	}
	// no restore replaces the certificate meanwhile
	m.restoreMu.RLock()
	defer m.restoreMu.RUnlock()
	// no web server reads half of the pair, and no deletion happens meanwhile
	m.proxyMu.Lock()
	defer m.proxyMu.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	// deleted, or replaced by a restore, during the request
	if current, ok, err := m.panelCertificate(c.ID); err != nil || !ok || current.Source != sourceDNS || !sameNames(current.Names, c.Names) {
		return false, err
	}
	if err := m.storeCertificate(c.ID, p); err != nil {
		return false, err
	}
	rows, err := m.domainRows()
	return slices.ContainsFunc(rows, func(s Site) bool { return s.Certificate == c.ID }), err
}

// renewalDue: less than a third of the lifetime is left, or there is no certificate yet.
func renewalDue(c panelCertificate, now time.Time) bool {
	if c.Source != sourceDNS || c.Error != "" && now.Sub(time.Unix(c.attempted, 0)) < retryDNS {
		return false
	}
	return c.NotAfter == 0 || c.NotAfter-now.Unix() < (c.NotAfter-c.notBefore)/3
}

// renewCertificates asks again for the DNS certificates that need it.
func (m *Manager) renewCertificates(ctx context.Context, now time.Time) error {
	all, err := m.panelCertificates()
	if err != nil {
		return err
	}
	for _, c := range all {
		if renewalDue(c, now) {
			limit, cancel := context.WithTimeout(ctx, jobTimeout)
			m.requestCertificate(limit, c.ID, now)
			cancel()
		}
	}
	return nil
}
