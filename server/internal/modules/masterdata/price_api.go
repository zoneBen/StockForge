package masterdata

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/policy"
)

type priceListRequest struct {
	PartnerID string `query:"partner_id"`
	ProductID string `query:"product_id"`
	Q         string `query:"q"`
	Page      string `query:"page"`
	PageSize  string `query:"page_size"`
}

type priceBody struct {
	PartnerID string `json:"partner_id" required:"true"`
	ProductID string `json:"product_id" required:"true"`
	SKUID     string `json:"sku_id,omitempty"`
	MinQty    string `json:"min_qty,omitempty"`
	Price     string `json:"price" required:"true"`
	ValidFrom string `json:"valid_from,omitempty"`
	ValidTo   string `json:"valid_to,omitempty"`
	Enabled   *bool  `json:"enabled,omitempty"`
}

type priceResolveRequest struct {
	PartnerID string `query:"partner_id" required:"true"`
	ProductID string `query:"product_id" required:"true"`
	SKUID     string `query:"sku_id"`
	Quantity  string `query:"quantity" required:"true"`
	Date      string `query:"date"`
}

func registerPartnerPrices(api huma.API, svc *Service) {
	proj := policy.New()
	view := huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("sales.partner_price.view")}
	manage := huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("sales.partner_price.manage")}

	huma.Register(api, huma.Operation{
		OperationID: "partner-price.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/partner-prices",
		Summary:     "List customer-specific prices (partner-scoped, price maskable)",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: view,
	}, func(ctx context.Context, in *priceListRequest) (*httpx.List[httpx.Projected[PartnerPriceDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		page, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		var filter PartnerPriceFilter
		if strings.TrimSpace(in.PartnerID) != "" {
			filter.PartnerID, err = parseID(in.PartnerID)
			if err != nil {
				return nil, apperr.Validation("partner_id is invalid")
			}
		}
		if strings.TrimSpace(in.ProductID) != "" {
			filter.ProductID, err = parseID(in.ProductID)
			if err != nil {
				return nil, apperr.Validation("product_id is invalid")
			}
		}
		filter.Q = strings.TrimSpace(in.Q)
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		caps := authx.CapabilitiesFrom(ctx)
		out, total, err := svc.ListPartnerPrices(ctx, tenantID, caps, filter, page)
		if err != nil {
			return nil, err
		}
		items := make([]httpx.Projected[PartnerPriceDTO], 0, len(out))
		for _, item := range out {
			items = append(items, httpx.NewProjected[PartnerPriceDTO](proj.Project(PolicyPartnerPrice, item, caps)))
		}
		return httpx.NewList(httpx.TraceFrom(ctx), items, page, total), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "partner-price.get",
		Method:      http.MethodGet,
		Path:        "/api/v1/partner-prices/{id}",
		Summary:     "Get one customer price tier",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: view,
	}, func(ctx context.Context, in *struct {
		ID string `path:"id"`
	}) (*httpx.Item[httpx.Projected[PartnerPriceDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		out, err := svc.GetPartnerPrice(ctx, tenantID, authx.CapabilitiesFrom(ctx), id)
		if err != nil {
			return nil, err
		}
		caps := authx.CapabilitiesFrom(ctx)
		return httpx.NewItem(httpx.TraceFrom(ctx), httpx.NewProjected[PartnerPriceDTO](proj.Project(PolicyPartnerPrice, *out, caps))), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "partner-price.create",
		Method:      http.MethodPost,
		Path:        "/api/v1/partner-prices",
		Summary:     "Create a customer-specific price tier",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: manage,
	}, func(ctx context.Context, in *struct {
		Body priceBody
	}) (*httpx.Item[PartnerPriceDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.CreatePartnerPrice(ctx, actor, priceInput(in.Body))
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "partner-price.update",
		Method:      http.MethodPut,
		Path:        "/api/v1/partner-prices/{id}",
		Summary:     "Update a customer-specific price tier",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: manage,
	}, func(ctx context.Context, in *struct {
		ID   string `path:"id"`
		Body priceBody
	}) (*httpx.Item[PartnerPriceDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		out, err := svc.UpdatePartnerPrice(ctx, actor, id, priceInput(in.Body))
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "partner-price.delete",
		Method:      http.MethodDelete,
		Path:        "/api/v1/partner-prices/{id}",
		Summary:     "Delete a customer-specific price tier",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: manage,
	}, func(ctx context.Context, in *struct {
		ID string `path:"id"`
	}) (*httpx.Item[httpx.Empty], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		if err := svc.DeletePartnerPrice(ctx, actor, id); err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), httpx.Empty{OK: true}), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "partner-price.resolve",
		Method:      http.MethodGet,
		Path:        "/api/v1/partner-prices/resolve",
		Summary:     "Resolve the best customer price for a quantity and date",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: view,
	}, func(ctx context.Context, in *priceResolveRequest) (*httpx.Item[PriceResolution], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		partnerID, err := parseID(in.PartnerID)
		if err != nil {
			return nil, apperr.Validation("partner_id is invalid")
		}
		productID, err := parseID(in.ProductID)
		if err != nil {
			return nil, apperr.Validation("product_id is invalid")
		}
		var skuID int64
		if strings.TrimSpace(in.SKUID) != "" {
			skuID, err = parseID(in.SKUID)
			if err != nil {
				return nil, apperr.Validation("sku_id is invalid")
			}
		}
		quantity, err := dec.Parse(in.Quantity)
		if err != nil {
			return nil, apperr.Validation("quantity is invalid")
		}
		date := time.Now().UTC()
		if strings.TrimSpace(in.Date) != "" {
			parsed, err := time.Parse("2006-01-02", strings.TrimSpace(in.Date))
			if err != nil {
				return nil, apperr.Validation("date must be YYYY-MM-DD")
			}
			date = parsed
		}
		caps := authx.CapabilitiesFrom(ctx)
		out, err := svc.ResolvePartnerPrice(ctx, tenantID, caps, partnerID, productID, skuID, quantity, date)
		if err != nil {
			return nil, err
		}
		if out.Found && (caps.FieldAccess(PolicyPartnerPrice, "price") == "MASKED" ||
			caps.FieldAccess(PolicyPartnerPrice, "price") == "HIDDEN") {
			out.Price = nil
			out.Source = "MASKED"
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})
}

func priceInput(body priceBody) PartnerPriceInput {
	return PartnerPriceInput{
		PartnerID: body.PartnerID, ProductID: body.ProductID, SKUID: body.SKUID,
		MinQty: body.MinQty, Price: body.Price, ValidFrom: body.ValidFrom,
		ValidTo: body.ValidTo, Enabled: body.Enabled,
	}
}
