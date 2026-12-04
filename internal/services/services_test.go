package services

import (
	"context"
	"database/sql"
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

	_ "modernc.org/sqlite"

	"roost-desk/internal/engine"
)

func TestNormalize(t *testing.T) {
	folder := t.TempDir()
	base := serviceSpec{Name: "shop", Port: 3000}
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
	got := string(caddyfile(siteList([]service{{ID: "a", Spec: serviceSpec{Domain: "a.com", HostPort: 20001}}, {ID: "b", Spec: serviceSpec{Domain: "b.com"}}}, nil), nil))
	if !strings.Contains(got, "a.com {\n\treverse_proxy 127.0.0.1:20001\n}") || strings.Contains(got, "b.com") {
		t.Error(got)
	}
}

// fakeEngine records the commands instead of running them.
type fakeEngine struct {
	mu    sync.Mutex
	calls []string
	fail  string // commands containing this text fail
	ps    string // answer to the list of containers
}

func (f *fakeEngine) run(_ context.Context, out io.Writer, name string, args ...string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	call := name + " " + strings.Join(args, " ")
	f.calls = append(f.calls, call)
	if f.fail != "" && slices.ContainsFunc(strings.Split(f.fail, "|"), func(part string) bool { return strings.Contains(call, part) }) {
		return errors.New("boom")
	}
	if strings.Contains(call, "ps -a --filter") {
		io.WriteString(out, f.ps)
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
	db, err := sql.Open("sqlite", filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	mux, a := http.NewServeMux(), fakeGuard{}
	fake := &fakeEngine{}
	m, err := NewManager(db, filepath.Join(dir, "services"), &engine.Engine{Run: fake.run, Supported: true})
	if err != nil {
		t.Fatal(err)
	}
	m.caddyDir = t.TempDir()
	os.WriteFile(filepath.Join(m.caddyDir, "Caddyfile"), []byte("own.example.com {\n}\n"), 0o644)
	m.Routes(mux, a)
	cookie := func(name string) *http.Cookie { return &http.Cookie{Name: "user", Value: name} }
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

	spec := `{"type":"template","template":"wordpress","name":"blog","domain":"blog.example.com"}`
	do(403, "POST", "/api/services", spec, bob)
	// a web server is required even without a domain
	fake.fail = "caddy version|nginx -v|apache2ctl -v|traefik version"
	do(503, "POST", "/api/services", `{"type":"image","image":"nginx","port":80,"name":"web"}`, admin)
	fake.fail = ""
	do(202, "POST", "/api/services", spec, admin)
	do(409, "POST", "/api/services", spec, admin)
	for _, part := range []string{"compose -p rd-blog", "up -d", "caddy validate", "systemctl reload-or-restart caddy"} {
		if !fake.ran(part) {
			t.Fatal("not run:", part, fake.calls)
		}
	}
	// the containers besides the main one are listed; warnings and other projects are not
	fake.ps = "WARNING: noise\nrd-blog|db|exited|mariadb\nother|x|running|y\nrd-blog|app|running|wordpress\n"
	list := do(200, "GET", "/api/services", "", admin)
	if want := `"status":"running","error":"","containers":[{"name":"db","state":"exited","image":"mariadb"}]`; !strings.Contains(list, want) {
		t.Fatal(list)
	}
	// a running database doesn't make a stopped service look running
	fake.ps = "rd-blog|db|running|mariadb\nrd-blog|app|exited|wordpress\n"
	if list := do(200, "GET", "/api/services", "", admin); !strings.Contains(list, `"status":"stopped"`) {
		t.Fatal(list)
	}
	// the generated files have a fixed main container; only administrators choose one
	do(403, "PUT", "/api/services/blog/main", `{"container":"db"}`, bob)
	do(400, "PUT", "/api/services/blog/main", `{"container":"db"}`, admin)
	do(404, "PUT", "/api/services/zz/main", `{"container":"db"}`, admin)
	fake.ps = ""
	route, _ := os.ReadFile(filepath.Join(m.caddyDir, routesFile))
	if !strings.Contains(string(route), "blog.example.com") {
		t.Fatal(string(route))
	}
	if !strings.Contains(string(route), "reverse_proxy 127.0.0.1:2") {
		t.Fatal(string(route))
	}
	compose, _ := os.ReadFile(filepath.Join(m.dir, "blog", "compose.yaml"))
	if !strings.Contains(string(compose), `"127.0.0.1:2`) {
		t.Fatal(string(compose))
	}
	// the existing configuration is kept and imports the routes once
	main, _ := os.ReadFile(filepath.Join(m.caddyDir, "Caddyfile"))
	if !strings.HasPrefix(string(main), "own.example.com") || strings.Count(string(main), "import ") != 1 {
		t.Fatal(string(main))
	}
	// a domain the web server rejects is not saved, and the routes stay
	fake.fail = "caddy validate"
	do(400, "POST", "/api/services", `{"type":"image","image":"nginx","port":80,"name":"web","domain":"web.example.com"}`, admin)
	if after, _ := os.ReadFile(filepath.Join(m.caddyDir, routesFile)); string(after) != string(route) {
		t.Fatal(string(after))
	}
	fake.fail = ""
	if _, saved, _ := m.get("web"); saved {
		t.Fatal("rejected service saved")
	}
	if body := do(200, "GET", "/api/services", "", bob); !strings.Contains(body, `"id":"blog"`) || strings.Contains(body, "Password") {
		t.Fatal(body)
	}
	do(403, "GET", "/api/services/blog", "", bob)
	if body := do(200, "GET", "/api/services/blog", "", admin); !strings.Contains(body, "databasePassword") {
		t.Fatal(body)
	}

	// editing: the identity stays, passwords and port are kept, a removed domain loses its route
	edit := `{"type":"template","template":"wordpress","name":"blog","project":"Edited"}`
	do(403, "PUT", "/api/services/blog", edit, bob)
	do(404, "PUT", "/api/services/nothing", edit, admin)
	do(400, "PUT", "/api/services/blog", strings.Replace(edit, "wordpress", "redis", 1), admin)
	before, _, _ := m.get("blog")
	do(202, "PUT", "/api/services/blog", edit, admin)
	after, _, _ := m.get("blog")
	if after.Spec.Project != before.Spec.Project || after.Spec.Domain != "" || after.Spec.HostPort != before.Spec.HostPort ||
		after.Secrets["databasePassword"] != before.Secrets["databasePassword"] || after.Failed != "" {
		t.Fatalf("%+v", after)
	}
	if routes, _ := os.ReadFile(filepath.Join(m.caddyDir, routesFile)); strings.Contains(string(routes), "blog.example.com") {
		t.Fatal(string(routes))
	}
	do(202, "PUT", "/api/services/blog", strings.Replace(edit, `"project":"Edited"`, `"domain":"blog.example.com"`, 1), admin)

	do(403, "POST", "/api/services/blog/stop", "{}", bob)
	do(404, "POST", "/api/services/blog/explode", "{}", admin)
	fake.fail = " stop"
	do(202, "POST", "/api/services/blog/stop", "{}", admin)
	if body := do(200, "GET", "/api/services", "", admin); !strings.Contains(body, `"status":"failed"`) {
		t.Fatal(body)
	}

	fake.fail = ""
	do(202, "POST", "/api/services/blog/delete", "{}", admin)
	if body := do(200, "GET", "/api/services", "", admin); strings.TrimSpace(body) != "[]" {
		t.Fatal(body)
	}
	route, _ = os.ReadFile(filepath.Join(m.caddyDir, routesFile))
	if strings.Contains(string(route), "blog.example.com") || !fake.ran("down --volumes") {
		t.Fatal(string(route))
	}
}

type fakeGuard struct{}

func (fakeGuard) User(r *http.Request) string {
	c, err := r.Cookie("user")
	if err != nil {
		return ""
	}
	return c.Value
}

func (fakeGuard) Require(h http.HandlerFunc) http.HandlerFunc { return h }
func (fakeGuard) RequireAdmin(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie("user"); err != nil || c.Value != "root" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		h(w, r)
	}
}
