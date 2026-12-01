package engine

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestEngineInstallLeavesCaddyToTheUser(t *testing.T) {
	// nothing is installed: every check fails, every installation step succeeds
	var mu sync.Mutex
	var calls []string
	done := make(chan struct{})
	run := func(_ context.Context, _ io.Writer, name string, args ...string) error {
		call := name + " " + strings.Join(args, " ")
		if call == "caddy version" || strings.HasSuffix(call, " -v") || strings.HasSuffix(call, " info") {
			return errors.New("not found")
		}
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, call)
		if call == "systemctl enable --now docker.service" {
			close(done)
		}
		return nil
	}
	e := &Engine{Run: run, Supported: true, OSRelease: "ID=ubuntu\n"}
	r := httptest.NewRequest("POST", "/api/engine/install", strings.NewReader(`{"engine":"docker"}`))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	e.install(w, r)
	if w.Code != http.StatusAccepted {
		t.Fatal(w.Code, w.Body)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("engine not installed")
	}
	mu.Lock()
	defer mu.Unlock()
	if slices.ContainsFunc(calls, func(c string) bool { return strings.Contains(c, "caddy") || strings.Contains(c, "git") }) {
		t.Fatal(calls)
	}
}

func TestSecondWebServerStaysStopped(t *testing.T) {
	steps, err := installSteps("debian", "apache")
	if err != nil {
		t.Fatal(err)
	}
	var calls []string
	for _, s := range keepStopped(steps, "apache2") {
		calls = append(calls, strings.Join(s, " "))
	}
	all := strings.Join(calls, "; ")
	if calls[0] != "systemctl mask apache2" || calls[len(calls)-1] != "systemctl disable --now apache2" ||
		strings.Contains(all, "enable --now") || strings.Contains(all, "restart") || !strings.Contains(all, "apt-get install -y apache2 certbot") {
		t.Fatal(all)
	}
}

func TestInstallSteps(t *testing.T) {
	for _, name := range []string{"caddy", "nginx", "apache", "git"} {
		if _, err := installSteps("debian", name); err != nil {
			t.Error(err)
		}
	}
	// the download needs curl and the certificates of the authorities
	if steps, err := installSteps("debian", "traefik"); err == nil &&
		(len(steps) < 3 || strings.Join(steps[1], " ") != "apt-get install -y curl ca-certificates" || steps[2][0] != "sh") {
		t.Error(steps)
	}
	if _, err := installSteps("fedora", "docker"); err == nil {
		t.Error("fedora accepted")
	}
	if _, err := installSteps(osID("NAME=x\nID=ubuntu\n"), "podman"); err != nil {
		t.Error(err)
	}
}
