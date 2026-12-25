package httpapi

import (
	"fmt"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/3thanHead/consultancy/packages/go/server"
)

// Edge is how the gateway treats public requests: where a visitor's IP comes
// from, and how often one visitor may send the intake form.
type Edge struct {
	// BehindProxy is true on Cloud Run, whose front end adds the visitor's IP
	// as the last X-Forwarded-For entry. Off it, the visitor is the TCP peer.
	// A load balancer in front (#294) would add a hop, and change this.
	BehindProxy bool
	// Intake limits POST /api/v1/intake per visitor IP.
	Intake Rate
}

// Rate is at most N requests per window.
type Rate struct {
	N   int
	Per time.Duration
}

// DefaultIntakeRate is the intake limit for a visitor: strict on Cloud Run,
// roomier locally, where every request comes from one address and the e2e
// suite sends the form several times a run.
func DefaultIntakeRate(onCloudRun bool) Rate {
	if onCloudRun {
		return Rate{N: 5, Per: 10 * time.Minute}
	}
	return Rate{N: 60, Per: 10 * time.Minute}
}

// ParseRate reads a rate written as "5/10m": a count, a slash and a Go
// duration.
func ParseRate(s string) (Rate, error) {
	n, per, ok := strings.Cut(s, "/")
	count, err := strconv.Atoi(n)
	if !ok || err != nil || count < 1 {
		return Rate{}, fmt.Errorf("rate %q: want a count and a duration, such as 5/10m", s)
	}
	d, err := time.ParseDuration(per)
	if err != nil || d <= 0 {
		return Rate{}, fmt.Errorf("rate %q: want a count and a duration, such as 5/10m", s)
	}
	return Rate{N: count, Per: d}, nil
}

// clientIP is the visitor's IP address, or "" if it can't be told.
func clientIP(r *http.Request, behindProxy bool) string {
	if behindProxy {
		hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
		if ip := net.ParseIP(strings.TrimSpace(hops[len(hops)-1])); ip != nil {
			return ip.String()
		}
		return ""
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.String()
	}
	return ""
}

// maxTracked bounds the limiter's memory: past it, expired windows are dropped,
// and if every one is live, new visitors are refused until some expire.
const maxTracked = 10_000

// limiter counts requests per key in fixed windows. Each gateway instance
// keeps its own counts, so with several instances a visitor gets a little more.
type limiter struct {
	rate Rate
	now  func() time.Time

	mu   sync.Mutex
	seen map[string]window
}

type window struct {
	start time.Time
	count int
}

func newLimiter(rate Rate) *limiter {
	return &limiter{rate: rate, now: time.Now, seen: map[string]window{}}
}

// allow counts a request for key and reports whether it is within the rate,
// and if not, how long until it would be.
func (l *limiter) allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	w, ok := l.seen[key]
	if !ok || now.Sub(w.start) >= l.rate.Per {
		if !ok && len(l.seen) >= maxTracked {
			for k, old := range l.seen {
				if now.Sub(old.start) >= l.rate.Per {
					delete(l.seen, k)
				}
			}
			if len(l.seen) >= maxTracked {
				return false, l.rate.Per
			}
		}
		w = window{start: now}
	}
	if w.count >= l.rate.N {
		return false, w.start.Add(l.rate.Per).Sub(now)
	}
	w.count++
	l.seen[key] = w
	return true, 0
}

// rateLimited refuses a visitor's POSTs past the limiter's rate with 429 and a
// Retry-After header. A request whose visitor can't be told is refused too.
func rateLimited(l *limiter, behindProxy bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			next.ServeHTTP(w, r)
			return
		}
		ip := clientIP(r, behindProxy)
		ok, wait := false, l.rate.Per
		if ip != "" {
			ok, wait = l.allow(ip)
		}
		if !ok {
			w.Header().Set("Retry-After", strconv.Itoa(max(1, int(math.Ceil(wait.Seconds())))))
			server.WriteJSON(w, http.StatusTooManyRequests,
				map[string]string{"error": "too many requests; try again in a few minutes"})
			return
		}
		next.ServeHTTP(w, r)
	})
}
