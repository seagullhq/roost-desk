package services

import (
	"database/sql"
	"errors"
	"net/http"

	"roost-desk/internal/httpx"
)

// maxLimitMB keeps the limit in bytes far from overflowing: 1 TB.
const maxLimitMB = 1 << 20

type uploadSettings struct {
	MaxMB int64 `json:"maxMb"` // 0: no limit
}

func migrateSettings(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS settings (name TEXT PRIMARY KEY, value INTEGER NOT NULL)`)
	return err
}

// uploadLimit returns the largest upload accepted, in MB; 0 if there is no limit.
func (m *Manager) uploadLimit() (mb int64, err error) {
	err = m.db.QueryRow(`SELECT value FROM settings WHERE name = 'upload_max_mb'`).Scan(&mb)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return mb, err
}

func (m *Manager) serveUploadLimit(w http.ResponseWriter, r *http.Request) {
	mb, err := m.uploadLimit()
	if err != nil {
		internalError(w, err)
		return
	}
	httpx.WriteJSON(w, uploadSettings{mb})
}

func (m *Manager) serveSetUploadLimit(w http.ResponseWriter, r *http.Request) {
	var body uploadSettings
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	if body.MaxMB < 0 || body.MaxMB > maxLimitMB {
		http.Error(w, "upload size: from 0 (no limit) to 1048576 MB", http.StatusBadRequest)
		return
	}
	if _, err := m.db.Exec(`INSERT INTO settings (name, value) VALUES ('upload_max_mb', ?)
		ON CONFLICT (name) DO UPDATE SET value = excluded.value`, body.MaxMB); err != nil {
		internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
