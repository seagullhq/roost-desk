package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"roost-desk/internal/engine"
	"roost-desk/internal/httpx"
)

// Domains. The domain of the form of a service stays in its spec; the domains table
// holds the options of any domain, plus the additional and custom ones. The web server
// issues the automatic certificates: the panel only configures it.

const (
	siteService = "service"
	siteStatic  = "static"
	sitePHP     = "php"

	wwwNone   = "none"
	wwwToWWW  = "to-www"
	wwwToApex = "to-apex"
)

// Site is a domain with its options.
type Site struct {
	Domain          string   `json:"domain"`
	Kind            string   `json:"kind"`
	ServiceID       string   `json:"serviceId"`
	Primary         bool     `json:"primary"`  // the domain of the service form
	Upstream        string   `json:"upstream"` // read only
	ForceHTTPS      bool     `json:"forceHttps"`
	HSTS            bool     `json:"hsts"`
	WWW             string   `json:"www"`
	Certificate     int64    `json:"certificate"` // 0: automatic
	Root            string   `json:"root"`
	SPA             bool     `json:"spa"`
	PHPUpstream     string   `json:"phpUpstream"`
	BlockXMLRPC     bool     `json:"blockXmlrpc"`
	SecurityHeaders bool     `json:"securityHeaders"`
	HealthURI       string   `json:"healthUri"`
	Extra           []string `json:"extra"`

	port int    // loopback port of the service; 0: it has none
	id   string // unique name of the site, for Traefik
}

func defaultSite() Site {
	return Site{Kind: siteService, ForceHTTPS: true, WWW: wwwNone, Extra: []string{}}
}

// hosts are the name that serves the site and the one redirected to it, if any.
func (s Site) hosts() (main, alias string) {
	apex := strings.TrimPrefix(s.Domain, "www.")
	switch s.WWW {
	case wwwToWWW:
		return "www." + apex, apex
	case wwwToApex:
		return apex, "www." + apex
	}
	return s.Domain, ""
}

// served are the names the web server answers: the main one first.
func (s Site) served() []string {
	main, alias := s.hosts()
	if alias == "" {
		return []string{main}
	}
	return []string{main, alias}
}

// names are all the names the site takes.
func (s Site) names() []string {
	out := s.served()
	if !slices.Contains(out, s.Domain) {
		out = append(out, s.Domain)
	}
	return out
}

