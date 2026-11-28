package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const (
	network    = "roost-desk"                // lets the services reach each other
	caddyImage = "docker.io/library/caddy:2" // serves the static sites
)

// serviceSpec is what the user asks for.
type serviceSpec struct {
	Type        string `json:"type"` // static, image, compose, template, git
	Name        string `json:"name"`
	Environment string `json:"environment"`
	Project     string `json:"project"`
	Domain      string `json:"domain"` // empty: reachable only by other containers
	Port        int    `json:"port"`   // port inside the container that the proxy calls

	Folder   string `json:"folder,omitempty"`  // static
	Image    string `json:"image,omitempty"`   // image
	Compose  string `json:"compose,omitempty"` // compose
	Expose   string `json:"expose,omitempty"`  // compose: service that receives the domain
	Template string `json:"template,omitempty"`
	Repo     string `json:"repo,omitempty"` // git
	Branch   string `json:"branch,omitempty"`

	// set by the server, never taken from the request: loopback port used by Caddy
	HostPort int `json:"hostPort,omitempty"`
}

var (
	serviceName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,38}[a-z0-9])?$`)
	domainName  = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)*[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)
	imageName   = regexp.MustCompile(`^[a-z0-9]+([._\-/:][a-z0-9]+)*(:\w[\w.-]{0,127})?(@sha256:[a-f0-9]{64})?$`)
	// https without credentials, or SSH as user@host:path; neither can start with a dash
	repoURL     = regexp.MustCompile(`^(https://[A-Za-z0-9][^\s/@]*(/[^\s@]+)+|[A-Za-z0-9_][\w.-]*@[A-Za-z0-9][\w.-]*:[\w~./-]+)$`)
	branchName  = regexp.MustCompile(`^\w[\w./-]*$`)
	composeName = regexp.MustCompile(`^[A-Za-z0-9][\w.-]*$`)
)

// templates and the port their web interface or database listens on
var templatePorts = map[string]int{"wordpress": 80, "ghost": 2368, "uptime-kuma": 3001, "postgres": 5432, "mariadb": 3306, "redis": 6379}

var databaseTemplates = map[string]bool{"postgres": true, "mariadb": true, "redis": true}

// normalize cleans the spec and rejects anything unexpected. Fields of other types are dropped.
func (s serviceSpec) normalize() (serviceSpec, error) {
	out := serviceSpec{
		Type: s.Type, Name: s.Name, Environment: s.Environment, Port: s.Port,
		Project: strings.TrimSpace(s.Project), Domain: strings.ToLower(strings.TrimSpace(s.Domain)),
	}
	if !serviceName.MatchString(out.Name) {
		return out, errors.New("name: lowercase letters, digits and dashes, at most 40")
	}
	switch out.Environment {
	case "Production", "Staging", "Preview":
	default:
		return out, errors.New("unknown environment")
	}
	if out.Project == "" {
		out.Project = "Default"
	}
	if len(out.Project) > 60 {
		return out, errors.New("project name too long")
	}
	if out.Domain != "" && (len(out.Domain) > 253 || !domainName.MatchString(out.Domain)) {
		return out, errors.New("invalid domain")
	}

	switch out.Type {
	case "static":
		out.Folder, out.Port = filepath.Clean(strings.TrimSpace(s.Folder)), 80
		// a colon would change the meaning of the volume definition
		if !filepath.IsAbs(out.Folder) || out.Folder == filepath.VolumeName(out.Folder)+string(filepath.Separator) ||
			strings.Contains(strings.TrimPrefix(out.Folder, filepath.VolumeName(out.Folder)), ":") {
			return out, errors.New("folder: an absolute path other than the filesystem root")
		}
		if out.Domain == "" {
			return out, errors.New("a static site needs a domain")
		}
	case "image":
		out.Image = strings.TrimSpace(s.Image)
		if !imageName.MatchString(out.Image) {
			return out, errors.New("invalid image name")
		}
	case "compose":
		out.Compose, out.Expose = s.Compose, strings.TrimSpace(s.Expose)
		if strings.TrimSpace(out.Compose) == "" || len(out.Compose) > 64*1024 {
			return out, errors.New("compose file: required, at most 64 KB")
		}
		if out.Domain != "" && !composeName.MatchString(out.Expose) {
			return out, errors.New("enter the Compose service that receives the domain")
		}
	case "template":
		port, ok := templatePorts[s.Template]
		if !ok {
			return out, errors.New("unknown template")
		}
		out.Template, out.Port = s.Template, port
		if databaseTemplates[s.Template] && out.Domain != "" {
			return out, errors.New("databases can't have a domain: the proxy serves only web traffic")
		}
	case "git":
		out.Repo, out.Branch = strings.TrimSpace(s.Repo), strings.TrimSpace(s.Branch)
		if !repoURL.MatchString(out.Repo) {
			return out, errors.New("repository: https://host/owner/repo without credentials, or git@host:owner/repo")
		}
		if !branchName.MatchString(out.Branch) || strings.Contains(out.Branch, "..") {
			return out, errors.New("invalid branch name")
		}
	default:
		return out, errors.New("unknown service type")
	}
	if out.Port < 1 || out.Port > 65535 {
		return out, errors.New("port between 1 and 65535")
	}
	return out, nil
}

