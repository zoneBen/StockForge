package identity

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/httpx"
)

var secured = []map[string][]string{{"bearerAuth": {}}}

// LoginRequest is the login body. The nested Body field is how huma
// distinguishes the JSON body from header/query/path parameters.
type LoginRequest struct {
	ForwardedFor string `header:"X-Forwarded-For" doc:"Optional client IP"`
	Body         struct {
		LoginName  string `json:"login_name" required:"true" doc:"Login name" example:"admin"`
		Password   string `json:"password" required:"true" doc:"Password"`
		DeviceID   string `json:"device_id,omitempty" doc:"Stable device id"`
		DeviceName string `json:"device_name,omitempty" doc:"Human-readable device name"`
	}
}

// RefreshRequest is the refresh/logout body.
type RefreshRequest struct {
	ForwardedFor string `header:"X-Forwarded-For"`
	Body         struct {
		RefreshToken string `json:"refresh_token" required:"true" doc:"Refresh token"`
		DeviceID     string `json:"device_id,omitempty"`
		DeviceName   string `json:"device_name,omitempty"`
	}
}

// Register mounts identity endpoints. A nil service still registers routes so
// OpenAPI generation works without a database.
func Register(api huma.API, svc *Service) {
	registerRoleAdmin(api, svc)

	huma.Register(api, huma.Operation{
		OperationID: "auth.login",
		Method:      http.MethodPost,
		Path:        "/api/v1/auth/login",
		Summary:     "Login with login_name and password",
		Tags:        []string{"auth"},
	}, func(ctx context.Context, in *LoginRequest) (*httpx.Item[LoginResult], error) {
		if svc == nil {
			return nil, apperr.Internal("identity service is not configured")
		}
		result, err := svc.Login(ctx, LoginInput{
			LoginName:  in.Body.LoginName,
			Password:   in.Body.Password,
			DeviceID:   in.Body.DeviceID,
			DeviceName: in.Body.DeviceName,
			IP:         clientIP(in.ForwardedFor),
		})
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *result), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "auth.refresh",
		Method:      http.MethodPost,
		Path:        "/api/v1/auth/refresh",
		Summary:     "Rotate a refresh token",
		Tags:        []string{"auth"},
	}, func(ctx context.Context, in *RefreshRequest) (*httpx.Item[LoginResult], error) {
		if svc == nil {
			return nil, apperr.Internal("identity service is not configured")
		}
		result, err := svc.Refresh(ctx, RefreshInput{
			RefreshToken: in.Body.RefreshToken,
			DeviceID:     in.Body.DeviceID,
			DeviceName:   in.Body.DeviceName,
			IP:           clientIP(in.ForwardedFor),
		})
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *result), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "auth.logout",
		Method:      http.MethodPost,
		Path:        "/api/v1/auth/logout",
		Summary:     "Revoke a refresh token",
		Tags:        []string{"auth"},
	}, func(ctx context.Context, in *RefreshRequest) (*httpx.Item[httpx.Empty], error) {
		if svc == nil {
			return nil, apperr.Internal("identity service is not configured")
		}
		if err := svc.Logout(ctx, RefreshInput{RefreshToken: in.Body.RefreshToken}); err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), httpx.Empty{OK: true}), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "me.get",
		Method:      http.MethodGet,
		Path:        "/api/v1/me",
		Summary:     "Current user profile",
		Tags:        []string{"me"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, _ *struct{}) (*httpx.Item[UserSummary], error) {
		if svc == nil {
			return nil, apperr.Internal("identity service is not configured")
		}
		ac := authx.FromContext(ctx)
		if ac == nil {
			return nil, apperr.Unauthorized("authentication required")
		}
		user, err := svc.Me(ctx, ac.TenantID, ac.UserID)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *user), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "me.capabilities",
		Method:      http.MethodGet,
		Path:        "/api/v1/me/capabilities",
		Summary:     "Current user capabilities",
		Tags:        []string{"me"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, _ *struct{}) (*httpx.Item[CapabilitiesDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("identity service is not configured")
		}
		ac := authx.FromContext(ctx)
		if ac == nil {
			return nil, apperr.Unauthorized("authentication required")
		}
		caps, err := svc.Capabilities(ctx, ac.TenantID, ac.UserID)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *caps), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "users.options",
		Method:      http.MethodGet,
		Path:        "/api/v1/user-options",
		Summary:     "Enabled tenant users for people pickers (login required)",
		Tags:        []string{"users"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *userOptionsRequest) (*httpx.List[UserOptionDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("identity service is not configured")
		}
		ac := authx.FromContext(ctx)
		if ac == nil {
			return nil, apperr.Unauthorized("authentication required")
		}
		page, pageSize, err := parseUserOptionsPagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		items, total, err := svc.UserOptions(ctx, ac.TenantID, in.Q, page, pageSize)
		if err != nil {
			return nil, err
		}
		return httpx.NewList(httpx.TraceFrom(ctx), items,
			httpx.Pagination{Page: page, PageSize: pageSize}, total), nil
	})
}

type userOptionsRequest struct {
	Q        string `query:"q" doc:"Filter by display name"`
	Page     string `query:"page"`
	PageSize string `query:"page_size" doc:"Defaults to 50, capped at 500"`
}

func parseUserOptionsPagination(pageStr, sizeStr string) (int, int, error) {
	page, size := 1, 50
	if strings.TrimSpace(pageStr) != "" {
		n, err := strconv.Atoi(strings.TrimSpace(pageStr))
		if err != nil || n < 1 {
			return 0, 0, apperr.Validation("page must be a positive integer")
		}
		page = n
	}
	if strings.TrimSpace(sizeStr) != "" {
		n, err := strconv.Atoi(strings.TrimSpace(sizeStr))
		if err != nil || n < 1 {
			return 0, 0, apperr.Validation("page_size must be a positive integer")
		}
		size = n
	}
	if size > MaxUserOptionPageSize {
		size = MaxUserOptionPageSize
	}
	return page, size, nil
}

func clientIP(forwarded string) string {
	if forwarded == "" {
		return ""
	}
	if i := strings.IndexByte(forwarded, ','); i >= 0 {
		forwarded = forwarded[:i]
	}
	return strings.TrimSpace(forwarded)
}
