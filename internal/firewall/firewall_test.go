package firewall

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"roost-desk/internal/engine"
)

func TestFirewall(t *testing.T) {
	var calls []string
	pending, noTimer := false, false
	run := func(_ context.Context, out io.Writer, name string, args ...string) error {
		call := name + " " + strings.Join(args, " ")
		calls = append(calls, call)
		switch {
		case call == "nft list tables":
			io.WriteString(out, "table inet filter\n")
		case call == "iptables -S":
			io.WriteString(out, "-P INPUT DROP\n-A INPUT -i lo -j ACCEPT\n")
		case call == "sshd -T":
			io.WriteString(out, "port 2222\naddressfamily any\n")
		case strings.HasSuffix(call, "ufw status"):
			io.WriteString(out, "Status: inactive\n")
		case strings.HasSuffix(call, "show added"):
			io.WriteString(out, "Added user rules:\nufw allow 2222/tcp\nufw allow 8080/tcp\nufw allow 9000/tcp comment 'x y'\n")
		case strings.Contains(call, "firewalld"), strings.Contains(call, "is-active") && !pending:
			return errors.New("inactive")
		case name == "systemd-run" && noTimer:
			return errors.New("no systemd")
		}
		return nil
	}
	f := New(&engine.Engine{Run: run, Supported: true})
	f.Panel = func() []int { return []int{8080} }
	do := func(h http.HandlerFunc, body string) int {
		calls = nil
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h(w, r)
		return w.Code
	}

	// the rollback is armed before the firewall starts, after the ports are open
	if code := do(f.serveEnabled, `{"enabled":true}`); code != http.StatusNoContent {
		t.Fatal(code, calls)
	}
	all := strings.Join(calls, "\n")
	last := -1
	for _, step := range []string{"ufw allow 2222/tcp", "systemd-run", "ufw --force enable"} {
		i := strings.Index(all, step)
		if i <= last {
			t.Fatal(step, all)
		}
		last = i
	}
	noTimer = true
	if code := do(f.serveEnabled, `{"enabled":true}`); code != http.StatusConflict || strings.Contains(strings.Join(calls, "\n"), "--force enable") {
		t.Fatal("enabled without rollback", calls)
	}

	if code := do(f.serveConfirm, `{}`); code != http.StatusConflict {
		t.Fatal(code)
	}
	pending = true
	if code := do(f.serveConfirm, `{}`); code != http.StatusNoContent {
		t.Fatal(code, calls)
	}

	for _, bad := range []string{
		`{"action":"deny","port":"2222","proto":"tcp"}`,
		`{"action":"deny","port":"8000:9000","proto":"tcp"}`,
		`{"action":"allow","port":"80; reboot"}`,
		`{"action":"allow","port":"70000"}`,
		`{"action":"allow","port":"80","from":"anywhere"}`,
		`{"action":"reset","port":"80"}`,
	} {
		if code := do(f.serveAdd, bad); code != http.StatusConflict {
			t.Error(code, bad)
		}
	}
	if code := do(f.serveAdd, `{"action":"allow","port":"25","proto":"tcp","from":"10.89.0.7/24"}`); code != http.StatusNoContent ||
		calls[len(calls)-1] != "ufw allow from 10.89.0.0/24 to any port 25 proto tcp" {
		t.Fatal(code, calls)
	}

	for _, bad := range []string{`{"rule":"allow 2222/tcp"}`, `{"rule":"allow 8080/tcp"}`, `{"rule":"allow 1/tcp"}`} {
		if code := do(f.serveDelete, bad); code != http.StatusConflict {
			t.Error(code, bad)
		}
	}
	if code := do(f.serveDelete, `{"rule":"allow 9000/tcp comment 'x y'"}`); code != http.StatusNoContent ||
		calls[len(calls)-1] != "ufw --force delete allow 9000/tcp" {
		t.Fatal(code, calls)
	}

	// the panel moves: the new port is opened once, the old rules removed
	ctx := context.Background()
	if added, err := f.Open(ctx, 8080); added || err != nil {
		t.Fatal(added, err)
	}
	if added, err := f.Open(ctx, 9100); !added || err != nil || calls[len(calls)-1] != "ufw allow 9100/tcp" {
		t.Fatal(added, err, calls)
	}
	if err := f.Close(ctx, 8080); err != nil || calls[len(calls)-1] != "ufw --force delete allow 8080/tcp" {
		t.Fatal(err, calls)
	}

	found := f.detect(context.Background())
	if found[0].Name != "UFW" || !found[0].Installed || found[0].Active || found[1].Active ||
		!strings.Contains(found[2].Detail, "inet filter") || !found[3].Active || !strings.Contains(found[3].Detail, "1 rules") {
		t.Fatal(found)
	}

	l := parseListeners(`tcp LISTEN 0 4096 0.0.0.0:5432 0.0.0.0:* users:(("docker-proxy",pid=1,fd=4))
tcp LISTEN 0 4096 [::]:5432 [::]:* users:(("docker-proxy",pid=2,fd=4))
udp UNCONN 0 0 127.0.0.53%lo:53 0.0.0.0:* users:(("systemd-resolve",pid=3,fd=14))
`)
	if len(l) != 2 || !l[0].Local || l[0].Port != 53 || !l[1].Docker {
		t.Fatal(l)
	}
}

// UFW drops the traffic of Podman containers: the panel adds rules for each bridge
func TestAllowContainers(t *testing.T) {
	var calls []string
	run := func(_ context.Context, out io.Writer, name string, args ...string) error {
		call := name + " " + strings.Join(args, " ")
		calls = append(calls, call)
		switch {
		case strings.HasPrefix(call, "podman network ls"):
			io.WriteString(out, "podman\nroost-desk\nlan\n")
		case strings.HasPrefix(call, "podman network inspect"):
			io.WriteString(out, "podman0\npodman1\neth0\n")
		}
		return nil
	}
	if err := New(&engine.Engine{Run: run, Supported: true}).AllowContainers(context.Background()); err != nil {
		t.Fatal(err)
	}
	all := strings.Join(calls, "\n")
	for _, want := range []string{"ufw route allow in on podman0", "ufw allow in on podman1 to any port 53"} {
		if !strings.Contains(all, want) {
			t.Error("missing", want, all)
		}
	}
	if strings.Contains(all, "on eth0") {
		t.Error("a card of the server was opened", all)
	}
	if got := strings.Join(deleteArgs("route allow in on podman0"), " "); got != "--force route delete allow in on podman0" {
		t.Error(got)
	}
}
