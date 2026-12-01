package files

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// etag changes whenever a file does, also when the new content has the same size and
// time as the old one (cp -p, rsync): the inode or its change time differ.
func etag(info fs.FileInfo) string {
	tag := fmt.Sprintf("%d-%d", info.ModTime().UnixNano(), info.Size())
	if s, ok := info.Sys().(*syscall.Stat_t); ok {
		tag += fmt.Sprintf("-%d-%d-%d", s.Ino, s.Ctim.Sec, s.Ctim.Nsec)
	}
	return `"` + tag + `"`
}

// links is the number of names of a file.
func links(info fs.FileInfo) uint64 {
	if s, ok := info.Sys().(*syscall.Stat_t); ok {
		return uint64(s.Nlink)
	}
	return 1
}

// copyAttributes gives to the extended attributes of from: access lists and security
// labels. Without them a saved file could become readable by more people.
func copyAttributes(from, to *os.File) error {
	size, err := unix.Flistxattr(int(from.Fd()), nil)
	if errors.Is(err, unix.ENOTSUP) || err == nil && size == 0 {
		return nil
	} else if err != nil {
		return err
	}
	names := make([]byte, size)
	if size, err = unix.Flistxattr(int(from.Fd()), names); err != nil {
		return err
	}
	for _, name := range bytes.Split(names[:size], []byte{0}) {
		if len(name) == 0 {
			continue
		}
		n, err := unix.Fgetxattr(int(from.Fd()), string(name), nil)
		if err != nil {
			return err
		}
		value := make([]byte, n)
		if n, err = unix.Fgetxattr(int(from.Fd()), string(name), value); err != nil {
			return err
		}
		// new content must not inherit privileges
		if string(name) == "security.capability" {
			continue
		}
		if err := unix.Fsetxattr(int(to.Fd()), string(name), value[:n], 0); err != nil {
			return fmt.Errorf("attribute %s: %w", name, err)
		}
	}
	return nil
}
