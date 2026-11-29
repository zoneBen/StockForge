package masterdata

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/httpx"
)

const partnerPriceFrom = `
	FROM md_partner_price pp
	JOIN md_partner p ON p.tenant_id = pp.tenant_id AND p.id = pp.partner_id
	JOIN md_product pr ON pr.tenant_id = pp.tenant_id AND pr.id = pp.product_id AND pr.deleted_at IS NULL
	LEFT JOIN md_product_sku s ON s.tenant_id = pp.tenant_id AND s.id = pp.sku_id`

// ListPartnerPrices returns a page of partner price tiers.
func (s *Store) ListPartnerPrices(ctx context.Context, tenantID int64, partnerIDs []string, restricted bool, f PartnerPriceFilter, page httpx.Pagination) ([]PartnerPriceDTO, int64, error) {
	where := []string{"pp.tenant_id = ?", "pp.deleted_at IS NULL"}
	args := []any{tenantID}
	appendInClause(&where, &args, "pp.partner_id", partnerIDs, restricted)
	if f.PartnerID != 0 {
		where = append(where, "pp.partner_id = ?")
		args = append(args, f.PartnerID)
	}
	if f.ProductID != 0 {
		where = append(where, "pp.product_id = ?")
		args = append(args, f.ProductID)
	}
	if q := strings.TrimSpace(f.Q); q != "" {
		like := "%" + q + "%"
		where = append(where, "(p.name LIKE ? OR p.code LIKE ? OR pr.name LIKE ? OR pr.code LIKE ?)")
		args = append(args, like, like, like, like)
	}
	whereSQL := " WHERE " + strings.Join(where, " AND ")
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*)`+partnerPriceFrom+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count partner prices: %w", err)
	}
	queryArgs := append(append([]any{}, args...), page.PageSize, page.Offset())
	rows, err := s.db.QueryContext(ctx, `
		SELECT pp.id, pp.partner_id, p.name, pp.product_id, pr.code, pr.name, COALESCE(pr.spec, ''),
		       pp.sku_id, COALESCE(s.barcode, ''), pp.min_qty, pp.price,
		       pp.valid_from, pp.valid_to, pp.enabled, pp.updated_at`+partnerPriceFrom+whereSQL+`
		ORDER BY p.name, pr.code, pp.sku_id, pp.min_qty
		LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list partner prices: %w", err)
	}
	defer rows.Close()
	out := make([]PartnerPriceDTO, 0, page.PageSize)
	for rows.Next() {
		item, err := scanPartnerPrice(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, item)
	}
	return out, total, rows.Err()
}

// GetPartnerPrice loads one tier.
func (s *Store) GetPartnerPrice(ctx context.Context, tenantID, id int64) (*PartnerPriceDTO, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT pp.id, pp.partner_id, p.name, pp.product_id, pr.code, pr.name, COALESCE(pr.spec, ''),
		       pp.sku_id, COALESCE(s.barcode, ''), pp.min_qty, pp.price,
		       pp.valid_from, pp.valid_to, pp.enabled, pp.updated_at`+partnerPriceFrom+`
		WHERE pp.tenant_id = ? AND pp.id = ? AND pp.deleted_at IS NULL`, tenantID, id)
	item, err := scanPartnerPrice(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// CreatePartnerPrice inserts a tier and audits it.
func (s *Store) CreatePartnerPrice(ctx context.Context, actor audit.Actor, in PartnerPriceInput, partnerID, productID, skuID int64, minQty, price decimal.Decimal, from, to *time.Time) (*PartnerPriceDTO, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	id := s.ids.Next()
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO md_partner_price
		    (id, tenant_id, partner_id, product_id, sku_id, min_qty, price, valid_from, valid_to, enabled)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, actor.TenantID, partnerID, productID, skuID, minQty.String(), price.String(),
		nullDate(from), nullDate(to), enabled); err != nil {
		return nil, wrapDB(err, "insert partner price")
	}
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: audit.ActionCreate, EntityType: "md_partner_price", EntityID: id,
		After: map[string]any{"partner_id": partnerID, "product_id": productID, "sku_id": skuID, "min_qty": minQty.String(), "price": price.String()},
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetPartnerPrice(ctx, actor.TenantID, id)
}

// UpdatePartnerPrice edits a tier.
func (s *Store) UpdatePartnerPrice(ctx context.Context, actor audit.Actor, id int64, in PartnerPriceInput, partnerID, productID, skuID int64, minQty, price decimal.Decimal, from, to *time.Time) (*PartnerPriceDTO, error) {
	before, err := s.GetPartnerPrice(ctx, actor.TenantID, id)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE md_partner_price
		SET partner_id = ?, product_id = ?, sku_id = ?, min_qty = ?, price = ?,
		    valid_from = ?, valid_to = ?, enabled = ?
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`,
		partnerID, productID, skuID, minQty.String(), price.String(), nullDate(from), nullDate(to), enabled,
		actor.TenantID, id)
	if err != nil {
		return nil, wrapDB(err, "update partner price")
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: audit.ActionUpdate, EntityType: "md_partner_price", EntityID: id,
		Before: before, After: map[string]any{"partner_id": partnerID, "product_id": productID, "sku_id": skuID, "min_qty": minQty.String(), "price": price.String(), "enabled": enabled},
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetPartnerPrice(ctx, actor.TenantID, id)
}

