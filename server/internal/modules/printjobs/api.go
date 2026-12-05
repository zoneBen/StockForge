package printjobs

import (
	"context"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/httpx"
)

var secured = []map[string][]string{{"bearerAuth": {}}}

// Permissions.
const (
	PermPrintExecute = "printing.print.execute"
	PermJobManage    = "printing.job.manage"
)

type createJobRequest struct {
	Body struct {
		DocType    string   `json:"doc_type" required:"true"`
		DocID      string   `json:"doc_id" required:"true"`
		TemplateID string   `json:"template_id,omitempty"`
		Copies     int      `json:"copies,omitempty" doc:"1-99, default 1"`
		Printer    string   `json:"printer_name,omitempty" doc:"Optional printer name understood by the dispatch command"`
		PaperName  *string  `json:"paper_name,omitempty" doc:"Optional Windows printer form; omit to inherit the template paper, send an empty string to auto-match"`
		ProductIDs []string `json:"product_ids,omitempty" doc:"Label jobs only: products to label; omit for every document line"`
	}
	UserAgent string `header:"User-Agent"`
	DeviceID  string `header:"X-Device-Id"`
}

type jobIDRequest struct {
	ID string `path:"id" required:"true"`
}

type jobListRequest struct {
	Status string `query:"status"`
	Limit  string `query:"limit"`
}

type printerListRequest struct{}

type paperListRequest struct {
	Printer string `query:"printer" doc:"Optional printer name; forms are read from the Windows Forms registry"`
}

// Register mounts print job endpoints.
func Register(api huma.API, svc *Service) {
	huma.Register(api, huma.Operation{
		OperationID: "print.jobs.create", Method: http.MethodPost, Path: "/api/v1/print/jobs",
		Summary: "Queue a server-side print job", Tags: []string{"printing"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *createJobRequest) (*httpx.Item[JobDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("print job service is not configured")
		}
		caps, tenantID, err := caller(ctx)
		if err != nil {
			return nil, err
		}
		if !caps.Has(PermPrintExecute) {
			return nil, apperr.Forbidden("missing permission: " + PermPrintExecute)
		}
		device := strings.TrimSpace(in.DeviceID)
		if device == "" {
			device = strings.TrimSpace(in.UserAgent)
		}
		job, err := svc.Enqueue(ctx, tenantID, caps, audit.Actor{
			TenantID: tenantID, UserID: caps.UserID, TraceID: httpx.TraceFrom(ctx),
		}, CreateInput{
			DocType: in.Body.DocType, DocID: in.Body.DocID,
			TemplateID: in.Body.TemplateID, Copies: in.Body.Copies,
			Printer: in.Body.Printer, Paper: in.Body.PaperName, Device: device,
			ProductIDs: in.Body.ProductIDs,
		})
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *job), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "print.jobs.get", Method: http.MethodGet, Path: "/api/v1/print/jobs/{id}",
		Summary: "Get a print job", Tags: []string{"printing"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *jobIDRequest) (*httpx.Item[JobDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("print job service is not configured")
		}
		caps, tenantID, err := caller(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseID(in.ID, "id")
		if err != nil {
			return nil, err
		}
		job, err := svc.Get(ctx, tenantID, caps, id)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *job), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "print.jobs.list", Method: http.MethodGet, Path: "/api/v1/print/jobs",
		Summary: "List print jobs", Tags: []string{"printing"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *jobListRequest) (*httpx.List[JobDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("print job service is not configured")
		}
		caps, tenantID, err := caller(ctx)
		if err != nil {
			return nil, err
		}
		limit, err := parseLimit(in.Limit)
		if err != nil {
			return nil, err
		}
		jobs, err := svc.List(ctx, tenantID, caps, in.Status, limit)
		if err != nil {
			return nil, err
		}
		return httpx.NewList(httpx.TraceFrom(ctx), jobs, httpx.DefaultPagination(), int64(len(jobs))), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "print.printers.list", Method: http.MethodGet, Path: "/api/v1/print/printers",
		Summary: "List printers available to the server print queue", Tags: []string{"printing"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, _ *printerListRequest) (*httpx.List[PrinterDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("print job service is not configured")
		}
		caps, _, err := caller(ctx)
		if err != nil {
			return nil, err
		}
		if !caps.Has(PermPrintExecute) {
			return nil, apperr.Forbidden("missing permission: " + PermPrintExecute)
		}
		printers, err := svc.ListPrinters(ctx)
		if err != nil {
			return nil, err
		}
		return httpx.NewList(httpx.TraceFrom(ctx), printers, httpx.DefaultPagination(), int64(len(printers))), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "print.papers.list", Method: http.MethodGet, Path: "/api/v1/print/papers",
		Summary: "List Windows printer forms available on the server host", Tags: []string{"printing"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *paperListRequest) (*httpx.List[PaperFormDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("print job service is not configured")
		}
		caps, _, err := caller(ctx)
		if err != nil {
			return nil, err
		}
		// Template editors need the list to pick a default paper even when
		// they do not have permission to run prints.
		if !caps.Has(PermPrintExecute) &&
			!caps.Has("printing.template.view") && !caps.Has("printing.template.edit") {
			return nil, apperr.Forbidden("missing permission: " + PermPrintExecute)
		}
		papers, err := svc.ListPaperForms(ctx, in.Printer)
		if err != nil {
			return nil, err
		}
		return httpx.NewList(httpx.TraceFrom(ctx), papers, httpx.DefaultPagination(), int64(len(papers))), nil
	})
}

func caller(ctx context.Context) (*authx.Capabilities, int64, error) {
	ac := authx.FromContext(ctx)
	if ac == nil {
		return nil, 0, apperr.Unauthorized("authentication required")
	}
	return ac.Capabilities, ac.TenantID, nil
}

func parseLimit(raw string) (int, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 50, nil
	}
	value, err := parseID(trimmed, "limit")
	if err != nil || value > 200 {
		return 0, apperr.Validation("limit must be between 1 and 200")
	}
	return int(value), nil
}
