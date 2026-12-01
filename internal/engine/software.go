package engine

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"roost-desk/internal/httpx"
)

type software struct {
	Name      string `json:"name"`
	Installed bool   `json:"installed"`
	Version   string `json:"version"`
	Compose   string `json:"compose"` // engines only; empty: Compose not available
	Service   string `json:"service"` // systemd state, empty if there is no service or it's unknown
}

var softwareList = []struct {
	name, unit string
	version    []string
	compose    bool
}{
	{name: "Docker", unit: "docker", version: []string{"docker", "--version"}, compose: true},
	// Podman has no daemon: this unit restarts the containers at boot
	{name: "Podman", unit: "podman-restart", version: []string{"podman", "--version"}, compose: true},
	{name: "Caddy", unit: "caddy", version: []string{"caddy", "version"}},
	// nginx prints its version on the error output, captured too
	{name: "nginx", unit: "nginx", version: []string{"nginx", "-v"}},
	{name: "Apache", unit: "apache2", version: []string{"apache2ctl", "-v"}},
	{name: "Traefik", unit: "traefik", version: []string{"traefik", "version"}},
	{name: "Postfix", unit: "postfix", version: []string{"postconf", "-d", "mail_version"}},
	{name: "UFW", version: []string{"ufw", "version"}},
	{name: "Git", version: []string{"git", "--version"}},
}

// firstLine runs a command and returns the first line of its output.
func (e *Engine) firstLine(ctx context.Context, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var out LogBuffer
	err := e.Run(ctx, &out, args[0], args[1:]...)
	line, _, _ := strings.Cut(strings.TrimSpace(out.String()), "\n")
	return line, err
}

func (e *Engine) inspect(ctx context.Context) []software {
	out := make([]software, len(softwareList))
	var wg sync.WaitGroup
	for i, item := range softwareList {
		out[i].Name = item.name
		wg.Go(func() {
			s := &out[i]
			version, err := e.firstLine(ctx, item.version...)
			if err != nil {
				return
			}
			s.Installed, s.Version = true, version
			if item.compose {
				if v, err := e.firstLine(ctx, item.version[0], "compose", "version"); err == nil {
					s.Compose = v
				}
			}
			if item.unit != "" {
				// is-active exits with an error for stopped units, but still prints the state
				state, _ := e.firstLine(ctx, "systemctl", "is-active", item.unit)
				s.Service = state
			}
		})
	}
	wg.Wait()
	return out
}

func (e *Engine) serveSoftware(w http.ResponseWriter, r *http.Request) {
	if !e.Supported {
		http.Error(w, "software detection is only available on Linux", http.StatusServiceUnavailable)
		return
	}
	httpx.WriteJSON(w, e.inspect(r.Context()))
}
