package purchasing

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/policy"
)

var secured = []map[string][]string{{"bearerAuth": {}}}

type documentLineBody struct {
	ProductID         string `json:"product_id" required:"true"`
	SKUID             string `json:"sku_id,omitempty"`
	UnitID            string `json:"unit_id,omitempty"`
	Quantity          string `json:"quantity,omitempty" doc:"Decimal string; required unless counted_quantity is supplied"`
	UnitPrice         string `json:"unit_price,omitempty" doc:"Decimal string"`
	BatchNo           string `json:"batch_no,omitempty"`
	Remark            string `json:"remark,omitempty"`
	SourceLineID      string `json:"source_line_id,omitempty"`
	TargetWarehouseID string `json:"target_warehouse_id,omitempty"`
	CountedQuantity   string `json:"counted_quantity,omitempty" doc:"Absolute stocktake count (decimal string)"`
}

type documentBody struct {
	DocType       string `json:"doc_type,omitempty" doc:"PURCHASE_RECEIPT / SALES_ORDER / ..."`
	DocDate       string `json:"doc_date" required:"true" doc:"YYYY-MM-DD"`
	PartnerID     string `json:"partner_id,omitempty"`
	WarehouseID   string `json:"warehouse_id" required:"true"`
	SourceDocID   string `json:"source_doc_id,omitempty"`
	PaymentMethod string `json:"payment_method,omitempty" doc:"CASH / WECHAT / ALIPAY / BANK (retail documents only)"`
	AccountID     string `json:"account_id,omitempty" doc:"Finance account id used to settle a retail document; omit to let the server pick a default"`
	Remark        string `json:"remark,omitempty"`
	// Delivery logistics (optional; used by sales deliveries).
	LogisticsCompany string             `json:"logistics_company,omitempty"`
	LogisticsNo      string             `json:"logistics_no,omitempty"`
	RecipientName    string             `json:"recipient_name,omitempty"`
	RecipientPhone   string             `json:"recipient_phone,omitempty"`
	RecipientCompany string             `json:"recipient_company,omitempty"`
	RecipientAddress string             `json:"recipient_address,omitempty"`
	ShippingFee      string             `json:"shipping_fee,omitempty"`
	SalespersonID    string             `json:"salesperson_id,omitempty" doc:"Optional user id; defaults to the current user for sales documents"`
	HandlerID        string             `json:"handler_id,omitempty" doc:"Optional user id; defaults to the current user for outbound documents"`
	Version          int                `json:"version,omitempty" doc:"Required on update"`
	Lines            []documentLineBody `json:"lines" required:"true"`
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
	DocType     string `query:"doc_type" doc:"Defaults to PURCHASE_RECEIPT"`
	Status      string `query:"status"`
	PartnerID   string `query:"partner_id"`
	WarehouseID string `query:"warehouse_id"`
	From        string `query:"from" doc:"YYYY-MM-DD (inclusive)"`
	To          string `query:"to" doc:"YYYY-MM-DD (inclusive)"`
	Q           string `query:"q"`
	Page        string `query:"page"`
	PageSize    string `query:"page_size"`
}

