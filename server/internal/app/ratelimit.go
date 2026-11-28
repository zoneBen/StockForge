package app

import (
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/httpx"
)

// printRateLimiter caps print render / batch / job creation per user (or IP
// when unauthenticated). It is intentionally small and in-process; multi-node
// deployments should move this to a shared store.
type printRateLimiter struct {
	mu       sync.Mutex
	window   time.Duration
	limit    int
	counters map[string]counter
	now      func() time.Time
}

type counter struct {
	start time.Time
	count int
}

func newPrintRateLimiter(limit int, window time.Duration) *printRateLimiter {
	if limit <= 0 {
		limit = 30
	}
	if window <= 0 {
		window = time.Minute
	}
	return &printRateLimiter{
		window: window, limit: limit, counters: make(map[string]counter),
		now: time.Now,
	}
}

func (l *printRateLimiter) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !isPrintWrite(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		key := r.RemoteAddr
		if ac := authx.FromContext(r.Context()); ac != nil && ac.UserID > 0 {
			key = "u:" + strconv.FormatInt(ac.UserID, 10)
		} else if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
			key = host
		}
		if !l.allow(key) {
			httpx.WriteError(w, r, apperr.RateLimited("too many print requests; retry later"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (l *printRateLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	entry := l.counters[key]
	if entry.start.IsZero() || now.Sub(entry.start) >= l.window {
		l.counters[key] = counter{start: now, count: 1}
		return true
	}
	if entry.count >= l.limit {
		return false
	}
	entry.count++
	l.counters[key] = entry
	return true
}

func isPrintWrite(path string) bool {
	switch {
	case strings.HasPrefix(path, "/api/v1/print/render"),
		strings.HasPrefix(path, "/api/v1/print/jobs"):
		return true
	default:
		return false
	}
}
