// Package engine manages the software of the server: container engine, Caddy and Git.
package engine

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"roost-desk/internal/httpx"
)

// runner executes a command, writing its output to out. Tests replace it.
type Runner func(ctx context.Context, out io.Writer, name string, args ...string) error

func ExecRunner(ctx context.Context, out io.Writer, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	// never wait for input: git and apt must fail instead of prompting.
	// Podman must not print its banner about the external compose provider.
	cmd.Env = append(os.Environ(), "DEBIAN_FRONTEND=noninteractive", "GIT_TERMINAL_PROMPT=0",
		"GIT_ALLOW_PROTOCOL=https:ssh", "GIT_SSH_COMMAND=ssh -o BatchMode=yes",
		"PODMAN_COMPOSE_WARNING_LOGS=false")
	cmd.Stdout, cmd.Stderr = out, out
	// a process left in the background must not keep the command waiting
	cmd.WaitDelay = 10 * time.Second
	return cmd.Run()
}

// LogBuffer keeps the end of the output of a long command, safe to read while it runs.
type LogBuffer struct {
	mu  sync.Mutex
	buf []byte
}

const LogLimit = 32 * 1024

func (l *LogBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.buf = append(l.buf, p...)
	if over := len(l.buf) - LogLimit; over > 0 {
		l.buf = l.buf[over:]
	}
	return len(p), nil
}

func (l *LogBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return string(bytes.ToValidUTF8(l.buf, nil))
}

// LegacyProxyName is the Caddy container of earlier versions.
const LegacyProxyName = "rd-proxy"

var engines = []string{"docker", "podman"}

// engine manages the container engine of the machine.
type Engine struct {
	Run       Runner
	Supported bool   // false outside Linux: nothing is executed
	OSRelease string // content of /etc/os-release

	mu         sync.Mutex
	installing bool
	failed     string
	log        *LogBuffer
	found      string    // last engine detected
	foundAt    time.Time // the pages poll: don't ask the engine every time
}

