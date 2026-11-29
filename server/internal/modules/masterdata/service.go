package masterdata

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/scope"
)

// maxDetailNoteChars caps the long-form product detail note.
const maxDetailNoteChars = 20000

// FileURLSigner turns a tenant file id into a signed, server-relative URL.
type FileURLSigner func(tenantID, fileID int64) (url string, expiresAt string)

// Service implements master-data use cases.
type Service struct {
	store  *Store
	signer FileURLSigner
}

// NewService builds the service.
func NewService(store *Store) *Service { return &Service{store: store} }

// SetFileURLSigner wires signed file URLs used for product primary images.
func (s *Service) SetFileURLSigner(signer FileURLSigner) { s.signer = signer }

// ListUnits returns a page of units.
func (s *Service) ListUnits(ctx context.Context, tenantID int64, page httpx.Pagination) ([]UnitDTO, int64, error) {
	out, total, err := s.store.ListUnits(ctx, tenantID, page)
	if err != nil {
		return nil, 0, internal(err)
	}
	return out, total, nil
}

// CreateUnit creates a unit.
func (s *Service) CreateUnit(ctx context.Context, actor audit.Actor, name string, decimals int) (*UnitDTO, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, apperr.Validation("name is required")
	}
	if decimals < 0 || decimals > 6 {
		return nil, apperr.Validation("decimals must be between 0 and 6")
	}
	out, err := s.store.CreateUnit(ctx, actor, name, decimals)
	if err != nil {
		return nil, mapStoreError(err, "unit name already exists", "unit not found")
	}
	return out, nil
}

// UpdateUnit updates a unit after the same validation as create.
func (s *Service) UpdateUnit(ctx context.Context, actor audit.Actor, id int64, name string, decimals int) (*UnitDTO, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, apperr.Validation("name is required")
	}
	if decimals < 0 || decimals > 6 {
		return nil, apperr.Validation("decimals must be between 0 and 6")
	}
	out, err := s.store.UpdateUnit(ctx, actor, id, name, decimals)
	if err != nil {
		return nil, mapStoreError(err, "unit name already exists", "unit not found")
	}
	return out, nil
}

// ListCategories returns a page of categories.
func (s *Service) ListCategories(ctx context.Context, tenantID int64, page httpx.Pagination) ([]CategoryDTO, int64, error) {
	out, total, err := s.store.ListCategories(ctx, tenantID, page)
	if err != nil {
		return nil, 0, internal(err)
	}
	return out, total, nil
}

// CreateCategory creates a category.
func (s *Service) CreateCategory(ctx context.Context, actor audit.Actor, name string, parentID int64, sortNo int) (*CategoryDTO, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, apperr.Validation("name is required")
	}
	if parentID < 0 {
		return nil, apperr.Validation("parent_id is invalid")
	}
	out, err := s.store.CreateCategory(ctx, actor, name, parentID, sortNo)
	if err != nil {
		return nil, mapStoreError(err, "category already exists", "parent category not found")
	}
	return out, nil
}

// UpdateCategory updates a category after the same validation as create.
func (s *Service) UpdateCategory(ctx context.Context, actor audit.Actor, id int64, name string, parentID int64, sortNo int) (*CategoryDTO, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, apperr.Validation("name is required")
	}
	if parentID < 0 {
		return nil, apperr.Validation("parent_id is invalid")
	}
	out, err := s.store.UpdateCategory(ctx, actor, id, name, parentID, sortNo)
	if err != nil {
		if errors.Is(err, ErrCycle) {
			return nil, apperr.Validation("parent_id would create a category cycle")
		}
		return nil, mapStoreError(err, "category already exists", "parent category not found")
	}
	return out, nil
}

// ListWarehouses returns warehouses within the caller's data scope.
func (s *Service) ListWarehouses(ctx context.Context, tenantID int64, caps *authx.Capabilities, page httpx.Pagination) ([]WarehouseDTO, int64, error) {
	ids, restricted := scope.WarehouseIDs(caps, ScopeWarehouse)
	out, total, err := s.store.ListWarehouses(ctx, tenantID, ids, restricted, page)
	if err != nil {
		return nil, 0, internal(err)
	}
	return out, total, nil
}

