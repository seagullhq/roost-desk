// Package firewall manages the ports of the server with UFW.
//
// A wrong rule can lock everybody out, so the ports of SSH and of the panel are
// always opened and kept open, and enabling the firewall is undone unless it is
// confirmed in time.
package firewall

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"roost-desk/internal/engine"
	"roost-desk/internal/httpx"
)

const (
	// a timer of systemd, so a restart or a crash of the panel doesn't cancel it
	rollbackUnit = "roost-desk-ufw-rollback"
	// ConfirmSeconds is the time to confirm that the server is still reachable.
	ConfirmSeconds = 90
)

type Firewall struct {
	engine *engine.Engine
	// Panel lists the ports of the panel: two while it moves to another one.
	Panel func() []int
	mu    sync.Mutex
}

func New(e *engine.Engine) *Firewall {
	return &Firewall{engine: e}
}

// SSHPorts lists the ports of SSH.
func (f *Firewall) SSHPorts(ctx context.Context) []int {
	var out []int
	for _, p := range f.protected(ctx) {
		if p.Name == "SSH" {
			out = append(out, p.Port)
		}
	}
	return out
}

// Open opens a port of the panel to everybody, also while the firewall is
// disabled. It reports whether a rule was added; without UFW there is nothing to do.
func (f *Firewall) Open(ctx context.Context, n int) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.engine.Supported || f.engine.Run(ctx, io.Discard, "ufw", "version") != nil {
		return false, nil
	}
	rules, err := f.rules(ctx)
	if err != nil {
		return false, err
	}
	if slices.ContainsFunc(rules, func(r string) bool { return opens(r, port{n, "panel"}) }) {
		return false, nil
	}
	return true, f.run(ctx, "ufw", "allow", strconv.Itoa(n)+"/tcp")
}

// Close removes the rules that open a former port of the panel to everybody.
// Rules for some addresses only are kept.
func (f *Firewall) Close(ctx context.Context, n int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.engine.Supported || f.engine.Run(ctx, io.Discard, "ufw", "version") != nil {
		return nil
	}
	rules, err := f.rules(ctx)
	if err != nil {
		return err
	}
	for _, r := range rules {
		if !opens(r, port{n, "panel"}) {
			continue
		}
		plain, _, _ := strings.Cut(r, " comment ")
		if err := f.run(ctx, "ufw", append([]string{"--force", "delete"}, strings.Fields(plain)...)...); err != nil {
			return err
		}
	}
	return nil
}

// WebWarning says why the domains can't be reached through UFW; empty if they can, or
// without an active UFW.
func (f *Firewall) WebWarning(ctx context.Context) string {
	if !f.engine.Supported || f.engine.Run(ctx, io.Discard, "ufw", "version") != nil {
		return ""
	}
	if on, err := f.active(ctx); err != nil || !on {
		return ""
	}
	rules, err := f.rules(ctx)
	if err != nil {
		return ""
	}
	var closed []string
	for _, n := range []int{80, 443} {
		if !slices.ContainsFunc(rules, func(r string) bool { return opensWeb(r, n) }) {
			closed = append(closed, strconv.Itoa(n))
		}
	}
	if len(closed) == 0 {
		return ""
	}
	return "The firewall does not allow port " + strings.Join(closed, " and ") + ": domains and certificates need ports 80 and 443."
}

// opensWeb is opens for a web port, which the profiles of the web servers and lists
// of ports allow too.
func opensWeb(r string, n int) bool {
	if opens(r, port{n, "web"}) {
		return true
	}
	r, _, _ = strings.Cut(r, " comment ")
	action, target, _ := strings.Cut(r, " ")
	if action != "allow" && action != "limit" {
		return false
	}
	// more words, unless a quoted profile: "from" or "on" restrict the rule
	if strings.Contains(target, " ") && !strings.HasPrefix(target, "'") && !strings.HasPrefix(target, `"`) {
		return false
	}
	switch strings.Trim(target, `'"`) {
	case "WWW Full", "Nginx Full", "Apache Full":
		return true
	case "WWW", "Nginx HTTP", "Apache":
		return n == 80
	case "WWW Secure", "Nginx HTTPS", "Apache Secure":
		return n == 443
	}
	ports, proto, _ := strings.Cut(target, "/")
	return proto != "udp" && slices.Contains(strings.Split(ports, ","), strconv.Itoa(n))
}