func migrateDomains(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS domains (
		domain     TEXT PRIMARY KEY,
		service_id TEXT NOT NULL DEFAULT '',
		options    TEXT NOT NULL
	);
	CREATE TRIGGER IF NOT EXISTS domains_of_deleted_service AFTER DELETE ON services
	BEGIN DELETE FROM domains WHERE service_id = OLD.id; END`)
	return err
}

func (m *Manager) domainRows() ([]Site, error) {
	rows, err := m.db.Query(`SELECT domain, service_id, options FROM domains ORDER BY domain`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Site
	for rows.Next() {
		var domain, service, options string
		if err := rows.Scan(&domain, &service, &options); err != nil {
			return nil, err
		}
		s := defaultSite()
		if err := json.Unmarshal([]byte(options), &s); err != nil {
			return nil, fmt.Errorf("domain %s: %w", domain, err)
		}
		s.Domain, s.ServiceID = domain, service
		out = append(out, s)
	}
	return out, rows.Err()
}

// siteList joins the domains of the services with the rows of the table. The domain of
// a service wins over a row that repeats it.
func siteList(services []service, rows []Site) []Site {
	out := []Site{}
	taken := map[string]bool{}
	byID := map[string]service{}
	for _, s := range services {
		byID[s.ID] = s
		d := s.Spec.Domain
		if d == "" {
			continue
		}
		site := defaultSite()
		if i := slices.IndexFunc(rows, func(r Site) bool { return r.Domain == d && r.ServiceID == s.ID }); i >= 0 {
			site = rows[i]
		}
		site.Domain, site.Kind, site.ServiceID, site.Primary = d, siteService, s.ID, true
		site.port, site.id = s.Spec.HostPort, "rd-"+s.ID
		taken[d] = true
		out = append(out, site)
	}
	count := map[string]int{}
	for i, r := range rows {
		if taken[r.Domain] {
			continue
		}
		r.Primary = false
		if r.Kind == siteService {
			s, ok := byID[r.ServiceID]
			if !ok {
				continue
			}
			// without its own domain the service publishes no port
			if s.Spec.Domain != "" {
				r.port = s.Spec.HostPort
			}
			count[s.ID]++
			// "_" is not part of a service name
			r.id = "rd-" + s.ID + "_" + strconv.Itoa(count[s.ID])
		} else {
			r.id = "rd-_site" + strconv.Itoa(i)
		}
		out = append(out, r)
	}
	for i := range out {
		switch s := &out[i]; {
		case s.Kind == sitePHP:
			s.Upstream = s.PHPUpstream
		case s.port != 0:
			s.Upstream = "127.0.0.1:" + strconv.Itoa(s.port)
		}
		if out[i].Extra == nil {
			out[i].Extra = []string{}
		}
	}
	return out
}

func (m *Manager) sites() ([]Site, error) {
	services, err := m.list()
	if err != nil {
		return nil, err
	}
	rows, err := m.domainRows()
	if err != nil {
		return nil, err
	}
	return siteList(services, rows), nil
}

// unsupported says why a web server can't do what a site asks; empty if it can.
func unsupported(s Site, proxy string) string {
	switch {
	case proxy == "caddy":
	case len(s.Extra) > 0:
		return "extra Caddyfile lines need Caddy"
	case proxy == "traefik" && s.Kind != siteService:
		return "Traefik can't serve files: static and PHP sites need Caddy, nginx or Apache"
	case proxy == "nginx" && s.HealthURI != "":
		return "nginx has no active health checks: they need Caddy, Apache or Traefik"
	}
	return ""
}

// routable are the sites a web server can serve. A service is routed also without the
// options this web server lacks; a static or PHP site is not, as its extra lines may
// restrict the access to it. Rows with fields that a request would be refused for, as
// those of a restored backup, are never written.
func routable(sites []Site, proxy string) []Site {
	var out []Site
	for _, s := range sites {
		served := s.Kind == siteService && s.port != 0 ||
			(s.Kind == siteStatic || s.Kind == sitePHP) && unsupported(s, proxy) == ""
		// the names go in the configuration too
		if served && domainName.MatchString(s.Domain) && s.checkFields() == nil {
			out = append(out, s)
		}
	}
	return out
}

// takenBy returns the first of the names that a site other than the ignored ones has.
func takenBy(sites []Site, names []string, ignore func(Site) bool) string {
	for _, s := range sites {
		if ignore != nil && ignore(s) {
			continue
		}
		for _, n := range s.names() {
			if slices.Contains(names, n) {
				return n
			}
		}
	}
	return ""
}

// cleanDomain is the one validation of a domain, for services and sites.
func cleanDomain(domain string) (string, bool) {
	domain = strings.ToLower(strings.TrimSpace(domain))
	if len(domain) > 253 || !domainName.MatchString(domain) {
		return domain, false
	}
	for label := range strings.SplitSeq(domain, ".") {
		if len(label) > 63 {
			return domain, false
		}
	}
	return domain, true
}

var (
	healthPath = regexp.MustCompile(`^/[A-Za-z0-9_.~/?=&%-]{0,199}$`)
	// no character that a web server reads as syntax, variable or pattern
	siteFolder = regexp.MustCompile("^/[^\"'`{}\\\\$;<>*?#%\\[\\]\\pC]*$")
	phpAddress = regexp.MustCompile(`^(unix//[A-Za-z0-9_./-]+|[A-Za-z0-9_.\[\]:-]+:[0-9]{1,5})$`)
)

const (
	maxExtra    = 200
	maxExtraLen = 1000
)

