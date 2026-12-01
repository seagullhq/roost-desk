// Package terminal gives administrators a shell in the browser, on the server or
// inside a service, over a WebSocket.
package terminal

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"

	"roost-desk/internal/httpx"
)

const (
	ticketTTL   = 30 * time.Second
	idleLimit   = 15 * time.Minute // without input
	checkEvery  = 10 * time.Second // of the session and the connection
	maxSessions = 10
)

// Auth protects the terminal.
type Auth interface {
	RequireAdmin(http.HandlerFunc) http.HandlerFunc
	User(*http.Request) string
	IsAdmin(*http.Request) bool
	// Confirm checks the password of the caller again, answering if it is wrong.
	Confirm(w http.ResponseWriter, r *http.Request, password string) bool
}

// process is a command attached to a pseudo terminal.
type process interface {
	io.ReadWriter
	Resize(cols, rows uint16) error
	Close() error // ends the command
}

// ticket allows one connection to the command chosen when the password was given.
type ticket struct {
	user    string
	command string // empty: the shell of the server
	args    []string
	expires time.Time
}

type Terminal struct {
	auth Auth
	// service is the command of a shell inside a service
	service func(ctx context.Context, id, container string) (string, []string, error)
	start   func(command string, args []string) (process, error)

	mu       sync.Mutex
	tickets  map[string]ticket
	sessions int
}

func New(a Auth, service func(ctx context.Context, id, container string) (string, []string, error)) *Terminal {
	return &Terminal{auth: a, service: service, start: start, tickets: map[string]ticket{}}
}

func (t *Terminal) Routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/terminal", t.auth.RequireAdmin(t.open))
	mux.HandleFunc("GET /api/terminal/{ticket}", t.auth.RequireAdmin(t.connect))
}

// open asks for the password and answers with a ticket: a WebSocket can't send one.
func (t *Terminal) open(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password  string `json:"password"`
		Service   string `json:"service"` // empty: the server
		Container string `json:"container"`
	}
	if !httpx.ReadJSON(w, r, &body) || !t.auth.Confirm(w, r, body.Password) {
		return
	}
	next := ticket{user: t.auth.User(r), expires: time.Now().Add(ticketTTL)}
	if body.Service != "" {
		var err error
		if next.command, next.args, err = t.service(r.Context(), body.Service, body.Container); err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
	}
	id := rand.Text()
	t.mu.Lock()
	for old, k := range t.tickets {
		if time.Now().After(k.expires) {
			delete(t.tickets, old)
		}
	}
	t.tickets[id] = next
	t.mu.Unlock()
	target := "the server"
	if body.Service != "" {
		target = body.Service + " " + body.Container
	}
	log.Printf("terminal: %q opens a shell on %s", next.user, target)
	httpx.WriteJSON(w, map[string]string{"ticket": id})
}

// take uses up the ticket of the user and reserves a session.
func (t *Terminal) take(id, user string) (ticket, int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	k, ok := t.tickets[id]
	if !ok || k.user != user || time.Now().After(k.expires) {
		return k, http.StatusForbidden
	}
	delete(t.tickets, id)
	if t.sessions >= maxSessions {
		return k, http.StatusTooManyRequests
	}
	t.sessions++
	return k, http.StatusOK
}

func (t *Terminal) connect(w http.ResponseWriter, r *http.Request) {
	k, status := t.take(r.PathValue("ticket"), t.auth.User(r))
	if status != http.StatusOK {
		http.Error(w, "the terminal can't be opened: try again", status)
		return
	}
	defer func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		t.sessions--
	}()
	// Accept refuses pages of other sites: the Origin must be the host of the panel
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		log.Println("terminal:", err)
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(64 * 1024)

	p, err := t.start(k.command, k.args)
	if err != nil {
		log.Println("terminal:", err)
		conn.Close(websocket.StatusInternalError, "the shell did not start")
		return
	}
	defer p.Close()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	// the reason is read by the user
	end := func(reason string) {
		conn.Close(websocket.StatusNormalClosure, reason)
		cancel()
	}
	idle := time.AfterFunc(idleLimit, func() { end("closed after 15 minutes without input") })
	defer idle.Stop()

	go func() {
		ticker := time.NewTicker(checkEvery)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			// a logout or a removed account ends its shells
			if !t.auth.IsAdmin(r) {
				end("the session ended")
				return
			}
			ping, stop := context.WithTimeout(ctx, checkEvery)
			err := conn.Ping(ping)
			stop()
			if err != nil {
				cancel()
				return
			}
		}
	}()
	go func() {
		buf := make([]byte, 32*1024)
		for {
			n, err := p.Read(buf)
			if n > 0 && conn.Write(ctx, websocket.MessageBinary, buf[:n]) != nil {
				cancel()
				return
			}
			if err != nil {
				end("the shell ended")
				return
			}
		}
	}()
	// binary messages are the input, text messages the size of the window
	for {
		kind, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		if kind == websocket.MessageBinary {
			idle.Reset(idleLimit)
			if _, err := p.Write(data); err != nil {
				return
			}
			continue
		}
		var size struct{ Cols, Rows uint16 }
		if json.Unmarshal(data, &size) == nil && size.Cols > 0 && size.Rows > 0 {
			if err := p.Resize(size.Cols, size.Rows); err != nil {
				log.Println("terminal: resize:", err)
			}
		}
	}
}
