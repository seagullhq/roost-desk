package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestNormalize(t *testing.T) {
	folder := t.TempDir()
	base := serviceSpec{Name: "shop", Environment: "Production", Port: 3000}
	with := func(f func(*serviceSpec)) serviceSpec { s := base; f(&s); return s }

	valid := []serviceSpec{
		with(func(s *serviceSpec) { s.Type, s.Repo, s.Branch = "git", "https://github.com/a/b", "main" }),
		with(func(s *serviceSpec) { s.Type, s.Repo, s.Branch = "git", "git@github.com:a/b.git", "feature/x" }),
		with(func(s *serviceSpec) { s.Type, s.Image = "image", "ghcr.io/a/b:1.2" }),
		with(func(s *serviceSpec) { s.Type, s.Compose = "compose", "services: {}" }),
		with(func(s *serviceSpec) { s.Type, s.Template = "template", "redis" }),
		with(func(s *serviceSpec) { s.Type, s.Folder, s.Domain = "static", folder, "A.example.com" }),
	}
	for _, s := range valid {
		if _, err := s.normalize(); err != nil {
			t.Errorf("%+v: %v", s, err)
		}
	}
	invalid := []func(*serviceSpec){
		func(s *serviceSpec) { s.Name = "../x" },
		func(s *serviceSpec) { s.Domain = "a.com {\n respond ok\n}" },
		func(s *serviceSpec) { s.Image = "--privileged" },
		func(s *serviceSpec) { s.Type, s.Repo, s.Branch = "git", "ext::sh -c id", "main" },
		func(s *serviceSpec) { s.Type, s.Repo, s.Branch = "git", "-oProxyCommand=x@h:a", "main" },
		func(s *serviceSpec) { s.Type, s.Repo, s.Branch = "git", "https://u:p@github.com/a/b", "main" },
		func(s *serviceSpec) { s.Type, s.Repo, s.Branch = "git", "https://github.com/a/b", "--upload-pack=x" },
		func(s *serviceSpec) { s.Type, s.Folder, s.Domain = "static", "relative", "a.com" },
		func(s *serviceSpec) { s.Type, s.Folder, s.Domain = "static", folder+":/etc", "a.com" },
		func(s *serviceSpec) { s.Type, s.Compose, s.Domain = "compose", "services: {}", "a.com" },
		func(s *serviceSpec) { s.Type, s.Template, s.Domain = "template", "redis", "a.com" },
		func(s *serviceSpec) { s.Port = 0 },
	}
	for i, f := range invalid {
		s := with(func(s *serviceSpec) { s.Type, s.Image = "image", "nginx"; f(s) })
		if _, err := s.normalize(); err == nil {
			t.Errorf("case %d accepted: %+v", i, s)
		}
	}
}

func TestComposeFiles(t *testing.T) {
	for template := range templatePorts {
		secrets := map[string]string{}
		files, err := composeFiles("x", serviceSpec{Type: "template", Template: template}, "docker", secrets)
		var parsed struct {
			Services map[string]struct{ Image string }
		}
		if err != nil || json.Unmarshal(files["compose.yaml"], &parsed) != nil || parsed.Services["app"].Image == "" {
			t.Fatal(template, err, string(files["compose.yaml"]))
		}
		// a redeploy must keep the passwords
		again, _ := composeFiles("x", serviceSpec{Type: "template", Template: template}, "docker", secrets)
		if string(again["compose.yaml"]) != string(files["compose.yaml"]) {
			t.Error(template, "changed on redeploy")
		}
	}
	for in, want := range map[string]string{
		"nginx": "docker.io/library/nginx", "a/b:1": "docker.io/a/b:1", "ghcr.io/a/b": "ghcr.io/a/b", "localhost:5000/a": "localhost:5000/a",
	} {
		if got := qualified(in); got != want {
			t.Error(in, got)
		}
	}
	got := string(caddyfile([]service{{ID: "a", Spec: serviceSpec{Domain: "a.com", HostPort: 20001}}, {ID: "b", Spec: serviceSpec{Domain: "b.com"}}}))
	if !strings.Contains(got, "a.com {\n\treverse_proxy 127.0.0.1:20001\n}") || strings.Contains(got, "b.com") {
		t.Error(got)
	}
	if _, err := installSteps("debian", "caddy"); err != nil {
		t.Error(err)
	}
	if _, err := installSteps("fedora", "docker"); err == nil {
		t.Error("fedora accepted")
	}
	if _, err := installSteps(osID("NAME=x\nID=ubuntu\n"), "podman"); err != nil {
		t.Error(err)
	}
}

