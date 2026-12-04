// Command roost-desk is the server of the panel. Built with -tags embed, it is one binary with the web app inside.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	_ "time/tzdata"

	"roost-desk/internal/auth"
	"roost-desk/internal/databases"
	"roost-desk/internal/engine"
	"roost-desk/internal/files"
	"roost-desk/internal/firewall"
	"roost-desk/internal/httpx"
	"roost-desk/internal/logs"
	"roost-desk/internal/metrics"
	"roost-desk/internal/panel"
	"roost-desk/internal/services"
	"roost-desk/internal/static"
	"roost-desk/internal/terminal"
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

	// volumes hold the data and passwords of the services: administrators only.
	// Database volumes are not listed at all
	browser.Extra = func(r *http.Request) []files.Root {
		if !a.IsAdmin(r) {
			return nil
		}
		var out []files.Root
		for _, v := range manager.FileVolumes(r.Context()) {
			out = append(out, files.Root{Name: v.Service + " / " + v.Label, Path: v.Path, Service: v.Service})
		}
		return out
	}

	a.Routes(http.DefaultServeMux)
	containers.Routes(http.DefaultServeMux, a)
	manager.Routes(http.DefaultServeMux, a)
	databases.New(manager).Routes(http.DefaultServeMux, a)
	walls := firewall.New(containers)
	walls.Routes(http.DefaultServeMux, a)
	manager.AllowNetworks = walls.AllowContainers
	manager.FirewallWarning = walls.WebWarning
	server := &http.Server{
		Handler: httpx.Secure(http.DefaultServeMux),
		// slow clients can't hold connections open
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	// ROOST_PORT wins over the saved port: a way back if that one can't be used
	port, err := panel.New(db.DB(), os.Getenv("ROOST_PORT"), server, walls)
	if err != nil {
		log.Fatal("port: ", err)
	}
	walls.Panel, port.SSH = port.Ports, walls.SSHPorts
	port.Routes(http.DefaultServeMux, a)
	terminal.New(a, manager.ShellCommand).Routes(http.DefaultServeMux)
	http.HandleFunc("GET /api/monitoring", a.Require(history.Serve))
	// the journal can hold sensitive data: administrators only
	http.HandleFunc("GET /api/logs", a.RequireAdmin(logs.Serve))
	// every user, until roles and permissions exist
	if err := files.Migrate(db.DB()); err != nil {
		log.Fatal("database: ", err)
	}
	// the data of the panel is never shown, whatever folder contains it
	dataDir := absolute(data)
	if real, err := filepath.EvalSymlinks(dataDir); err == nil {
		dataDir = real
	}
	browser.DB, browser.Hidden, browser.User, browser.Confirm = db.DB(), []string{dataDir}, a.User, a.Confirm
	// nor the program itself: it runs as root, replacing it would take the server
	if program, err := os.Executable(); err == nil {
		browser.Hidden = append(browser.Hidden, filepath.Dir(program))
	}
	// nor the certificates of the panel, which hold private keys
	browser.Hidden = append(browser.Hidden, absolute(manager.CertificateDir()))
	browser.Routes(http.DefaultServeMux, a)
	http.HandleFunc("GET /api/server", a.Require(metrics.ServeStats(manager.Timezone)))
	// paths of the installation: administrators only
	http.HandleFunc("GET /api/settings", a.RequireAdmin(serveSettings(serverSettings{
		OS: osName(string(osRelease)), DataDir: absolute(data), BreachCheck: a.Breached != nil,
	})))
	// unknown API paths must not fall back to the web app
	http.HandleFunc("/api/", http.NotFound)
	if !web.Embedded {
		log.Println("web app not embedded: reading web/dist from the working directory (release builds use -tags embed)")
	}
	http.Handle("/", static.Handler(web.Dist()))
	go manager.RunSchedules(context.Background())
	if err := port.Start(); err != nil {
		log.Fatal(err)
	}
	select {} // served in the background
}

// absolute resolves a path against the working directory, for display.
func absolute(path string) string {
	if full, err := filepath.Abs(path); err == nil {
		return full
	}
	return path
}
