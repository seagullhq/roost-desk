package main

import (
	"net/http"
	"os"
	"runtime"
	"strings"

	"roost-desk/internal/httpx"
)

// serverSettings is what Server Settings shows about this installation. Read only:
// values change in the environment of the service. Never add secrets here.
type serverSettings struct {
	Hostname    string   `json:"hostname"`
	OS          string   `json:"os"` // empty if unknown
	Arch        string   `json:"arch"`
	DataDir     string   `json:"dataDir"`
	FileRoots   []string `json:"fileRoots"`
	BreachCheck bool     `json:"breachCheck"`
}

// osName reads the readable name of the system from the content of /etc/os-release.
func osName(release string) string {
	for line := range strings.Lines(release) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "PRETTY_NAME="); ok {
			return strings.Trim(v, `"'`)
		}
	}
	return ""
}

func serveSettings(s serverSettings) http.HandlerFunc {
	s.Arch = runtime.GOARCH
	return func(w http.ResponseWriter, _ *http.Request) {
		out := s
		out.Hostname, _ = os.Hostname() // it can change while running
		httpx.WriteJSON(w, out)
	}
}
