package files

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"roost-desk/internal/httpx"
)

// Each allowed folder has its own trash, so deleting is only a rename on the same
// disk. It is readable by the panel alone (0700): a web server can't publish it.
// An item is <id>/<name>, with the place it came from in <id>.json.
const trashDir = ".roost-trash"

type trashed struct {
	Root     string    `json:"root"`
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	From     string    `json:"from"`
	Deleted  time.Time `json:"deleted"`
	RootName string    `json:"rootName"`
}

// Delete moves a file or folder to the trash.
func (b Browser) Delete(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	t, err := b.target(r, path)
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
	if _, err := root.Lstat(t.path()); err != nil {
		fileError(w, err)
		return
	}
	if holdsDatabase(r.Context(), root, t.path()) {
		http.Error(w, "it is or contains a database file, or is too large to check", http.StatusForbidden)
		return
	}
	if err := root.Mkdir(trashDir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		fileError(w, err)
		return
	}
	// a link in its place would move the file somewhere else
	if info, err := root.Lstat(trashDir); err != nil || !info.IsDir() || root.Chmod(trashDir, 0o700) != nil {
		http.Error(w, "the trash of this folder can't be used", http.StatusConflict)
		return
	}
	id := strconv.FormatInt(time.Now().UnixNano(), 10)
	item := filepath.Join(trashDir, id)
	from, _ := json.Marshal(t.path())
	err = errors.Join(root.Mkdir(item, 0o700), root.WriteFile(item+".json", from, 0o600))
	if err == nil {
		err = root.Rename(t.path(), filepath.Join(item, t.name))
	}
	if err != nil {
		root.Remove(item + ".json")
		root.Remove(item)
		fileError(w, err)
		return
	}
	b.logf(r, "deleted %q", path)
	w.WriteHeader(http.StatusNoContent)
}

// item reads one trashed item of an allowed folder; from is relative to it.
func item(root *os.Root, id string) (from string, deleted time.Time, err error) {
	nanos, err := strconv.ParseUint(id, 10, 63)
	if err != nil {
		return "", deleted, fs.ErrNotExist
	}
	encoded, err := root.ReadFile(filepath.Join(trashDir, id+".json"))
	if err == nil {
		err = json.Unmarshal(encoded, &from)
	}
	if err == nil && !filepath.IsLocal(from) {
		err = errOutside
	}
	return from, time.Unix(0, int64(nanos)), err
}

// trashRoot opens an allowed folder by its exact path.
func (b Browser) trashRoot(r *http.Request, path string) (*os.Root, Root, error) {
	for _, allowed := range b.allowed(r) {
		if allowed.Path == path {
			root, err := os.OpenRoot(path)
			return root, allowed, err
		}
	}
	return nil, Root{}, errOutside
}

// Trash lists the deleted items of every folder, the latest first.
func (b Browser) Trash(w http.ResponseWriter, r *http.Request) {
	out := []trashed{}
	for _, allowed := range b.allowed(r) {
		root, err := os.OpenRoot(allowed.Path)
		if err != nil {
			continue
		}
		names, _ := fs.Glob(root.FS(), trashDir+"/*.json")
		for _, name := range names {
			id := strings.TrimSuffix(filepath.Base(name), ".json")
			if from, at, err := item(root, id); err == nil {
				out = append(out, trashed{allowed.Path, id, filepath.Base(from), filepath.Join(allowed.Path, from), at, allowed.Name})
			}
		}
		root.Close()
	}
	slices.SortFunc(out, func(x, y trashed) int { return cmp.Compare(y.Deleted.UnixNano(), x.Deleted.UnixNano()) })
	httpx.WriteJSON(w, out)
}

// Restore puts a trashed item back where it was, without replacing anything.
func (b Browser) Restore(w http.ResponseWriter, r *http.Request) {
	var body struct{ Root, ID string }
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	root, allowed, err := b.trashRoot(r, body.Root)
	if err != nil {
		fileError(w, err)
		return
	}
	defer root.Close()
	changes.Lock()
	defer changes.Unlock()
	from, _, err := item(root, body.ID)
	if err != nil {
		fileError(w, err)
		return
	}
	path := filepath.Join(allowed.Path, from)
	t, err := b.target(r, path)
	if errors.Is(err, fs.ErrNotExist) {
		http.Error(w, "the folder it came from no longer exists", http.StatusConflict)
		return
	} else if err != nil {
		fileError(w, err)
		return
	}
	// the resolved place: the original folder may have been reached through a link
	to, err := filepath.Rel(allowed.Path, path)
	if err != nil || t.name != filepath.Base(from) {
		fileError(w, errOutside)
		return
	}
	if _, err := root.Lstat(to); !errors.Is(err, fs.ErrNotExist) {
		fileError(w, fs.ErrExist)
		return
	}
	dir := filepath.Join(trashDir, body.ID)
	if err := root.Rename(filepath.Join(dir, t.name), to); err != nil {
		fileError(w, err)
		return
	}
	root.Remove(dir)
	root.Remove(dir + ".json")
	b.logf(r, "restored %q", path)
	w.WriteHeader(http.StatusNoContent)
}

// Purge deletes a trashed item for good.
func (b Browser) Purge(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	root, _, err := b.trashRoot(r, q.Get("root"))
	if err != nil {
		fileError(w, err)
		return
	}
	defer root.Close()
	changes.Lock()
	defer changes.Unlock()
	from, _, err := item(root, q.Get("id"))
	if err != nil {
		fileError(w, err)
		return
	}
	dir := filepath.Join(trashDir, q.Get("id"))
	if err := errors.Join(root.RemoveAll(dir), root.Remove(dir+".json")); err != nil {
		fileError(w, err)
		return
	}
	b.logf(r, "permanently deleted %q of %q", from, q.Get("root"))
	w.WriteHeader(http.StatusNoContent)
}
