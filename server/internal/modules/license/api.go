package license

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

// Register mounts the authorization management API.
func Register(api huma.API, svc *Service) {
	view := huma.Middlewares{authx.RequirePerm("system.license.view")}
	manage := huma.Middlewares{authx.RequirePerm("system.license.manage")}

	huma.Register(api, huma.Operation{
		OperationID: "license.status",
		Method:      http.MethodGet,
		Path:        "/api/v1/system/license",
		Summary:     "License status, signed limits and machine code",
		Tags:        []string{"system", "license"},
		Security:    secured,
		Middlewares: view,
	}, func(ctx context.Context, _ *struct{}) (*httpx.Item[LicenseStatus], error) {
		if svc == nil {
			return nil, apperr.Internal("license service is not configured")
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), svc.Status(ctx)), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "license.machine",
		Method:      http.MethodGet,
		Path:        "/api/v1/system/license/machine",
		Summary:     "Current server machine code and profile",
		Tags:        []string{"system", "license"},
		Security:    secured,
		Middlewares: view,
	}, func(ctx context.Context, _ *struct{}) (*httpx.Item[MachineInfo], error) {
		if svc == nil {
			return nil, apperr.Internal("license service is not configured")
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), svc.MachineInfo()), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "license.machine-file",
		Method:      http.MethodGet,
		Path:        "/api/v1/system/license/machine-file",
		Summary:     "Encrypted machine profile for the standalone issuer",
		Tags:        []string{"system", "license"},
		Security:    secured,
		Middlewares: view,
	}, func(ctx context.Context, _ *struct{}) (*httpx.Item[MachineFile], error) {
		if svc == nil {
			return nil, apperr.Internal("license service is not configured")
		}
		file, err := svc.MachineFile()
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), file), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "license.export",
		Method:      http.MethodGet,
		Path:        "/api/v1/system/license/export",
		Summary:     "Export the installed .sigil license file (base64)",
		Tags:        []string{"system", "license"},
		Security:    secured,
		Middlewares: view,
	}, func(ctx context.Context, _ *struct{}) (*httpx.Item[LicenseExport], error) {
		if svc == nil {
			return nil, apperr.Internal("license service is not configured")
		}
		export, err := svc.Export()
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), export), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "license.import",
		Method:      http.MethodPost,
		Path:        "/api/v1/system/license/import",
		Summary:     "Validate and import a .sigil license file",
		Tags:        []string{"system", "license"},
		Security:    secured,
		Middlewares: manage,
	}, func(ctx context.Context, in *ImportRequest) (*httpx.Item[LicenseStatus], error) {
		if svc == nil {
			return nil, apperr.Internal("license service is not configured")
		}
		status, err := svc.ImportBase64(ctx, in.Body.LicenseBase64)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), status), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "license.refresh",
		Method:      http.MethodPost,
		Path:        "/api/v1/system/license/refresh",
		Summary:     "Re-read the license file from disk",
		Tags:        []string{"system", "license"},
		Security:    secured,
		Middlewares: manage,
	}, func(ctx context.Context, _ *struct{}) (*httpx.Item[LicenseStatus], error) {
		if svc == nil {
			return nil, apperr.Internal("license service is not configured")
		}
		if err := svc.Refresh(ctx); err != nil {
			return nil, apperr.Internal("刷新授权失败").WithCause(err)
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), svc.Status(ctx)), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "license.clients.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/system/license/clients",
		Summary:     "List registered desktop and mobile clients",
		Tags:        []string{"system", "license"},
		Security:    secured,
		Middlewares: view,
	}, func(ctx context.Context, in *ListClientsRequest) (*httpx.Item[ClientList], error) {
		if svc == nil {
			return nil, apperr.Internal("license service is not configured")
		}
		list, err := svc.ListClients(ctx, in.Status, in.Type)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), list), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "license.client.approve",
		Method:      http.MethodPost,
		Path:        "/api/v1/system/license/clients/{id}/approve",
		Summary:     "Approve a pending client",
		Tags:        []string{"system", "license"},
		Security:    secured,
		Middlewares: manage,
	}, func(ctx context.Context, in *ClientActionRequest) (*httpx.Item[ClientDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("license service is not configured")
		}
		id, err := parseClientRowID(in.ID)
		if err != nil {
			return nil, err
		}
		client, err := svc.ApproveClient(ctx, id, currentUserID(ctx))
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), client.DTO()), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "license.client.block",
		Method:      http.MethodPost,
		Path:        "/api/v1/system/license/clients/{id}/block",
		Summary:     "Revoke a client (kept as a blacklist entry)",
		Tags:        []string{"system", "license"},
		Security:    secured,
		Middlewares: manage,
	}, func(ctx context.Context, in *ClientActionRequest) (*httpx.Item[ClientDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("license service is not configured")
		}
		id, err := parseClientRowID(in.ID)
		if err != nil {
			return nil, err
		}
		client, err := svc.BlockClient(ctx, id, currentUserID(ctx))
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), client.DTO()), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "license.client.delete",
		Method:      http.MethodDelete,
		Path:        "/api/v1/system/license/clients/{id}",
		Summary:     "Remove a client (alias for block)",
		Tags:        []string{"system", "license"},
		Security:    secured,
		Middlewares: manage,
	}, func(ctx context.Context, in *ClientActionRequest) (*httpx.Item[ClientDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("license service is not configured")
		}
		id, err := parseClientRowID(in.ID)
		if err != nil {
			return nil, err
		}
		client, err := svc.BlockClient(ctx, id, currentUserID(ctx))
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), client.DTO()), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "license.client.restore",
		Method:      http.MethodPost,
		Path:        "/api/v1/system/license/clients/{id}/restore",
		Summary:     "Restore a revoked client to the pending queue",
		Tags:        []string{"system", "license"},
		Security:    secured,
		Middlewares: manage,
	}, func(ctx context.Context, in *ClientActionRequest) (*httpx.Item[ClientDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("license service is not configured")
		}
		id, err := parseClientRowID(in.ID)
		if err != nil {
			return nil, err
		}
		client, err := svc.RestoreClient(ctx, id)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), client.DTO()), nil
	})
}

func parseClientRowID(raw string) (int64, error) {
	value := strings.TrimSpace(raw)
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id <= 0 {
		return 0, apperr.Validation("客户端 id 不正确")
	}
	return id, nil
}

func currentUserID(ctx context.Context) int64 {
	if auth := authx.FromContext(ctx); auth != nil {
		return auth.UserID
	}
	return 0
}
