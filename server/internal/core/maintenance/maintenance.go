// Package maintenance provides a process-wide maintenance switch and an HTTP
// middleware that rejects mutating requests while a restore is in progress.
//
// The switch is intentionally tiny and dependency free so both the backup
// module (which enters maintenance around a restore) and the application
// router can use it without an import cycle.
package maintenance

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
)

var active atomic.Bool

// Enter enables maintenance mode. It is idempotent.
func Enter() { active.Store(true) }

// Exit disables maintenance mode. It is idempotent.
func Exit() { active.Store(false) }

// Active reports whether maintenance mode is currently enabled.
func Active() bool { return active.Load() }

// Middleware blocks mutating requests with a 503 JSON error while maintenance
// is active. Read-only requests and the health, status and restore endpoints
// stay available so an operator can finish a restore and the process can be
// probed.
func Middleware(next http.Handler) http.Handler {
	if next == nil {
		next = http.NotFoundHandler()
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !Active() || !mutating(r.Method) || allowed(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]any{
				"code":        "MAINTENANCE",
				"message":     "System is restoring data; write operations are temporarily disabled",
				"message_zh":  "系统正在恢复数据，暂时只读，请稍候",
				"message_key": "maintenance.active",
			},
		})
	})
}

func mutating(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	default:
		return true
	}
}

// allowed reports whether a path may be used during maintenance. Health checks
// and the restore endpoints are always allowed; the status endpoint lets the
// UI poll for completion.
func allowed(path string) bool {
	switch path {
	case "/healthz", "/readyz",
		"/api/v1/system/backups/status",
		"/api/v1/system/backups/restore-upload":
		return true
	}
	if strings.HasPrefix(path, "/api/v1/system/backups/") && strings.HasSuffix(path, "/restore") {
		return true
	}
	return false
}
