package services

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"roost-desk/internal/httpx"
)

// Projects, shown to users as categories, are folders of services: one level, only a label. A service is in at most
// one (project_id 0: ungrouped). Moving or renaming never touches containers.

type project struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Pinned int64  `json:"pinned,omitempty"` // order of the pin of the current user
}

// querier is a database or a transaction.
type querier interface {
	Exec(string, ...any) (sql.Result, error)
	QueryRow(string, ...any) *sql.Row
}

// ungrouped reports the names that mean "no project": "Default" was the old default.
func ungrouped(name string) bool {
	return name == "" || strings.EqualFold(name, "Default") || strings.EqualFold(name, "Ungrouped") || strings.EqualFold(name, "Uncategorized")
}

func projectName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if ungrouped(name) || len(name) > 60 || !utf8.ValidString(name) || strings.ContainsFunc(name, unicode.IsControl) {
		return "", errors.New(`category name: 1 to 60 characters, other than "Default", "Ungrouped" and "Uncategorized"`)
	}
	return name, nil
}

// findProject returns the id of the project with this name, ignoring case; 0 if none.
func findProject(q querier, name string) (id int64, err error) {
	rows := q.QueryRow(`SELECT id FROM projects WHERE name = ? COLLATE NOCASE`, name)
	if err = rows.Scan(&id); errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

// ensureProject returns the id of the named project, creating it if needed.
func ensureProject(q querier, name string) (int64, error) {
	if ungrouped(name) {
		return 0, nil
	}
	if id, err := findProject(q, name); err != nil || id != 0 {
		return id, err
	}
	res, err := q.Exec(`INSERT INTO projects (name) VALUES (?)`, name)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// migrateProjects creates the projects. Services of earlier versions only had a
// project name inside their configuration: each name becomes a project, once.
func migrateProjects(db *sql.DB) error {
	// AUTOINCREMENT: the id of a deleted project is never given to another one
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS projects (
		id   INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE COLLATE NOCASE
	)`); err != nil {
		return err
	}
	var done int
	if err := db.QueryRow(`SELECT count(*) FROM pragma_table_info('services') WHERE name = 'project_id'`).Scan(&done); err != nil || done > 0 {
		return err
	}
	// all or nothing. Inside, only tx: the database has a single connection
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`ALTER TABLE services ADD COLUMN project_id INTEGER NOT NULL DEFAULT 0`); err != nil {
		return err
	}
	rows, err := tx.Query(`SELECT id, spec FROM services ORDER BY id`)
	if err != nil {
		return err
	}
	names := map[string]string{}
	var ids []string
	for rows.Next() {
		var id, encoded string
		var spec serviceSpec
		if err := errors.Join(rows.Scan(&id, &encoded), json.Unmarshal([]byte(encoded), &spec)); err != nil {
			rows.Close()
			return err
		}
		ids, names[id] = append(ids, id), strings.TrimSpace(spec.Project)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	for _, id := range ids {
		// old names are kept as they are: stricter rules apply to new ones only
		projectID, err := ensureProject(tx, names[id])
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE services SET project_id = ? WHERE id = ?`, projectID, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (m *Manager) serveProjects(w http.ResponseWriter, r *http.Request) {
	// before the query below: the database has a single connection
	pins, err := m.pins(projectPins, m.user(r))
	if err != nil {
		internalError(w, err)
		return
	}
	rows, err := m.db.Query(`SELECT id, name FROM projects ORDER BY name COLLATE NOCASE`)
	if err != nil {
		internalError(w, err)
		return
	}
	defer rows.Close()
	out := []project{}
	for rows.Next() {
		var p project
		if err := rows.Scan(&p.ID, &p.Name); err != nil {
			internalError(w, err)
			return
		}
		p.Pinned = pins[strconv.FormatInt(p.ID, 10)]
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		internalError(w, err)
		return
	}
	httpx.WriteJSON(w, out)
}

// readProjectName reads and checks the {"name"} of a request.
func readProjectName(w http.ResponseWriter, r *http.Request) (string, bool) {
	var body struct{ Name string }
	if !httpx.ReadJSON(w, r, &body) {
		return "", false
	}
	name, err := projectName(body.Name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return "", false
	}
	return name, true
}

func pathProject(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "category not found", http.StatusNotFound)
		return 0, false
	}
	return id, true
}

func (m *Manager) serveCreateProject(w http.ResponseWriter, r *http.Request) {
	name, ok := readProjectName(w, r)
	if !ok {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if found, err := findProject(m.db, name); err != nil {
		internalError(w, err)
		return
	} else if found != 0 {
		http.Error(w, "a category with this name already exists", http.StatusConflict)
		return
	}
	id, err := ensureProject(m.db, name)
	if err != nil {
		internalError(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(project{ID: id, Name: name})
}

func (m *Manager) serveRenameProject(w http.ResponseWriter, r *http.Request) {
	id, ok := pathProject(w, r)
	if !ok {
		return
	}
	name, ok := readProjectName(w, r)
	if !ok {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	// its own name is allowed: only the case may change
	if found, err := findProject(m.db, name); err != nil {
		internalError(w, err)
		return
	} else if found != 0 && found != id {
		http.Error(w, "a category with this name already exists", http.StatusConflict)
		return
	}
	changed(w, "category not found")(m.db.Exec(`UPDATE projects SET name = ? WHERE id = ?`, name, id))
}

// serveDeleteProject removes the folder only: its services become ungrouped.
func (m *Manager) serveDeleteProject(w http.ResponseWriter, r *http.Request) {
	id, ok := pathProject(w, r)
	if !ok {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	tx, err := m.db.Begin()
	if err != nil {
		internalError(w, err)
		return
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE services SET project_id = 0 WHERE project_id = ?`, id); err != nil {
		internalError(w, err)
		return
	}
	res, err := tx.Exec(`DELETE FROM projects WHERE id = ?`, id)
	if err == nil {
		err = tx.Commit()
	}
	changed(w, "category not found")(res, err)
}

// serveMove changes the project of a service. It is allowed while the service is
// busy: running operations never write this column.
func (m *Manager) serveMove(w http.ResponseWriter, r *http.Request) {
	var body struct{ ProjectID *int64 }
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	if body.ProjectID == nil {
		http.Error(w, "choose a category", http.StatusBadRequest)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if *body.ProjectID != 0 {
		var n int
		if err := m.db.QueryRow(`SELECT count(*) FROM projects WHERE id = ?`, *body.ProjectID).Scan(&n); err != nil {
			internalError(w, err)
			return
		}
		if n == 0 {
			http.Error(w, "this category doesn't exist", http.StatusBadRequest)
			return
		}
	}
	changed(w, "service not found")(m.db.Exec(`UPDATE services SET project_id = ? WHERE id = ?`, *body.ProjectID, r.PathValue("id")))
}

// changed answers 204, or 404 with missing if the statement changed no row.
func changed(w http.ResponseWriter, missing string) func(sql.Result, error) {
	return func(res sql.Result, err error) {
		if err != nil {
			internalError(w, err)
			return
		}
		if n, err := res.RowsAffected(); err != nil {
			internalError(w, err)
		} else if n == 0 {
			http.Error(w, missing, http.StatusNotFound)
		} else {
			w.WriteHeader(http.StatusNoContent)
		}
	}
}
