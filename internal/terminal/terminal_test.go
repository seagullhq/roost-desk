package terminal

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/coder/websocket"
)

type fakeAuth struct{}

func (fakeAuth) RequireAdmin(h http.HandlerFunc) http.HandlerFunc { return h }
func (fakeAuth) User(*http.Request) string                        { return "root" }
func (fakeAuth) IsAdmin(*http.Request) bool                       { return true }
func (fakeAuth) Confirm(w http.ResponseWriter, _ *http.Request, password string) bool {
	if password != "right" {
		w.WriteHeader(http.StatusForbidden)
	}
	return password == "right"
}

// echo answers with what it receives.
type echo struct {
	*io.PipeReader
	w *io.PipeWriter
}

func (e echo) Write(b []byte) (int, error) { return e.w.Write(b) }
func (e echo) Resize(uint16, uint16) error { return nil }
func (e echo) Close() error                { return e.w.Close() }

func TestTerminal(t *testing.T) {
	term := New(fakeAuth{}, nil)
	term.start = func(string, []string) (process, error) {
		r, w := io.Pipe()
		return echo{r, w}, nil
	}
	mux := http.NewServeMux()
	term.Routes(mux)
	server := httptest.NewServer(mux)
	defer server.Close()

	open := func(password string) (int, string) {
		res, err := http.Post(server.URL+"/api/terminal", "application/json", strings.NewReader(`{"password":"`+password+`"}`))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out struct{ Ticket string }
		json.NewDecoder(res.Body).Decode(&out)
		return res.StatusCode, out.Ticket
	}
	if code, id := open("wrong"); code != http.StatusForbidden || id != "" {
		t.Fatal(code, id)
	}
	_, id := open("right")
	ctx := context.Background()
	url := server.URL + "/api/terminal/" + id
	// a page of another site is refused, and the ticket is used up
	if _, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {"https://evil.example"}}}); err == nil {
		t.Fatal("other origin accepted")
	}
	if _, _, err := websocket.Dial(ctx, url, nil); err == nil {
		t.Fatal("ticket used twice")
	}
	_, id = open("right")
	conn, _, err := websocket.Dial(ctx, server.URL+"/api/terminal/"+id, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	if err := conn.Write(ctx, websocket.MessageBinary, []byte("ls\n")); err != nil {
		t.Fatal(err)
	}
	if _, got, err := conn.Read(ctx); err != nil || string(got) != "ls\n" {
		t.Fatal(string(got), err)
	}
}
