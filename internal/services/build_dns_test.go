package services

import "testing"

func TestPodmanBuildDNS(t *testing.T) {
	if got := podmanBuildDNS("docker", []string{"1.1.1.1"}); got != nil {
		t.Errorf("docker gets a Podman option: %v", got)
	}
	if got := podmanBuildDNS("podman", []string{"1.1.1.1", "8.8.8.8"}); len(got) != 1 || got[0] != "--podman-build-args=--dns=1.1.1.1,8.8.8.8" {
		t.Errorf("podman: %v", got)
	}
}

func TestParseBuildDNS(t *testing.T) {
	if got, err := parseBuildDNS("1.1.1.1, 8.8.8.8"); err != nil || len(got) != 2 {
		t.Errorf("valid list: %v %v", got, err)
	}
	if got, err := parseBuildDNS(""); err != nil || got != nil {
		t.Errorf("empty means automatic: %v %v", got, err)
	}
	for _, bad := range []string{"localhost", "127.0.0.53", "0.0.0.0", "not-an-ip", "1.1.1.1,2.2.2.2,3.3.3.3,4.4.4.4"} {
		if _, err := parseBuildDNS(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
