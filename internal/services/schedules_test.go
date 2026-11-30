package services

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"roost-desk/internal/engine"
)

func TestCron(t *testing.T) {
	from := time.Date(2026, 3, 10, 14, 30, 0, 0, time.UTC) // a Tuesday
	for expr, want := range map[string]string{
		"* * * * *":          "2026-03-10 14:31",
		"0 */6 * * *":        "2026-03-10 18:00",
		"30 14 * * *":        "2026-03-11 14:30",
		"0 3 * * 0":          "2026-03-15 03:00",
		"0 3 * * 7":          "2026-03-15 03:00",
		"0 3 1 * *":          "2026-04-01 03:00",
		"0 3 20 * 5":         "2026-03-13 03:00",
		"15,45 9-17 * * 1-5": "2026-03-10 14:45",
		"0 0 29 2 *":         "2028-02-29 00:00",
	} {
		c, err := parseCron(expr)
		if err != nil {
			t.Fatal(expr, err)
		}
		if got := c.next(from).Format("2006-01-02 15:04"); got != want {
			t.Error(expr, got)
		}
	}
	for _, expr := range []string{"", "* * * *", "60 * * * *", "* 24 * * *", "*/0 * * * *", "5-1 * * * *", "a * * * *"} {
		if _, err := parseCron(expr); err == nil {
			t.Error("accepted", expr)
		}
	}
	if c, _ := parseCron("0 0 30 2 *"); !c.next(from).IsZero() {
		t.Error("February 30")
	}
}

func TestSchedules(t *testing.T) {
	base := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(base, "panel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	m, err := NewManager(db, filepath.Join(base, "services"), &engine.Engine{})
	if err != nil {
		t.Fatal(err)
	}
	// a backup without services needs no engine
	if _, err := db.Exec(`INSERT INTO schedules (kind, service, cron, keep, enabled, next) VALUES ('backup', '', '* * * * *', 2, 1, 1)`); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := m.save(ctx, "", kindBackup, "zstd", 0, nil); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	for i := range 3 {
		if err := m.runDue(ctx, now.Add(time.Duration(i)*2*time.Minute)); err != nil {
			t.Fatal(err)
		}
		m.jobs.Wait()
		time.Sleep(10 * time.Millisecond) // distinct creation times
	}
	// two of the schedule, plus the one made by hand
	entries, err := os.ReadDir(m.backupDir())
	all, err2 := m.schedules()
	if err != nil || err2 != nil || len(entries) != 3 || all[0].Error != "" || all[0].Next <= now.Unix() || all[0].LastRun == 0 {
		t.Fatal(err, err2, len(entries), all)
	}
}
