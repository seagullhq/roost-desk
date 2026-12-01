package services

import (
	"net/http"
	"slices"
	"strings"

	"roost-desk/internal/httpx"
)

// The main container is the one a service is named after: its row stands for it and
// the others are its sub-services. In the generated files it is "app". A Compose file
// of the user has no such notion: the user chooses it, else the container receiving
// the domain, else a guess.

// images of database servers
var databaseImages = []string{
	"postgres", "postgis", "pgvector", "timescaledb", "mysql", "mariadb", "percona", "percona-server", "mongo", "redis", "valkey", "keydb",
	"dragonfly", "clickhouse", "clickhouse-server", "influxdb", "elasticsearch", "opensearch", "couchdb", "cassandra", "neo4j",
	"meilisearch", "qdrant", "cockroach",
}

// images that support an application and aren't it, besides the databases
var infrastructure = []string{"memcached", "rabbitmq", "adminer", "pgadmin4", "phpmyadmin", "mailpit", "mailhog"}

var proxies = []string{"nginx", "traefik", "caddy", "haproxy", "envoy"}

// imageBase is "pgvector" for "docker.io/pgvector/pgvector:pg17".
func imageBase(image string) string {
	image = image[strings.LastIndex(image, "/")+1:]
	if i := strings.IndexAny(image, ":@"); i >= 0 {
		image = image[:i]
	}
	return image
}

// guessMain picks the container that is the application of a project, or none when
// in doubt: all of them are listed then.
func guessMain(id string, containers []container) string {
	if len(containers) == 1 {
		return containers[0].Name
	}
	keep := func(list []container, drop func(container) bool) []container {
		return slices.DeleteFunc(slices.Clone(list), drop)
	}
	candidates := keep(containers, func(c container) bool {
		name := strings.ToLower(c.Name)
		return slices.Contains(databaseImages, imageBase(c.Image)) || slices.Contains(infrastructure, imageBase(c.Image)) ||
			slices.Contains([]string{"db", "database", "cache", "broker", "worker", "cron", "scheduler", "seed", "init", "migrate", "migrations"}, name)
	})
	// a proxy is the application only when there is nothing else
	if others := keep(candidates, func(c container) bool {
		return c.Name == "proxy" || slices.Contains(proxies, imageBase(c.Image))
	}); len(others) > 0 {
		candidates = others
	}
	if len(candidates) == 1 {
		return candidates[0].Name
	}
	for _, name := range []string{id, id + "-server", id + "-app", "app", "web", "webserver", "server", "frontend"} {
		for _, c := range candidates {
			if c.Name == name {
				return name
			}
		}
	}
	return ""
}

// databasesIn lists the database servers among the containers of a service. A
// database template is itself the database: it is listed as a service.
func databasesIn(s service, containers []container) (out []container) {
	if databaseTemplates[s.Spec.Template] {
		return nil
	}
	for _, c := range containers {
		if slices.Contains(databaseImages, imageBase(c.Image)) {
			out = append(out, c)
		}
	}
	return out
}

// mainContainer is empty when a project has no recognisable one.
func mainContainer(s service, containers []container) string {
	if !ownCompose(s.Spec) {
		return "app"
	}
	// a choice that left the Compose file no longer counts
	if s.Main != "" && (len(containers) == 0 || slices.ContainsFunc(containers, func(c container) bool { return c.Name == s.Main })) {
		return s.Main
	}
	if s.Spec.Domain != "" {
		return s.Spec.Expose
	}
	return guessMain(s.ID, containers)
}

// serveMain stores the main container chosen by the user; empty goes back to the
// automatic one. Nothing is deployed again.
func (m *Manager) serveMain(w http.ResponseWriter, r *http.Request) {
	var body struct{ Container *string }
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	if body.Container == nil || *body.Container != "" && !composeName.MatchString(*body.Container) {
		http.Error(w, "choose a container", http.StatusBadRequest)
		return
	}
	s, ok, err := m.get(r.PathValue("id"))
	if err != nil {
		internalError(w, err)
		return
	}
	if !ok {
		http.Error(w, "service not found", http.StatusNotFound)
		return
	}
	if !ownCompose(s.Spec) {
		http.Error(w, "the main container of this service is fixed", http.StatusBadRequest)
		return
	}
	changed(w, "service not found")(m.db.Exec(`UPDATE services SET main = ? WHERE id = ?`, *body.Container, s.ID))
}

func migrateMain(db querier) error {
	var done int
	if err := db.QueryRow(`SELECT count(*) FROM pragma_table_info('services') WHERE name = 'main'`).Scan(&done); err != nil || done > 0 {
		return err
	}
	_, err := db.Exec(`ALTER TABLE services ADD COLUMN main TEXT NOT NULL DEFAULT ''`)
	return err
}
