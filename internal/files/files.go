// Package files is the file browser.
package files

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"roost-desk/internal/httpx"
)

const maxEntries = 5000

// Browser gives access to the configured folders, and to nothing outside them.
type Browser struct {
	roots []string
	// Extra lists more folders, shown under a name of their own, that depend on who
	// is asking. Optional.
	Extra func(*http.Request) []Root
	// DB keeps the folders added from the panel. Optional.
	DB *sql.DB
	// Hidden are folders never opened, whatever contains them: the data of the panel.
	Hidden []string
	// User names who is asking, for the log. Optional.
	User func(*http.Request) string
	// Confirm checks the password of the caller again; it answers on failure.
	Confirm func(http.ResponseWriter, *http.Request, string) bool
}

// Root is a folder that can be browsed.
type Root struct {
	Name, Path string
	Service    string // set for the volume of a service
}

var rootNames = map[string]string{"/var/www": "Websites", "/srv": "Served data"}

// allowed returns the folders the request can browse.
func (b Browser) allowed(r *http.Request) []Root {
	var out []Root
	add := func(name, path, service string) {
		if !slices.ContainsFunc(out, func(x Root) bool { return x.Path == path }) {
			out = append(out, Root{name, path, service})
		}
	}
	for _, p := range b.roots {
		add(cmp.Or(rootNames[p], filepath.Base(p)), p, "")
	}
	custom, err := b.custom()
	if err != nil {
		log.Println("files:", err)
	}
	for _, x := range custom {
		// the folder may have become a link to a protected one
		if real, err := filepath.EvalSymlinks(x.Path); err == nil && !b.denied(real) {
			add(x.Name, x.Path, "")
		}
	}
	if b.Extra != nil {
		extra, ok := r.Context().Value(extraKey{}).(func() []Root)
		if !ok {
			extra = func() []Root { return b.Extra(r) }
		}
		for _, x := range extra() {
			if filepath.IsAbs(x.Path) {
				add(x.Name, filepath.Clean(x.Path), x.Service)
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

// Routes serves the file browser to every user of the panel; only administrators
// change which folders it shows.
func (b Browser) Routes(mux *http.ServeMux, guard httpx.Guard) {
	a := cached{guard, b}
	mux.HandleFunc("GET /api/files", a.Require(b.List))
	mux.HandleFunc("GET /api/files/content", a.Require(b.Content))
	mux.HandleFunc("PUT /api/files/content", a.Require(b.Write))
	mux.HandleFunc("POST /api/files/folder", a.Require(b.Mkdir))
	mux.HandleFunc("POST /api/files/rename", a.Require(b.Rename))
	mux.HandleFunc("DELETE /api/files", a.Require(b.Delete))
	mux.HandleFunc("GET /api/files/trash", a.Require(b.Trash))
	mux.HandleFunc("POST /api/files/trash", a.Require(b.Restore))
	mux.HandleFunc("DELETE /api/files/trash", a.Require(b.Purge))
	mux.HandleFunc("GET /api/files/roots", a.RequireAdmin(b.Roots))
	mux.HandleFunc("POST /api/files/roots", a.RequireAdmin(b.AddRoot))
	mux.HandleFunc("DELETE /api/files/roots", a.RequireAdmin(b.RemoveRoot))
}

type extraKey struct{}

// cached asks for the extra folders once in each request, after the guard.
type cached struct {
	guard httpx.Guard
	b     Browser
}

func (c cached) once(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if c.b.Extra != nil {
			asked := r
			extra := sync.OnceValue(func() []Root { return c.b.Extra(asked) })
			r = r.WithContext(context.WithValue(r.Context(), extraKey{}, extra))
		}
		h(w, r)
	}
}

func (c cached) Require(h http.HandlerFunc) http.HandlerFunc { return c.guard.Require(c.once(h)) }
func (c cached) RequireAdmin(h http.HandlerFunc) http.HandlerFunc {
	return c.guard.RequireAdmin(c.once(h))
}

func (b Browser) logf(r *http.Request, format string, args ...any) {
	user := ""
	if b.User != nil {
		user = b.User(r)
	}
	log.Printf("files: user %q "+format, append([]any{user}, args...)...)
}

type entry struct {
	Name     string    `json:"name"`
	Path     string    `json:"path"`
	Type     string    `json:"type"` // dir, file, link, other
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
	Link     bool      `json:"link,omitempty"` // a symbolic link; Type is the one of its target
	Service  string    `json:"service,omitempty"`
}

type listing struct {
	Path      string  `json:"path"`   // empty: the list of roots
	Parent    string  `json:"parent"` // empty: the parent is the list of roots
	Root      string  `json:"root"`   // allowed folder that contains Path
	RootName  string  `json:"rootName"`
	Entries   []entry `json:"entries"`
	Truncated bool    `json:"truncated"`
}

var errOutside = errors.New("path outside the allowed folders")

// reserved names are never shown or changed: SSH keys would give a login to the
// server, and ".roost-" files are the trash and the uploads in progress.
func reserved(name string) bool { return name == ".ssh" || strings.HasPrefix(name, ".roost-") }

// within reports whether path is dir or inside it.
func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && filepath.IsLocal(rel)
}

func (b Browser) hidden(real string) bool {
	return slices.ContainsFunc(b.Hidden, func(h string) bool { return within(real, h) })
}

// location is an existing path inside an allowed folder, with its links resolved.
type location struct {
	root  Root
	clean string // as asked
	dir   string // the allowed folder, resolved
	rel   string // the path inside dir, resolved
}

func (l location) open() (*os.Root, error) { return os.OpenRoot(l.dir) }

// resolve finds an existing path. Links are followed only while they stay inside
// the allowed folder; os.Root enforces it again when the path is used.
func (b Browser) resolve(r *http.Request, p string) (location, error) {
	l := location{clean: filepath.Clean(p)}
	// the deepest allowed folder wins
	for _, root := range b.allowed(r) {
		if within(l.clean, root.Path) && len(root.Path) > len(l.root.Path) {
			l.root = root
		}
	}
	if l.root.Path == "" {
		return l, errOutside
	}
	var err error
	if l.dir, err = filepath.EvalSymlinks(l.root.Path); err != nil {
		return l, err
	}
	real, err := filepath.EvalSymlinks(l.clean)
	if err != nil {
		return l, err
	}
	if !within(real, l.dir) || b.hidden(real) {
		return l, errOutside
	}
	l.rel, err = filepath.Rel(l.dir, real)
	if err != nil {
		return l, err
	}
	asked, _ := filepath.Rel(l.root.Path, l.clean)
	for _, part := range strings.Split(filepath.ToSlash(asked+"/"+l.rel), "/") {
		if reserved(part) {
			return l, errOutside
		}
	}
	return l, nil
}

// open opens an existing file or folder for reading.
func (b Browser) open(r *http.Request, p string) (*os.File, location, error) {
	l, err := b.resolve(r, p)
	if err != nil {
		return nil, l, err
	}
	root, err := l.open()
	if err != nil {
		return nil, l, err
	}
	defer root.Close()
	// check the type first: opening a named pipe would block
	info, err := root.Stat(l.rel)
	if err != nil {
		return nil, l, err
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return nil, l, errOutside
	}
	f, err := root.Open(l.rel)
	return f, l, err
}

func fileError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		http.Error(w, "not found", http.StatusNotFound)
	case errors.Is(err, fs.ErrExist):
		http.Error(w, "something with this name already exists", http.StatusConflict)
	case errors.Is(err, fs.ErrPermission):
		http.Error(w, "permission denied", http.StatusForbidden)
	case errors.Is(err, syscall.ENOSPC):
		http.Error(w, "the disk of the server is full", http.StatusInsufficientStorage)
	case errors.Is(err, errDatabase):
		http.Error(w, errDatabase.Error(), http.StatusForbidden)
	case errors.Is(err, errOutside):
		http.Error(w, "this path can't be opened", http.StatusForbidden)
	default:
		log.Println("files:", err)
		http.Error(w, "the operation failed on the server", http.StatusInternalServerError)
	}
}

