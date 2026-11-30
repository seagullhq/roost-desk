package services

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"roost-desk/internal/httpx"
)

// Uploads are files of a Compose service, found by the file as ./files/<name>. They
// are kept in the folder of the service; for a repository, every deploy copies them
// next to its Compose file.

const uploadsDir = "files"

var uploadName = regexp.MustCompile(`^[\w.-]+(/[\w.-]+)*$`)

type upload struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

func validUpload(name string) bool {
	return len(name) <= 200 && uploadName.MatchString(name) && name != "." && path.Clean(name) == name && filepath.IsLocal(name)
}

// uploadService answers for a missing or unsuitable service.
func (m *Manager) uploadService(w http.ResponseWriter, r *http.Request) (service, bool) {
	s, ok, err := m.get(r.PathValue("id"))
	switch {
	case err != nil:
		internalError(w, err)
	case !ok || !ownCompose(s.Spec):
		http.Error(w, "Compose service not found", http.StatusNotFound)
	default:
		return s, true
	}
	return s, false
}

// openUploads opens the folder of the uploads. Containers can write in it: os.Root
// keeps their symlinks from leading outside.
func (m *Manager) openUploads(id string) (*os.Root, error) {
	dir := filepath.Join(m.dir, id, uploadsDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return os.OpenRoot(dir)
}

// listUploads returns the regular files of the folder, with slash separated names.
func listUploads(root *os.Root) ([]upload, error) {
	out := []upload{}
	err := fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
		// a container may own folders that can't be read
		if err != nil || !d.Type().IsRegular() || strings.HasPrefix(d.Name(), ".upload-") {
			return nil
		}
		info, err := d.Info()
		if err == nil {
			out = append(out, upload{name, info.Size()})
		}
		return nil
	})
	return out, err
}

func (m *Manager) serveUploads(w http.ResponseWriter, r *http.Request) {
	s, ok := m.uploadService(w, r)
	if !ok {
		return
	}
	root, err := m.openUploads(s.ID)
	if err != nil {
		internalError(w, err)
		return
	}
	defer root.Close()
	list, err := listUploads(root)
	if err != nil {
		internalError(w, err)
		return
	}
	httpx.WriteJSON(w, list)
}

// serveUpload saves the body as a file (PUT) or removes it (DELETE).
func (m *Manager) serveUpload(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	if !validUpload(name) {
		http.Error(w, "file name: letters, digits, dots, dashes and underscores, with / between folders", http.StatusBadRequest)
		return
	}
	s, ok := m.uploadService(w, r)
	if !ok {
		return
	}
	m.mu.Lock()
	busy := m.busy[s.ID]
	m.mu.Unlock()
	if busy {
		http.Error(w, "another operation is running on this service", http.StatusConflict)
		return
	}
	root, err := m.openUploads(s.ID)
	if err != nil {
		internalError(w, err)
		return
	}
	defer root.Close()

	if r.Method == http.MethodDelete {
		// only files: folders may hold data of the containers
		info, err := root.Lstat(name)
		if err != nil || info.IsDir() {
			http.Error(w, "file not found", http.StatusNotFound)
			return
		}
		if err := root.Remove(name); err != nil {
			internalError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}

	limit, err := m.uploadLimit()
	if err != nil {
		internalError(w, err)
		return
	}
	body := r.Body
	if limit > 0 {
		body = http.MaxBytesReader(w, r.Body, limit<<20)
	}
	if err := saveUpload(root, name, body); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, fmt.Sprintf("the file is larger than %d MB", limit), http.StatusRequestEntityTooLarge)
			return
		}
		log.Println("services: upload:", err)
		http.Error(w, "the file can't be saved: check that the name is not a folder and that the disk has space", http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// saveUpload replaces a file only once its content has fully arrived.
func saveUpload(root *os.Root, name string, content io.Reader) error {
	dir := path.Dir(name)
	if err := root.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	temp := path.Join(dir, ".upload-"+rand.Text())
	// readable by containers that don't run as root
	f, err := root.OpenFile(temp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer root.Remove(temp) // no-op after the rename
	_, err = io.Copy(f, content)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return root.Rename(temp, name)
}

// copyUploads puts the uploads in ./files next to the Compose file of a repository,
// replacing files of the repository with the same name.
func (m *Manager) copyUploads(s service) error {
	from, err := m.openUploads(s.ID)
	if err != nil {
		return err
	}
	defer from.Close()
	list, err := listUploads(from)
	if err != nil || len(list) == 0 {
		return err
	}
	to, err := os.OpenRoot(filepath.Join(m.dir, s.ID, "source"))
	if err != nil {
		return err
	}
	defer to.Close()
	for _, u := range list {
		target := path.Join(path.Dir(s.Spec.File), uploadsDir, u.Name)
		f, err := from.Open(u.Name)
		if err != nil {
			return err
		}
		err = saveUpload(to, target, f)
		if err = errors.Join(err, f.Close()); err != nil {
			return err
		}
	}
	return nil
}
