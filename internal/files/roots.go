package files

import (
	"database/sql"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"roost-desk/internal/httpx"
)

// protected folders of the system can't be added from the panel, nor a folder that
// contains one: writing there means controlling the server.
var protected = []string{"/bin", "/boot", "/dev", "/etc", "/lib", "/lib64", "/proc", "/root", "/run", "/sbin", "/sys", "/usr", "/var/lib", "/var/log", "/var/run", "/var/spool"}

func (b Browser) denied(real string) bool {
	return slices.ContainsFunc(append(slices.Clone(protected), b.Hidden...), func(p string) bool {
		return within(real, p) || within(p, real)
	})
}

// Migrate creates the table of the folders added from the panel.
func Migrate(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS file_roots (path TEXT PRIMARY KEY, name TEXT NOT NULL)`)
	return err
}

func (b Browser) custom() ([]Root, error) {
	if b.DB == nil {
		return nil, nil
	}
	rows, err := b.DB.Query(`SELECT name, path FROM file_roots ORDER BY name COLLATE NOCASE, path`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Root
	for rows.Next() {
		var x Root
		if err := rows.Scan(&x.Name, &x.Path); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

type rootView struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Fixed bool   `json:"fixed"` // set by ROOST_ROOTS
}

// Roots lists the configured folders.
func (b Browser) Roots(w http.ResponseWriter, _ *http.Request) {
	custom, err := b.custom()
	if err != nil {
		fileError(w, err)
		return
	}
	out := []rootView{}
	for _, p := range b.roots {
		name := rootNames[p]
		if name == "" {
			name = filepath.Base(p)
		}
		out = append(out, rootView{name, p, true})
	}
	for _, x := range custom {
		out = append(out, rootView{x.Name, x.Path, false})
	}
	httpx.WriteJSON(w, out)
}

type rootChange struct{ Name, Path, Password string }

// AddRoot adds a folder to the browser, after the password of the administrator.
func (b Browser) AddRoot(w http.ResponseWriter, r *http.Request) {
	var body rootChange
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" || len(name) > 60 || strings.ContainsFunc(name, unicode.IsControl) {
		http.Error(w, "name: 1 to 60 characters", http.StatusBadRequest)
		return
	}
	if !filepath.IsAbs(body.Path) {
		http.Error(w, "the path must start with /", http.StatusBadRequest)
		return
	}
	// the password first: the answers below reveal which folders exist
	if b.Confirm == nil || !b.Confirm(w, r, body.Password) {
		return
	}
	// stored resolved, so a link can't be pointed elsewhere later
	path, err := filepath.EvalSymlinks(filepath.Clean(body.Path))
	if info, e := os.Stat(path); err != nil || e != nil || !info.IsDir() {
		http.Error(w, "this folder doesn't exist on the server", http.StatusBadRequest)
		return
	}
	if b.denied(path) {
		http.Error(w, "this folder belongs to the system or to the panel, or contains one that does", http.StatusBadRequest)
		return
	}
	if _, err := b.DB.Exec(`INSERT INTO file_roots (path, name) VALUES (?, ?) ON CONFLICT (path) DO UPDATE SET name = excluded.name`, path, name); err != nil {
		fileError(w, err)
		return
	}
	b.logf(r, "added the folder %q", path)
	w.WriteHeader(http.StatusNoContent)
}

// RemoveRoot removes a folder from the browser. Nothing changes on disk.
func (b Browser) RemoveRoot(w http.ResponseWriter, r *http.Request) {
	var body rootChange
	if !httpx.ReadJSON(w, r, &body) {
		return
	}
	if b.Confirm == nil || !b.Confirm(w, r, body.Password) {
		return
	}
	res, err := b.DB.Exec(`DELETE FROM file_roots WHERE path = ?`, body.Path)
	if err != nil {
		fileError(w, err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		http.Error(w, "folder not found", http.StatusNotFound)
		return
	}
	b.logf(r, "removed the folder %q", body.Path)
	w.WriteHeader(http.StatusNoContent)
}