// AllowContainers lets the containers of Podman through UFW, which otherwise drops what
// they send: forwarded traffic (denied by default, only ping passes) and the queries to the
// DNS of their networks, which listens on the server. The rules are bound to the bridges of
// the networks, so an address forged from outside doesn't match. Docker adds its own rules.
// Without UFW or Podman there is nothing to do; rules that exist are left as they are.
// Call it again after creating a network.
func (f *Firewall) AllowContainers(ctx context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.allowContainers(ctx)
}

func (f *Firewall) allowContainers(ctx context.Context) error {
	if !f.engine.Supported || f.engine.Run(ctx, io.Discard, "ufw", "version") != nil ||
		f.engine.Run(ctx, io.Discard, "podman", "--version") != nil {
		return nil
	}
	names, err := f.output(ctx, "podman", "network", "ls", "--format", "{{.Name}}")
	if err != nil {
		return fmt.Errorf("podman networks: %w", err)
	}
	args := append([]string{"network", "inspect", "--format", "{{.NetworkInterface}}"}, strings.Fields(names)...)
	bridges, err := f.output(ctx, "podman", args...)
	if err != nil {
		return fmt.Errorf("podman networks: %w", err)
	}
	for _, bridge := range strings.Fields(bridges) {
		// the bridges Podman names itself; macvlan networks use a card of the server
		if !podmanBridge.MatchString(bridge) {
			continue
		}
		if err := f.run(ctx, "ufw", "route", "allow", "in", "on", bridge); err != nil {
			return err
		}
		if err := f.run(ctx, "ufw", "allow", "in", "on", bridge, "to", "any", "port", "53"); err != nil {
			return err
		}
	}
	return nil
}

var podmanBridge = regexp.MustCompile(`^(cni-)?podman[0-9]+$`)

type port struct {
	Port int    `json:"port"`
	Name string `json:"name"`
}

type rule struct {
	Rule      string `json:"rule"`      // arguments of ufw, e.g. "allow 80/tcp"
	Protected bool   `json:"protected"` // keeps SSH or the panel reachable
}

type listener struct {
	Port    int    `json:"port"`
	Proto   string `json:"proto"`
	Address string `json:"address"`
	Process string `json:"process"`
	Docker  bool   `json:"docker"` // published by Docker: the rules don't apply
	Local   bool   `json:"local"`  // reachable only from the server
}

type state struct {
	Installed bool       `json:"installed"`
	Active    bool       `json:"active"`
	Pending   bool       `json:"pending"` // enabled, waiting for the confirmation
	Rules     []rule     `json:"rules"`
	Protected []port     `json:"protected"`
	Listening []listener `json:"listening"`
	System    []detected `json:"system"`
}

// output runs a command and returns what it printed.
func (f *Firewall) output(ctx context.Context, name string, args ...string) (string, error) {
	var out engine.LogBuffer
	err := f.engine.Run(ctx, &out, name, args...)
	return out.String(), err
}

// run is output for changes: the error carries the message of the command.
func (f *Firewall) run(ctx context.Context, name string, args ...string) error {
	out, err := f.output(ctx, name, args...)
	if err != nil {
		return fmt.Errorf("%s %s: %w %s", name, strings.Join(args, " "), err, strings.TrimSpace(out))
	}
	return nil
}

