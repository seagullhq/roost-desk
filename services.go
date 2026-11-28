package main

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
	"strings"
	"sync"
	"time"
)

const jobTimeout = 30 * time.Minute

// service is a stored service: one Compose project named rd-<id>.
type service struct {
	ID      string
	Spec    serviceSpec
	Secrets map[string]string
	Failed  string // error of the last operation
}

type serviceView struct {
	ID string `json:"id"`
	serviceSpec
	Status string `json:"status"` // running, building, stopped, failed
	Error  string `json:"error"`
}

type manager struct {
	db     *sql.DB
	dir    string // one folder per service, plus the proxy
	engine *engine

	caddyDir string // configuration folder of the Caddy installed on the server

	mu      sync.Mutex      // guards busy and the checks made before inserting
	busy    map[string]bool // services with a running operation
	proxyMu sync.Mutex      // one proxy update at a time
	jobs    sync.WaitGroup
}

func newManager(db *sql.DB, dir string, e *engine) (*manager, error) {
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
	return &manager{db: db, dir: dir, engine: e, caddyDir: "/etc/caddy", busy: map[string]bool{}}, err
}

func (m *manager) routes(mux *http.ServeMux, a *auth) {
	mux.HandleFunc("GET /api/engine", a.require(m.engine.state))
	mux.HandleFunc("GET /api/software", a.require(m.engine.serveSoftware))
	// everything that runs commands or shows secrets is for administrators
	mux.HandleFunc("POST /api/engine/install", a.requireAdmin(m.engine.install))
	mux.HandleFunc("GET /api/services", a.require(m.serveList))
	mux.HandleFunc("POST /api/services", a.requireAdmin(m.serveCreate))
	mux.HandleFunc("GET /api/services/{id}", a.requireAdmin(m.serveDetail))
	mux.HandleFunc("PUT /api/services/{id}", a.requireAdmin(m.serveUpdate))
	mux.HandleFunc("POST /api/services/{id}/{action}", a.requireAdmin(m.serveAction))
}

