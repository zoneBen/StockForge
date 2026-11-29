package company

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/httpx"
)

var secured = []map[string][]string{{"bearerAuth": {}}}

type createAssetRequest struct {
	Body struct {
		Code      string `json:"code" required:"true" doc:"Lowercase code used by templates (letters, digits, underscore)"`
		Name      string `json:"name" required:"true" doc:"Display name (<=64 chars)"`
		FileID    string `json:"file_id" required:"true" doc:"Uploaded image file id"`
		SortOrder int    `json:"sort_order,omitempty" doc:"Display order (default 0)"`
	}
}

type assetIDRequest struct {
	ID string `path:"id" required:"true"`
}

type updateAssetRequest struct {
	ID   string `path:"id" required:"true"`
	Body struct {
		Name      string `json:"name" required:"true" doc:"Display name (<=64 chars)"`
		FileID    string `json:"file_id,omitempty" doc:"Replacement uploaded image file id (empty keeps current)"`
		SortOrder *int   `json:"sort_order,omitempty" doc:"Display order (omitted keeps current)"`
	}
}

type updateCompanyRequest struct {
	Body struct {
		Name        string `json:"name" required:"true" doc:"Company name (<=128 chars)"`
		ShortName   string `json:"short_name,omitempty" doc:"Short name (<=64 chars)"`
		LogoFileID  string `json:"logo_file_id,omitempty" doc:"Uploaded logo image file id (empty clears)"`
		SealFileID  string `json:"seal_file_id,omitempty" doc:"Uploaded seal image file id (empty clears)"`
		Address     string `json:"address,omitempty" doc:"Address (<=255 chars)"`
		Phone       string `json:"phone,omitempty" doc:"Phone (<=32 chars)"`
		Email       string `json:"email,omitempty" doc:"Email (<=128 chars)"`
		TaxNo       string `json:"tax_no,omitempty" doc:"Tax number (<=64 chars)"`
		BankName    string `json:"bank_name,omitempty" doc:"Bank name (<=128 chars)"`
		BankAccount string `json:"bank_account,omitempty" doc:"Bank account (<=64 chars)"`
		Website     string `json:"website,omitempty" doc:"Website (<=128 chars)"`
	}
}

// Register mounts company-profile endpoints. A nil service still registers
// routes so OpenAPI generation works without a database.
func Register(api huma.API, svc *Service) {
	huma.Register(api, huma.Operation{
		OperationID: "system.company.get",
		Method:      http.MethodGet,
		Path:        "/api/v1/company",
		Summary:     "Get the tenant company profile",
		Tags:        []string{"system"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.company.view")},
	}, func(ctx context.Context, _ *struct{}) (*httpx.Item[CompanyProfileDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("company service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.Get(ctx, tenantID)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "system.company.update",
		Method:      http.MethodPut,
		Path:        "/api/v1/company",
		Summary:     "Update the tenant company profile",
		Tags:        []string{"system"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.company.manage")},
	}, func(ctx context.Context, in *updateCompanyRequest) (*httpx.Item[CompanyProfileDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("company service is not configured")
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.Update(ctx, actor, CompanyProfileInput{
			Name:        in.Body.Name,
			ShortName:   in.Body.ShortName,
			LogoFileID:  in.Body.LogoFileID,
			SealFileID:  in.Body.SealFileID,
			Address:     in.Body.Address,
			Phone:       in.Body.Phone,
			Email:       in.Body.Email,
			TaxNo:       in.Body.TaxNo,
			BankName:    in.Body.BankName,
			BankAccount: in.Body.BankAccount,
			Website:     in.Body.Website,
		})
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "system.company.assets.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/company/assets",
		Summary:     "List named company images for print templates",
		Tags:        []string{"system"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequireAnyPerm("system.company.view", "printing.template.view")},
	}, func(ctx context.Context, _ *struct{}) (*httpx.List[CompanyAssetDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("company service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.ListAssets(ctx, tenantID)
		if err != nil {
			return nil, err
		}
		return httpx.NewList(httpx.TraceFrom(ctx), out, httpx.DefaultPagination(), int64(len(out))), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "system.company.assets.create",
		Method:      http.MethodPost,
		Path:        "/api/v1/company/assets",
		Summary:     "Create a named company image",
		Tags:        []string{"system"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.company.manage")},
	}, func(ctx context.Context, in *createAssetRequest) (*httpx.Item[CompanyAssetDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("company service is not configured")
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.CreateAsset(ctx, actor, CompanyAssetInput{
			Code:      in.Body.Code,
			Name:      in.Body.Name,
			FileID:    in.Body.FileID,
			SortOrder: in.Body.SortOrder,
		})
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "system.company.assets.update",
		Method:      http.MethodPut,
		Path:        "/api/v1/company/assets/{id}",
		Summary:     "Update a named company image",
		Tags:        []string{"system"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.company.manage")},
	}, func(ctx context.Context, in *updateAssetRequest) (*httpx.Item[CompanyAssetDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("company service is not configured")
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		out, err := svc.UpdateAsset(ctx, actor, id, CompanyAssetUpdate{
			Name:      in.Body.Name,
			FileID:    in.Body.FileID,
			SortOrder: in.Body.SortOrder,
		})
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "system.company.assets.delete",
		Method:      http.MethodDelete,
		Path:        "/api/v1/company/assets/{id}",
		Summary:     "Soft-delete a named company image",
		Tags:        []string{"system"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.company.manage")},
	}, func(ctx context.Context, in *assetIDRequest) (*httpx.Item[httpx.Empty], error) {
		if svc == nil {
			return nil, apperr.Internal("company service is not configured")
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		if err := svc.DeleteAsset(ctx, actor, id); err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), httpx.Empty{OK: true}), nil
	})
}

func parseID(raw string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, apperr.Validation("id must be a positive integer string")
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

func actorFrom(ctx context.Context) (audit.Actor, error) {
	ac := authx.FromContext(ctx)
	if ac == nil {
		return audit.Actor{}, apperr.Unauthorized("authentication required")
	}
	return audit.Actor{TenantID: ac.TenantID, UserID: ac.UserID, TraceID: httpx.TraceFrom(ctx)}, nil
}