// qualified adds the Docker Hub registry to short image names: Podman doesn't guess it.
func qualified(image string) string {
	first, _, hasSlash := strings.Cut(image, "/")
	switch {
	case !hasSlash:
		return "docker.io/library/" + image
	case !strings.ContainsAny(first, ".:") && first != "localhost":
		return "docker.io/" + image
	}
	return image
}

type obj = map[string]any

// literal stops Compose from expanding variables in a value.
func literal(s string) string { return strings.ReplaceAll(s, "$", "$$") }

func restartPolicy(engine string) string {
	if engine == "podman" {
		return "always" // the only policy podman-restart.service applies at boot
	}
	return "unless-stopped"
}

// exposed attaches a service to the shared network under its name for the other services.
func exposed(id string) obj {
	return obj{"default": obj{}, network: obj{"aliases": []string{"rd-" + id}}}
}

var sharedNetwork = obj{network: obj{"external": true, "name": network}}

// published makes the web port reachable from the server itself only, for Caddy.
func published(s serviceSpec) []string {
	return []string{"127.0.0.1:" + strconv.Itoa(s.HostPort) + ":" + strconv.Itoa(s.Port)}
}

// composeFiles returns the files of a service: compose.yaml, plus an override for raw
// Compose files. Generated files are JSON, which is valid YAML and needs no escaping.
func composeFiles(id string, s serviceSpec, engine string, secrets map[string]string) (map[string][]byte, error) {
	restart := restartPolicy(engine)
	if s.Type == "compose" {
		files := map[string][]byte{"compose.yaml": []byte(s.Compose)}
		if s.Domain == "" {
			return files, nil
		}
		b, err := json.MarshalIndent(obj{"services": obj{s.Expose: obj{"networks": exposed(id), "ports": published(s)}}, "networks": sharedNetwork}, "", "  ")
		files["compose.override.yaml"] = b
		return files, err
	}

	app := obj{"restart": restart, "networks": exposed(id)}
	if s.Domain != "" {
		app["ports"] = published(s)
	}
	services := obj{"app": app}
	volumes := obj{}
	volume := func(svc obj, name, path string) {
		volumes[name] = obj{}
		svc["volumes"] = []string{name + ":" + path}
	}
	password := func(key string) string {
		if secrets[key] == "" {
			secrets[key] = rand.Text()
		}
		return secrets[key]
	}

	switch s.Type {
	case "static":
		app["image"] = caddyImage
		app["command"] = []string{"caddy", "file-server", "--root", "/site", "--listen", ":80"}
		app["volumes"] = []string{literal(s.Folder) + ":/site:ro"}
	case "image":
		app["image"] = qualified(s.Image)
	case "git":
		app["build"] = "./source"
		app["environment"] = obj{"PORT": strconv.Itoa(s.Port)}
	case "template":
		switch s.Template {
		case "wordpress":
			pass := password("databasePassword")
			app["image"] = "docker.io/library/wordpress:6"
			app["environment"] = obj{"WORDPRESS_DB_HOST": "db", "WORDPRESS_DB_USER": "app", "WORDPRESS_DB_PASSWORD": pass, "WORDPRESS_DB_NAME": "app"}
			volume(app, "site", "/var/www/html")
			db := obj{"image": "docker.io/library/mariadb:11", "restart": restart,
				"environment": obj{"MARIADB_USER": "app", "MARIADB_PASSWORD": pass, "MARIADB_DATABASE": "app", "MARIADB_RANDOM_ROOT_PASSWORD": "1"}}
			volume(db, "database", "/var/lib/mysql")
			services["db"] = db
		case "ghost":
			pass := password("databasePassword")
			url := "http://localhost:2368"
			if s.Domain != "" {
				url = "https://" + s.Domain
			}
			app["image"] = "docker.io/library/ghost:6"
			app["environment"] = obj{"url": url, "database__client": "mysql", "database__connection__host": "db",
				"database__connection__user": "app", "database__connection__password": pass, "database__connection__database": "app"}
			volume(app, "content", "/var/lib/ghost/content")
			db := obj{"image": "docker.io/library/mysql:8", "restart": restart,
				"environment": obj{"MYSQL_USER": "app", "MYSQL_PASSWORD": pass, "MYSQL_DATABASE": "app", "MYSQL_RANDOM_ROOT_PASSWORD": "1"}}
			volume(db, "database", "/var/lib/mysql")
			services["db"] = db
		case "uptime-kuma":
			app["image"] = "docker.io/louislam/uptime-kuma:1"
			volume(app, "data", "/app/data")
		case "postgres":
			app["image"] = "docker.io/library/postgres:16"
			app["environment"] = obj{"POSTGRES_PASSWORD": password("password")}
			volume(app, "data", "/var/lib/postgresql/data")
		case "mariadb":
			app["image"] = "docker.io/library/mariadb:11"
			app["environment"] = obj{"MARIADB_ROOT_PASSWORD": password("password")}
			volume(app, "data", "/var/lib/mysql")
		case "redis":
			pass := password("password")
			app["image"] = "docker.io/library/redis:7"
			app["command"] = []string{"redis-server", "--appendonly", "yes", "--requirepass", pass}
			volume(app, "data", "/data")
		}
	}

	file := obj{"services": services, "networks": sharedNetwork}
	if len(volumes) > 0 {
		file["volumes"] = volumes
	}
	b, err := json.MarshalIndent(file, "", "  ")
	return map[string][]byte{"compose.yaml": b}, err
}
