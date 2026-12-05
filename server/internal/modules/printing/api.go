package printing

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

// Permission codes used by this module (also seeded in meta.Catalog).
const (
	PermTemplateView = "printing.template.view"
	PermTemplateEdit = "printing.template.edit"
	PermPrintExecute = "printing.print.execute"
	PermJobManage    = "printing.job.manage"
)

type templateListRequest struct {
	DocType string `query:"doc_type"`
}

type templateIDRequest struct {
	ID string `path:"id" required:"true"`
}

type createTemplateRequest struct {
	Body TemplateInput
}

type updateTemplateRequest struct {
	ID   string `path:"id" required:"true"`
	Body TemplateUpdate
}

type previewTemplateRequest struct {
	ID   string `path:"id" required:"true"`
	Body struct {
		DocID  string `json:"doc_id,omitempty"`
		Format string `json:"format,omitempty" doc:"html (default) or pdf"`
	}
}

type termsListRequest struct {
	IncludeDisabled bool `query:"include_disabled"`
}

type termsIDRequest struct {
	ID string `path:"id" required:"true"`
}

type createTermsRequest struct {
	Body TermsInput
}

type updateTermsRequest struct {
	ID   string `path:"id" required:"true"`
	Body TermsUpdate
}

type bindingListRequest struct {
	DocType string `query:"doc_type"`
}

type bindingIDRequest struct {
	ID string `path:"id" required:"true"`
}

type createBindingRequest struct {
	Body BindingInput
}

type updateBindingRequest struct {
	ID   string `path:"id" required:"true"`
	Body BindingInput
}

type renderRequest struct {
	Body struct {
		DocType       string `json:"doc_type" required:"true"`
		DocID         string `json:"doc_id" required:"true"`
		TemplateID    string `json:"template_id,omitempty"`
		Copies        int    `json:"copies,omitempty" doc:"1-99, default 1"`
		Force         bool   `json:"force,omitempty" doc:"bypass the renderer cache"`
		TriggerSource string `json:"trigger_source,omitempty" doc:"DESKTOP, MOBILE, SERVER, API or BATCH"`
	}
	UserAgent string `header:"User-Agent"`
	DeviceID  string `header:"X-Device-Id"`
}

type labelRenderRequest struct {
	Body struct {
		Scene      string   `json:"scene" required:"true" doc:"SALES_DELIVERY / PURCHASE_RECEIPT / PRODUCT"`
		DocumentID string   `json:"document_id,omitempty"`
		ProductIDs []string `json:"product_ids,omitempty"`
		Copies     int      `json:"copies,omitempty" doc:"1-20, default 1"`
	}
	UserAgent string `header:"User-Agent"`
	DeviceID  string `header:"X-Device-Id"`
}

type printLogsRequest struct {
	DocType  string `query:"doc_type"`
	DocID    string `query:"doc_id"`
	Page     string `query:"page"`
	PageSize string `query:"page_size"`
}

type printLogIDRequest struct {
	ID string `path:"id" required:"true"`
}

