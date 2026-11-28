// Package httpx implements the unified success/error envelopes, pagination,
// and the huma error hook (docs/08 §5.6).
package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strconv"

	"github.com/danielgtaylor/huma/v2"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/logging"
)

// Meta accompanies every success envelope.
type Meta struct {
	TraceID  string `json:"trace_id,omitempty"`
	Page     int    `json:"page,omitempty"`
	PageSize int    `json:"page_size,omitempty"`
	Total    int64  `json:"total,omitempty"`
}

// Envelope is the success envelope: {data, meta}.
type Envelope[T any] struct {
	Data T    `json:"data"`
	Meta Meta `json:"meta"`
}

// Item is a huma response wrapper for a single object.
type Item[T any] struct {
	Body Envelope[T]
}

// List is a huma response wrapper for a list.
type List[T any] struct {
	Body Envelope[[]T]
}

// Empty is used for operations that return no meaningful payload.
type Empty struct {
	OK bool `json:"ok"`
}

// Projected wraps a policy.Project payload while preserving the static schema
// of T for OpenAPI. MarshalJSON emits the runtime (possibly masked) value;
// Schema delegates to T so generated clients still see the real fields.
type Projected[T any] struct {
	payload any
}

// NewProjected builds a projected payload.
func NewProjected[T any](payload any) Projected[T] {
	return Projected[T]{payload: payload}
}

// MarshalJSON renders the runtime payload.
func (p Projected[T]) MarshalJSON() ([]byte, error) {
	return json.Marshal(p.payload)
}

// Schema implements huma.SchemaProvider.
func (p Projected[T]) Schema(r huma.Registry) *huma.Schema {
	return r.Schema(reflect.TypeFor[T](), true, "")
}

// NewMeta returns metadata carrying the trace id.
func NewMeta(traceID string) Meta { return Meta{TraceID: traceID} }

// TraceFrom returns the trace id stored on ctx.
func TraceFrom(ctx context.Context) string { return logging.TraceIDFromContext(ctx) }

// NewItem builds a single-object envelope.
func NewItem[T any](traceID string, data T) *Item[T] {
	return &Item[T]{Body: Envelope[T]{Data: data, Meta: NewMeta(traceID)}}
}

// NewList builds a paginated list envelope.
func NewList[T any](traceID string, data []T, page Pagination, total int64) *List[T] {
	if data == nil {
		data = []T{}
	}
	return &List[T]{Body: Envelope[[]T]{
		Data: data,
		Meta: Meta{TraceID: traceID, Page: page.Page, PageSize: page.PageSize, Total: total},
	}}
}

// ErrorDetail mirrors a field-level error.
type ErrorDetail struct {
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
}

// ErrorBody is the inner error object.
type ErrorBody struct {
	Code    apperr.Code   `json:"code"`
	Message string        `json:"message"`
	Details []ErrorDetail `json:"details,omitempty"`
	TraceID string        `json:"trace_id,omitempty"`
}

// ErrorEnvelope is the error response shape.
type ErrorEnvelope struct {
	Error ErrorBody `json:"error"`
}

// NewErrorEnvelope builds an error envelope.
func NewErrorEnvelope(code apperr.Code, message string, traceID string) ErrorEnvelope {
	return ErrorEnvelope{Error: ErrorBody{Code: code, Message: message, TraceID: traceID}}
}

// CodeForStatus maps an HTTP status to the closest stable error code.
func CodeForStatus(status int) apperr.Code {
	switch status {
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		return apperr.CodeValidation
	case http.StatusUnauthorized:
		return apperr.CodeUnauthorized
	case http.StatusForbidden:
		return apperr.CodeForbidden
	case http.StatusNotFound:
		return apperr.CodeNotFound
	case http.StatusConflict:
		return apperr.CodeConflict
	case http.StatusTooManyRequests:
		return apperr.CodeRateLimited
	case http.StatusServiceUnavailable:
		return apperr.CodePrintRendererUnavailable
	default:
		return apperr.CodeInternal
	}
}

