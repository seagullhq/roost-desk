package services

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"roost-desk/internal/engine"
	"roost-desk/internal/httpx"
)

// The state of the domains: what the DNS says and which certificate is really served.

type dnsState struct {
	OK      bool     `json:"ok"`
	Found   []string `json:"found"`
	Warning string   `json:"warning"`
}

type domainStatus struct {
	Domain   string   `json:"domain"`
	State    string   `json:"state"` // dns, pending, active, expiring, failed, expired, http
	DNS      dnsState `json:"dns"`
	Issuer   string   `json:"issuer"`
	NotAfter int64    `json:"notAfter"` // 0: no certificate
	Error    string   `json:"error"`
}

// publicResolvers are asked instead of the one of the server, which may answer with
// local names or old records.
var publicResolvers = []string{"1.1.1.1:53", "8.8.8.8:53"}

// lookupPublic returns the A and AAAA records of a name; none if it doesn't exist.
func lookupPublic(ctx context.Context, host string) (out []netip.Addr, err error) {
	for _, server := range publicResolvers {
		r := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, network, server)
		}}
		limit, cancel := context.WithTimeout(ctx, 4*time.Second)
		// the dot: no search domains of the server
		out, err = r.LookupNetIP(limit, "ip", host+".")
		cancel()
		var dnsErr *net.DNSError
		if err == nil {
			return out, nil
		}
		if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
			return nil, nil
		}
	}
	return nil, err
}

// interfaceIPs are the public addresses of the network cards. Behind NAT there is none.
func interfaceIPs() []netip.Addr {
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		log.Println("domains:", err)
		return nil
	}
	var out []netip.Addr
	for _, a := range addresses {
		if p, err := netip.ParsePrefix(a.String()); err == nil {
			if ip := p.Addr().Unmap(); ip.IsGlobalUnicast() && !ip.IsPrivate() {
				out = append(out, ip)
			}
		}
	}
	return out
}

// servedCertificate asks the web server of this machine for the certificate of a name.
func servedCertificate(ctx context.Context, host string) (*x509.Certificate, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	// not verified: expired and staging certificates must be shown too
	dialer := tls.Dialer{Config: &tls.Config{ServerName: host, InsecureSkipVerify: true}}
	conn, err := dialer.DialContext(ctx, "tcp", "127.0.0.1:443")
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	certs := conn.(*tls.Conn).ConnectionState().PeerCertificates
	// the default certificate of a web server is for another name
	if len(certs) == 0 || certs[0].VerifyHostname(host) != nil {
		return nil, errors.New("no certificate for this name")
	}
	return certs[0], nil
}

// certificateState of a served certificate: "expiring" means that less than a quarter
// of its lifetime is left, so the renewal is not working.
func certificateState(c *x509.Certificate, now time.Time) string {
	switch left := c.NotAfter.Sub(now); {
	case left <= 0:
		return "expired"
	case left < c.NotAfter.Sub(c.NotBefore)/4:
		return "expiring"
	}
	return "active"
}

// localName reports whether a name never has public DNS records.
func localName(name string) bool {
	name = "." + name
	return slices.ContainsFunc([]string{".localhost", ".local", ".internal", ".home.arpa"}, func(suffix string) bool {
		return strings.HasSuffix(name, suffix)
	})
}

// checkDNS reports whether the names point to this server. Another address is only a
// warning: it can be a CDN or a proxy.
func (m *Manager) checkDNS(ctx context.Context, names []string) dnsState {
	server := m.publicIPs()
	out := dnsState{OK: true, Found: []string{}}
	var warnings []string
	warn := func(name, text string) {
		out.OK = false
		warnings = append(warnings, name+": "+text)
	}
	for _, name := range names {
		if localName(name) {
			// nothing to fix in the DNS: the state is the one of the certificate
			warnings = append(warnings, name+": local name without public DNS, only Caddy gives it a certificate, from its own authority")
			continue
		}
		found, err := m.lookup(ctx, name)
		if err != nil {
			warn(name, "the DNS could not be asked: "+err.Error())
			continue
		}
		if len(found) == 0 {
			warn(name, "no A or AAAA record")
			continue
		}
		unknown := false
		for _, ip := range found {
			ip = ip.Unmap()
			if !slices.Contains(out.Found, ip.String()) {
				out.Found = append(out.Found, ip.String())
			}
			unknown = unknown || !slices.Contains(server, ip)
		}
		if len(server) == 0 {
			warn(name, "the public address of the server is not known here (NAT): set it on this page, or check the records yourself")
		} else if unknown {
			warn(name, "points to an address that is not of this server (a CDN or proxy, or a wrong record)")
		}
	}
	out.Warning = strings.Join(warnings, "; ")
	return out
}

