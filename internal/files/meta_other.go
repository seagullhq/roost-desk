//go:build !linux

package files

import (
	"fmt"
	"io/fs"
	"os"
)

// the panel manages Linux servers: elsewhere the browser is only for development

func etag(info fs.FileInfo) string {
	return fmt.Sprintf(`"%d-%d"`, info.ModTime().UnixNano(), info.Size())
}

func links(fs.FileInfo) uint64 { return 1 }

func copyAttributes(_, _ *os.File) error { return nil }