func (m *manager) list() ([]service, error) {
	rows, err := m.db.Query(`SELECT id, spec, secrets, failed FROM services ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []service{}
	for rows.Next() {
		var s service
		var spec, secrets string
		if err := rows.Scan(&s.ID, &spec, &secrets, &s.Failed); err != nil {
			return nil, err
		}
		if err := errors.Join(json.Unmarshal([]byte(spec), &s.Spec), json.Unmarshal([]byte(secrets), &s.Secrets)); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (m *manager) get(id string) (service, bool, error) {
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

// status asks the engine how many containers of the service exist and run.
func (m *manager) status(ctx context.Context, name string, s service) string {
	m.mu.Lock()
	busy := m.busy[s.ID]
	m.mu.Unlock()
	if busy {
		return "building"
	}
	if s.Failed != "" {
		return "failed"
	}
	if name == "" {
		return "stopped"
	}
	var out bytes.Buffer
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	err := m.engine.run(ctx, &out, name, "ps", "-q", "--filter", "label=com.docker.compose.project=rd-"+s.ID, "--filter", "status=running")
	if err != nil || strings.TrimSpace(out.String()) == "" {
		return "stopped"
	}
	return "running"
}

func (m *manager) view(ctx context.Context, engine string, s service) serviceView {
	return serviceView{ID: s.ID, serviceSpec: s.Spec, Status: m.status(ctx, engine, s), Error: s.Failed}
}

func (m *manager) serveList(w http.ResponseWriter, r *http.Request) {
	all, err := m.list()
	if err != nil {
		internalError(w, err)
		return
	}
	name := ""
	if len(all) > 0 {
		name = m.engine.detect(r.Context())
	}
	out := []serviceView{}
	for _, s := range all {
		v := m.view(r.Context(), name, s)
		v.Compose = "" // only in the details
		out = append(out, v)
	}
	writeJSON(w, out)
}

func (m *manager) serveDetail(w http.ResponseWriter, r *http.Request) {
	s, ok, err := m.get(r.PathValue("id"))
	if err != nil {
		internalError(w, err)
		return
	}
	if !ok {
		http.Error(w, "service not found", http.StatusNotFound)
		return
	}
	name := m.engine.detect(r.Context())
	out := struct {
		serviceView
		Secrets   map[string]string `json:"secrets"`
		Host      string            `json:"host"` // name for the other containers
		DeployLog string            `json:"deployLog"`
		Logs      string            `json:"logs"`
	}{serviceView: m.view(r.Context(), name, s), Secrets: s.Secrets, Host: "rd-" + s.ID}
	if b, err := os.ReadFile(filepath.Join(m.dir, s.ID, "deploy.log")); err == nil {
		if len(b) > logLimit {
			b = b[len(b)-logLimit:]
		}
		out.DeployLog = string(bytes.ToValidUTF8(b, nil))
	}
	if name != "" && out.Status == "running" {
		var logs logBuffer
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		m.compose(ctx, &logs, name, s.ID, "logs", "--tail=100")
		out.Logs = logs.String()
	}
	writeJSON(w, out)
}

// compose runs a Compose command on the files of a service.
func (m *manager) compose(ctx context.Context, out io.Writer, engine, id string, args ...string) error {
	dir := filepath.Join(m.dir, id)
	base := []string{"compose", "-p", "rd-" + id, "-f", filepath.Join(dir, "compose.yaml")}
	if override := filepath.Join(dir, "compose.override.yaml"); fileExists(override) {
		base = append(base, "-f", override)
	}
	return m.engine.run(ctx, out, engine, append(base, args...)...)
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// ensureNetwork creates the network shared with the proxy.
func (m *manager) ensureNetwork(ctx context.Context, out io.Writer, engine string) error {
	if m.engine.run(ctx, io.Discard, engine, "network", "inspect", network) == nil {
		return nil
	}
	return m.engine.run(ctx, out, engine, "network", "create", network)
}

// assignPort gives a service with a domain its loopback port, kept for its whole life.
func (m *manager) assignPort(s *service) error {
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
func (m *manager) deploy(ctx context.Context, out io.Writer, engine string, s service) error {
	dir := filepath.Join(m.dir, s.ID)
	if !m.engine.hasCaddy(ctx) {
		return errors.New("Caddy is not installed: install it from the Services page")
	}
	if err := m.assignPort(&s); err != nil {
		return err
	}
	files, err := composeFiles(s.ID, s.Spec, engine, s.Secrets)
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
		if err := m.engine.run(ctx, out, "git", "clone", "--depth", "1", "--branch", s.Spec.Branch, "--", s.Spec.Repo, source); err != nil {
			return fmt.Errorf("git clone: %w", err)
		}
		if !fileExists(filepath.Join(source, "Dockerfile")) {
			return errors.New("the repository has no Dockerfile in its root")
		}
	}
	if err := m.ensureNetwork(ctx, out, engine); err != nil {
		return err
	}
	args := []string{"up", "-d", "--remove-orphans"}
	if s.Spec.Type == "git" {
		args = append(args, "--build")
	}
	if err := m.compose(ctx, out, engine, s.ID, args...); err != nil {
		return fmt.Errorf("start: %w", err)
	}
	if s.Spec.Domain != "" {
		return m.updateProxy(ctx, out, engine)
	}
	return nil
}

// start runs an operation in the background, one at a time per service.
// The caller holds m.mu and has checked that the service is not busy.
func (m *manager) start(id string, op func(ctx context.Context, out io.Writer) error) {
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

func (m *manager) serveCreate(w http.ResponseWriter, r *http.Request) {
	var body serviceSpec
	if !readJSONLimit(w, r, &body, 128*1024) {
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
	name := m.engine.detect(r.Context())
	if name == "" {
		http.Error(w, "no container engine: install Docker or Podman first", http.StatusServiceUnavailable)
		return
	}

	if !m.engine.hasCaddy(r.Context()) {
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
	s := service{ID: spec.Name + "-" + strings.ToLower(spec.Environment), Spec: spec, Secrets: map[string]string{}}
	for _, other := range all {
		if other.ID == s.ID {
			http.Error(w, "a service with this name already exists in this environment", http.StatusConflict)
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
	if _, err := m.db.Exec(`INSERT INTO services (id, spec, secrets) VALUES (?, ?, '{}')`, s.ID, string(encoded)); err != nil {
		internalError(w, err)
		return
	}
	m.start(s.ID, func(ctx context.Context, out io.Writer) error { return m.deploy(ctx, out, name, s) })

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]string{"id": s.ID})
}

// serveUpdate changes the configuration of a service and deploys it again.
// Name, environment, type and template identify the service and its data: they stay.
func (m *manager) serveUpdate(w http.ResponseWriter, r *http.Request) {
	var body serviceSpec
	if !readJSONLimit(w, r, &body, 128*1024) {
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
	name := m.engine.detect(r.Context())
	if name == "" || !m.engine.hasCaddy(r.Context()) {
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
	if spec.Name != old.Name || spec.Environment != old.Environment || spec.Type != old.Type || spec.Template != old.Template {
		http.Error(w, "name, environment, type and template can't be changed", http.StatusBadRequest)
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
func (m *manager) serveAction(w http.ResponseWriter, r *http.Request) {
	// the empty JSON body blocks requests forged by other pages, including deployed apps
	var body struct{}
	if !readJSON(w, r, &body) {
		return
	}
	action := r.PathValue("action")
	switch action {
	case "deploy", "start", "stop", "restart", "delete":
	default:
		http.NotFound(w, r)
		return
	}
	name := m.engine.detect(r.Context())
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
func (m *manager) remove(ctx context.Context, out io.Writer, engine string, s service) error {
	dir := filepath.Join(m.dir, s.ID)
	// without a Compose file nothing was ever started
	if fileExists(filepath.Join(dir, "compose.yaml")) {
		if err := m.compose(ctx, out, engine, s.ID, "down", "--volumes"); err != nil {
			// an unusable Compose file must not make the service impossible to delete
			var left bytes.Buffer
			check := m.engine.run(ctx, &left, engine, "ps", "-a", "-q", "--filter", "label=com.docker.compose.project=rd-"+s.ID)
			if check != nil || strings.TrimSpace(left.String()) != "" {
				return fmt.Errorf("delete: %w", err)
			}
		}
	}
	if _, err := m.db.Exec(`DELETE FROM services WHERE id = ?`, s.ID); err != nil {
		return err
	}
	if s.Spec.Domain != "" {
		if err := m.updateProxy(ctx, out, engine); err != nil {
			log.Println("proxy after deleting", s.ID+":", err)
		}
	}
	return os.RemoveAll(dir)
}