// balanced checks that raw lines of a Caddyfile can't close or leave open the block
// they are written in.
func balanced(lines []string) error {
	depth := 0
	for _, line := range lines {
		if len(line) > maxExtraLen || strings.ContainsFunc(line, func(r rune) bool { return r != '\t' && unicode.IsControl(r) }) {
			return errors.New("extra: single lines of at most 1000 characters")
		}
		// they would continue on the following lines
		if strings.Contains(line, "<<") || strings.HasSuffix(line, `\`) {
			return errors.New("extra: heredocs and line continuations are not supported")
		}
		for i := 0; i < len(line); {
			switch c := line[i]; {
			case c == ' ' || c == '\t':
				i++
			case c == '#':
				i = len(line)
			case c == '"' || c == '`':
				j := i + 1
				for j < len(line) && line[j] != c {
					if c == '"' && line[j] == '\\' {
						j++
					}
					j++
				}
				if j >= len(line) {
					return errors.New("extra: a quote is not closed")
				}
				if text := line[i+1 : j]; text == "{" || text == "}" {
					return errors.New("extra: quoted braces are not supported")
				}
				i = j + 1
			default:
				j := i
				for j < len(line) && line[j] != ' ' && line[j] != '\t' {
					j++
				}
				switch line[i:j] {
				case "{":
					depth++
				case "}":
					depth--
				}
				if depth < 0 {
					return errors.New("extra: braces are not balanced")
				}
				i = j
			}
		}
	}
	if depth != 0 {
		return errors.New("extra: braces are not balanced")
	}
	return nil
}

// normalize cleans a site of a request and drops the fields of other kinds.
func (s Site) normalize() (Site, error) {
	var ok bool
	if s.Domain, ok = cleanDomain(s.Domain); !ok {
		return s, errors.New("invalid domain")
	}
	if s.WWW == "" {
		s.WWW = wwwNone
	}
	if s.WWW != wwwNone && s.WWW != wwwToWWW && s.WWW != wwwToApex {
		return s, errors.New("www: none, to-www or to-apex")
	}
	for _, n := range s.names() {
		if _, ok := cleanDomain(n); !ok {
			return s, errors.New("invalid domain")
		}
	}
	if s.Certificate < 0 {
		return s, errors.New("invalid certificate")
	}
	s.Root, s.PHPUpstream, s.HealthURI = strings.TrimSpace(s.Root), strings.TrimSpace(s.PHPUpstream), strings.TrimSpace(s.HealthURI)
	switch s.Kind {
	case siteService:
		s.Root, s.PHPUpstream, s.SPA = "", "", false
	case siteStatic, sitePHP:
		s.ServiceID, s.HealthURI = "", ""
		if s.Kind == siteStatic {
			s.PHPUpstream = ""
		} else {
			s.SPA = false
		}
	default:
		return s, errors.New("kind: service, static or php")
	}
	if s.Extra == nil {
		s.Extra = []string{}
	}
	return s, s.checkFields()
}

// checkFields refuses the values that can't be written in a configuration: the web
// servers run with high privileges.
func (s Site) checkFields() error {
	if s.WWW != "" && s.WWW != wwwNone && s.WWW != wwwToWWW && s.WWW != wwwToApex {
		return errors.New("www: none, to-www or to-apex")
	}
	if s.Kind == siteStatic || s.Kind == sitePHP {
		if !siteFolder.MatchString(s.Root) || path.Clean(s.Root) == "/" {
			return errors.New("enter the folder of the site: an absolute path, not the root, without quotes or symbols such as $ ; { } * ?")
		}
		if s.Kind == sitePHP && !phpAddress.MatchString(s.PHPUpstream) {
			return errors.New("PHP: enter an address, as 127.0.0.1:9000 or unix//run/php/php-fpm.sock")
		}
	}
	if s.HealthURI != "" && !healthPath.MatchString(s.HealthURI) {
		return errors.New("health check: a path, as /health")
	}
	if len(s.Extra) > maxExtra {
		return errors.New("extra: at most 200 lines")
	}
	return balanced(s.Extra)
}

func saveRow(q querier, s Site) error {
	s.Upstream, s.Primary = "", false
	options, err := json.Marshal(s)
	if err != nil {
		return err
	}
	_, err = q.Exec(`INSERT INTO domains (domain, service_id, options) VALUES (?, ?, ?)
		ON CONFLICT (domain) DO UPDATE SET service_id = excluded.service_id, options = excluded.options`, s.Domain, s.ServiceID, string(options))
	return err
}

