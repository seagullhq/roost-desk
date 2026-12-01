package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"
)

// Server-side sessions, following https://auth.pilcrowonpaper.com/sessions.
// The token is "<id>.<secret>": the id finds the row, the secret proves ownership.
// Only the SHA-256 of the secret is stored, so a copy of the database opens no session.
// A fast hash is enough because the secret is random and 32 bytes long.

const (
	sessionCookie  = "roost_session"
	sessionTTL     = 12 * time.Hour  // maximum length, however active
	sessionIdle    = time.Hour       // closed after this long without requests
	sessionRefresh = 5 * time.Minute // last activity is written at most this often
)

const sessionSchema = `CREATE TABLE IF NOT EXISTS sessions (
	id          TEXT PRIMARY KEY,
	user        TEXT NOT NULL,
	secret_hash BLOB NOT NULL,
	created_at  INTEGER NOT NULL,
	seen_at     INTEGER NOT NULL
)`

type session struct {
	id, user      string
	created, seen time.Time
}

func (s session) expired(now time.Time) bool {
	return now.Sub(s.created) >= sessionTTL || now.Sub(s.seen) >= sessionIdle
}

// createSession stores a new session and returns its token. Expired rows are removed.
func (s *Store) createSession(name string, now time.Time) (string, error) {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE created_at <= ? OR seen_at <= ?`,
		now.Add(-sessionTTL).Unix(), now.Add(-sessionIdle).Unix())
	if err != nil {
		return "", err
	}
	id := rand.Text()
	secret := make([]byte, 32)
	rand.Read(secret)
	hash := sha256.Sum256(secret)
	_, err = s.db.Exec(`INSERT INTO sessions (id, user, secret_hash, created_at, seen_at) VALUES (?, ?, ?, ?, ?)`,
		id, name, hash[:], now.Unix(), now.Unix())
	if err != nil {
		return "", err
	}
	return id + "." + base64.RawURLEncoding.EncodeToString(secret), nil
}

// validateSession returns the live session of a token.
func (s *Store) validateSession(token string, now time.Time) (session, bool, error) {
	id, encoded, found := strings.Cut(token, ".")
	secret, err := base64.RawURLEncoding.DecodeString(encoded)
	if !found || err != nil {
		return session{}, false, nil
	}
	out := session{id: id}
	var want []byte
	var created, seen int64
	err = s.db.QueryRow(`SELECT user, secret_hash, created_at, seen_at FROM sessions WHERE id = ?`, id).
		Scan(&out.user, &want, &created, &seen)
	if errors.Is(err, sql.ErrNoRows) {
		return session{}, false, nil
	}
	if err != nil {
		return session{}, false, err
	}
	got := sha256.Sum256(secret)
	if subtle.ConstantTimeCompare(got[:], want) != 1 {
		return session{}, false, nil
	}
	out.created, out.seen = time.Unix(created, 0), time.Unix(seen, 0)
	if out.expired(now) {
		return session{}, false, s.deleteSession(id)
	}
	if now.Sub(out.seen) >= sessionRefresh {
		out.seen = now
		if _, err := s.db.Exec(`UPDATE sessions SET seen_at = ? WHERE id = ?`, now.Unix(), id); err != nil {
			return session{}, false, err
		}
	}
	return out, true, nil
}

func (s *Store) deleteSession(id string) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE id = ?`, id)
	return err
}

// deleteUserSessions closes the sessions of a user, except the one with id keep.
func (s *Store) deleteUserSessions(name, keep string) error {
	_, err := s.db.Exec(`DELETE FROM sessions WHERE user = ? AND id <> ?`, name, keep)
	return err
}

// session returns the session of the request cookie.
func (a *Auth) session(r *http.Request) (session, bool) {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return session{}, false
	}
	s, ok, err := a.store.validateSession(c.Value, a.now())
	if err != nil {
		log.Println("sessions:", err)
		return session{}, false
	}
	return s, ok
}

// startSession is called after every authentication: it always issues a new token,
// closing the one the browser had.
func (a *Auth) startSession(w http.ResponseWriter, r *http.Request, name string) error {
	if old, ok := a.session(r); ok {
		if err := a.store.deleteSession(old.id); err != nil {
			return err
		}
	}
	token, err := a.store.createSession(name, a.now())
	if err != nil {
		return err
	}
	// Secure only over HTTPS (direct or behind a proxy): on plain HTTP the browser would drop it
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/api", MaxAge: int(sessionTTL.Seconds()),
		HttpOnly: true, SameSite: http.SameSiteStrictMode,
		Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
	})
	return nil
}

func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Path: "/api", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
}

// logout closes this session on the server, not just in the browser.
func (a *Auth) logout(w http.ResponseWriter, r *http.Request) {
	if s, ok := a.session(r); ok {
		if err := a.store.deleteSession(s.id); err != nil {
			userError(w, err)
			return
		}
	}
	clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

// logoutAll closes every session of the caller, this one included.
func (a *Auth) logoutAll(w http.ResponseWriter, r *http.Request) {
	a.changeMu.Lock()
	defer a.changeMu.Unlock()
	s, ok := a.session(r)
	if !ok {
		http.Error(w, "login required", http.StatusUnauthorized)
		return
	}
	if err := a.store.deleteUserSessions(s.user, ""); err != nil {
		userError(w, err)
		return
	}
	log.Printf("auth: %q signed out everywhere from %s", s.user, clientAddr(r))
	clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}
