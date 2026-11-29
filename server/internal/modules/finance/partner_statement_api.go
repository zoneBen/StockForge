package finance

import (
	"context"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/httpx"
)

type partnerLedgerRequest struct {
	ID       string `path:"id" required:"true"`
	From     string `query:"from" doc:"YYYY-MM-DD inclusive; omitted means full history"`
	To       string `query:"to" doc:"YYYY-MM-DD inclusive; omitted means no upper bound"`
	Page     string `query:"page"`
	PageSize string `query:"page_size"`
}

type partnerStatementListRequest struct {
	PartnerID string `query:"partner_id"`
	Period    string `query:"period" doc:"YYYY-MM"`
	Status    string `query:"status" doc:"PENDING / APPROVED"`
	Page      string `query:"page"`
	PageSize  string `query:"page_size"`
}

type partnerStatementIDRequest struct {
	ID string `path:"id" required:"true"`
}

// registerPartnerStatements mounts the per-partner ledger and monthly
// statement endpoints.
func registerPartnerStatements(api huma.API, svc *Service) {
	huma.Register(api, huma.Operation{
		OperationID: "finance.partner.ledger",
		Method:      http.MethodGet,
		Path:        "/api/v1/finance/partners/{id}/ledger",
		Summary:     "Partner ledger with opening/closing balance and running rows",
		Tags:        []string{"finance"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequirePerm(PermARAPView)},
	}, func(ctx context.Context, in *partnerLedgerRequest) (*httpx.Item[PartnerLedgerDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("finance service is not configured")
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		page, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		from, to, err := parseDateRange(in.From, in.To)
		if err != nil {
			return nil, err
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		caps := authx.CapabilitiesFrom(ctx)
		out, total, err := svc.PartnerLedger(ctx, tenantID, caps, id, LedgerFilter{From: from, To: to}, page)
		if err != nil {
			return nil, err
		}
		body := httpx.Envelope[PartnerLedgerDTO]{
			Data: *out,
			Meta: httpx.Meta{
				TraceID: httpx.TraceFrom(ctx), Page: page.Page, PageSize: page.PageSize, Total: total,
			},
		}
		return &httpx.Item[PartnerLedgerDTO]{Body: body}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "finance.partner_statement.ensure",
		Method:      http.MethodPost,
		Path:        "/api/v1/finance/partner-statements/ensure",
		Summary:     "Generate missing monthly statements through the previous month",
		Tags:        []string{"finance"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequirePerm(PermARAPView)},
	}, func(ctx context.Context, _ *struct{}) (*httpx.Item[EnsurePartnerStatementsDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("finance service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		caps := authx.CapabilitiesFrom(ctx)
		out, err := svc.EnsurePartnerStatements(ctx, tenantID, caps)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "finance.partner_statement.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/finance/partner-statements",
		Summary:     "List monthly partner statements (data-scoped)",
		Tags:        []string{"finance"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequirePerm(PermARAPView)},
	}, func(ctx context.Context, in *partnerStatementListRequest) (*httpx.List[PartnerStatementSummaryDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("finance service is not configured")
		}
		filter, err := partnerStatementFilter(in)
		if err != nil {
			return nil, err
		}
		page, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		caps := authx.CapabilitiesFrom(ctx)
		out, total, err := svc.ListPartnerStatements(ctx, tenantID, caps, filter, page)
		if err != nil {
			return nil, err
		}
		return httpx.NewList(httpx.TraceFrom(ctx), out, page, total), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "finance.partner_statement.get",
		Method:      http.MethodGet,
		Path:        "/api/v1/finance/partner-statements/{id}",
		Summary:     "Get a monthly partner statement with its line snapshot",
		Tags:        []string{"finance"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequirePerm(PermARAPView)},
	}, func(ctx context.Context, in *partnerStatementIDRequest) (*httpx.Item[PartnerStatementDetailDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("finance service is not configured")
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		caps := authx.CapabilitiesFrom(ctx)
		out, err := svc.GetPartnerStatement(ctx, tenantID, caps, id)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "finance.partner_statement.approve",
		Method:      http.MethodPost,
		Path:        "/api/v1/finance/partner-statements/{id}/approve",
		Summary:     "Approve a pending monthly statement (lines stay immutable)",
		Tags:        []string{"finance"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequirePerm(PermPartnerStatementApprove)},
	}, func(ctx context.Context, in *partnerStatementIDRequest) (*httpx.Item[PartnerStatementDetailDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("finance service is not configured")
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		caps := authx.CapabilitiesFrom(ctx)
		out, err := svc.ApprovePartnerStatement(ctx, actor, caps, id)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})
}

func partnerStatementFilter(in *partnerStatementListRequest) (PartnerStatementFilter, error) {
	var f PartnerStatementFilter
	var err error
	if f.PartnerID, err = parseOptionalID(in.PartnerID); err != nil {
		return f, apperr.Validation("partner_id is invalid")
	}
	f.Period = strings.TrimSpace(in.Period)
	f.Status = strings.ToUpper(strings.TrimSpace(in.Status))
	return f, nil
}