// setCertificateError records or, with nil, forgets why a name has no certificate. It
// reports whether one was recorded already.
func (m *Manager) setCertificateError(host string, err error) (repeated bool) {
	m.certMu.Lock()
	defer m.certMu.Unlock()
	_, repeated = m.certErrors[host]
	if err == nil {
		delete(m.certErrors, host)
	} else {
		m.certErrors[host] = err.Error()
	}
	return repeated
}

func (m *Manager) certificateError(s Site) string {
	m.certMu.Lock()
	defer m.certMu.Unlock()
	for _, n := range s.names() {
		if e := m.certErrors[n]; e != "" {
			return n + ": " + e
		}
	}
	return ""
}

func (m *Manager) siteStatus(ctx context.Context, s Site, automatic bool, logged map[string]issuance) domainStatus {
	out := domainStatus{Domain: s.Domain, DNS: m.checkDNS(ctx, s.served()), Error: m.certificateError(s)}
	host, _ := s.hosts()
	c, err := m.probe(ctx, host)
	if out.Error == "" && s.Certificate == 0 {
		out.Error = m.loggedError(s, logged, c)
	}
	if err == nil {
		out.State, out.NotAfter = certificateState(c, time.Now()), c.NotAfter.Unix()
		out.Issuer = issuerName(c)
		return out
	}
	switch {
	case out.Error != "":
		out.State = "failed"
	case !automatic && s.Certificate == 0:
		out.State = "http"
	case !out.DNS.OK:
		out.State = "dns"
	default:
		out.State = "pending"
	}
	return out
}

// automatic reports whether the web server asks for certificates: all but Caddy need
// the email.
func (m *Manager) automatic(proxy string) (bool, error) {
	if proxy == "caddy" {
		return true, nil
	}
	email, err := m.certificateEmail()
	return proxy != "" && email != "", err
}

func (m *Manager) serveDomainStatus(w http.ResponseWriter, r *http.Request) {
	sites, err := m.sites()
	if err != nil {
		internalError(w, err)
		return
	}
	proxy := m.engine.Proxy(r.Context())
	automatic, err := m.automatic(proxy)
	if err != nil {
		internalError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	logged := m.issuanceLog(ctx, proxy)
	out := make([]domainStatus, len(sites))
	var wg sync.WaitGroup
	limit := make(chan struct{}, 10)
	for i, s := range sites {
		wg.Go(func() {
			limit <- struct{}{}
			defer func() { <-limit }()
			// a site the web server doesn't serve gets no certificate
			out[i] = m.siteStatus(ctx, s, automatic && len(routable([]Site{s}, proxy)) > 0, logged)
		})
	}
	wg.Wait()
	httpx.WriteJSON(w, out)
}

// serveRetryDomain makes the web server ask for the certificate again.
func (m *Manager) serveRetryDomain(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Force bool `json:"force"`
	}
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	sites, err := m.sites()
	if err != nil {
		internalError(w, err)
		return
	}
	i := slices.IndexFunc(sites, func(s Site) bool { return s.Domain == r.PathValue("domain") })
	if i < 0 {
		http.Error(w, "domain not found", http.StatusNotFound)
		return
	}
	site := sites[i]
	proxy := m.engine.Proxy(r.Context())
	automatic, err := m.automatic(proxy)
	if err != nil {
		internalError(w, err)
		return
	}
	if !automatic || len(routable([]Site{site}, proxy)) == 0 {
		http.Error(w, "the web server can't ask for this certificate: check the web server and the certificate email", http.StatusConflict)
		return
	}
	// without a public address there is nothing to compare with
	if !body.Force && len(m.publicIPs()) > 0 {
		if dns := m.checkDNS(r.Context(), site.served()); !dns.OK {
			http.Error(w, "the DNS does not point to this server: "+dns.Warning, http.StatusConflict)
			return
		}
	}
	for _, n := range site.names() {
		m.setCertificateError(n, nil)
		m.forgetLogged(n, time.Now())
	}
	m.background(func(ctx context.Context) {
		var out engine.LogBuffer
		if err := m.retry(ctx, &out, proxy, site); err != nil {
			m.notify("Certificate for "+site.Domain, "/domains", err)
		}
	})
	w.WriteHeader(http.StatusAccepted)
}

