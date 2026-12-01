package services

import (
	"encoding/json"
	"testing"
)

// podman-compose refuses networks that a service names but the file doesn't declare
func TestGeneratedFilesDeclareTheirNetworks(t *testing.T) {
	specs := []serviceSpec{
		{Type: "image", Image: "nginx", Port: 80},
		{Type: "template", Template: "wordpress", Port: 80},
		{Type: "template", Template: "redis", Port: 6379},
		{Type: "git", Port: 3000, Domain: "a.example.com", HostPort: 20000},
		{Type: "compose", Compose: "services: {}", Expose: "app", Port: 80, Domain: "b.example.com", HostPort: 20001},
	}
	for _, spec := range specs {
		files, err := composeFiles("x", spec, "podman", map[string]string{})
		if err != nil {
			t.Fatal(err)
		}
		generated := files["compose.yaml"]
		if spec.Type == "compose" {
			generated = files["compose.override.yaml"]
		}
		var file struct {
			Services map[string]struct {
				Networks map[string]any `json:"networks"`
			} `json:"services"`
			Networks map[string]any `json:"networks"`
		}
		if err := json.Unmarshal(generated, &file); err != nil {
			t.Fatal(spec.Type, err)
		}
		for name, s := range file.Services {
			for used := range s.Networks {
				if _, declared := file.Networks[used]; !declared {
					t.Errorf("%s %s: service %s uses the undeclared network %q", spec.Type, spec.Template, name, used)
				}
			}
		}
	}
}
