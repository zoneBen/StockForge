package masterdata

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/httpx"
)

const productSelect = `
	SELECT p.id, p.code, p.name, p.category_id, c.name,
	       p.product_type, p.base_unit_id, u.name,
	       p.brand, p.model, p.spec, p.detail_note, p.barcode_default,
	       p.track_batch, p.track_serial, p.shelf_life_days,
	       p.low_safe_stock, p.high_safe_stock, p.enabled, p.custom_fields,
	       COALESCE(s.id, 0), s.purchase_price, s.retail_price,
	       s.wholesale_price, s.min_price
	FROM md_product p
	LEFT JOIN md_category c ON c.id = p.category_id AND c.tenant_id = p.tenant_id
	JOIN md_unit u ON u.id = p.base_unit_id AND u.tenant_id = p.tenant_id
	LEFT JOIN md_product_sku s ON s.id = (
	    SELECT id FROM md_product_sku
	    WHERE tenant_id = p.tenant_id AND product_id = p.id
	      AND is_default = 1 AND deleted_at IS NULL
	    ORDER BY id LIMIT 1
	)`

// ListProducts returns products with filters and pagination.
func (s *Store) ListProducts(ctx context.Context, tenantID int64, f ProductListFilter, page httpx.Pagination) ([]ProductDTO, int64, error) {
	where := []string{"p.tenant_id = ?", "p.deleted_at IS NULL"}
	args := []any{tenantID}
	if f.Q != "" {
		like := likeArg(f.Q)
		where = append(where, "(p.code LIKE ? OR p.name LIKE ? OR p.spec LIKE ? OR p.brand LIKE ? OR p.barcode_default LIKE ?)")
		args = append(args, like, like, like, like, like)
	}
	if f.CategoryID != 0 {
		where = append(where, "p.category_id = ?")
		args = append(args, f.CategoryID)
	}
	if f.Enabled != nil {
		where = append(where, "p.enabled = ?")
		args = append(args, boolToInt(*f.Enabled))
	}
	whereSQL := " WHERE " + strings.Join(where, " AND ")

	var total int64
	if err := s.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM md_product p"+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count products: %w", err)
	}
	queryArgs := append(append([]any{}, args...), page.PageSize, page.Offset())
	rows, err := s.db.QueryContext(ctx, productSelect+whereSQL+`
		ORDER BY p.id DESC
		LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list products: %w", err)
	}
	defer rows.Close()
	out := make([]ProductDTO, 0, page.PageSize)
	for rows.Next() {
		dto, err := scanProduct(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, dto)
	}
	return out, total, rows.Err()
}

// SearchProducts returns at most limit products matching q and/or barcode.
func (s *Store) SearchProducts(ctx context.Context, tenantID int64, f ProductSearchFilter, limit int) ([]ProductDTO, error) {
	where := []string{"p.tenant_id = ?", "p.deleted_at IS NULL", "p.enabled = 1"}
	args := []any{tenantID}
	if f.Q != "" {
		like := likeArg(f.Q)
		where = append(where, "(p.code LIKE ? OR p.name LIKE ? OR p.barcode_default LIKE ? OR s.barcode LIKE ?)")
		args = append(args, like, like, like, like)
	}
	if f.Barcode != "" {
		where = append(where, "(p.barcode_default = ? OR s.barcode = ?)")
		args = append(args, f.Barcode, f.Barcode)
	}
	queryArgs := append(append([]any{}, args...), limit)
	rows, err := s.db.QueryContext(ctx, productSelect+`
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY p.code
		LIMIT ?`, queryArgs...)
	if err != nil {
		return nil, fmt.Errorf("search products: %w", err)
	}
	defer rows.Close()
	out := make([]ProductDTO, 0, limit)
	for rows.Next() {
		dto, err := scanProduct(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, dto)
	}
	return out, rows.Err()
}

// GetProduct loads a product with its default SKU and conversions.
func (s *Store) GetProduct(ctx context.Context, tenantID, id int64) (*ProductDTO, error) {
	row := s.db.QueryRowContext(ctx, productSelect+`
		WHERE p.tenant_id = ? AND p.id = ? AND p.deleted_at IS NULL`, tenantID, id)
	dto, err := scanProduct(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	conversions, err := s.listConversions(ctx, s.db, tenantID, id)
	if err != nil {
		return nil, err
	}
	dto.UnitConversions = conversions
	return &dto, nil
}

// CreateProduct inserts a product, its default SKU and conversions in one tx.
func (s *Store) CreateProduct(ctx context.Context, actor audit.Actor, in ProductInput) (*ProductDTO, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin create product: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	productID := s.ids.Next()
	custom, err := marshalJSON(in.CustomFields)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO md_product
		    (id, tenant_id, code, name, category_id, product_type, base_unit_id,
		     brand, model, spec, detail_note, barcode_default, track_batch, track_serial,
		     shelf_life_days, low_safe_stock, high_safe_stock, enabled, custom_fields)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		productID, actor.TenantID, in.Code, in.Name, nullableID(in.CategoryID),
		in.ProductType, in.BaseUnitID, nullString(in.Brand), nullString(in.Model),
		nullString(in.Spec), nullString(in.DetailNote), nullString(in.BarcodeDefault), boolToInt(in.TrackBatch),
		boolToInt(in.TrackSerial), nullableIntPtr(in.ShelfLifeDays),
		dec.FormatQty(in.LowSafeStock), nullableDecimal(in.HighSafeStock), boolToInt(enabled), custom,
	); err != nil {
		return nil, wrapDB(err, "insert product")
	}
	skuID := s.ids.Next()
	if err := insertDefaultSKU(ctx, tx, actor.TenantID, productID, skuID, in); err != nil {
		return nil, err
	}
	if err := insertConversions(ctx, tx, s.ids, actor.TenantID, productID, in.UnitConversions); err != nil {
		return nil, err
	}
	after, err := getProductTx(ctx, tx, actor.TenantID, productID)
	if err != nil {
		return nil, err
	}
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: audit.ActionCreate, EntityType: "md_product", EntityID: productID, After: after,
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit create product: %w", err)
	}
	return after, nil
}

// UpdateProduct updates a product, its default SKU and conversions in one tx.
func (s *Store) UpdateProduct(ctx context.Context, actor audit.Actor, id int64, before *ProductDTO, in ProductInput) (*ProductDTO, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin update product: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var enabled any
	if in.Enabled != nil {
		enabled = boolToInt(*in.Enabled)
	}
	custom, err := marshalJSON(in.CustomFields)
	if err != nil {
		return nil, err
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE md_product
		SET code = ?, name = ?, category_id = ?, product_type = ?, base_unit_id = ?,
		    brand = ?, model = ?, spec = ?, detail_note = ?, barcode_default = ?,
		    track_batch = ?, track_serial = ?, shelf_life_days = ?, low_safe_stock = ?,
		    high_safe_stock = ?, enabled = COALESCE(?, enabled), custom_fields = ?
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`,
		in.Code, in.Name, nullableID(in.CategoryID), in.ProductType, in.BaseUnitID,
		nullString(in.Brand), nullString(in.Model), nullString(in.Spec),
		nullString(in.DetailNote), nullString(in.BarcodeDefault),
		boolToInt(in.TrackBatch), boolToInt(in.TrackSerial),
		nullableIntPtr(in.ShelfLifeDays), dec.FormatQty(in.LowSafeStock),
		nullableDecimal(in.HighSafeStock), enabled, custom, actor.TenantID, id)
	if err != nil {
		return nil, wrapDB(err, "update product")
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}

	skuID, err := defaultSKUID(ctx, tx, actor.TenantID, id)
	if errors.Is(err, sql.ErrNoRows) {
		skuID = s.ids.Next()
		if err := insertDefaultSKU(ctx, tx, actor.TenantID, id, skuID, in); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	} else if err := updateDefaultSKU(ctx, tx, actor.TenantID, id, skuID, in); err != nil {
		return nil, err
	}

	if in.UnitConversions != nil {
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM md_unit_conversion WHERE tenant_id = ? AND product_id = ?`,
			actor.TenantID, id); err != nil {
			return nil, fmt.Errorf("clear unit conversions: %w", err)
		}
		if err := insertConversions(ctx, tx, s.ids, actor.TenantID, id, in.UnitConversions); err != nil {
			return nil, err
		}
	}

	after, err := getProductTx(ctx, tx, actor.TenantID, id)
	if err != nil {
		return nil, err
	}
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: audit.ActionUpdate, EntityType: "md_product", EntityID: id, Before: before, After: after,
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit update product: %w", err)
	}
	return after, nil
}

func insertDefaultSKU(ctx context.Context, tx *sql.Tx, tenantID, productID, skuID int64, in ProductInput) error {
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO md_product_sku
		    (id, tenant_id, product_id, barcode, unit_id, purchase_price,
		     retail_price, wholesale_price, min_price, is_default)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 1)`,
		skuID, tenantID, productID, nullString(in.BarcodeDefault), in.BaseUnitID,
		dec.FormatCost(in.PurchasePrice), dec.FormatCost(in.RetailPrice),
		dec.FormatCost(in.WholesalePrice), dec.FormatCost(in.MinPrice),
	); err != nil {
		return wrapDB(err, "insert default sku")
	}
	return nil
}