func (m *Manager) retry(ctx context.Context, out io.Writer, proxy string, site Site) error {
	if proxy == "nginx" || proxy == "apache" {
		if err := m.renewCertbot(ctx, out, site); err != nil {
			return err
		}
	}
	// writing the routes restarts Traefik, which asks again when it starts
	if err := m.refreshProxy(ctx, out); err != nil {
		return err
	}
	// the reload of the unit of Caddy is forced, also without changes
	if proxy == "caddy" {
		return m.engine.Run(ctx, out, "systemctl", "reload", "caddy")
	}
	return nil
}

// renewCertbot renews the existing certificates of a site; a missing one is requested
// with the routes.
func (m *Manager) renewCertbot(ctx context.Context, out io.Writer, site Site) error {
	if site.Certificate != 0 {
		return nil
	}
	m.restoreMu.RLock()
	defer m.restoreMu.RUnlock()
	m.certbotMu.Lock()
	defer m.certbotMu.Unlock()
	for _, n := range site.served() {
		if fileExists(m.certificate(n, "fullchain.pem")) {
			if err := m.engine.Run(ctx, out, "certbot", "renew", "--non-interactive", "--cert-name", n); err != nil {
				err = fmt.Errorf("certbot: %w", err)
				m.setCertificateError(n, err)
				return err
			}
		}
	}
	return nil
}

// certificateCheck is the time between two checks of the served certificates.
const certificateCheck = time.Hour

// watchCertificates renews the DNS certificates and notifies expiring and expired ones
// until the context ends.
func (m *Manager) watchCertificates(ctx context.Context) {
	ticker := time.NewTicker(certificateCheck)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if err := m.renewCertificates(ctx, time.Now()); err != nil {
			log.Println("certificates:", err)
		}
		if err := m.checkCertificates(ctx, time.Now()); err != nil {
			log.Println("certificates:", err)
		}
	}
}

// checkCertificates notifies each problem once: again only after it changes. What was
// notified is kept in the settings, so a restart doesn't repeat it.
func (m *Manager) checkCertificates(ctx context.Context, now time.Time) error {
	proxy := m.engine.Proxy(ctx)
	if proxy == "" {
		return nil
	}
	sites, err := m.sites()
	if err != nil {
		return err
	}
	for _, s := range routable(sites, proxy) {
		host, _ := s.hosts()
		c, err := m.probe(ctx, host)
		if err != nil {
			continue // no answer says nothing about the certificate
		}
		name := "certificate_notified:" + host
		state := certificateState(c, now)
		if state == "active" {
			if _, err := m.db.Exec(`DELETE FROM settings WHERE name = ?`, name); err != nil {
				return err
			}
			continue
		}
		value := state + " " + c.NotAfter.UTC().Format(time.RFC3339)
		res, err := m.db.Exec(`INSERT INTO settings (name, value) VALUES (?, ?)
			ON CONFLICT (name) DO UPDATE SET value = excluded.value WHERE value <> excluded.value`, name, value)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			if err != nil {
				return err
			}
			continue
		}
		verb := "expires on "
		if state == "expired" {
			verb = "expired on "
		}
		m.notify("Certificate for "+host, "/domains", errors.New("the certificate "+verb+c.NotAfter.UTC().Format("2006-01-02")+" and was not renewed"))
	}
	return nil
}
