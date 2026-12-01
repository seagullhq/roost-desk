package services

import (
	"errors"
	"net/http"
	"net/netip"
	"slices"
	"strings"

	"roost-desk/internal/httpx"
)

// Behind NAT the server doesn't see its public addresses: the administrator enters them,
// and the DNS check compares the records with them too.

const publicIPsSetting = "public_ips"

// parsePublicIPs checks the addresses typed by the administrator.
func parsePublicIPs(values []string) ([]netip.Addr, error) {
	out := []netip.Addr{}
	for _, v := range values {
		if v = strings.TrimSpace(v); v == "" {
			continue
		}
		ip, err := netip.ParseAddr(v)
		ip = ip.Unmap()
		if err != nil || ip.Zone() != "" || !ip.IsGlobalUnicast() || ip.IsPrivate() {
			return nil, errors.New("not a public IP address: " + v)
		}
		if !slices.Contains(out, ip) {
			out = append(out, ip)
		}
	}
	if len(out) > 16 {
		return nil, errors.New("at most 16 addresses")
	}
	return out, nil
}

func (m *Manager) configuredIPs() ([]netip.Addr, error) {
	value, err := m.setting(publicIPsSetting)
	if err != nil {
		return nil, err
	}
	return parsePublicIPs(strings.Split(value, ","))
}

// publicIPs are the addresses of the network cards and those of the setting.
func (m *Manager) publicIPs() []netip.Addr {
	out := m.serverIPs()
	// an error leaves the addresses of the cards: the page reads the setting itself
	configured, _ := m.configuredIPs()
	for _, ip := range configured {
		if !slices.Contains(out, ip) {
			out = append(out, ip)
		}
	}
	return out
}

func ipStrings(ips []netip.Addr) []string {
	out := []string{}
	for _, ip := range ips {
		out = append(out, ip.String())
	}
	return out
}

func (m *Manager) serveSetPublicIPs(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IPs []string `json:"ips"`
	}
	if !httpx.ReadJSON(w, r, &body) || !m.holdRestore(w) {
		return
	}
	defer m.restoreMu.RUnlock()
	ips, err := parsePublicIPs(body.IPs)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := m.saveSetting(publicIPsSetting, strings.Join(ipStrings(ips), ",")); err != nil {
		internalError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