// protected lists the ports that must stay open.
func (f *Firewall) protected(ctx context.Context) []port {
	out := []port{}
	for _, n := range f.Panel() {
		out = append(out, port{n, "panel"})
	}
	config, err := f.output(ctx, "sshd", "-T")
	found := false
	if err == nil {
		for line := range strings.Lines(config) {
			fields := strings.Fields(line)
			if len(fields) == 2 && fields[0] == "port" {
				if n, err := strconv.Atoi(fields[1]); err == nil {
					out, found = append(out, port{n, "SSH"}), true
				}
			}
		}
	}
	if !found {
		out = append(out, port{22, "SSH"})
	}
	return out
}

// parseRules reads the output of "ufw show added", which also works while the
// firewall is disabled.
func parseRules(output string) []string {
	var out []string
	for line := range strings.Lines(output) {
		if r, ok := strings.CutPrefix(strings.TrimSpace(line), "ufw "); ok {
			out = append(out, r)
		}
	}
	return out
}

// opens reports whether a rule lets everybody reach the port.
func opens(r string, p port) bool {
	r, _, _ = strings.Cut(r, " comment ")
	f := strings.Fields(r)
	if len(f) != 2 || f[0] != "allow" && f[0] != "limit" {
		return false
	}
	number := strconv.Itoa(p.Port)
	return f[1] == number || f[1] == number+"/tcp" || p.Name == "SSH" && p.Port == 22 && f[1] == "OpenSSH"
}

// locksOut reports whether removing the rule would close a protected port.
func locksOut(rules []string, remove string, protected []port) bool {
	for _, p := range protected {
		if opens(remove, p) && !slices.ContainsFunc(rules, func(r string) bool { return r != remove && opens(r, p) }) {
			return true
		}
	}
	return false
}

var processName = regexp.MustCompile(`\(\("([^"]*)"`)

// parseListeners reads the output of "ss -H -tulnp".
func parseListeners(output string) []listener {
	out := []listener{}
	for line := range strings.Lines(output) {
		f := strings.Fields(line)
		if len(f) < 5 {
			continue
		}
		i := strings.LastIndex(f[4], ":")
		if i < 0 {
			continue
		}
		n, err := strconv.Atoi(f[4][i+1:])
		if err != nil {
			continue
		}
		l := listener{Port: n, Proto: f[0], Address: strings.Trim(f[4][:i], "[]")}
		if m := processName.FindStringSubmatch(line); m != nil {
			l.Process = m[1]
		}
		l.Docker = l.Process == "docker-proxy"
		host, _, _ := strings.Cut(l.Address, "%")
		if a, err := netip.ParseAddr(host); err == nil {
			l.Local = a.IsLoopback()
		}
		// the same port on IPv4 and IPv6 is one line
		if !slices.ContainsFunc(out, func(o listener) bool {
			return o.Port == l.Port && o.Proto == l.Proto && o.Process == l.Process && o.Local == l.Local
		}) {
			out = append(out, l)
		}
	}
	slices.SortStableFunc(out, func(a, b listener) int { return a.Port - b.Port })
	return out
}

func (f *Firewall) pending(ctx context.Context) bool {
	return f.engine.Run(ctx, io.Discard, "systemctl", "is-active", "--quiet", rollbackUnit+".timer") == nil
}

func (f *Firewall) active(ctx context.Context) (bool, error) {
	// the words of the status are translated with the locale of the server
	out, err := f.output(ctx, "env", "LC_ALL=C", "ufw", "status")
	if err != nil {
		return false, fmt.Errorf("ufw status: %w", err)
	}
	return strings.Contains(out, "Status: active"), nil
}

func (f *Firewall) rules(ctx context.Context) ([]string, error) {
	out, err := f.output(ctx, "env", "LC_ALL=C", "ufw", "show", "added")
	if err != nil {
		return nil, fmt.Errorf("ufw rules: %w", err)
	}
	return parseRules(out), nil
}

