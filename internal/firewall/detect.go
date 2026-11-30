package firewall

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
)

// detected is one of the firewall tools of a Linux system.
type detected struct {
	Name      string `json:"name"`
	Installed bool   `json:"installed"`
	Active    bool   `json:"active"` // filtering, or its rules are loaded
	Detail    string `json:"detail"`
}

// detect reports which firewalls the server has. UFW and firewalld manage the
// rules of the kernel, which nftables and iptables show.
func (f *Firewall) detect(ctx context.Context) []detected {
	has := func(name string, args ...string) bool { return f.engine.Run(ctx, io.Discard, name, args...) == nil }
	unit := func(name string) bool { return has("systemctl", "is-active", "--quiet", name) }

	ufw := detected{Name: "UFW", Installed: has("ufw", "version")}
	if ufw.Installed {
		if on, err := f.active(ctx); err != nil {
			ufw.Detail = "State unknown."
		} else {
			ufw.Active = on
		}
	}

	firewalld := detected{Name: "firewalld", Installed: has("firewall-cmd", "--version")}
	firewalld.Active = firewalld.Installed && unit("firewalld")

	nft := detected{Name: "nftables"}
	if out, err := f.output(ctx, "nft", "list", "tables"); err == nil {
		nft.Installed = true
		var tables []string
		for line := range strings.Lines(out) {
			if t, ok := strings.CutPrefix(strings.TrimSpace(line), "table "); ok {
				tables = append(tables, t)
			}
		}
		service := unit("nftables")
		nft.Active = service || len(tables) > 0
		if len(tables) > 0 {
			nft.Detail = "Tables in the kernel: " + strings.Join(tables, ", ") + "."
		}
		if service {
			nft.Detail = strings.TrimSpace("The nftables service loads /etc/nftables.conf. " + nft.Detail)
		}
	}

	iptables := detected{Name: "iptables"}
	if version, err := f.output(ctx, "iptables", "--version"); err == nil {
		iptables.Installed = true
		out, err := f.output(ctx, "iptables", "-S")
		if err != nil {
			iptables.Detail = strings.TrimSpace(version)
		} else {
			lines := slices.Collect(strings.Lines(out))
			count := 0
			policy := "unknown"
			for _, line := range lines {
				if strings.HasPrefix(line, "-A ") {
					count++
				}
				if p, ok := strings.CutPrefix(line, "-P INPUT "); ok {
					policy = strings.TrimSpace(p)
				}
			}
			iptables.Active = count > 0 || policy == "DROP"
			iptables.Detail = fmt.Sprintf("%s. %d rules, incoming connections by default: %s.", strings.TrimSpace(version), count, policy)
		}
	}
	return []detected{ufw, firewalld, nft, iptables}
}