func updateDefaultSKU(ctx context.Context, tx *sql.Tx, tenantID, productID, skuID int64, in ProductInput) error {
	if _, err := tx.ExecContext(ctx, `
		UPDATE md_product_sku
		SET barcode = ?, unit_id = ?, purchase_price = ?, retail_price = ?,
		    wholesale_price = ?, min_price = ?, is_default = 1
		WHERE tenant_id = ? AND id = ? AND product_id = ?`,
		nullString(in.BarcodeDefault), in.BaseUnitID, dec.FormatCost(in.PurchasePrice),
		dec.FormatCost(in.RetailPrice), dec.FormatCost(in.WholesalePrice),
		dec.FormatCost(in.MinPrice), tenantID, skuID, productID); err != nil {
		return wrapDB(err, "update default sku")
	}
	return nil
}

func defaultSKUID(ctx context.Context, tx *sql.Tx, tenantID, productID int64) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `
		SELECT id FROM md_product_sku
		WHERE tenant_id = ? AND product_id = ? AND is_default = 1 AND deleted_at IS NULL
		ORDER BY id LIMIT 1`, tenantID, productID).Scan(&id)
	if err != nil {
		return 0, err
	}
	return id, nil
}

func insertConversions(ctx context.Context, tx *sql.Tx, ids interface{ Next() int64 }, tenantID, productID int64, in []UnitConversionInput) error {
	for _, conv := range in {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO md_unit_conversion (id, tenant_id, product_id, unit_id, ratio_to_base)
			VALUES (?, ?, ?, ?, ?)`,
			ids.Next(), tenantID, productID, conv.UnitID, dec.FormatQty(conv.RatioToBase),
		); err != nil {
			return wrapDB(err, "insert unit conversion")
		}
	}
	return nil
}

func getProductTx(ctx context.Context, tx *sql.Tx, tenantID, id int64) (*ProductDTO, error) {
	row := tx.QueryRowContext(ctx, productSelect+`
		WHERE p.tenant_id = ? AND p.id = ? AND p.deleted_at IS NULL`, tenantID, id)
	dto, err := scanProduct(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	conversions, err := listConversionsTx(ctx, tx, tenantID, id)
	if err != nil {
		return nil, err
	}
	dto.UnitConversions = conversions
	return &dto, nil
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func (s *Store) listConversions(ctx context.Context, q queryer, tenantID, productID int64) ([]UnitConversionDTO, error) {
	return listConversionsQ(ctx, q, tenantID, productID)
}

func listConversionsTx(ctx context.Context, tx *sql.Tx, tenantID, productID int64) ([]UnitConversionDTO, error) {
	return listConversionsQ(ctx, tx, tenantID, productID)
}

func listConversionsQ(ctx context.Context, q queryer, tenantID, productID int64) ([]UnitConversionDTO, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT conv.unit_id, u.name, conv.ratio_to_base
		FROM md_unit_conversion conv
		JOIN md_unit u ON u.id = conv.unit_id AND u.tenant_id = conv.tenant_id
		WHERE conv.tenant_id = ? AND conv.product_id = ?
		ORDER BY conv.id`, tenantID, productID)
	if err != nil {
		return nil, fmt.Errorf("list unit conversions: %w", err)
	}
	defer rows.Close()
	out := make([]UnitConversionDTO, 0)
	for rows.Next() {
		var (
			unitID int64
			name   string
			ratio  string
		)
		if err := rows.Scan(&unitID, &name, &ratio); err != nil {
			return nil, fmt.Errorf("scan unit conversion: %w", err)
		}
		ratioDec, err := dec.FromDB(ratio)
		if err != nil {
			return nil, err
		}
		out = append(out, UnitConversionDTO{
			UnitID:      idString(unitID),
			UnitName:    name,
			RatioToBase: dec.FormatQty(ratioDec),
		})
	}
	return out, rows.Err()
}

