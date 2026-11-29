package dashboard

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
)

var secured = []map[string][]string{{"bearerAuth": {}}}

type summaryRequest struct {
	From string `query:"from" doc:"Start date YYYY-MM-DD (default: first day of the current month)"`
	To   string `query:"to" doc:"End date YYYY-MM-DD (default: today)"`
}

type trendsRequest struct {
	Days string `query:"days" doc:"Number of days, 7-90 (default 14)"`
	To   string `query:"to" doc:"End date YYYY-MM-DD (default: today)"`
}

type documentListRequest struct {
	From      string `query:"from" doc:"Start date YYYY-MM-DD (default: first day of the current month)"`
	To        string `query:"to" doc:"End date YYYY-MM-DD (default: today)"`
	Page      string `query:"page"`
	PageSize  string `query:"page_size"`
	Q         string `query:"q" doc:"Matches document number or partner name"`
	PartnerID string `query:"partner_id"`
}

type receivableListRequest struct {
	Page     string `query:"page"`
	PageSize string `query:"page_size"`
	Q        string `query:"q" doc:"Matches document number or customer name"`
}

type stockAlertListRequest struct {
	Page        string `query:"page"`
	PageSize    string `query:"page_size"`
	Q           string `query:"q" doc:"Matches product code, name or spec"`
	WarehouseID string `query:"warehouse_id"`
}

type workOrderListRequest struct {
	Page     string `query:"page"`
	PageSize string `query:"page_size"`
	Q        string `query:"q" doc:"Matches work-order number, product code or name"`
}

