package services

import (
	"database/sql"
	"net/http"
)

// Pins are the services and projects a user wants on their dashboard. They are
// only a preference: pinning never touches containers.

func migratePins(db *sql.DB) error {
	// the rowid grows with each pin: it is the order on the dashboard.
	// The triggers keep a new service or user with an old name from inheriting pins.
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS pins (
		user       TEXT NOT NULL,
		service_id TEXT NOT NULL,
		UNIQUE (user, service_id)
	);
	CREATE TABLE IF NOT EXISTS project_pins (
		user       TEXT NOT NULL,
		project_id INTEGER NOT NULL,
		UNIQUE (user, project_id)
	);
	CREATE TRIGGER IF NOT EXISTS pins_of_deleted_service AFTER DELETE ON services
	BEGIN DELETE FROM pins WHERE service_id = OLD.id; END;
	CREATE TRIGGER IF NOT EXISTS pins_of_deleted_project AFTER DELETE ON projects
	BEGIN DELETE FROM project_pins WHERE project_id = OLD.id; END`)
	if err != nil {
		return err
	}
	// the users table belongs to auth, which opens the database first
	var users int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'users'`).Scan(&users); err != nil || users == 0 {
		return err
	}
	_, err = db.Exec(`CREATE TRIGGER IF NOT EXISTS pins_of_deleted_user AFTER DELETE ON users
	BEGIN
		DELETE FROM pins WHERE user = OLD.name;
		DELETE FROM project_pins WHERE user = OLD.name;
	END`)
	return err
}

// pinKind is what can be pinned. The queries take the user, then the id.
type pinKind struct{ list, exists, add, remove, missing string }

var servicePins = pinKind{
	list:   `SELECT service_id, rowid FROM pins WHERE user = ?`,
	exists: `SELECT count(*) FROM services WHERE id = ?`,
	// selected from the table: something deleted meanwhile gets no pin
	add:     `INSERT OR IGNORE INTO pins (user, service_id) SELECT ?, id FROM services WHERE id = ?`,
	remove:  `DELETE FROM pins WHERE user = ? AND service_id = ?`,
	missing: "service not found",
}

var projectPins = pinKind{
	list:    `SELECT project_id, rowid FROM project_pins WHERE user = ?`,
	exists:  `SELECT count(*) FROM projects WHERE id = ?`,
	add:     `INSERT OR IGNORE INTO project_pins (user, project_id) SELECT ?, id FROM projects WHERE id = ?`,
	remove:  `DELETE FROM project_pins WHERE user = ? AND project_id = ?`,
	missing: "category not found",
}

// pins returns what a user pinned, by id as text, with the order.
func (m *Manager) pins(kind pinKind, user string) (map[string]int64, error) {
	rows, err := m.db.Query(kind.list, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var id string
		var order int64
		if err := rows.Scan(&id, &order); err != nil {
			return nil, err
		}
		out[id] = order
	}
	return out, rows.Err()
}

// servePin is idempotent: pinning again keeps the position.
func (m *Manager) servePin(kind pinKind) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		var found int
		if err := m.db.QueryRow(kind.exists, id).Scan(&found); err != nil {
			internalError(w, err)
			return
		}
		if found == 0 {
			http.Error(w, kind.missing, http.StatusNotFound)
			return
		}
		if _, err := m.db.Exec(kind.add, m.user(r), id); err != nil {
			internalError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (m *Manager) serveUnpin(kind pinKind) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, err := m.db.Exec(kind.remove, m.user(r), r.PathValue("id")); err != nil {
			internalError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