func scanProduct(row scanner) (ProductDTO, error) {
	var (
		id             int64
		code           string
		name           string
		categoryID     sql.NullInt64
		categoryName   sql.NullString
		productType    string
		baseUnitID     int64
		baseUnitName   string
		brand          sql.NullString
		model          sql.NullString
		spec           sql.NullString
		detailNote     sql.NullString
		barcodeDefault sql.NullString
		trackBatch     int
		trackSerial    int
		shelfLifeDays  sql.NullInt64
		lowSafe        string
		highSafe       sql.NullString
		enabled        int
		custom         []byte
		skuID          int64
		purchasePrice  sql.NullString
		retailPrice    sql.NullString
		wholesalePrice sql.NullString
		minPrice       sql.NullString
	)
	if err := row.Scan(&id, &code, &name, &categoryID, &categoryName,
		&productType, &baseUnitID, &baseUnitName, &brand, &model, &spec, &detailNote,
		&barcodeDefault, &trackBatch, &trackSerial, &shelfLifeDays, &lowSafe, &highSafe,
		&enabled, &custom,
		&skuID, &purchasePrice, &retailPrice, &wholesalePrice, &minPrice); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ProductDTO{}, sql.ErrNoRows
		}
		return ProductDTO{}, fmt.Errorf("scan product: %w", err)
	}
	lowDec, err := dec.FromDB(lowSafe)
	if err != nil {
		return ProductDTO{}, err
	}
	dto := ProductDTO{
		ID:              idString(id),
		Code:            code,
		Name:            name,
		CategoryID:      int64Ptr(categoryID),
		CategoryName:    strPtr(categoryName),
		ProductType:     productType,
		BaseUnitID:      idString(baseUnitID),
		BaseUnitName:    baseUnitName,
		Brand:           strPtr(brand),
		Model:           strPtr(model),
		Spec:            strPtr(spec),
		DetailNote:      strPtr(detailNote),
		BarcodeDefault:  strPtr(barcodeDefault),
		TrackBatch:      trackBatch == 1,
		TrackSerial:     trackSerial == 1,
		ShelfLifeDays:   intPtr(shelfLifeDays),
		LowSafeStock:    dec.FormatQty(lowDec),
		HighSafeStock:   nil,
		Enabled:         enabled == 1,
		CustomFields:    decodeJSON(custom),
		DefaultSKUID:    idString(skuID),
		PurchasePrice:   "0.000000",
		RetailPrice:     "0.000000",
		WholesalePrice:  "0.000000",
		MinPrice:        "0.000000",
		UnitConversions: []UnitConversionDTO{},
	}
	if highSafe.Valid {
		d, err := dec.FromDB(highSafe.String)
		if err != nil {
			return ProductDTO{}, err
		}
		s := dec.FormatQty(d)
		dto.HighSafeStock = &s
	}
	if skuID != 0 {
		if dto.PurchasePrice, err = formatNullDecimal(purchasePrice); err != nil {
			return ProductDTO{}, err
		}
		if dto.RetailPrice, err = formatNullDecimal(retailPrice); err != nil {
			return ProductDTO{}, err
		}
		if dto.WholesalePrice, err = formatNullDecimal(wholesalePrice); err != nil {
			return ProductDTO{}, err
		}
		if dto.MinPrice, err = formatNullDecimal(minPrice); err != nil {
			return ProductDTO{}, err
		}
	}
	return dto, nil
}

func formatNullDecimal(v sql.NullString) (string, error) {
	if !v.Valid {
		return "0.000000", nil
	}
	d, err := dec.FromDB(v.String)
	if err != nil {
		return "", err
	}
	return dec.FormatCost(d), nil
}

func nullableID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

func nullableIntPtr(v *int) any {
	if v == nil {
		return nil
	}
	return *v
}

func nullableDecimal(v *decimal.Decimal) any {
	if v == nil {
		return nil
	}
	return dec.FormatQty(*v)
}

func intPtr(v sql.NullInt64) *int {
	if !v.Valid {
		return nil
	}
	n := int(v.Int64)
	return &n
}