// GetWarehouse loads a warehouse after enforcing the data scope.
func (s *Service) GetWarehouse(ctx context.Context, tenantID int64, caps *authx.Capabilities, id int64) (*WarehouseDTO, error) {
	ids, restricted := scope.WarehouseIDs(caps, ScopeWarehouse)
	if !scope.Contains(ids, restricted, id) {
		return nil, apperr.NotFound("warehouse not found")
	}
	out, err := s.store.GetWarehouse(ctx, tenantID, id)
	if err != nil {
		return nil, mapStoreError(err, "duplicate warehouse code", "warehouse not found")
	}
	return out, nil
}

// CreateWarehouse creates a warehouse.
func (s *Service) CreateWarehouse(ctx context.Context, actor audit.Actor, in WarehouseInput) (*WarehouseDTO, error) {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	if in.Code == "" || in.Name == "" {
		return nil, apperr.Validation("code and name are required")
	}
	if len(in.Code) > 32 || len(in.Name) > 64 {
		return nil, apperr.Validation("code or name is too long")
	}
	if taken, err := s.store.WarehouseCodeTaken(ctx, actor.TenantID, in.Code, 0); err != nil {
		return nil, internal(err)
	} else if taken {
		return nil, apperr.Conflict("warehouse code already exists")
	}
	out, err := s.store.CreateWarehouse(ctx, actor, in)
	if err != nil {
		return nil, mapStoreError(err, "warehouse code already exists", "warehouse not found")
	}
	return out, nil
}

// UpdateWarehouse updates a warehouse after enforcing the data scope.
func (s *Service) UpdateWarehouse(ctx context.Context, actor audit.Actor, caps *authx.Capabilities, id int64, in WarehouseInput) (*WarehouseDTO, error) {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	if in.Code == "" || in.Name == "" {
		return nil, apperr.Validation("code and name are required")
	}
	before, err := s.GetWarehouse(ctx, actor.TenantID, caps, id)
	if err != nil {
		return nil, err
	}
	if taken, err := s.store.WarehouseCodeTaken(ctx, actor.TenantID, in.Code, id); err != nil {
		return nil, internal(err)
	} else if taken {
		return nil, apperr.Conflict("warehouse code already exists")
	}
	out, err := s.store.UpdateWarehouse(ctx, actor, id, before, in)
	if err != nil {
		return nil, mapStoreError(err, "warehouse code already exists", "warehouse not found")
	}
	return out, nil
}

// GetPartner loads one partner after enforcing the data scope.
func (s *Service) GetPartner(ctx context.Context, tenantID int64, caps *authx.Capabilities, id int64) (*PartnerDTO, error) {
	ids, restricted := scope.PartnerIDs(caps, ScopePartner)
	if !scope.Contains(ids, restricted, id) {
		return nil, apperr.NotFound("partner not found")
	}
	out, err := s.store.GetPartner(ctx, tenantID, id)
	if err != nil {
		return nil, mapStoreError(err, "", "partner not found")
	}
	return out, nil
}

// ListPartners returns partners within the caller's data scope.
func (s *Service) ListPartners(ctx context.Context, tenantID int64, caps *authx.Capabilities, f PartnerListFilter, page httpx.Pagination) ([]PartnerDTO, int64, error) {
	f.PartnerType = strings.ToUpper(strings.TrimSpace(f.PartnerType))
	if f.PartnerType != "" && !ValidPartnerType(f.PartnerType) {
		return nil, 0, apperr.Validation("partner_type must be CUSTOMER, SUPPLIER or BOTH")
	}
	ids, restricted := scope.PartnerIDs(caps, ScopePartner)
	out, total, err := s.store.ListPartners(ctx, tenantID, ids, restricted, f, page)
	if err != nil {
		return nil, 0, internal(err)
	}
	return out, total, nil
}

// CreatePartner creates a partner.
func (s *Service) CreatePartner(ctx context.Context, actor audit.Actor, in PartnerInput) (*PartnerDTO, error) {
	in.PartnerType = strings.ToUpper(strings.TrimSpace(in.PartnerType))
	if err := validatePartner(in); err != nil {
		return nil, err
	}
	if taken, err := s.store.PartnerCodeTaken(ctx, actor.TenantID, in.Code, 0); err != nil {
		return nil, internal(err)
	} else if taken {
		return nil, apperr.Conflict("partner code already exists")
	}
	out, err := s.store.CreatePartner(ctx, actor, in)
	if err != nil {
		return nil, mapStoreError(err, "partner code already exists", "partner not found")
	}
	return out, nil
}

