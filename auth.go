package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log"
	"mime"
	"net/http"
	"sync"
	"time"
)

const (
	sessionCookie = "roost_session"
	sessionTTL    = 12 * time.Hour
)

type session struct {
	user    string
	expires time.Time
}

// auth keeps sessions in memory: a restart logs everyone out.
type auth struct {
	store      *store
	setupToken string        // required to create the first user; empty once users exist
	failDelay  time.Duration // wait after a wrong password

	// serializes password checks (so failDelay limits guessing) and user changes
	changeMu sync.Mutex
	mu       sync.Mutex
	sessions map[string]session // by token
}

func newAuth(s *store) (*auth, error) {
	a := &auth{store: s, failDelay: time.Second, sessions: map[string]session{}}
	n, err := s.count()
	if err != nil {
		return nil, err
	}
	if n == 0 {
		a.setupToken = rand.Text()
	}
	return a, nil
}

func (a *auth) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/session", a.state)
	mux.HandleFunc("POST /api/setup", a.setup)
	mux.HandleFunc("POST /api/login", a.login)
	mux.HandleFunc("POST /api/logout", a.logout)
	mux.HandleFunc("POST /api/password", a.require(a.changePassword))
	mux.HandleFunc("GET /api/users", a.requireAdmin(a.listUsers))
	mux.HandleFunc("POST /api/users", a.requireAdmin(a.createUser))
	mux.HandleFunc("DELETE /api/users/{name}", a.requireAdmin(a.deleteUser))
}

// readJSON accepts only JSON bodies: a cross-site form can't send this content type.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	return readJSONLimit(w, r, v, 4096)
}

func readJSONLimit(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	if ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); ct != "application/json" {
		http.Error(w, "expected application/json", http.StatusUnsupportedMediaType)
		return false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit)).Decode(v); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return false
	}
	return true
}

func userError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errUserName), errors.Is(err, errPassword), errors.Is(err, errRole):
		http.Error(w, err.Error(), http.StatusBadRequest)
	case errors.Is(err, errExists):
		http.Error(w, errExists.Error(), http.StatusConflict)
	case errors.Is(err, errNoUser):
		http.Error(w, errNoUser.Error(), http.StatusNotFound)
	default:
		log.Println("users:", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}

// current returns the logged in user. The role is read on every request,
// so a deleted user loses access at once.
func (a *auth) current(r *http.Request) (user, bool) {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return user{}, false
	}
	a.mu.Lock()
	s, ok := a.sessions[c.Value]
	a.mu.Unlock()
	if !ok || time.Now().After(s.expires) {
		return user{}, false
	}
	u, err := a.store.get(s.user)
	return u, err == nil
}

