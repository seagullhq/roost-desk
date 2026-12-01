// Package panel manages the port the panel listens on.
//
// A wrong port makes the panel unreachable, so a new one is opened beside the old
// one, and replaces it only after a confirmation that arrives through it.
package panel

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"roost-desk/internal/httpx"
)

const (
	DefaultPort = 8080
	setting     = "panel_port"
	confirmTime = 3 * time.Minute
)

// browsers refuse to open these ports
var unsafePorts = []int{1719, 1720, 1723, 2049, 3659, 4045, 4190, 5060, 5061, 6000, 6566, 6665, 6666, 6667, 6668, 6669, 6679, 6697, 10080}

// Firewall opens and closes the port of the panel to everybody.
type Firewall interface {
	// Open reports whether it added a rule.
	Open(ctx context.Context, port int) (bool, error)
	Close(ctx context.Context, port int) error
}

type Port struct {
	db       *sql.DB
	server   *http.Server
	firewall Firewall
	listen   func(port int) (net.Listener, error)
	// SSH tells which ports belong to SSH.
	SSH   func(context.Context) []int
	fixed bool // set by the environment
	wait  time.Duration

	mu      sync.Mutex
	current int
	open    net.Listener
	// the change waiting for its confirmation; next is 0 without one
	next     int
	trial    net.Listener
	added    bool // the rule of the new port was added by this change
	deadline time.Time
	timer    *time.Timer
}

// New reads the port to use: env if not empty, otherwise the saved one.
func New(db *sql.DB, env string, server *http.Server, firewall Firewall) (*Port, error) {
	p := &Port{db: db, server: server, firewall: firewall, current: DefaultPort, wait: confirmTime,
		listen: func(port int) (net.Listener, error) { return net.Listen("tcp", ":"+strconv.Itoa(port)) }}
	value := env
	if env == "" {
		err := db.QueryRow(`SELECT value FROM settings WHERE name = ?`, setting).Scan(&value)
		if errors.Is(err, sql.ErrNoRows) {
			return p, nil
		}
		if err != nil {
			return nil, err
		}
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 || n > 65535 {
		return nil, fmt.Errorf("invalid port of the panel: %q", value)
	}
	p.current, p.fixed = n, env != ""
	return p, nil
}

// Ports lists the ports the panel is listening on.
func (p *Port) Ports() []int {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.next != 0 {
		return []int{p.current, p.next}
	}
	return []int{p.current}
}

// Start listens on the port of the panel and serves in the background.
func (p *Port) Start() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	l, err := p.listen(p.current)
	if err != nil {
		return err
	}
	p.open = l
	p.serve(l)
	log.Println("listening on port", p.current)
	return nil
}

