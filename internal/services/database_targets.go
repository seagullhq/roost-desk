package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// DatabaseTarget is a database server of a service the database manager can open.
type DatabaseTarget struct {
	Service   string `json:"service"`
	Container string `json:"container"`
	Engine    string `json:"engine"` // postgres or mysql
	Image     string `json:"image"`
	Running   bool   `json:"running"`
}

// DatabaseEndpoint is where a running database listens, and what its container says
// about the user and database to sign in with. Passwords are not read.
type DatabaseEndpoint struct {
	Engine    string
	Addresses []string // of the container, on the networks of the host
	User      string
	Database  string
}

var databaseEngines = map[string]string{
	"postgres": "postgres", "postgis": "postgres", "pgvector": "postgres", "timescaledb": "postgres",
	"mysql": "mysql", "mariadb": "mysql", "percona": "mysql", "percona-server": "mysql",
}

// Databases lists the database servers inside the services, or being one.
func (m *Manager) Databases(ctx context.Context) ([]DatabaseTarget, error) {
	all, err := m.list()
	if err != nil {
		return nil, err
	}
	containers := m.containers(ctx, m.engine.Detect(ctx))
	out := []DatabaseTarget{}
	for _, s := range all {
		for _, c := range containers[s.ID] {
			if engine := databaseEngines[imageBase(c.Image)]; engine != "" {
				out = append(out, DatabaseTarget{s.ID, c.Name, engine, c.Image, c.State == "running"})
			}
		}
	}
	return out, nil
}

// DatabaseEndpoint finds the address of a running database of the panel.
func (m *Manager) DatabaseEndpoint(ctx context.Context, service, container string) (DatabaseEndpoint, error) {
	var out DatabaseEndpoint
	all, err := m.Databases(ctx)
	if err != nil {
		return out, err
	}
	// only targets of the list: names never reach the engine otherwise
	for _, t := range all {
		if t.Service == service && t.Container == container {
			out.Engine = t.Engine
			if !t.Running {
				return out, errors.New("the database is stopped: start the service first")
			}
		}
	}
	if out.Engine == "" {
		return out, errors.New("database not found")
	}
	bin := m.engine.Detect(ctx)
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var ids bytes.Buffer
	if err := m.engine.Run(ctx, &ids, bin, "ps", "-q", "--filter", "label=com.docker.compose.project=rd-"+service,
		"--filter", "label=com.docker.compose.service="+container); err != nil {
		return out, err
	}
	found := strings.Fields(ids.String())
	if len(found) == 0 {
		return out, errors.New("the container of the database is not running")
	}
	var buf bytes.Buffer
	// one line of JSON each: understood by Docker and Podman
	if err := m.engine.Run(ctx, &buf, bin, "inspect", "--type", "container", "--format",
		`{{json .NetworkSettings.Networks}}`+"\n"+`{{json .Config.Env}}`, found[len(found)-1]); err != nil {
		return out, err
	}
	for line := range strings.Lines(buf.String()) {
		var networks map[string]struct{ IPAddress string }
		var env []string
		switch line = strings.TrimSpace(line); {
		case strings.HasPrefix(line, "{") && json.Unmarshal([]byte(line), &networks) == nil:
			for _, n := range networks {
				if n.IPAddress != "" {
					out.Addresses = append(out.Addresses, n.IPAddress)
				}
			}
		case strings.HasPrefix(line, "[") && json.Unmarshal([]byte(line), &env) == nil:
			vars := map[string]string{}
			for _, pair := range env {
				name, value, _ := strings.Cut(pair, "=")
				vars[name] = value
			}
			first := func(names ...string) string {
				for _, n := range names {
					if vars[n] != "" {
						return vars[n]
					}
				}
				return ""
			}
			if out.Engine == "postgres" {
				out.User = first("POSTGRES_USER")
				if out.User == "" {
					out.User = "postgres"
				}
				out.Database = first("POSTGRES_DB")
				if out.Database == "" {
					out.Database = out.User
				}
			} else {
				out.User = first("MARIADB_USER", "MYSQL_USER")
				if out.User == "" {
					out.User = "root"
				}
				out.Database = first("MARIADB_DATABASE", "MYSQL_DATABASE")
			}
		}
	}
	if len(out.Addresses) == 0 {
		return out, errors.New("the database has no network address on this server")
	}
	return out, nil
}
