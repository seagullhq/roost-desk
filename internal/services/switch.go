package services

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"

	"roost-desk/internal/engine"
	"roost-desk/internal/httpx"
)

// serveSwitch makes another installed web server route the domains.
func (m *Manager) serveSwitch(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	if !slices.Contains(m.engine.InstalledProxies(r.Context()), body.Name) {
		http.Error(w, "this web server is not installed", http.StatusConflict)
		return
	}
	if m.engine.Installing() {
		http.Error(w, "wait for the running installation", http.StatusConflict)
		return
	}
	bin := m.engine.Detect(r.Context())
	m.startJob(w, "Switch to "+body.Name, nil, func(ctx context.Context) error {
		var out logTail
		if err := m.switchProxy(ctx, &out, bin, body.Name); err != nil {
			return fmt.Errorf("%w %s", err, out)
		}
		return nil
	})
}

// switchProxy stops the other web servers and starts the chosen one with the routes.
// If it doesn't start, the previous one takes over again.
func (m *Manager) switchProxy(ctx context.Context, out io.Writer, bin, name string) error {
	if err := m.useProxy(ctx, out, bin, name); err != nil {
		return err
	}
	return m.finishProxy(ctx, out, name)
}

// useProxy is switchProxy up to the routes, without the certificates.
func (m *Manager) useProxy(ctx context.Context, out io.Writer, bin, name string) error {
	// no deploy may reload a web server in between
	m.proxyMu.Lock()
	defer m.proxyMu.Unlock()
	previous := m.engine.Proxy(ctx)
	// only nginx and Apache use certbot
	if (name == "nginx" || name == "apache") && m.engine.Run(ctx, io.Discard, "certbot", "--version") != nil {
		if err := m.engine.Run(ctx, out, "apt-get", "install", "-y", "certbot"); err != nil {
			return fmt.Errorf("install certbot: %w", err)
		}
	}
	use := func(name string) error {
		for _, other := range m.engine.InstalledProxies(ctx) {
			if other != name {
				// one at a time, also after a reboot
				if err := m.engine.Run(ctx, out, "systemctl", "disable", "--now", engine.ProxyUnit(other)); err != nil {
					return fmt.Errorf("stop %s: %w", other, err)
				}
			}
		}
		unit := engine.ProxyUnit(name)
		// only the units stopped by the installation are masked
		if name != "traefik" {
			if err := m.engine.Run(ctx, out, "systemctl", "unmask", unit); err != nil {
				return err
			}
		}
		// writing the routes also starts it
		if err := m.writeRoutes(ctx, out, bin, name); err != nil {
			return err
		}
		return m.engine.Run(ctx, out, "systemctl", "enable", "--now", unit)
	}
	err := use(name)
	if err != nil && previous != "" && previous != name {
		if back := use(previous); back != nil {
			return errors.Join(err, fmt.Errorf("%s did not start again: %w", previous, back))
		}
		return fmt.Errorf("%w (still using %s)", err, previous)
	}
	return err
}
