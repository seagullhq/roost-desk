// Command roost-desk is the server of the panel. Built with -tags embed, it is one binary with the web app inside.
package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"roost-desk/internal/auth"
	"roost-desk/internal/engine"
	"roost-desk/internal/files"
	"roost-desk/internal/httpx"
	"roost-desk/internal/logs"
	"roost-desk/internal/metrics"
	"roost-desk/internal/services"
	"roost-desk/internal/static"
	"roost-desk/web"
)

func main() {
	data := os.Getenv("ROOST_DATA")
	if data == "" {
		data = os.Getenv("STATE_DIRECTORY") // set by systemd
	}
	if data == "" {
		data = "data"
	}
	db, err := auth.OpenStore(data)
	if err != nil {
		log.Fatal("database: ", err)
	}
	a, err := auth.New(db)
	if err != nil {
		log.Fatal("database: ", err)
	}
	if os.Getenv("ROOST_BREACH_CHECK") != "off" {
		a.Breached = auth.PwnedChecker(auth.PwnedURL)
	}
	if a.SetupToken != "" {
		log.Println("first run: open the panel and create the administrator with setup code", a.SetupToken)
	}
	roots := os.Getenv("ROOST_ROOTS")
	if roots == "" {
		roots = strings.Join([]string{"/var/www", "/srv"}, string(os.PathListSeparator))
	}
	browser := files.New(roots)

	history := &metrics.History{}
	go history.Collect()

	osRelease, _ := os.ReadFile("/etc/os-release")
	containers := &engine.Engine{Run: engine.ExecRunner, Supported: runtime.GOOS == "linux", OSRelease: string(osRelease)}
	manager, err := services.NewManager(db.DB(), filepath.Join(data, "services"), containers)
	if err != nil {
		log.Fatal("database: ", err)
	}

	a.Routes(http.DefaultServeMux)
	containers.Routes(http.DefaultServeMux, a)
	manager.Routes(http.DefaultServeMux, a)
	http.HandleFunc("GET /api/monitoring", a.Require(history.Serve))
	// the journal can hold sensitive data: administrators only
	http.HandleFunc("GET /api/logs", a.RequireAdmin(logs.Serve))
	http.HandleFunc("GET /api/files", a.Require(browser.List))
	http.HandleFunc("GET /api/files/content", a.Require(browser.Content))
	http.HandleFunc("GET /api/server", a.Require(metrics.ServeStats))
	// paths of the installation: administrators only
	http.HandleFunc("GET /api/settings", a.RequireAdmin(serveSettings(serverSettings{
		OS: osName(string(osRelease)), DataDir: absolute(data), FileRoots: filepath.SplitList(roots), BreachCheck: a.Breached != nil,
	})))
	// unknown API paths must not fall back to the web app
	http.HandleFunc("/api/", http.NotFound)
	if !web.Embedded {
		log.Println("web app not embedded: reading web/dist from the working directory (release builds use -tags embed)")
	}
	http.Handle("/", static.Handler(web.Dist()))
	addr := ":8080"
	log.Println("listening on", addr)
	server := &http.Server{
		Addr:    addr,
		Handler: httpx.Secure(http.DefaultServeMux),
		// slow clients can't hold connections open
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	log.Fatal(server.ListenAndServe())
}

// absolute resolves a path against the working directory, for display.
func absolute(path string) string {
	if full, err := filepath.Abs(path); err == nil {
		return full
	}
	return path
}
