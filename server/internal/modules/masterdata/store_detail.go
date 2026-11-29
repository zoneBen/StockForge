package masterdata

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/dec"
)

// primaryImageFiles returns the chosen primary image file id per product.
// Products without a live image are absent from the map.
func (s *Store) primaryImageFiles(ctx context.Context, tenantID int64, productIDs []int64) (map[int64]int64, error) {
	out := make(map[int64]int64, len(productIDs))
	if len(productIDs) == 0 {
		return out, nil
	}
	placeholders := make([]string, len(productIDs))
	args := make([]any, 0, len(productIDs)+1)
	args = append(args, tenantID)
	for i, id := range productIDs {
		placeholders[i] = "?"
		args = append(args, id)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.product_id, m.file_id
		FROM md_product_media m
		JOIN sys_file f ON f.id = m.file_id AND f.tenant_id = m.tenant_id AND f.deleted_at IS NULL
		WHERE m.tenant_id = ? AND m.media_type = 'IMAGE' AND m.deleted_at IS NULL
		  AND m.product_id IN (`+strings.Join(placeholders, ",")+`)
		ORDER BY m.product_id, m.is_primary DESC, m.sort_order, m.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("primary product images: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var productID, fileID int64
		if err := rows.Scan(&productID, &fileID); err != nil {
			return nil, fmt.Errorf("scan primary product image: %w", err)
		}
		if _, seen := out[productID]; !seen {
			out[productID] = fileID
		}
	}
	return out, rows.Err()
}

// ProductStockByWarehouse sums inv_stock_balance across SKUs per warehouse for
// one product. The optional warehouse scope limits which rows are visible. The
// returned total is the sum of the visible rows. This is a read-only query;
// masterdata never writes inventory.
func (s *Store) ProductStockByWarehouse(ctx context.Context, tenantID, productID int64, warehouseIDs []string, restricted bool) ([]ProductStockDTO, string, error) {
	clause, scopeArgs := stockScopeFilter(warehouseIDs, restricted)
	args := make([]any, 0, len(scopeArgs)+2)
	args = append(args, tenantID, productID)
	args = append(args, scopeArgs...)
	rows, err := s.db.QueryContext(ctx, `
		SELECT w.id, w.name, SUM(b.quantity)
		FROM inv_stock_balance b
		JOIN md_warehouse w ON w.id = b.warehouse_id AND w.tenant_id = b.tenant_id
		WHERE b.tenant_id = ? AND b.product_id = ?`+clause+`
		GROUP BY w.id, w.code, w.name
		HAVING SUM(b.quantity) <> 0
		ORDER BY w.code, w.id`, args...)
	if err != nil {
		return nil, "0", fmt.Errorf("product stock by warehouse: %w", err)
	}
	defer rows.Close()
	out := make([]ProductStockDTO, 0)
	total := decimal.Zero
	for rows.Next() {
		var (
			warehouseID int64
			name        string
			quantity    string
		)
		if err := rows.Scan(&warehouseID, &name, &quantity); err != nil {
			return nil, "0", fmt.Errorf("scan product stock: %w", err)
		}
		qty, err := dec.FromDB(quantity)
		if err != nil {
			return nil, "0", err
		}
		total = total.Add(qty)
		out = append(out, ProductStockDTO{
			WarehouseID:   idString(warehouseID),
			WarehouseName: name,
			Quantity:      dec.FormatQty(qty),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, "0", fmt.Errorf("product stock rows: %w", err)
	}
	return out, dec.FormatQty(total), nil
}

// stockScopeFilter builds the warehouse-scope predicate. A restricted caller
// with no visible warehouse gets an always-false clause.
func stockScopeFilter(warehouseIDs []string, restricted bool) (string, []any) {
	if !restricted {
		return "", nil
	}
	if len(warehouseIDs) == 0 {
		return " AND 1 = 0", nil
	}
	placeholders := make([]string, len(warehouseIDs))
	args := make([]any, len(warehouseIDs))
	for i, id := range warehouseIDs {
		placeholders[i] = "?"
		args[i] = id
	}
	return " AND b.warehouse_id IN (" + strings.Join(placeholders, ",") + ")", args
}

// ProductComponents returns the lines of the product's active BOM.
func (s *Store) ProductComponents(ctx context.Context, tenantID, productID int64) ([]ProductComponentDTO, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.id, p.code, p.name, p.spec, u.name, l.qty_per, l.scrap_rate,
		       l.is_optional, l.remark
		FROM mfg_bom b
		JOIN mfg_bom_line l ON l.bom_id = b.id AND l.tenant_id = b.tenant_id
		JOIN md_product p ON p.id = l.component_product_id AND p.tenant_id = l.tenant_id
		JOIN md_unit u ON u.id = l.unit_id AND u.tenant_id = l.tenant_id
		WHERE b.tenant_id = ? AND b.product_id = ? AND b.status = 'ACTIVE'
		  AND b.deleted_at IS NULL
		ORDER BY l.line_no, l.id`, tenantID, productID)
	if err != nil {
		return nil, fmt.Errorf("product bom components: %w", err)
	}
	defer rows.Close()

	out := make([]ProductComponentDTO, 0)
	for rows.Next() {
		var (
			componentID int64
			code        string
			name        string
			spec        sql.NullString
			unit        string
			qtyPer      string
			scrapRate   string
			isOptional  int
			remark      sql.NullString
		)
		if err := rows.Scan(&componentID, &code, &name, &spec, &unit, &qtyPer,
			&scrapRate, &isOptional, &remark); err != nil {
			return nil, fmt.Errorf("scan product bom component: %w", err)
		}
		qty, err := dec.FromDB(qtyPer)
		if err != nil {
			return nil, err
		}
		scrap, err := dec.FromDB(scrapRate)
		if err != nil {
			return nil, err
		}
		out = append(out, ProductComponentDTO{
			ProductID:  idString(componentID),
			Code:       code,
			Name:       name,
			Spec:       strPtr(spec),
			Unit:       unit,
			QtyPer:     dec.FormatQty(qty),
			ScrapRate:  dec.Format(scrap, 4),
			IsOptional: isOptional == 1,
			Remark:     strPtr(remark),
		})
	}
	return out, rows.Err()
}

// RecentSales returns the last 20 approved sales lines for a product, filtered
// by the per-document-type partner data scope. An empty clause means the caller
// may not see any sales rows.
func (s *Store) RecentSales(ctx context.Context, tenantID, productID int64, deliveryIDs []string, deliveryRestricted bool, retailIDs []string, retailRestricted bool) ([]ProductRecentSaleDTO, error) {
	clause, scopeArgs := recentSalesScopeClause(deliveryIDs, deliveryRestricted, retailIDs, retailRestricted)
	if clause == "" {
		return []ProductRecentSaleDTO{}, nil
	}
	args := make([]any, 0, len(scopeArgs)+2)
	args = append(args, tenantID, productID)
	args = append(args, scopeArgs...)
	rows, err := s.db.QueryContext(ctx, `
		SELECT d.id, d.doc_no, d.doc_type, d.doc_date, COALESCE(p.name, ''),
		       l.quantity, u.name, l.unit_price, l.amount
		FROM biz_document_line l
		JOIN biz_document d ON d.id = l.document_id AND d.tenant_id = l.tenant_id
		LEFT JOIN md_partner p ON p.id = d.partner_id AND p.tenant_id = d.tenant_id
		JOIN md_unit u ON u.id = l.unit_id AND u.tenant_id = l.tenant_id
		WHERE l.tenant_id = ? AND l.product_id = ?
		  AND d.deleted_at IS NULL
		  AND d.doc_type IN ('SALES_DELIVERY', 'RETAIL_SALE')
		  AND d.status IN ('APPROVED', 'COMPLETED', 'PARTIALLY_COMPLETED')
		  AND `+clause+`
		ORDER BY d.doc_date DESC, l.id DESC
		LIMIT 20`, args...)
	if err != nil {
		return nil, fmt.Errorf("product recent sales: %w", err)
	}
	defer rows.Close()

	out := make([]ProductRecentSaleDTO, 0)
	for rows.Next() {
		var (
			documentID  int64
			docNo       string
			docType     string
			docDate     time.Time
			partnerName string
			quantity    string
			unit        string
			unitPrice   string
			amount      string
		)
		if err := rows.Scan(&documentID, &docNo, &docType, &docDate, &partnerName,
			&quantity, &unit, &unitPrice, &amount); err != nil {
			return nil, fmt.Errorf("scan product recent sale: %w", err)
		}
		qty, err := dec.FromDB(quantity)
		if err != nil {
			return nil, err
		}
		price, err := dec.FromDB(unitPrice)
		if err != nil {
			return nil, err
		}
		value, err := dec.FromDB(amount)
		if err != nil {
			return nil, err
		}
		out = append(out, ProductRecentSaleDTO{
			DocumentID:  idString(documentID),
			DocNo:       docNo,
			DocType:     docType,
			DocDate:     docDate.Format("2006-01-02"),
			PartnerName: partnerName,
			Quantity:    dec.FormatQty(qty),
			Unit:        unit,
			UnitPrice:   dec.FormatCost(price),
			Amount:      dec.FormatAmount(value),
		})
	}
	return out, rows.Err()
}

// ProductAssetCounts returns live media and attachment counts for a product.
func (s *Store) ProductAssetCounts(ctx context.Context, tenantID, productID int64) (mediaCount, attachmentCount int, err error) {
	err = s.db.QueryRowContext(ctx, `
		SELECT
		  (SELECT COUNT(*) FROM md_product_media
		   WHERE tenant_id = ? AND product_id = ? AND deleted_at IS NULL),
		  (SELECT COUNT(*) FROM md_product_attachment
		   WHERE tenant_id = ? AND product_id = ? AND deleted_at IS NULL)`,
		tenantID, productID, tenantID, productID).Scan(&mediaCount, &attachmentCount)
	if err != nil {
		return 0, 0, fmt.Errorf("product asset counts: %w", err)
	}
	return mediaCount, attachmentCount, nil
}

// recentSalesScopeClause builds the doc-type/partner filter for recent sales.
// It returns an empty clause when no document type is visible.
func recentSalesScopeClause(deliveryIDs []string, deliveryRestricted bool, retailIDs []string, retailRestricted bool) (string, []any) {
	clauses := make([]string, 0, 2)
	args := make([]any, 0)
	if clause, ids := scopedDocType("SALES_DELIVERY", deliveryIDs, deliveryRestricted); clause != "" {
		clauses = append(clauses, clause)
		args = append(args, ids...)
	}
	if clause, ids := scopedDocType("RETAIL_SALE", retailIDs, retailRestricted); clause != "" {
		clauses = append(clauses, clause)
		args = append(args, ids...)
	}
	if len(clauses) == 0 {
		return "", args
	}
	return "(" + strings.Join(clauses, " OR ") + ")", args
}

func scopedDocType(docType string, partnerIDs []string, restricted bool) (string, []any) {
	if !restricted {
		return "d.doc_type = '" + docType + "'", nil
	}
	if len(partnerIDs) == 0 {
		return "", nil
	}
	placeholders := make([]string, len(partnerIDs))
	args := make([]any, len(partnerIDs))
	for i, id := range partnerIDs {
		placeholders[i] = "?"
		args[i] = id
	}
	return "(d.doc_type = '" + docType + "' AND d.partner_id IN (" + strings.Join(placeholders, ",") + "))", args
}
