package panel

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

type fakeFirewall struct{ calls []string }

func (f *fakeFirewall) Open(_ context.Context, port int) (bool, error) {
	f.calls = append(f.calls, fmt.Sprint("open ", port))
	return true, nil
}

func (f *fakeFirewall) Close(_ context.Context, port int) error {
	f.calls = append(f.calls, fmt.Sprint("close ", port))
	return nil
}

func TestPort(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE settings (name TEXT PRIMARY KEY, value INTEGER NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	fw := &fakeFirewall{}
	server := &http.Server{Handler: http.NotFoundHandler()}
	defer server.Close()
	p, err := New(db, "", server, fw)
	if err != nil || p.current != DefaultPort {
		t.Fatal(p, err)
	}
	// real listeners on free ports, whatever number is asked
	p.listen = func(int) (net.Listener, error) { return net.Listen("tcp", "127.0.0.1:0") }
	p.SSH = func(context.Context) []int { return []int{2222} }
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, bad := range []int{80, 2222, 6000, 70000, DefaultPort} {
		if p.change(ctx, bad) == nil {
			t.Error("accepted", bad)
		}
	}
	if err := p.change(ctx, 9000); err != nil {
		t.Fatal(err)
	}
	if _, err := p.confirm(ctx, DefaultPort); err == nil {
		t.Fatal("confirmed through the old port")
	}
	p.cancel(ctx)
	if fmt.Sprint(p.Ports(), fw.calls) != "[8080] [open 9000 close 9000]" {
		t.Fatal(p.Ports(), fw.calls)
	}

	fw.calls = nil
	if err := p.change(ctx, 9001); err != nil {
		t.Fatal(err)
	}
	if _, err := p.confirm(ctx, 9001); err != nil || fmt.Sprint(p.Ports(), fw.calls) != "[9001] [open 9001 close 8080]" {
		t.Fatal(err, p.Ports(), fw.calls)
	}
	again, err := New(db, "", server, fw)
	if err != nil || again.current != 9001 {
		t.Fatal(again, err)
	}
	if fixed, err := New(db, "9100", server, fw); err != nil || fixed.current != 9100 || fixed.change(ctx, 9200) == nil {
		t.Fatal(fixed, err)
	}

	// without a confirmation the change is undone
	p.wait = 10 * time.Millisecond
	if err := p.change(ctx, 9002); err != nil {
		t.Fatal(err)
	}
	for start := time.Now(); len(p.Ports()) != 1; time.Sleep(5 * time.Millisecond) {
		if time.Since(start) > 2*time.Second {
			t.Fatal("not reverted")
		}
	}
}
