// Package auth handles users, passwords, sessions and protection of the login.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"log"
	"net/http"
	"sync"
	"time"

	"roost-desk/internal/httpx"
)

type Auth struct {
	store      *Store
	SetupToken string // required to create the first user; empty once users exist
	limiter    *limiter
	now        func() time.Time // clock of the sessions
	// reports passwords found in breaches; nil: no check
	Breached func(context.Context, string) (bool, error)

	// serializes password checks (so parallel guesses can't pass the limit) and user changes
	changeMu sync.Mutex
}

func New(s *Store) (*Auth, error) {
	a := &Auth{store: s, limiter: newLimiter(), now: time.Now}
	n, err := s.count()
	if err != nil {
		return nil, err
	}
	if n == 0 {
		a.SetupToken = rand.Text()
	}
	return a, nil
}

func (a *Auth) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/session", a.state)
	mux.HandleFunc("POST /api/setup", a.setup)
	mux.HandleFunc("POST /api/login", a.login)
	mux.HandleFunc("POST /api/logout", a.logout)
	mux.HandleFunc("POST /api/logout-all", a.Require(a.logoutAll))
	mux.HandleFunc("POST /api/password", a.Require(a.changePassword))
	mux.HandleFunc("GET /api/users", a.RequireAdmin(a.listUsers))
	mux.HandleFunc("POST /api/users", a.RequireAdmin(a.createUser))
	mux.HandleFunc("DELETE /api/users/{name}", a.RequireAdmin(a.deleteUser))
}

