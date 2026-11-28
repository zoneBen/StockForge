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

// registerRoleAdmin mounts role and user administration endpoints.
func registerRoleAdmin(api huma.API, svc *Service) {
	huma.Register(api, huma.Operation{
		OperationID: "roles.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/roles",
		Summary:     "List roles with permission/scope/policy/user counts",
		Tags:        []string{"roles"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.role.view")},
	}, func(ctx context.Context, in *struct {
		Q string `query:"q"`
	}) (*httpx.Item[[]RoleSummary], error) {
		if svc == nil {
			return nil, apperr.Internal("identity service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.ListRoleAdmin(ctx, tenantID, in.Q)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "roles.get",
		Method:      http.MethodGet,
		Path:        "/api/v1/roles/{id}",
		Summary:     "Get one role with permissions, data scopes and field policies",
		Tags:        []string{"roles"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.role.view")},
	}, func(ctx context.Context, in *roleIDRequest) (*httpx.Item[RoleDetail], error) {
		if svc == nil {
			return nil, apperr.Internal("identity service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		out, err := svc.GetRole(ctx, tenantID, id)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "roles.create",
		Method:      http.MethodPost,
		Path:        "/api/v1/roles",
		Summary:     "Create a mutable role",
		Tags:        []string{"roles"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.role.manage")},
	}, func(ctx context.Context, in *struct {
		Body RoleInput
	}) (*httpx.Item[RoleDetail], error) {
		if svc == nil {
			return nil, apperr.Internal("identity service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.CreateRole(ctx, tenantID, in.Body)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "roles.update",
		Method:      http.MethodPut,
		Path:        "/api/v1/roles/{id}",
		Summary:     "Rename a mutable role",
		Tags:        []string{"roles"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.role.manage")},
	}, func(ctx context.Context, in *struct {
		ID   string `path:"id"`
		Body RoleUpdateInput
	}) (*httpx.Item[RoleDetail], error) {
		if svc == nil {
			return nil, apperr.Internal("identity service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		out, err := svc.UpdateRole(ctx, tenantID, id, in.Body)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "roles.delete",
		Method:      http.MethodDelete,
		Path:        "/api/v1/roles/{id}",
		Summary:     "Soft-delete an unused mutable role",
		Tags:        []string{"roles"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.role.manage")},
	}, func(ctx context.Context, in *roleIDRequest) (*httpx.Item[httpx.Empty], error) {
		if svc == nil {
			return nil, apperr.Internal("identity service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		if err := svc.DeleteRole(ctx, tenantID, id); err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), httpx.Empty{OK: true}), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "roles.permissions.replace",
		Method:      http.MethodPut,
		Path:        "/api/v1/roles/{id}/permissions",
		Summary:     "Replace a role's permission codes",
		Tags:        []string{"roles"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.role.manage")},
	}, func(ctx context.Context, in *struct {
		ID   string `path:"id"`
		Body struct {
			Permissions []string `json:"permissions"`
		}
	}) (*httpx.Item[RoleDetail], error) {
		if svc == nil {
			return nil, apperr.Internal("identity service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		out, err := svc.SetRolePermissions(ctx, tenantID, id, RolePermissionsInput{Permissions: in.Body.Permissions})
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "roles.scopes.replace",
		Method:      http.MethodPut,
		Path:        "/api/v1/roles/{id}/data-scopes",
		Summary:     "Replace a role's data scopes",
		Tags:        []string{"roles"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.role.manage")},
	}, func(ctx context.Context, in *struct {
		ID   string `path:"id"`
		Body struct {
			Scopes []RoleDataScope `json:"scopes"`
		}
	}) (*httpx.Item[RoleDetail], error) {
		if svc == nil {
			return nil, apperr.Internal("identity service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		out, err := svc.SetRoleScopes(ctx, tenantID, id, RoleScopesInput{Scopes: in.Body.Scopes})
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "roles.field-policies.replace",
		Method:      http.MethodPut,
		Path:        "/api/v1/roles/{id}/field-policies",
		Summary:     "Replace a role's field policies",
		Tags:        []string{"roles"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.role.manage")},
	}, func(ctx context.Context, in *struct {
		ID   string `path:"id"`
		Body struct {
			Policies []RoleFieldPolicy `json:"policies"`
		}
	}) (*httpx.Item[RoleDetail], error) {
		if svc == nil {
			return nil, apperr.Internal("identity service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		out, err := svc.SetRoleFieldPolicies(ctx, tenantID, id, RolePoliciesInput{Policies: in.Body.Policies})
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "users.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/users",
		Summary:     "List users with roles",
		Tags:        []string{"users"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.user.view")},
	}, func(ctx context.Context, in *struct {
		Q        string `query:"q"`
		Page     string `query:"page"`
		PageSize string `query:"page_size"`
	}) (*httpx.List[UserAdmin], error) {
		if svc == nil {
			return nil, apperr.Internal("identity service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		page, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		out, total, err := svc.ListUsers(ctx, tenantID, in.Q, page.PageSize, page.Offset())
		if err != nil {
			return nil, err
		}
		return httpx.NewList(httpx.TraceFrom(ctx), out, page, total), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "users.create",
		Method:      http.MethodPost,
		Path:        "/api/v1/users",
		Summary:     "Create a local account",
		Tags:        []string{"users"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.user.manage")},
	}, func(ctx context.Context, in *struct {
		Body struct {
			LoginName   string   `json:"login_name" required:"true"`
			Password    string   `json:"password" required:"true"`
			DisplayName string   `json:"display_name" required:"true"`
			RoleIDs     []string `json:"role_ids"`
			Status      int      `json:"status"`
		}
	}) (*httpx.Item[UserAdmin], error) {
		if svc == nil {
			return nil, apperr.Internal("identity service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.CreateUser(ctx, tenantID, UserCreateInput{
			LoginName: in.Body.LoginName, Password: in.Body.Password,
			DisplayName: in.Body.DisplayName, RoleIDs: in.Body.RoleIDs, Status: in.Body.Status,
		})
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "users.update",
		Method:      http.MethodPut,
		Path:        "/api/v1/users/{id}",
		Summary:     "Edit display name or account status",
		Tags:        []string{"users"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.user.manage")},
	}, func(ctx context.Context, in *struct {
		ID   string `path:"id"`
		Body struct {
			DisplayName string `json:"display_name" required:"true"`
			Status      int    `json:"status" required:"true"`
		}
	}) (*httpx.Item[httpx.Empty], error) {
		if svc == nil {
			return nil, apperr.Internal("identity service is not configured")
		}
		ac := authx.FromContext(ctx)
		if ac == nil {
			return nil, apperr.Unauthorized("authentication required")
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		if err := svc.UpdateUser(ctx, ac.TenantID, ac.UserID, id, UserUpdateInput{
			DisplayName: in.Body.DisplayName, Status: in.Body.Status,
		}); err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), httpx.Empty{OK: true}), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "users.roles.replace",
		Method:      http.MethodPut,
		Path:        "/api/v1/users/{id}/roles",
		Summary:     "Replace a user's role assignments",
		Tags:        []string{"users"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.user.manage")},
	}, func(ctx context.Context, in *struct {
		ID   string `path:"id"`
		Body struct {
			RoleIDs []string `json:"role_ids"`
		}
	}) (*httpx.Item[httpx.Empty], error) {
		if svc == nil {
			return nil, apperr.Internal("identity service is not configured")
		}
		ac := authx.FromContext(ctx)
		if ac == nil {
			return nil, apperr.Unauthorized("authentication required")
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		if err := svc.SetUserRoles(ctx, ac.TenantID, ac.UserID, id, UserRolesInput{RoleIDs: in.Body.RoleIDs}); err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), httpx.Empty{OK: true}), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "users.password.reset",
		Method:      http.MethodPut,
		Path:        "/api/v1/users/{id}/password",
		Summary:     "Reset a user's password and revoke active sessions",
		Tags:        []string{"users"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.user.manage")},
	}, func(ctx context.Context, in *struct {
		ID   string `path:"id"`
		Body struct {
			Password string `json:"password" required:"true"`
		}
	}) (*httpx.Item[httpx.Empty], error) {
		if svc == nil {
			return nil, apperr.Internal("identity service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		if err := svc.ResetUserPassword(ctx, tenantID, id, UserPasswordInput{Password: in.Body.Password}); err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), httpx.Empty{OK: true}), nil
	})
}

type roleIDRequest struct {
	ID string `path:"id"`
}

func parseID(raw string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, apperr.Validation("id must be a positive integer")
	}
	return id, nil
}

func tenantFrom(ctx context.Context) (int64, error) {
	ac := authx.FromContext(ctx)
	if ac == nil {
		return 0, apperr.Unauthorized("authentication required")
	}
	return ac.TenantID, nil
}