// renamePrimary keeps the rows in step with a new domain of a service: the options
// follow it. The chosen certificate stays only if covers says it fits the new names.
func renamePrimary(rows []Site, id, old, domain string, covers func(Site) bool) []Site {
	if old == domain || old == "" && domain == "" {
		return rows
	}
	own := func(d string) func(Site) bool {
		return func(r Site) bool { return r.ServiceID == id && r.Domain == d }
	}
	rows = slices.Clone(rows)
	// an additional domain that becomes the primary one keeps its options
	if domain == "" || slices.ContainsFunc(rows, own(domain)) {
		return slices.DeleteFunc(rows, own(old))
	}
	if i := slices.IndexFunc(rows, own(old)); i >= 0 {
		rows[i].Domain = domain
		if rows[i].Certificate != 0 && !covers(rows[i]) {
			rows[i].Certificate = 0
		}
	}
	return rows
}

// moveRow is renamePrimary on the table.
func moveRow(q querier, rows []Site, id, old, domain string, covers func(Site) bool) error {
	after := renamePrimary(rows, id, old, domain, covers)
	i := slices.IndexFunc(rows, func(r Site) bool { return r.ServiceID == id && r.Domain == old })
	if old == domain || i < 0 {
		return nil
	}
	if _, err := q.Exec(`DELETE FROM domains WHERE domain = ?`, old); err != nil {
		return err
	}
	// renamed, not dropped
	if len(after) == len(rows) {
		return saveRow(q, after[i])
	}
	return nil
}

// certificateCover returns whether the certificate of a site covers all its names. It
// reads the certificates at once: the result can be used inside a transaction.
func (m *Manager) certificateCover() (func(Site) bool, error) {
	all, err := m.panelCertificates()
	return func(s Site) bool {
		i := slices.IndexFunc(all, func(c panelCertificate) bool { return c.ID == s.Certificate })
		return i >= 0 && !slices.ContainsFunc(s.served(), func(n string) bool { return !coversName(all[i].Names, n) })
	}, err
}

// nextDomain returns the additional domain that becomes the main one of a service whose
// main domain is removed, so its domains stay routed; empty if it has no other.
func (m *Manager) nextDomain(id, current string) (string, error) {
	rows, err := m.domainRows()
	i := slices.IndexFunc(rows, func(r Site) bool { return r.ServiceID == id && r.Kind == siteService && r.Domain != current })
	if i < 0 {
		return "", err
	}
	return rows[i].Domain, err
}

func (m *Manager) domainRoutes(mux *http.ServeMux, a httpx.Guard) {
	mux.HandleFunc("GET /api/domains", a.RequireAdmin(m.serveDomains))
	mux.HandleFunc("POST /api/domains", a.RequireAdmin(m.serveSaveDomain))
	mux.HandleFunc("PUT /api/domains/{domain}", a.RequireAdmin(m.serveSaveDomain))
	mux.HandleFunc("DELETE /api/domains/{domain}", a.RequireAdmin(m.serveDeleteDomain))
	mux.HandleFunc("GET /api/domains/status", a.RequireAdmin(m.serveDomainStatus))
	mux.HandleFunc("POST /api/domains/{domain}/retry", a.RequireAdmin(m.serveRetryDomain))
	mux.HandleFunc("PUT /api/settings/public-ips", a.RequireAdmin(m.serveSetPublicIPs))
	mux.HandleFunc("GET /api/certbot", a.RequireAdmin(m.serveUnusedCertbot))
	mux.HandleFunc("DELETE /api/certbot/{name}", a.RequireAdmin(m.serveDeleteCertbot))
}

func (m *Manager) serveDomains(w http.ResponseWriter, r *http.Request) {
	sites, err := m.sites()
	if err != nil {
		internalError(w, err)
		return
	}
	warning := ""
	if m.FirewallWarning != nil {
		warning = m.FirewallWarning(r.Context())
	}
	configured, err := m.configuredIPs()
	if err != nil {
		internalError(w, err)
		return
	}
	httpx.WriteJSON(w, map[string]any{"proxy": m.engine.Proxy(r.Context()), "serverIps": ipStrings(m.publicIPs()),
		"publicIps": ipStrings(configured), "sites": sites, "firewallWarning": warning})
}

// httpError is an answer to a change that is refused.
type httpError struct {
	code    int
	message string
}

func (e httpError) Error() string { return e.message }

func writeError(w http.ResponseWriter, err error) {
	var refused httpError
	if errors.As(err, &refused) {
		http.Error(w, err.Error(), refused.code)
		return
	}
	internalError(w, err)
}

