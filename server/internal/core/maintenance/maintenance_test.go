package maintenance

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func reset(t *testing.T) {
	t.Helper()
	Exit()
	t.Cleanup(Exit)
}

func TestMiddlewarePassesThroughWhenInactive(t *testing.T) {
	reset(t)
	called := false
	h := Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/products", strings.NewReader("{}")))
	if !called || rec.Code != http.StatusNoContent {
		t.Fatalf("inactive middleware blocked request: called=%v code=%d", called, rec.Code)
	}
}

func TestMiddlewareBlocksMutationsDuringMaintenance(t *testing.T) {
	reset(t)
	Enter()
	called := false
	h := Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
	}))
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, "/api/v1/products", strings.NewReader("{}")))
		if called {
			t.Fatalf("%s should be blocked during maintenance", method)
		}
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("%s status = %d, want 503", method, rec.Code)
		}
		if got := rec.Header().Get("Retry-After"); got != "30" {
			t.Fatalf("%s retry-after = %q", method, got)
		}
		var body struct {
			Error struct {
				Code      string `json:"code"`
				MessageZh string `json:"message_zh"`
			} `json:"error"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode error body: %v", err)
		}
		if body.Error.Code != "MAINTENANCE" || body.Error.MessageZh == "" {
			t.Fatalf("%s error body = %+v", method, body.Error)
		}
	}
}

func TestMiddlewareAllowsReadsAndRestoreDuringMaintenance(t *testing.T) {
	reset(t)
	Enter()
	cases := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/system/backups"},
		{http.MethodGet, "/healthz"},
		{http.MethodGet, "/readyz"},
		{http.MethodGet, "/api/v1/system/backups/status"},
		{http.MethodPost, "/api/v1/system/backups/restore-upload"},
		{http.MethodPost, "/api/v1/system/backups/stockforge-db-20260101-000000.zip/restore"},
	}
	for _, tc := range cases {
		called := false
		h := Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			called = true
			w.WriteHeader(http.StatusNoContent)
		}))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, strings.NewReader("{}")))
		if !called || rec.Code != http.StatusNoContent {
			t.Fatalf("%s %s should be allowed, called=%v code=%d", tc.method, tc.path, called, rec.Code)
		}
	}
}

func TestEnterExit(t *testing.T) {
	reset(t)
	if Active() {
		t.Fatal("should start inactive")
	}
	Enter()
	if !Active() {
		t.Fatal("Enter did not activate")
	}
	Exit()
	if Active() {
		t.Fatal("Exit did not deactivate")
	}
}
