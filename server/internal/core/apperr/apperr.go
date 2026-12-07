// Package apperr defines typed domain errors and their HTTP mapping.
//
// Business code returns *apperr.Error; the HTTP layer maps it to the unified
// error envelope defined in docs/08 §5.6.
package apperr

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

// Code is a stable machine-readable error code.
type Code string

const (
	CodeValidation        Code = "VALIDATION_FAILED"
	CodeUnauthorized      Code = "UNAUTHORIZED"
	CodeForbidden         Code = "FORBIDDEN"
	CodeNotFound          Code = "NOT_FOUND"
	CodeConflict          Code = "CONFLICT"
	CodeVersionConflict   Code = "VERSION_CONFLICT"
	CodeInsufficientStock Code = "INSUFFICIENT_STOCK"
	CodeInvalidState      Code = "INVALID_STATE"
	CodeRateLimited       Code = "RATE_LIMITED"
	CodeInternal          Code = "INTERNAL"
	// CodePrintRendererUnavailable means the configured Chrome/Edge binary is
	// missing, disabled or failed to start (docs/08 §8.4).
	CodePrintRendererUnavailable Code = "PRINT_RENDERER_UNAVAILABLE"

	// License and client-registration codes. Clients key their UI off these
	// stable values (pending approval, revoked device, edition restrictions).
	CodeLicenseRequired        Code = "LICENSE_REQUIRED"
	CodeLicenseExpired         Code = "LICENSE_EXPIRED"
	CodeLicenseNotYetValid     Code = "LICENSE_NOT_YET_VALID"
	CodeLicenseMachineMismatch Code = "LICENSE_MACHINE_MISMATCH"
	CodeLicenseInvalid         Code = "LICENSE_INVALID"
	CodeClientIDRequired       Code = "CLIENT_ID_REQUIRED"
	CodeClientPending          Code = "CLIENT_PENDING"
	CodeClientBlocked          Code = "CLIENT_BLOCKED"
	CodeClientLimitReached     Code = "CLIENT_LIMIT_REACHED"
	CodeSingleMachineOnly      Code = "SINGLE_MACHINE_ONLY"
	CodeMobileNotLicensed      Code = "MOBILE_NOT_LICENSED"
)

// Detail is a single field-level error.
type Detail struct {
	Field     string `json:"field,omitempty"`
	Message   string `json:"message"`
	MessageZh string `json:"message_zh,omitempty"`
}

// Error is a domain error that can be rendered as the unified error envelope.
// It implements huma.StatusError so huma uses GetStatus for the response and
// marshals the envelope below.
type Error struct {
	Code       Code     `json:"code"`
	Message    string   `json:"message"`
	MessageZh  string   `json:"message_zh,omitempty"`
	MessageKey string   `json:"message_key,omitempty"`
	Details    []Detail `json:"details,omitempty"`
	TraceID    string   `json:"trace_id,omitempty"`

	status int
	cause  error
}

// Error implements the error interface.
func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// Unwrap returns the wrapped cause, if any.
func (e *Error) Unwrap() error { return e.cause }

// GetStatus returns the HTTP status code.
func (e *Error) GetStatus() int {
	if e == nil || e.status == 0 {
		return http.StatusInternalServerError
	}
	return e.status
}

// MarshalJSON renders the {error:{...}} envelope.
func (e *Error) MarshalJSON() ([]byte, error) {
	type body struct {
		Code       Code     `json:"code"`
		Message    string   `json:"message"`
		MessageZh  string   `json:"message_zh,omitempty"`
		MessageKey string   `json:"message_key,omitempty"`
		Details    []Detail `json:"details,omitempty"`
		TraceID    string   `json:"trace_id,omitempty"`
	}
	return json.Marshal(struct {
		Error body `json:"error"`
	}{Error: body{
		Code:       e.Code,
		Message:    e.Message,
		MessageZh:  e.MessageZh,
		MessageKey: e.MessageKey,
		Details:    e.Details,
		TraceID:    e.TraceID,
	}})
}

