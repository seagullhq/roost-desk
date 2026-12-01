package services

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	maxFile    = 64 * 1024                   // of a Compose file or Dockerfile
	network    = "roost-desk"                // lets the services reach each other
	caddyImage = "docker.io/library/caddy:2" // serves the static sites
)

// serviceSpec is what the user asks for.
type serviceSpec struct {
	Type    string `json:"type"` // static, image, compose, template, git
	Name    string `json:"name"`
	Project string `json:"project"`
	Domain  string `json:"domain"` // empty: reachable only by other containers
	Port    int    `json:"port"`   // port inside the container that the proxy calls

	Folder   string `json:"folder,omitempty"`  // static
	Image    string `json:"image,omitempty"`   // image
	Compose  string `json:"compose,omitempty"` // compose
	Expose   string `json:"expose,omitempty"`  // compose: service that receives the domain
	Template string `json:"template,omitempty"`
	Repo     string `json:"repo,omitempty"` // git
	Branch   string `json:"branch,omitempty"`
	Build    string `json:"build,omitempty"`   // git: dockerfile or compose; empty: detected at each deploy (detect.go)
	File     string `json:"file,omitempty"`    // git: the file to build, relative to the repository
	Node     string `json:"node,omitempty"`    // node: major version of the image, or "lts"
	Start    string `json:"start,omitempty"`   // node: command that starts the app, "npm start" when empty
	Before   string `json:"before,omitempty"`  // node: command run before the start, e.g. a migration
	Persist  string `json:"persist,omitempty"` // node: folder inside the container kept in a volume

	// git: replaces the content of File after every clone; empty: the repository's
	Content string `json:"content,omitempty"`

	// image, compose and git: variables, one NAME=value per line. They can hold passwords.
	Env string `json:"env,omitempty"`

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
	nodeVersion = regexp.MustCompile(`^[1-9][0-9]$`)
	// a folder inside the container: absolute, no dots, not the root
	persistPath = regexp.MustCompile(`^/[A-Za-z0-9_][A-Za-z0-9_/-]{0,199}$`)
	composeName = regexp.MustCompile(`^[A-Za-z0-9][\w.-]*$`)
	repoFile    = regexp.MustCompile(`^[\w.][\w./-]{0,199}$`)
	envLine     = regexp.MustCompile(`^[A-Za-z_]\w*=[^\x00\r]*$`)
)

// templates and the port their web interface or database listens on
var templatePorts = map[string]int{"wordpress": 80, "ghost": 2368, "uptime-kuma": 3001, "postgres": 5432, "mariadb": 3306, "redis": 6379}

var databaseTemplates = map[string]bool{"postgres": true, "mariadb": true, "redis": true}

// nodeDefault is the major version of new Node.js services: an active LTS line.
const nodeDefault = "26"

// normalize cleans the spec and rejects anything unexpected. Fields of other types are dropped.
func (s serviceSpec) normalize() (serviceSpec, error) {
	out := serviceSpec{
		Type: s.Type, Name: s.Name, Port: s.Port,
		Project: strings.TrimSpace(s.Project), Domain: strings.ToLower(strings.TrimSpace(s.Domain)),
	}
	if !serviceName.MatchString(out.Name) {
		return out, errors.New("name: lowercase letters, digits and dashes, at most 40")
	}
	if ungrouped(out.Project) {
		out.Project = ""
	} else {
		if _, err := projectName(out.Project); err != nil {
			return out, err
		}
	}
	// the length of each label is checked only for a new domain, by checkService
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
		out.Build, out.File = s.Build, strings.TrimSpace(s.File)
		switch out.Build {
		case "":
			// detected at each deploy from the repository, see detect.go
			out.Expose = strings.TrimSpace(s.Expose)
			if out.Expose != "" && !composeName.MatchString(out.Expose) {
				return out, errors.New("enter the Compose service that receives the domain")
			}
			out.Node = strings.TrimSpace(s.Node)
			if out.Node != "" && !nodeVersion.MatchString(out.Node) {
				return out, errors.New("node: a major version such as 24")
			}
			out.Start = strings.TrimSpace(s.Start)
			if len(out.Start) > 512 || strings.ContainsAny(out.Start, "\n\r") {
				return out, errors.New("start command: one line, at most 512 characters")
			}
			out.Before = strings.TrimSpace(s.Before)
			if len(out.Before) > 512 || strings.ContainsAny(out.Before, "\n\r") {
				return out, errors.New("command before start: one line, at most 512 characters")
			}
			out.Persist = strings.TrimSpace(s.Persist)
			if out.Persist != "" && !persistPath.MatchString(out.Persist) {
				return out, errors.New("persistent folder: an absolute path inside the container, such as /app/storage")
			}
		case "dockerfile":
			out.Build = "dockerfile"
			if out.File == "" {
				out.File = "Dockerfile"
			}
			// the build would fail much later, with an error that doesn't say why
			if ext := strings.ToLower(filepath.Ext(out.File)); ext == ".yml" || ext == ".yaml" {
				return out, errors.New("file: this is a Compose file, choose to build with a Compose file")
			}
		case "compose":
			out.Expose = strings.TrimSpace(s.Expose)
			if out.File == "" {
				out.File = "docker-compose.yml"
			}
			if out.Domain != "" && !composeName.MatchString(out.Expose) {
				return out, errors.New("enter the Compose service that receives the domain")
			}
		default:
			return out, errors.New("build with a Dockerfile or a Compose file")
		}
		if out.File != "" && (!repoFile.MatchString(out.File) || !filepath.IsLocal(out.File)) {
			return out, errors.New("file: a path inside the repository, without spaces")
		}
		if strings.TrimSpace(s.Content) != "" {
			if len(s.Content) > maxFile || !utf8.ValidString(s.Content) {
				return out, errors.New("edited file: text of at most 64 KB")
			}
			out.Content = s.Content
		}
	default:
		return out, errors.New("unknown service type")
	}
	if out.Type == "image" || out.Type == "compose" || out.Type == "git" {
		env, err := normalizeEnv(s.Env)
		if err != nil {
			return out, err
		}
		out.Env = env
	}
	if out.Port < 1 || out.Port > 65535 {
		return out, errors.New("port between 1 and 65535")
	}
	return out, nil
}