// require lets the request through only with a valid session.
func (a *auth) require(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if _, ok := a.current(r); !ok {
			http.Error(w, "login required", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (a *auth) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return a.require(func(w http.ResponseWriter, r *http.Request) {
		if u, _ := a.current(r); u.Role != roleAdmin {
			http.Error(w, "administrators only", http.StatusForbidden)
			return
		}
		next(w, r)
	})
}

func (a *auth) startSession(w http.ResponseWriter, name string) {
	token := rand.Text()
	now := time.Now()
	a.mu.Lock()
	for t, s := range a.sessions {
		if now.After(s.expires) {
			delete(a.sessions, t)
		}
	}
	a.sessions[token] = session{user: name, expires: now.Add(sessionTTL)}
	a.mu.Unlock()

	// no Secure flag: the panel is served over plain HTTP for now
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/api", MaxAge: int(sessionTTL.Seconds()),
		HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
}

func (a *auth) endSessions(name string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for t, s := range a.sessions {
		if s.user == name {
			delete(a.sessions, t)
		}
	}
}

// state tells the web app what to show: setup, login or the panel.
func (a *auth) state(w http.ResponseWriter, r *http.Request) {
	n, err := a.store.count()
	if err != nil {
		userError(w, err)
		return
	}
	out := struct {
		SetupRequired bool  `json:"setupRequired"`
		User          *user `json:"user"`
	}{SetupRequired: n == 0}
	if u, ok := a.current(r); ok {
		out.User = &u
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, out)
}

// setup creates the first administrator. The token from the server log proves that
// the caller controls the machine, not just reaches the port.
func (a *auth) setup(w http.ResponseWriter, r *http.Request) {
	var body struct{ Token, Name, Password string }
	if !readJSON(w, r, &body) {
		return
	}
	a.changeMu.Lock()
	defer a.changeMu.Unlock()
	n, err := a.store.count()
	if err != nil {
		userError(w, err)
		return
	}
	if n > 0 || a.setupToken == "" {
		http.Error(w, "setup already done", http.StatusConflict)
		return
	}
	if subtle.ConstantTimeCompare([]byte(body.Token), []byte(a.setupToken)) != 1 {
		time.Sleep(a.failDelay)
		http.Error(w, "wrong setup code", http.StatusUnauthorized)
		return
	}
	if err := a.store.create(body.Name, body.Password, roleAdmin); err != nil {
		userError(w, err)
		return
	}
	a.setupToken = ""
	a.startSession(w, body.Name)
	w.WriteHeader(http.StatusNoContent)
}

func (a *auth) login(w http.ResponseWriter, r *http.Request) {
	var body struct{ Name, Password string }
	if !readJSON(w, r, &body) {
		return
	}
	a.changeMu.Lock()
	defer a.changeMu.Unlock()
	_, ok, err := a.store.verify(body.Name, body.Password)
	if err != nil {
		userError(w, err)
		return
	}
	if !ok {
		time.Sleep(a.failDelay)
		http.Error(w, "wrong user name or password", http.StatusUnauthorized)
		return
	}
	a.startSession(w, body.Name)
	w.WriteHeader(http.StatusNoContent)
}

func (a *auth) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		a.mu.Lock()
		delete(a.sessions, c.Value)
		a.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Path: "/api", MaxAge: -1})
	w.WriteHeader(http.StatusNoContent)
}

// changePassword updates the caller's password and closes their other sessions.
func (a *auth) changePassword(w http.ResponseWriter, r *http.Request) {
	var body struct{ Current, Password string }
	if !readJSON(w, r, &body) {
		return
	}
	a.changeMu.Lock()
	defer a.changeMu.Unlock()
	u, ok := a.current(r)
	if !ok {
		http.Error(w, "login required", http.StatusUnauthorized)
		return
	}
	_, ok, err := a.store.verify(u.Name, body.Current)
	if err != nil {
		userError(w, err)
		return
	}
	if !ok {
		time.Sleep(a.failDelay)
		// not 401: the session is still valid
		http.Error(w, "wrong current password", http.StatusForbidden)
		return
	}
	if err := a.store.setPassword(u.Name, body.Password); err != nil {
		userError(w, err)
		return
	}
	a.endSessions(u.Name)
	a.startSession(w, u.Name)
	w.WriteHeader(http.StatusNoContent)
}

func (a *auth) listUsers(w http.ResponseWriter, r *http.Request) {
	users, err := a.store.list()
	if err != nil {
		userError(w, err)
		return
	}
	writeJSON(w, users)
}

func (a *auth) createUser(w http.ResponseWriter, r *http.Request) {
	var body struct{ Name, Password, Role string }
	if !readJSON(w, r, &body) {
		return
	}
	a.changeMu.Lock()
	defer a.changeMu.Unlock()
	// checked again under the lock: the caller may have just been deleted
	if u, ok := a.current(r); !ok || u.Role != roleAdmin {
		http.Error(w, "administrators only", http.StatusForbidden)
		return
	}
	if err := a.store.create(body.Name, body.Password, body.Role); err != nil {
		userError(w, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

// deleteUser never removes the caller, so at least one administrator always remains.
func (a *auth) deleteUser(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	a.changeMu.Lock()
	defer a.changeMu.Unlock()
	u, ok := a.current(r)
	if !ok || u.Role != roleAdmin {
		http.Error(w, "administrators only", http.StatusForbidden)
		return
	}
	if u.Name == name {
		http.Error(w, "you can't delete your own user", http.StatusConflict)
		return
	}
	if err := a.store.delete(name); err != nil {
		userError(w, err)
		return
	}
	a.endSessions(name)
	w.WriteHeader(http.StatusNoContent)
}