func (f *Firewall) serveState(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	s := state{Rules: []rule{}, Protected: f.protected(ctx), Listening: []listener{}}
	if out, err := f.output(ctx, "ss", "-H", "-tulnp"); err == nil {
		s.Listening = parseListeners(out)
	}
	s.System = f.detect(ctx)
	if s.Installed = f.engine.Run(ctx, io.Discard, "ufw", "version") == nil; s.Installed {
		rules, err := f.rules(ctx)
		if err == nil {
			s.Active, err = f.active(ctx)
		}
		if err != nil {
			fail(w, err)
			return
		}
		for _, line := range rules {
			s.Rules = append(s.Rules, rule{line, locksOut(rules, line, s.Protected)})
		}
		s.Pending = f.pending(ctx)
	}
	httpx.WriteJSON(w, s)
}

// enable opens the protected ports and the web ones, arms the rollback, then
// starts the firewall.
func (f *Firewall) enable(ctx context.Context) error {
	if f.engine.Run(ctx, io.Discard, "systemctl", "is-active", "--quiet", "firewalld") == nil {
		return errors.New("firewalld is running: two firewalls would conflict, stop it first")
	}
	on, err := f.active(ctx)
	if err != nil {
		return err
	}
	if on {
		return errors.New("the firewall is already enabled")
	}
	open := []int{80, 443}
	for _, p := range f.protected(ctx) {
		open = append(open, p.Port)
	}
	for _, p := range open {
		if err := f.run(ctx, "ufw", "allow", strconv.Itoa(p)+"/tcp"); err != nil {
			return err
		}
	}
	if err := f.allowContainers(ctx); err != nil {
		return err
	}
	if err := f.run(ctx, "systemd-run", "--collect", "--unit="+rollbackUnit, "--on-active="+strconv.Itoa(ConfirmSeconds)+"s",
		"--timer-property=AccuracySec=1s", "/usr/sbin/ufw", "--force", "disable"); err != nil {
		return fmt.Errorf("the automatic rollback could not be prepared, nothing was enabled: %w", err)
	}
	if err := f.run(ctx, "ufw", "--force", "enable"); err != nil {
		f.stopRollback(ctx)
		return err
	}
	return nil
}

func (f *Firewall) stopRollback(ctx context.Context) error {
	return f.run(ctx, "systemctl", "stop", rollbackUnit+".timer")
}

func (f *Firewall) serveEnabled(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Enabled bool `json:"enabled"`
	}
	f.change(w, r, &body, func(ctx context.Context) error {
		if body.Enabled {
			return f.enable(ctx)
		}
		if err := f.run(ctx, "ufw", "--force", "disable"); err != nil {
			return err
		}
		if f.pending(ctx) {
			return f.stopRollback(ctx)
		}
		return nil
	})
}

func (f *Firewall) serveConfirm(w http.ResponseWriter, r *http.Request) {
	var body struct{}
	f.change(w, r, &body, func(ctx context.Context) error {
		if !f.pending(ctx) {
			return errors.New("too late: the firewall was disabled again, or there is nothing to confirm")
		}
		return f.stopRollback(ctx)
	})
}

type newRule struct {
	Action string `json:"action"` // allow, deny or limit
	Port   string `json:"port"`   // number, or range as 8000:9000
	Proto  string `json:"proto"`  // tcp, udp or empty for both
	From   string `json:"from"`   // address or subnet; empty: anywhere
}

var portText = regexp.MustCompile(`^(\d{1,5})(?::(\d{1,5}))?$`)

