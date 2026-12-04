// Package services runs the services as Compose projects, routed by Caddy.
package services

import (
	"bytes"
	"context"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"roost-desk/internal/engine"
	"roost-desk/internal/httpx"
)

const jobTimeout = 30 * time.Minute

// service is a stored service: one Compose project named rd-<id>.
type service struct {
	ID      string
	Spec    serviceSpec
	Secrets map[string]string
	Failed  string // error of the last operation
	// project of the service; its name replaces the one stored in Spec
	ProjectID int64
	Main      string // container chosen by the user as the main one
}

type serviceView struct {
	ID        string `json:"id"`
	ProjectID int64  `json:"projectId"` // 0: ungrouped
	Pinned    int64  `json:"pinned"`    // order of the pin of the current user; 0: not pinned
	serviceSpec
	Status string `json:"status"` // running, building, stopped, failed
	Error  string `json:"error"`

	Containers []container `json:"containers,omitempty"` // besides the main one
	Main       string      `json:"main"`                 // main container; empty: none recognised
	MainChosen string      `json:"mainChosen,omitempty"` // the choice of the user
	CanChoose  bool        `json:"canChooseMain,omitempty"`
	Databases  []container `json:"databases,omitempty"` // database servers inside the service
}

type Manager struct {
	db     *sql.DB
	dir    string // one folder per service, plus the proxy
	engine *engine.Engine

	caddyDir string // configuration folder of the Caddy installed on the server
	etcDir   string // of the configurations of nginx and Apache
	certDir  string // certificates of certbot
	acmeDir  string // answers to the certificate challenges

	user func(*http.Request) string // who is asking, for the personal pins
	// AllowNetworks lets the networks of the containers through the firewall; may be nil
	AllowNetworks func(context.Context) error
	// FirewallWarning says why the firewall would block the domains; may be nil
	FirewallWarning func(context.Context) string

	panelCertDir string // certificates uploaded to or issued by the panel
	caddyData    string // certificates and ACME account of Caddy
	// certFiles returns the files of a certificate of the panel
	certFiles func(id int64) (cert, key string, ok bool)
	// asks the authority for a certificate validated through the DNS; tests replace it
	obtain func(ctx context.Context, settings certificateSettings, token string, names []string) (chain, key []byte, err error)
	acmeMu sync.Mutex // one request to the authority at a time

	certMu     sync.Mutex
	certErrors map[string]string    // by name: why certbot obtained no certificate
	retried    map[string]time.Time // by name: older errors of the logs are forgotten

	// what the state of a domain is read from; tests replace them
	lookup    func(ctx context.Context, host string) ([]netip.Addr, error)
	probe     func(ctx context.Context, host string) (*x509.Certificate, error)
	serverIPs func() []netip.Addr

	mu   sync.Mutex      // guards busy and the checks made before inserting
	busy map[string]bool // services with a running operation
	job  job             // backup operation, guarded by mu

	cronRunning map[int64]bool // cron jobs being executed, guarded by mu
	proxyMu     sync.Mutex     // one proxy update at a time

	// held by a restore while it replaces data, and shared by the changes of domains and
	// certificates; taken before certbotMu, proxyMu and mu
	restoreMu sync.RWMutex
	certbotMu sync.Mutex // one run of certbot at a time; taken before proxyMu

	mailMu sync.Mutex // one change of the mail configuration at a time
	// sends a message through the mail server; tests replace it
	sendMail  func(ctx context.Context, from, to string, message []byte) error
	resendURL string
	jobs      sync.WaitGroup
}