// DeletePartnerPrice soft-deletes a tier.
func (s *Store) DeletePartnerPrice(ctx context.Context, actor audit.Actor, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `
		UPDATE md_partner_price SET deleted_at = ? WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`,
		s.now.Now(), actor.TenantID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: "DELETE", EntityType: "md_partner_price", EntityID: id,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

// ResolvePartnerPrice picks the best tier for a quantity/date.
func (s *Store) ResolvePartnerPrice(ctx context.Context, tenantID, partnerID, productID, skuID int64, quantity decimal.Decimal, date time.Time) (*PartnerPriceDTO, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT pp.id, pp.partner_id, p.name, pp.product_id, pr.code, pr.name, COALESCE(pr.spec, ''),
		       pp.sku_id, COALESCE(s.barcode, ''), pp.min_qty, pp.price,
		       pp.valid_from, pp.valid_to, pp.enabled, pp.updated_at`+partnerPriceFrom+`
		WHERE pp.tenant_id = ? AND pp.partner_id = ? AND pp.product_id = ?
		  AND (pp.sku_id = ? OR pp.sku_id = 0)
		  AND pp.enabled = 1 AND pp.deleted_at IS NULL AND pp.min_qty <= ?
		  AND (pp.valid_from IS NULL OR pp.valid_from <= ?)
		  AND (pp.valid_to IS NULL OR pp.valid_to >= ?)
		ORDER BY (pp.sku_id = ?) DESC, pp.min_qty DESC
		LIMIT 1`, tenantID, partnerID, productID, skuID, quantity.String(), date, date, skuID)
	item, err := scanPartnerPrice(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func scanPartnerPrice(scanner interface{ Scan(dest ...any) error }) (PartnerPriceDTO, error) {
	var (
		item               PartnerPriceDTO
		id, partnerID      int64
		productID, skuID   int64
		minQty, price      string
		validFrom, validTo sql.NullTime
		enabled            int
		updatedAt          time.Time
	)
	if err := scanner.Scan(&id, &partnerID, &item.PartnerName, &productID, &item.ProductCode, &item.ProductName,
		&item.Spec, &skuID, &item.SKUBarcode, &minQty, &price, &validFrom, &validTo, &enabled, &updatedAt); err != nil {
		return PartnerPriceDTO{}, err
	}
	qty, err := dec.FromDB(minQty)
	if err != nil {
		return PartnerPriceDTO{}, err
	}
	amount, err := dec.FromDB(price)
	if err != nil {
		return PartnerPriceDTO{}, err
	}
	item.ID = idString(id)
	item.PartnerID = idString(partnerID)
	item.ProductID = idString(productID)
	item.SKUID = idString(skuID)
	item.MinQty = dec.FormatQty(qty)
	item.Price = dec.FormatCost(amount)
	item.Enabled = enabled == 1
	item.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	if validFrom.Valid {
		v := validFrom.Time.UTC().Format("2006-01-02")
		item.ValidFrom = &v
	}
	if validTo.Valid {
		v := validTo.Time.UTC().Format("2006-01-02")
		item.ValidTo = &v
	}
	return item, nil
}

func nullDate(value *time.Time) any {
	if value == nil {
		return nil
	}
	return value.UTC().Format("2006-01-02")
}