// Register mounts the dashboard read endpoints.
func Register(api huma.API, svc *Service) {
	huma.Register(api, huma.Operation{
		OperationID: "dashboard.summary",
		Method:      http.MethodGet,
		Path:        "/api/v1/dashboard/summary",
		Summary:     "Period KPIs (sections are null without the matching permission)",
		Tags:        []string{"dashboard"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(PermView)},
	}, func(ctx context.Context, in *summaryRequest) (*httpx.Item[SummaryDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("dashboard service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		from, to, err := parseSummaryPeriod(in.From, in.To, svc.now())
		if err != nil {
			return nil, err
		}
		out, err := svc.Summary(ctx, tenantID, authx.CapabilitiesFrom(ctx), from, to)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "dashboard.trends",
		Method:      http.MethodGet,
		Path:        "/api/v1/dashboard/trends",
		Summary:     "Daily sales/retail/purchase trend series",
		Tags:        []string{"dashboard"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(PermView)},
	}, func(ctx context.Context, in *trendsRequest) (*httpx.Item[TrendsDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("dashboard service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		days, to, err := parseTrendsArgs(in.Days, in.To, svc.now())
		if err != nil {
			return nil, err
		}
		out, err := svc.Trends(ctx, tenantID, authx.CapabilitiesFrom(ctx), days, to)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "dashboard.todos",
		Method:      http.MethodGet,
		Path:        "/api/v1/dashboard/todos",
		Summary:     "Todo center categories (permission-gated)",
		Tags:        []string{"dashboard"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(PermView)},
	}, func(ctx context.Context, _ *struct{}) (*httpx.Item[TodosDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("dashboard service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.Todos(ctx, tenantID, authx.CapabilitiesFrom(ctx))
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "dashboard.sales_documents",
		Method:      http.MethodGet,
		Path:        "/api/v1/dashboard/sales-documents",
		Summary:     "Sales documents that make up the period sales KPI",
		Tags:        []string{"dashboard"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(PermSales)},
	}, func(ctx context.Context, in *documentListRequest) (*httpx.Item[DashboardDocumentPageDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("dashboard service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		page, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		from, to, err := parseSummaryPeriod(in.From, in.To, svc.now())
		if err != nil {
			return nil, err
		}
		partnerID, err := parseOptionalID(in.PartnerID, "partner_id")
		if err != nil {
			return nil, err
		}
		out, err := svc.SalesDocuments(ctx, tenantID, authx.CapabilitiesFrom(ctx), DocumentListFilter{
			From: from, To: to, PartnerID: partnerID, Q: strings.TrimSpace(in.Q),
		}, page)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "dashboard.purchase_documents",
		Method:      http.MethodGet,
		Path:        "/api/v1/dashboard/purchase-documents",
		Summary:     "Purchase documents that make up the period purchase KPI",
		Tags:        []string{"dashboard"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(PermPurchase)},
	}, func(ctx context.Context, in *documentListRequest) (*httpx.Item[DashboardDocumentPageDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("dashboard service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		page, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		from, to, err := parseSummaryPeriod(in.From, in.To, svc.now())
		if err != nil {
			return nil, err
		}
		partnerID, err := parseOptionalID(in.PartnerID, "partner_id")
		if err != nil {
			return nil, err
		}
		out, err := svc.PurchaseDocuments(ctx, tenantID, authx.CapabilitiesFrom(ctx), DocumentListFilter{
			From: from, To: to, PartnerID: partnerID, Q: strings.TrimSpace(in.Q),
		}, page)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "dashboard.receivables",
		Method:      http.MethodGet,
		Path:        "/api/v1/dashboard/receivables",
		Summary:     "Open receivable bills as of today",
		Tags:        []string{"dashboard"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(PermARAP)},
	}, func(ctx context.Context, in *receivableListRequest) (*httpx.Item[DashboardReceivablesPageDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("dashboard service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		page, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		out, err := svc.Receivables(ctx, tenantID, authx.CapabilitiesFrom(ctx),
			ReceivableFilter{Q: strings.TrimSpace(in.Q)}, page)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "dashboard.stock_alerts",
		Method:      http.MethodGet,
		Path:        "/api/v1/dashboard/stock-alerts",
		Summary:     "Products below their safe stock level",
		Tags:        []string{"dashboard"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(PermStock)},
	}, func(ctx context.Context, in *stockAlertListRequest) (*httpx.Item[DashboardStockAlertsPageDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("dashboard service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		page, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		warehouseID, err := parseOptionalID(in.WarehouseID, "warehouse_id")
		if err != nil {
			return nil, err
		}
		out, err := svc.StockAlerts(ctx, tenantID, authx.CapabilitiesFrom(ctx), StockAlertFilter{
			Q: strings.TrimSpace(in.Q), WarehouseID: warehouseID,
		}, page)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "dashboard.work_orders",
		Method:      http.MethodGet,
		Path:        "/api/v1/dashboard/work-orders",
		Summary:     "Open/in-progress work orders",
		Tags:        []string{"dashboard"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(PermWorkOrder)},
	}, func(ctx context.Context, in *workOrderListRequest) (*httpx.Item[DashboardWorkOrdersPageDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("dashboard service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		page, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		out, err := svc.WorkOrders(ctx, tenantID, authx.CapabilitiesFrom(ctx),
			WorkOrderFilter{Q: strings.TrimSpace(in.Q)}, page)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "dashboard.cash_accounts",
		Method:      http.MethodGet,
		Path:        "/api/v1/dashboard/cash-accounts",
		Summary:     "Enabled finance accounts with balances and payables",
		Tags:        []string{"dashboard"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm(PermAccounts)},
	}, func(ctx context.Context, _ *struct{}) (*httpx.Item[DashboardCashAccountsDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("dashboard service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.CashAccounts(ctx, tenantID, authx.CapabilitiesFrom(ctx))
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})
}

func parseSummaryPeriod(rawFrom, rawTo string, now time.Time) (time.Time, time.Time, error) {
	to, err := parseDateOr(rawTo, truncateDate(now))
	if err != nil {
		return time.Time{}, time.Time{}, apperr.Validation("to must be YYYY-MM-DD")
	}
	from, err := parseDateOr(rawFrom, time.Date(to.Year(), to.Month(), 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		return time.Time{}, time.Time{}, apperr.Validation("from must be YYYY-MM-DD")
	}
	if from.After(to) {
		return time.Time{}, time.Time{}, apperr.Validation("from must not be after to")
	}
	if to.Sub(from) > 366*24*time.Hour {
		return time.Time{}, time.Time{}, apperr.Validation("period must not exceed 366 days")
	}
	return from, to, nil
}

func parseTrendsArgs(rawDays, rawTo string, now time.Time) (int, time.Time, error) {
	to, err := parseDateOr(rawTo, truncateDate(now))
	if err != nil {
		return 0, time.Time{}, apperr.Validation("to must be YYYY-MM-DD")
	}
	days := 14
	if strings.TrimSpace(rawDays) != "" {
		n, err := strconv.Atoi(strings.TrimSpace(rawDays))
		if err != nil || n < 7 || n > 90 {
			return 0, time.Time{}, apperr.Validation("days must be between 7 and 90")
		}
		days = n
	}
	return days, to, nil
}

// parseOptionalID parses an optional positive id query parameter. An empty
// value means "no filter" and returns 0.
func parseOptionalID(raw, field string) (int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, apperr.Validation(field + " must be a positive integer")
	}
	return id, nil
}

func parseDateOr(raw string, fallback time.Time) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback, nil
	}
	t, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return time.Time{}, err
	}
	return t, nil
}

func tenantFrom(ctx context.Context) (int64, error) {
	ac := authx.FromContext(ctx)
	if ac == nil {
		return 0, apperr.Unauthorized("authentication required")
	}
	return ac.TenantID, nil
}
