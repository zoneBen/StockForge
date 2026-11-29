package inventory

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/policy"
)

var secured = []map[string][]string{{"bearerAuth": {}}}

type stockListRequest struct {
	ProductID   string `query:"product_id"`
	WarehouseID string `query:"warehouse_id"`
	Q           string `query:"q"`
	Page        string `query:"page"`
	PageSize    string `query:"page_size"`
}

type ledgerListRequest struct {
	ProductID   string `query:"product_id"`
	WarehouseID string `query:"warehouse_id"`
	From        string `query:"from" doc:"Start date YYYY-MM-DD (inclusive)"`
	To          string `query:"to" doc:"End date YYYY-MM-DD (inclusive)"`
	DocType     string `query:"doc_type"`
	Direction   string `query:"direction" doc:"1 inbound only, -1 outbound only"`
	Q           string `query:"q"`
	Page        string `query:"page"`
	PageSize    string `query:"page_size"`
}

// Register mounts inventory query endpoints.
func Register(api huma.API, svc *Service) {
	proj := policy.New()

	huma.Register(api, huma.Operation{
		OperationID: "inventory.stock.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/inventory/stock",
		Summary:     "List stock balances (data-scoped, costs masked by policy)",
		Tags:        []string{"inventory"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("inventory.stock.view")},
	}, func(ctx context.Context, in *stockListRequest) (*httpx.List[httpx.Projected[StockDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("inventory service is not configured")
		}
		page, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		filter, err := stockFilter(in)
		if err != nil {
			return nil, err
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, total, err := svc.ListStock(ctx, tenantID, authx.CapabilitiesFrom(ctx), filter, page)
		if err != nil {
			return nil, err
		}
		caps := authx.CapabilitiesFrom(ctx)
		items := make([]httpx.Projected[StockDTO], 0, len(out))
		for _, item := range out {
			items = append(items, httpx.NewProjected[StockDTO](proj.Project(PolicyStock, item, caps)))
		}
		return httpx.NewList(httpx.TraceFrom(ctx), items, page, total), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "inventory.ledger.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/inventory/ledger",
		Summary:     "List inventory ledger rows (data-scoped, costs masked by policy)",
		Tags:        []string{"inventory"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("inventory.ledger.view")},
	}, func(ctx context.Context, in *ledgerListRequest) (*httpx.List[httpx.Projected[LedgerDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("inventory service is not configured")
		}
		page, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		filter, err := ledgerFilter(in)
		if err != nil {
			return nil, err
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, total, err := svc.ListLedger(ctx, tenantID, authx.CapabilitiesFrom(ctx), filter, page)
		if err != nil {
			return nil, err
		}
		caps := authx.CapabilitiesFrom(ctx)
		items := make([]httpx.Projected[LedgerDTO], 0, len(out))
		for _, item := range out {
			items = append(items, httpx.NewProjected[LedgerDTO](proj.Project(PolicyLedger, item, caps)))
		}
		return httpx.NewList(httpx.TraceFrom(ctx), items, page, total), nil
	})

	registerTrace(api, svc)
}

func stockFilter(in *stockListRequest) (StockFilter, error) {
	var f StockFilter
	var err error
	if strings.TrimSpace(in.ProductID) != "" {
		f.ProductID, err = parseID(in.ProductID)
		if err != nil {
			return f, apperr.Validation("product_id is invalid")
		}
	}
	if strings.TrimSpace(in.WarehouseID) != "" {
		f.WarehouseID, err = parseID(in.WarehouseID)
		if err != nil {
			return f, apperr.Validation("warehouse_id is invalid")
		}
	}
	f.Q = strings.TrimSpace(in.Q)
	return f, nil
}

func ledgerFilter(in *ledgerListRequest) (LedgerFilter, error) {
	var f LedgerFilter
	var err error
	if strings.TrimSpace(in.ProductID) != "" {
		f.ProductID, err = parseID(in.ProductID)
		if err != nil {
			return f, apperr.Validation("product_id is invalid")
		}
	}
	if strings.TrimSpace(in.WarehouseID) != "" {
		f.WarehouseID, err = parseID(in.WarehouseID)
		if err != nil {
			return f, apperr.Validation("warehouse_id is invalid")
		}
	}
	if strings.TrimSpace(in.From) != "" {
		from, err := parseDate(in.From)
		if err != nil {
			return f, apperr.Validation("from must be YYYY-MM-DD")
		}
		f.From = &from
	}
	if strings.TrimSpace(in.To) != "" {
		to, err := parseDate(in.To)
		if err != nil {
			return f, apperr.Validation("to must be YYYY-MM-DD")
		}
		end := to.Add(24 * time.Hour)
		f.To = &end
	}
	if f.From != nil && f.To != nil && !f.To.After(*f.From) {
		return f, apperr.Validation("to must be on or after from")
	}
	f.DocType = strings.ToUpper(strings.TrimSpace(in.DocType))
	if raw := strings.TrimSpace(in.Direction); raw != "" {
		switch raw {
		case "1":
			f.Direction = 1
		case "-1":
			f.Direction = -1
		default:
			return f, apperr.Validation("direction must be 1 or -1")
		}
	}
	f.Q = strings.TrimSpace(in.Q)
	return f, nil
}

func parseDate(raw string) (time.Time, error) {
	return time.ParseInLocation("2006-01-02", strings.TrimSpace(raw), time.UTC)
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
