package purchasing

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/policy"
)

var secured = []map[string][]string{{"bearerAuth": {}}}

type documentLineBody struct {
	ProductID string `json:"product_id" required:"true"`
	SKUID     string `json:"sku_id,omitempty"`
	UnitID    string `json:"unit_id,omitempty"`
	Quantity  string `json:"quantity" required:"true" doc:"Decimal string"`
	UnitPrice string `json:"unit_price,omitempty" doc:"Decimal string"`
	BatchNo   string `json:"batch_no,omitempty"`
	Remark    string `json:"remark,omitempty"`
}

type documentBody struct {
	DocType     string             `json:"doc_type" doc:"PURCHASE_RECEIPT"`
	DocDate     string             `json:"doc_date" required:"true" doc:"YYYY-MM-DD"`
	PartnerID   string             `json:"partner_id" required:"true"`
	WarehouseID string             `json:"warehouse_id" required:"true"`
	Remark      string             `json:"remark,omitempty"`
	Version     int                `json:"version,omitempty" doc:"Required on update"`
	Lines       []documentLineBody `json:"lines" required:"true"`
}

type createDocumentRequest struct{ Body documentBody }
type updateDocumentRequest struct {
	ID   string `path:"id" required:"true"`
	Body documentBody
}

type documentIDRequest struct {
	ID string `path:"id" required:"true"`
}

type documentListRequest struct {
	DocType     string `query:"doc_type"`
	Status      string `query:"status"`
	PartnerID   string `query:"partner_id"`
	WarehouseID string `query:"warehouse_id"`
	From        string `query:"from" doc:"YYYY-MM-DD (inclusive)"`
	To          string `query:"to" doc:"YYYY-MM-DD (inclusive)"`
	Q           string `query:"q"`
	Page        string `query:"page"`
	PageSize    string `query:"page_size"`
}

