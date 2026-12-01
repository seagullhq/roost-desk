package services

import (
	"archive/tar"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"roost-desk/internal/httpx"
)

// A snapshot is a copy of one service, kept on the server for a quick restore. A
// backup is a copy of the panel and of every service, which can also be downloaded
// and uploaded. Both are a folder with a manifest and one archive for the files of
// each service and for each of its volumes.

const (
	kindSnapshot = "snapshot"
	kindBackup   = "backup"

	manifestFile = "manifest.json"
	panelFile    = "panel.db"
	partial      = ".partial" // suffix of a folder not complete yet
)

var (
	backupID    = regexp.MustCompile(`^[0-9]{8}-[0-9]{6}-[A-Z2-7]{6}$`)
	archiveName = regexp.MustCompile(`^[a-z0-9-]+\.(files|[0-9]+\.volume)\.tar(\.gz|\.zst)?$`)
	volumeName  = regexp.MustCompile(`^[A-Za-z0-9][\w.-]*$`)

	certificateArchive = regexp.MustCompile(`^(certbot|traefik|caddy|panel)\.certificates\.tar(\.gz|\.zst)?$`)
)

// compressions of the archives: the suffix of the files and the option of tar.
var compressions = map[string]struct{ suffix, option string }{
	"zstd": {".tar.zst", "--zstd"},
	"gzip": {".tar.gz", "--gzip"},
	"none": {".tar", ""},
}

const defaultCompression = "zstd"

// compression returns the name of a known one; empty means the default.
func compression(name string) (string, error) {
	if name == "" {
		return defaultCompression, nil
	}
	if _, ok := compressions[name]; !ok {
		return "", errors.New("compression: zstd, gzip or none")
	}
	return name, nil
}

type manifest struct {
	Compression string         `json:"compression"`
	ID          string         `json:"id"`
	Kind        string         `json:"kind"`
	Created     time.Time      `json:"created"`
	Schedule    int64          `json:"schedule,omitempty"` // that created it; 0: by hand
	Services    []savedService `json:"services"`
	// certificates and ACME accounts, only in backups: they hold private keys
	Certificates []savedCertificates `json:"certificates,omitempty"`
	Size         int64               `json:"size,omitempty"` // computed when listed
}

type savedCertificates struct {
	Name    string `json:"name"` // a key of certificateSources
	Archive string `json:"archive"`
}

// certificateSource is a folder with certificates; path is the part of it to copy.
type certificateSource struct{ name, dir, path string }

// certificateSources are fixed: an archive never chooses where it is restored.
func (m *Manager) certificateSources() []certificateSource {
	return []certificateSource{
		{"certbot", filepath.Dir(m.certDir), "."},
		{"traefik", m.traefikDir(), filepath.Base(m.traefikACME())},
		{"caddy", m.caddyData, "."},
		{"panel", m.panelCertDir, "."},
	}
}

type savedService struct {
	ID        string        `json:"id"`
	Spec      string        `json:"spec"`
	Secrets   string        `json:"secrets"`
	ProjectID int64         `json:"projectId"`
	Running   bool          `json:"running"`
	Files     string        `json:"files"`
	Volumes   []savedVolume `json:"volumes"`
}

type savedVolume struct {
	Name    string `json:"name"`    // in the engine
	Compose string `json:"compose"` // in the Compose file
	Archive string `json:"archive"`
}

// job is the backup operation running, or the last one. One at a time.
type job struct {
	Running bool   `json:"running"`
	Label   string `json:"label"`
	Error   string `json:"error"`
}

// backupDir is next to the folder of the services.
func (m *Manager) backupDir() string { return filepath.Join(filepath.Dir(m.dir), "backups") }

func (m *Manager) backupRoutes(mux *http.ServeMux, a httpx.Guard) {
	// they hold the data and passwords of everything: administrators only
	mux.HandleFunc("GET /api/backups", a.RequireAdmin(m.serveBackups))
	mux.HandleFunc("POST /api/backups", a.RequireAdmin(m.serveCreateBackup))
	mux.HandleFunc("POST /api/backups/upload", a.RequireAdmin(m.serveUploadBackup))
	mux.HandleFunc("GET /api/backups/{id}/download", a.RequireAdmin(m.serveDownloadBackup))
	mux.HandleFunc("POST /api/backups/{id}/restore", a.RequireAdmin(m.serveRestoreBackup))
	mux.HandleFunc("DELETE /api/backups/{id}", a.RequireAdmin(m.serveDeleteBackup))
}

