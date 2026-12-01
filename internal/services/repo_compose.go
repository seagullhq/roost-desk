package services

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// A Compose file from a repository is code written by someone else. Before it runs, its
// resolved model (docker compose config) must not ask for host privileges: no privileged
// mode, no host namespaces, no extra capabilities or devices, no security options, and bind
// mounts only inside the repository.
// ponytail: refuses every capability, device and security option, not only the dangerous
// ones. Allow the ones that are needed when a repository asks for them.

type composeModel struct {
	Services map[string]struct {
		Privileged  bool              `json:"privileged"`
		NetworkMode string            `json:"network_mode"`
		Pid         string            `json:"pid"`
		Ipc         string            `json:"ipc"`
		CapAdd      []string          `json:"cap_add"`
		Devices     []json.RawMessage `json:"devices"`
		SecurityOpt []string          `json:"security_opt"`
		Volumes     []struct {
			Type   string `json:"type"`
			Source string `json:"source"`
		} `json:"volumes"`
	} `json:"services"`
}

// checkComposeModel reports the first thing in the model that the panel refuses. source is
// the folder of the repository: bind mounts must stay inside it.
func checkComposeModel(model []byte, source string) error {
	var doc composeModel
	if err := json.Unmarshal(model, &doc); err != nil {
		return fmt.Errorf("Compose model: %w", err)
	}
	base, err := filepath.Abs(source)
	if err != nil {
		return err
	}
	for name, s := range doc.Services {
		switch {
		case s.Privileged:
			return fmt.Errorf("service %s: privileged mode is not allowed", name)
		case s.NetworkMode == "host" || s.Pid == "host" || s.Ipc == "host":
			return fmt.Errorf("service %s: host network, PID or IPC namespace is not allowed", name)
		case len(s.CapAdd) > 0:
			return fmt.Errorf("service %s: extra capabilities are not allowed", name)
		case len(s.Devices) > 0:
			return fmt.Errorf("service %s: devices are not allowed", name)
		case len(s.SecurityOpt) > 0:
			return fmt.Errorf("service %s: security options are not allowed", name)
		}
		for _, v := range s.Volumes {
			if v.Type != "bind" {
				continue
			}
			src := filepath.Clean(v.Source)
			if src != base && !strings.HasPrefix(src, base+string(filepath.Separator)) {
				return fmt.Errorf("service %s: a bind mount outside the repository is not allowed (%s)", name, v.Source)
			}
		}
	}
	return nil
}

// checkRepoCompose resolves the Compose file of a repository and checks it before it runs.
func (m *Manager) checkRepoCompose(ctx context.Context, bin, source, file string) error {
	var out bytes.Buffer
	if err := m.engine.Run(ctx, &out, bin, "compose", "-f", filepath.Join(source, file), "config", "--format", "json"); err != nil {
		return fmt.Errorf("the repository's Compose file is not valid: %s: %w", bytes.TrimSpace(out.Bytes()), err)
	}
	return checkComposeModel(skipWarnings(out.Bytes()), source)
}

// skipWarnings drops the lines Compose writes to stderr before the JSON model.
func skipWarnings(out []byte) []byte {
	for rest := out; len(rest) > 0; _, rest, _ = bytes.Cut(rest, []byte("\n")) {
		if rest[0] == '{' {
			return rest
		}
	}
	return out
}
