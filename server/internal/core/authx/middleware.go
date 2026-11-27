package authx

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/logging"
)

// TokenParser parses an access token into claims.
type TokenParser interface {
	ParseAccess(token string) (*Claims, error)
}

// CapabilityLoader loads the authoritative capability set for a user.
type CapabilityLoader interface {
	LoadCapabilities(ctx context.Context, tenantID, userID int64) (*Capabilities, error)
}

// Authenticator validates bearer tokens and attaches AuthContext.
type Authenticator struct {
	parser TokenParser
	loader CapabilityLoader
	logger *slog.Logger
}

// NewAuthenticator builds an authenticator.
func NewAuthenticator(parser TokenParser, loader CapabilityLoader, logger *slog.Logger) *Authenticator {
	if logger == nil {
		logger = slog.Default()
	}
	return &Authenticator{parser: parser, loader: loader, logger: logger}
}

// Middleware is a chi-compatible middleware. Missing Authorization headers are
// allowed through so public endpoints work; invalid tokens are rejected.
func (a *Authenticator) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a == nil || a.parser == nil || a.loader == nil {
			next.ServeHTTP(w, r)
			return
		}

		header := strings.TrimSpace(r.Header.Get("Authorization"))
		if header == "" {
			next.ServeHTTP(w, r)
			return
		}
		token, ok := bearerToken(header)
		if !ok {
			httpx.WriteError(w, r, apperr.Unauthorized("invalid Authorization header"))
			return
		}

		claims, err := a.parser.ParseAccess(token)
		if err != nil {
			httpx.WriteError(w, r, apperr.Unauthorized("invalid or expired access token"))
			return
		}

		caps, err := a.loader.LoadCapabilities(r.Context(), claims.TenantID, claims.UserID)
		if err != nil {
			a.logger.Error("load capabilities",
				slog.String("trace_id", logging.TraceIDFromContext(r.Context())),
				slog.Int64("user_id", claims.UserID),
				slog.String("error", err.Error()))
			httpx.WriteError(w, r, apperr.Unauthorized("could not load user capabilities"))
			return
		}

		ac := &AuthContext{
			UserID:            claims.UserID,
			TenantID:          claims.TenantID,
			PermissionVersion: claims.PermissionVersion,
			Capabilities:      caps,
		}
		next.ServeHTTP(w, r.WithContext(WithAuth(r.Context(), ac)))
	})
}

func bearerToken(header string) (string, bool) {
	const prefix = "Bearer "
	if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return "", false
	}
	token := strings.TrimSpace(header[len(prefix):])
	return token, token != ""
}

// RequireAuth is a huma middleware that rejects unauthenticated requests.
func RequireAuth() func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		if FromContext(ctx.Context()) == nil {
			writeHumaError(ctx, apperr.Unauthorized("authentication required"))
			return
		}
		next(ctx)
	}
}

// RequirePerm is a huma middleware that enforces a capability code.
func RequirePerm(permission string) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		ac := FromContext(ctx.Context())
		if ac == nil || ac.Capabilities == nil {
			writeHumaError(ctx, apperr.Unauthorized("authentication required"))
			return
		}
		if !ac.Capabilities.Has(permission) {
			writeHumaError(ctx, apperr.Forbidden("missing permission: "+permission))
			return
		}
		next(ctx)
	}
}

// RequireAnyPerm is like RequirePerm but accepts any of the given codes.
func RequireAnyPerm(permissions ...string) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		ac := FromContext(ctx.Context())
		if ac == nil || ac.Capabilities == nil {
			writeHumaError(ctx, apperr.Unauthorized("authentication required"))
			return
		}
		if !ac.Capabilities.HasAny(permissions...) {
			writeHumaError(ctx, apperr.Forbidden("missing required permission"))
			return
		}
		next(ctx)
	}
}

func writeHumaError(ctx huma.Context, e *apperr.Error) {
	e = e.WithTrace(logging.TraceIDFromContext(ctx.Context()))
	body, err := json.Marshal(e)
	if err != nil {
		ctx.SetStatus(http.StatusInternalServerError)
		_, _ = ctx.BodyWriter().Write([]byte(`{"error":{"code":"INTERNAL","message":"internal server error"}}`))
		return
	}
	ctx.SetStatus(e.GetStatus())
	ctx.SetHeader("Content-Type", "application/json; charset=utf-8")
	_, _ = ctx.BodyWriter().Write(body)
}
