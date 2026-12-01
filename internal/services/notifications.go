package services

import (
	"database/sql"
	"log"
	"net/http"
	"time"

	"roost-desk/internal/httpx"
)

// Notifications are the outcomes of the operations of the panel. Everyone who sees
// them reads them separately.

const keptNotifications = 200

type notification struct {
	ID     int64  `json:"id"`
	Time   int64  `json:"time"`
	OK     bool   `json:"ok"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Link   string `json:"link"` // page of the panel
}

func migrateNotifications(db *sql.DB) error {
	// AUTOINCREMENT: ids after a clear must still be newer than the read ones
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS notifications (
		id     INTEGER PRIMARY KEY AUTOINCREMENT,
		time   INTEGER NOT NULL,
		ok     INTEGER NOT NULL,
		title  TEXT NOT NULL,
		detail TEXT NOT NULL,
		link   TEXT NOT NULL
	);
	CREATE TABLE IF NOT EXISTS notification_reads (
		user    TEXT PRIMARY KEY,
		last_id INTEGER NOT NULL
	)`)
	return err
}

// notify records the outcome of an operation; err nil means success. A failure to
// record it must not change the operation, so it is only logged.
func (m *Manager) notify(title, link string, err error) {
	detail := ""
	if err != nil {
		title, detail = title+" failed", err.Error()
		if len(detail) > 1000 {
			detail = detail[:1000] + "…"
		}
	} else {
		title += " succeeded"
	}
	_, e := m.db.Exec(`INSERT INTO notifications (time, ok, title, detail, link) VALUES (?, ?, ?, ?, ?)`,
		time.Now().Unix(), err == nil, title, detail, link)
	if e == nil {
		_, e = m.db.Exec(`DELETE FROM notifications WHERE id NOT IN (SELECT id FROM notifications ORDER BY id DESC LIMIT ?)`, keptNotifications)
	}
	if e != nil {
		log.Println("notifications:", e)
	}
	if err != nil {
		m.alert(title, detail)
	}
}

func (m *Manager) notificationRoutes(mux *http.ServeMux, a httpx.Guard) {
	// errors can hold details of the services: administrators only
	mux.HandleFunc("GET /api/notifications", a.RequireAdmin(m.serveNotifications))
	mux.HandleFunc("POST /api/notifications/read", a.RequireAdmin(m.serveReadNotifications))
	mux.HandleFunc("DELETE /api/notifications", a.RequireAdmin(m.serveClearNotifications))
}

func (m *Manager) serveNotifications(w http.ResponseWriter, r *http.Request) {
	var unread int
	if err := m.db.QueryRow(`SELECT count(*) FROM notifications WHERE id >
		COALESCE((SELECT last_id FROM notification_reads WHERE user = ?), 0)`, m.user(r)).Scan(&unread); err != nil {
		internalError(w, err)
		return
	}
	rows, err := m.db.Query(`SELECT id, time, ok, title, detail, link FROM notifications ORDER BY id DESC`)
	if err != nil {
		internalError(w, err)
		return
	}
	defer rows.Close()
	items := []notification{}
	for rows.Next() {
		var n notification
		if err := rows.Scan(&n.ID, &n.Time, &n.OK, &n.Title, &n.Detail, &n.Link); err != nil {
			internalError(w, err)
			return
		}
		items = append(items, n)
	}
	if err := rows.Err(); err != nil {
		internalError(w, err)
		return
	}
	httpx.WriteJSON(w, map[string]any{"unread": unread, "items": items})
}

// serveReadNotifications marks as read up to the newest one the user has seen.
func (m *Manager) serveReadNotifications(w http.ResponseWriter, r *http.Request) {
	var body struct {
		UpTo int64 `json:"upTo"`
	}
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	if _, err := m.db.Exec(`INSERT INTO notification_reads (user, last_id) VALUES (?, ?)
		ON CONFLICT (user) DO UPDATE SET last_id = max(last_id, excluded.last_id)`, m.user(r), body.UpTo); err != nil {
		internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (m *Manager) serveClearNotifications(w http.ResponseWriter, r *http.Request) {
	var body struct{}
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	if _, err := m.db.Exec(`DELETE FROM notifications`); err != nil {
		internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