// normalizeEnv checks the variables: NAME=value lines, comments and empty lines.
func normalizeEnv(text string) (string, error) {
	text = strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
	if text == "" {
		return "", nil
	}
	if len(text) > 32*1024 {
		return "", errors.New("environment variables: at most 32 KB")
	}
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		// the line is not quoted in the error: it can hold a password
		if line != "" && !strings.HasPrefix(line, "#") && !envLine.MatchString(line) {
			return "", fmt.Errorf("environment variables, line %d: use NAME=value", i+1)
		}
	}
	return text + "\n", nil
}

// environment returns the variables as set in a generated Compose file.
func environment(text string) obj {
	out := obj{}
	for line := range strings.Lines(text) {
		if name, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok && !strings.HasPrefix(name, "#") {
			out[name] = literal(value)
		}
	}
	return out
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

// the networks used by exposed: "default" must be declared too, podman-compose
// refuses a service that names an undeclared network ("missing networks: default")
var sharedNetwork = obj{"default": obj{}, network: obj{"external": true, "name": network}}

// published makes the web port reachable from the server itself only, for Caddy.
func published(s serviceSpec) []string {
	return []string{"127.0.0.1:" + strconv.Itoa(s.HostPort) + ":" + strconv.Itoa(s.Port)}
}

// ownCompose reports whether the user wrote the Compose file, here or in the repository.
func ownCompose(s serviceSpec) bool {
	return s.Type == "compose" || s.Type == "git" && s.Build == "compose"
}

// composeFiles returns the files of a service: compose.yaml, plus an override for raw
// Compose files. A Compose file of a repository gets only the override. Generated files are JSON, which is valid YAML and needs no escaping.
func composeFiles(id string, s serviceSpec, engine string, secrets map[string]string) (map[string][]byte, error) {
	restart := restartPolicy(engine)
	if ownCompose(s) {
		files := map[string][]byte{}
		if s.Type == "compose" {
			files["compose.yaml"] = []byte(s.Compose)
			// next to the file: read for ${NAME} and by "env_file: .env"
			if s.Env != "" {
				files[".env"] = []byte(s.Env)
			}
		}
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
		if s.Env != "" {
			app["environment"] = environment(s.Env)
		}
	case "git":
		build := obj{"context": "./source"}
		if s.File != "" {
			build["dockerfile"] = literal(s.File)
		}
		app["build"] = build
		env := environment(s.Env)
		if _, set := env["PORT"]; !set {
			env["PORT"] = strconv.Itoa(s.Port)
		}
		app["environment"] = env
	case "node":
		// built from ./source by the Dockerfile next to this file, see node.go
		build := obj{"context": ".", "dockerfile": "Dockerfile"}
		if args := publicArgs(s.Env); len(args) > 0 {
			build["args"] = args
		}
		app["build"] = build
		if s.Persist != "" {
			volume(app, "storage", s.Persist)
		}
		app["mem_limit"] = nodeMemory
		app["cpus"] = nodeCPUs
		app["pids_limit"] = nodePids
		env := environment(s.Env)
		if _, set := env["PORT"]; !set {
			env["PORT"] = strconv.Itoa(s.Port)
		}
		app["environment"] = env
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
	files := map[string][]byte{"compose.yaml": b}
	if s.Type == "node" {
		files["Dockerfile"] = nodeDockerfile(s)
	}
	return files, err
}