// WriteError writes an apperr (or any error) using the unified envelope. It is
// used by chi-level middleware; huma handlers return errors instead.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	e := apperr.From(err)
	if e == nil {
		e = apperr.Internal("internal server error")
	}
	if e.TraceID == "" {
		e = e.WithTrace(logging.TraceIDFromContext(r.Context()))
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(e.GetStatus())
	_ = json.NewEncoder(w).Encode(e)
}

// InstallHumaErrorHook makes huma render our error envelope for validation and
// default errors. Handler-returned *apperr.Error values already satisfy
// huma.StatusError and are marshaled directly.
func InstallHumaErrorHook() {
	huma.NewError = func(status int, msg string, errs ...error) huma.StatusError {
		return humaProblem("", status, msg, errs...)
	}
	huma.NewErrorWithContext = func(ctx huma.Context, status int, msg string, errs ...error) huma.StatusError {
		traceID := ""
		if ctx != nil {
			traceID = logging.TraceIDFromContext(ctx.Context())
		}
		return humaProblem(traceID, status, msg, errs...)
	}
}

// humaError is the type returned by the huma NewError hooks. It marshals to
// the same {error:{...}} envelope as apperr.Error, so the OpenAPI error schema
// huma derives from this type matches runtime responses.
type humaError struct {
	status int
	Err    ErrorBody `json:"error"`
}

func (e *humaError) Error() string { return e.Err.Message }

// GetStatus implements huma.StatusError.
func (e *humaError) GetStatus() int {
	if e == nil || e.status == 0 {
		return http.StatusInternalServerError
	}
	return e.status
}

func humaProblem(traceID string, status int, msg string, errs ...error) huma.StatusError {
	code := CodeForStatus(status)
	message := msg
	if message == "" {
		message = http.StatusText(status)
	}
	details := make([]ErrorDetail, 0, len(errs))

	for _, err := range errs {
		if err == nil {
			continue
		}
		// Preserve richer app errors when they are passed through.
		if e, ok := apperr.As(err); ok {
			code = e.Code
			if msg == "" {
				message = e.Message
			}
			for _, d := range e.Details {
				details = append(details, ErrorDetail{Field: d.Field, Message: d.Message})
			}
			continue
		}
		var detailer huma.ErrorDetailer
		if errors.As(err, &detailer) {
			d := detailer.ErrorDetail()
			details = append(details, ErrorDetail{Field: d.Location, Message: d.Message})
			continue
		}
		details = append(details, ErrorDetail{Message: err.Error()})
	}

	return &humaError{
		status: status,
		Err: ErrorBody{
			Code:    code,
			Message: message,
			Details: details,
			TraceID: traceID,
		},
	}
}

// Pagination is a validated page/page_size pair.
type Pagination struct {
	Page     int
	PageSize int
}

// Defaults for list endpoints.
const (
	DefaultPage     = 1
	DefaultPageSize = 20
	MaxPageSize     = 200
)

// DefaultPagination returns page 1 / size 20.
func DefaultPagination() Pagination {
	return Pagination{Page: DefaultPage, PageSize: DefaultPageSize}
}

// ParsePagination parses string query params and enforces the 200-row cap.
func ParsePagination(pageStr, sizeStr string) (Pagination, error) {
	p := DefaultPagination()
	if pageStr != "" {
		n, err := strconv.Atoi(pageStr)
		if err != nil || n < 1 {
			return p, apperr.Validation("page must be a positive integer")
		}
		p.Page = n
	}
	if sizeStr != "" {
		n, err := strconv.Atoi(sizeStr)
		if err != nil || n < 1 {
			return p, apperr.Validation("page_size must be a positive integer")
		}
		if n > MaxPageSize {
			return p, apperr.Validation("page_size must be <= 200")
		}
		p.PageSize = n
	}
	return p, nil
}

// Offset returns the SQL OFFSET for the pagination.
func (p Pagination) Offset() int {
	if p.Page < 1 {
		return 0
	}
	return (p.Page - 1) * p.PageSize
}