// Register mounts the shared document endpoints. Permissions are checked per
// document type inside each handler because one path serves every doc_type.
func Register(api huma.API, svc *Service) {
	proj := policy.New()

	huma.Register(api, huma.Operation{
		OperationID: "documents.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/documents",
		Summary:     "List documents by doc_type (data-scoped)",
		Tags:        []string{"documents"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *documentListRequest) (*httpx.List[httpx.Projected[DocumentSummaryDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("document service is not configured")
		}
		caps := authx.CapabilitiesFrom(ctx)
		docType := normalizeDocType(in.DocType)
		if docType == "" {
			docType = DocTypePurchaseReceipt
		}
		if err := requireAction(caps, docType, "view"); err != nil {
			return nil, err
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
		out, total, err := svc.List(ctx, tenantID, caps, filter, page)
		if err != nil {
			return nil, err
		}
		items := make([]httpx.Projected[DocumentSummaryDTO], 0, len(out))
		for _, item := range out {
			items = append(items, httpx.NewProjected[DocumentSummaryDTO](
				proj.Project(PolicyResourceFor(item.DocType), item, caps)))
		}
		return httpx.NewList(httpx.TraceFrom(ctx), items, page, total), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "documents.create",
		Method:      http.MethodPost,
		Path:        "/api/v1/documents",
		Summary:     "Create a document draft",
		Tags:        []string{"documents"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *createDocumentRequest) (*httpx.Item[httpx.Projected[DocumentDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("document service is not configured")
		}
		input, err := documentInput(in.Body)
		if err != nil {
			return nil, err
		}
		if input.DocType == "" {
			input.DocType = DocTypePurchaseReceipt
		}
		caps := authx.CapabilitiesFrom(ctx)
		if err := requireAction(caps, input.DocType, "create"); err != nil {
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
		out, err := svc.Create(ctx, tenantID, caps, actor, input)
		if err != nil {
			return nil, err
		}
		projected := proj.Project(PolicyResourceFor(out.DocType), *out, caps)
		return httpx.NewItem(httpx.TraceFrom(ctx), httpx.NewProjected[DocumentDTO](projected)), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "documents.get",
		Method:      http.MethodGet,
		Path:        "/api/v1/documents/{id}",
		Summary:     "Get a document",
		Tags:        []string{"documents"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *documentIDRequest) (*httpx.Item[httpx.Projected[DocumentDTO]], error) {
		return getDocument(ctx, svc, proj, in.ID)
	})

	huma.Register(api, huma.Operation{
		OperationID: "documents.relations",
		Method:      http.MethodGet,
		Path:        "/api/v1/documents/{id}/relations",
		Summary:     "Get source/downstream documents and per-line fulfillment detail",
		Tags:        []string{"documents"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *documentIDRequest) (*httpx.Item[DocumentRelationsDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("document service is not configured")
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
		out, err := svc.Relations(ctx, tenantID, caps, id)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "documents.update",
		Method:      http.MethodPut,
		Path:        "/api/v1/documents/{id}",
		Summary:     "Update a draft document",
		Tags:        []string{"documents"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *updateDocumentRequest) (*httpx.Item[httpx.Projected[DocumentDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("document service is not configured")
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
		caps := authx.CapabilitiesFrom(ctx)
		if err := requireAction(caps, docTypeOrLegacy(ctx, svc, tenantID, id), "edit"); err != nil {
			return nil, err
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.Update(ctx, tenantID, caps, actor, id, input)
		if err != nil {
			return nil, err
		}
		projected := proj.Project(PolicyResourceFor(out.DocType), *out, caps)
		return httpx.NewItem(httpx.TraceFrom(ctx), httpx.NewProjected[DocumentDTO](projected)), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "documents.submit",
		Method:      http.MethodPost,
		Path:        "/api/v1/documents/{id}/submit",
		Summary:     "Submit a draft document",
		Tags:        []string{"documents"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *documentIDRequest) (*httpx.Item[httpx.Projected[DocumentDTO]], error) {
		return transitionDocument(ctx, svc, proj, in.ID, "submit")
	})

	huma.Register(api, huma.Operation{
		OperationID: "documents.approve",
		Method:      http.MethodPost,
		Path:        "/api/v1/documents/{id}/approve",
		Summary:     "Approve a submitted document and post inventory",
		Tags:        []string{"documents"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *documentIDRequest) (*httpx.Item[httpx.Projected[DocumentDTO]], error) {
		return transitionDocument(ctx, svc, proj, in.ID, "approve")
	})

	huma.Register(api, huma.Operation{
		OperationID: "documents.unapprove",
		Method:      http.MethodPost,
		Path:        "/api/v1/documents/{id}/unapprove",
		Summary:     "Unapprove an approved document and reverse inventory",
		Tags:        []string{"documents"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *documentIDRequest) (*httpx.Item[httpx.Projected[DocumentDTO]], error) {
		return transitionDocument(ctx, svc, proj, in.ID, "unapprove")
	})

	huma.Register(api, huma.Operation{
		OperationID: "documents.void",
		Method:      http.MethodPost,
		Path:        "/api/v1/documents/{id}/void",
		Summary:     "Void a document (reverses inventory when approved)",
		Tags:        []string{"documents"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *documentIDRequest) (*httpx.Item[httpx.Projected[DocumentDTO]], error) {
		return transitionDocument(ctx, svc, proj, in.ID, "void")
	})

	huma.Register(api, huma.Operation{
		OperationID: "retail.daily-close",
		Method:      http.MethodGet,
		Path:        "/api/v1/retail/daily-close",
		Summary:     "Retail daily close by payment method (data-scoped)",
		Tags:        []string{"retail"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *retailDailyCloseRequest) (*httpx.Item[RetailDailyCloseDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("document service is not configured")
		}
		caps := authx.CapabilitiesFrom(ctx)
		if err := requireAction(caps, DocTypeRetailSale, "view"); err != nil {
			return nil, err
		}
		day, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(in.Date), time.UTC)
		if err != nil {
			return nil, apperr.Validation("date must be YYYY-MM-DD")
		}
		warehouseID, err := parseOptionalID(in.WarehouseID)
		if err != nil {
			return nil, apperr.Validation("warehouse_id is invalid")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.RetailDailyClose(ctx, tenantID, caps, day, warehouseID)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})
}

type retailDailyCloseRequest struct {
	Date        string `query:"date" required:"true" doc:"Business date YYYY-MM-DD"`
	WarehouseID string `query:"warehouse_id" doc:"Optional warehouse filter"`
}

func getDocument(ctx context.Context, svc *Service, proj *policy.Projector, rawID string) (*httpx.Item[httpx.Projected[DocumentDTO]], error) {
	if svc == nil {
		return nil, apperr.Internal("document service is not configured")
	}
	id, err := parseID(rawID)
	if err != nil {
		return nil, err
	}
	tenantID, err := tenantFrom(ctx)
	if err != nil {
		return nil, err
	}
	caps := authx.CapabilitiesFrom(ctx)
	if err := requireAction(caps, docTypeOrLegacy(ctx, svc, tenantID, id), "view"); err != nil {
		return nil, err
	}
	out, err := svc.Get(ctx, tenantID, caps, id)
	if err != nil {
		return nil, err
	}
	projected := proj.Project(PolicyResourceFor(out.DocType), *out, caps)
	return httpx.NewItem(httpx.TraceFrom(ctx), httpx.NewProjected[DocumentDTO](projected)), nil
}

func transitionDocument(ctx context.Context, svc *Service, proj *policy.Projector, rawID, action string) (*httpx.Item[httpx.Projected[DocumentDTO]], error) {
	if svc == nil {
		return nil, apperr.Internal("document service is not configured")
	}
	id, err := parseID(rawID)
	if err != nil {
		return nil, err
	}
	tenantID, err := tenantFrom(ctx)
	if err != nil {
		return nil, err
	}
	caps := authx.CapabilitiesFrom(ctx)
	required := map[string]string{
		"submit":    "edit",
		"approve":   "approve",
		"unapprove": "approve",
		"void":      "void",
	}[action]
	if required == "" {
		return nil, apperr.Internal("unknown transition")
	}
	if err := requireAction(caps, docTypeOrLegacy(ctx, svc, tenantID, id), required); err != nil {
		return nil, err
	}
	actor, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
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
	}
	if err != nil {
		return nil, err
	}
	projected := proj.Project(PolicyResourceFor(out.DocType), *out, caps)
	return httpx.NewItem(httpx.TraceFrom(ctx), httpx.NewProjected[DocumentDTO](projected)), nil
}

// docTypeOrLegacy resolves the doc type for permission checks without leaking
// the full document. Missing rows fall back to the historical default so the
// permission gate still runs before the 404 (M1 middleware behaviour).
func docTypeOrLegacy(ctx context.Context, svc *Service, tenantID, id int64) string {
	docType, err := svc.store.DocumentType(ctx, tenantID, id)
	if err != nil || docType == "" {
		return DocTypePurchaseReceipt
	}
	return docType
}

func requireAction(caps *authx.Capabilities, docType, action string) error {
	code, ok := PermissionFor(docType, action)
	if !ok {
		return apperr.Validation("unsupported document type: " + docType)
	}
	if caps == nil || !caps.Has(code) {
		return apperr.Forbidden("missing permission: " + code)
	}
	return nil
}

func documentInput(body documentBody) (DocumentInput, error) {
	if strings.TrimSpace(body.DocDate) == "" {
		return DocumentInput{}, apperr.Validation("doc_date is required")
	}
	docDate, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(body.DocDate), time.UTC)
	if err != nil {
		return DocumentInput{}, apperr.Validation("doc_date must be YYYY-MM-DD")
	}
	partnerID, err := parseOptionalID(body.PartnerID)
	if err != nil {
		return DocumentInput{}, apperr.Validation("partner_id is invalid")
	}
	warehouseID, err := parseID(body.WarehouseID)
	if err != nil {
		return DocumentInput{}, apperr.Validation("warehouse_id is invalid")
	}
	sourceDocID, err := parseOptionalID(body.SourceDocID)
	if err != nil {
		return DocumentInput{}, apperr.Validation("source_doc_id is invalid")
	}
	salespersonID, err := parseOptionalIDPtr(body.SalespersonID)
	if err != nil {
		return DocumentInput{}, apperr.Validation("salesperson_id is invalid")
	}
	handlerID, err := parseOptionalIDPtr(body.HandlerID)
	if err != nil {
		return DocumentInput{}, apperr.Validation("handler_id is invalid")
	}
	accountID, err := parseOptionalID(body.AccountID)
	if err != nil {
		return DocumentInput{}, apperr.Validation("account_id is invalid")
	}
	shippingFee, err := dec.ParseOrZero(body.ShippingFee)
	if err != nil || shippingFee.IsNegative() {
		return DocumentInput{}, apperr.Validation("shipping_fee is invalid")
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
		skuID, err := parseOptionalID(raw.SKUID)
		if err != nil {
			return DocumentInput{}, apperr.Validation("lines[" + strconv.Itoa(i) + "].sku_id is invalid")
		}
		unitID, err := parseOptionalID(raw.UnitID)
		if err != nil {
			return DocumentInput{}, apperr.Validation("lines[" + strconv.Itoa(i) + "].unit_id is invalid")
		}
		sourceLineID, err := parseOptionalID(raw.SourceLineID)
		if err != nil {
			return DocumentInput{}, apperr.Validation("lines[" + strconv.Itoa(i) + "].source_line_id is invalid")
		}
		targetWarehouseID, err := parseOptionalID(raw.TargetWarehouseID)
		if err != nil {
			return DocumentInput{}, apperr.Validation("lines[" + strconv.Itoa(i) + "].target_warehouse_id is invalid")
		}
		quantity, err := dec.ParseOrZero(raw.Quantity)
		if err != nil {
			return DocumentInput{}, apperr.Validation("lines[" + strconv.Itoa(i) + "].quantity is invalid")
		}
		price, err := dec.ParseOrZero(raw.UnitPrice)
		if err != nil {
			return DocumentInput{}, apperr.Validation("lines[" + strconv.Itoa(i) + "].unit_price is invalid")
		}
		var counted *decimal.Decimal
		if strings.TrimSpace(raw.CountedQuantity) != "" {
			value, err := dec.Parse(raw.CountedQuantity)
			if err != nil {
				return DocumentInput{}, apperr.Validation("lines[" + strconv.Itoa(i) + "].counted_quantity is invalid")
			}
			c := value
			counted = &c
		}
		line := LineInput{
			ProductID: productID, SKUID: skuID, UnitID: unitID,
			Quantity: quantity, UnitPrice: price,
			BatchNo: strings.TrimSpace(raw.BatchNo), Remark: strings.TrimSpace(raw.Remark),
			SourceLineID: sourceLineID, TargetWarehouseID: targetWarehouseID,
		}
		if counted != nil {
			line.CountedQuantity = counted
		}
		lines = append(lines, line)
	}
	return DocumentInput{
		DocType:          normalizeDocType(body.DocType),
		DocDate:          docDate,
		PartnerID:        partnerID,
		WarehouseID:      warehouseID,
		SourceDocID:      sourceDocID,
		PaymentMethod:    strings.TrimSpace(body.PaymentMethod),
		AccountID:        accountID,
		Remark:           strings.TrimSpace(body.Remark),
		LogisticsCompany: strings.TrimSpace(body.LogisticsCompany),
		LogisticsNo:      strings.TrimSpace(body.LogisticsNo),
		RecipientName:    strings.TrimSpace(body.RecipientName),
		RecipientPhone:   strings.TrimSpace(body.RecipientPhone),
		RecipientCompany: strings.TrimSpace(body.RecipientCompany),
		RecipientAddress: strings.TrimSpace(body.RecipientAddress),
		ShippingFee:      shippingFee,
		SalespersonID:    salespersonID,
		HandlerID:        handlerID,
		Version:          body.Version,
		Lines:            lines,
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

func parseOptionalID(raw string) (int64, error) {
	if strings.TrimSpace(raw) == "" {
		return 0, nil
	}
	return parseID(raw)
}

// parseOptionalIDPtr distinguishes "not supplied" (nil) from a positive id.
func parseOptionalIDPtr(raw string) (*int64, error) {
	id, err := parseOptionalID(raw)
	if err != nil {
		return nil, err
	}
	if id == 0 {
		return nil, nil
	}
	return &id, nil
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