// args validates a rule and returns the arguments of ufw.
func (n newRule) args(protected []port) ([]string, error) {
	if n.Action != "allow" && n.Action != "deny" && n.Action != "limit" {
		return nil, errors.New("choose allow, deny or limit")
	}
	if n.Proto != "" && n.Proto != "tcp" && n.Proto != "udp" {
		return nil, errors.New("choose TCP, UDP or both")
	}
	m := portText.FindStringSubmatch(n.Port)
	if m == nil {
		return nil, errors.New("enter a port, as 8080, or a range, as 8000:9000")
	}
	first, _ := strconv.Atoi(m[1])
	last := first
	if m[2] != "" {
		last, _ = strconv.Atoi(m[2])
		if n.Proto == "" || last <= first {
			return nil, errors.New("a range goes from the lower port to the higher one, and needs TCP or UDP")
		}
	}
	if first < 1 || last > 65535 {
		return nil, errors.New("ports are between 1 and 65535")
	}
	if n.Action == "deny" && n.Proto != "udp" {
		for _, p := range protected {
			if p.Port >= first && p.Port <= last {
				return nil, fmt.Errorf("port %d is used by %s: it can't be closed from here", p.Port, p.Name)
			}
		}
	}
	if n.From == "" {
		target := n.Port
		if n.Proto != "" {
			target += "/" + n.Proto
		}
		return []string{n.Action, target}, nil
	}
	from := ""
	if a, err := netip.ParseAddr(n.From); err == nil && a.Zone() == "" {
		from = a.String()
	} else if p, err := netip.ParsePrefix(n.From); err == nil {
		from = p.Masked().String()
	} else {
		return nil, errors.New("the source is an IP address or a subnet, as 192.168.1.0/24")
	}
	args := []string{n.Action, "from", from, "to", "any", "port", n.Port}
	if n.Proto != "" {
		args = append(args, "proto", n.Proto)
	}
	return args, nil
}

func (f *Firewall) serveAdd(w http.ResponseWriter, r *http.Request) {
	var body newRule
	f.change(w, r, &body, func(ctx context.Context) error {
		args, err := body.args(f.protected(ctx))
		if err != nil {
			return err
		}
		return f.run(ctx, "ufw", args...)
	})
}

func (f *Firewall) serveDelete(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Rule string `json:"rule"`
	}
	f.change(w, r, &body, func(ctx context.Context) error {
		rules, err := f.rules(ctx)
		if err != nil {
			return err
		}
		// only a listed rule: its words become arguments
		if !slices.Contains(rules, body.Rule) {
			return errors.New("this rule doesn't exist anymore")
		}
		if locksOut(rules, body.Rule, f.protected(ctx)) {
			return errors.New("this rule keeps SSH or the panel reachable: it can't be removed from here")
		}
		// ufw finds the rule without its comment
		plain, _, _ := strings.Cut(body.Rule, " comment ")
		return f.run(ctx, "ufw", deleteArgs(plain)...)
	})
}

// deleteArgs removes a listed rule: for a forwarding rule "route" comes before "delete".
func deleteArgs(rule string) []string {
	words := strings.Fields(rule)
	if len(words) > 0 && words[0] == "route" {
		return append([]string{"--force", "route", "delete"}, words[1:]...)
	}
	return append([]string{"--force", "delete"}, words...)
}

// change runs one change at a time, to the end even if the browser leaves.
func (f *Firewall) change(w http.ResponseWriter, r *http.Request, body any, apply func(context.Context) error) {
	if !httpx.ReadJSON(w, r, body) {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), time.Minute)
	defer cancel()
	if err := apply(ctx); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func fail(w http.ResponseWriter, err error) {
	log.Println("firewall:", err)
	http.Error(w, err.Error(), http.StatusConflict)
}

func (f *Firewall) Routes(mux *http.ServeMux, a httpx.Guard) {
	handle := func(pattern string, h http.HandlerFunc) {
		mux.HandleFunc(pattern, a.RequireAdmin(func(w http.ResponseWriter, r *http.Request) {
			if !f.engine.Supported {
				http.Error(w, "the firewall is managed only on a Linux server", http.StatusServiceUnavailable)
				return
			}
			h(w, r)
		}))
	}
	handle("GET /api/firewall", f.serveState)
	handle("POST /api/firewall/enabled", f.serveEnabled)
	handle("POST /api/firewall/confirm", f.serveConfirm)
	handle("POST /api/firewall/rules", f.serveAdd)
	handle("DELETE /api/firewall/rules", f.serveDelete)
}