func (b Browser) List(w http.ResponseWriter, r *http.Request) {
	out := listing{Entries: []entry{}}
	p := r.URL.Query().Get("path")
	if p == "" {
		for _, root := range b.allowed(r) {
			if info, err := os.Stat(root.Path); err == nil && info.IsDir() {
				out.Entries = append(out.Entries, entry{Name: root.Name, Path: root.Path, Service: root.Service, Type: "dir", Modified: info.ModTime()})
			}
		}
		httpx.WriteJSON(w, out)
		return
	}

	f, at, err := b.open(r, p)
	if err != nil {
		fileError(w, err)
		return
	}
	defer f.Close()
	// all of them: the limit applies after sorting
	items, err := f.ReadDir(-1)
	if err != nil {
		fileError(w, err)
		return
	}
	out.Path, out.Root, out.RootName = at.clean, at.root.Path, at.root.Name
	if at.clean != at.root.Path {
		out.Parent = filepath.Dir(at.clean)
	}
	for _, it := range items {
		if reserved(it.Name()) || b.hidden(filepath.Join(at.dir, at.rel, it.Name())) {
			continue
		}
		info, err := it.Info()
		if err != nil {
			continue // removed while listing
		}
		e := entry{Name: it.Name(), Path: filepath.Join(at.clean, it.Name()), Type: "other"}
		if e.Link = info.Mode()&fs.ModeSymlink != 0; e.Link {
			e.Type = "link" // unless the target can be opened
			if target, err := b.resolve(r, e.Path); err == nil {
				if t, err := os.Stat(filepath.Join(target.dir, target.rel)); err == nil {
					info = t
				}
			}
		}
		switch m := info.Mode(); {
		case m.IsDir():
			e.Type = "dir"
		case m.IsRegular():
			e.Type = "file"
		}
		e.Size, e.Modified = info.Size(), info.ModTime()
		if e.Type == "file" {
			if target, err := b.resolve(r, e.Path); err == nil && databaseAt(target.dir, target.rel) {
				e.Type = "database"
			}
		}
		out.Entries = append(out.Entries, e)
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
	if len(out.Entries) > maxEntries {
		out.Entries, out.Truncated = out.Entries[:maxEntries], true
	}
	httpx.WriteJSON(w, out)
}

// content always downloads as opaque bytes: a file on the server must never run as a page.
func (b Browser) Content(w http.ResponseWriter, r *http.Request) {
	f, at, err := b.open(r, r.URL.Query().Get("path"))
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
	if databaseAt(at.dir, at.rel) {
		fileError(w, errDatabase)
		return
	}
	b.logf(r, "read %q", at.clean)
	h := w.Header()
	h.Set("ETag", etag(info))
	h.Set("Content-Type", "application/octet-stream")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filepath.Base(at.clean)}))
	h.Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	io.CopyN(w, f, info.Size())
}