func NewManager(db *sql.DB, dir string, e *engine.Engine) (*Manager, error) {
	// Compose resolves relative paths from the file: keep them absolute
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS services (
		id      TEXT PRIMARY KEY,
		spec    TEXT NOT NULL,
		secrets TEXT NOT NULL,
		failed  TEXT NOT NULL DEFAULT ''
	)`)
	if err == nil {
		err = migrateProjects(db)
	}
	if err == nil {
		err = migrateMain(db)
	}
	if err == nil {
		err = migratePins(db)
	}
	if err == nil {
		err = migrateSettings(db)
	}
	if err == nil {
		err = migrateSchedules(db)
	}
	if err == nil {
		err = migrateCronJobs(db)
	}
	if err == nil {
		err = migrateNotifications(db)
	}
	if err == nil {
		err = migrateDomains(db)
	}
	if err == nil {
		err = migratePanelCertificates(db)
	}
	m := &Manager{db: db, dir: dir, engine: e,
		// beside the data folder, which only root can enter: Caddy reads keys here
		panelCertDir: filepath.Dir(dir) + "-certificates", caddyData: "/var/lib/caddy/.local/share/caddy",
		certErrors: map[string]string{}, retried: map[string]time.Time{}, lookup: lookupPublic, probe: servedCertificate, serverIPs: interfaceIPs, caddyDir: "/etc/caddy", etcDir: "/etc", certDir: "/etc/letsencrypt/live", acmeDir: "/var/www/roost-desk-acme", sendMail: sendLocal, resendURL: "https://api.resend.com/emails", busy: map[string]bool{}, cronRunning: map[int64]bool{}}
	m.certFiles, m.obtain = m.panelCertFiles, m.obtainDNS
	return m, err
}

func (m *Manager) Routes(mux *http.ServeMux, a httpx.Guard) {
	m.user = a.User
	// pins are personal: every user manages their own
	mux.HandleFunc("PUT /api/services/{id}/pin", a.Require(m.servePin(servicePins)))
	mux.HandleFunc("DELETE /api/services/{id}/pin", a.Require(m.serveUnpin(servicePins)))
	mux.HandleFunc("PUT /api/projects/{id}/pin", a.Require(m.servePin(projectPins)))
	mux.HandleFunc("DELETE /api/projects/{id}/pin", a.Require(m.serveUnpin(projectPins)))
	m.backupRoutes(mux, a)
	m.domainRoutes(mux, a)
	m.certificateRoutes(mux, a)
	m.scheduleRoutes(mux, a)
	m.cronRoutes(mux, a)
	m.notificationRoutes(mux, a)
	m.mailRoutes(mux, a)
	mux.HandleFunc("GET /api/settings/timezone", a.RequireAdmin(m.serveTimezone))
	mux.HandleFunc("PUT /api/settings/timezone", a.RequireAdmin(m.serveSetTimezone))
	mux.HandleFunc("GET /api/settings/build-dns", a.RequireAdmin(m.serveBuildDNS))
	mux.HandleFunc("PUT /api/settings/build-dns", a.RequireAdmin(m.serveSetBuildDNS))
	mux.HandleFunc("POST /api/webserver", a.RequireAdmin(m.serveSwitch))
	mux.HandleFunc("POST /api/services/inspect", a.RequireAdmin(m.serveInspect))
	mux.HandleFunc("GET /api/settings/certificates", a.RequireAdmin(m.serveCertificates))
	mux.HandleFunc("PUT /api/settings/certificates", a.RequireAdmin(m.serveSetCertificates))
	mux.HandleFunc("GET /api/settings/upload", a.RequireAdmin(m.serveUploadLimit))
	mux.HandleFunc("PUT /api/settings/upload", a.RequireAdmin(m.serveSetUploadLimit))
	mux.HandleFunc("GET /api/services", a.Require(m.serveList))
	mux.HandleFunc("POST /api/services", a.RequireAdmin(m.serveCreate))
	mux.HandleFunc("GET /api/services/{id}", a.RequireAdmin(m.serveDetail))
	mux.HandleFunc("PUT /api/services/{id}", a.RequireAdmin(m.serveUpdate))
	mux.HandleFunc("GET /api/services/{id}/file", a.RequireAdmin(m.serveFile))
	mux.HandleFunc("GET /api/services/{id}/uploads", a.RequireAdmin(m.serveUploads))
	mux.HandleFunc("PUT /api/services/{id}/uploads", a.RequireAdmin(m.serveUpload))
	mux.HandleFunc("DELETE /api/services/{id}/uploads", a.RequireAdmin(m.serveUpload))
	mux.HandleFunc("POST /api/services/{id}/{action}", a.RequireAdmin(m.serveAction))
	mux.HandleFunc("PUT /api/services/{id}/project", a.RequireAdmin(m.serveMove))
	mux.HandleFunc("PUT /api/services/{id}/main", a.RequireAdmin(m.serveMain))
	mux.HandleFunc("GET /api/projects", a.Require(m.serveProjects))
	mux.HandleFunc("POST /api/projects", a.RequireAdmin(m.serveCreateProject))
	mux.HandleFunc("PUT /api/projects/{id}", a.RequireAdmin(m.serveRenameProject))
	mux.HandleFunc("DELETE /api/projects/{id}", a.RequireAdmin(m.serveDeleteProject))
}

func (m *Manager) list() ([]service, error) {
	rows, err := m.db.Query(`SELECT s.id, s.spec, s.secrets, s.failed, COALESCE(p.id, 0), COALESCE(p.name, ''), s.main
		FROM services s LEFT JOIN projects p ON p.id = s.project_id ORDER BY s.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []service{}
	for rows.Next() {
		var s service
		var spec, secrets, projectName string
		if err := rows.Scan(&s.ID, &spec, &secrets, &s.Failed, &s.ProjectID, &projectName, &s.Main); err != nil {
			return nil, err
		}
		if err := errors.Join(json.Unmarshal([]byte(spec), &s.Spec), json.Unmarshal([]byte(secrets), &s.Secrets)); err != nil {
			return nil, err
		}
		s.Spec.Project = projectName
		out = append(out, s)
	}
	return out, rows.Err()
}

