package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// runner executes a command, writing its output to out. Tests replace it.
type runner func(ctx context.Context, out io.Writer, name string, args ...string) error

func execRunner(ctx context.Context, out io.Writer, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	// never wait for input: git and apt must fail instead of prompting
	cmd.Env = append(os.Environ(), "DEBIAN_FRONTEND=noninteractive", "GIT_TERMINAL_PROMPT=0",
		"GIT_ALLOW_PROTOCOL=https:ssh", "GIT_SSH_COMMAND=ssh -o BatchMode=yes")
	cmd.Stdout, cmd.Stderr = out, out
	return cmd.Run()
}

// logBuffer keeps the end of the output of a long command, safe to read while it runs.
type logBuffer struct {
	mu  sync.Mutex
	buf []byte
}

const logLimit = 32 * 1024

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.buf = append(l.buf, p...)
	if over := len(l.buf) - logLimit; over > 0 {
		l.buf = l.buf[over:]
	}
	return len(p), nil
}

func (l *logBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return string(bytes.ToValidUTF8(l.buf, nil))
}

var engines = []string{"docker", "podman"}

// engine manages the container engine of the machine.
type engine struct {
	run       runner
	supported bool   // false outside Linux: nothing is executed
	osRelease string // content of /etc/os-release

	mu         sync.Mutex
	installing bool
	failed     string
	log        *logBuffer
	found      string    // last engine detected
	foundAt    time.Time // the pages poll: don't ask the engine every time
}

// detect returns the first engine that answers and has Compose.
func (e *engine) detect(ctx context.Context) string {
	if !e.supported {
		return ""
	}
	e.mu.Lock()
	found, at := e.found, e.foundAt
	e.mu.Unlock()
	if found != "" && time.Since(at) < 30*time.Second {
		return found
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	for _, name := range engines {
		if e.run(ctx, io.Discard, name, "info") == nil && e.run(ctx, io.Discard, name, "compose", "version") == nil {
			e.mu.Lock()
			e.found, e.foundAt = name, time.Now()
			e.mu.Unlock()
			return name
		}
	}
	return ""
}

func osID(osRelease string) string {
	for _, line := range strings.Split(osRelease, "\n") {
		if v, ok := strings.CutPrefix(line, "ID="); ok {
			return strings.Trim(v, `"' `)
		}
	}
	return ""
}

// hasCaddy reports whether Caddy is installed on the server.
func (e *engine) hasCaddy(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return e.supported && e.run(ctx, io.Discard, "caddy", "version") == nil
}

// installSteps lists the commands that install Caddy, or an engine with Compose and git.
func installSteps(distro, name string) ([][]string, error) {
	if name == "caddy" && (distro == "ubuntu" || distro == "debian") {
		return [][]string{
			{"apt-get", "update"},
			{"apt-get", "install", "-y", "caddy"},
			{"systemctl", "enable", "--now", "caddy"},
		}, nil
	}
	var packages []string
	switch {
	case distro == "ubuntu" && name == "docker":
		packages = []string{"docker.io", "docker-compose-v2", "docker-buildx"}
	case distro == "debian" && name == "docker":
		packages = []string{"docker.io", "docker-cli", "docker-compose", "docker-buildx"}
	case (distro == "ubuntu" || distro == "debian") && name == "podman":
		packages = []string{"podman", "podman-compose", "aardvark-dns"}
	default:
		return nil, fmt.Errorf("automatic installation of %q is not available on %q: only Ubuntu and Debian", name, distro)
	}
	service := "docker.service"
	if name == "podman" {
		service = "podman-restart.service" // restarts the containers at boot
	}
	return [][]string{
		{"apt-get", "update"},
		append([]string{"apt-get", "install", "-y", "git"}, packages...),
		{"systemctl", "enable", "--now", service},
	}, nil
}

func (e *engine) state(w http.ResponseWriter, r *http.Request) {
	found := e.detect(r.Context())
	caddy := e.hasCaddy(r.Context())
	e.mu.Lock()
	defer e.mu.Unlock()
	out := struct {
		Supported  bool   `json:"supported"`
		Engine     string `json:"engine"` // empty: none ready
		Caddy      bool   `json:"caddy"`
		Installing bool   `json:"installing"`
		Error      string `json:"error"`
		Log        string `json:"log"`
	}{Supported: e.supported, Engine: found, Caddy: caddy, Installing: e.installing, Error: e.failed}
	if e.log != nil {
		out.Log = e.log.String()
	}
	writeJSON(w, out)
}

func (e *engine) install(w http.ResponseWriter, r *http.Request) {
	var body struct{ Engine string }
	if !readJSON(w, r, &body) {
		return
	}
	if !e.supported {
		http.Error(w, "installation is only available on Linux", http.StatusServiceUnavailable)
		return
	}
	steps, err := installSteps(osID(e.osRelease), body.Engine)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	found := e.detect(r.Context())
	if body.Engine == "caddy" {
		if e.hasCaddy(r.Context()) {
			http.Error(w, "Caddy is already installed", http.StatusConflict)
			return
		}
		// the Caddy container of earlier versions would keep ports 80 and 443 busy
		if found != "" {
			e.run(r.Context(), io.Discard, found, "rm", "-f", legacyName)
		}
	} else if found != "" {
		http.Error(w, "a container engine is already installed", http.StatusConflict)
		return
	}
	// Caddy is mandatory: installing an engine brings it too
	if body.Engine != "caddy" && !e.hasCaddy(r.Context()) {
		more, err := installSteps(osID(e.osRelease), "caddy")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		steps = append(steps, more[1:]...) // the package list is already updated
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.installing {
		http.Error(w, "installation already running", http.StatusConflict)
		return
	}
	e.installing, e.failed, e.log = true, "", &logBuffer{}
	go e.runInstall(steps, e.log)
	w.WriteHeader(http.StatusAccepted)
}

// runInstall outlives the request: closing the browser must not interrupt apt.
func (e *engine) runInstall(steps [][]string, out *logBuffer) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	var failed string
	for _, s := range steps {
		fmt.Fprintf(out, "$ %s\n", strings.Join(s, " "))
		if err := e.run(ctx, out, s[0], s[1:]...); err != nil {
			failed = fmt.Sprintf("%s failed: %v", s[0], err)
			break
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.installing, e.failed = false, failed
}