// acceptable checks a new password: its length, then known breaches. If the breach
// service can't be reached the password is accepted: the panel works offline too.
func (a *Auth) acceptable(w http.ResponseWriter, r *http.Request, password string) bool {
	if err := checkPassword(password); err != nil {
		userError(w, err)
		return false
	}
	if a.Breached == nil {
		return true
	}
	found, err := a.Breached(r.Context(), password)
	if err != nil {
		log.Println("auth: breached password check skipped:", err)
		return true
	}
	if found {
		http.Error(w, "this password appears in known data breaches: choose another one", http.StatusBadRequest)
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
func (a *Auth) current(r *http.Request) (user, bool) {
	s, ok := a.session(r)
	if !ok {
		return user{}, false
	}
	u, err := a.store.get(s.user)
	return u, err == nil
}

// User is the name of the logged in user; empty without a session.
func (a *Auth) User(r *http.Request) string {
	u, _ := a.current(r)
	return u.Name
}

// IsAdmin reports whether the request comes from a logged in administrator.
func (a *Auth) IsAdmin(r *http.Request) bool {
	u, ok := a.current(r)
	return ok && u.Role == roleAdmin
}

// Confirm checks the password of the logged in user again, before a sensitive action.
func (a *Auth) Confirm(w http.ResponseWriter, r *http.Request, password string) bool {
	a.changeMu.Lock()
	defer a.changeMu.Unlock()
	return a.confirm(w, r, a.User(r), password)
}

// require lets the request through only with a valid session.
func (a *Auth) Require(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if _, ok := a.current(r); !ok {
			http.Error(w, "login required", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (a *Auth) RequireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return a.Require(func(w http.ResponseWriter, r *http.Request) {
		if u, _ := a.current(r); u.Role != roleAdmin {
			http.Error(w, "administrators only", http.StatusForbidden)
			return
		}
		next(w, r)
	})
}

// state tells the web app what to show: setup, login or the panel.
func (a *Auth) state(w http.ResponseWriter, r *http.Request) {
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
	httpx.WriteJSON(w, out)
}

// setup creates the first administrator. The token from the server log proves that
// the caller controls the machine, not just reaches the port.
func (a *Auth) setup(w http.ResponseWriter, r *http.Request) {
	var body struct{ Token, Name, Password string }
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	a.changeMu.Lock()
	defer a.changeMu.Unlock()
	n, err := a.store.count()
	if err != nil {
		userError(w, err)
		return
	}
	if n > 0 || a.SetupToken == "" {
		http.Error(w, "setup already done", http.StatusConflict)
		return
	}
	// the setup has no user yet: the empty name can't collide with a real one
	if a.limiter.blocked(w, r, "") {
		return
	}
	if subtle.ConstantTimeCompare([]byte(body.Token), []byte(a.SetupToken)) != 1 {
		a.limiter.fail(r, "")
		log.Printf("auth: wrong setup code from %s", clientAddr(r))
		http.Error(w, "wrong setup code", http.StatusUnauthorized)
		return
	}
	if !a.acceptable(w, r, body.Password) {
		return
	}
	if err := a.store.create(body.Name, body.Password, roleAdmin); err != nil {
		userError(w, err)
		return
	}
	a.SetupToken = ""
	log.Printf("auth: administrator %q created from %s", body.Name, clientAddr(r))
	if err := a.startSession(w, r, body.Name); err != nil {
		userError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *Auth) login(w http.ResponseWriter, r *http.Request) {
	var body struct{ Name, Password string }
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	a.changeMu.Lock()
	defer a.changeMu.Unlock()
	if a.limiter.blocked(w, r, body.Name) {
		return
	}
	_, ok, err := a.store.verify(body.Name, body.Password)
	if err != nil {
		userError(w, err)
		return
	}
	if !ok {
		a.limiter.fail(r, body.Name)
		log.Printf("auth: failed login for %q from %s", body.Name, clientAddr(r))
		http.Error(w, "wrong user name or password", http.StatusUnauthorized)
		return
	}
	a.limiter.succeed(r, body.Name)
	log.Printf("auth: %q logged in from %s", body.Name, clientAddr(r))
	if err := a.startSession(w, r, body.Name); err != nil {
		userError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// confirm checks the password of the caller again, for the single action of this
// request: an open session alone is not enough. Call it with changeMu held.
func (a *Auth) confirm(w http.ResponseWriter, r *http.Request, name, password string) bool {
	if a.limiter.blocked(w, r, name) {
		return false
	}
	_, ok, err := a.store.verify(name, password)
	if err != nil {
		userError(w, err)
		return false
	}
	if !ok {
		a.limiter.fail(r, name)
		log.Printf("auth: wrong password confirmation for %q from %s", name, clientAddr(r))
		// not 401: the session is still valid
		http.Error(w, "wrong password", http.StatusForbidden)
		return false
	}
	a.limiter.succeed(r, name)
	return true
}

// changePassword updates the caller's password. The current session gets a new token;
// the others are closed unless the user chooses to keep them.
func (a *Auth) changePassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Current, Password string
		SignOutOthers     *bool // absent means yes
	}
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	a.changeMu.Lock()
	defer a.changeMu.Unlock()
	u, ok := a.current(r)
	if !ok {
		http.Error(w, "login required", http.StatusUnauthorized)
		return
	}
	if !a.confirm(w, r, u.Name, body.Current) {
		return
	}
	if !a.acceptable(w, r, body.Password) {
		return
	}
	if err := a.store.setPassword(u.Name, body.Password); err != nil {
		userError(w, err)
		return
	}
	if body.SignOutOthers == nil || *body.SignOutOthers {
		s, _ := a.session(r)
		if err := a.store.deleteUserSessions(u.Name, s.id); err != nil {
			userError(w, err)
			return
		}
	}
	log.Printf("auth: %q changed password from %s", u.Name, clientAddr(r))
	// replaces the current session with a new one
	if err := a.startSession(w, r, u.Name); err != nil {
		userError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *Auth) listUsers(w http.ResponseWriter, r *http.Request) {
	users, err := a.store.list()
	if err != nil {
		userError(w, err)
		return
	}
	httpx.WriteJSON(w, users)
}

func (a *Auth) createUser(w http.ResponseWriter, r *http.Request) {
	var body struct{ Name, Password, Role, AdminPassword string }
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	a.changeMu.Lock()
	defer a.changeMu.Unlock()
	// checked again under the lock: the caller may have just been deleted
	if u, ok := a.current(r); !ok || u.Role != roleAdmin {
		http.Error(w, "administrators only", http.StatusForbidden)
		return
	}
	u, _ := a.current(r)
	if !a.confirm(w, r, u.Name, body.AdminPassword) {
		return
	}
	if !a.acceptable(w, r, body.Password) {
		return
	}
	if err := a.store.create(body.Name, body.Password, body.Role); err != nil {
		userError(w, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

// deleteUser never removes the caller, so at least one administrator always remains.
func (a *Auth) deleteUser(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var body struct{ Password string }
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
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
	if !a.confirm(w, r, u.Name, body.Password) {
		return
	}
	// sessions first: a user created later with the same name must not inherit them
	if err := a.store.deleteUserSessions(name, ""); err != nil {
		userError(w, err)
		return
	}
	if err := a.store.delete(name); err != nil {
		userError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