func (m *Manager) get(id string) (service, bool, error) {
	all, err := m.list()
	for _, s := range all {
		if s.ID == id {
			return s, true, err
		}
	}
	return service{}, false, err
}

func internalError(w http.ResponseWriter, err error) {
	log.Println("services:", err)
	http.Error(w, "internal error", http.StatusInternalServerError)
}

// container is one part of a service, as named in its Compose file.
type container struct {
	Name  string `json:"name"`
	State string `json:"state"` // of the engine: running, exited, restarting, ...
	Image string `json:"image"`
}

// containers asks the engine once for the containers of every service, by service id.
// Without an answer the services are shown as stopped.
func (m *Manager) containers(ctx context.Context, bin string) map[string][]container {
	out := map[string][]container{}
	if bin == "" {
		return out
	}
	var buf bytes.Buffer
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	// .Label is understood by both Docker and Podman
	err := m.engine.Run(ctx, &buf, bin, "ps", "-a", "--filter", "label=com.docker.compose.project",
		"--format", `{{.Label "com.docker.compose.project"}}|{{.Label "com.docker.compose.service"}}|{{.State}}|{{.Image}}`)
	if err != nil {
		log.Println("services: list containers:", err)
		return out
	}
	for line := range strings.Lines(buf.String()) {
		f := strings.Split(strings.TrimSpace(line), "|")
		// other lines are warnings; other projects are not of the panel
		if len(f) != 4 {
			continue
		}
		if id, ours := strings.CutPrefix(f[0], "rd-"); ours {
			out[id] = append(out[id], container{f[1], f[2], f[3]})
		}
	}
	for _, list := range out {
		slices.SortFunc(list, func(a, b container) int { return strings.Compare(a.Name, b.Name) })
	}
	return out
}

// status follows the main container; without one, any running container is enough.
func (m *Manager) status(s service, containers []container) string {
	m.mu.Lock()
	busy := m.busy[s.ID]
	m.mu.Unlock()
	if busy {
		return "building"
	}
	if s.Failed != "" {
		return "failed"
	}
	main := mainContainer(s, containers)
	hasMain := slices.ContainsFunc(containers, func(c container) bool { return c.Name == main })
	if slices.ContainsFunc(containers, func(c container) bool { return c.State == "running" && (!hasMain || c.Name == main) }) {
		return "running"
	}
	return "stopped"
}

func (m *Manager) view(s service, containers []container) serviceView {
	var others []container
	main := mainContainer(s, containers)
	for _, c := range containers {
		if c.Name != main {
			others = append(others, c)
		}
	}
	v := serviceView{ID: s.ID, ProjectID: s.ProjectID, serviceSpec: s.Spec, Status: m.status(s, containers), Error: s.Failed,
		Containers: others, Main: main, MainChosen: s.Main, CanChoose: ownCompose(s.Spec),
		Databases: databasesIn(s, containers)}
	// without a domain the port of a Compose file is only a default of the form
	if v.CanChoose && s.Spec.Domain == "" {
		v.Port = 0
	}
	return v
}

func (m *Manager) serveList(w http.ResponseWriter, r *http.Request) {
	all, err := m.list()
	if err != nil {
		internalError(w, err)
		return
	}
	name := ""
	if len(all) > 0 {
		name = m.engine.Detect(r.Context())
	}
	pins, err := m.pins(servicePins, m.user(r))
	if err != nil {
		internalError(w, err)
		return
	}
	containers := m.containers(r.Context(), name)
	out := []serviceView{}
	for _, s := range all {
		v := m.view(s, containers[s.ID])
		v.Pinned = pins[s.ID]
		v.Compose, v.Env, v.Content = "", "", "" // only in the details
		out = append(out, v)
	}
	httpx.WriteJSON(w, out)
}

