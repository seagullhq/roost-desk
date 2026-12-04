package services

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"roost-desk/internal/engine"
	"roost-desk/internal/httpx"
)

// Certificates of certbot that nothing uses and the panel doesn't own, as those requested
// by an earlier version: certbot would renew them forever. They are removed only on request.

type certbotCertificate struct {
	Name     string   `json:"name"`
	Names    []string `json:"names"`
	NotAfter int64    `json:"notAfter"` // 0: unreadable
}

// folders, under etcDir, of the configurations that may name a certificate
var certificateUsers = []string{"nginx", "apache2", "caddy", "traefik", "postfix", "dovecot"}

// webConfigs returns the text of all the configurations. A file that can't be read is an
// error: it may name a certificate.
func (m *Manager) webConfigs() (string, error) {
	var b strings.Builder
	seen := map[string]bool{}
	var read func(path string) error
	read = func(path string) error {
		// follows the links, as those of sites-enabled
		real, err := filepath.EvalSymlinks(path)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil || seen[real] {
			return err
		}
		seen[real] = true
		info, err := os.Stat(real)
		if err != nil {
			return err
		}
		if info.IsDir() {
			entries, err := os.ReadDir(real)
			for _, e := range entries {
				err = errors.Join(err, read(filepath.Join(real, e.Name())))
			}
			return err
		}
		// sockets and pipes hold no configuration
		if !info.Mode().IsRegular() {
			return nil
		}
		content, err := os.ReadFile(real)
		b.Write(content)
		b.WriteByte('\n')
		return err
	}
	dirs := []string{m.caddyDir}
	for _, d := range certificateUsers {
		dirs = append(dirs, filepath.Join(m.etcDir, d))
	}
	for _, d := range dirs {
		if err := read(d); err != nil {
			return "", err
		}
	}
	return b.String(), nil
}

// a path chosen while serving, as live/$ssl_server_name/: it can be any certificate
var variableCertificate = regexp.MustCompile(`(live|archive)/[$%{]`)

func namesCertificate(config, name string) bool {
	return variableCertificate.MatchString(config) ||
		regexp.MustCompile(`(live|archive)/`+regexp.QuoteMeta(name)+"([/\"'`;\\s]|$)").MatchString(config)
}

// unusedCertbot lists the certificates of certbot that no site has, no configuration
// names and the panel didn't ask for: it removes its own by itself.
func (m *Manager) unusedCertbot() ([]certbotCertificate, error) {
	out := []certbotCertificate{}
	entries, err := os.ReadDir(m.certDir)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	sites, err := m.sites()
	if err != nil {
		return nil, err
	}
	config, err := m.webConfigs()
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() {
			continue
		}
		content, err := os.ReadFile(m.certificate(name, chainFile))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		owned, err := m.setting(ownedCertificate + name)
		if err != nil {
			return nil, err
		}
		if owned != "" || takenBy(sites, []string{name}, nil) != "" || namesCertificate(config, name) {
			continue
		}
		c := certbotCertificate{Name: name, Names: []string{}}
		if block, _ := pem.Decode(content); block != nil {
			if leaf, err := x509.ParseCertificate(block.Bytes); err == nil {
				c.Names, c.NotAfter = append(c.Names, leaf.DNSNames...), leaf.NotAfter.Unix()
			}
		}
		out = append(out, c)
	}
	return out, nil
}

func (m *Manager) serveUnusedCertbot(w http.ResponseWriter, _ *http.Request) {
	out, err := m.unusedCertbot()
	if err != nil {
		internalError(w, err)
		return
	}
	httpx.WriteJSON(w, out)
}

func (m *Manager) serveDeleteCertbot(w http.ResponseWriter, r *http.Request) {
	if !m.holdRestore(w) {
		return
	}
	defer m.restoreMu.RUnlock()
	m.certbotMu.Lock()
	defer m.certbotMu.Unlock()
	// no site may take it meanwhile
	m.proxyMu.Lock()
	defer m.proxyMu.Unlock()
	unused, err := m.unusedCertbot()
	if err != nil {
		internalError(w, err)
		return
	}
	// only a listed name becomes an argument of certbot
	name := r.PathValue("name")
	if !slices.ContainsFunc(unused, func(c certbotCertificate) bool { return c.Name == name }) {
		http.Error(w, "this certificate is in use, or it doesn't exist", http.StatusConflict)
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Minute)
	defer cancel()
	var out engine.LogBuffer
	if err := m.engine.Run(ctx, &out, "certbot", "delete", "--non-interactive", "--cert-name", name); err != nil {
		http.Error(w, strings.TrimSpace("certbot: "+err.Error()+"\n"+out.String()), http.StatusBadRequest)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
