//go:build !unix

package files

import (
	"io/fs"
	"os"
)

func chown(*os.File, fs.FileInfo) {}