func (m *Manager) readManifest(id string) (manifest, error) {
	var out manifest
	if !backupID.MatchString(id) {
		return out, os.ErrNotExist
	}
	b, err := os.ReadFile(filepath.Join(m.backupDir(), id, manifestFile))
	if err != nil {
		return out, err
	}
	err = json.Unmarshal(b, &out)
	out.ID = id // the folder decides: an uploaded manifest has the id of another server
	return out, err
}

// check rejects a manifest that could touch anything but its services.
func (b manifest) check() error {
	if b.Kind != kindSnapshot && b.Kind != kindBackup {
		return errors.New("unknown kind of archive")
	}
	for _, c := range b.Certificates {
		if !certificateArchive.MatchString(c.Archive) || !strings.HasPrefix(c.Archive, c.Name+".") {
			return errors.New("invalid certificates in the archive")
		}
	}
	seen := map[string]bool{}
	for _, s := range b.Services {
		var spec serviceSpec
		var secrets map[string]string
		if !volumeName.MatchString(s.ID) || seen[s.ID] ||
			json.Unmarshal([]byte(s.Spec), &spec) != nil || json.Unmarshal([]byte(s.Secrets), &secrets) != nil ||
			!archiveName.MatchString(s.Files) {
			return fmt.Errorf("invalid service %q in the archive", s.ID)
		}
		seen[s.ID] = true
		for _, v := range s.Volumes {
			if !volumeName.MatchString(v.Name) || !volumeName.MatchString(v.Compose) || !archiveName.MatchString(v.Archive) {
				return fmt.Errorf("invalid volume of %q in the archive", s.ID)
			}
		}
	}
	return nil
}

func (m *Manager) serveBackups(w http.ResponseWriter, _ *http.Request) {
	entries, err := os.ReadDir(m.backupDir())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		internalError(w, err)
		return
	}
	type item struct {
		ID          string    `json:"id"`
		Kind        string    `json:"kind"`
		Created     time.Time `json:"created"`
		Services    []string  `json:"services"`
		Compression string    `json:"compression"`
		Size        int64     `json:"size"`
	}
	items := []item{}
	for _, e := range entries {
		b, err := m.readManifest(e.Name())
		if err != nil {
			continue // not complete, or not an archive
		}
		it := item{ID: b.ID, Compression: b.Compression, Kind: b.Kind, Created: b.Created, Services: []string{}}
		for _, s := range b.Services {
			it.Services = append(it.Services, s.ID)
		}
		files, _ := os.ReadDir(filepath.Join(m.backupDir(), b.ID))
		for _, f := range files {
			if info, err := f.Info(); err == nil {
				it.Size += info.Size()
			}
		}
		items = append(items, it)
	}
	// newest first
	slices.SortFunc(items, func(a, b item) int { return b.Created.Compare(a.Created) })
	m.mu.Lock()
	current := m.job
	m.mu.Unlock()
	httpx.WriteJSON(w, map[string]any{"job": current, "items": items})
}

var errBusy = errors.New("another operation is running")

// launch runs a backup operation in the background, keeping its services busy.
func (m *Manager) launch(label string, ids []string, op func(ctx context.Context) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.job.Running {
		return fmt.Errorf("%w: a backup or restore", errBusy)
	}
	for _, id := range ids {
		if m.busy[id] {
			return fmt.Errorf("%w on %s", errBusy, id)
		}
	}
	for _, id := range ids {
		m.busy[id] = true
	}
	m.job = job{Running: true, Label: label}
	m.jobs.Add(1)
	go func() {
		defer m.jobs.Done()
		// large volumes take long
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Hour)
		defer cancel()
		err := op(ctx)
		link := "/backups"
		if strings.HasPrefix(label, "Switch to ") {
			link = "/settings/software"
		}
		m.notify(label, link, err)
		m.mu.Lock()
		defer m.mu.Unlock()
		m.job.Running = false
		if err != nil {
			log.Println("backups:", label+":", err)
			m.job.Error = err.Error()
		}
		for _, id := range ids {
			delete(m.busy, id)
		}
	}()
	return nil
}

