package services

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"
)

// Volume is a named volume of a service.
type Volume struct {
	Service string
	Name    string // as in the Compose file
	Path    string // folder of its data on the server
	Full    string // name in the engine
	Driver  string
	Device  string // set when the data lives somewhere else
}

// local reports whether the data is in the folder of the volume.
func (v Volume) local() bool { return v.Driver == "local" && (v.Device == "" || v.Device == "<no value>") }

// Volumes lists the volumes of the services of the panel. Without an answer of the
// engine there are none.
func (m *Manager) Volumes(ctx context.Context) []Volume {
	bin := m.engine.Detect(ctx)
	if bin == "" {
		return nil
	}
	out, err := m.volumes(ctx, bin)
	if err != nil {
		log.Println("services:", err)
	}
	return out
}

func (m *Manager) volumes(ctx context.Context, bin string) ([]Volume, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var names bytes.Buffer
	if err := m.engine.Run(ctx, &names, bin, "volume", "ls", "-q", "--filter", "label=com.docker.compose.project"); err != nil {
		return nil, fmt.Errorf("list volumes: %w", err)
	}
	ids := strings.Fields(names.String())
	if len(ids) == 0 {
		return nil, nil
	}
	// inspect has the same fields on Docker and Podman
	var buf bytes.Buffer
	args := append([]string{"volume", "inspect", "--format",
		`{{index .Labels "com.docker.compose.project"}}|{{index .Labels "com.docker.compose.volume"}}|{{.Name}}|{{.Mountpoint}}|{{.Driver}}|{{index .Options "device"}}`}, ids...)
	if err := m.engine.Run(ctx, &buf, bin, args...); err != nil {
		return nil, fmt.Errorf("inspect volumes: %w", err)
	}
	var out []Volume
	for line := range strings.Lines(buf.String()) {
		f := strings.Split(strings.TrimSpace(line), "|")
		// other lines are warnings
		if len(f) != 6 {
			continue
		}
		id, ours := strings.CutPrefix(f[0], "rd-")
		if !ours {
			continue
		}
		name := f[1]
		if name == "" {
			name = f[2]
		}
		out = append(out, Volume{Service: id, Name: name, Full: f[2], Path: f[3], Driver: f[4], Device: f[5]})
	}
	slices.SortFunc(out, func(a, b Volume) int {
		return strings.Compare(a.Service+"/"+a.Name, b.Service+"/"+b.Name)
	})
	return out, nil
}
