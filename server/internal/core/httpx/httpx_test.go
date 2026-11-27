package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/logging"
)

func TestAppErrMapping(t *testing.T) {
	cases := []struct {
		name   string
		err    *apperr.Error
		status int
		code   apperr.Code
	}{
		{"validation", apperr.Validation("bad"), http.StatusBadRequest, apperr.CodeValidation},
		{"unauthorized", apperr.Unauthorized("no"), http.StatusUnauthorized, apperr.CodeUnauthorized},
		{"forbidden", apperr.Forbidden("no"), http.StatusForbidden, apperr.CodeForbidden},
		{"not-found", apperr.NotFound("no"), http.StatusNotFound, apperr.CodeNotFound},
		{"conflict", apperr.Conflict("no"), http.StatusConflict, apperr.CodeConflict},
		{"version", apperr.VersionConflict("no"), http.StatusConflict, apperr.CodeVersionConflict},
		{"stock", apperr.New(apperr.CodeInsufficientStock, "no"), http.StatusConflict, apperr.CodeInsufficientStock},
		{"state", apperr.InvalidState("no"), http.StatusUnprocessableEntity, apperr.CodeInvalidState},
		{"rate", apperr.RateLimited("no"), http.StatusTooManyRequests, apperr.CodeRateLimited},
		{"internal", apperr.Internal("no"), http.StatusInternalServerError, apperr.CodeInternal},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.err.GetStatus(); got != tc.status {
				t.Errorf("status = %d, want %d", got, tc.status)
			}
			if tc.err.Code != tc.code {
				t.Errorf("code = %s, want %s", tc.err.Code, tc.code)
			}
		})
	}
}

func TestErrorEnvelopeMarshal(t *testing.T) {
	err := apperr.NotFound("product not found").
		WithField("id", "missing").
		WithTrace("trace-123")
	raw, marshalErr := json.Marshal(err)
	if marshalErr != nil {
		t.Fatalf("marshal: %v", marshalErr)
	}
	var got ErrorEnvelope
	if unmarshalErr := json.Unmarshal(raw, &got); unmarshalErr != nil {
		t.Fatalf("unmarshal: %v", unmarshalErr)
	}
	if got.Error.Code != apperr.CodeNotFound || got.Error.Message != "product not found" {
		t.Fatalf("unexpected envelope: %+v", got)
	}
	if got.Error.TraceID != "trace-123" {
		t.Fatalf("trace id = %q", got.Error.TraceID)
	}
	if len(got.Error.Details) != 1 || got.Error.Details[0].Field != "id" {
		t.Fatalf("unexpected details: %+v", got.Error.Details)
	}
}

func TestWriteErrorUsesRequestTrace(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req = req.WithContext(logging.WithTraceID(context.Background(), "trace-abc"))

	WriteError(rec, req, errors.New("boom"))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	var got ErrorEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.Error.Code != apperr.CodeInternal {
		t.Fatalf("code = %s", got.Error.Code)
	}
	if got.Error.TraceID != "trace-abc" {
		t.Fatalf("trace id = %q", got.Error.TraceID)
	}
	if got.Error.Message == "boom" {
		t.Fatal("internal errors must not leak their cause")
	}
}

func TestHumaProblemMapping(t *testing.T) {
	err := humaProblem("trace-1", http.StatusBadRequest, "validation failed", errors.New("field is required"))
	if err.GetStatus() != http.StatusBadRequest {
		t.Fatalf("status = %d", err.GetStatus())
	}
	he, ok := err.(*humaError)
	if !ok {
		t.Fatalf("expected humaError, got %T", err)
	}
	if he.Err.Code != apperr.CodeValidation {
		t.Fatalf("code = %s", he.Err.Code)
	}
	if len(he.Err.Details) != 1 || he.Err.Details[0].Message != "field is required" {
		t.Fatalf("unexpected details: %+v", he.Err.Details)
	}
	if he.Err.TraceID != "trace-1" {
		t.Fatalf("trace id = %q", he.Err.TraceID)
	}
}

func TestParsePagination(t *testing.T) {
	p, err := ParsePagination("", "")
	if err != nil {
		t.Fatalf("defaults: %v", err)
	}
	if p.Page != 1 || p.PageSize != 20 {
		t.Fatalf("unexpected defaults: %+v", p)
	}

	p, err = ParsePagination("3", "50")
	if err != nil {
		t.Fatalf("valid: %v", err)
	}
	if p.Offset() != 100 {
		t.Fatalf("offset = %d", p.Offset())
	}

	for _, q := range [][2]string{{"0", "20"}, {"1", "0"}, {"x", "20"}, {"1", "201"}} {
		if _, err := ParsePagination(q[0], q[1]); err == nil {
			t.Errorf("expected error for page=%s size=%s", q[0], q[1])
		}
	}
}

func TestNewListMeta(t *testing.T) {
	out := NewList("trace-9", []string{"a"}, Pagination{Page: 2, PageSize: 10}, 11)
	if out.Body.Meta.TraceID != "trace-9" || out.Body.Meta.Page != 2 || out.Body.Meta.Total != 11 {
		t.Fatalf("unexpected meta: %+v", out.Body.Meta)
	}
	if len(out.Body.Data) != 1 || out.Body.Data[0] != "a" {
		t.Fatalf("unexpected data: %+v", out.Body.Data)
	}
}