func TestEngineInstallIncludesCaddy(t *testing.T) {
	// nothing is installed: every check fails, every installation step succeeds
	var mu sync.Mutex
	var calls []string
	done := make(chan struct{})
	run := func(_ context.Context, _ io.Writer, name string, args ...string) error {
		call := name + " " + strings.Join(args, " ")
		if call == "caddy version" || strings.HasSuffix(call, " info") {
			return errors.New("not found")
		}
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, call)
		if call == "systemctl enable --now caddy" {
			close(done)
		}
		return nil
	}
	e := &engine{run: run, supported: true, osRelease: "ID=ubuntu\n"}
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
		t.Fatal("Caddy not installed")
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Contains(calls, "apt-get install -y caddy") {
		t.Fatal(calls)
	}
}

// fakeEngine records the commands instead of running them.
type fakeEngine struct {
	mu    sync.Mutex
	calls []string
	fail  string // commands containing this text fail
}

func (f *fakeEngine) run(_ context.Context, out io.Writer, name string, args ...string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	call := name + " " + strings.Join(args, " ")
	f.calls = append(f.calls, call)
	if f.fail != "" && strings.Contains(call, f.fail) {
		return errors.New("boom")
	}
	return nil
}

func (f *fakeEngine) ran(part string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.ContainsFunc(f.calls, func(c string) bool { return strings.Contains(c, part) })
}