// startJob answers a request that launches an operation.
func (m *Manager) startJob(w http.ResponseWriter, label string, ids []string, op func(ctx context.Context) error) {
	if err := m.launch(label, ids, op); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (m *Manager) serveCreateBackup(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Kind    string `json:"kind"`
		Service string `json:"service"`
		// empty: zstd
		Compression string `json:"compression"`
	}
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	if body.Kind != kindSnapshot && body.Kind != kindBackup {
		http.Error(w, "choose a snapshot or a backup", http.StatusBadRequest)
		return
	}
	format, err := compression(body.Compression)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	all, err := m.list()
	if err != nil {
		internalError(w, err)
		return
	}
	if body.Kind == kindSnapshot {
		all = slices.DeleteFunc(all, func(s service) bool { return s.ID != body.Service })
		if len(all) == 0 {
			http.Error(w, "service not found", http.StatusNotFound)
			return
		}
	}
	bin := m.engine.Detect(r.Context())
	if bin == "" && len(all) > 0 {
		http.Error(w, "no container engine available", http.StatusServiceUnavailable)
		return
	}
	var ids []string
	for _, s := range all {
		ids = append(ids, s.ID)
	}
	label := "Backup"
	if body.Kind == kindSnapshot {
		label = "Snapshot of " + body.Service
	}
	m.startJob(w, label, ids, func(ctx context.Context) error { return m.save(ctx, bin, body.Kind, format, 0, all) })
}

func newBackupID(now time.Time) string {
	return now.UTC().Format("20060102-150405") + "-" + rand.Text()[:6]
}

// save writes a new archive. It appears in the list only if complete.
func (m *Manager) save(ctx context.Context, bin, kind, format string, schedule int64, all []service) (err error) {
	var certificates []certificateSource
	if kind == kindBackup {
		for _, c := range m.certificateSources() {
			if fileExists(filepath.Join(c.dir, c.path)) {
				certificates = append(certificates, c)
			}
		}
	}
	// checked before any service is stopped
	if format == "zstd" && len(all)+len(certificates) > 0 && m.engine.Run(ctx, io.Discard, "zstd", "--version") != nil {
		return errors.New("zstd is not installed on the server: run apt install zstd, or choose another compression")
	}
	b := manifest{ID: newBackupID(time.Now()), Compression: format, Schedule: schedule, Kind: kind, Created: time.Now().UTC(), Services: []savedService{}}
	final := filepath.Join(m.backupDir(), b.ID)
	dir := final + partial
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	defer os.RemoveAll(dir) // no-op after the rename

	for _, s := range all {
		saved, err := m.saveService(ctx, bin, dir, format, s)
		if err != nil {
			return fmt.Errorf("%s: %w", s.ID, err)
		}
		b.Services = append(b.Services, saved)
	}
	for _, c := range certificates {
		saved := savedCertificates{Name: c.name, Archive: c.name + ".certificates" + compressions[format].suffix}
		if err := m.pack(ctx, format, filepath.Join(dir, saved.Archive), c.dir, c.path); err != nil {
			return fmt.Errorf("certificates of %s: %w", c.name, err)
		}
		// private keys
		if err := os.Chmod(filepath.Join(dir, saved.Archive), 0o600); err != nil {
			return err
		}
		b.Certificates = append(b.Certificates, saved)
	}
	if kind == kindBackup {
		// a consistent copy of the database while it is in use
		if _, err := m.db.ExecContext(ctx, `VACUUM INTO ?`, filepath.Join(dir, panelFile)); err != nil {
			return fmt.Errorf("panel database: %w", err)
		}
	}
	encoded, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, manifestFile), encoded, 0o600); err != nil {
		return err
	}
	return os.Rename(dir, final)
}

