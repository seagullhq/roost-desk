package main

import "testing"

func TestOSName(t *testing.T) {
	if got := osName("NAME=x\nPRETTY_NAME=\"Ubuntu 26.04 LTS\"\n"); got != "Ubuntu 26.04 LTS" {
		t.Fatal(got)
	}
	if got := osName(""); got != "" {
		t.Fatal(got)
	}
}
