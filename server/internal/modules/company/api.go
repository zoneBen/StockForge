package company

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/httpx"
)

var secured = []map[string][]string{{"bearerAuth": {}}}

type updateCompanyRequest struct {
	Body struct {
		Name        string `json:"name" required:"true" doc:"Company name (<=128 chars)"`
		ShortName   string `json:"short_name,omitempty" doc:"Short name (<=64 chars)"`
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
