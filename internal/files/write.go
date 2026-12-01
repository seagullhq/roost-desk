package files

import (
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"roost-desk/internal/httpx"
)

const maxUpload = 1 << 30

// changes makes "check, then rename" a single step among the requests of the panel.
var changes sync.Mutex

func validName(name string) bool {
	return name != "" && name != "." && name != ".." && len(name) <= 255 && utf8.ValidString(name) &&
		!strings.ContainsAny(name, `/\`) && !strings.ContainsFunc(name, unicode.IsControl) && !reserved(name)
}

// target is a name inside an existing folder: the file or folder to create or change.
// The name itself is not resolved, so a link is changed and not what it points to.
type target struct {
	location        // the parent folder
	name     string // inside it
}

func (t target) path() string { return filepath.Join(t.rel, t.name) }

func (b Browser) target(r *http.Request, p string) (target, error) {
	p = filepath.Clean(p)
	parent, err := b.resolve(r, filepath.Dir(p))
	if err != nil {
		return target{}, err
	}
	t := target{parent, filepath.Base(p)}
	if !validName(t.name) {
		return t, errOutside
	}
	// an allowed or protected folder can't be replaced, nor a folder that contains one
	real := filepath.Join(t.dir, t.path())
	for _, root := range b.allowed(r) {
		if within(root.Path, p) {
			return t, errOutside
		}
	}
	for _, h := range b.Hidden {
		if within(h, real) || within(real, h) {
			return t, errOutside
		}
	}
	return t, nil
}

var errNotFile = errors.New("not a file")

// check says whether the content of the target may be written now. It returns the
// file to replace, nil if there is none.
func check(root *os.Root, path, match string, overwrite bool) (fs.FileInfo, int, string) {
	info, err := root.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if match != "" {
			return nil, http.StatusPreconditionFailed, "the file no longer exists"
		}
		return nil, 0, ""
	case err != nil:
		return nil, http.StatusInternalServerError, "the file can't be read"
	case !info.Mode().IsRegular():
		return nil, http.StatusConflict, "this name belongs to a folder or a link"
	case links(info) > 1:
		return nil, http.StatusConflict, "the file has more than one name (hard links): change it from the terminal"
	case match != "" && match != etag(info):
		return nil, http.StatusPreconditionFailed, "the file changed on the server: open it again"
	case match == "" && !overwrite:
		return nil, http.StatusConflict, "something with this name already exists"
	}
	return info, 0, ""
}

// Write creates or replaces a file with the body of the request. It replaces an
// existing file only with ?overwrite=1, or with the If-Match of its current content.
// The content appears at once, complete.
func (b Browser) Write(w http.ResponseWriter, r *http.Request) {
	path, match := r.URL.Query().Get("path"), r.Header.Get("If-Match")
	t, err := b.target(r, path)
	if err != nil {
		fileError(w, err)
		return
	}
	// editing a link changes the file it points to, which must be inside the folder too
	if info, e := os.Lstat(filepath.Join(t.dir, t.path())); e == nil && info.Mode()&fs.ModeSymlink != 0 && match != "" {
		l, err := b.resolve(r, path)
		if err == nil {
			t, err = b.target(r, filepath.Join(l.root.Path, l.rel))
		}
		if err != nil {
			fileError(w, err)
			return
		}
	}
	root, err := t.open()
	if err != nil {
		fileError(w, err)
		return
	}
	defer root.Close()
	if isDatabase(root, t.path()) {
		fileError(w, errDatabase)
		return
	}
	overwrite := r.URL.Query().Get("overwrite") == "1"
	// before receiving the content: a refused upload stops at once
	if _, status, msg := check(root, t.path(), match, overwrite); status != 0 {
		http.Error(w, msg, status)
		return
	}

	temp := filepath.Join(t.rel, ".roost-upload-"+rand.Text())
	f, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		fileError(w, err)
		return
	}
	defer root.Remove(temp) // nothing is left after a failure
	defer f.Close()
	if _, err := io.Copy(f, http.MaxBytesReader(w, r.Body, maxUpload)); err != nil {
		var large *http.MaxBytesError
		if errors.As(err, &large) {
			http.Error(w, "the file is larger than 1 GB", http.StatusRequestEntityTooLarge)
		} else {
			fileError(w, err)
		}
		return
	}

	// slow disks are waited for before taking the lock of every change
	if err := f.Sync(); err != nil {
		fileError(w, err)
		return
	}
	if sqliteContent(root, temp) {
		fileError(w, errDatabase)
		return
	}

	changes.Lock()
	defer changes.Unlock()
	if isDatabase(root, t.path()) { // created while receiving the content
		fileError(w, errDatabase)
		return
	}
	old, status, msg := check(root, t.path(), match, overwrite)
	if status != 0 {
		http.Error(w, msg, status)
		return
	}
	// the owner of the replaced file, else the one of the folder. Only the permission
	// bits are kept: new content must not inherit setuid
	mode, owner := fs.FileMode(0o644), old
	if old != nil {
		mode = old.Mode().Perm()
	} else if owner, err = root.Stat(t.rel); err != nil {
		fileError(w, err)
		return
	}
	chown(f, owner)
	err = f.Chmod(mode)
	if err == nil && old != nil {
		var current *os.File
		if current, err = root.Open(t.path()); err == nil {
			err = copyAttributes(current, f) // after the mode: an access list defines it
			current.Close()
		}
	}
	if err == nil {
		err = root.Rename(temp, t.path())
	}
	if err != nil {
		fileError(w, err)
		return
	}
	// the new name survives a power loss
	if dir, err := root.Open(t.rel); err == nil {
		dir.Sync()
		dir.Close()
	}
	if info, err := root.Lstat(t.path()); err == nil {
		w.Header().Set("ETag", etag(info))
	}
	b.logf(r, "wrote %q", filepath.Join(t.clean, t.name))
	w.WriteHeader(http.StatusNoContent)
}

type named struct{ Path, Name string }

// Mkdir creates a folder.
func (b Browser) Mkdir(w http.ResponseWriter, r *http.Request) {
	var body named
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	if !validName(body.Name) {
		http.Error(w, "this name can't be used", http.StatusBadRequest)
		return
	}
	t, err := b.target(r, filepath.Join(body.Path, body.Name))
	if err != nil {
		fileError(w, err)
		return
	}
	root, err := t.open()
	if err != nil {
		fileError(w, err)
		return
	}
	defer root.Close()
	if err := root.Mkdir(t.path(), 0o755); err != nil {
		fileError(w, err)
		return
	}
	if parent, err := root.Stat(t.rel); err == nil {
		if f, err := root.Open(t.path()); err == nil {
			chown(f, parent)
			f.Close()
		}
	}
	b.logf(r, "created folder %q", filepath.Join(t.clean, t.name))
	w.WriteHeader(http.StatusNoContent)
}

// Rename changes the name of a file or folder, which stays where it is.
func (b Browser) Rename(w http.ResponseWriter, r *http.Request) {
	var body named
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	if !validName(body.Name) {
		http.Error(w, "this name can't be used", http.StatusBadRequest)
		return
	}
	t, err := b.target(r, body.Path)
	if err != nil {
		fileError(w, err)
		return
	}
	root, err := t.open()
	if err != nil {
		fileError(w, err)
		return
	}
	defer root.Close()
	changes.Lock()
	defer changes.Unlock()
	to := filepath.Join(t.rel, body.Name)
	// a folder may have any name, a file must not take the one of a database
	info, err := root.Lstat(t.path())
	if err != nil {
		fileError(w, err)
		return
	}
	if holdsDatabase(r.Context(), root, t.path()) || !info.IsDir() && databaseName(body.Name) {
		fileError(w, errDatabase)
		return
	}
	// ponytail: another process can create the name between the check and the rename;
	// RENAME_NOREPLACE if that matters
	if _, err := root.Lstat(to); !errors.Is(err, fs.ErrNotExist) {
		fileError(w, fs.ErrExist)
		return
	}
	if err := root.Rename(t.path(), to); err != nil {
		fileError(w, err)
		return
	}
	b.logf(r, "renamed %q to %q", body.Path, body.Name)
	w.WriteHeader(http.StatusNoContent)
}
