package services

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	"roost-desk/internal/engine"
)

func TestVolumes(t *testing.T) {
	run := func(_ context.Context, out io.Writer, _ string, args ...string) error {
		switch strings.Join(args[:min(2, len(args))], " ") {
		case "volume ls":
			io.WriteString(out, "rd-shop_site\nrd-shop_database\nother_data\n")
		case "volume inspect":
			io.WriteString(out, "rd-shop|site|rd-shop_site|/v/site|local|\nrd-shop|database|rd-shop_database|/v/database|local|\nother|data|other_data|/v/other|local|\n")
		}
		return nil
	}
	m := &Manager{engine: &engine.Engine{Run: run, Supported: true}}
	want := []Volume{
		{Service: "shop", Name: "database", Path: "/v/database", Full: "rd-shop_database", Driver: "local"},
		{Service: "shop", Name: "site", Path: "/v/site", Full: "rd-shop_site", Driver: "local"},
	}
	if got := m.Volumes(context.Background()); !slices.Equal(got, want) {
		t.Fatalf("got %+v", got)
	}
}
