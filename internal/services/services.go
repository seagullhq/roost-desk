// Package services runs the services as Compose projects, routed by Caddy.
package services

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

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
}

type serviceView struct {
	ID        string `json:"id"`
	ProjectID int64  `json:"projectId"` // 0: ungrouped
	Pinned    int64  `json:"pinned"`    // order of the pin of the current user; 0: not pinned
	serviceSpec
	Status string `json:"status"` // running, building, stopped, failed
	Error  string `json:"error"`

	Containers []container `json:"containers,omitempty"` // besides the main one
}

type Manager struct {
	db     *sql.DB
	dir    string // one folder per service, plus the proxy
	engine *engine.Engine

	caddyDir string // configuration folder of the Caddy installed on the server

	user func(*http.Request) string // who is asking, for the personal pins

	mu      sync.Mutex      // guards busy and the checks made before inserting
	busy    map[string]bool // services with a running operation
	proxyMu sync.Mutex      // one proxy update at a time
	jobs    sync.WaitGroup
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
		err = migratePins(db)
	}
	return &Manager{db: db, dir: dir, engine: e, caddyDir: "/etc/caddy", busy: map[string]bool{}}, err
}

func (m *Manager) Routes(mux *http.ServeMux, a httpx.Guard) {
	m.user = a.User
	// pins are personal: every user manages their own
	mux.HandleFunc("PUT /api/services/{id}/pin", a.Require(m.servePin(servicePins)))
	mux.HandleFunc("DELETE /api/services/{id}/pin", a.Require(m.serveUnpin(servicePins)))
	mux.HandleFunc("PUT /api/projects/{id}/pin", a.Require(m.servePin(projectPins)))
	mux.HandleFunc("DELETE /api/projects/{id}/pin", a.Require(m.serveUnpin(projectPins)))
	mux.HandleFunc("GET /api/services", a.Require(m.serveList))
	mux.HandleFunc("POST /api/services", a.RequireAdmin(m.serveCreate))
	mux.HandleFunc("GET /api/services/{id}", a.RequireAdmin(m.serveDetail))
	mux.HandleFunc("PUT /api/services/{id}", a.RequireAdmin(m.serveUpdate))
	mux.HandleFunc("POST /api/services/{id}/{action}", a.RequireAdmin(m.serveAction))
	mux.HandleFunc("PUT /api/services/{id}/project", a.RequireAdmin(m.serveMove))
	mux.HandleFunc("GET /api/projects", a.Require(m.serveProjects))
	mux.HandleFunc("POST /api/projects", a.RequireAdmin(m.serveCreateProject))
	mux.HandleFunc("PUT /api/projects/{id}", a.RequireAdmin(m.serveRenameProject))
	mux.HandleFunc("DELETE /api/projects/{id}", a.RequireAdmin(m.serveDeleteProject))
}