// detect returns the first engine that answers and has Compose.
func (e *Engine) Detect(ctx context.Context) string {
	if !e.Supported {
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
		if e.Run(ctx, io.Discard, name, "info") == nil && e.Run(ctx, io.Discard, name, "compose", "version") == nil {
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

// proxies are the web servers that can route the domains.
var proxies = []struct{ name, unit, bin, flag string }{
	{"caddy", "caddy", "caddy", "version"},
	{"nginx", "nginx", "nginx", "-v"},
	{"apache", "apache2", "apache2ctl", "-v"},
	{"traefik", "traefik", "traefik", "version"},
}

// Proxy returns the web server in use: the first installed one that is running, else
// the first installed one; empty if none is.
func (e *Engine) Proxy(ctx context.Context) string {
	if !e.Supported {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	installed := ""
	for _, p := range proxies {
		if e.Run(ctx, io.Discard, p.bin, p.flag) != nil {
			continue
		}
		if e.Run(ctx, io.Discard, "systemctl", "is-active", "--quiet", p.unit) == nil {
			return p.name
		}
		if installed == "" {
			installed = p.name
		}
	}
	return installed
}

// InstalledProxies returns the web servers installed on the server.
func (e *Engine) InstalledProxies(ctx context.Context) []string {
	if !e.Supported {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var out []string
	for _, p := range proxies {
		if e.Run(ctx, io.Discard, p.bin, p.flag) == nil {
			out = append(out, p.name)
		}
	}
	return out
}

// ProxyUnit is the systemd unit of a web server.
func ProxyUnit(name string) string {
	for _, p := range proxies {
		if p.name == name {
			return p.unit
		}
	}
	return ""
}

// Installing reports whether an installation is running.
func (e *Engine) Installing() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.installing
}

// keepStopped changes the installation of a web server while another one is in use:
// the new one must not take its ports, nor start at boot.
func keepStopped(steps [][]string, unit string) [][]string {
	out := [][]string{{"systemctl", "mask", unit}}
	for _, s := range steps {
		if s[0] != "systemctl" {
			out = append(out, s)
		}
	}
	return append(out, []string{"systemctl", "unmask", unit}, []string{"systemctl", "disable", "--now", unit})
}

// hasGit reports whether git is installed on the server.
func (e *Engine) hasGit(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return e.Supported && e.Run(ctx, io.Discard, "git", "--version") == nil
}

// traefikVersion is the Traefik release installed on the server.
const traefikVersion = "3.8.0"

// traefikUnit runs Traefik as root, which the other web servers do too. Its configuration
// is written with the first routes, in /etc/traefik.
const traefikUnit = `[Unit]
Description=Traefik, managed by roost-desk
After=network-online.target
Wants=network-online.target

[Service]
ExecStart=/usr/local/bin/traefik --configFile=/etc/traefik/traefik.yml
Restart=on-failure

[Install]
WantedBy=multi-user.target
`

// installSteps lists the commands that install git, a web server, or an engine with Compose.
func installSteps(distro, name string) ([][]string, error) {
	if name == "git" && (distro == "ubuntu" || distro == "debian") {
		return [][]string{
			{"apt-get", "update"},
			{"apt-get", "install", "-y", "git"},
		}, nil
	}
	if name == "traefik" && (distro == "ubuntu" || distro == "debian") {
		// no package: the binary of the GitHub release, checked against the release's checksums.
		// It is not enabled here: the routes of the services configure, start and enable it.
		if runtime.GOARCH != "amd64" && runtime.GOARCH != "arm64" {
			return nil, fmt.Errorf("Traefik has no release for %s", runtime.GOARCH)
		}
		v := "traefik_v" + traefikVersion
		base := "https://github.com/traefik/traefik/releases/download/v" + traefikVersion + "/"
		archive := v + "_linux_" + runtime.GOARCH + ".tar.gz"
		script := "cd /var/tmp && curl -fsSLO " + base + archive + " && curl -fsSLO " + base + v + "_checksums.txt" +
			" && sha256sum --ignore-missing -c " + v + "_checksums.txt && tar -xzf " + archive + " traefik" +
			" && install -m 0755 traefik /usr/local/bin/traefik && cat > /etc/systemd/system/traefik.service <<'EOF'\n" + traefikUnit + "EOF\n"
		return [][]string{
			{"apt-get", "update"},
			{"apt-get", "install", "-y", "curl", "ca-certificates"},
			{"sh", "-c", script},
			{"systemctl", "daemon-reload"},
		}, nil
	}
	if distro == "ubuntu" || distro == "debian" {
		var web, unit string
		switch name {
		case "caddy":
			web, unit = "caddy", "caddy"
		case "nginx":
			web, unit = "nginx", "nginx"
		case "apache":
			web, unit = "apache2", "apache2"
		}
		if web != "" {
			install := []string{"apt-get", "install", "-y", web}
			// the others obtain certificates by themselves
			if name == "nginx" || name == "apache" {
				install = append(install, "certbot")
			}
			steps := [][]string{{"apt-get", "update"}, install}
			if name == "apache" {
				steps = append(steps, []string{"a2enmod", "proxy", "proxy_http", "headers", "ssl", "alias"})
			}
			steps = append(steps, []string{"systemctl", "enable", "--now", unit})
			if name == "apache" {
				// loads the modules enabled above
				steps = append(steps, []string{"systemctl", "restart", unit})
			}
			return steps, nil
		}
	}
	// installed disabled: it is enabled from the Firewall page
	if name == "ufw" && (distro == "ubuntu" || distro == "debian") {
		return [][]string{
			{"apt-get", "update"},
			{"apt-get", "install", "-y", "ufw"},
		}, nil
	}
	if name == "postfix" && (distro == "ubuntu" || distro == "debian") {
		return [][]string{
			{"apt-get", "update"},
			{"apt-get", "install", "-y", "postfix", "opendkim", "opendkim-tools", "libsasl2-modules", "ca-certificates"},
			// the package may install without a configuration
			{"touch", "/etc/postfix/main.cf"},
			// closed to the network until it is configured in the panel
			{"postconf", "-e", "inet_interfaces=loopback-only", "mynetworks=127.0.0.0/8 [::1]/128"},
			{"systemctl", "enable", "postfix"},
			{"systemctl", "restart", "postfix"},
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
		append([]string{"apt-get", "install", "-y"}, packages...),
		{"systemctl", "enable", "--now", service},
	}, nil
}

func (e *Engine) state(w http.ResponseWriter, r *http.Request) {
	found := e.Detect(r.Context())
	proxy := e.Proxy(r.Context())
	git := e.hasGit(r.Context())
	e.mu.Lock()
	defer e.mu.Unlock()
	out := struct {
		Supported  bool   `json:"supported"`
		Engine     string `json:"engine"` // empty: none ready
		Proxy      string `json:"proxy"`  // web server; empty: none
		Git        bool   `json:"git"`
		Installing bool   `json:"installing"`
		Error      string `json:"error"`
		Log        string `json:"log"`
	}{Supported: e.Supported, Engine: found, Proxy: proxy, Git: git, Installing: e.installing, Error: e.failed}
	if e.log != nil {
		out.Log = e.log.String()
	}
	httpx.WriteJSON(w, out)
}

func (e *Engine) install(w http.ResponseWriter, r *http.Request) {
	var body struct{ Engine string }
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	if !e.Supported {
		http.Error(w, "installation is only available on Linux", http.StatusServiceUnavailable)
		return
	}
	steps, err := installSteps(osID(e.OSRelease), body.Engine)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	found := e.Detect(r.Context())
	if body.Engine == "git" {
		if e.hasGit(r.Context()) {
			http.Error(w, "Git is already installed", http.StatusConflict)
			return
		}
	} else if body.Engine == "caddy" || body.Engine == "nginx" || body.Engine == "apache" || body.Engine == "traefik" {
		installed := e.InstalledProxies(r.Context())
		if slices.Contains(installed, body.Engine) {
			http.Error(w, "this web server is already installed", http.StatusConflict)
			return
		}
		// they would compete for the same ports: switching is a separate choice
		// Traefik starts only when it is switched to, so it needs no stopping
		if len(installed) > 0 && body.Engine != "traefik" {
			steps = keepStopped(steps, ProxyUnit(body.Engine))
		}
		// the Caddy container of earlier versions would keep ports 80 and 443 busy
		if found != "" {
			e.Run(r.Context(), io.Discard, found, "rm", "-f", LegacyProxyName)
		}
	} else if body.Engine == "postfix" {
		if e.Run(r.Context(), io.Discard, "postconf", "-d", "mail_version") == nil {
			http.Error(w, "Postfix is already installed", http.StatusConflict)
			return
		}
	} else if body.Engine == "ufw" {
		if e.Run(r.Context(), io.Discard, "ufw", "version") == nil {
			http.Error(w, "UFW is already installed", http.StatusConflict)
			return
		}
	} else if found != "" {
		http.Error(w, "a container engine is already installed", http.StatusConflict)
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.installing {
		http.Error(w, "installation already running", http.StatusConflict)
		return
	}
	e.installing, e.failed, e.log = true, "", &LogBuffer{}
	go e.runInstall(steps, e.log)
	w.WriteHeader(http.StatusAccepted)
}

// runInstall outlives the request: closing the browser must not interrupt apt.
func (e *Engine) runInstall(steps [][]string, out *LogBuffer) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	var failed string
	for _, s := range steps {
		fmt.Fprintf(out, "$ %s\n", strings.Join(s, " "))
		if err := e.Run(ctx, out, s[0], s[1:]...); err != nil {
			failed = fmt.Sprintf("%s failed: %v", s[0], err)
			break
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.installing, e.failed = false, failed
}

func (e *Engine) Routes(mux *http.ServeMux, a httpx.Guard) {
	mux.HandleFunc("GET /api/engine", a.Require(e.state))
	mux.HandleFunc("GET /api/software", a.Require(e.serveSoftware))
	mux.HandleFunc("POST /api/engine/install", a.RequireAdmin(e.install))
}
