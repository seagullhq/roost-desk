package services

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"roost-desk/internal/httpx"
)

// Schedules create snapshots and backups by themselves, in the time zone of the panel.

const maxKeep = 1000

type schedule struct {
	ID      int64  `json:"id"`
	Kind    string `json:"kind"`
	Service string `json:"service"` // of a snapshot
	Cron    string `json:"cron"`
	Keep    int    `json:"keep"` // archives of this schedule to keep; 0: all
	Enabled bool   `json:"enabled"`
	// of the archives: zstd, gzip or none
	Compression string `json:"compression"`
	Next        int64  `json:"next"`    // unix time; 0: not computed yet
	LastRun     int64  `json:"lastRun"` // 0: never
	Error       string `json:"error"`   // of the last run
}

func migrateSchedules(db *sql.DB) error {
	// AUTOINCREMENT: a new schedule must not remove the archives of a deleted one
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS schedules (
		id       INTEGER PRIMARY KEY AUTOINCREMENT,
		kind     TEXT NOT NULL,
		service  TEXT NOT NULL,
		cron     TEXT NOT NULL,
		keep     INTEGER NOT NULL,
		enabled  INTEGER NOT NULL,
		next     INTEGER NOT NULL DEFAULT 0,
		last_run INTEGER NOT NULL DEFAULT 0,
		error    TEXT NOT NULL DEFAULT '',
		compression TEXT NOT NULL DEFAULT 'zstd'
	);
	CREATE TRIGGER IF NOT EXISTS schedules_of_deleted_service AFTER DELETE ON services
	BEGIN DELETE FROM schedules WHERE kind = 'snapshot' AND service = OLD.id; END`)
	return err
}

func (m *Manager) schedules() ([]schedule, error) {
	rows, err := m.db.Query(`SELECT id, kind, service, cron, keep, enabled, next, last_run, error, compression FROM schedules ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []schedule{}
	for rows.Next() {
		var s schedule
		if err := rows.Scan(&s.ID, &s.Kind, &s.Service, &s.Cron, &s.Keep, &s.Enabled, &s.Next, &s.LastRun, &s.Error, &s.Compression); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (m *Manager) scheduleRoutes(mux *http.ServeMux, a httpx.Guard) {
	mux.HandleFunc("GET /api/schedules", a.RequireAdmin(m.serveSchedules))
	mux.HandleFunc("POST /api/schedules", a.RequireAdmin(m.serveSaveSchedule))
	mux.HandleFunc("PUT /api/schedules/{id}", a.RequireAdmin(m.serveSaveSchedule))
	mux.HandleFunc("DELETE /api/schedules/{id}", a.RequireAdmin(m.serveDeleteSchedule))
}

func (m *Manager) serveSchedules(w http.ResponseWriter, _ *http.Request) {
	all, err := m.schedules()
	if err != nil {
		internalError(w, err)
		return
	}
	loc, name, err := m.location()
	if err != nil {
		internalError(w, err)
		return
	}
	zone, offset := time.Now().In(loc).Zone()
	httpx.WriteJSON(w, map[string]any{"timezone": name, "zone": zone, "offset": offset, "items": all})
}

// serveSaveSchedule creates a schedule, or changes the one of the address.
func (m *Manager) serveSaveSchedule(w http.ResponseWriter, r *http.Request) {
	var s schedule
	if !httpx.ReadJSON(w, r, &s) {
		return
	}
	expr, err := parseCron(s.Cron)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	loc, _, err := m.location()
	if err != nil {
		internalError(w, err)
		return
	}
	next := expr.next(time.Now().In(loc))
	if next.IsZero() {
		http.Error(w, "schedule: this date never comes", http.StatusBadRequest)
		return
	}
	if s.Compression, err = compression(s.Compression); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if s.Keep < 0 || s.Keep > maxKeep {
		http.Error(w, "copies to keep: from 0 (all) to 1000", http.StatusBadRequest)
		return
	}
	switch s.Kind {
	case kindBackup:
		s.Service = ""
	case kindSnapshot:
		if _, ok, err := m.get(s.Service); err != nil {
			internalError(w, err)
			return
		} else if !ok {
			http.Error(w, "service not found", http.StatusNotFound)
			return
		}
	default:
		http.Error(w, "choose a snapshot or a backup", http.StatusBadRequest)
		return
	}
	args := []any{s.Kind, s.Service, s.Cron, s.Keep, s.Enabled, next.Unix(), s.Compression}
	var res sql.Result
	if id := r.PathValue("id"); id == "" {
		res, err = m.db.Exec(`INSERT INTO schedules (kind, service, cron, keep, enabled, next, compression) VALUES (?, ?, ?, ?, ?, ?, ?)`, args...)
	} else {
		// kind and service stay: the archives already made belong to them
		res, err = m.db.Exec(`UPDATE schedules SET cron = ?3, keep = ?4, enabled = ?5, next = ?6, compression = ?7
			WHERE id = ?8 AND kind = ?1 AND service = ?2`, append(args, id)...)
	}
	if err != nil {
		internalError(w, err)
		return
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		http.Error(w, "schedule not found", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (m *Manager) serveDeleteSchedule(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "schedule not found", http.StatusNotFound)
		return
	}
	// its archives stay
	if _, err := m.db.Exec(`DELETE FROM schedules WHERE id = ?`, id); err != nil {
		internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// RunSchedules starts the due schedules and cron jobs until the context ends.
func (m *Manager) RunSchedules(ctx context.Context) {
	// apart: a slow answer of the web server must not delay the schedules
	go m.watchCertificates(ctx)
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	for {
		if err := m.runDue(ctx, time.Now()); err != nil {
			log.Println("schedules:", err)
		}
		if err := m.runDueCronJobs(ctx, time.Now()); err != nil {
			log.Println("cron:", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// runDue starts at most one due schedule: only one backup operation runs at a time,
// the others wait. Runs missed while the panel was off happen once.
func (m *Manager) runDue(ctx context.Context, now time.Time) error {
	all, err := m.schedules()
	if err != nil {
		return err
	}
	loc, _, err := m.location()
	if err != nil {
		return err
	}
	// the longest waiting first
	slices.SortStableFunc(all, func(a, b schedule) int { return int(a.Next - b.Next) })
	for _, s := range all {
		if !s.Enabled || s.Next > now.Unix() {
			continue
		}
		expr, err := parseCron(s.Cron)
		if err != nil {
			continue
		}
		following := expr.next(now.In(loc)).Unix()
		// restored from a backup, or the time zone changed: only planned
		if s.Next == 0 {
			if _, err := m.db.Exec(`UPDATE schedules SET next = ? WHERE id = ?`, following, s.ID); err != nil {
				return err
			}
			continue
		}
		services, err := m.list()
		if err != nil {
			return err
		}
		if s.Kind == kindSnapshot {
			services = slices.DeleteFunc(services, func(x service) bool { return x.ID != s.Service })
			if len(services) == 0 {
				continue
			}
		}
		var ids []string
		for _, x := range services {
			ids = append(ids, x.ID)
		}
		label := "Scheduled backup"
		if s.Kind == kindSnapshot {
			label = "Scheduled snapshot of " + s.Service
		}
		bin := m.engine.Detect(ctx)
		err = m.launch(label, ids, func(ctx context.Context) error {
			var err error
			if bin == "" && len(services) > 0 {
				err = errors.New("no container engine available")
			} else if err = m.save(ctx, bin, s.Kind, s.Compression, s.ID, services); err == nil {
				// only after a new copy: failures never remove the old ones
				err = m.prune(s)
			}
			failed := ""
			if err != nil {
				failed = err.Error()
			}
			_, e := m.db.Exec(`UPDATE schedules SET error = ? WHERE id = ?`, failed, s.ID)
			return errors.Join(err, e)
		})
		if errors.Is(err, errBusy) {
			continue // tried again at the next tick
		}
		if err != nil {
			return err
		}
		_, err = m.db.Exec(`UPDATE schedules SET next = ?, last_run = ? WHERE id = ?`, following, now.Unix(), s.ID)
		return err
	}
	return nil
}

// prune removes the oldest archives of a schedule beyond those to keep. Archives
// made by hand or uploaded are never removed.
func (m *Manager) prune(s schedule) error {
	if s.Keep == 0 {
		return nil
	}
	entries, err := os.ReadDir(m.backupDir())
	if err != nil {
		return err
	}
	var own []manifest
	for _, e := range entries {
		if b, err := m.readManifest(e.Name()); err == nil && b.Schedule == s.ID && b.Kind == s.Kind {
			own = append(own, b)
		}
	}
	slices.SortFunc(own, func(a, b manifest) int { return b.Created.Compare(a.Created) })
	for _, b := range own[min(s.Keep, len(own)):] {
		if err := os.RemoveAll(filepath.Join(m.backupDir(), b.ID)); err != nil {
			return err
		}
	}
	return nil
}