// StatusFor maps an error code to its HTTP status.
func StatusFor(code Code) int {
	switch code {
	case CodeValidation:
		return http.StatusBadRequest
	case CodeUnauthorized:
		return http.StatusUnauthorized
	case CodeForbidden:
		return http.StatusForbidden
	case CodeNotFound:
		return http.StatusNotFound
	case CodeConflict, CodeVersionConflict, CodeInsufficientStock:
		return http.StatusConflict
	case CodeInvalidState:
		return http.StatusUnprocessableEntity
	case CodeRateLimited:
		return http.StatusTooManyRequests
	case CodePrintRendererUnavailable:
		return http.StatusServiceUnavailable
	case CodeClientIDRequired:
		return http.StatusBadRequest
	case CodeLicenseRequired, CodeLicenseExpired, CodeLicenseNotYetValid,
		CodeLicenseMachineMismatch, CodeLicenseInvalid,
		CodeClientPending, CodeClientBlocked, CodeClientLimitReached,
		CodeSingleMachineOnly, CodeMobileNotLicensed:
		return http.StatusForbidden
	default:
		return http.StatusInternalServerError
	}
}

// New builds an error with the status implied by code.
func New(code Code, message string) *Error {
	return &Error{
		Code:       code,
		Message:    message,
		MessageZh:  Chinese(code, message),
		MessageKey: MessageKey(code),
		status:     StatusFor(code),
	}
}

// Newf builds a formatted error with the status implied by code.
func Newf(code Code, format string, args ...any) *Error {
	return New(code, fmt.Sprintf(format, args...))
}

// Validation returns a 400 validation error.
func Validation(message string) *Error { return New(CodeValidation, message) }

// Unauthorized returns a 401 error.
func Unauthorized(message string) *Error { return New(CodeUnauthorized, message) }

// Forbidden returns a 403 error.
func Forbidden(message string) *Error { return New(CodeForbidden, message) }

// NotFound returns a 404 error.
func NotFound(message string) *Error { return New(CodeNotFound, message) }

// Conflict returns a 409 conflict error.
func Conflict(message string) *Error { return New(CodeConflict, message) }

// VersionConflict returns a 409 optimistic-locking error.
func VersionConflict(message string) *Error { return New(CodeVersionConflict, message) }

// InvalidState returns a 422 state-machine error.
func InvalidState(message string) *Error { return New(CodeInvalidState, message) }

// RateLimited returns a 429 error.
func RateLimited(message string) *Error { return New(CodeRateLimited, message) }

// RendererUnavailable returns a 503 PRINT_RENDERER_UNAVAILABLE error.
func RendererUnavailable(message string) *Error {
	return New(CodePrintRendererUnavailable, message)
}

// Internal returns a 500 error. The message should be safe for clients.
func Internal(message string) *Error { return New(CodeInternal, message) }

// WithField appends a field-level detail.
func (e *Error) WithField(field, message string) *Error {
	e.Details = append(e.Details, Detail{
		Field: field, Message: message, MessageZh: Chinese(e.Code, message),
	})
	return e
}

// WithDetail appends a pre-built detail.
func (e *Error) WithDetail(d Detail) *Error {
	if d.MessageZh == "" {
		d.MessageZh = Chinese(e.Code, d.Message)
	}
	e.Details = append(e.Details, d)
	return e
}

// WithTrace sets the trace id.
func (e *Error) WithTrace(traceID string) *Error {
	if traceID != "" {
		e.TraceID = traceID
	}
	return e
}

// WithCause wraps an internal cause (never serialized).
func (e *Error) WithCause(err error) *Error {
	e.cause = err
	return e
}

// WithStatus overrides the HTTP status (use sparingly).
func (e *Error) WithStatus(status int) *Error {
	e.status = status
	return e
}

// As returns the *Error if err is or wraps one.
func As(err error) (*Error, bool) {
	var target *Error
	if errors.As(err, &target) {
		return target, true
	}
	return nil, false
}

// From converts any error into an *Error. Unknown errors become INTERNAL and
// keep their cause for server-side logging, never for the client.
func From(err error) *Error {
	if err == nil {
		return nil
	}
	if e, ok := As(err); ok {
		return e
	}
	return Internal("internal server error").WithCause(err)
}