func (m *Manager) serveDetail(w http.ResponseWriter, r *http.Request) {
	s, ok, err := m.get(r.PathValue("id"))
	if err != nil {
		internalError(w, err)
		return
	}
	if !ok {
		http.Error(w, "service not found", http.StatusNotFound)
		return
	}
	name := m.engine.Detect(r.Context())
	out := struct {
		serviceView
		Secrets   map[string]string `json:"secrets"`
		Host      string            `json:"host"` // name for the other containers
		DeployLog string            `json:"deployLog"`
		Logs      string            `json:"logs"`
	}{serviceView: m.view(s, m.containers(r.Context(), name)[s.ID]), Secrets: s.Secrets, Host: "rd-" + s.ID}
	if b, err := os.ReadFile(filepath.Join(m.dir, s.ID, "deploy.log")); err == nil {
		if len(b) > engine.LogLimit {
			b = b[len(b)-engine.LogLimit:]
		}
		out.DeployLog = string(bytes.ToValidUTF8(b, nil))
	}
	// also when only the main container stopped: the logs say why
	if name != "" && (out.Status == "running" || slices.ContainsFunc(out.Containers, func(c container) bool { return c.State == "running" })) {
		var logs engine.LogBuffer
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		m.compose(ctx, &logs, name, s.ID, "logs", "--tail=100")
		out.Logs = logs.String()
	}
	httpx.WriteJSON(w, out)
}

// repoComposeMark names the file with the path of the deployed Compose file of a repository.
const repoComposeMark = "repo-compose"

// clone replaces the source of a Git service, only if the new one has the file to build.
func (m *Manager) clone(ctx context.Context, out io.Writer, dir string, spec serviceSpec) error {
	source, next := filepath.Join(dir, "source"), filepath.Join(dir, "source.next")
	if err := os.RemoveAll(next); err != nil {
		return err
	}
	defer os.RemoveAll(next)
	if err := m.engine.Run(ctx, out, "git", "clone", "--depth", "1", "--branch", spec.Branch, "--", spec.Repo, next); err != nil {
		return fmt.Errorf("git clone: %w", err)
	}
	// the file to check: the one chosen, or the Dockerfile of a build chosen before. A build
	// detected from the repository is checked after the clone, see detect.go
	file := spec.File
	if file == "" && spec.Build != "" {
		file = "Dockerfile" // stored by an earlier version
	}
	// os.Root refuses symlinks that lead outside the repository
	root, err := os.OpenRoot(next)
	if err != nil {
		return err
	}
	if file != "" {
		info, statErr := root.Stat(file)
		if statErr != nil || !info.Mode().IsRegular() {
			root.Close()
			return fmt.Errorf("the repository has no file %q", file)
		}
		if spec.Content != "" {
			fmt.Fprintf(out, "using the version of %s edited in the panel\n", file)
			// removed first: a symlink is replaced, not followed
			if err := errors.Join(root.Remove(file), root.WriteFile(file, []byte(spec.Content), 0o600)); err != nil {
				root.Close()
				return fmt.Errorf("write %q: %w", file, err)
			}
		}
	}
	root.Close() // before the rename: Windows can't move an open folder
	if err := os.RemoveAll(source); err != nil {
		return err
	}
	return os.Rename(next, source)
}

// writeRepoEnv puts the variables in the .env next to the Compose file of a
// repository, replacing the one of the repository. Without variables that one stays.
func writeRepoEnv(source string, spec serviceSpec) error {
	if spec.Env == "" {
		return nil
	}
	// os.Root: a symlink of the repository must not lead the write outside of it
	root, err := os.OpenRoot(source)
	if err != nil {
		return err
	}
	defer root.Close()
	name := filepath.Join(filepath.Dir(spec.File), ".env")
	if err := root.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return root.WriteFile(name, []byte(spec.Env), 0o600)
}

