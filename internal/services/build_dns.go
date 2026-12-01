package services

import (
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"

	"roost-desk/internal/httpx"
)

// Server Settings can choose the DNS of the builds; without a choice the engine decides.
// Podman gets it through --podman-build-args, since podman-compose doesn't forward build DNS
// settings (containers/podman-compose#1027). Docker keeps its DNS in the daemon
// configuration, which the panel doesn't change.

const maxBuildDNS = 3

// parseBuildDNS checks the servers chosen in Server Settings: IP addresses, separated by commas
// or spaces. An empty list means the automatic choice.
func parseBuildDNS(text string) ([]string, error) {
	var out []string
	for _, field := range strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' }) {
		ip := net.ParseIP(field)
		if ip == nil {
			return nil, fmt.Errorf("%q is not an IP address", field)
		}
		if ip.IsLoopback() || ip.IsUnspecified() {
			return nil, fmt.Errorf("%s can't be reached from a build", field)
		}
		out = append(out, ip.String())
	}
	if len(out) > maxBuildDNS {
		return nil, fmt.Errorf("at most %d servers", maxBuildDNS)
	}
	return out, nil
}

// savedBuildDNS returns the servers chosen in Server Settings; empty means automatic.
func (m *Manager) savedBuildDNS() ([]string, error) {
	var text string
	err := m.db.QueryRow(`SELECT value FROM settings WHERE name = 'build_dns'`).Scan(&text)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return parseBuildDNS(text)
}

// podmanBuildDNS is the option that gives the build its resolvers. It applies only to Podman.
func podmanBuildDNS(bin string, servers []string) []string {
	if bin != "podman" || len(servers) == 0 {
		return nil
	}
	return []string{"--podman-build-args=--dns=" + strings.Join(servers, ",")}
}

type buildDNSSettings struct {
	Servers []string `json:"servers"` // empty: the default of the engine
}

func (m *Manager) serveBuildDNS(w http.ResponseWriter, _ *http.Request) {
	saved, err := m.savedBuildDNS()
	if err != nil {
		internalError(w, err)
		return
	}
	// an empty list is sent as [], not null: the page reads its length
	if saved == nil {
		saved = []string{}
	}
	httpx.WriteJSON(w, buildDNSSettings{saved})
}

func (m *Manager) serveSetBuildDNS(w http.ResponseWriter, r *http.Request) {
	var body buildDNSSettings
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	servers, err := parseBuildDNS(strings.Join(body.Servers, ","))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if _, err := m.db.Exec(`INSERT INTO settings (name, value) VALUES ('build_dns', ?)
		ON CONFLICT (name) DO UPDATE SET value = excluded.value`, strings.Join(servers, ",")); err != nil {
		internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
