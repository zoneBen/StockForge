package inventory

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/httpx"
)

// Store executes inventory read queries.
type Store struct {
	db *sql.DB
}

// NewStore builds a store.
func NewStore(db *sql.DB) *Store { return &Store{db: db} }

const stockFrom = `
	FROM inv_stock_balance b
	JOIN md_product p ON p.tenant_id = b.tenant_id AND p.id = b.product_id AND p.deleted_at IS NULL
	LEFT JOIN md_product_sku s ON s.tenant_id = b.tenant_id AND s.id = b.sku_id
	JOIN md_warehouse w ON w.tenant_id = b.tenant_id AND w.id = b.warehouse_id
	JOIN md_unit u ON u.tenant_id = b.tenant_id AND u.id = COALESCE(s.unit_id, p.base_unit_id)`

// ListStock returns a page of stock balances.
func (s *Store) ListStock(ctx context.Context, tenantID int64, warehouseIDs []string, restricted bool, f StockFilter, page httpx.Pagination) ([]StockDTO, int64, error) {
	where := []string{"b.tenant_id = ?"}
	args := []any{tenantID}
	appendIn(&where, &args, "b.warehouse_id", warehouseIDs, restricted)
	if f.ProductID != 0 {
		where = append(where, "b.product_id = ?")
		args = append(args, f.ProductID)
	}
	if f.WarehouseID != 0 {
		where = append(where, "b.warehouse_id = ?")
		args = append(args, f.WarehouseID)
	}
	if f.Q != "" {
		like := likeArg(f.Q)
		where = append(where, "(p.code LIKE ? OR p.name LIKE ? OR p.spec LIKE ? OR s.barcode LIKE ?)")
		args = append(args, like, like, like, like)
	}
	whereSQL := " WHERE " + strings.Join(where, " AND ")

	var total int64
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*)"+stockFrom+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count stock: %w", err)
	}
	queryArgs := append(append([]any{}, args...), page.PageSize, page.Offset())
	rows, err := s.db.QueryContext(ctx, `
		SELECT b.product_id, p.code, p.name, p.spec, b.sku_id, s.barcode,
		       b.warehouse_id, w.code, w.name,
		       COALESCE(s.unit_id, p.base_unit_id), u.name,
		       b.quantity, b.avg_cost, b.updated_at`+stockFrom+whereSQL+`
		ORDER BY p.code, b.sku_id, b.warehouse_id
		LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list stock: %w", err)
	}
	defer rows.Close()
	out := make([]StockDTO, 0, page.PageSize)
	for rows.Next() {
		var (
			productID     int64
			productCode   string
			productName   string
			spec          sql.NullString
			skuID         int64
			skuBarcode    sql.NullString
			warehouseID   int64
			warehouseCode string
			warehouseName string
			unitID        int64
			unitName      string
			quantity      string
			avgCost       string
			updatedAt     time.Time
		)
		if err := rows.Scan(&productID, &productCode, &productName, &spec, &skuID, &skuBarcode,
			&warehouseID, &warehouseCode, &warehouseName, &unitID, &unitName,
			&quantity, &avgCost, &updatedAt); err != nil {
			return nil, 0, fmt.Errorf("scan stock: %w", err)
		}
		qty, err := dec.FromDB(quantity)
		if err != nil {
			return nil, 0, err
		}
		cost, err := dec.FromDB(avgCost)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, StockDTO{
			ProductID:     idString(productID),
			ProductCode:   productCode,
			ProductName:   productName,
			Spec:          nullStringPtr(spec),
			SKUID:         idString(skuID),
			SKUBarcode:    nullStringPtr(skuBarcode),
			WarehouseID:   idString(warehouseID),
			WarehouseCode: warehouseCode,
			WarehouseName: warehouseName,
			UnitID:        idString(unitID),
			UnitName:      unitName,
			Quantity:      dec.FormatQty(qty),
			AvgCost:       dec.FormatCost(cost),
			StockAmount:   dec.FormatAmount(qty.Mul(cost)),
			UpdatedAt:     updatedAt.UTC().Format(time.RFC3339),
		})
	}
	return out, total, rows.Err()
}

// ListLedger returns a page of ledger rows, newest first.
func (s *Store) ListLedger(ctx context.Context, tenantID int64, warehouseIDs []string, restricted bool, f LedgerFilter, page httpx.Pagination) ([]LedgerDTO, int64, error) {
	where := []string{"l.tenant_id = ?", "p.deleted_at IS NULL"}
	args := []any{tenantID}
	appendIn(&where, &args, "l.warehouse_id", warehouseIDs, restricted)
	if f.ProductID != 0 {
		where = append(where, "l.product_id = ?")
		args = append(args, f.ProductID)
	}
	if f.WarehouseID != 0 {
		where = append(where, "l.warehouse_id = ?")
		args = append(args, f.WarehouseID)
	}
	if f.From != nil {
		where = append(where, "l.occurred_at >= ?")
		args = append(args, *f.From)
	}
	if f.To != nil {
		where = append(where, "l.occurred_at < ?")
		args = append(args, *f.To)
	}
	if f.DocType != "" {
		where = append(where, "d.doc_type = ?")
		args = append(args, f.DocType)
	}
	if f.Direction != 0 {
		where = append(where, "l.direction = ?")
		args = append(args, f.Direction)
	}
	if f.Q != "" {
		like := likeArg(f.Q)
		where = append(where, "(d.doc_no LIKE ? OR p.code LIKE ? OR p.name LIKE ?)")
		args = append(args, like, like, like)
	}
	whereSQL := " WHERE " + strings.Join(where, " AND ")

	from := `
	FROM inv_stock_ledger l
	JOIN md_product p ON p.tenant_id = l.tenant_id AND p.id = l.product_id
	JOIN md_warehouse w ON w.tenant_id = l.tenant_id AND w.id = l.warehouse_id
	LEFT JOIN biz_document d ON d.tenant_id = l.tenant_id AND d.id = l.document_id`

	var total int64
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*)"+from+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count ledger: %w", err)
	}
	queryArgs := append(append([]any{}, args...), page.PageSize, page.Offset())
	rows, err := s.db.QueryContext(ctx, `
		SELECT l.id, l.occurred_at, l.document_id, COALESCE(d.doc_no, ''), COALESCE(d.doc_type, ''),
		       l.product_id, p.code, p.name, l.sku_id, l.warehouse_id, w.name,
		       l.biz_type, l.direction, l.quantity, l.unit_cost, l.amount, l.batch_no`+from+whereSQL+`
		ORDER BY l.occurred_at DESC, l.id DESC
		LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list ledger: %w", err)
	}
	defer rows.Close()
	out := make([]LedgerDTO, 0, page.PageSize)
	for rows.Next() {
		var (
			id            int64
			occurredAt    time.Time
			documentID    int64
			docNo         string
			docType       string
			productID     int64
			productCode   string
			productName   string
			skuID         int64
			warehouseID   int64
			warehouseName string
			bizType       string
			direction     int
			quantity      string
			unitCost      string
			amount        string
			batchNo       string
		)
		if err := rows.Scan(&id, &occurredAt, &documentID, &docNo, &docType,
			&productID, &productCode, &productName, &skuID, &warehouseID, &warehouseName,
			&bizType, &direction, &quantity, &unitCost, &amount, &batchNo); err != nil {
			return nil, 0, fmt.Errorf("scan ledger: %w", err)
		}
		qty, err := dec.FromDB(quantity)
		if err != nil {
			return nil, 0, err
		}
		cost, err := dec.FromDB(unitCost)
		if err != nil {
			return nil, 0, err
		}
		amt, err := dec.FromDB(amount)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, LedgerDTO{
			ID:            idString(id),
			OccurredAt:    occurredAt.UTC().Format(time.RFC3339),
			DocumentID:    idString(documentID),
			DocNo:         docNo,
			DocType:       docType,
			ProductID:     idString(productID),
			ProductCode:   productCode,
			ProductName:   productName,
			SKUID:         idString(skuID),
			WarehouseID:   idString(warehouseID),
			WarehouseName: warehouseName,
			BizType:       bizType,
			Direction:     direction,
			Quantity:      dec.FormatQty(qty),
			UnitCost:      dec.FormatCost(cost),
			Amount:        dec.FormatAmount(amt),
			BatchNo:       batchNo,
		})
	}
	return out, total, rows.Err()
}

func appendIn(where *[]string, args *[]any, col string, ids []string, restricted bool) {
	if !restricted {
		return
	}
	if len(ids) == 0 {
		*where = append(*where, "1 = 0")
		return
	}
	placeholders := make([]string, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		*args = append(*args, id)
	}
	*where = append(*where, col+" IN ("+strings.Join(placeholders, ",")+")")
}

func likeArg(q string) string { return "%" + strings.TrimSpace(q) + "%" }

func idString(id int64) string { return fmt.Sprintf("%d", id) }

func nullStringPtr(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	s := v.String
	return &s
}