// UpdatePartner updates a partner after enforcing the data scope.
func (s *Service) UpdatePartner(ctx context.Context, actor audit.Actor, caps *authx.Capabilities, id int64, in PartnerInput) (*PartnerDTO, error) {
	in.PartnerType = strings.ToUpper(strings.TrimSpace(in.PartnerType))
	if err := validatePartner(in); err != nil {
		return nil, err
	}
	ids, restricted := scope.PartnerIDs(caps, ScopePartner)
	if !scope.Contains(ids, restricted, id) {
		return nil, apperr.NotFound("partner not found")
	}
	before, err := s.store.GetPartner(ctx, actor.TenantID, id)
	if err != nil {
		return nil, mapStoreError(err, "", "partner not found")
	}
	if taken, err := s.store.PartnerCodeTaken(ctx, actor.TenantID, in.Code, id); err != nil {
		return nil, internal(err)
	} else if taken {
		return nil, apperr.Conflict("partner code already exists")
	}
	out, err := s.store.UpdatePartner(ctx, actor, id, before, in)
	if err != nil {
		return nil, mapStoreError(err, "partner code already exists", "partner not found")
	}
	return out, nil
}

// ListProducts returns a page of products.
func (s *Service) ListProducts(ctx context.Context, tenantID int64, f ProductListFilter, page httpx.Pagination) ([]ProductDTO, int64, error) {
	out, total, err := s.store.ListProducts(ctx, tenantID, f, page)
	if err != nil {
		return nil, 0, internal(err)
	}
	if err := s.attachPrimaryImages(ctx, tenantID, out); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// GetProduct loads one product.
func (s *Service) GetProduct(ctx context.Context, tenantID, id int64) (*ProductDTO, error) {
	out, err := s.store.GetProduct(ctx, tenantID, id)
	if err != nil {
		return nil, mapStoreError(err, "", "product not found")
	}
	items := []ProductDTO{*out}
	if err := s.attachPrimaryImages(ctx, tenantID, items); err != nil {
		return nil, err
	}
	return &items[0], nil
}

// ProductDetail loads a product plus its active-BOM components and recent
// approved sales, gated by the caller's permissions.
func (s *Service) ProductDetail(ctx context.Context, tenantID int64, caps *authx.Capabilities, id int64) (*ProductDetailDTO, error) {
	product, err := s.GetProduct(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	detail := &ProductDetailDTO{
		Product:          *product,
		Components:       make([]ProductComponentDTO, 0),
		RecentSales:      make([]ProductRecentSaleDTO, 0),
		StockByWarehouse: make([]ProductStockDTO, 0),
		StockTotal:       "0",
		StockUnit:        product.BaseUnitName,
	}
	if caps != nil && caps.Has("inventory.stock.view") {
		warehouseIDs, restricted := scope.WarehouseIDs(caps, "inventory.stock")
		stock, total, err := s.store.ProductStockByWarehouse(ctx, tenantID, id, warehouseIDs, restricted)
		if err != nil {
			return nil, internal(err)
		}
		detail.StockByWarehouse = stock
		detail.StockTotal = total
		detail.StockVisible = true
		detail.StockScopeLimited = restricted
	}
	if caps.Has("manufacturing.bom.view") {
		components, err := s.store.ProductComponents(ctx, tenantID, id)
		if err != nil {
			return nil, internal(err)
		}
		detail.Components = components
	}
	if caps.Has("reporting.sales.view") {
		deliveryIDs, deliveryRestricted := scope.PartnerIDs(caps, "sales.sales_delivery")
		retailIDs, retailRestricted := scope.PartnerIDs(caps, "sales.retail_sale")
		sales, err := s.store.RecentSales(ctx, tenantID, id,
			deliveryIDs, deliveryRestricted, retailIDs, retailRestricted)
		if err != nil {
			return nil, internal(err)
		}
		detail.RecentSales = sales
	}
	mediaCount, attachmentCount, err := s.store.ProductAssetCounts(ctx, tenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	detail.MediaCount = mediaCount
	detail.AttachmentCount = attachmentCount
	return detail, nil
}

// attachPrimaryImages signs the first live image of each product in place.
func (s *Service) attachPrimaryImages(ctx context.Context, tenantID int64, items []ProductDTO) error {
	if s.signer == nil || len(items) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(items))
	index := make(map[int64][]int, len(items))
	for i := range items {
		id, err := strconv.ParseInt(items[i].ID, 10, 64)
		if err != nil {
			continue
		}
		ids = append(ids, id)
		index[id] = append(index[id], i)
	}
	files, err := s.store.primaryImageFiles(ctx, tenantID, ids)
	if err != nil {
		return internal(err)
	}
	for productID, fileID := range files {
		if fileID <= 0 {
			continue
		}
		url, _ := s.signer(tenantID, fileID)
		if url == "" {
			continue
		}
		for _, i := range index[productID] {
			imageURL := url
			items[i].PrimaryImageURL = &imageURL
		}
	}
	return nil
}

// PrimaryImageURLs returns the signed primary image URL for each requested
// product that has a live image. Results follow the requested id order with
// duplicate ids collapsed. A nil signer yields an empty slice.
func (s *Service) PrimaryImageURLs(ctx context.Context, tenantID int64, ids []int64) ([]ProductImageDTO, error) {
	out := make([]ProductImageDTO, 0, len(ids))
	if s.signer == nil || len(ids) == 0 {
		return out, nil
	}
	files, err := s.store.primaryImageFiles(ctx, tenantID, ids)
	if err != nil {
		return nil, internal(err)
	}
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		fileID, ok := files[id]
		if !ok || fileID <= 0 {
			continue
		}
		url, _ := s.signer(tenantID, fileID)
		if url == "" {
			continue
		}
		out = append(out, ProductImageDTO{ProductID: idString(id), URL: url})
	}
	return out, nil
}

// SearchProducts returns up to 20 matching products.
func (s *Service) SearchProducts(ctx context.Context, tenantID int64, f ProductSearchFilter) ([]ProductDTO, error) {
	f.Q = strings.TrimSpace(f.Q)
	f.Barcode = strings.TrimSpace(f.Barcode)
	if f.Q == "" && f.Barcode == "" {
		return nil, apperr.Validation("q or barcode is required")
	}
	out, err := s.store.SearchProducts(ctx, tenantID, f, 20)
	if err != nil {
		return nil, internal(err)
	}
	if err := s.attachPrimaryImages(ctx, tenantID, out); err != nil {
		return nil, err
	}
	return out, nil
}

// CreateProduct creates a product and its default SKU.
func (s *Service) CreateProduct(ctx context.Context, actor audit.Actor, in ProductInput) (*ProductDTO, error) {
	in = normalizeProduct(in)
	if err := s.validateProduct(ctx, actor.TenantID, in, 0); err != nil {
		return nil, err
	}
	out, err := s.store.CreateProduct(ctx, actor, in)
	if err != nil {
		return nil, mapStoreError(err, "product code or barcode already exists", "product not found")
	}
	return out, nil
}

// UpdateProduct updates a product and its default SKU.
func (s *Service) UpdateProduct(ctx context.Context, actor audit.Actor, id int64, in ProductInput) (*ProductDTO, error) {
	in = normalizeProduct(in)
	before, err := s.store.GetProduct(ctx, actor.TenantID, id)
	if err != nil {
		return nil, mapStoreError(err, "", "product not found")
	}
	if err := s.validateProduct(ctx, actor.TenantID, in, id); err != nil {
		return nil, err
	}
	out, err := s.store.UpdateProduct(ctx, actor, id, before, in)
	if err != nil {
		return nil, mapStoreError(err, "product code or barcode already exists", "product not found")
	}
	return out, nil
}

func (s *Service) validateProduct(ctx context.Context, tenantID int64, in ProductInput, excludeID int64) error {
	if in.Code == "" || in.Name == "" {
		return apperr.Validation("code and name are required")
	}
	if len([]rune(in.DetailNote)) > maxDetailNoteChars {
		return apperr.Validation("detail_note must be at most 20000 characters")
	}
	if !ValidProductType(in.ProductType) {
		return apperr.Validation("product_type must be RAW, SEMI, FINISHED or SERVICE")
	}
	if in.BaseUnitID <= 0 {
		return apperr.Validation("base_unit_id is required")
	}
	ok, err := s.store.UnitExists(ctx, tenantID, in.BaseUnitID)
	if err != nil {
		return internal(err)
	}
	if !ok {
		return apperr.Validation("base_unit_id does not exist")
	}
	if in.CategoryID != 0 {
		ok, err := s.store.CategoryExists(ctx, tenantID, in.CategoryID)
		if err != nil {
			return internal(err)
		}
		if !ok {
			return apperr.Validation("category_id does not exist")
		}
	}
	for name, v := range map[string]decimal.Decimal{
		"purchase_price":  in.PurchasePrice,
		"retail_price":    in.RetailPrice,
		"wholesale_price": in.WholesalePrice,
		"min_price":       in.MinPrice,
		"low_safe_stock":  in.LowSafeStock,
	} {
		if v.IsNegative() {
			return apperr.Validation(name + " must be >= 0")
		}
	}
	if in.HighSafeStock != nil && in.HighSafeStock.IsNegative() {
		return apperr.Validation("high_safe_stock must be >= 0")
	}
	if in.ShelfLifeDays != nil && *in.ShelfLifeDays < 0 {
		return apperr.Validation("shelf_life_days must be >= 0")
	}
	seen := map[int64]struct{}{}
	for _, conv := range in.UnitConversions {
		if conv.UnitID <= 0 {
			return apperr.Validation("unit_conversions.unit_id is required")
		}
		if conv.UnitID == in.BaseUnitID {
			return apperr.Validation("unit_conversions cannot repeat the base unit")
		}
		if _, dup := seen[conv.UnitID]; dup {
			return apperr.Validation("unit_conversions contains a duplicate unit_id")
		}
		seen[conv.UnitID] = struct{}{}
		if !conv.RatioToBase.IsPositive() {
			return apperr.Validation("unit_conversions.ratio_to_base must be > 0")
		}
		ok, err := s.store.UnitExists(ctx, tenantID, conv.UnitID)
		if err != nil {
			return internal(err)
		}
		if !ok {
			return apperr.Validation("unit_conversions.unit_id does not exist")
		}
	}
	taken, err := s.store.ProductCodeTaken(ctx, tenantID, in.Code, excludeID)
	if err != nil {
		return internal(err)
	}
	if taken {
		return apperr.Conflict("product code already exists")
	}
	return nil
}

func normalizeProduct(in ProductInput) ProductInput {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	in.ProductType = strings.ToUpper(strings.TrimSpace(in.ProductType))
	in.Brand = strings.TrimSpace(in.Brand)
	in.Model = strings.TrimSpace(in.Model)
	in.Spec = strings.TrimSpace(in.Spec)
	in.DetailNote = strings.TrimSpace(in.DetailNote)
	in.BarcodeDefault = strings.TrimSpace(in.BarcodeDefault)
	in.PurchasePrice = dec.Round(in.PurchasePrice, dec.ScaleCost)
	in.RetailPrice = dec.Round(in.RetailPrice, dec.ScaleCost)
	in.WholesalePrice = dec.Round(in.WholesalePrice, dec.ScaleCost)
	in.MinPrice = dec.Round(in.MinPrice, dec.ScaleCost)
	in.LowSafeStock = dec.Round(in.LowSafeStock, dec.ScaleQty)
	if in.HighSafeStock != nil {
		high := dec.Round(*in.HighSafeStock, dec.ScaleQty)
		in.HighSafeStock = &high
	}
	return in
}

func validatePartner(in PartnerInput) error {
	if in.Code == "" || in.Name == "" {
		return apperr.Validation("code and name are required")
	}
	if !ValidPartnerType(in.PartnerType) {
		return apperr.Validation("partner_type must be CUSTOMER, SUPPLIER or BOTH")
	}
	if in.CreditLimit.IsNegative() {
		return apperr.Validation("credit_limit must be >= 0")
	}
	if in.PaymentDays < 0 {
		return apperr.Validation("payment_days must be >= 0")
	}
	return nil
}

func mapStoreError(err error, duplicateMessage, notFoundMessage string) error {
	switch {
	case errors.Is(err, ErrNotFound):
		return apperr.NotFound(notFoundMessage)
	case errors.Is(err, ErrDuplicate):
		return apperr.Conflict(duplicateMessage)
	default:
		return internal(err)
	}
}

func internal(err error) *apperr.Error {
	return apperr.Internal("internal server error").WithCause(err)
}