// Register mounts purchase receipt endpoints.
func Register(api huma.API, svc *Service) {
	proj := policy.New()

	huma.Register(api, huma.Operation{
		OperationID: "purchasing.purchase_receipt.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/documents",
		Summary:     "List documents",
		Tags:        []string{"purchasing"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("purchasing.purchase_receipt.view")},
	}, func(ctx context.Context, in *documentListRequest) (*httpx.List[httpx.Projected[DocumentSummaryDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("purchasing service is not configured")
		}
		page, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		filter, err := listFilter(in)
		if err != nil {
			return nil, err
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, total, err := svc.List(ctx, tenantID, authx.CapabilitiesFrom(ctx), filter, page)
		if err != nil {
			return nil, err
		}
		caps := authx.CapabilitiesFrom(ctx)
		items := make([]httpx.Projected[DocumentSummaryDTO], 0, len(out))
		for _, item := range out {
			items = append(items, httpx.NewProjected[DocumentSummaryDTO](proj.Project(PolicyResource, item, caps)))
		}
		return httpx.NewList(httpx.TraceFrom(ctx), items, page, total), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "purchasing.purchase_receipt.create",
		Method:      http.MethodPost,
		Path:        "/api/v1/documents",
		Summary:     "Create a document draft",
		Tags:        []string{"purchasing"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("purchasing.purchase_receipt.create")},
	}, func(ctx context.Context, in *createDocumentRequest) (*httpx.Item[httpx.Projected[DocumentDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("purchasing service is not configured")
		}
		input, err := documentInput(in.Body)
		if err != nil {
			return nil, err
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.Create(ctx, tenantID, authx.CapabilitiesFrom(ctx), actor, input)
		if err != nil {
			return nil, err
		}
		projected := proj.Project(PolicyResource, *out, authx.CapabilitiesFrom(ctx))
		return httpx.NewItem(httpx.TraceFrom(ctx), httpx.NewProjected[DocumentDTO](projected)), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "purchasing.purchase_receipt.get",
		Method:      http.MethodGet,
		Path:        "/api/v1/documents/{id}",
		Summary:     "Get a document",
		Tags:        []string{"purchasing"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("purchasing.purchase_receipt.view")},
	}, func(ctx context.Context, in *documentIDRequest) (*httpx.Item[httpx.Projected[DocumentDTO]], error) {
		return getDocument(ctx, svc, proj, in.ID)
	})

	huma.Register(api, huma.Operation{
		OperationID: "purchasing.purchase_receipt.update",
		Method:      http.MethodPut,
		Path:        "/api/v1/documents/{id}",
		Summary:     "Update a draft document",
		Tags:        []string{"purchasing"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("purchasing.purchase_receipt.edit")},
	}, func(ctx context.Context, in *updateDocumentRequest) (*httpx.Item[httpx.Projected[DocumentDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("purchasing service is not configured")
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		input, err := documentInput(in.Body)
		if err != nil {
			return nil, err
		}
		if in.Body.Version < 0 {
			return nil, apperr.Validation("version must be >= 0")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.Update(ctx, tenantID, authx.CapabilitiesFrom(ctx), actor, id, input)
		if err != nil {
			return nil, err
		}
		projected := proj.Project(PolicyResource, *out, authx.CapabilitiesFrom(ctx))
		return httpx.NewItem(httpx.TraceFrom(ctx), httpx.NewProjected[DocumentDTO](projected)), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "purchasing.purchase_receipt.submit",
		Method:      http.MethodPost,
		Path:        "/api/v1/documents/{id}/submit",
		Summary:     "Submit a draft document",
		Tags:        []string{"purchasing"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("purchasing.purchase_receipt.edit")},
	}, func(ctx context.Context, in *documentIDRequest) (*httpx.Item[httpx.Projected[DocumentDTO]], error) {
		return transitionDocument(ctx, svc, proj, in.ID, "submit")
	})

	huma.Register(api, huma.Operation{
		OperationID: "purchasing.purchase_receipt.approve",
		Method:      http.MethodPost,
		Path:        "/api/v1/documents/{id}/approve",
		Summary:     "Approve a submitted document and post inventory",
		Tags:        []string{"purchasing"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("purchasing.purchase_receipt.approve")},
	}, func(ctx context.Context, in *documentIDRequest) (*httpx.Item[httpx.Projected[DocumentDTO]], error) {
		return transitionDocument(ctx, svc, proj, in.ID, "approve")
	})

	huma.Register(api, huma.Operation{
		OperationID: "purchasing.purchase_receipt.unapprove",
		Method:      http.MethodPost,
		Path:        "/api/v1/documents/{id}/unapprove",
		Summary:     "Unapprove an approved document and reverse inventory",
		Tags:        []string{"purchasing"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("purchasing.purchase_receipt.approve")},
	}, func(ctx context.Context, in *documentIDRequest) (*httpx.Item[httpx.Projected[DocumentDTO]], error) {
		return transitionDocument(ctx, svc, proj, in.ID, "unapprove")
	})

	huma.Register(api, huma.Operation{
		OperationID: "purchasing.purchase_receipt.void",
		Method:      http.MethodPost,
		Path:        "/api/v1/documents/{id}/void",
		Summary:     "Void a document (reverses inventory when approved)",
		Tags:        []string{"purchasing"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("purchasing.purchase_receipt.void")},
	}, func(ctx context.Context, in *documentIDRequest) (*httpx.Item[httpx.Projected[DocumentDTO]], error) {
		return transitionDocument(ctx, svc, proj, in.ID, "void")
	})
}

func getDocument(ctx context.Context, svc *Service, proj *policy.Projector, rawID string) (*httpx.Item[httpx.Projected[DocumentDTO]], error) {
	if svc == nil {
		return nil, apperr.Internal("purchasing service is not configured")
	}
	id, err := parseID(rawID)
	if err != nil {
		return nil, err
	}
	tenantID, err := tenantFrom(ctx)
	if err != nil {
		return nil, err
	}
	out, err := svc.Get(ctx, tenantID, authx.CapabilitiesFrom(ctx), id)
	if err != nil {
		return nil, err
	}
	projected := proj.Project(PolicyResource, *out, authx.CapabilitiesFrom(ctx))
	return httpx.NewItem(httpx.TraceFrom(ctx), httpx.NewProjected[DocumentDTO](projected)), nil
}

func transitionDocument(ctx context.Context, svc *Service, proj *policy.Projector, rawID, action string) (*httpx.Item[httpx.Projected[DocumentDTO]], error) {
	if svc == nil {
		return nil, apperr.Internal("purchasing service is not configured")
	}
	id, err := parseID(rawID)
	if err != nil {
		return nil, err
	}
	tenantID, err := tenantFrom(ctx)
	if err != nil {
		return nil, err
	}
	actor, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	caps := authx.CapabilitiesFrom(ctx)
	var out *DocumentDTO
	switch action {
	case "submit":
		out, err = svc.Submit(ctx, tenantID, caps, actor, id)
	case "approve":
		out, err = svc.Approve(ctx, tenantID, caps, actor, id)
	case "unapprove":
		out, err = svc.Unapprove(ctx, tenantID, caps, actor, id)
	case "void":
		out, err = svc.Void(ctx, tenantID, caps, actor, id)
	default:
		return nil, apperr.Internal("unknown transition")
	}
	if err != nil {
		return nil, err
	}
	projected := proj.Project(PolicyResource, *out, caps)
	return httpx.NewItem(httpx.TraceFrom(ctx), httpx.NewProjected[DocumentDTO](projected)), nil
}

func documentInput(body documentBody) (DocumentInput, error) {
	if strings.TrimSpace(body.DocDate) == "" {
		return DocumentInput{}, apperr.Validation("doc_date is required")
	}
	docDate, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(body.DocDate), time.UTC)
	if err != nil {
		return DocumentInput{}, apperr.Validation("doc_date must be YYYY-MM-DD")
	}
	partnerID, err := parseID(body.PartnerID)
	if err != nil {
		return DocumentInput{}, apperr.Validation("partner_id is invalid")
	}
	warehouseID, err := parseID(body.WarehouseID)
	if err != nil {
		return DocumentInput{}, apperr.Validation("warehouse_id is invalid")
	}
	if len(body.Lines) == 0 {
		return DocumentInput{}, apperr.Validation("lines must not be empty")
	}
	lines := make([]LineInput, 0, len(body.Lines))
	for i, raw := range body.Lines {
		productID, err := parseID(raw.ProductID)
		if err != nil {
			return DocumentInput{}, apperr.Validation("lines[" + strconv.Itoa(i) + "].product_id is invalid")
		}
		var skuID int64
		if strings.TrimSpace(raw.SKUID) != "" {
			skuID, err = parseID(raw.SKUID)
			if err != nil {
				return DocumentInput{}, apperr.Validation("lines[" + strconv.Itoa(i) + "].sku_id is invalid")
			}
		}
		var unitID int64
		if strings.TrimSpace(raw.UnitID) != "" {
			unitID, err = parseID(raw.UnitID)
			if err != nil {
				return DocumentInput{}, apperr.Validation("lines[" + strconv.Itoa(i) + "].unit_id is invalid")
			}
		}
		quantity, err := dec.Parse(raw.Quantity)
		if err != nil {
			return DocumentInput{}, apperr.Validation("lines[" + strconv.Itoa(i) + "].quantity is invalid")
		}
		price, err := dec.ParseOrZero(raw.UnitPrice)
		if err != nil {
			return DocumentInput{}, apperr.Validation("lines[" + strconv.Itoa(i) + "].unit_price is invalid")
		}
		lines = append(lines, LineInput{
			ProductID: productID, SKUID: skuID, UnitID: unitID,
			Quantity: quantity, UnitPrice: price,
			BatchNo: strings.TrimSpace(raw.BatchNo), Remark: strings.TrimSpace(raw.Remark),
		})
	}
	return DocumentInput{
		DocType:     strings.ToUpper(strings.TrimSpace(body.DocType)),
		DocDate:     docDate,
		PartnerID:   partnerID,
		WarehouseID: warehouseID,
		Remark:      strings.TrimSpace(body.Remark),
		Version:     body.Version,
		Lines:       lines,
	}, nil
}

func listFilter(in *documentListRequest) (ListFilter, error) {
	var f ListFilter
	var err error
	if strings.TrimSpace(in.PartnerID) != "" {
		f.PartnerID, err = parseID(in.PartnerID)
		if err != nil {
			return f, apperr.Validation("partner_id is invalid")
		}
	}
	if strings.TrimSpace(in.WarehouseID) != "" {
		f.WarehouseID, err = parseID(in.WarehouseID)
		if err != nil {
			return f, apperr.Validation("warehouse_id is invalid")
		}
	}
	if strings.TrimSpace(in.From) != "" {
		from, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(in.From), time.UTC)
		if err != nil {
			return f, apperr.Validation("from must be YYYY-MM-DD")
		}
		f.From = &from
	}
	if strings.TrimSpace(in.To) != "" {
		to, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(in.To), time.UTC)
		if err != nil {
			return f, apperr.Validation("to must be YYYY-MM-DD")
		}
		f.To = &to
	}
	if f.From != nil && f.To != nil && f.To.Before(*f.From) {
		return f, apperr.Validation("to must be on or after from")
	}
	f.DocType = in.DocType
	f.Status = in.Status
	f.Q = in.Q
	return f, nil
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
