package auth

import (
	"fmt"
	"math"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"
)

const (
	userAttempts = 5  // wrong passwords for one user from one address
	ipAttempts   = 20 // wrong passwords from one address, whatever the user
	firstBlock   = time.Minute
	maxBlock     = 15 * time.Minute
	forgetAfter  = time.Hour // without new failures
)

type attempts struct {
	failures      int
	blockedUntil  time.Time
	lastFailureAt time.Time
}

// limiter slows down password guessing. After too many failures a key is blocked,
// each further failure doubling the block. Keys include the client address, so an
// attacker can't lock a user out from everywhere.
// ponytail: in memory (a restart resets it) and per address (a botnet gets more tries).
type limiter struct {
	now  func() time.Time
	mu   sync.Mutex
	keys map[string]attempts
}

func newLimiter() *limiter {
	return &limiter{now: time.Now, keys: map[string]attempts{}}
}

// clientAddr is the address of the connection; IPv6 clients are grouped by /64.
// Forwarding headers are ignored: anyone can write them.
func clientAddr(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	if ip, err := netip.ParseAddr(host); err == nil && ip.Is6() && !ip.Is4In6() {
		p, _ := ip.Prefix(64)
		return p.String()
	}
	return host
}

// limits maps the keys of an attempt to their threshold.
func limits(addr, name string) map[string]int {
	return map[string]int{"addr " + addr: ipAttempts, "user " + addr + " " + name: userAttempts}
}

// blocked answers 429 and returns true if the caller must wait.
func (l *limiter) blocked(w http.ResponseWriter, r *http.Request, name string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	var wait time.Duration
	for key := range limits(clientAddr(r), name) {
		wait = max(wait, l.keys[key].blockedUntil.Sub(l.now()))
	}
	if wait <= 0 {
		return false
	}
	seconds := int(math.Ceil(wait.Seconds()))
	w.Header().Set("Retry-After", strconv.Itoa(seconds))
	http.Error(w, fmt.Sprintf("too many attempts: try again in %d seconds", seconds), http.StatusTooManyRequests)
	return true
}

func (l *limiter) fail(r *http.Request, name string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	for key, a := range l.keys {
		if now.Sub(a.lastFailureAt) > forgetAfter {
			delete(l.keys, key)
		}
	}
	for key, threshold := range limits(clientAddr(r), name) {
		a := l.keys[key]
		a.failures++
		a.lastFailureAt = now
		if over := a.failures - threshold; over >= 0 {
			a.blockedUntil = now.Add(min(firstBlock<<min(over, 10), maxBlock))
		}
		l.keys[key] = a
	}
}

// succeed forgets the failures of this user. Those of the address remain,
// otherwise one known password would reset the count while guessing others.
func (l *limiter) succeed(r *http.Request, name string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.keys, "user "+clientAddr(r)+" "+name)
}
