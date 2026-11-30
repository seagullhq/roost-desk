package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"roost-desk/internal/engine"
	"roost-desk/internal/httpx"
)

// Cron jobs are commands of the administrators, run by the panel on the server (as
// its user, root) or inside a container of a service.

const (
	keptRuns   = 20
	maxCommand = 8 * 1024
	maxTimeout = 24 * 60 // minutes
	// a run later than this was missed: it is skipped, as cron does
	lateRun = 2 * time.Minute
)

type cronJob struct {
	ID        int64    `json:"id"`
	Name      string   `json:"name"`
	Service   string   `json:"service"` // empty: on the server
	Container string   `json:"container"`
	Command   string   `json:"command"`
	Cron      string   `json:"cron"`
	Timeout   int      `json:"timeout"` // minutes
	Enabled   bool     `json:"enabled"`
	Next      int64    `json:"next"` // unix time; 0: not planned yet
	Running   bool     `json:"running"`
	Last      *cronRun `json:"last"`
}

type cronRun struct {
	ID       int64  `json:"id"`
	Started  int64  `json:"started"`
	Finished int64  `json:"finished"` // 0: running
	Error    string `json:"error"`
	Output   string `json:"output"`
}

func migrateCronJobs(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS cron_jobs (
		id        INTEGER PRIMARY KEY AUTOINCREMENT,
		name      TEXT NOT NULL,
		service   TEXT NOT NULL,
		container TEXT NOT NULL,
		command   TEXT NOT NULL,
		cron      TEXT NOT NULL,
		timeout   INTEGER NOT NULL,
		enabled   INTEGER NOT NULL,
		next      INTEGER NOT NULL DEFAULT 0
	);
	CREATE TABLE IF NOT EXISTS cron_runs (
		id       INTEGER PRIMARY KEY AUTOINCREMENT,
		job_id   INTEGER NOT NULL,
		started  INTEGER NOT NULL,
		finished INTEGER NOT NULL DEFAULT 0,
		error    TEXT NOT NULL DEFAULT '',
		output   TEXT NOT NULL DEFAULT ''
	);
	CREATE TRIGGER IF NOT EXISTS runs_of_deleted_job AFTER DELETE ON cron_jobs
	BEGIN DELETE FROM cron_runs WHERE job_id = OLD.id; END;
	CREATE TRIGGER IF NOT EXISTS jobs_of_deleted_service AFTER DELETE ON services
	BEGIN DELETE FROM cron_jobs WHERE service = OLD.id; END;
	UPDATE cron_runs SET finished = started, error = 'interrupted: the panel was restarted' WHERE finished = 0`)
	return err
}

func (m *Manager) cronJobs() ([]cronJob, error) {
	rows, err := m.db.Query(`SELECT j.id, j.name, j.service, j.container, j.command, j.cron, j.timeout, j.enabled, j.next,
			r.id, r.started, r.finished, r.error
		FROM cron_jobs j LEFT JOIN cron_runs r ON r.id = (SELECT max(id) FROM cron_runs WHERE job_id = j.id)
		ORDER BY j.name, j.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []cronJob{}
	for rows.Next() {
		var j cronJob
		var id, started, finished sql.NullInt64
		var failed sql.NullString
		if err := rows.Scan(&j.ID, &j.Name, &j.Service, &j.Container, &j.Command, &j.Cron, &j.Timeout, &j.Enabled, &j.Next,
			&id, &started, &finished, &failed); err != nil {
			return nil, err
		}
		if id.Valid {
			j.Last = &cronRun{ID: id.Int64, Started: started.Int64, Finished: finished.Int64, Error: failed.String}
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func (m *Manager) cronRoutes(mux *http.ServeMux, a httpx.Guard) {
	// commands run as root: administrators only
	mux.HandleFunc("GET /api/cron", a.RequireAdmin(m.serveCronJobs))
	mux.HandleFunc("POST /api/cron", a.RequireAdmin(m.serveSaveCronJob))
	mux.HandleFunc("PUT /api/cron/{id}", a.RequireAdmin(m.serveSaveCronJob))
	mux.HandleFunc("DELETE /api/cron/{id}", a.RequireAdmin(m.serveDeleteCronJob))
	mux.HandleFunc("POST /api/cron/{id}/run", a.RequireAdmin(m.serveRunCronJob))
	mux.HandleFunc("GET /api/cron/{id}/runs", a.RequireAdmin(m.serveCronRuns))
}

func (m *Manager) serveCronJobs(w http.ResponseWriter, _ *http.Request) {
	all, err := m.cronJobs()
	if err != nil {
		internalError(w, err)
		return
	}
	loc, name, err := m.location()
	if err != nil {
		internalError(w, err)
		return
	}
	m.mu.Lock()
	for i := range all {
		all[i].Running = m.cronRunning[all[i].ID]
	}
	m.mu.Unlock()
	zone, _ := time.Now().In(loc).Zone()
	if name != "" {
		zone = name
	}
	httpx.WriteJSON(w, map[string]any{"timezone": name, "zone": zone, "items": all})
}

func (m *Manager) serveSaveCronJob(w http.ResponseWriter, r *http.Request) {
	var j cronJob
	// escaped in JSON, a command can take several times its size
	if !httpx.ReadJSONLimit(w, r, &j, 64*1024) {
		return
	}
	bad := func(text string) { http.Error(w, text, http.StatusBadRequest) }
	j.Name = strings.TrimSpace(j.Name)
	j.Command = strings.TrimSpace(strings.ReplaceAll(j.Command, "\r\n", "\n"))
	switch {
	case j.Name == "" || len(j.Name) > 60:
		bad("name: 1 to 60 characters")
		return
	case j.Command == "" || len(j.Command) > maxCommand || strings.ContainsRune(j.Command, 0):
		bad("command: required, at most 8 KB")
		return
	case j.Timeout < 1 || j.Timeout > maxTimeout:
		bad("time limit: from 1 to 1440 minutes")
		return
	}
	expr, err := parseCron(j.Cron)
	if err != nil {
		bad(err.Error())
		return
	}
	loc, _, err := m.location()
	if err != nil {
		internalError(w, err)
		return
	}
	next := expr.next(time.Now().In(loc))
	if next.IsZero() {
		bad("schedule: this date never comes")
		return
	}
	if j.Service == "" {
		j.Container = ""
	} else {
		s, ok, err := m.get(j.Service)
		if err != nil {
			internalError(w, err)
			return
		}
		if !ok {
			http.Error(w, "service not found", http.StatusNotFound)
			return
		}
		// empty: the main one, found at each run
		name := j.Container
		if name == "" {
			name = m.target(r.Context(), m.engine.Detect(r.Context()), s)
		}
		if !composeName.MatchString(name) {
			bad("choose the sub-service where the command runs")
			return
		}
	}
	args := []any{j.Name, j.Service, j.Container, j.Command, j.Cron, j.Timeout, j.Enabled, next.Unix()}
	var res sql.Result
	if id := r.PathValue("id"); id == "" {
		res, err = m.db.Exec(`INSERT INTO cron_jobs (name, service, container, command, cron, timeout, enabled, next)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, args...)
	} else {
		res, err = m.db.Exec(`UPDATE cron_jobs SET name = ?, service = ?, container = ?, command = ?, cron = ?, timeout = ?,
			enabled = ?, next = ? WHERE id = ?`, append(args, id)...)
	}
	if err != nil {
		internalError(w, err)
		return
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		http.Error(w, "cron job not found", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// target is the main container of a service. A Compose file without a domain has
// none: a single container is it.
func (m *Manager) target(ctx context.Context, bin string, s service) string {
	if name := mainContainer(s.Spec); name != "" {
		return name
	}
	if all := m.containers(ctx, bin)[s.ID]; len(all) == 1 {
		return all[0].Name
	}
	return ""
}

// cronJob returns the job of the address, answering if there is none.
func (m *Manager) cronJob(w http.ResponseWriter, r *http.Request) (cronJob, bool) {
	all, err := m.cronJobs()
	if err != nil {
		internalError(w, err)
		return cronJob{}, false
	}
	for _, j := range all {
		if strconv.FormatInt(j.ID, 10) == r.PathValue("id") {
			return j, true
		}
	}
	http.Error(w, "cron job not found", http.StatusNotFound)
	return cronJob{}, false
}

func (m *Manager) serveDeleteCronJob(w http.ResponseWriter, r *http.Request) {
	j, ok := m.cronJob(w, r)
	if !ok {
		return
	}
	// a running command ends by itself
	if _, err := m.db.Exec(`DELETE FROM cron_jobs WHERE id = ?`, j.ID); err != nil {
		internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (m *Manager) serveCronRuns(w http.ResponseWriter, r *http.Request) {
	j, ok := m.cronJob(w, r)
	if !ok {
		return
	}
	rows, err := m.db.Query(`SELECT id, started, finished, error, output FROM cron_runs WHERE job_id = ? ORDER BY id DESC`, j.ID)
	if err != nil {
		internalError(w, err)
		return
	}
	defer rows.Close()
	out := []cronRun{}
	for rows.Next() {
		var run cronRun
		if err := rows.Scan(&run.ID, &run.Started, &run.Finished, &run.Error, &run.Output); err != nil {
			internalError(w, err)
			return
		}
		out = append(out, run)
	}
	if err := rows.Err(); err != nil {
		internalError(w, err)
		return
	}
	httpx.WriteJSON(w, out)
}

func (m *Manager) serveRunCronJob(w http.ResponseWriter, r *http.Request) {
	var body struct{}
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	j, ok := m.cronJob(w, r)
	if !ok {
		return
	}
	if err := m.startCronJob(r.Context(), j, true); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// startCronJob runs a job in the background, never twice at the same time.
func (m *Manager) startCronJob(ctx context.Context, j cronJob, manual bool) error {
	if !m.engine.Supported {
		return errors.New("cron jobs run only on Linux")
	}
	bin := ""
	if j.Service != "" {
		if bin = m.engine.Detect(ctx); bin == "" {
			return errors.New("no container engine available")
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cronRunning[j.ID] {
		return fmt.Errorf("%w: this job is still running", errBusy)
	}
	if j.Service != "" && m.busy[j.Service] {
		return fmt.Errorf("%w on %s", errBusy, j.Service)
	}
	res, err := m.db.Exec(`INSERT INTO cron_runs (job_id, started) VALUES (?, ?)`, j.ID, time.Now().Unix())
	if err != nil {
		return err
	}
	run, err := res.LastInsertId()
	if err != nil {
		return err
	}
	m.cronRunning[j.ID] = true
	m.jobs.Add(1)
	go func() {
		defer m.jobs.Done()
		limit := time.Duration(j.Timeout) * time.Minute
		// after the limit of the command itself
		ctx, cancel := context.WithTimeout(context.Background(), limit+30*time.Second)
		defer cancel()
		var out engine.LogBuffer
		err := m.execCronJob(ctx, &out, bin, j)
		// successes of a schedule would flood the list: only the one after a failure
		if err != nil || manual || j.Last != nil && j.Last.Error != "" {
			m.notify("Cron job "+j.Name, "/cron", err)
		}
		failed := ""
		if err != nil {
			failed = err.Error()
		}
		if _, err := m.db.Exec(`UPDATE cron_runs SET finished = ?, error = ?, output = ? WHERE id = ?`,
			time.Now().Unix(), failed, out.String(), run); err != nil {
			log.Println("cron:", err)
		}
		if _, err := m.db.Exec(`DELETE FROM cron_runs WHERE job_id = ?1 AND id NOT IN
			(SELECT id FROM cron_runs WHERE job_id = ?1 ORDER BY id DESC LIMIT ?2)`, j.ID, keptRuns); err != nil {
			log.Println("cron:", err)
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		delete(m.cronRunning, j.ID)
	}()
	return nil
}

func (m *Manager) execCronJob(ctx context.Context, out io.Writer, bin string, j cronJob) error {
	if j.Service != "" {
		if j.Container == "" {
			s, _, err := m.get(j.Service)
			if err != nil {
				return err
			}
			if j.Container = m.target(ctx, bin, s); j.Container == "" {
				return errors.New("the service has no main container: choose a sub-service")
			}
		}
		return m.compose(ctx, out, bin, j.Service, "exec", "-T", j.Container, "sh", "-c", j.Command)
	}
	// timeout also stops the processes started by the command
	err := m.engine.Run(ctx, out, "timeout", "--kill-after=10", strconv.Itoa(j.Timeout*60), "sh", "-c", j.Command)
	if err != nil && strings.HasSuffix(err.Error(), "exit status 124") {
		return fmt.Errorf("stopped after the time limit of %d minutes", j.Timeout)
	}
	return err
}

// runDueCronJobs starts the jobs whose time has come and plans their next run.
func (m *Manager) runDueCronJobs(ctx context.Context, now time.Time) error {
	all, err := m.cronJobs()
	if err != nil {
		return err
	}
	loc, _, err := m.location()
	if err != nil {
		return err
	}
	for _, j := range all {
		if !j.Enabled || j.Next > now.Unix() {
			continue
		}
		expr, err := parseCron(j.Cron)
		if err != nil {
			continue
		}
		if j.Next != 0 && now.Sub(time.Unix(j.Next, 0)) <= lateRun {
			if err := m.startCronJob(ctx, j, false); err != nil {
				m.notify("Cron job "+j.Name, "/cron", fmt.Errorf("not started: %w", err))
				// shown as a failed run
				if _, e := m.db.Exec(`INSERT INTO cron_runs (job_id, started, finished, error) VALUES (?, ?, ?, ?)`,
					j.ID, now.Unix(), now.Unix(), "not started: "+err.Error()); e != nil {
					return e
				}
			}
		}
		if _, err := m.db.Exec(`UPDATE cron_jobs SET next = ? WHERE id = ?`, expr.next(now.In(loc)).Unix(), j.ID); err != nil {
			return err
		}
	}
	return nil
}
