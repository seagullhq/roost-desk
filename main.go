package main

import (
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
)

// ponytail: serves prebuilt web/dist. precompressed .br/.gz from scripts/compress.mjs, SPA fallback. no router, no middleware.
const dist = "web/dist"

func main() {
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
