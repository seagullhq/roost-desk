//go:build !embed

// Package web provides the built web app. Without the "embed" tag it is read from
// disk, so Go compiles even before the first web build.
package web

import (
	"io/fs"
	"os"
)

// Embedded reports whether the web app is inside the binary.
const Embedded = false

// Dist returns the files of web/dist, relative to the working directory.
func Dist() fs.FS {
	return os.DirFS("web/dist")
}
