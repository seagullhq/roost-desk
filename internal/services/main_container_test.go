package services

import (
	"strings"
	"testing"
)

func TestMainContainer(t *testing.T) {
	// "name=image" pairs
	list := func(spec string) (out []container) {
		for _, pair := range strings.Fields(spec) {
			name, image, _ := strings.Cut(pair, "=")
			out = append(out, container{Name: name, Image: image})
		}
		return out
	}
	for containers, want := range map[string]string{
		"postgres=docker.io/library/postgres:17 server=localhost/rd-feather-chat_server:latest": "server",
		"backend=x/backend db=mariadb:11 proxy=nginx":                                           "backend",
		"web=nginx db=mysql":                                 "web",
		"api=a frontend=b db=redis":                          "frontend",
		"feather-chat=a server=b":                            "feather-chat",
		"only=postgres":                                      "only",
		"db=postgres:17 cache=redis":                         "", // databases only
		"grafana=grafana/grafana prometheus=prom/prometheus": "", // in doubt
	} {
		if got := guessMain("feather-chat", list(containers)); got != want {
			t.Errorf("%s: got %q, want %q", containers, got, want)
		}
	}

	own := service{ID: "x", Spec: serviceSpec{Type: "compose", Expose: "app"}}
	two := list("server=a db=postgres")
	// without a domain the stored default "app" means nothing
	if got := mainContainer(own, two); got != "server" {
		t.Error("guess", got)
	}
	own.Main = "db"
	if got := mainContainer(own, two); got != "db" {
		t.Error("choice", got)
	}
	own.Main = "gone"
	if got := mainContainer(own, two); got != "server" {
		t.Error("stale choice", got)
	}

	// databases inside a service are reported, also the main one; not the ones that are a service
	inside := databasesIn(own, list("server=a db=docker.io/pgvector/pgvector:pg17"))
	if len(inside) != 1 || inside[0].Name != "db" {
		t.Error("databases", inside)
	}
	own.Spec = serviceSpec{Type: "template", Template: "postgres"}
	if got := databasesIn(own, list("app=postgres:16")); got != nil {
		t.Error("database template", got)
	}
}
