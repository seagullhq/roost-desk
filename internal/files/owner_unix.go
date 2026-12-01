//go:build unix

package files

import (
	"io/fs"
	"os"
	"syscall"
)

// chown gives f the owner of like. The panel runs as root: without this every new
// file would belong to root and the service using the folder couldn't change it.
func chown(f *os.File, like fs.FileInfo) {
	if s, ok := like.Sys().(*syscall.Stat_t); ok {
		f.Chown(int(s.Uid), int(s.Gid)) // fails only when not root
	}
}
