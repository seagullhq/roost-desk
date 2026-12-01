package services

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// repository writes the files of a fake repository and returns its folder.
func repository(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func gitSpec(t *testing.T, s serviceSpec) serviceSpec {
	t.Helper()
	s.Type, s.Name, s.Repo, s.Branch, s.Port = "git", "api", "https://github.com/a/b", "main", 3000
	spec, err := s.normalize()
	if err != nil {
		t.Fatal(err)
	}
	return spec
}

func TestDetectNodeProject(t *testing.T) {
	source := repository(t, map[string]string{
		"package.json":      `{"engines":{"node":">=22 <27"},"scripts":{"start":"node app.js"}}`,
		"package-lock.json": "{}",
	})
	spec, err := detectBuild(source, gitSpec(t, serviceSpec{}))
	if err != nil {
		t.Fatal(err)
	}
	if spec.Type != "node" || spec.Node != "26" || spec.Start != "npm start" {
		t.Fatalf("%+v", spec)
	}
	files, err := composeFiles("api", spec, "docker", map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	dockerfile := string(files["Dockerfile"])
	for _, want := range []string{"node:26-bookworm-slim AS build", "USER node", "npm ci --ignore-scripts", "pnpm install --frozen-lockfile", "CMD [\"sh\",\"-c\",\"npm start\"]"} {
		if !strings.Contains(dockerfile, want) {
			t.Errorf("missing %q in:\n%s", want, dockerfile)
		}
	}
	var doc struct {
		Services map[string]struct {
			Build struct {
				Context, Dockerfile string
			}
			MemLimit string `json:"mem_limit"`
		} `json:"services"`
	}
	if err := json.Unmarshal(files["compose.yaml"], &doc); err != nil {
		t.Fatal(err)
	}
	if app := doc.Services["app"]; app.Build.Context != "." || app.Build.Dockerfile != "Dockerfile" || app.MemLimit != "1g" {
		t.Fatalf("%+v", app)
	}
}

func TestDetectOrder(t *testing.T) {
	base := gitSpec(t, serviceSpec{})
	// a Dockerfile wins over a Compose file and a Node project
	source := repository(t, map[string]string{"Dockerfile": "FROM scratch", "compose.yaml": "services: {}", "package.json": "{}"})
	if spec, _ := detectBuild(source, base); spec.Build != "dockerfile" || spec.File != "Dockerfile" {
		t.Errorf("Dockerfile: %+v", spec)
	}
	source = repository(t, map[string]string{"docker-compose.yml": "services: {}", "package.json": "{}"})
	if spec, _ := detectBuild(source, base); spec.Build != "compose" || spec.File != "docker-compose.yml" {
		t.Errorf("Compose: %+v", spec)
	}
	if _, err := detectBuild(repository(t, map[string]string{"README.md": "x"}), base); err == nil {
		t.Error("empty repository accepted")
	}
}

func TestStartFallback(t *testing.T) {
	base := gitSpec(t, serviceSpec{})
	source := repository(t, map[string]string{"package.json": `{"main":"server.js"}`, "index.js": ""})
	if spec, _ := detectBuild(source, base); spec.Start != "node index.js" {
		t.Errorf("index.js: %+v", spec)
	}
	// a main file that doesn't exist is not used
	source = repository(t, map[string]string{"package.json": `{"main":"missing.js"}`})
	if _, err := detectBuild(source, base); err == nil {
		t.Error("no start command accepted")
	}
}

func TestNodeMajor(t *testing.T) {
	for engines, want := range map[string]string{"": "26", ">=22": "26", "^24.1.0": "24", ">=18 <23": "22", "22.x": "22", ">=22 <27": "26"} {
		got, err := nodeMajor(engines)
		if err != nil || got != want {
			t.Errorf("%q: got %s %v, want %s", engines, got, err, want)
		}
	}
	// 20 is out of support: no guess
	if _, err := nodeMajor("20.x"); err == nil {
		t.Error("unsupported range accepted")
	}
}

func TestCheckComposeModel(t *testing.T) {
	source := t.TempDir()
	model := func(service string) []byte {
		return []byte(`{"services":{"app":` + service + `}}`)
	}
	inside := filepath.ToSlash(filepath.Join(source, "data")) // goes in JSON
	refused := map[string]string{
		"privileged":   `{"privileged":true}`,
		"host network": `{"network_mode":"host"}`,
		"docker.sock":  `{"volumes":[{"type":"bind","source":"/var/run/docker.sock"}]}`,
		"root mount":   `{"volumes":[{"type":"bind","source":"/"}]}`,
		"capability":   `{"cap_add":["SYS_ADMIN"]}`,
		"device":       `{"devices":["/dev/sda"]}`,
	}
	for name, service := range refused {
		if err := checkComposeModel(model(service), source); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if err := checkComposeModel(model(`{"volumes":[{"type":"bind","source":"`+inside+`"},{"type":"volume","source":"db"}]}`), source); err != nil {
		t.Errorf("safe model refused: %v", err)
	}
}

func TestNvmrcPinsTheMajor(t *testing.T) {
	source := repository(t, map[string]string{".nvmrc": "24.11.1\n", "package.json": `{"engines":{"node":">=22"}}`, "index.js": ""})
	spec, err := detectBuild(source, gitSpec(t, serviceSpec{}))
	if err != nil || spec.Node != "24" {
		t.Fatal(spec.Node, err)
	}
	// an alias names no major: the range decides
	source = repository(t, map[string]string{".nvmrc": "lts/*\n", "package.json": `{"engines":{"node":">=22"}}`, "index.js": ""})
	if spec, _ := detectBuild(source, gitSpec(t, serviceSpec{})); spec.Node != "26" {
		t.Errorf("alias: %s", spec.Node)
	}
	// a pinned major that is out of support is an error
	source = repository(t, map[string]string{".nvmrc": "20\n", "index.js": ""})
	if _, err := detectBuild(source, gitSpec(t, serviceSpec{})); err == nil {
		t.Error("unsupported .nvmrc accepted")
	}
}

func TestPrismaProject(t *testing.T) {
	source := repository(t, map[string]string{
		"package.json":         `{"scripts":{"start":"next start"}}`,
		"package-lock.json":    "{}",
		"prisma/schema.prisma": "generator client {}",
	})
	spec, err := detectBuild(source, gitSpec(t, serviceSpec{}))
	if err != nil || spec.Before != "npx prisma migrate deploy" {
		t.Fatal(spec, err)
	}
	files, err := composeFiles("app", spec, "docker", map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	dockerfile := string(files["Dockerfile"])
	for _, want := range []string{"npx prisma generate", "ARG DATABASE_URL=", "npx prisma migrate deploy", "npm start"} {
		if !strings.Contains(dockerfile, want) {
			t.Errorf("missing %q in:\n%s", want, dockerfile)
		}
	}
	// the CLI stays in the image: the prune is guarded by the absence of Prisma
	if !strings.Contains(dockerfile, "if [ ! -f prisma/schema.prisma ]; then") {
		t.Errorf("prune not guarded:\n%s", dockerfile)
	}
}

func TestPublicVariablesAndPersistentFolder(t *testing.T) {
	spec := gitSpec(t, serviceSpec{Env: "NEXT_PUBLIC_MAX_FILES=20\nSECRET_KEY=x\n", Persist: "/app/storage"})
	spec.Type = "node"
	files, err := composeFiles("app", spec, "docker", map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Services map[string]struct {
			Build struct {
				Args map[string]string `json:"args"`
			} `json:"build"`
			Volumes []string `json:"volumes"`
		} `json:"services"`
	}
	if err := json.Unmarshal(files["compose.yaml"], &doc); err != nil {
		t.Fatal(err)
	}
	app := doc.Services["app"]
	// only the public variable is a build argument; the secret stays out of the build
	if _, ok := app.Build.Args["NEXT_PUBLIC_MAX_FILES"]; !ok || len(app.Build.Args) != 1 {
		t.Errorf("build args: %v", app.Build.Args)
	}
	if len(app.Volumes) != 1 || app.Volumes[0] != "storage:/app/storage" {
		t.Errorf("volumes: %v", app.Volumes)
	}
	dockerfile := string(files["Dockerfile"])
	if strings.Contains(dockerfile, "SECRET_KEY") || !strings.Contains(dockerfile, "ARG NEXT_PUBLIC_MAX_FILES") {
		t.Errorf("build arguments in Dockerfile:\n%s", dockerfile)
	}
	if !strings.Contains(dockerfile, "mkdir -p /app/storage && chown node:node /app/storage") {
		t.Errorf("folder not owned by node:\n%s", dockerfile)
	}
	// paths that could leave the container are refused
	for _, bad := range []string{"/", "app/storage", "/app/../etc", "/app/storage;rm"} {
		if _, err := (serviceSpec{Type: "git", Name: "api", Repo: "https://github.com/a/b", Branch: "main", Port: 3000, Persist: bad}).normalize(); err == nil {
			t.Errorf("persistent folder %q accepted", bad)
		}
	}
}

// a Node.js project is reported as node, even though its build field is empty
func TestInspectionOfNodeProject(t *testing.T) {
	source := repository(t, map[string]string{"package.json": `{"scripts":{"start":"next start"}}`, "package-lock.json": "{}"})
	resolved, err := detectBuild(source, gitSpec(t, serviceSpec{}))
	if err != nil {
		t.Fatal(err)
	}
	if got := inspectionOf(resolved); got.Build != "node" || got.Node != "26" || got.Start != "npm start" {
		t.Errorf("%+v", got)
	}
}

// Node 25 and later don't ship corepack: the image must install it, or pnpm and yarn fail.
func TestCorepackIsInstalledWhenMissing(t *testing.T) {
	dockerfile := string(nodeDockerfile(serviceSpec{Node: "26", Start: "npm start"}))
	if !strings.Contains(dockerfile, "if ! command -v corepack >/dev/null 2>&1; then npm install -g corepack; fi && corepack enable") {
		t.Errorf("corepack not guarded:\n%s", dockerfile)
	}
}