func TestServiceLifecycle(t *testing.T) {
	dir := t.TempDir()
	a, mux := testServer(t, dir)
	fake := &fakeEngine{}
	m, err := newManager(a.store.db, filepath.Join(dir, "services"), &engine{run: fake.run, supported: true})
	if err != nil {
		t.Fatal(err)
	}
	m.caddyDir = t.TempDir()
	os.WriteFile(filepath.Join(m.caddyDir, "Caddyfile"), []byte("own.example.com {\n}\n"), 0o644)
	m.routes(mux, a)
	for name, role := range map[string]string{"root": roleAdmin, "bob": roleUser} {
		if err := a.store.create(name, "long password", role); err != nil {
			t.Fatal(err)
		}
	}
	cookie := func(name string) *http.Cookie {
		w := httptest.NewRecorder()
		a.startSession(w, name)
		return w.Result().Cookies()[0]
	}
	admin, bob := cookie("root"), cookie("bob")
	do := func(want int, method, path, body string, c *http.Cookie) string {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(c)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		m.jobs.Wait()
		if w.Code != want {
			t.Fatalf("%s %s: got %d %q, want %d", method, path, w.Code, w.Body, want)
		}
		return w.Body.String()
	}

	spec := `{"type":"template","template":"wordpress","name":"blog","environment":"Production","domain":"blog.example.com"}`
	do(403, "POST", "/api/services", spec, bob)
	// Caddy is required even without a domain
	fake.fail = "caddy version"
	do(503, "POST", "/api/services", `{"type":"image","image":"nginx","port":80,"name":"web","environment":"Production"}`, admin)
	fake.fail = ""
	do(202, "POST", "/api/services", spec, admin)
	do(409, "POST", "/api/services", spec, admin)
	for _, part := range []string{"compose -p rd-blog-production", "up -d", "caddy validate", "systemctl reload-or-restart caddy"} {
		if !fake.ran(part) {
			t.Fatal("not run:", part, fake.calls)
		}
	}
	route, _ := os.ReadFile(filepath.Join(m.caddyDir, routesFile))
	if !strings.Contains(string(route), "blog.example.com") {
		t.Fatal(string(route))
	}
	if !strings.Contains(string(route), "reverse_proxy 127.0.0.1:2") {
		t.Fatal(string(route))
	}
	compose, _ := os.ReadFile(filepath.Join(m.dir, "blog-production", "compose.yaml"))
	if !strings.Contains(string(compose), `"127.0.0.1:2`) {
		t.Fatal(string(compose))
	}
	// the existing configuration is kept and imports the routes once
	main, _ := os.ReadFile(filepath.Join(m.caddyDir, "Caddyfile"))
	if !strings.HasPrefix(string(main), "own.example.com") || strings.Count(string(main), "import ") != 1 {
		t.Fatal(string(main))
	}
	// a rejected configuration is rolled back
	fake.fail = "caddy validate"
	do(202, "POST", "/api/services", `{"type":"image","image":"nginx","port":80,"name":"web","environment":"Production","domain":"web.example.com"}`, admin)
	if after, _ := os.ReadFile(filepath.Join(m.caddyDir, routesFile)); string(after) != string(route) {
		t.Fatal(string(after))
	}
	fake.fail = ""
	do(202, "POST", "/api/services/web-production/delete", "{}", admin)
	if body := do(200, "GET", "/api/services", "", bob); !strings.Contains(body, `"id":"blog-production"`) || strings.Contains(body, "Password") {
		t.Fatal(body)
	}
	do(403, "GET", "/api/services/blog-production", "", bob)
	if body := do(200, "GET", "/api/services/blog-production", "", admin); !strings.Contains(body, "databasePassword") {
		t.Fatal(body)
	}

	// editing: the identity stays, passwords and port are kept, a removed domain loses its route
	edit := `{"type":"template","template":"wordpress","name":"blog","environment":"Production","project":"Edited"}`
	do(403, "PUT", "/api/services/blog-production", edit, bob)
	do(404, "PUT", "/api/services/nothing-production", edit, admin)
	do(400, "PUT", "/api/services/blog-production", strings.Replace(edit, "wordpress", "redis", 1), admin)
	before, _, _ := m.get("blog-production")
	do(202, "PUT", "/api/services/blog-production", edit, admin)
	after, _, _ := m.get("blog-production")
	if after.Spec.Project != "Edited" || after.Spec.Domain != "" || after.Spec.HostPort != before.Spec.HostPort ||
		after.Secrets["databasePassword"] != before.Secrets["databasePassword"] || after.Failed != "" {
		t.Fatalf("%+v", after)
	}
	if routes, _ := os.ReadFile(filepath.Join(m.caddyDir, routesFile)); strings.Contains(string(routes), "blog.example.com") {
		t.Fatal(string(routes))
	}
	do(202, "PUT", "/api/services/blog-production", strings.Replace(edit, `"project":"Edited"`, `"domain":"blog.example.com"`, 1), admin)

	do(403, "POST", "/api/services/blog-production/stop", "{}", bob)
	do(404, "POST", "/api/services/blog-production/explode", "{}", admin)
	fake.fail = " stop"
	do(202, "POST", "/api/services/blog-production/stop", "{}", admin)
	if body := do(200, "GET", "/api/services", "", admin); !strings.Contains(body, `"status":"failed"`) {
		t.Fatal(body)
	}

	fake.fail = ""
	do(202, "POST", "/api/services/blog-production/delete", "{}", admin)
	if body := do(200, "GET", "/api/services", "", admin); strings.TrimSpace(body) != "[]" {
		t.Fatal(body)
	}
	route, _ = os.ReadFile(filepath.Join(m.caddyDir, routesFile))
	if strings.Contains(string(route), "blog.example.com") || !fake.ran("down --volumes") {
		t.Fatal(string(route))
	}
}
