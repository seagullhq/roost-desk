package services

import "testing"

func TestLocalName(t *testing.T) {
	for name, want := range map[string]bool{
		"new-1.localhost": true, "localhost": true, "app.internal": true,
		"app.example.com": false, "mylocalhost": false,
	} {
		if localName(name) != want {
			t.Error(name)
		}
	}
}
