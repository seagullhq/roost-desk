package firewall

import "testing"

func TestOpensWeb(t *testing.T) {
	for rule, want := range map[string]bool{
		"allow 80/tcp": true, "allow 80": true, "allow 80,443/tcp": true, "allow 'Nginx Full'": true,
		"allow 80/udp": false, "deny 80/tcp": false, "allow from 10.0.0.1 to any port 80": false,
		"allow in on eth0 to any port 22,80": false, "allow from 10.0.0.0/8 to any port 22,80 proto tcp": false,
		"allow from 10.0.0.1 to any app 'Nginx Full'": false, "allow in on eth0 to any app 'Nginx Full'": false,
		"allow 22,80/tcp comment 'from the office'": true,
	} {
		if opensWeb(rule, 80) != want {
			t.Error(rule)
		}
	}
}
