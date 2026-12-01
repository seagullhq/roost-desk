//go:build embed

// Package web provides the built web app. With the "embed" tag it is inside the
// binary, so web/dist must be built first.
package web

import (
	"embed"
	"io/fs"
)

// Embedded reports whether the web app is inside the binary.
const Embedded = true

//go:embed dist
var built embed.FS

// Dist returns the files of web/dist.
func Dist() fs.FS {
	sub, err := fs.Sub(built, "dist")
	if err != nil {
		panic(err) // "dist" is a valid path: not reachable
	}
	return sub
}
