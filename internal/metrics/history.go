package metrics

import (
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"roost-desk/internal/httpx"
)

const (
	sampleEvery = 10 * time.Second
	maxSamples  = 360 // one hour
)

type sample struct {
	Time time.Time `json:"time"`
	CPU  float64   `json:"cpu"` // percent
	RAM  float64   `json:"ram"` // percent
}

// history keeps the last samples in memory: a restart starts from empty.
type History struct {
	mu      sync.Mutex
	samples []sample
}

func (h *History) add(t time.Time, s serverStats) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var ram float64
	if s.RAM.Total > 0 {
		ram = 100 * float64(s.RAM.Used) / float64(s.RAM.Total)
	}
	h.samples = append(h.samples, sample{Time: t, CPU: s.CPU, RAM: ram})
	if over := len(h.samples) - maxSamples; over > 0 {
		h.samples = h.samples[over:]
	}
}

func (h *History) all() []sample {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]sample{}, h.samples...)
}

// collect samples forever. Failures leave a gap: on systems other than Linux it records nothing.
func (h *History) Collect() {
	for ; ; time.Sleep(sampleEvery) {
		if s, err := readStats(); err == nil {
			h.add(time.Now(), s)
		}
	}
}

// parseUptime reads /proc/uptime and returns seconds.
func parseUptime(s string) (float64, error) {
	f := strings.Fields(s)
	if len(f) == 0 {
		return 0, errors.New("unexpected /proc/uptime format")
	}
	return strconv.ParseFloat(f[0], 64)
}

// parseLoad reads the 1, 5 and 15 minute averages of /proc/loadavg.
func parseLoad(s string) (load [3]float64, err error) {
	f := strings.Fields(s)
	if len(f) < 3 {
		return load, errors.New("unexpected /proc/loadavg format")
	}
	for i := range load {
		if load[i], err = strconv.ParseFloat(f[i], 64); err != nil {
			return load, err
		}
	}
	return load, nil
}

func (h *History) Serve(w http.ResponseWriter, r *http.Request) {
	out := struct {
		Interval int         `json:"interval"` // seconds
		Uptime   *float64    `json:"uptime"`   // seconds; null if unavailable
		Load     *[3]float64 `json:"load"`
		Samples  []sample    `json:"samples"`
	}{Interval: int(sampleEvery.Seconds()), Samples: h.all()}
	if uptime, load, err := readSystem(); err == nil {
		out.Uptime, out.Load = &uptime, &load
	}
	httpx.WriteJSON(w, out)
}

// ServeStats returns the current usage of the server. chosen gives the time zone
// set in the panel, which wins over the one of the server; empty: none.
func ServeStats(chosen func() string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		serveStats(w, chosen())
	}
}

func serveStats(w http.ResponseWriter, chosen string) {
	s, err := readStats()
	if err != nil {
		log.Println("server stats:", err)
		http.Error(w, "server stats unavailable", http.StatusServiceUnavailable)
		return
	}
	if z, ok := namedZone(chosen, time.Now()); ok {
		s.Zone = z
	}
	// empty if unknown: the header then shows no name
	name, _ := os.Hostname()
	httpx.WriteJSON(w, struct {
		serverStats
		Hostname string `json:"hostname"`
	}{s, name})
}
