package main

import (
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// ponytail: serves prebuilt web/dist. precompressed .br/.gz from scripts/compress.mjs, SPA fallback. no router, no middleware.
const dist = "web/dist"

func main() {
	data := os.Getenv("ROOST_DATA")
	if data == "" {
		data = os.Getenv("STATE_DIRECTORY") // set by systemd
	}
	if data == "" {
		data = "data"
	}
	db, err := openStore(data)
	if err != nil {
		log.Fatal("database: ", err)
	}
	a, err := newAuth(db)
	if err != nil {
		log.Fatal("database: ", err)
	}
	if a.setupToken != "" {
		log.Println("first run: open the panel and create the administrator with setup code", a.setupToken)
	}
	roots := os.Getenv("ROOST_ROOTS")
	if roots == "" {
		roots = strings.Join([]string{"/var/www", "/srv"}, string(os.PathListSeparator))
	}
	files := newFileBrowser(roots)

	metrics := &history{}
	go metrics.collect()

	osRelease, _ := os.ReadFile("/etc/os-release")
	containers := &engine{run: execRunner, supported: runtime.GOOS == "linux", osRelease: string(osRelease)}
	services, err := newManager(db.db, filepath.Join(data, "services"), containers)
	if err != nil {
		log.Fatal("database: ", err)
	}

	a.routes(http.DefaultServeMux)
	services.routes(http.DefaultServeMux, a)
	http.HandleFunc("GET /api/monitoring", a.require(metrics.serve))
	// the journal can hold sensitive data: administrators only
	http.HandleFunc("GET /api/logs", a.requireAdmin(serveLogs))
	http.HandleFunc("GET /api/files", a.require(files.list))
	http.HandleFunc("GET /api/files/content", a.require(files.content))
	http.HandleFunc("GET /api/server", a.require(func(w http.ResponseWriter, r *http.Request) {
		s, err := readStats()
		if err != nil {
			log.Println("server stats:", err)
			http.Error(w, "server stats unavailable", http.StatusServiceUnavailable)
			return
		}
		writeJSON(w, s)
	}))
	// unknown API paths must not fall back to the web app
	http.HandleFunc("/api/", http.NotFound)
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		clean := path.Clean("/" + r.URL.Path)
		p := filepath.Join(dist, filepath.FromSlash(clean))
		info, err := os.Stat(p)
		if err != nil || info.IsDir() {
			clean = "/index.html"
			p = filepath.Join(dist, "index.html")
			info, err = os.Stat(p)
			if err != nil {
				http.NotFound(w, r)
				return
			}
		}
		serve(w, r, p, clean, info.Size())
	})
	addr := ":8080"
	log.Println("listening on", addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}

func serve(w http.ResponseWriter, r *http.Request, p, name string, size int64) {
	ct := mime.TypeByExtension(path.Ext(name))
	if ct == "" {
		ct = "application/octet-stream"
	}
	h := w.Header()
	h.Set("Content-Type", ct)
	h.Add("Vary", "Accept-Encoding")
	if strings.HasPrefix(name, "/assets/") {
		h.Set("Cache-Control", "public, max-age=31536000, immutable") // hashed names
	} else {
		h.Set("Cache-Control", "no-cache")
	}

	ae := r.Header.Get("Accept-Encoding")
	for _, enc := range []struct{ tok, ext string }{{"br", ".br"}, {"gzip", ".gz"}} {
		if !strings.Contains(ae, enc.tok) {
			continue
		}
		f, err := os.Open(p + enc.ext)
		if err != nil {
			continue
		}
		defer f.Close()
		st, _ := f.Stat()
		h.Set("Content-Encoding", enc.tok)
		h.Set("Content-Length", strconv.FormatInt(st.Size(), 10))
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			io.Copy(w, f)
		}
		return
	}

	f, err := os.Open(p)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	h.Set("Content-Length", strconv.FormatInt(size, 10))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		io.Copy(w, f)
	}
}
