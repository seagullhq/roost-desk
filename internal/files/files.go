// Package files is the read-only file browser.
package files

import (
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"roost-desk/internal/httpx"
)

const maxEntries = 5000

// Browser is a read-only view of the configured folders.
type Browser struct {
	roots []string
	// Extra lists more folders, shown under a name of their own, that depend on who
	// is asking. Optional.
	Extra func(*http.Request) []Root
}

// Root is a folder that can be browsed.
type Root struct{ Name, Path string }

// allowed returns the folders the request can browse.
func (b Browser) allowed(r *http.Request) []Root {
	var out []Root
	for _, p := range b.roots {
		out = append(out, Root{p, p})
	}
	if b.Extra != nil {
		for _, x := range b.Extra(r) {
			if filepath.IsAbs(x.Path) {
				out = append(out, Root{x.Name, filepath.Clean(x.Path)})
			}
		}
	}
	return out
}

func New(list string) Browser {
	var b Browser
	for _, p := range filepath.SplitList(list) {
		if filepath.IsAbs(p) {
			b.roots = append(b.roots, filepath.Clean(p))
		}
	}
	return b
}

type entry struct {
	Name     string    `json:"name"`
	Path     string    `json:"path"`
	Type     string    `json:"type"` // dir, file, link, other
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

type listing struct {
	Path      string  `json:"path"`   // empty: the list of roots
	Parent    string  `json:"parent"` // empty: the parent is the list of roots
	Entries   []entry `json:"entries"`
	Truncated bool    `json:"truncated"`
}

var errOutside = errors.New("path outside the allowed folders")

// open resolves an absolute path inside one of the roots. os.Root rejects ".." and
// symlinks that lead outside the root.
func open(roots []Root, p string) (f *os.File, root, clean string, err error) {
	clean = filepath.Clean(p)
	for _, allowed := range roots {
		root = allowed.Path
		rel, err := filepath.Rel(root, clean)
		if err != nil || !filepath.IsLocal(rel) {
			continue
		}
		r, err := os.OpenRoot(root)
		if err != nil {
			return nil, "", "", err
		}
		defer r.Close()
		// check the type first: opening a named pipe would block
		info, err := r.Stat(rel)
		if err != nil {
			return nil, "", "", err
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return nil, "", "", errOutside
		}
		f, err := r.Open(rel)
		return f, root, clean, err
	}
	return nil, "", "", errOutside
}

func fileError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		http.Error(w, "not found", http.StatusNotFound)
	case errors.Is(err, fs.ErrPermission):
		http.Error(w, "permission denied", http.StatusForbidden)
	default:
		http.Error(w, "this path can't be opened", http.StatusForbidden)
	}
}

func (b Browser) List(w http.ResponseWriter, r *http.Request) {
	out := listing{Entries: []entry{}}
	p := r.URL.Query().Get("path")
	if p == "" {
		for _, root := range b.allowed(r) {
			if info, err := os.Stat(root.Path); err == nil && info.IsDir() {
				out.Entries = append(out.Entries, entry{Name: root.Name, Path: root.Path, Type: "dir", Modified: info.ModTime()})
			}
		}
		httpx.WriteJSON(w, out)
		return
	}

	f, root, clean, err := open(b.allowed(r), p)
	if err != nil {
		fileError(w, err)
		return
	}
	defer f.Close()
	items, err := f.ReadDir(maxEntries + 1)
	if err != nil && err != io.EOF {
		fileError(w, err)
		return
	}
	if len(items) > maxEntries {
		items, out.Truncated = items[:maxEntries], true
	}
	out.Path = clean
	if clean != root {
		out.Parent = filepath.Dir(clean)
	}
	for _, it := range items {
		info, err := it.Info()
		if err != nil {
			continue // removed while listing
		}
		kind := "other"
		switch m := info.Mode(); {
		case m.IsDir():
			kind = "dir"
		case m.IsRegular():
			kind = "file"
		case m&fs.ModeSymlink != 0:
			kind = "link"
		}
		out.Entries = append(out.Entries, entry{
			Name: it.Name(), Path: filepath.Join(clean, it.Name()), Type: kind,
			Size: info.Size(), Modified: info.ModTime(),
		})
	}
	// folders first, then by name
	slices.SortFunc(out.Entries, func(x, y entry) int {
		if (x.Type == "dir") != (y.Type == "dir") {
			if x.Type == "dir" {
				return -1
			}
			return 1
		}
		return strings.Compare(x.Name, y.Name)
	})
	httpx.WriteJSON(w, out)
}

// content always downloads as opaque bytes: a file on the server must never run as a page.
func (b Browser) Content(w http.ResponseWriter, r *http.Request) {
	f, _, clean, err := open(b.allowed(r), r.URL.Query().Get("path"))
	if err != nil {
		fileError(w, err)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.Error(w, "not a file", http.StatusBadRequest)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filepath.Base(clean)}))
	h.Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	io.CopyN(w, f, info.Size())
}
