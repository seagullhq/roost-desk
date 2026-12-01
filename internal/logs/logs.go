// Package logs reads the systemd journal.
package logs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"strconv"
	"time"

	"roost-desk/internal/httpx"
)

const (
	defaultLines = 200
	maxLines     = 1000
)

// no leading dash and no glob characters
var unitName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9@_.:-]{0,127}$`)

type logEntry struct {
	Time     time.Time `json:"time"`
	Unit     string    `json:"unit"`
	Priority int       `json:"priority"` // syslog: 0 emergency, 3 error, 4 warning, 6 info, 7 debug
	Message  string    `json:"message"`
}

// journalArgs turns the query into journalctl arguments, accepting only known values.
func journalArgs(q url.Values) ([]string, error) {
	lines := defaultLines
	if v := q.Get("lines"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxLines {
			return nil, errors.New("lines must be between 1 and 1000")
		}
		lines = n
	}
	args := []string{"--no-pager", "--quiet", "--output=json", "--lines=" + strconv.Itoa(lines)}
	if v := q.Get("priority"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 7 {
			return nil, errors.New("priority must be between 0 and 7")
		}
		args = append(args, "--priority="+strconv.Itoa(n))
	}
	if v := q.Get("unit"); v != "" {
		if !unitName.MatchString(v) {
			return nil, errors.New("invalid unit name")
		}
		args = append(args, "--unit="+v)
	}
	return args, nil
}

// journalText decodes a journal field: a string, an array of bytes when it isn't
// printable UTF-8, or null when journalctl omits it for being too long.
func journalText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil && string(raw) != "null" {
		return s
	}
	var nums []int
	if json.Unmarshal(raw, &nums) == nil && nums != nil {
		b := make([]byte, len(nums))
		for i, n := range nums {
			b[i] = byte(n)
		}
		return string(bytes.ToValidUTF8(b, []byte("�")))
	}
	return "(message not shown)"
}

// parseJournal reads the output of journalctl --output=json: one object per line.
func parseJournal(r io.Reader) ([]logEntry, error) {
	out := []logEntry{}
	dec := json.NewDecoder(r)
	for {
		var f map[string]json.RawMessage
		if err := dec.Decode(&f); err == io.EOF {
			return out, nil
		} else if err != nil {
			return nil, err
		}
		field := func(name string) (s string) {
			json.Unmarshal(f[name], &s)
			return s
		}
		e := logEntry{Priority: 6, Message: journalText(f["MESSAGE"])}
		if us, err := strconv.ParseInt(field("__REALTIME_TIMESTAMP"), 10, 64); err == nil {
			e.Time = time.UnixMicro(us)
		}
		if p, err := strconv.Atoi(field("PRIORITY")); err == nil {
			e.Priority = p
		}
		for _, name := range []string{"_SYSTEMD_UNIT", "SYSLOG_IDENTIFIER", "_COMM"} {
			if e.Unit = field(name); e.Unit != "" {
				break
			}
		}
		out = append(out, e)
	}
}

// Serve returns the latest journal entries, oldest first.
func Serve(w http.ResponseWriter, r *http.Request) {
	args, err := journalArgs(r.URL.Query())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "journalctl", args...).Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			err = errors.New(err.Error() + ": " + string(exit.Stderr))
		}
		log.Println("journalctl:", err)
		http.Error(w, "logs unavailable: they need the systemd journal", http.StatusServiceUnavailable)
		return
	}
	entries, err := parseJournal(bytes.NewReader(out))
	if err != nil {
		log.Println("journalctl output:", err)
		http.Error(w, "logs unavailable: unreadable journal output", http.StatusInternalServerError)
		return
	}
	httpx.WriteJSON(w, entries)
}