// domainEdit checks a request against the current sites and returns the row to delete
// and the one to save.
type domainEdit func(proxy string, sites []Site) (remove string, save *Site, err error)

// changeDomains saves a change of the table and applies it to the web server. If that
// rejects it, the table is put back.
func (m *Manager) changeDomains(ctx context.Context, edit domainEdit) error {
	if !m.restoreMu.TryRLock() {
		return errRestoring
	}
	defer m.restoreMu.RUnlock()
	// no deploy may read the change before it is accepted
	m.proxyMu.Lock()
	defer m.proxyMu.Unlock()
	proxy := m.engine.Proxy(ctx)
	if proxy == "" {
		return httpError{http.StatusConflict, "a web server is required: install Caddy, nginx, Apache or Traefik from Server Settings"}
	}
	undo, err := m.saveDomains(proxy, edit)
	if err != nil {
		return err
	}
	var out logTail
	if err := m.writeRoutes(ctx, &out, "", proxy); err != nil {
		return errors.Join(httpError{http.StatusBadRequest, strings.TrimSpace(err.Error() + "\n" + string(out))}, undo())
	}
	// certificates are asked and removed afterwards: it can take minutes
	m.background(func(ctx context.Context) {
		var log engine.LogBuffer
		if proxy != "nginx" && proxy != "apache" {
			m.dropCertificates(ctx, &log)
		} else if err := m.refreshProxy(ctx, &log); err != nil {
			m.notify("HTTPS certificates", "/domains", err)
		}
	})
	return nil
}

// saveDomains writes the change, returning the way back. The caller holds proxyMu.
func (m *Manager) saveDomains(proxy string, edit domainEdit) (undo func() error, err error) {
	// guards the checks made before inserting
	m.mu.Lock()
	defer m.mu.Unlock()
	before, err := m.sites()
	if err != nil {
		return
	}
	rows, err := m.domainRows()
	if err != nil {
		return
	}
	remove, save, err := edit(proxy, before)
	if err != nil {
		return
	}
	touched := []string{remove}
	if save != nil {
		touched = append(touched, save.Domain)
	}
	undo = func() error {
		var errs []error
		for _, d := range touched {
			_, err := m.db.Exec(`DELETE FROM domains WHERE domain = ?`, d)
			errs = append(errs, err)
		}
		for _, r := range rows {
			if slices.Contains(touched, r.Domain) {
				errs = append(errs, saveRow(m.db, r))
			}
		}
		return errors.Join(errs...)
	}
	tx, err := m.db.Begin()
	if err != nil {
		return
	}
	defer tx.Rollback()
	if remove != "" {
		if _, err = tx.Exec(`DELETE FROM domains WHERE domain = ?`, remove); err != nil {
			return
		}
	}
	if save != nil {
		if err = saveRow(tx, *save); err != nil {
			return
		}
	}
	err = tx.Commit()
	return
}

// background runs a task that outlives its request.
func (m *Manager) background(task func(ctx context.Context)) {
	m.jobs.Add(1)
	go func() {
		defer m.jobs.Done()
		ctx, cancel := context.WithTimeout(context.Background(), jobTimeout)
		defer cancel()
		task(ctx)
	}()
}

// refreshProxy writes the routes again with the web server in use, then handles the
// certificates of certbot.
func (m *Manager) refreshProxy(ctx context.Context, out io.Writer) error {
	name, err := func() (string, error) {
		m.proxyMu.Lock()
		defer m.proxyMu.Unlock()
		name := m.engine.Proxy(ctx)
		return name, m.writeRoutes(ctx, out, m.engine.Detect(ctx), name)
	}()
	if err != nil {
		return err
	}
	return m.finishProxy(ctx, out, name)
}

// finishProxy is the slow part of a proxy update, after the routes are in place: it
// asks certbot for the missing certificates and removes the ones left without a site.
// The caller holds neither proxyMu nor restoreMu.
func (m *Manager) finishProxy(ctx context.Context, out io.Writer, name string) error {
	if err := m.requestCertificates(ctx, out, name); err != nil {
		return err
	}
	m.dropCertificates(ctx, out)
	return nil
}