// serveFile returns the file a Git service is built from, as deployed.
func (m *Manager) serveFile(w http.ResponseWriter, r *http.Request) {
	s, ok, err := m.get(r.PathValue("id"))
	if err != nil {
		internalError(w, err)
		return
	}
	if !ok || s.Spec.Type != "git" {
		http.Error(w, "service not found", http.StatusNotFound)
		return
	}
	file := s.Spec.File
	if file == "" {
		file = "Dockerfile" // stored by an earlier version
	}
	content, err := readRepoFile(filepath.Join(m.dir, s.ID, "source"), file)
	if err != nil {
		http.Error(w, "the file is not available: deploy the service first", http.StatusNotFound)
		return
	}
	httpx.WriteJSON(w, map[string]string{"path": file, "content": content})
}

// readRepoFile reads a text file of a repository, without leaving its folder.
func readRepoFile(source, name string) (string, error) {
	root, err := os.OpenRoot(source)
	if err != nil {
		return "", err
	}
	defer root.Close()
	// checked before opening: a named pipe would block
	info, err := root.Stat(name)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() > maxFile {
		return "", errors.New("not a file of at most 64 KB")
	}
	b, err := root.ReadFile(name)
	if err == nil && !utf8.Valid(b) {
		err = errors.New("not a text file")
	}
	return string(b), err
}

// compose runs a Compose command on the files of a service.
func (m *Manager) compose(ctx context.Context, out io.Writer, bin, id string, args ...string) error {
	return m.engine.Run(ctx, out, bin, m.composeArgs(id, args...)...)
}

// composeArgs are the arguments of the engine for a Compose command on a service.
func (m *Manager) composeArgs(id string, args ...string) []string {
	dir := filepath.Join(m.dir, id)
	file := filepath.Join(dir, "compose.yaml")
	// the Compose file of a repository stays there: its relative paths start from its folder
	if b, err := os.ReadFile(filepath.Join(dir, repoComposeMark)); err == nil {
		file = filepath.Join(dir, "source", string(b))
	}
	base := []string{"compose", "-p", "rd-" + id, "-f", file}
	if override := filepath.Join(dir, "compose.override.yaml"); fileExists(override) {
		base = append(base, "-f", override)
	}
	return append(base, args...)
}

// ShellCommand is the command of an interactive shell inside a running container of a
// service: the main one if no name is given.
func (m *Manager) ShellCommand(ctx context.Context, id, name string) (string, []string, error) {
	s, ok, err := m.get(id)
	if err != nil {
		return "", nil, err
	}
	if !ok {
		return "", nil, errors.New("service not found")
	}
	bin := m.engine.Detect(ctx)
	if bin == "" {
		return "", nil, errors.New("no container engine available")
	}
	if name == "" {
		name = m.target(ctx, bin, s)
	}
	if !composeName.MatchString(name) {
		return "", nil, errors.New("choose the sub-service to connect to")
	}
	if !slices.ContainsFunc(m.containers(ctx, bin)[id], func(c container) bool { return c.Name == name && c.State == "running" }) {
		return "", nil, fmt.Errorf("%s is not running", name)
	}
	return bin, m.composeArgs(id, "exec", name, "sh", "-c", "command -v bash >/dev/null && exec bash || exec sh"), nil
}

