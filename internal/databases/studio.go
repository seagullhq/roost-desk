// Package databases is the database manager: administrators sign in to a database of
// a service with the credentials of the database, then browse and change it. What
// they can do is decided by the database.
package databases

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"

	"roost-desk/internal/httpx"
	"roost-desk/internal/services"
)

const (
	idle        = 30 * time.Minute
	queryTime   = 30 * time.Second
	maxSessions = 50
	// Header carries the database session; the panel session is still required.
	Header = "X-Database-Session"
)

// Targets finds the databases of the services.
type Targets interface {
	Databases(context.Context) ([]services.DatabaseTarget, error)
	DatabaseEndpoint(ctx context.Context, service, container string) (services.DatabaseEndpoint, error)
}

// session is one sign in to a database. Its password exists only in memory.
type session struct {
	panelUser, service, container, user, database string
	d                                             dialect
	db                                            *sql.DB
	used                                          time.Time
}

type Studio struct {
	targets Targets
	// open is replaced by tests
	open     func(d dialect, address, user, password, database string) (*sql.DB, error)
	mu       sync.Mutex
	sessions map[[32]byte]*session
	user     func(*http.Request) string
}

func New(t Targets) *Studio {
	return &Studio{targets: t, open: open, sessions: map[[32]byte]*session{}}
}

func (s *Studio) Routes(mux *http.ServeMux, a httpx.Guard) {
	s.user = a.User
	mux.HandleFunc("GET /api/databases", a.RequireAdmin(s.list))
	mux.HandleFunc("GET /api/databases/{service}/{container}", a.RequireAdmin(s.hint))
	mux.HandleFunc("POST /api/database/session", a.RequireAdmin(s.login))
	mux.HandleFunc("DELETE /api/database/session", a.RequireAdmin(s.logout))
	mux.HandleFunc("GET /api/database/session", a.RequireAdmin(s.with(s.about)))
	mux.HandleFunc("GET /api/database/tables", a.RequireAdmin(s.with(s.tables)))
	mux.HandleFunc("POST /api/database/rows", a.RequireAdmin(s.with(s.rows)))
	mux.HandleFunc("PUT /api/database/row", a.RequireAdmin(s.with(s.update)))
	mux.HandleFunc("POST /api/database/row", a.RequireAdmin(s.with(s.insert)))
	mux.HandleFunc("DELETE /api/database/row", a.RequireAdmin(s.with(s.delete)))
	mux.HandleFunc("POST /api/database/query", a.RequireAdmin(s.with(s.query)))
}

func (s *Studio) list(w http.ResponseWriter, r *http.Request) {
	all, err := s.targets.Databases(r.Context())
	if err != nil {
		log.Println("databases:", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	httpx.WriteJSON(w, all)
}

// hint fills the sign in form with the user and database of the container.
func (s *Studio) hint(w http.ResponseWriter, r *http.Request) {
	e, err := s.targets.DatabaseEndpoint(r.Context(), r.PathValue("service"), r.PathValue("container"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	httpx.WriteJSON(w, map[string]string{"engine": e.Engine, "engineName": dialects[e.Engine].name, "user": e.User, "database": e.Database})
}

func ping(ctx context.Context, db *sql.DB) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return db.PingContext(ctx)
}

// reason is the answer of the database server, without the details of the connection.
func reason(err error) string {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return pg.Message
	}
	var my *mysql.MySQLError
	if errors.As(err, &my) {
		return my.Message
	}
	return "the database can't be reached"
}

func (s *Studio) login(w http.ResponseWriter, r *http.Request) {
	var body struct{ Service, Container, User, Password, Database string }
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	if body.User == "" || body.Password == "" {
		http.Error(w, "enter the user and password of the database", http.StatusBadRequest)
		return
	}
	e, err := s.targets.DatabaseEndpoint(r.Context(), body.Service, body.Container)
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	d := dialects[e.Engine]
	var db *sql.DB
	var address string
	for _, address = range e.Addresses {
		if db, err = s.open(d, address, body.User, body.Password, body.Database); err == nil {
			if err = ping(r.Context(), db); err == nil {
				break
			}
			db.Close()
		}
	}
	if err != nil {
		log.Printf("databases: %q failed to sign in to %s/%s as %q: %v", s.user(r), body.Service, body.Container, body.User, err)
		// not 401: the session of the panel is still valid
		http.Error(w, "Sign in failed: "+reason(err), http.StatusForbidden)
		return
	}
	// a server that trusts its network would make the password meaningless
	if open, err := s.open(d, address, body.User, rand.Text(), body.Database); err == nil {
		accepted := ping(r.Context(), open) == nil
		open.Close()
		if accepted {
			db.Close()
			http.Error(w, "this database accepts any password: fix its authentication before using it from the panel", http.StatusForbidden)
			return
		}
	}
	token := rand.Text()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expire()
	if len(s.sessions) >= maxSessions {
		db.Close()
		http.Error(w, "too many open database sessions: log out of one", http.StatusTooManyRequests)
		return
	}
	s.sessions[sha256.Sum256([]byte(token))] = &session{s.user(r), body.Service, body.Container, body.User, body.Database, d, db, time.Now()}
	log.Printf("databases: %q signed in to %s/%s as %q", s.user(r), body.Service, body.Container, body.User)
	httpx.WriteJSON(w, map[string]string{"token": token})
}

// expire closes the idle sessions. The lock is held.
func (s *Studio) expire() {
	for k, x := range s.sessions {
		if time.Since(x.used) > idle {
			x.db.Close()
			delete(s.sessions, k)
		}
	}
}

// find returns the session of the request, only to the panel user who opened it.
func (s *Studio) find(r *http.Request) (*session, [32]byte) {
	key := sha256.Sum256([]byte(r.Header.Get(Header)))
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expire()
	x := s.sessions[key]
	if x == nil || x.panelUser != s.user(r) {
		return nil, key
	}
	x.used = time.Now()
	return x, key
}

func (s *Studio) with(h func(http.ResponseWriter, *http.Request, *session)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		x, _ := s.find(r)
		if x == nil {
			// 409, not 401: the page asks for the database password, not the panel one
			http.Error(w, "the database session ended: sign in again", http.StatusConflict)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), queryTime)
		defer cancel()
		h(w, r.WithContext(ctx), x)
	}
}