// ownedCertificate prefixes the settings that name the certificates of certbot the
// panel asked for: it deletes no other one.
const ownedCertificate = "certbot_owned:"

func (m *Manager) ownCertificate(name string) error {
	_, err := m.db.Exec(`INSERT INTO settings (name, value) VALUES (?, '1') ON CONFLICT (name) DO NOTHING`, ownedCertificate+name)
	return err
}

// orphanCertificates are the names of the certificates of the panel in certbot that no
// site has.
func (m *Manager) orphanCertificates() ([]string, error) {
	sites, err := m.sites()
	if err != nil {
		return nil, err
	}
	rows, err := m.db.Query(`SELECT name FROM settings WHERE name LIKE 'certbot!_owned:%' ESCAPE '!' ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		if name = strings.TrimPrefix(name, ownedCertificate); takenBy(sites, []string{name}, nil) == "" {
			out = append(out, name)
		}
	}
	return out, rows.Err()
}

// dropCertificates removes the certbot certificates of names no site has anymore: they
// would be renewed, and fail, forever. Call it once no configuration names them. It
// looks at all of them, so a removal that was missed or failed happens the next time.
func (m *Manager) dropCertificates(ctx context.Context, out io.Writer) {
	warn := func(err error) { fmt.Fprintln(out, "warning:", err) }
	if err := m.forgetCertificateErrors(); err != nil {
		warn(err)
		return
	}
	// without waiting for a running request when there is nothing to remove
	if names, err := m.orphanCertificates(); err != nil || len(names) == 0 {
		if err != nil {
			warn(err)
		}
		return
	}
	m.restoreMu.RLock()
	defer m.restoreMu.RUnlock()
	m.certbotMu.Lock()
	defer m.certbotMu.Unlock()
	// no site may take a name meanwhile
	m.proxyMu.Lock()
	defer m.proxyMu.Unlock()
	names, err := m.orphanCertificates()
	if err != nil {
		warn(err)
		return
	}
	for _, n := range names {
		if fileExists(m.certificate(n, "fullchain.pem")) {
			if err := m.engine.Run(ctx, out, "certbot", "delete", "--non-interactive", "--cert-name", n); err != nil {
				m.notify("Removal of the certificate of "+n, "/domains", err)
				continue
			}
		}
		if _, err := m.db.Exec(`DELETE FROM settings WHERE name = ?`, ownedCertificate+n); err != nil {
			warn(err)
		}
	}
}

// forgetCertificateErrors drops the errors of the names no site has anymore.
func (m *Manager) forgetCertificateErrors() error {
	sites, err := m.sites()
	if err != nil {
		return err
	}
	m.certMu.Lock()
	defer m.certMu.Unlock()
	maps.DeleteFunc(m.certErrors, func(n string, _ string) bool { return takenBy(sites, []string{n}, nil) == "" })
	return nil
}

func (m *Manager) serveSaveDomain(w http.ResponseWriter, r *http.Request) {
	body := defaultSite()
	if !httpx.ReadJSONLimit(w, r, &body, 256*1024) {
		return
	}
	old := r.PathValue("domain") // empty: a new one
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Minute)
	defer cancel()
	err := m.changeDomains(ctx, func(proxy string, sites []Site) (string, *Site, error) {
		site, err := body.normalize()
		if err != nil {
			return "", nil, httpError{http.StatusBadRequest, err.Error()}
		}
		var current Site
		if old != "" {
			i := slices.IndexFunc(sites, func(s Site) bool { return s.Domain == old })
			if i < 0 {
				return "", nil, httpError{http.StatusNotFound, "domain not found"}
			}
			current = sites[i]
		}
		if current.Primary && (site.Domain != old || site.Kind != siteService || site.ServiceID != current.ServiceID) {
			return "", nil, httpError{http.StatusConflict, "this is the domain of a service: change it in the service"}
		}
		if reason := unsupported(site, proxy); reason != "" {
			return "", nil, httpError{http.StatusConflict, reason}
		}
		if n := takenBy(sites, site.names(), func(s Site) bool { return old != "" && s.Domain == old }); n != "" {
			return "", nil, httpError{http.StatusConflict, n + " is already in use"}
		}
		if err := m.checkCertificate(site); err != nil {
			return "", nil, err
		}
		if site.Kind == siteService && !current.Primary {
			s, ok, err := m.get(site.ServiceID)
			if err != nil {
				return "", nil, err
			}
			if !ok {
				return "", nil, httpError{http.StatusBadRequest, "service not found"}
			}
			if s.Spec.Domain == "" || s.Spec.HostPort == 0 {
				return "", nil, httpError{http.StatusConflict, "set the domain of the service and deploy it first"}
			}
		}
		remove := ""
		if old != site.Domain {
			remove = old
		}
		return remove, &site, nil
	})
	if err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (m *Manager) serveDeleteDomain(w http.ResponseWriter, r *http.Request) {
	domain := r.PathValue("domain")
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Minute)
	defer cancel()
	err := m.changeDomains(ctx, func(_ string, sites []Site) (string, *Site, error) {
		i := slices.IndexFunc(sites, func(s Site) bool { return s.Domain == domain })
		if i < 0 {
			return "", nil, httpError{http.StatusNotFound, "domain not found"}
		}
		if sites[i].Primary {
			return "", nil, httpError{http.StatusConflict, "this is the domain of a service: change it in the service"}
		}
		return domain, nil, nil
	})
	if err != nil {
		writeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// candidate are the sites as they would be with a service saved as given.
func (m *Manager) candidate(s service, old string) ([]Site, error) {
	services, err := m.list()
	if err != nil {
		return nil, err
	}
	rows, err := m.domainRows()
	if err != nil {
		return nil, err
	}
	if i := slices.IndexFunc(services, func(o service) bool { return o.ID == s.ID }); i >= 0 {
		services[i] = s
	} else {
		services = append(services, s)
	}
	covers, err := m.certificateCover()
	if err != nil {
		return nil, err
	}
	return siteList(services, renamePrimary(rows, s.ID, old, s.Spec.Domain, covers)), nil
}

// checkService asks the web server whether it accepts the domain a service is about to
// have, before it is saved: a rejected one would block every later change. A domain in
// use is left to the caller, which answers it apart. The caller doesn't hold m.mu.
func (m *Manager) checkService(ctx context.Context, spec serviceSpec, id string) error {
	if spec.Domain == "" {
		return nil
	}
	s, _, err := m.get(id)
	if err != nil || s.Spec.Domain == spec.Domain {
		return err
	}
	// only new domains: a saved one must not make its service impossible to edit
	if _, ok := cleanDomain(spec.Domain); !ok {
		return httpError{http.StatusBadRequest, "invalid domain"}
	}
	old := s.Spec.Domain
	m.mu.Lock()
	taken, err := m.domainOwner(id, old, spec.Domain)
	m.mu.Unlock()
	proxy := m.engine.Proxy(ctx)
	if err != nil || taken != "" || proxy == "" {
		return err
	}
	if spec.HostPort = s.Spec.HostPort; spec.HostPort == 0 {
		spec.HostPort = firstPort // assigned at the deploy
	}
	m.proxyMu.Lock()
	defer m.proxyMu.Unlock()
	sites, err := m.candidate(service{ID: id, Spec: spec}, old)
	if err != nil {
		return err
	}
	var out logTail
	if err := m.checkRoutes(ctx, &out, proxy, sites); err != nil {
		return httpError{http.StatusBadRequest, strings.TrimSpace(err.Error() + "\n" + string(out))}
	}
	return nil
}

// domainOwner returns the name, among those a service would take with this domain, that
// something else has; empty if free. The caller holds m.mu.
func (m *Manager) domainOwner(id, old, domain string) (string, error) {
	if domain == "" {
		return "", nil
	}
	rows, err := m.domainRows()
	if err != nil {
		return "", err
	}
	// the sites leave out a row that repeats the domain of a service
	if slices.ContainsFunc(rows, func(r Site) bool { return r.ServiceID != id && r.Domain == domain }) {
		return domain, nil
	}
	sites, err := m.candidate(service{ID: id, Spec: serviceSpec{Domain: domain}}, old)
	if err != nil {
		return "", err
	}
	own := func(s Site) bool { return s.Primary && s.ServiceID == id }
	i := slices.IndexFunc(sites, own)
	if i < 0 {
		return "", nil
	}
	return takenBy(sites, sites[i].names(), own), nil
}