// Register mounts the printing endpoints. Handlers tolerate a nil service so
// OpenAPI generation and the M0 test app still build without a database.
func Register(api huma.API, svc *Service) {
	huma.Register(api, huma.Operation{
		OperationID: "print.templates.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/print/templates",
		Summary:     "List print templates",
		Tags:        []string{"printing"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *templateListRequest) (*httpx.List[TemplateDTO], error) {
		if err := ensureService(svc); err != nil {
			return nil, err
		}
		caps, tenantID, err := callerIdentity(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(caps, PermTemplateView); err != nil {
			return nil, err
		}
		out, err := svc.ListTemplates(ctx, tenantID, in.DocType)
		if err != nil {
			return nil, err
		}
		return httpx.NewList(httpx.TraceFrom(ctx), out, httpx.DefaultPagination(), int64(len(out))), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "print.templates.create",
		Method:      http.MethodPost,
		Path:        "/api/v1/print/templates",
		Summary:     "Create a print template",
		Tags:        []string{"printing"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *createTemplateRequest) (*httpx.Item[TemplateDTO], error) {
		if err := ensureService(svc); err != nil {
			return nil, err
		}
		caps, tenantID, err := callerIdentity(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(caps, PermTemplateEdit); err != nil {
			return nil, err
		}
		out, err := svc.CreateTemplate(ctx, actor(ctx, tenantID, "", ""), in.Body)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "print.templates.get",
		Method:      http.MethodGet,
		Path:        "/api/v1/print/templates/{id}",
		Summary:     "Get a print template",
		Tags:        []string{"printing"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *templateIDRequest) (*httpx.Item[TemplateDTO], error) {
		if err := ensureService(svc); err != nil {
			return nil, err
		}
		caps, tenantID, err := callerIdentity(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(caps, PermTemplateView); err != nil {
			return nil, err
		}
		id, err := parseID(in.ID, "id")
		if err != nil {
			return nil, err
		}
		out, err := svc.GetTemplate(ctx, tenantID, id)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "print.templates.update",
		Method:      http.MethodPut,
		Path:        "/api/v1/print/templates/{id}",
		Summary:     "Update a print template (writes a new version)",
		Tags:        []string{"printing"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *updateTemplateRequest) (*httpx.Item[TemplateDTO], error) {
		if err := ensureService(svc); err != nil {
			return nil, err
		}
		caps, tenantID, err := callerIdentity(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(caps, PermTemplateEdit); err != nil {
			return nil, err
		}
		id, err := parseID(in.ID, "id")
		if err != nil {
			return nil, err
		}
		out, err := svc.UpdateTemplate(ctx, actor(ctx, tenantID, "", ""), id, in.Body)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "print.templates.delete",
		Method:      http.MethodDelete,
		Path:        "/api/v1/print/templates/{id}",
		Summary:     "Soft-delete a print template",
		Tags:        []string{"printing"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *templateIDRequest) (*httpx.Item[httpx.Empty], error) {
		if err := ensureService(svc); err != nil {
			return nil, err
		}
		caps, tenantID, err := callerIdentity(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(caps, PermTemplateEdit); err != nil {
			return nil, err
		}
		id, err := parseID(in.ID, "id")
		if err != nil {
			return nil, err
		}
		if err := svc.DeleteTemplate(ctx, actor(ctx, tenantID, "", ""), tenantID, id); err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), httpx.Empty{OK: true}), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "print.templates.preview",
		Method:      http.MethodPost,
		Path:        "/api/v1/print/templates/{id}/preview",
		Summary:     "Preview a template with sample or current document data",
		Tags:        []string{"printing"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *previewTemplateRequest) (*httpx.Item[PreviewDTO], error) {
		if err := ensureService(svc); err != nil {
			return nil, err
		}
		caps, tenantID, err := callerIdentity(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(caps, PermTemplateView); err != nil {
			return nil, err
		}
		id, err := parseID(in.ID, "id")
		if err != nil {
			return nil, err
		}
		var docID int64
		if strings.TrimSpace(in.Body.DocID) != "" {
			docID, err = parseID(in.Body.DocID, "doc_id")
			if err != nil {
				return nil, err
			}
		}
		out, err := svc.Preview(ctx, tenantID, caps, id, docID, in.Body.Format)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "print.terms.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/print/terms",
		Summary:     "List clause library entries",
		Tags:        []string{"printing"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *termsListRequest) (*httpx.List[TermsDTO], error) {
		if err := ensureService(svc); err != nil {
			return nil, err
		}
		caps, tenantID, err := callerIdentity(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(caps, PermTemplateView); err != nil {
			return nil, err
		}
		out, err := svc.ListTerms(ctx, tenantID, in.IncludeDisabled)
		if err != nil {
			return nil, err
		}
		return httpx.NewList(httpx.TraceFrom(ctx), out, httpx.DefaultPagination(), int64(len(out))), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "print.terms.create",
		Method:      http.MethodPost,
		Path:        "/api/v1/print/terms",
		Summary:     "Create a clause library entry",
		Tags:        []string{"printing"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *createTermsRequest) (*httpx.Item[TermsDTO], error) {
		if err := ensureService(svc); err != nil {
			return nil, err
		}
		caps, tenantID, err := callerIdentity(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(caps, PermTemplateEdit); err != nil {
			return nil, err
		}
		out, err := svc.CreateTerms(ctx, actor(ctx, tenantID, "", ""), in.Body)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "print.terms.get",
		Method:      http.MethodGet,
		Path:        "/api/v1/print/terms/{id}",
		Summary:     "Get a clause library entry",
		Tags:        []string{"printing"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *termsIDRequest) (*httpx.Item[TermsDTO], error) {
		if err := ensureService(svc); err != nil {
			return nil, err
		}
		caps, tenantID, err := callerIdentity(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(caps, PermTemplateView); err != nil {
			return nil, err
		}
		id, err := parseID(in.ID, "id")
		if err != nil {
			return nil, err
		}
		out, err := svc.GetTerms(ctx, tenantID, id)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "print.terms.update",
		Method:      http.MethodPut,
		Path:        "/api/v1/print/terms/{id}",
		Summary:     "Update a clause library entry",
		Tags:        []string{"printing"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *updateTermsRequest) (*httpx.Item[TermsDTO], error) {
		if err := ensureService(svc); err != nil {
			return nil, err
		}
		caps, tenantID, err := callerIdentity(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(caps, PermTemplateEdit); err != nil {
			return nil, err
		}
		id, err := parseID(in.ID, "id")
		if err != nil {
			return nil, err
		}
		out, err := svc.UpdateTerms(ctx, actor(ctx, tenantID, "", ""), id, in.Body)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "print.terms.delete",
		Method:      http.MethodDelete,
		Path:        "/api/v1/print/terms/{id}",
		Summary:     "Soft-delete a clause library entry",
		Tags:        []string{"printing"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *termsIDRequest) (*httpx.Item[httpx.Empty], error) {
		if err := ensureService(svc); err != nil {
			return nil, err
		}
		caps, tenantID, err := callerIdentity(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(caps, PermTemplateEdit); err != nil {
			return nil, err
		}
		id, err := parseID(in.ID, "id")
		if err != nil {
			return nil, err
		}
		if err := svc.DeleteTerms(ctx, actor(ctx, tenantID, "", ""), tenantID, id); err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), httpx.Empty{OK: true}), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "print.bindings.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/print/bindings",
		Summary:     "List print template bindings",
		Tags:        []string{"printing"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *bindingListRequest) (*httpx.List[BindingDTO], error) {
		if err := ensureService(svc); err != nil {
			return nil, err
		}
		caps, tenantID, err := callerIdentity(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(caps, PermTemplateView); err != nil {
			return nil, err
		}
		out, err := svc.ListBindings(ctx, tenantID, in.DocType)
		if err != nil {
			return nil, err
		}
		return httpx.NewList(httpx.TraceFrom(ctx), out, httpx.DefaultPagination(), int64(len(out))), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "print.bindings.create",
		Method:      http.MethodPost,
		Path:        "/api/v1/print/bindings",
		Summary:     "Create a template binding",
		Tags:        []string{"printing"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *createBindingRequest) (*httpx.Item[BindingDTO], error) {
		if err := ensureService(svc); err != nil {
			return nil, err
		}
		caps, tenantID, err := callerIdentity(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(caps, PermTemplateEdit); err != nil {
			return nil, err
		}
		out, err := svc.CreateBinding(ctx, actor(ctx, tenantID, "", ""), in.Body)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "print.bindings.update",
		Method:      http.MethodPut,
		Path:        "/api/v1/print/bindings/{id}",
		Summary:     "Update a template binding",
		Tags:        []string{"printing"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *updateBindingRequest) (*httpx.Item[BindingDTO], error) {
		if err := ensureService(svc); err != nil {
			return nil, err
		}
		caps, tenantID, err := callerIdentity(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(caps, PermTemplateEdit); err != nil {
			return nil, err
		}
		id, err := parseID(in.ID, "id")
		if err != nil {
			return nil, err
		}
		out, err := svc.UpdateBinding(ctx, actor(ctx, tenantID, "", ""), id, in.Body)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "print.bindings.delete",
		Method:      http.MethodDelete,
		Path:        "/api/v1/print/bindings/{id}",
		Summary:     "Delete a template binding",
		Tags:        []string{"printing"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *bindingIDRequest) (*httpx.Item[httpx.Empty], error) {
		if err := ensureService(svc); err != nil {
			return nil, err
		}
		caps, tenantID, err := callerIdentity(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(caps, PermTemplateEdit); err != nil {
			return nil, err
		}
		id, err := parseID(in.ID, "id")
		if err != nil {
			return nil, err
		}
		if err := svc.DeleteBindingAs(ctx, actor(ctx, tenantID, "", ""), tenantID, id); err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), httpx.Empty{OK: true}), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "print.render",
		Method:      http.MethodPost,
		Path:        "/api/v1/print/render",
		Summary:     "Render a document to PDF",
		Tags:        []string{"printing"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *renderRequest) (*httpx.Item[RenderDTO], error) {
		if err := ensureService(svc); err != nil {
			return nil, err
		}
		caps, tenantID, err := callerIdentity(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(caps, PermPrintExecute); err != nil {
			return nil, err
		}
		device := strings.TrimSpace(in.DeviceID)
		if device == "" {
			device = strings.TrimSpace(in.UserAgent)
		}
		out, err := svc.Render(ctx, tenantID, caps, actor(ctx, tenantID, "", device), RenderInput{
			DocType: in.Body.DocType, DocID: in.Body.DocID,
			TemplateID: in.Body.TemplateID, Copies: in.Body.Copies, Device: device,
			Force: in.Body.Force, TriggerSource: in.Body.TriggerSource,
		})
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "print.labels.render",
		Method:      http.MethodPost,
		Path:        "/api/v1/print/labels/render",
		Summary:     "Render 40×30 mm product labels to PDF",
		Tags:        []string{"printing"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *labelRenderRequest) (*httpx.Item[LabelRenderDTO], error) {
		if err := ensureService(svc); err != nil {
			return nil, err
		}
		caps, tenantID, err := callerIdentity(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(caps, PermPrintExecute); err != nil {
			return nil, err
		}
		device := strings.TrimSpace(in.DeviceID)
		if device == "" {
			device = strings.TrimSpace(in.UserAgent)
		}
		out, err := svc.RenderLabels(ctx, tenantID, caps, actor(ctx, tenantID, "", device), LabelRenderInput{
			Scene:      in.Body.Scene,
			DocumentID: in.Body.DocumentID,
			ProductIDs: in.Body.ProductIDs,
			Copies:     in.Body.Copies,
			Device:     device,
		})
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "print.logs.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/print/logs",
		Summary:     "List print logs",
		Tags:        []string{"printing"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *printLogsRequest) (*httpx.List[LogDTO], error) {
		if err := ensureService(svc); err != nil {
			return nil, err
		}
		caps, tenantID, err := callerIdentity(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(caps, PermTemplateView); err != nil {
			return nil, err
		}
		page, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		userID := int64(0)
		if !caps.Has(PermJobManage) && !caps.Has("system.role.manage") {
			userID = caps.UserID
		}
		out, total, err := svc.ListLogs(ctx, tenantID, userID, in.DocType, in.DocID, in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		return httpx.NewList(httpx.TraceFrom(ctx), out, page, total), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "print.logs.file",
		Method:      http.MethodGet,
		Path:        "/api/v1/print/logs/{id}/file",
		Summary:     "Download an archived print PDF",
		Tags:        []string{"printing"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *printLogIDRequest) (*httpx.Item[RenderDTO], error) {
		if err := ensureService(svc); err != nil {
			return nil, err
		}
		caps, tenantID, err := callerIdentity(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseID(in.ID, "id")
		if err != nil {
			return nil, err
		}
		out, err := svc.LogFile(ctx, tenantID, caps, id)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	registerBatchRender(api, svc)
}

func ensureService(svc *Service) error {
	if svc == nil {
		return apperr.Internal("printing service is not configured")
	}
	return nil
}

func callerIdentity(ctx context.Context) (*authx.Capabilities, int64, error) {
	ac := authx.FromContext(ctx)
	if ac == nil {
		return nil, 0, apperr.Unauthorized("authentication required")
	}
	return ac.Capabilities, ac.TenantID, nil
}

func requirePerm(caps *authx.Capabilities, code string) error {
	if caps == nil || !caps.Has(code) {
		return apperr.Forbidden("missing permission: " + code)
	}
	return nil
}

func actor(ctx context.Context, tenantID int64, ip, device string) audit.Actor {
	ac := authx.FromContext(ctx)
	userID := int64(0)
	if ac != nil {
		userID = ac.UserID
	}
	if len(device) > 128 {
		device = device[:128]
	}
	return audit.Actor{
		TenantID: tenantID, UserID: userID, IP: ip, UserAgent: device,
		TraceID: httpx.TraceFrom(ctx),
	}
}

type batchRenderRequest struct {
	Body struct {
		DocType       string   `json:"doc_type" required:"true"`
		DocIDs        []string `json:"doc_ids" required:"true" doc:"1-50 document ids, merged in order"`
		TemplateID    string   `json:"template_id,omitempty" doc:"Optional template applied to every document"`
		Copies        int      `json:"copies,omitempty" doc:"1-99 copies of each document, default 1"`
		Force         bool     `json:"force,omitempty" doc:"bypass the renderer cache for every document"`
		TriggerSource string   `json:"trigger_source,omitempty" doc:"DESKTOP, MOBILE, SERVER, API or BATCH"`
	}
	UserAgent string `header:"User-Agent"`
	DeviceID  string `header:"X-Device-Id"`
}

func registerBatchRender(api huma.API, svc *Service) {
	huma.Register(api, huma.Operation{
		OperationID: "print.render_batch",
		Method:      http.MethodPost,
		Path:        "/api/v1/print/render-batch",
		Summary:     "Render multiple documents into one PDF",
		Tags:        []string{"printing"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *batchRenderRequest) (*httpx.Item[BatchRenderDTO], error) {
		if err := ensureService(svc); err != nil {
			return nil, err
		}
		caps, tenantID, err := callerIdentity(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(caps, PermPrintExecute); err != nil {
			return nil, err
		}
		device := strings.TrimSpace(in.DeviceID)
		if device == "" {
			device = strings.TrimSpace(in.UserAgent)
		}
		out, err := svc.RenderBatch(ctx, tenantID, caps, actor(ctx, tenantID, "", device), BatchRenderInput{
			DocType: in.Body.DocType, DocIDs: in.Body.DocIDs,
			TemplateID: in.Body.TemplateID, Copies: in.Body.Copies, Device: device,
			Force: in.Body.Force, TriggerSource: in.Body.TriggerSource,
		})
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})
}