func (s *Studio) logout(w http.ResponseWriter, r *http.Request) {
	if x, key := s.find(r); x != nil {
		s.mu.Lock()
		delete(s.sessions, key)
		s.mu.Unlock()
		x.db.Close()
	}
	w.WriteHeader(http.StatusNoContent)
}

// fail answers with the message of the database: it is what the user needs.
func fail(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	switch {
	case errors.Is(err, errNoTable):
		status = http.StatusNotFound
	case errors.Is(err, errChanged):
		status = http.StatusPreconditionFailed
	case errors.Is(err, context.DeadlineExceeded):
		http.Error(w, "stopped after 30 seconds", http.StatusGatewayTimeout)
		return
	}
	http.Error(w, err.Error(), status)
}

func (s *Studio) about(w http.ResponseWriter, _ *http.Request, x *session) {
	httpx.WriteJSON(w, map[string]string{"service": x.service, "container": x.container, "user": x.user, "database": x.database, "engine": x.d.name})
}

type tableView struct {
	Schema string `json:"schema"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Rows   int64  `json:"rows"` // estimate, -1 unknown
}

func (s *Studio) tables(w http.ResponseWriter, r *http.Request, x *session) {
	rows, err := x.db.QueryContext(r.Context(), x.d.tables)
	if err != nil {
		fail(w, err)
		return
	}
	defer rows.Close()
	out := []tableView{}
	for rows.Next() {
		var t tableView
		if err := rows.Scan(&t.Schema, &t.Name, &t.Kind, &t.Rows); err != nil {
			fail(w, err)
			return
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, out)
}

const bodyLimit = 1 << 20

type rowsRequest struct {
	Schema, Table string
	Filters       []filter
	Sort          string
	Desc          bool
	Limit, Offset int
}

func (s *Studio) rows(w http.ResponseWriter, r *http.Request, x *session) {
	var body rowsRequest
	if !httpx.ReadJSONLimit(w, r, &body, bodyLimit) {
		return
	}
	if body.Limit <= 0 || body.Limit > maxRows {
		body.Limit = 50
	}
	body.Offset = max(body.Offset, 0)
	if len(body.Filters) > 20 {
		http.Error(w, "at most 20 filters", http.StatusBadRequest)
		return
	}
	t, err := describe(r.Context(), x.db, x.d, body.Schema, body.Table)
	if err != nil {
		fail(w, err)
		return
	}
	query, values, err := selectRows(x.d, t, body.Filters, body.Sort, body.Desc, body.Limit, body.Offset)
	if err != nil {
		fail(w, err)
		return
	}
	rows, err := x.db.QueryContext(r.Context(), query, values...)
	if err != nil {
		fail(w, err)
		return
	}
	out, err := read(rows, body.Limit)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, struct {
		result
		Schema []column `json:"schema"`
	}{out, t.columns})
}

type rowChange struct {
	Schema, Table string
	Key, Old, Set map[string]*string
}

// edit reads a change of one row, builds its statement and runs it.
func (s *Studio) edit(w http.ResponseWriter, r *http.Request, x *session, what string, build func(table, rowChange) (string, []any, error)) {
	var body rowChange
	if !httpx.ReadJSONLimit(w, r, &body, bodyLimit) {
		return
	}
	t, err := describe(r.Context(), x.db, x.d, body.Schema, body.Table)
	if err != nil {
		fail(w, err)
		return
	}
	query, values, err := build(t, body)
	if err == nil {
		err = change(r.Context(), x.db, query, values)
	}
	// the values may be secrets: only what and where is logged
	log.Printf("databases: %q (database user %q) %s a row of %s.%s in %s/%s, error: %t", x.panelUser, x.user, what, strconv.Quote(body.Schema), strconv.Quote(body.Table), x.service, x.container, err != nil)
	if err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Studio) update(w http.ResponseWriter, r *http.Request, x *session) {
	s.edit(w, r, x, "updates", func(t table, c rowChange) (string, []any, error) { return updateRow(x.d, t, c.Key, c.Old, c.Set) })
}

func (s *Studio) insert(w http.ResponseWriter, r *http.Request, x *session) {
	s.edit(w, r, x, "inserts", func(t table, c rowChange) (string, []any, error) { return insertRow(x.d, t, c.Set) })
}

func (s *Studio) delete(w http.ResponseWriter, r *http.Request, x *session) {
	s.edit(w, r, x, "deletes", func(t table, c rowChange) (string, []any, error) { return deleteRow(x.d, t, c.Key) })
}

func (s *Studio) query(w http.ResponseWriter, r *http.Request, x *session) {
	var body struct {
		SQL   string
		Write bool
	}
	if !httpx.ReadJSONLimit(w, r, &body, bodyLimit) {
		return
	}
	if body.SQL == "" {
		http.Error(w, "write a query first", http.StatusBadRequest)
		return
	}
	log.Printf("databases: %q (database user %q) runs a query in %s/%s, changes allowed: %t", x.panelUser, x.user, x.service, x.container, body.Write)
	out, err := run(r.Context(), x.db, x.d, body.SQL, body.Write)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, out)
}
