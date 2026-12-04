package services

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"log"
	"regexp"
	"strings"
	"time"
)

// Caddy and Traefik ask for the certificates by themselves: why one failed is only in
// their journal, which both write as JSON lines.

// issuance is the last thing the journal says about the certificate of a name.
type issuance struct {
	at    time.Time
	error string // empty: obtained
}

// caddyIssuance reads a line of CertMagic, the library of Caddy that obtains certificates.
func caddyIssuance(line []byte) (names []string, out issuance) {
	var l struct {
		TS         float64 `json:"ts"`
		Msg        string  `json:"msg"`
		Identifier string  `json:"identifier"`
		Error      string  `json:"error"`
	}
	if json.Unmarshal(line, &l) != nil || l.Identifier == "" {
		return nil, out
	}
	switch l.Msg {
	case "could not get certificate from issuer":
		out.error = l.Error
	case "certificate obtained successfully", "certificate renewed successfully":
	default:
		return nil, out
	}
	out.at = time.UnixMilli(int64(l.TS * 1000))
	return []string{l.Identifier}, out
}

// a failed renewal names the domain only in the message, as {example.com [other]}
var traefikRenewal = regexp.MustCompile(`^Error renewing ACME certificate: \{(\S+) \[`)

// traefikIssuance reads a line of the ACME provider of Traefik. It logs no success at
// the level in use.
func traefikIssuance(line []byte) (names []string, out issuance) {
	var l struct {
		Time    time.Time `json:"time"`
		Message string    `json:"message"`
		Domains []string  `json:"domains"`
		Error   string    `json:"error"`
	}
	if json.Unmarshal(line, &l) != nil || l.Error == "" {
		return nil, out
	}
	if strings.HasPrefix(l.Message, "Unable to obtain ACME certificate for domain") {
		names = l.Domains
	} else if found := traefikRenewal.FindStringSubmatch(l.Message); found != nil {
		names = found[1:]
	} else {
		return nil, out
	}
	return names, issuance{l.Time, l.Error}
}

// parseIssuance keeps the last entry of each name.
func parseIssuance(journal []byte, parse func([]byte) ([]string, issuance)) map[string]issuance {
	out := map[string]issuance{}
	for line := range bytes.Lines(journal) {
		names, i := parse(bytes.TrimSpace(line))
		for _, n := range names {
			out[strings.ToLower(n)] = i
		}
	}
	return out
}

// issuanceLog reads the journal of Caddy or Traefik; nothing for the other web servers,
// whose certificates the panel requests itself.
func (m *Manager) issuanceLog(ctx context.Context, proxy string) map[string]issuance {
	var parse func([]byte) ([]string, issuance)
	switch proxy {
	case "caddy":
		parse = caddyIssuance
	case "traefik":
		parse = traefikIssuance
	default:
		return nil
	}
	var out bytes.Buffer
	// ponytail: read at every status request; cache it if the journal makes the page slow
	if err := m.engine.Run(ctx, &out, "journalctl", "-u", proxy, "--since", "-7 days", "-n", "10000", "-o", "cat", "--no-pager"); err != nil {
		log.Println("domains: journal of", proxy+":", err)
		return nil
	}
	return parseIssuance(out.Bytes(), parse)
}

// forgetLogged ignores the errors written before a retry.
func (m *Manager) forgetLogged(name string, before time.Time) {
	m.certMu.Lock()
	defer m.certMu.Unlock()
	m.retried[name] = before
}

// loggedError returns why the web server failed to obtain a certificate of the site.
// served is the certificate answered now, if any: one issued after an error ends it.
func (m *Manager) loggedError(s Site, logged map[string]issuance, served *x509.Certificate) string {
	m.certMu.Lock()
	defer m.certMu.Unlock()
	host, _ := s.hosts()
	for _, n := range s.served() {
		i, ok := logged[n]
		if !ok || i.error == "" || i.at.Before(m.retried[n]) {
			continue
		}
		// the authorities date a certificate up to an hour before its issue
		if n == host && served != nil && served.NotBefore.After(i.at.Add(-2*time.Hour)) {
			continue
		}
		e := i.error
		if len(e) > 1000 {
			e = strings.ToValidUTF8(e[:1000], "") + "…"
		}
		return n + ": " + e
	}
	return ""
}