func removeIfExists(p string) error {
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// ensureNetwork creates the network shared with the proxy.
func (m *Manager) ensureNetwork(ctx context.Context, out io.Writer, bin string) error {
	if m.engine.Run(ctx, io.Discard, bin, "network", "inspect", network) == nil {
		return nil
	}
	return m.engine.Run(ctx, out, bin, "network", "create", network)
}

// assignPort gives a service with a domain its loopback port, kept for its whole life.
func (m *Manager) assignPort(s *service) error {
	if s.Spec.Domain == "" || s.Spec.HostPort != 0 {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	all, err := m.list()
	if err != nil {
		return err
	}
	if s.Spec.HostPort, err = freePort(all); err != nil {
		return err
	}
	spec, err := json.Marshal(s.Spec)
	if err != nil {
		return err
	}
	_, err = m.db.Exec(`UPDATE services SET spec = ? WHERE id = ?`, string(spec), s.ID)
	return err
}

// deploy writes the files of a service and starts it.
func (m *Manager) deploy(ctx context.Context, out io.Writer, bin string, s service) error {
	dir := filepath.Join(m.dir, s.ID)
	if m.engine.Proxy(ctx) == "" {
		return errors.New("a web server is required: install Caddy, nginx, Apache or Traefik from Server Settings")
	}
	// before the build, which needs the network
	m.allowNetworks(ctx, out)
	if err := m.assignPort(&s); err != nil {
		return err
	}
	// a repository is cloned first: what to build is read from it
	spec := s.Spec
	if spec.Type == "git" {
		if err := m.clone(ctx, out, dir, spec); err != nil {
			return err
		}
		source := filepath.Join(dir, "source")
		resolved, err := detectBuild(source, spec)
		if err != nil {
			return err
		}
		spec = resolved
		// a Compose file of the repository runs with the host's rights: check it first
		if spec.Build == "compose" {
			// written before the check: the file may need them, and they change what it resolves to
			if err := errors.Join(m.copyUploads(s), writeRepoEnv(source, spec)); err != nil {
				return err
			}
			if err := m.checkRepoCompose(ctx, bin, source, spec.File); err != nil {
				return err
			}
		}
	}
	files, err := composeFiles(s.ID, spec, bin, s.Secrets)
	if err != nil {
		return err
	}
	secrets, err := json.Marshal(s.Secrets)
	if err != nil {
		return err
	}
	// saved before starting: a database keeps the password of its first start
	if _, err := m.db.Exec(`UPDATE services SET secrets = ? WHERE id = ?`, string(secrets), s.ID); err != nil {
		return err
	}
	// an edit may no longer need the override or the variables
	if err := errors.Join(removeIfExists(filepath.Join(dir, "compose.override.yaml")), removeIfExists(filepath.Join(dir, ".env"))); err != nil {
		return err
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o600); err != nil {
			return err
		}
	}
	if spec.Type == "git" || spec.Type == "node" {
		mark := filepath.Join(dir, repoComposeMark)
		if ownCompose(spec) {
			// a file generated by an earlier Dockerfile build is no longer used
			if err := errors.Join(os.WriteFile(mark, []byte(spec.File), 0o600), removeIfExists(filepath.Join(dir, "compose.yaml"))); err != nil {
				return err
			}
		} else if err := removeIfExists(mark); err != nil {
			return err
		}
	}
	if err := m.ensureNetwork(ctx, out, bin); err != nil {
		return err
	}
	args := []string{"up", "-d", "--remove-orphans"}
	if spec.Type == "git" || spec.Type == "node" {
		args = append(args, "--build")
		// DNS chosen in Server Settings: before the subcommand, as a global option
		servers, err := m.savedBuildDNS()
		if err != nil {
			return err
		}
		args = append(podmanBuildDNS(bin, servers), args...)
	}
	err = m.compose(ctx, out, bin, s.ID, args...)
	// Compose may have created a network, also when it then failed
	m.allowNetworks(ctx, out)
	if err != nil {
		return fmt.Errorf("start: %w", err)
	}
	if s.Spec.Domain != "" {
		return m.updateProxy(ctx, out, bin)
	}
	return nil
}

// allowNetworks only warns: without the rules the containers fail with their own message.
func (m *Manager) allowNetworks(ctx context.Context, out io.Writer) {
	if m.AllowNetworks == nil {
		return
	}
	if err := m.AllowNetworks(ctx); err != nil {
		fmt.Fprintln(out, "warning: firewall rules for the containers:", err)
	}
}

// start runs an operation in the background, one at a time per service.
// The caller holds m.mu and has checked that the service is not busy.
func (m *Manager) start(id, action string, op func(ctx context.Context, out io.Writer) error) {
	m.busy[id] = true
	m.jobs.Add(1)
	go func() {
		defer m.jobs.Done()
		ctx, cancel := context.WithTimeout(context.Background(), jobTimeout)
		defer cancel()
		var out io.Writer = io.Discard
		if f, err := os.OpenFile(filepath.Join(m.dir, id, "deploy.log"), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600); err == nil {
			defer f.Close()
			out = f
		}
		failed, link := "", "/services/"+id
		err := op(ctx, out)
		if err != nil {
			failed = err.Error()
			fmt.Fprintln(out, "error:", err)
		} else if action == "delete" {
			link = "/services"
		}
		m.notify(strings.ToUpper(action[:1])+action[1:]+" of "+id, link, err)
		// no-op if the operation deleted the service
		if _, err := m.db.Exec(`UPDATE services SET failed = ? WHERE id = ?`, failed, id); err != nil {
			log.Println("services:", err)
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		delete(m.busy, id)
	}()
}

func (m *Manager) serveCreate(w http.ResponseWriter, r *http.Request) {
	var body serviceSpec
	if !httpx.ReadJSONLimit(w, r, &body, 256*1024) {
		return
	}
	spec, err := body.normalize()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if spec.Type == "static" {
		if info, err := os.Stat(spec.Folder); err != nil || !info.IsDir() {
			http.Error(w, "this folder doesn't exist on the server", http.StatusBadRequest)
			return
		}
	}
	name := m.engine.Detect(r.Context())
	if name == "" {
		http.Error(w, "no container engine: install Docker or Podman first", http.StatusServiceUnavailable)
		return
	}

	if m.engine.Proxy(r.Context()) == "" {
		http.Error(w, "a web server is required: install Caddy, nginx, Apache or Traefik from Server Settings", http.StatusServiceUnavailable)
		return
	}

	if !m.holdRestore(w) {
		return
	}
	defer m.restoreMu.RUnlock()
	// before taking m.mu: it waits for the web server
	if err := m.checkService(r.Context(), spec, spec.Name); err != nil {
		writeError(w, err)
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	all, err := m.list()
	if err != nil {
		internalError(w, err)
		return
	}
	// a restore may be bringing back a service with this name
	if m.busy[spec.Name] {
		http.Error(w, "another operation is running on this service", http.StatusConflict)
		return
	}
	s := service{ID: spec.Name, Spec: spec, Secrets: map[string]string{}}
	for _, other := range all {
		// names too: services of earlier versions have a suffix in their id
		if other.ID == s.ID || other.Spec.Name == spec.Name {
			http.Error(w, "a service with this name already exists", http.StatusConflict)
			return
		}
	}
	if taken, err := m.domainOwner(s.ID, "", spec.Domain); err != nil {
		internalError(w, err)
		return
	} else if taken != "" {
		http.Error(w, "this domain is already in use", http.StatusConflict)
		return
	}
	encoded, err := json.Marshal(spec)
	if err != nil {
		internalError(w, err)
		return
	}
	// leftovers of an earlier service with the same id must not be reused
	dir := filepath.Join(m.dir, s.ID)
	if err := errors.Join(os.RemoveAll(dir), os.MkdirAll(dir, 0o700)); err != nil {
		internalError(w, err)
		return
	}
	projectID, err := ensureProject(m.db, spec.Project)
	if err != nil {
		internalError(w, err)
		return
	}
	if _, err := m.db.Exec(`INSERT INTO services (id, spec, secrets, project_id) VALUES (?, ?, '{}', ?)`, s.ID, string(encoded), projectID); err != nil {
		internalError(w, err)
		return
	}
	m.start(s.ID, "deploy", func(ctx context.Context, out io.Writer) error { return m.deploy(ctx, out, name, s) })

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]string{"id": s.ID})
}

// serveUpdate changes the configuration of a service and deploys it again.
// Name, type and template identify the service and its data: they stay. The project
// is ignored: it changes without deploying (serveMove).
func (m *Manager) serveUpdate(w http.ResponseWriter, r *http.Request) {
	var body serviceSpec
	if !httpx.ReadJSONLimit(w, r, &body, 256*1024) {
		return
	}
	id := r.PathValue("id")
	// a removed main domain is replaced by another of the service: they would lose their route
	if strings.TrimSpace(body.Domain) == "" {
		// a service that doesn't exist is answered below
		if current, _, err := m.get(id); err == nil && current.Spec.Domain != "" {
			if body.Domain, err = m.nextDomain(id, current.Spec.Domain); err != nil {
				internalError(w, err)
				return
			}
			if body.Domain != "" && body.Expose == "" {
				body.Expose = current.Spec.Expose
			}
		}
	}
	spec, err := body.normalize()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if spec.Type == "static" {
		if info, err := os.Stat(spec.Folder); err != nil || !info.IsDir() {
			http.Error(w, "this folder doesn't exist on the server", http.StatusBadRequest)
			return
		}
	}
	name := m.engine.Detect(r.Context())
	if name == "" || m.engine.Proxy(r.Context()) == "" {
		http.Error(w, "a container engine and a web server are required", http.StatusServiceUnavailable)
		return
	}

	if !m.holdRestore(w) {
		return
	}
	defer m.restoreMu.RUnlock()
	// before taking m.mu: it waits for the web server
	if err := m.checkService(r.Context(), spec, id); err != nil {
		writeError(w, err)
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	s, exists, err := m.get(id)
	if err != nil {
		internalError(w, err)
		return
	}
	if !exists {
		http.Error(w, "service not found", http.StatusNotFound)
		return
	}
	if m.busy[id] {
		http.Error(w, "another operation is running on this service", http.StatusConflict)
		return
	}
	old := s.Spec
	if spec.Name != old.Name || spec.Type != old.Type || spec.Template != old.Template {
		http.Error(w, "name, type and template can't be changed", http.StatusBadRequest)
		return
	}
	if taken, err := m.domainOwner(id, old.Domain, spec.Domain); err != nil {
		internalError(w, err)
		return
	} else if taken != "" {
		http.Error(w, "this domain is already in use", http.StatusConflict)
		return
	}
	spec.HostPort = old.HostPort
	if err := m.saveSpec(id, old.Domain, spec); err != nil {
		internalError(w, err)
		return
	}
	s.Spec = spec
	m.start(id, "deploy", func(ctx context.Context, out io.Writer) error {
		err := m.deploy(ctx, out, name, s)
		// a removed domain must lose its route even if the deploy failed
		if old.Domain != "" && spec.Domain == "" {
			err = errors.Join(err, m.updateProxy(ctx, out, name))
		}
		return err
	})
	w.WriteHeader(http.StatusAccepted)
}

// saveSpec stores the new configuration of a service, with the options of its domain.
func (m *Manager) saveSpec(id, oldDomain string, spec serviceSpec) error {
	encoded, err := json.Marshal(spec)
	if err != nil {
		return err
	}
	rows, err := m.domainRows()
	if err != nil {
		return err
	}
	covers, err := m.certificateCover()
	if err != nil {
		return err
	}
	tx, err := m.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE services SET spec = ? WHERE id = ?`, string(encoded), id); err != nil {
		return err
	}
	if err := moveRow(tx, rows, id, oldDomain, spec.Domain, covers); err != nil {
		return err
	}
	return tx.Commit()
}

// serveAction handles deploy, start, stop, restart and delete.
func (m *Manager) serveAction(w http.ResponseWriter, r *http.Request) {
	// the empty JSON body blocks requests forged by other pages, including deployed apps
	var body struct{}
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	action := r.PathValue("action")
	switch action {
	case "deploy", "start", "stop", "restart", "delete":
	default:
		http.NotFound(w, r)
		return
	}
	name := m.engine.Detect(r.Context())
	if name == "" {
		http.Error(w, "no container engine available", http.StatusServiceUnavailable)
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok, err := m.get(r.PathValue("id"))
	if err != nil {
		internalError(w, err)
		return
	}
	if !ok {
		http.Error(w, "service not found", http.StatusNotFound)
		return
	}
	if m.busy[s.ID] {
		http.Error(w, "another operation is running on this service", http.StatusConflict)
		return
	}
	m.start(s.ID, action, func(ctx context.Context, out io.Writer) error {
		switch action {
		case "deploy":
			return m.deploy(ctx, out, name, s)
		case "delete":
			return m.remove(ctx, out, name, s)
		}
		return m.compose(ctx, out, name, s.ID, action)
	})
	w.WriteHeader(http.StatusAccepted)
}

// remove deletes the containers, their volumes (the data) and the route.
func (m *Manager) remove(ctx context.Context, out io.Writer, bin string, s service) error {
	dir := filepath.Join(m.dir, s.ID)
	// without a Compose file nothing was ever started
	if fileExists(filepath.Join(dir, "compose.yaml")) || fileExists(filepath.Join(dir, repoComposeMark)) {
		if err := m.compose(ctx, out, bin, s.ID, "down", "--volumes"); err != nil {
			// an unusable Compose file must not make the service impossible to delete
			var left bytes.Buffer
			check := m.engine.Run(ctx, &left, bin, "ps", "-a", "-q", "--filter", "label=com.docker.compose.project=rd-"+s.ID)
			if check != nil || strings.TrimSpace(left.String()) != "" {
				return fmt.Errorf("delete: %w", err)
			}
		}
	}
	before, err := m.sites()
	if err != nil {
		return err
	}
	// its domains go with it
	if _, err := m.db.Exec(`DELETE FROM services WHERE id = ?`, s.ID); err != nil {
		return err
	}
	after, err := m.sites()
	if err != nil {
		return err
	}
	if len(after) < len(before) {
		// a failure leaves its certificates for the next update that succeeds
		if err := m.updateProxy(ctx, out, bin); err != nil {
			log.Println("proxy after deleting", s.ID+":", err)
		}
	}
	return os.RemoveAll(dir)
}