func (p *Port) serve(l net.Listener) {
	go func() {
		// closing a listener ends only its own serving
		if err := p.server.Serve(l); !errors.Is(err, net.ErrClosed) && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()
}

// change opens the new port beside the current one.
func (p *Port) change(ctx context.Context, n int) error {
	var ssh []int
	if p.SSH != nil {
		ssh = p.SSH(ctx)
	}
	switch {
	case p.fixed:
		return errors.New("the port is set by ROOST_PORT: change it there")
	case n < 1024 || n > 65535:
		return errors.New("choose a port between 1024 and 65535")
	case slices.Contains(unsafePorts, n):
		return fmt.Errorf("browsers refuse to open port %d: choose another one", n)
	case slices.Contains(ssh, n):
		return fmt.Errorf("port %d is used by SSH", n)
	}
	p.mu.Lock()
	if p.next != 0 {
		p.mu.Unlock()
		return errors.New("a change is already waiting for its confirmation")
	}
	if n == p.current {
		p.mu.Unlock()
		return errors.New("the panel already uses this port")
	}
	l, err := p.listen(n)
	if err != nil {
		p.mu.Unlock()
		return fmt.Errorf("port %d is not available: %w", n, err)
	}
	p.next, p.trial, p.added, p.deadline = n, l, false, time.Now().Add(p.wait)
	// unlocked: the firewall asks which ports the panel uses
	p.mu.Unlock()
	added, err := p.firewall.Open(ctx, n)
	p.mu.Lock()
	defer p.mu.Unlock()
	if err != nil {
		l.Close()
		p.next, p.trial = 0, nil
		return fmt.Errorf("the firewall could not open the port: %w", err)
	}
	p.added = added
	p.serve(l)
	p.timer = time.AfterFunc(p.wait, func() { p.cancel(context.Background()) })
	return nil
}

// cancel closes the new port and keeps the current one.
func (p *Port) cancel(ctx context.Context) {
	p.mu.Lock()
	n, added := p.next, p.added
	if n == 0 || p.timer == nil {
		p.mu.Unlock()
		return
	}
	p.timer.Stop()
	p.trial.Close()
	p.next, p.trial, p.timer = 0, nil, nil
	p.mu.Unlock()
	if added {
		if err := p.firewall.Close(ctx, n); err != nil {
			log.Println("panel: firewall:", err)
		}
	}
}

// confirm replaces the current port with the new one. arrived is the port the
// request came through: only the new one proves it is reachable.
func (p *Port) confirm(ctx context.Context, arrived int) (warning string, err error) {
	p.mu.Lock()
	if p.next == 0 || p.timer == nil {
		p.mu.Unlock()
		return "", errors.New("there is no change to confirm: it may have expired")
	}
	if arrived != p.next {
		p.mu.Unlock()
		return "", fmt.Errorf("open the panel on port %d and confirm from there", p.next)
	}
	if _, err := p.db.Exec(`INSERT INTO settings (name, value) VALUES (?, ?)
		ON CONFLICT (name) DO UPDATE SET value = excluded.value`, setting, p.next); err != nil {
		p.mu.Unlock()
		return "", err
	}
	old := p.current
	p.timer.Stop()
	p.open.Close()
	p.current, p.open = p.next, p.trial
	p.next, p.trial, p.timer = 0, nil, nil
	p.mu.Unlock()
	if err := p.firewall.Close(ctx, old); err != nil {
		log.Println("panel: firewall:", err)
		warning = fmt.Sprintf("The port changed, but the firewall rule of port %d could not be removed: %v", old, err)
	}
	return warning, nil
}

func (p *Port) serveState(w http.ResponseWriter, _ *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := struct {
		Port    int  `json:"port"`
		Next    int  `json:"next"` // waiting for the confirmation; 0: none
		Seconds int  `json:"seconds"`
		Fixed   bool `json:"fixed"`
	}{Port: p.current, Next: p.next, Fixed: p.fixed}
	if p.next != 0 {
		out.Seconds = max(0, int(time.Until(p.deadline).Seconds()))
	}
	httpx.WriteJSON(w, out)
}

func (p *Port) serveChange(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Port int `json:"port"`
	}
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 30*time.Second)
	defer cancel()
	if err := p.change(ctx, body.Port); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (p *Port) serveConfirm(w http.ResponseWriter, r *http.Request) {
	var body struct{}
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	arrived := 0
	if a, ok := r.Context().Value(http.LocalAddrContextKey).(*net.TCPAddr); ok {
		arrived = a.Port
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 30*time.Second)
	defer cancel()
	warning, err := p.confirm(ctx, arrived)
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	httpx.WriteJSON(w, map[string]string{"warning": warning})
}

func (p *Port) serveCancel(w http.ResponseWriter, r *http.Request) {
	var body struct{}
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 30*time.Second)
	defer cancel()
	p.cancel(ctx)
	w.WriteHeader(http.StatusNoContent)
}

func (p *Port) Routes(mux *http.ServeMux, a httpx.Guard) {
	mux.HandleFunc("GET /api/settings/port", a.RequireAdmin(p.serveState))
	mux.HandleFunc("PUT /api/settings/port", a.RequireAdmin(p.serveChange))
	mux.HandleFunc("POST /api/settings/port/confirm", a.RequireAdmin(p.serveConfirm))
	mux.HandleFunc("DELETE /api/settings/port", a.RequireAdmin(p.serveCancel))
}