// running reports whether a service has running containers. Unlike containers, it
// fails without an answer: data must not be copied while it changes.
func (m *Manager) running(ctx context.Context, bin, id string) (bool, error) {
	var out strings.Builder
	err := m.engine.Run(ctx, &out, bin, "ps", "-q", "--filter", "label=com.docker.compose.project=rd-"+id)
	return strings.TrimSpace(out.String()) != "", err
}

func (m *Manager) deployed(id string) bool {
	dir := filepath.Join(m.dir, id)
	return fileExists(filepath.Join(dir, "compose.yaml")) || fileExists(filepath.Join(dir, repoComposeMark))
}

func (m *Manager) tar(ctx context.Context, args ...string) error {
	var out logTail
	if err := m.engine.Run(ctx, &out, "tar", append([]string{"--numeric-owner", "--xattrs", "--acls"}, args...)...); err != nil {
		return fmt.Errorf("tar: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// pack archives a path of the source folder.
func (m *Manager) pack(ctx context.Context, format, archive, source, path string) error {
	args := []string{"-cf", archive, "-C", source, path}
	if option := compressions[format].option; option != "" {
		args = append([]string{option}, args...)
	}
	return m.tar(ctx, args...)
}

// logTail keeps the end of the output of a command, for its error.
type logTail []byte

func (l *logTail) Write(p []byte) (int, error) {
	*l = append(*l, p...)
	if over := len(*l) - 500; over > 0 {
		*l = (*l)[over:]
	}
	return len(p), nil
}

// saveService copies the files and volumes of a service, stopped meanwhile.
func (m *Manager) saveService(ctx context.Context, bin, dir, format string, s service) (out savedService, err error) {
	suffix := compressions[format].suffix
	pack := func(archive, source string) error {
		return m.pack(ctx, format, filepath.Join(dir, archive), source, ".")
	}
	spec, err1 := json.Marshal(s.Spec)
	secrets, err2 := json.Marshal(s.Secrets)
	if err := errors.Join(err1, err2); err != nil {
		return out, err
	}
	out = savedService{ID: s.ID, Spec: string(spec), Secrets: string(secrets), ProjectID: s.ProjectID,
		Files: s.ID + ".files" + suffix, Volumes: []savedVolume{}}
	if out.Running, err = m.running(ctx, bin, s.ID); err != nil {
		return out, err
	}
	if out.Running {
		// also after a failure, even if the time is over
		defer func() {
			start, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Minute)
			defer cancel()
			if e := m.compose(start, io.Discard, bin, s.ID, "start"); e != nil {
				err = errors.Join(err, fmt.Errorf("the service did not start again: %w", e))
			}
		}()
		if err := m.compose(ctx, io.Discard, bin, s.ID, "stop"); err != nil {
			return out, fmt.Errorf("stop: %w", err)
		}
	}
	source := filepath.Join(m.dir, s.ID)
	if err := os.MkdirAll(source, 0o700); err != nil {
		return out, err
	}
	if err := pack(out.Files, source); err != nil {
		return out, err
	}
	volumes, err := m.volumes(ctx, bin)
	if err != nil {
		return out, err
	}
	for _, v := range volumes {
		if v.Service != s.ID {
			continue
		}
		if !v.local() {
			return out, fmt.Errorf("volume %s: only local volumes without a device can be copied", v.Name)
		}
		saved := savedVolume{Name: v.Full, Compose: v.Name, Archive: fmt.Sprintf("%s.%d.volume%s", s.ID, len(out.Volumes), suffix)}
		if err := pack(saved.Archive, v.Path); err != nil {
			return out, err
		}
		out.Volumes = append(out.Volumes, saved)
	}
	return out, nil
}

func (m *Manager) serveRestoreBackup(w http.ResponseWriter, r *http.Request) {
	var body struct{}
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	b, err := m.readManifest(r.PathValue("id"))
	if err != nil {
		http.Error(w, "archive not found", http.StatusNotFound)
		return
	}
	if err := b.check(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	bin := m.engine.Detect(r.Context())
	if bin == "" && len(b.Services) > 0 {
		http.Error(w, "no container engine available", http.StatusServiceUnavailable)
		return
	}
	var ids []string
	for _, s := range b.Services {
		ids = append(ids, s.ID)
	}
	m.startJob(w, "Restore of the "+b.Kind+" of "+b.Created.Format("2006-01-02 15:04 UTC"), ids, func(ctx context.Context) error {
		return m.restore(ctx, bin, b)
	})
}

// conflicts refuses a restore that would take the domain or port of another service.
func (m *Manager) conflicts(b manifest) error {
	all, err := m.list()
	if err != nil {
		return err
	}
	rows, err := m.domainRows()
	if err != nil {
		return err
	}
	for _, saved := range b.Services {
		var spec serviceSpec
		if err := json.Unmarshal([]byte(saved.Spec), &spec); err != nil {
			return err
		}
		// a backup replaces the domains table, a snapshot keeps it
		if b.Kind == kindSnapshot && spec.Domain != "" && slices.ContainsFunc(rows, func(r Site) bool {
			return r.ServiceID != saved.ID && slices.Contains(r.names(), spec.Domain)
		}) {
			return fmt.Errorf("%s: its domain is now used by another site", saved.ID)
		}
		for _, other := range all {
			if slices.ContainsFunc(b.Services, func(s savedService) bool { return s.ID == other.ID }) {
				continue
			}
			if spec.Domain != "" && other.Spec.Domain == spec.Domain || spec.HostPort != 0 && other.Spec.HostPort == spec.HostPort {
				return fmt.Errorf("%s: its domain or port is now used by %s", saved.ID, other.ID)
			}
		}
	}
	return nil
}

var errRestoring = httpError{http.StatusConflict, "wait for the running restore"}

// holdRestore keeps a restore from starting while a request changes domains or
// certificates, and answers the request if one is running. On true the caller releases
// restoreMu.
func (m *Manager) holdRestore(w http.ResponseWriter) bool {
	if m.restoreMu.TryRLock() {
		return true
	}
	writeError(w, errRestoring)
	return false
}

func (m *Manager) restore(ctx context.Context, bin string, b manifest) error {
	if err := m.restoreData(ctx, bin, b); err != nil {
		return err
	}
	if (b.Kind == kindBackup || len(b.Services) > 0) && m.engine.Proxy(ctx) != "" {
		return m.updateProxy(ctx, io.Discard, bin)
	}
	return nil
}

// restoreData replaces what the archive holds, while domains and certificates can't change.
func (m *Manager) restoreData(ctx context.Context, bin string, b manifest) error {
	// waits for the running changes and certificate requests
	m.restoreMu.Lock()
	defer m.restoreMu.Unlock()
	from := filepath.Join(m.backupDir(), b.ID)
	// everything is checked before the first change
	if err := m.conflicts(b); err != nil {
		return err
	}
	for _, s := range b.Services {
		archives := []string{s.Files}
		for _, v := range s.Volumes {
			archives = append(archives, v.Archive)
		}
		for _, name := range archives {
			if err := m.tar(ctx, "-tf", filepath.Join(from, name)); err != nil {
				return fmt.Errorf("damaged archive %s: %w", name, err)
			}
		}
	}
	if b.Kind == kindBackup && !fileExists(filepath.Join(from, panelFile)) {
		return errors.New("the backup has no panel database")
	}
	for _, c := range m.certificateSources() {
		for _, saved := range b.Certificates {
			if saved.Name != c.name {
				continue
			}
			if err := m.checkArchive(ctx, filepath.Join(from, saved.Archive), c); err != nil {
				return fmt.Errorf("invalid archive %s: %w", saved.Archive, err)
			}
		}
	}
	for _, s := range b.Services {
		if err := m.restoreService(ctx, bin, from, s); err != nil {
			return fmt.Errorf("%s: %w", s.ID, err)
		}
	}
	if b.Kind == kindBackup {
		if err := m.restorePanel(ctx, filepath.Join(from, panelFile)); err != nil {
			return fmt.Errorf("panel database: %w", err)
		}
	}
	// before the web server is configured, which looks for them
	for _, c := range m.certificateSources() {
		for _, saved := range b.Certificates {
			if saved.Name != c.name {
				continue
			}
			if err := m.restoreCertificates(ctx, filepath.Join(from, saved.Archive), c); err != nil {
				return fmt.Errorf("certificates of %s: %w", c.name, err)
			}
		}
	}
	return nil
}

// checkArchive extracts an archive of certificates apart, where tar keeps it inside, and
// refuses it if extracting it over the real folder could write elsewhere.
func (m *Manager) checkArchive(ctx context.Context, archive string, c certificateSource) error {
	// the suffix keeps it out of the list of archives
	dir, err := os.MkdirTemp(m.backupDir(), "check-*"+partial)
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err := m.tar(ctx, "-xpf", archive, "-C", dir); err != nil {
		return err
	}
	return checkTree(dir, c.path)
}

// checkTree accepts folders, files and links that stay inside the tree. With a path other
// than ".", only that file.
func checkTree(root, path string) error {
	return filepath.WalkDir(root, func(file string, e fs.DirEntry, err error) error {
		if err != nil || file == root {
			return err
		}
		name, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		name = filepath.ToSlash(name)
		if path != "." && (name != path || e.Type() != 0) {
			return fmt.Errorf("unexpected entry %q", name)
		}
		switch e.Type() {
		case 0, fs.ModeDir:
			return nil
		case fs.ModeSymlink:
			target, err := os.Readlink(file)
			if err != nil {
				return err
			}
			if insideLink(name, filepath.ToSlash(target)) {
				return nil
			}
			return fmt.Errorf("the link %q leads outside", name)
		}
		return fmt.Errorf("%q is not a file", name)
	})
}

// insideLink accepts a relative target that goes up only at its start, and not above the
// root: ".." after a name could follow another link elsewhere. certbot writes such links,
// as live/example.com/cert.pem to ../../archive/example.com/cert1.pem.
func insideLink(name, target string) bool {
	if target == "" || strings.HasPrefix(target, "/") {
		return false
	}
	depth := strings.Count(name, "/") // folders above the link
	down := false
	for part := range strings.SplitSeq(target, "/") {
		switch part {
		case "", ".":
		case "..":
			if depth--; down || depth < 0 {
				return false
			}
		default:
			down = true
		}
	}
	return true
}

func (m *Manager) restoreService(ctx context.Context, bin, from string, s savedService) error {
	if m.deployed(s.ID) {
		if err := m.compose(ctx, io.Discard, bin, s.ID, "down"); err != nil {
			return fmt.Errorf("stop: %w", err)
		}
	}
	dir := filepath.Join(m.dir, s.ID)
	if err := errors.Join(os.RemoveAll(dir), os.MkdirAll(dir, 0o700)); err != nil {
		return err
	}
	if err := m.tar(ctx, "-xpf", filepath.Join(from, s.Files), "-C", dir); err != nil {
		return err
	}
	// updated, not replaced: the pins and category of an existing service stay
	if _, err := m.db.ExecContext(ctx, `INSERT INTO services (id, spec, secrets, project_id) VALUES (?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET spec = excluded.spec, secrets = excluded.secrets, failed = ''`,
		s.ID, s.Spec, s.Secrets, s.ProjectID); err != nil {
		return err
	}
	for _, v := range s.Volumes {
		if err := m.restoreVolume(ctx, bin, s.ID, filepath.Join(from, v.Archive), v); err != nil {
			return fmt.Errorf("volume %s: %w", v.Compose, err)
		}
	}
	if !m.deployed(s.ID) {
		return nil
	}
	if err := m.ensureNetwork(ctx, io.Discard, bin); err != nil {
		return err
	}
	// the containers are created again, started only if they were running
	args := []string{"up", "--no-start"}
	if s.Running {
		args = []string{"up", "-d"}
	}
	return m.compose(ctx, io.Discard, bin, s.ID, args...)
}

// restoreCertificates extracts over the current files: newer certificates of other
// domains stay.
func (m *Manager) restoreCertificates(ctx context.Context, archive string, c certificateSource) error {
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return err
	}
	if err := m.tar(ctx, "-xpf", archive, "-C", c.dir); err != nil {
		return err
	}
	// also when it was just created here: Caddy must be able to enter it
	if c.name == "panel" {
		return traversableDir(c.dir)
	}
	if c.name == "caddy" {
		// the user of Caddy can have another id here; the error means there is no such user
		m.engine.Run(ctx, io.Discard, "chown", "-R", "caddy:caddy", c.dir)
	}
	return nil
}

// restoreVolume replaces the content of a volume, creating it if needed.
func (m *Manager) restoreVolume(ctx context.Context, bin, id, archive string, saved savedVolume) error {
	find := func() (Volume, bool, error) {
		all, err := m.volumes(ctx, bin)
		i := slices.IndexFunc(all, func(v Volume) bool { return v.Full == saved.Name })
		if i < 0 {
			return Volume{}, false, err
		}
		return all[i], true, err
	}
	v, ok, err := find()
	if err != nil {
		return err
	}
	if !ok {
		if err := m.engine.Run(ctx, io.Discard, bin, "volume", "create", "--label", "com.docker.compose.project=rd-"+id,
			"--label", "com.docker.compose.volume="+saved.Compose, saved.Name); err != nil {
			return fmt.Errorf("create: %w", err)
		}
		if v, ok, err = find(); err != nil || !ok {
			return errors.Join(errors.New("not found after creating it"), err)
		}
	}
	// the content is deleted: never of another service, nor of an unexpected folder
	if v.Service != id || !v.local() || !filepath.IsAbs(v.Path) || filepath.Dir(v.Path) == v.Path {
		return errors.New("it can't be replaced")
	}
	entries, err := os.ReadDir(v.Path)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := os.RemoveAll(filepath.Join(v.Path, e.Name())); err != nil {
			return err
		}
	}
	return m.tar(ctx, "-xpf", archive, "-C", v.Path)
}

// panelTables are replaced by those of a backup, with their columns.
var panelTables = []struct{ name, columns string }{
	{"users", "name, role, salt, hash, iterations, memory"},
	{"projects", "id, name"},
	{"project_pins", "user, project_id"},
	{"pins", "user, service_id"},
	{"settings", "name, value"},
	{"schedules", "id, kind, service, cron, keep, enabled, compression"},
	{"cron_jobs", "id, name, service, container, command, cron, timeout, enabled"},
	{"domains", "domain, service_id, options"},
	{"certificates", "id, names, issuer, not_before, not_after, source, token, error, attempted"},
}

// restorePanel brings back users, categories, pins and settings, all or nothing.
// Every session is closed: accounts may have changed.
func (m *Manager) restorePanel(ctx context.Context, file string) (err error) {
	// the database has one connection: everything goes through it
	conn, err := m.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `ATTACH DATABASE ? AS saved`, file); err != nil {
		return err
	}
	defer func() {
		_, e := conn.ExecContext(context.WithoutCancel(ctx), `DETACH DATABASE saved`)
		err = errors.Join(err, e)
	}()
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var admins int
	if err := tx.QueryRow(`SELECT count(*) FROM saved.users WHERE role = 'admin'`).Scan(&admins); err != nil || admins == 0 {
		return errors.Join(errors.New("the backup has no administrator"), err)
	}
	// all deleted first: deleting a user or project also deletes pins
	// a backup of an earlier version may miss a table: the current one stays
	var present []struct{ name, columns string }
	for _, t := range panelTables {
		var n int
		if err := tx.QueryRow(`SELECT count(*) FROM saved.sqlite_master WHERE type = 'table' AND name = ?`, t.name).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			present = append(present, t)
		}
	}
	// the port of the panel belongs to this server: its firewall knows that one. So do
	// its public addresses
	where := func(table string) string {
		if table == "settings" {
			return ` WHERE name NOT IN ('panel_port', 'public_ips')`
		}
		return ""
	}
	for _, t := range present {
		if _, err := tx.Exec(`DELETE FROM main.` + t.name + where(t.name)); err != nil {
			return err
		}
	}
	for _, t := range present {
		if _, err := tx.Exec(`INSERT INTO main.` + t.name + ` (` + t.columns + `) SELECT ` + t.columns + ` FROM saved.` + t.name + where(t.name)); err != nil {
			return err
		}
	}
	// the category of each service is the one it had
	if _, err := tx.Exec(`UPDATE main.services SET project_id = COALESCE(
		(SELECT project_id FROM saved.services s WHERE s.id = main.services.id), project_id);
		DELETE FROM main.sessions`); err != nil {
		return err
	}
	return tx.Commit()
}