func (m *Manager) list() ([]service, error) {
	rows, err := m.db.Query(`SELECT s.id, s.spec, s.secrets, s.failed, COALESCE(p.id, 0), COALESCE(p.name, '')
		FROM services s LEFT JOIN projects p ON p.id = s.project_id ORDER BY s.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []service{}
	for rows.Next() {
		var s service
		var spec, secrets, projectName string
		if err := rows.Scan(&s.ID, &spec, &secrets, &s.Failed, &s.ProjectID, &projectName); err != nil {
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

// mainContainer is the Compose service the panel's service is named after: "app"
// in the generated files, the one receiving the domain in a user's file.
func mainContainer(spec serviceSpec) string {
	if spec.Type == "compose" {
		return spec.Expose // empty without a domain: none is the main one
	}
	return "app"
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
	main := mainContainer(s.Spec)
	hasMain := slices.ContainsFunc(containers, func(c container) bool { return c.Name == main })
	if slices.ContainsFunc(containers, func(c container) bool { return c.State == "running" && (!hasMain || c.Name == main) }) {
		return "running"
	}
	return "stopped"
}

func (m *Manager) view(s service, containers []container) serviceView {
	var others []container
	main := mainContainer(s.Spec)
	for _, c := range containers {
		// a single container is the service itself
		if c.Name != main && (main != "" || len(containers) > 1) {
			others = append(others, c)
		}
	}
	return serviceView{ID: s.ID, ProjectID: s.ProjectID, serviceSpec: s.Spec, Status: m.status(s, containers), Error: s.Failed, Containers: others}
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
		v.Compose = "" // only in the details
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
	if name != "" && out.Status == "running" {
		var logs engine.LogBuffer
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		m.compose(ctx, &logs, name, s.ID, "logs", "--tail=100")
		out.Logs = logs.String()
	}
	httpx.WriteJSON(w, out)
}

// compose runs a Compose command on the files of a service.
func (m *Manager) compose(ctx context.Context, out io.Writer, bin, id string, args ...string) error {
	dir := filepath.Join(m.dir, id)
	base := []string{"compose", "-p", "rd-" + id, "-f", filepath.Join(dir, "compose.yaml")}
	if override := filepath.Join(dir, "compose.override.yaml"); fileExists(override) {
		base = append(base, "-f", override)
	}
	return m.engine.Run(ctx, out, bin, append(base, args...)...)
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
	if !m.engine.HasCaddy(ctx) {
		return errors.New("Caddy is not installed: install it from Server Settings")
	}
	if err := m.assignPort(&s); err != nil {
		return err
	}
	files, err := composeFiles(s.ID, s.Spec, bin, s.Secrets)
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
	// an edit may no longer need the override
	if err := os.Remove(filepath.Join(dir, "compose.override.yaml")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o600); err != nil {
			return err
		}
	}
	if s.Spec.Type == "git" {
		source := filepath.Join(dir, "source")
		if err := os.RemoveAll(source); err != nil {
			return err
		}
		if err := m.engine.Run(ctx, out, "git", "clone", "--depth", "1", "--branch", s.Spec.Branch, "--", s.Spec.Repo, source); err != nil {
			return fmt.Errorf("git clone: %w", err)
		}
		if !fileExists(filepath.Join(source, "Dockerfile")) {
			return errors.New("the repository has no Dockerfile in its root")
		}
	}
	if err := m.ensureNetwork(ctx, out, bin); err != nil {
		return err
	}
	args := []string{"up", "-d", "--remove-orphans"}
	if s.Spec.Type == "git" {
		args = append(args, "--build")
	}
	if err := m.compose(ctx, out, bin, s.ID, args...); err != nil {
		return fmt.Errorf("start: %w", err)
	}
	if s.Spec.Domain != "" {
		return m.updateProxy(ctx, out, bin)
	}
	return nil
}

// start runs an operation in the background, one at a time per service.
// The caller holds m.mu and has checked that the service is not busy.
func (m *Manager) start(id string, op func(ctx context.Context, out io.Writer) error) {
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
		failed := ""
		if err := op(ctx, out); err != nil {
			failed = err.Error()
			fmt.Fprintln(out, "error:", err)
		}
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
	if !httpx.ReadJSONLimit(w, r, &body, 128*1024) {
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

	if !m.engine.HasCaddy(r.Context()) {
		http.Error(w, "Caddy is not installed: it is required to create services", http.StatusServiceUnavailable)
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	all, err := m.list()
	if err != nil {
		internalError(w, err)
		return
	}
	s := service{ID: spec.Name, Spec: spec, Secrets: map[string]string{}}
	for _, other := range all {
		// names too: services of earlier versions have a suffix in their id
		if other.ID == s.ID || other.Spec.Name == spec.Name {
			http.Error(w, "a service with this name already exists", http.StatusConflict)
			return
		}
		if spec.Domain != "" && other.Spec.Domain == spec.Domain {
			http.Error(w, "this domain is already in use", http.StatusConflict)
			return
		}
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
	m.start(s.ID, func(ctx context.Context, out io.Writer) error { return m.deploy(ctx, out, name, s) })

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]string{"id": s.ID})
}

// serveUpdate changes the configuration of a service and deploys it again.
// Name, type and template identify the service and its data: they stay. The project
// is ignored: it changes without deploying (serveMove).
func (m *Manager) serveUpdate(w http.ResponseWriter, r *http.Request) {
	var body serviceSpec
	if !httpx.ReadJSONLimit(w, r, &body, 128*1024) {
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
	if name == "" || !m.engine.HasCaddy(r.Context()) {
		http.Error(w, "a container engine and Caddy are required", http.StatusServiceUnavailable)
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	all, err := m.list()
	if err != nil {
		internalError(w, err)
		return
	}
	id := r.PathValue("id")
	var s service
	for _, other := range all {
		if other.ID == id {
			s = other
		} else if spec.Domain != "" && other.Spec.Domain == spec.Domain {
			http.Error(w, "this domain is already in use", http.StatusConflict)
			return
		}
	}
	if s.ID == "" {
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
	spec.HostPort = old.HostPort
	encoded, err := json.Marshal(spec)
	if err != nil {
		internalError(w, err)
		return
	}
	if _, err := m.db.Exec(`UPDATE services SET spec = ? WHERE id = ?`, string(encoded), id); err != nil {
		internalError(w, err)
		return
	}
	s.Spec = spec
	m.start(id, func(ctx context.Context, out io.Writer) error {
		err := m.deploy(ctx, out, name, s)
		// a removed domain must lose its route even if the deploy failed
		if old.Domain != "" && spec.Domain == "" {
			err = errors.Join(err, m.updateProxy(ctx, out, name))
		}
		return err
	})
	w.WriteHeader(http.StatusAccepted)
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
	m.start(s.ID, func(ctx context.Context, out io.Writer) error {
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
	if fileExists(filepath.Join(dir, "compose.yaml")) {
		if err := m.compose(ctx, out, bin, s.ID, "down", "--volumes"); err != nil {
			// an unusable Compose file must not make the service impossible to delete
			var left bytes.Buffer
			check := m.engine.Run(ctx, &left, bin, "ps", "-a", "-q", "--filter", "label=com.docker.compose.project=rd-"+s.ID)
			if check != nil || strings.TrimSpace(left.String()) != "" {
				return fmt.Errorf("delete: %w", err)
			}
		}
	}
	if _, err := m.db.Exec(`DELETE FROM services WHERE id = ?`, s.ID); err != nil {
		return err
	}
	if s.Spec.Domain != "" {
		if err := m.updateProxy(ctx, out, bin); err != nil {
			log.Println("proxy after deleting", s.ID+":", err)
		}
	}
	return os.RemoveAll(dir)
}
