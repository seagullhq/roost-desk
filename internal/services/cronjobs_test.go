package services

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"roost-desk/internal/engine"
)

func TestCronJobs(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var calls []string
	run := func(_ context.Context, out io.Writer, name string, args ...string) error {
		calls = append(calls, name+" "+strings.Join(args, " "))
		io.WriteString(out, "hello\n")
		return errors.New("exit status 124")
	}
	m, err := NewManager(db, t.TempDir(), &engine.Engine{Run: run, Supported: true})
	if err != nil {
		t.Fatal(err)
	}
	save := func(body string) int {
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		m.serveSaveCronJob(w, r)
		return w.Code
	}
	if code := save(`{"name":"a","command":"echo hello","cron":"* * * * *","timeout":0,"enabled":true}`); code != http.StatusBadRequest {
		t.Fatal(code)
	}
	if code := save(`{"name":"a","command":"echo hello","cron":"* * * * *","timeout":5,"enabled":true}`); code != http.StatusNoContent {
		t.Fatal(code)
	}
	all, err := m.cronJobs()
	if err != nil || len(all) != 1 {
		t.Fatal(all, err)
	}
	ctx := context.Background()
	// a missed run is only planned again
	if err := m.runDueCronJobs(ctx, time.Unix(all[0].Next, 0).Add(time.Hour)); err != nil || len(calls) != 0 {
		t.Fatal(err, calls)
	}
	all, _ = m.cronJobs()
	for range keptRuns + 2 {
		if err := m.runDueCronJobs(ctx, time.Unix(all[0].Next, 0)); err != nil {
			t.Fatal(err)
		}
		m.jobs.Wait()
		db.Exec(`UPDATE cron_jobs SET next = ?`, all[0].Next)
	}
	var runs int
	var output, failed string
	db.QueryRow(`SELECT count(*), max(output), max(error) FROM cron_runs`).Scan(&runs, &output, &failed)
	if runs != keptRuns || output != "hello\n" || !strings.Contains(failed, "time limit") ||
		calls[0] != "timeout --kill-after=10 300 sh -c echo hello" {
		t.Fatal(runs, output, failed, calls[0])
	}
}
