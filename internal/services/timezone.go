package services

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"time"

	"roost-desk/internal/httpx"
)

// The time zone of the panel is the one of the schedules. It doesn't change the
// clock of the server.

type timezoneSettings struct {
	Timezone string `json:"timezone"` // IANA name; empty: the one of the server
}

// Timezone is the name of the zone chosen for the panel; empty: none.
func (m *Manager) Timezone() string {
	_, name, err := m.location()
	if err != nil {
		log.Println("timezone:", err)
	}
	return name
}

// location returns the zone of the panel, and its name if one was chosen.
func (m *Manager) location() (*time.Location, string, error) {
	var name string
	err := m.db.QueryRow(`SELECT value FROM settings WHERE name = 'timezone'`).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) || err == nil && name == "" {
		return time.Local, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		// restored from elsewhere: schedules must keep running
		log.Println("timezone:", err)
		return time.Local, "", nil
	}
	return loc, name, nil
}

func (m *Manager) serveTimezone(w http.ResponseWriter, _ *http.Request) {
	_, name, err := m.location()
	if err != nil {
		internalError(w, err)
		return
	}
	httpx.WriteJSON(w, timezoneSettings{name})
}

func (m *Manager) serveSetTimezone(w http.ResponseWriter, r *http.Request) {
	var body timezoneSettings
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	if body.Timezone != "" {
		// "Local" is accepted by Go but is not a zone
		if _, err := time.LoadLocation(body.Timezone); err != nil || body.Timezone == "Local" {
			http.Error(w, "unknown time zone", http.StatusBadRequest)
			return
		}
	}
	tx, err := m.db.Begin()
	if err != nil {
		internalError(w, err)
		return
	}
	defer tx.Rollback()
	_, err = tx.Exec(`INSERT INTO settings (name, value) VALUES ('timezone', ?)
		ON CONFLICT (name) DO UPDATE SET value = excluded.value`, body.Timezone)
	if err == nil {
		// the next runs are computed again, in the new zone
		_, err = tx.Exec(`UPDATE schedules SET next = 0; UPDATE cron_jobs SET next = 0`)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
