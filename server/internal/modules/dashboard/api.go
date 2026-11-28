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
