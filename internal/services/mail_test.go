package services

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"roost-desk/internal/engine"
)

type fakeDNS map[string][]string

func (f fakeDNS) LookupTXT(_ context.Context, name string) ([]string, error) { return f[name], nil }
func (f fakeDNS) LookupAddr(context.Context, string) ([]string, error)       { return nil, nil }

func TestMail(t *testing.T) {
	base := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(base, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var calls []string
	reject := false
	run := func(_ context.Context, out io.Writer, name string, args ...string) error {
		call := name + " " + strings.Join(args, " ")
		calls = append(calls, call)
		if reject && call == "postfix check" {
			return errors.New("bad")
		}
		if strings.Contains(call, "network inspect --format") {
			io.WriteString(out, "10.89.0.0/24 10.89.0.1;")
		}
		return nil
	}
	m, err := NewManager(db, filepath.Join(base, "services"), &engine.Engine{Run: run, Supported: true})
	if err != nil {
		t.Fatal(err)
	}
	m.etcDir = base
	var sent []string
	m.sendMail = func(_ context.Context, from, to string, msg []byte) error {
		sent = append(sent, to+" "+string(msg))
		return nil
	}
	save := func(body string) int {
		r := httptest.NewRequest("PUT", "/", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		m.serveSaveMail(w, r)
		return w.Code
	}
	for _, bad := range []string{
		`{"domain":"example.com","from":"a@other.com","mode":"direct"}`,
		`{"domain":"example.com\nx","from":"a@example.com","mode":"direct"}`,
		`{"domain":"example.com","from":"a@example.com","mode":"relay","relay":"smtp.example.net","port":587,"user":"u","password":"a\nb"}`,
	} {
		if code := save(bad); code != http.StatusBadRequest {
			t.Error(code, bad)
		}
	}
	relay := `{"domain":"example.com","from":"panel@example.com","mode":"relay","relay":"smtp.example.net","port":587,"user":"u","password":"secret","alertTo":"me@example.org"}`
	if code := save(relay); code != http.StatusNoContent {
		t.Fatal(code, calls)
	}
	password, _ := os.ReadFile(filepath.Join(base, "postfix", "roost-desk-relay"))
	all := strings.Join(calls, "\n")
	if string(password) != "[smtp.example.net]:587 u:secret\n" || !strings.Contains(all, "inet_interfaces=loopback-only") ||
		!strings.Contains(all, "smtpd_relay_restrictions=permit_mynetworks,reject") || strings.Contains(all, "secret") {
		t.Fatal(string(password), all)
	}
	// the password is not sent back, and an empty one keeps it
	w := httptest.NewRecorder()
	m.serveMail(w, httptest.NewRequest("GET", "/", nil))
	if strings.Contains(w.Body.String(), "secret") || !strings.Contains(w.Body.String(), "v=DKIM1") {
		t.Fatal(w.Body)
	}
	calls = nil
	services := strings.Replace(relay, `"password":"secret"`, `"password":"","services":true`, 1)
	if code := save(services); code != http.StatusNoContent || !strings.Contains(strings.Join(calls, "\n"), "mynetworks=127.0.0.0/8 [::1]/128 10.89.0.0/24") {
		t.Fatal(code, calls)
	}
	// another relay needs its password
	if code := save(strings.Replace(services, "smtp.example.net", "smtp.evil.net", 1)); code != http.StatusBadRequest {
		t.Fatal(code)
	}
	reject = true
	if code := save(strings.Replace(relay, "secret", "changed", 1)); code != http.StatusConflict {
		t.Fatal(code)
	}
	if after, _ := os.ReadFile(filepath.Join(base, "postfix", "roost-desk-relay")); !strings.Contains(string(after), "u:secret") {
		t.Fatal("not rolled back", string(after))
	}

	// only failures are sent
	m.notify("Backup", "/backups", nil)
	m.notify("Deploy of a", "/services/a", errors.New("boom\nsecond line"))
	m.jobs.Wait()
	if len(sent) != 1 || !strings.HasPrefix(sent[0], "me@example.org ") || !strings.Contains(sent[0], "Subject: roost-desk: Deploy of a failed\r\n") {
		t.Fatal(sent)
	}

	postfix, _, _ := m.mailConfig()

	// Resend: the key of another provider is never reused, and Postfix is closed again
	reject = false
	if code := save(services); code != http.StatusNoContent {
		t.Fatal(code)
	}
	if code := save(`{"provider":"resend","from":"a@example.com"}`); code != http.StatusBadRequest {
		t.Fatal("key reused", code)
	}
	var auth, body string
	api := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		auth, body = r.Header.Get("Authorization"), string(b)
	}))
	defer api.Close()
	m.resendURL, calls = api.URL, nil
	if code := save(`{"provider":"resend","from":"a@example.com","password":"re_key"}`); code != http.StatusNoContent ||
		!strings.Contains(strings.Join(calls, "\n"), "inet_interfaces=loopback-only") {
		t.Fatal(code, calls)
	}
	resend, _, _ := m.mailConfig()
	if err := m.deliver(context.Background(), resend, "b@example.org", "hi", "text"); err != nil || auth != "Bearer re_key" || !strings.Contains(body, `"to":["b@example.org"]`) {
		t.Fatal(err, auth, body)
	}
	if code := save(`{"provider":"smtp","from":"a@example.com","relay":"smtp.example.net","port":587,"user":"u","password":"p"}`); code != http.StatusNoContent {
		t.Fatal(code)
	}

	s := postfix
	records, _ := m.records(s)
	dns := fakeDNS{"example.com": {"v=spf1 include:x -all"}, "roost._domainkey.example.com": {records[1].Value}}
	checks := dnsChecks(context.Background(), dns, records, "example.com")
	if !checks[0].OK || !checks[1].OK || checks[2].OK {
		t.Fatal(checks)
	}
}
