package files

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// SQLite databases live inside the folders of many applications. Changing, moving or
// copying one in use corrupts it, and it holds passwords: the browser shows that it
// exists and does nothing else with it.

var errDatabase = errors.New("database files can't be opened or changed here")

// a folder larger than this can't be checked, so it isn't moved or deleted
const maxScan = 100_000

var databaseExtensions = []string{".db", ".sqlite", ".sqlite3", ".db3"}

// databaseName reports whether the name is one of a database or of its journals,
// even for a file that doesn't exist yet.
func databaseName(name string) bool {
	name = strings.ToLower(name)
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		name = strings.TrimSuffix(name, suffix)
	}
	return slices.Contains(databaseExtensions, filepath.Ext(name))
}

// sqliteContent reads the header of a regular file; other kinds are never opened.
func sqliteContent(root *os.Root, path string) bool {
	if info, err := root.Lstat(path); err != nil || !info.Mode().IsRegular() {
		return false
	}
	f, err := root.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	header := make([]byte, 16)
	_, err = io.ReadFull(f, header)
	return err == nil && string(header) == "SQLite format 3\x00"
}

// isDatabase reports whether path is a database file, by its name, its content or the
// content of the database it is the journal of. A folder never is one.
func isDatabase(root *os.Root, path string) bool {
	if info, err := root.Lstat(path); err == nil && info.IsDir() {
		return false
	}
	if databaseName(filepath.Base(path)) || sqliteContent(root, path) {
		return true
	}
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		if main, ok := strings.CutSuffix(path, suffix); ok && sqliteContent(root, main) {
			return true
		}
	}
	return false
}

// holdsDatabase reports whether path is a database or a folder with one inside. Links
// are not followed. What can't be checked counts as a database.
func holdsDatabase(ctx context.Context, root *os.Root, path string) bool {
	info, err := root.Lstat(path)
	if err != nil {
		return !errors.Is(err, fs.ErrNotExist)
	}
	if !info.IsDir() {
		return isDatabase(root, path)
	}
	found, seen := false, 0
	err = fs.WalkDir(root.FS(), filepath.ToSlash(path), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if seen++; seen > maxScan || ctx.Err() != nil {
			return errDatabase
		}
		if !d.IsDir() && isDatabase(root, filepath.FromSlash(p)) {
			found = true
			return fs.SkipAll
		}
		return nil
	})
	return found || err != nil
}

// databaseAt is isDatabase for a resolved path of an allowed folder. The name is the
// resolved one, so a link doesn't hide it.
func databaseAt(dir, rel string) bool {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return true
	}
	defer root.Close()
	return isDatabase(root, rel)
}
