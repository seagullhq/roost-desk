package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
)

func TestInspectSoftware(t *testing.T) {
	// Docker without Compose, a stopped Caddy, nothing else
	e := &Engine{Supported: true, Run: func(_ context.Context, out io.Writer, name string, args ...string) error {
		switch call := name + " " + strings.Join(args, " "); call {
		case "docker --version":
			fmt.Fprintln(out, "Docker version 28.0")
		case "caddy version":
			fmt.Fprintln(out, "v2.9.1")
		case "systemctl is-active docker":
			fmt.Fprintln(out, "active")
		case "systemctl is-active caddy":
			fmt.Fprintln(out, "inactive")
			return errors.New("exit status 3")
		default:
			return errors.New("not found: " + call)
		}
		return nil
	}}
	got := e.inspect(context.Background())
	want := []software{
		{Name: "Docker", Installed: true, Version: "Docker version 28.0", Service: "active"},
		{Name: "Podman"},
		{Name: "Caddy", Installed: true, Version: "v2.9.1", Service: "inactive"},
		{Name: "nginx"},
		{Name: "Apache"},
		{Name: "Traefik"},
		{Name: "Postfix"},
		{Name: "UFW"},
		{Name: "Git"},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("got %+v", got)
	}
}
