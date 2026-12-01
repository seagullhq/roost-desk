package services

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"roost-desk/internal/httpx"
)

// inspection is what the create form shows before the service exists: what the repository
// would build and run. It is the same detection the deploy does, on a temporary clone.
type inspection struct {
	Build  string `json:"build"`  // dockerfile, compose or node
	File   string `json:"file"`   // Dockerfile or Compose file, for those builds
	Node   string `json:"node"`   // Node.js major, for node
	Start  string `json:"start"`  // start command, for node
	Before string `json:"before"` // command before the start, for node
}

// serveInspect clones the repository into a temporary folder and reports what it would build.
// Nothing is kept: the clone is removed at the end.
func (m *Manager) serveInspect(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Repo   string `json:"repo"`
		Branch string `json:"branch"`
	}
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	spec, err := serviceSpec{Type: "git", Name: "inspect", Repo: body.Repo, Branch: body.Branch, Port: 3000}.normalize()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	tmp, err := os.MkdirTemp("", "rd-inspect-")
	if err != nil {
		internalError(w, err)
		return
	}
	defer os.RemoveAll(tmp)
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	// the clone is a folder named source, as in a deploy
	var out logTail
	if err := m.clone(ctx, &out, tmp, spec); err != nil {
		http.Error(w, "the repository can't be cloned: "+err.Error(), http.StatusUnprocessableEntity)
		return
	}
	resolved, err := detectBuild(filepath.Join(tmp, "source"), spec)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnprocessableEntity)
		return
	}
	httpx.WriteJSON(w, inspectionOf(resolved))
}

// inspectionOf names the build of a resolved spec. A Node.js project has type node and no
// build of its own, so the type decides.
func inspectionOf(resolved serviceSpec) inspection {
	build := resolved.Build
	if resolved.Type == "node" {
		build = "node"
	}
	return inspection{Build: build, File: resolved.File, Node: resolved.Node, Start: resolved.Start, Before: resolved.Before}
}