func (m *Manager) serveDeleteBackup(w http.ResponseWriter, r *http.Request) {
	b, err := m.readManifest(r.PathValue("id"))
	if err != nil {
		http.Error(w, "archive not found", http.StatusNotFound)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.job.Running {
		http.Error(w, "wait for the running backup operation", http.StatusConflict)
		return
	}
	if err := os.RemoveAll(filepath.Join(m.backupDir(), b.ID)); err != nil {
		internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// serveDownloadBackup sends the folder of a backup as one tar file.
func (m *Manager) serveDownloadBackup(w http.ResponseWriter, r *http.Request) {
	b, err := m.readManifest(r.PathValue("id"))
	if err != nil || b.Kind != kindBackup {
		http.Error(w, "backup not found", http.StatusNotFound)
		return
	}
	dir := filepath.Join(m.backupDir(), b.ID)
	entries, err := os.ReadDir(dir)
	if err != nil {
		internalError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/x-tar")
	w.Header().Set("Content-Disposition", `attachment; filename="roost-desk-`+b.ID+`.tar"`)
	out := tar.NewWriter(w)
	for _, e := range entries {
		if err := addToTar(out, dir, e.Name()); err != nil {
			log.Println("backups: download:", err)
			// cut the connection: an incomplete file must not look complete
			panic(http.ErrAbortHandler)
		}
	}
	if err := out.Close(); err != nil {
		log.Println("backups: download:", err)
	}
}

func addToTar(out *tar.Writer, dir, name string) error {
	f, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if err := out.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: info.Size(), ModTime: info.ModTime()}); err != nil {
		return err
	}
	_, err = io.Copy(out, f)
	return err
}

// serveUploadBackup stores a downloaded backup. The upload limit of the services
// doesn't apply.
func (m *Manager) serveUploadBackup(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Content-Type") != "application/x-tar" {
		http.Error(w, "expected a .tar backup", http.StatusUnsupportedMediaType)
		return
	}
	if err := m.receive(r.Body); err != nil {
		log.Println("backups: upload:", err)
		http.Error(w, "not a valid backup, or the disk is full", http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (m *Manager) receive(content io.Reader) error {
	final := filepath.Join(m.backupDir(), newBackupID(time.Now()))
	dir := final + partial
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	defer os.RemoveAll(dir) // no-op after the rename
	in := tar.NewReader(content)
	for {
		h, err := in.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		// only the files a backup is made of, never paths or links
		if h.Typeflag != tar.TypeReg || h.Name != manifestFile && h.Name != panelFile && !archiveName.MatchString(h.Name) &&
			!certificateArchive.MatchString(h.Name) {
			return fmt.Errorf("unexpected entry %q", h.Name)
		}
		f, err := os.OpenFile(filepath.Join(dir, h.Name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, in)
		if err = errors.Join(err, f.Close()); err != nil {
			return err
		}
	}
	var b manifest
	encoded, err := os.ReadFile(filepath.Join(dir, manifestFile))
	if err != nil {
		return err
	}
	if err := errors.Join(json.Unmarshal(encoded, &b), b.check()); err != nil {
		return err
	}
	if b.Kind != kindBackup || !fileExists(filepath.Join(dir, panelFile)) {
		return errors.New("not a backup")
	}
	for _, s := range b.Services {
		files := []string{s.Files}
		for _, v := range s.Volumes {
			files = append(files, v.Archive)
		}
		for _, name := range files {
			if !fileExists(filepath.Join(dir, name)) {
				return fmt.Errorf("missing %s", name)
			}
		}
	}
	for _, c := range b.Certificates {
		if !fileExists(filepath.Join(dir, c.Archive)) {
			return fmt.Errorf("missing %s", c.Archive)
		}
	}
	// it belongs to no schedule of this server: none may delete it
	b.Schedule = 0
	if encoded, err = json.Marshal(b); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, manifestFile), encoded, 0o600); err != nil {
		return err
	}
	return os.Rename(dir, final)
}
