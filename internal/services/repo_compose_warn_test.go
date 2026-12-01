package services

import "testing"

func TestSkipWarnings(t *testing.T) {
	for in, want := range map[string]string{
		"level=warning msg=\"x {y}\"\n{\n}": "{\n}",
		"{}":                                "{}",
		"boom":                              "boom",
	} {
		if got := string(skipWarnings([]byte(in))); got != want {
			t.Error(in, got)
		}
	}
}
