package masterdata

import (
	"context"
	"net/http"
	"strconv"
	"strings"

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

// Request bodies.

type createUnitRequest struct {
	Body struct {
		Name     string `json:"name" required:"true" doc:"Unit name, e.g. 个 / 箱"`
		Decimals int    `json:"decimals" doc:"Decimal places (0-6)" example:"0"`
	}
}

type updateUnitRequest struct {
	ID   string `path:"id" required:"true"`
	Body struct {
		Name     string `json:"name" required:"true" doc:"Unit name, e.g. 个 / 箱"`
		Decimals int    `json:"decimals" doc:"Decimal places (0-6)" example:"0"`
	}
}

type createCategoryRequest struct {
	Body struct {
		Name     string `json:"name" required:"true"`
		ParentID string `json:"parent_id,omitempty"`
		SortNo   int    `json:"sort_no,omitempty"`
	}
}

type updateCategoryRequest struct {
	ID   string `path:"id" required:"true"`
	Body struct {
		Name     string `json:"name" required:"true"`
		ParentID string `json:"parent_id,omitempty"`
		SortNo   int    `json:"sort_no,omitempty"`
	}
}

type warehouseUpsertBody struct {
	Code      string `json:"code" required:"true"`
	Name      string `json:"name" required:"true"`
	Address   string `json:"address,omitempty"`
	IsDefault *bool  `json:"is_default,omitempty"`
	Enabled   *bool  `json:"enabled,omitempty"`
}

type createWarehouseRequest struct{ Body warehouseUpsertBody }
type updateWarehouseRequest struct {
	ID   string `path:"id" required:"true"`
	Body warehouseUpsertBody
}

type partnerUpsertBody struct {
	Code         string `json:"code" required:"true"`
	Name         string `json:"name" required:"true"`
	PartnerType  string `json:"partner_type" required:"true" doc:"CUSTOMER / SUPPLIER / BOTH"`
	Enabled      *bool  `json:"enabled,omitempty"`
	Contact      string `json:"contact,omitempty"`
	Phone        string `json:"phone,omitempty"`
	Address      string `json:"address,omitempty"`
	TaxNo        string `json:"tax_no,omitempty"`
	BankName     string `json:"bank_name,omitempty"`
	BankAccount  string `json:"bank_account,omitempty"`
	CreditLimit  string `json:"credit_limit,omitempty" doc:"Decimal string"`
	PaymentDays  int    `json:"payment_days,omitempty"`
	CustomFields any    `json:"custom_fields,omitempty"`
}

type createPartnerRequest struct{ Body partnerUpsertBody }
type updatePartnerRequest struct {
	ID   string `path:"id" required:"true"`
	Body partnerUpsertBody
}

type unitConversionBody struct {
	UnitID      string `json:"unit_id" required:"true"`
	RatioToBase string `json:"ratio_to_base" required:"true"`
}

type productUpsertBody struct {
	Code            string               `json:"code" required:"true"`
	Name            string               `json:"name" required:"true"`
	CategoryID      string               `json:"category_id,omitempty"`
	ProductType     string               `json:"product_type,omitempty" doc:"RAW / SEMI / FINISHED / SERVICE"`
	BaseUnitID      string               `json:"base_unit_id" required:"true"`
	Brand           string               `json:"brand,omitempty"`
	Model           string               `json:"model,omitempty"`
	Spec            string               `json:"spec,omitempty"`
	DetailNote      string               `json:"detail_note,omitempty"`
	BarcodeDefault  string               `json:"barcode_default,omitempty"`
	TrackBatch      bool                 `json:"track_batch,omitempty"`
	TrackSerial     bool                 `json:"track_serial,omitempty"`
	ShelfLifeDays   *int                 `json:"shelf_life_days,omitempty"`
	LowSafeStock    string               `json:"low_safe_stock,omitempty"`
	HighSafeStock   *string              `json:"high_safe_stock,omitempty"`
	Enabled         *bool                `json:"enabled,omitempty"`
	CustomFields    any                  `json:"custom_fields,omitempty"`
	PurchasePrice   string               `json:"purchase_price,omitempty"`
	RetailPrice     string               `json:"retail_price,omitempty"`
	WholesalePrice  string               `json:"wholesale_price,omitempty"`
	MinPrice        string               `json:"min_price,omitempty"`
	UnitConversions []unitConversionBody `json:"unit_conversions,omitempty"`
}

type createProductRequest struct{ Body productUpsertBody }
type updateProductRequest struct {
	ID   string `path:"id" required:"true"`
	Body productUpsertBody
}

// Query/path parameter structs.

type pageRequest struct {
	Page     string `query:"page" doc:"Page number (default 1)"`
	PageSize string `query:"page_size" doc:"Page size (default 20, max 200)"`
}

type productListRequest struct {
	Q          string `query:"q"`
	CategoryID string `query:"category_id"`
	Enabled    string `query:"enabled" doc:"true/false"`
	Page       string `query:"page"`
	PageSize   string `query:"page_size"`
}

type productSearchRequest struct {
	Q       string `query:"q"`
	Barcode string `query:"barcode"`
}

type partnerListRequest struct {
	PartnerType string `query:"partner_type"`
	Q           string `query:"q"`
	Enabled     string `query:"enabled" doc:"true/false"`
	Page        string `query:"page"`
	PageSize    string `query:"page_size"`
}

type idRequest struct {
	ID string `path:"id" required:"true"`
}

type primaryImagesRequest struct {
	ProductIDs string `query:"product_ids" required:"true" doc:"Comma-separated product ids (1-200)"`
}

// Register mounts master-data endpoints. A nil service still registers routes
// so OpenAPI generation works without a database.
func Register(api huma.API, svc *Service) {
	registerPartnerPrices(api, svc)
	registerCouriers(api, svc)

	proj := policy.New()

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.unit.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/units",
		Summary:     "List units of measure",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.unit.view")},
	}, func(ctx context.Context, in *pageRequest) (*httpx.List[UnitDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		page, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, total, err := svc.ListUnits(ctx, tenantID, page)
		if err != nil {
			return nil, err
		}
		return httpx.NewList(httpx.TraceFrom(ctx), out, page, total), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.unit.create",
		Method:      http.MethodPost,
		Path:        "/api/v1/units",
		Summary:     "Create a unit of measure",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.product.create")},
	}, func(ctx context.Context, in *createUnitRequest) (*httpx.Item[UnitDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.CreateUnit(ctx, actor, in.Body.Name, in.Body.Decimals)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.unit.update",
		Method:      http.MethodPut,
		Path:        "/api/v1/units/{id}",
		Summary:     "Update a unit of measure",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.product.edit")},
	}, func(ctx context.Context, in *updateUnitRequest) (*httpx.Item[UnitDTO], error) {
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
		out, err := svc.UpdateUnit(ctx, actor, id, in.Body.Name, in.Body.Decimals)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.category.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/categories",
		Summary:     "List product categories",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.category.view")},
	}, func(ctx context.Context, in *pageRequest) (*httpx.List[CategoryDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		page, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, total, err := svc.ListCategories(ctx, tenantID, page)
		if err != nil {
			return nil, err
		}
		return httpx.NewList(httpx.TraceFrom(ctx), out, page, total), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.category.create",
		Method:      http.MethodPost,
		Path:        "/api/v1/categories",
		Summary:     "Create a product category",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.product.create")},
	}, func(ctx context.Context, in *createCategoryRequest) (*httpx.Item[CategoryDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		var parentID int64
		if strings.TrimSpace(in.Body.ParentID) != "" {
			parentID, err = parseID(in.Body.ParentID)
			if err != nil {
				return nil, err
			}
		}
		out, err := svc.CreateCategory(ctx, actor, in.Body.Name, parentID, in.Body.SortNo)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.category.update",
		Method:      http.MethodPut,
		Path:        "/api/v1/categories/{id}",
		Summary:     "Update a product category",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.product.edit")},
	}, func(ctx context.Context, in *updateCategoryRequest) (*httpx.Item[CategoryDTO], error) {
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
		var parentID int64
		if strings.TrimSpace(in.Body.ParentID) != "" {
			parentID, err = parseID(in.Body.ParentID)
			if err != nil {
				return nil, err
			}
		}
		out, err := svc.UpdateCategory(ctx, actor, id, in.Body.Name, parentID, in.Body.SortNo)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.warehouse.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/warehouses",
		Summary:     "List warehouses (data-scoped)",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.warehouse.view")},
	}, func(ctx context.Context, in *pageRequest) (*httpx.List[WarehouseDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		page, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, total, err := svc.ListWarehouses(ctx, tenantID, authx.CapabilitiesFrom(ctx), page)
		if err != nil {
			return nil, err
		}
		return httpx.NewList(httpx.TraceFrom(ctx), out, page, total), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.warehouse.create",
		Method:      http.MethodPost,
		Path:        "/api/v1/warehouses",
		Summary:     "Create a warehouse",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.warehouse.create")},
	}, func(ctx context.Context, in *createWarehouseRequest) (*httpx.Item[WarehouseDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.CreateWarehouse(ctx, actor, WarehouseInput{
			Code: in.Body.Code, Name: in.Body.Name, Address: in.Body.Address,
			IsDefault: in.Body.IsDefault, Enabled: in.Body.Enabled,
		})
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.warehouse.update",
		Method:      http.MethodPut,
		Path:        "/api/v1/warehouses/{id}",
		Summary:     "Update a warehouse",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.warehouse.edit")},
	}, func(ctx context.Context, in *updateWarehouseRequest) (*httpx.Item[WarehouseDTO], error) {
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
		out, err := svc.UpdateWarehouse(ctx, actor, authx.CapabilitiesFrom(ctx), id, WarehouseInput{
			Code: in.Body.Code, Name: in.Body.Name, Address: in.Body.Address,
			IsDefault: in.Body.IsDefault, Enabled: in.Body.Enabled,
		})
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.partner.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/partners",
		Summary:     "List customers/suppliers (data-scoped)",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.partner.view")},
	}, func(ctx context.Context, in *partnerListRequest) (*httpx.List[PartnerDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		page, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		enabled, err := parseBoolQuery(in.Enabled)
		if err != nil {
			return nil, err
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, total, err := svc.ListPartners(ctx, tenantID, authx.CapabilitiesFrom(ctx), PartnerListFilter{
			PartnerType: in.PartnerType, Q: in.Q, Enabled: enabled,
		}, page)
		if err != nil {
			return nil, err
		}
		return httpx.NewList(httpx.TraceFrom(ctx), out, page, total), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.partner.create",
		Method:      http.MethodPost,
		Path:        "/api/v1/partners",
		Summary:     "Create a customer/supplier",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.partner.create")},
	}, func(ctx context.Context, in *createPartnerRequest) (*httpx.Item[PartnerDTO], error) {
		return createPartner(ctx, svc, in.Body)
	})

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.partner.update",
		Method:      http.MethodPut,
		Path:        "/api/v1/partners/{id}",
		Summary:     "Update a customer/supplier",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.partner.edit")},
	}, func(ctx context.Context, in *updatePartnerRequest) (*httpx.Item[PartnerDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		input, err := partnerInput(in.Body)
		if err != nil {
			return nil, err
		}
		out, err := svc.UpdatePartner(ctx, actor, authx.CapabilitiesFrom(ctx), id, input)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.product.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/products",
		Summary:     "List products",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.product.view")},
	}, func(ctx context.Context, in *productListRequest) (*httpx.List[httpx.Projected[ProductDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		page, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		enabled, err := parseBoolQuery(in.Enabled)
		if err != nil {
			return nil, err
		}
		var categoryID int64
		if strings.TrimSpace(in.CategoryID) != "" {
			categoryID, err = parseID(in.CategoryID)
			if err != nil {
				return nil, err
			}
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, total, err := svc.ListProducts(ctx, tenantID, ProductListFilter{
			Q: in.Q, CategoryID: categoryID, Enabled: enabled,
		}, page)
		if err != nil {
			return nil, err
		}
		items := projectProducts(proj, authx.CapabilitiesFrom(ctx), out)
		return httpx.NewList(httpx.TraceFrom(ctx), items, page, total), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.product.create",
		Method:      http.MethodPost,
		Path:        "/api/v1/products",
		Summary:     "Create a product with its default SKU",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.product.create")},
	}, func(ctx context.Context, in *createProductRequest) (*httpx.Item[httpx.Projected[ProductDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		input, err := productInput(in.Body)
		if err != nil {
			return nil, err
		}
		out, err := svc.CreateProduct(ctx, actor, input)
		if err != nil {
			return nil, err
		}
		projected := proj.Project(PolicyProduct, *out, authx.CapabilitiesFrom(ctx))
		return httpx.NewItem(httpx.TraceFrom(ctx), httpx.NewProjected[ProductDTO](projected)), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.product.primary_images",
		Method:      http.MethodGet,
		Path:        "/api/v1/products/primary-images",
		Summary:     "Get signed primary image URLs for products",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *primaryImagesRequest) (*httpx.List[ProductImageDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		ids, err := parseProductIDs(in.ProductIDs)
		if err != nil {
			return nil, err
		}
		out, err := svc.PrimaryImageURLs(ctx, tenantID, ids)
		if err != nil {
			return nil, err
		}
		page := httpx.Pagination{Page: 1, PageSize: len(out)}
		if page.PageSize == 0 {
			page.PageSize = httpx.DefaultPageSize
		}
		return httpx.NewList(httpx.TraceFrom(ctx), out, page, int64(len(out))), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.product.get",
		Method:      http.MethodGet,
		Path:        "/api/v1/products/{id}",
		Summary:     "Get a product",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.product.view")},
	}, func(ctx context.Context, in *idRequest) (*httpx.Item[httpx.Projected[ProductDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.GetProduct(ctx, tenantID, id)
		if err != nil {
			return nil, err
		}
		projected := proj.Project(PolicyProduct, *out, authx.CapabilitiesFrom(ctx))
		return httpx.NewItem(httpx.TraceFrom(ctx), httpx.NewProjected[ProductDTO](projected)), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.product.detail",
		Method:      http.MethodGet,
		Path:        "/api/v1/products/{id}/detail",
		Summary:     "Get a product with BOM components and recent sales",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.product.view")},
	}, func(ctx context.Context, in *idRequest) (*httpx.Item[httpx.Projected[ProductDetailDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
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
		out, err := svc.ProductDetail(ctx, tenantID, caps, id)
		if err != nil {
			return nil, err
		}
		projected := proj.Project(PolicyProduct, *out, caps)
		return httpx.NewItem(httpx.TraceFrom(ctx), httpx.NewProjected[ProductDetailDTO](projected)), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.product.update",
		Method:      http.MethodPut,
		Path:        "/api/v1/products/{id}",
		Summary:     "Update a product and its default SKU",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.product.edit")},
	}, func(ctx context.Context, in *updateProductRequest) (*httpx.Item[httpx.Projected[ProductDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		input, err := productInput(in.Body)
		if err != nil {
			return nil, err
		}
		out, err := svc.UpdateProduct(ctx, actor, id, input)
		if err != nil {
			return nil, err
		}
		projected := proj.Project(PolicyProduct, *out, authx.CapabilitiesFrom(ctx))
		return httpx.NewItem(httpx.TraceFrom(ctx), httpx.NewProjected[ProductDTO](projected)), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.product.search",
		Method:      http.MethodGet,
		Path:        "/api/v1/products/search",
		Summary:     "Search products by text or barcode (limit 20)",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.product.view")},
	}, func(ctx context.Context, in *productSearchRequest) (*httpx.List[httpx.Projected[ProductDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("masterdata service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.SearchProducts(ctx, tenantID, ProductSearchFilter{Q: in.Q, Barcode: in.Barcode})
		if err != nil {
			return nil, err
		}
		items := projectProducts(proj, authx.CapabilitiesFrom(ctx), out)
		page := httpx.Pagination{Page: 1, PageSize: len(items)}
		if page.PageSize == 0 {
			page.PageSize = httpx.DefaultPageSize
		}
		return httpx.NewList(httpx.TraceFrom(ctx), items, page, int64(len(items))), nil
	})
}

func createPartner(ctx context.Context, svc *Service, body partnerUpsertBody) (*httpx.Item[PartnerDTO], error) {
	if svc == nil {
		return nil, apperr.Internal("masterdata service is not configured")
	}
	actor, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	input, err := partnerInput(body)
	if err != nil {
		return nil, err
	}
	out, err := svc.CreatePartner(ctx, actor, input)
	if err != nil {
		return nil, err
	}
	return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
}

func partnerInput(body partnerUpsertBody) (PartnerInput, error) {
	credit, err := dec.ParseOrZero(body.CreditLimit)
	if err != nil {
		return PartnerInput{}, apperr.Validation("credit_limit is not a valid decimal")
	}
	return PartnerInput{
		Code:         strings.TrimSpace(body.Code),
		Name:         strings.TrimSpace(body.Name),
		PartnerType:  body.PartnerType,
		Enabled:      body.Enabled,
		Contact:      body.Contact,
		Phone:        body.Phone,
		Address:      body.Address,
		TaxNo:        body.TaxNo,
		BankName:     body.BankName,
		BankAccount:  body.BankAccount,
		CreditLimit:  credit,
		PaymentDays:  body.PaymentDays,
		CustomFields: body.CustomFields,
	}, nil
}

func productInput(body productUpsertBody) (ProductInput, error) {
	baseUnitID, err := parseID(body.BaseUnitID)
	if err != nil {
		return ProductInput{}, apperr.Validation("base_unit_id is invalid")
	}
	var categoryID int64
	if strings.TrimSpace(body.CategoryID) != "" {
		categoryID, err = parseID(body.CategoryID)
		if err != nil {
			return ProductInput{}, apperr.Validation("category_id is invalid")
		}
	}
	prices := map[string]string{
		"purchase_price":  body.PurchasePrice,
		"retail_price":    body.RetailPrice,
		"wholesale_price": body.WholesalePrice,
		"min_price":       body.MinPrice,
		"low_safe_stock":  body.LowSafeStock,
	}
	parsed := make(map[string]decimal.Decimal, len(prices))
	for field, raw := range prices {
		v, err := dec.ParseOrZero(raw)
		if err != nil {
			return ProductInput{}, apperr.Validation(field + " is not a valid decimal")
		}
		parsed[field] = v
	}
	var highPtr *decimal.Decimal
	if body.HighSafeStock != nil {
		v, err := dec.Parse(*body.HighSafeStock)
		if err != nil {
			return ProductInput{}, apperr.Validation("high_safe_stock is not a valid decimal")
		}
		highPtr = &v
	}
	conversions := make([]UnitConversionInput, 0, len(body.UnitConversions))
	for i, conv := range body.UnitConversions {
		unitID, err := parseID(conv.UnitID)
		if err != nil {
			return ProductInput{}, apperr.Validation("unit_conversions[" + strconv.Itoa(i) + "].unit_id is invalid")
		}
		ratio, err := dec.Parse(conv.RatioToBase)
		if err != nil {
			return ProductInput{}, apperr.Validation("unit_conversions[" + strconv.Itoa(i) + "].ratio_to_base is invalid")
		}
		conversions = append(conversions, UnitConversionInput{UnitID: unitID, RatioToBase: ratio})
	}
	productType := strings.ToUpper(strings.TrimSpace(body.ProductType))
	if productType == "" {
		productType = ProductFinished
	}
	return ProductInput{
		Code:            body.Code,
		Name:            body.Name,
		CategoryID:      categoryID,
		ProductType:     productType,
		BaseUnitID:      baseUnitID,
		Brand:           body.Brand,
		Model:           body.Model,
		Spec:            body.Spec,
		DetailNote:      body.DetailNote,
		BarcodeDefault:  body.BarcodeDefault,
		TrackBatch:      body.TrackBatch,
		TrackSerial:     body.TrackSerial,
		ShelfLifeDays:   body.ShelfLifeDays,
		LowSafeStock:    parsed["low_safe_stock"],
		HighSafeStock:   highPtr,
		Enabled:         body.Enabled,
		CustomFields:    body.CustomFields,
		PurchasePrice:   parsed["purchase_price"],
		RetailPrice:     parsed["retail_price"],
		WholesalePrice:  parsed["wholesale_price"],
		MinPrice:        parsed["min_price"],
		UnitConversions: conversions,
	}, nil
}

func projectProducts(proj *policy.Projector, caps *authx.Capabilities, in []ProductDTO) []httpx.Projected[ProductDTO] {
	out := make([]httpx.Projected[ProductDTO], 0, len(in))
	for _, item := range in {
		out = append(out, httpx.NewProjected[ProductDTO](proj.Project(PolicyProduct, item, caps)))
	}
	return out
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

func parseID(raw string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, apperr.Validation("id must be a positive integer string")
	}
	return id, nil
}

// parseProductIDs parses a comma-separated product id list, collapsing
// duplicates while preserving first-seen order. It accepts 1-200 ids.
func parseProductIDs(raw string) ([]int64, error) {
	parts := strings.Split(raw, ",")
	ids := make([]int64, 0, len(parts))
	seen := make(map[int64]struct{}, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, apperr.Validation("product_ids is required")
		}
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil || id <= 0 {
			return nil, apperr.Validation("product_ids must be a comma-separated list of positive integers")
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, apperr.Validation("product_ids is required")
	}
	if len(ids) > 200 {
		return nil, apperr.Validation("product_ids supports at most 200 ids")
	}
	return ids, nil
}

func parseBoolQuery(raw string) (*bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return nil, nil
	case "true", "1":
		v := true
		return &v, nil
	case "false", "0":
		v := false
		return &v, nil
	default:
		return nil, apperr.Validation("boolean filter must be true or false")
	}
}
