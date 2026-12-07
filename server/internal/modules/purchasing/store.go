package purchasing

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/idgen"
)

// ErrNotFound is returned when a document is missing or out of scope.
var ErrNotFound = errors.New("purchasing: not found")

// ErrVersionConflict is returned when the optimistic-lock version is stale.
var ErrVersionConflict = errors.New("purchasing: version conflict")

// ErrQuantityConflict is returned when a source-line quantity would go
// negative (e.g. a double reversal).
var ErrQuantityConflict = errors.New("purchasing: source quantity conflict")

// Store persists documents and their lines.
type Store struct {
	db  *sql.DB
	ids *idgen.Generator
	now clock.Clock
}

// NewStore builds a store.
func NewStore(db *sql.DB, ids *idgen.Generator, now clock.Clock) *Store {
	if now == nil {
		now = clock.System{}
	}
	return &Store{db: db, ids: ids, now: now}
}

const documentSelect = `
	SELECT d.id, d.tenant_id, d.doc_type, d.doc_no, d.doc_date,
	       d.partner_id, COALESCE(p.name, ''),
	       d.warehouse_id, COALESCE(w.name, ''),
	       d.status, d.fulfillment_status,
	       d.source_doc_id, COALESCE(d.source_doc_no, ''),
	       d.total_qty, d.total_amount, d.discount_amount, d.tax_amount,
	       d.paid_amount, d.debt_amount, d.custom_fields,
	       d.remark,
	       COALESCE(d.logistics_company, ''), COALESCE(d.logistics_no, ''),
	       COALESCE(d.recipient_name, ''), COALESCE(d.recipient_phone, ''),
	       COALESCE(d.recipient_company, ''), COALESCE(d.recipient_address, ''),
	       d.shipping_fee,
	       d.created_by, COALESCE(cu.display_name, ''),
	       d.approved_by, COALESCE(au.display_name, ''), d.approved_at,
	       d.salesperson_id, COALESCE(su.display_name, ''),
	       d.handler_id, COALESCE(hu.display_name, ''),
	       d.fin_account_id, COALESCE(fa.name, ''),
	       d.version, d.updated_at
	FROM biz_document d
	LEFT JOIN md_partner p ON p.tenant_id = d.tenant_id AND p.id = d.partner_id
	LEFT JOIN md_warehouse w ON w.tenant_id = d.tenant_id AND w.id = d.warehouse_id
	LEFT JOIN sys_user cu ON cu.tenant_id = d.tenant_id AND cu.id = d.created_by
	LEFT JOIN sys_user au ON au.tenant_id = d.tenant_id AND au.id = d.approved_by
	LEFT JOIN sys_user su ON su.tenant_id = d.tenant_id AND su.id = d.salesperson_id
	LEFT JOIN sys_user hu ON hu.tenant_id = d.tenant_id AND hu.id = d.handler_id
	LEFT JOIN fin_account fa ON fa.tenant_id = d.tenant_id AND fa.id = d.fin_account_id`

// NextID returns a new application id.
func (s *Store) NextID() int64 { return s.ids.Next() }

// ListDocuments returns a page of document headers.
func (s *Store) ListDocuments(ctx context.Context, tenantID int64, warehouseIDs []string, wRestricted bool, partnerIDs []string, pRestricted bool, f ListFilter, page httpx.Pagination) ([]Document, int64, error) {
	where := []string{"d.tenant_id = ?", "d.deleted_at IS NULL"}
	args := []any{tenantID}
	appendIn(&where, &args, "d.warehouse_id", warehouseIDs, wRestricted)
	appendIn(&where, &args, "d.partner_id", partnerIDs, pRestricted)
	if f.DocType != "" {
		where = append(where, "d.doc_type = ?")
		args = append(args, f.DocType)
	}
	if f.Status != "" {
		where = append(where, "d.status = ?")
		args = append(args, f.Status)
	}
	if f.PartnerID != 0 {
		where = append(where, "d.partner_id = ?")
		args = append(args, f.PartnerID)
	}
	if f.WarehouseID != 0 {
		where = append(where, "d.warehouse_id = ?")
		args = append(args, f.WarehouseID)
	}
	if f.From != nil {
		where = append(where, "d.doc_date >= ?")
		args = append(args, *f.From)
	}
	if f.To != nil {
		where = append(where, "d.doc_date <= ?")
		args = append(args, *f.To)
	}
	if f.Q != "" {
		like := "%" + strings.TrimSpace(f.Q) + "%"
		where = append(where, "(d.doc_no LIKE ? OR p.name LIKE ? OR d.remark LIKE ?)")
		args = append(args, like, like, like)
	}
	whereSQL := " WHERE " + strings.Join(where, " AND ")

	var total int64
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM biz_document d
		LEFT JOIN md_partner p ON p.tenant_id = d.tenant_id AND p.id = d.partner_id`+whereSQL,
		args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count documents: %w", err)
	}
	queryArgs := append(append([]any{}, args...), page.PageSize, page.Offset())
	rows, err := s.db.QueryContext(ctx, documentSelect+whereSQL+`
		ORDER BY d.doc_date DESC, d.id DESC
		LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list documents: %w", err)
	}
	defer rows.Close()
	out := make([]Document, 0, page.PageSize)
	for rows.Next() {
		doc, err := scanDocument(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, doc)
	}
	return out, total, rows.Err()
}

// HasDownstream reports whether sourceID has a downstream document, a
// manufacturing work order, consumed inbound lots or unattributable legacy
// ledger rows. These are exactly the dependencies that make inventory reversal
// fail, so unapprove/void enforcement matches can_unapprove. Finance
// allocations are checked separately (ensureNoFinanceAllocations).
func (s *Store) HasDownstream(ctx context.Context, q queryer, tenantID, sourceID int64) (bool, error) {
	blockers, err := s.documentUnapproveBlockers(ctx, q, tenantID, []int64{sourceID}, false)
	if err != nil {
		return false, err
	}
	reason := blockers[sourceID]
	return reason != "" && reason != UnapproveBlockedFinance, nil
}

// DocumentUnapproveBlockers returns the unapprove blocker of each requested
// document id. Only ids with a blocker appear in the map. The result uses one
// batched query per blocker category, so a list page never performs per-row
// lookups.
//
// Inventory blockers only consider lots whose inbound posting cycle is still
// active. A lot left behind by a reversed cycle (for example after
// approve -> unapprove -> re-approve) is not a dependency of the current
// reversal and must not hide the unapprove button.
func (s *Store) DocumentUnapproveBlockers(ctx context.Context, tenantID int64, ids []int64) (map[int64]string, error) {
	return s.documentUnapproveBlockers(ctx, s.db, tenantID, ids, true)
}

func (s *Store) documentUnapproveBlockers(ctx context.Context, q queryer, tenantID int64, ids []int64, includeFinance bool) (map[int64]string, error) {
	unique := uniqueIDs(ids)
	if len(unique) == 0 {
		return map[int64]string{}, nil
	}
	placeholders := make([]string, len(unique))
	for i := range unique {
		placeholders[i] = "?"
	}
	in := strings.Join(placeholders, ",")
	idsList := idsArgs(unique)

	downstreamArgs := make([]any, 0, len(unique)*2+2)
	downstreamArgs = append(downstreamArgs, tenantID)
	downstreamArgs = append(downstreamArgs, idsList...)
	downstreamArgs = append(downstreamArgs, tenantID)
	downstreamArgs = append(downstreamArgs, idsList...)
	downstream, err := queryIDSet(ctx, q, "downstream", `
		SELECT DISTINCT source_doc_id FROM biz_document
		WHERE tenant_id = ? AND source_doc_id IN (`+in+`)
		  AND doc_type <> 'COURIER_FEE'
		  AND status <> 'VOID' AND deleted_at IS NULL
		UNION
		SELECT DISTINCT source_doc_id FROM mfg_work_order
		WHERE tenant_id = ? AND source_doc_id IN (`+in+`) AND deleted_at IS NULL`,
		downstreamArgs...)
	if err != nil {
		return nil, err
	}

	inventoryArgs := append([]any{tenantID}, idsList...)
	inventory, err := queryIDSet(ctx, q, "inventory", `
		SELECT DISTINCT lot.in_document_id
		FROM inv_stock_lot lot
		LEFT JOIN inv_stock_ledger l ON l.tenant_id = lot.tenant_id AND l.id = lot.in_ledger_id
		LEFT JOIN inv_stock_posting p ON p.tenant_id = l.tenant_id AND p.id = l.posting_id
		WHERE lot.tenant_id = ? AND lot.in_document_id IN (`+in+`)
		  AND lot.remaining_qty < lot.received_qty
		  AND (p.id IS NULL OR p.reversed_at IS NULL)`,
		inventoryArgs...)
	if err != nil {
		return nil, err
	}

	historical, err := queryIDSet(ctx, q, "historical", `
		SELECT DISTINCT l.document_id
		FROM inv_stock_ledger l
		LEFT JOIN inv_stock_lot lot ON lot.tenant_id = l.tenant_id AND lot.in_ledger_id = l.id
		LEFT JOIN inv_stock_posting p ON p.tenant_id = l.tenant_id AND p.id = l.posting_id
		WHERE l.tenant_id = ? AND l.document_id IN (`+in+`)
		  AND l.direction = 1 AND lot.id IS NULL AND l.reversal_of_id IS NULL
		  AND (
		    (p.id IS NOT NULL AND p.reversed_at IS NULL)
		    OR (p.id IS NULL AND NOT EXISTS (
		        SELECT 1 FROM inv_stock_posting p2
		        WHERE p2.tenant_id = l.tenant_id AND p2.document_id = l.document_id
		          AND p2.reversed_at IS NULL))
		  )`,
		inventoryArgs...)
	if err != nil {
		return nil, err
	}

	finance := map[int64]bool{}
	if includeFinance {
		finance, err = queryIDSet(ctx, q, "finance", `
			SELECT DISTINCT a.bill_id
			FROM fin_payment_allocation a
			JOIN fin_payment p ON p.tenant_id = a.tenant_id AND p.id = a.payment_id
			WHERE a.tenant_id = ? AND a.bill_id IN (`+in+`)
			  AND p.status = 'APPROVED' AND p.deleted_at IS NULL`,
			inventoryArgs...)
		if err != nil {
			return nil, err
		}
	}

	return mergeUnapproveBlockers(downstream, inventory, historical, finance), nil
}

// queryIDSet runs a query returning a single id column and returns the ids as
// a set, keeping the blocker SQL above free of repeated scan loops.
func queryIDSet(ctx context.Context, q queryer, label, query string, args ...any) (map[int64]bool, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("check %s blockers: %w", label, err)
	}
	defer rows.Close()
	out := make(map[int64]bool)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan %s blocker: %w", label, err)
		}
		out[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// mergeUnapproveBlockers maps blocked ids to their reason using the priority
// DOWNSTREAM > INVENTORY > HISTORICAL > FINANCE.
func mergeUnapproveBlockers(downstream, inventory, historical, finance map[int64]bool) map[int64]string {
	out := make(map[int64]string, len(downstream)+len(inventory)+len(historical)+len(finance))
	for id := range finance {
		out[id] = UnapproveBlockedFinance
	}
	for id := range historical {
		out[id] = UnapproveBlockedHistorical
	}
	for id := range inventory {
		out[id] = UnapproveBlockedInventory
	}
	for id := range downstream {
		out[id] = UnapproveBlockedDownstream
	}
	return out
}

// uniqueIDs deduplicates and drops zero ids while preserving input order.
func uniqueIDs(ids []int64) []int64 {
	seen := make(map[int64]struct{}, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func idsArgs(ids []int64) []any {
	out := make([]any, len(ids))
	for i, id := range ids {
		out[i] = id
	}
	return out
}

// HasActiveFinanceAllocations reports whether an approved receipt/payment is
// still allocated against billID. Unapproving/voiding the bill would otherwise
// erase paid_amount/debt_amount maintained by the finance module.
func (s *Store) HasActiveFinanceAllocations(ctx context.Context, q queryer, tenantID, billID int64) (bool, error) {
	var count int
	if err := q.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM fin_payment_allocation a
		JOIN fin_payment p ON p.tenant_id = a.tenant_id AND p.id = a.payment_id
		WHERE a.tenant_id = ? AND a.bill_id = ?
		  AND p.status = 'APPROVED' AND p.deleted_at IS NULL`,
		tenantID, billID).Scan(&count); err != nil {
		return false, fmt.Errorf("check finance allocations: %w", err)
	}
	return count > 0, nil
}

// DocumentType returns only the doc_type of a document. It is used to enforce
// the per-type permission before loading the full (scoped) document.
func (s *Store) DocumentType(ctx context.Context, tenantID, id int64) (string, error) {
	var docType string
	err := s.db.QueryRowContext(ctx, `
		SELECT doc_type FROM biz_document
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, tenantID, id).Scan(&docType)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("read document type: %w", err)
	}
	return docType, nil
}

// GetDocument loads one document header.
func (s *Store) GetDocument(ctx context.Context, q queryer, tenantID, id int64, lock bool) (*Document, error) {
	query := documentSelect + `
		WHERE d.tenant_id = ? AND d.id = ? AND d.deleted_at IS NULL`
	if lock {
		// Only lock the document row; the joined sys_user lookups must not be
		// locked by a document transition.
		query += " FOR UPDATE OF d"
	}
	doc, err := scanDocument(q.QueryRowContext(ctx, query, tenantID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &doc, nil
}

const lineSelect = `
	SELECT l.id, l.line_no, l.product_id, p.code, p.name, p.spec,
	       l.sku_id, l.unit_id, u.name, u.decimals, COALESCE(bu.decimals, u.decimals),
	       l.quantity, l.base_quantity,
	       l.unit_price, l.amount, l.warehouse_id,
	       l.target_warehouse_id, COALESCE(tw.name, ''),
	       l.batch_no, l.remark, l.source_line_id,
	       l.fulfilled_quantity, l.returned_quantity, l.counted_quantity
	FROM biz_document_line l
	JOIN md_product p ON p.tenant_id = l.tenant_id AND p.id = l.product_id
	JOIN md_unit u ON u.tenant_id = l.tenant_id AND u.id = l.unit_id
	LEFT JOIN md_unit bu ON bu.tenant_id = l.tenant_id AND bu.id = p.base_unit_id
	LEFT JOIN md_warehouse tw ON tw.tenant_id = l.tenant_id AND tw.id = l.target_warehouse_id`

// LoadLines returns the document lines in line order.
func (s *Store) LoadLines(ctx context.Context, q queryer, tenantID, documentID int64) ([]Line, error) {
	return s.loadLines(ctx, q, tenantID, documentID, false)
}

// LoadLinesForUpdate locks and returns the document lines in line order.
func (s *Store) LoadLinesForUpdate(ctx context.Context, q queryer, tenantID, documentID int64) ([]Line, error) {
	return s.loadLines(ctx, q, tenantID, documentID, true)
}

func (s *Store) loadLines(ctx context.Context, q queryer, tenantID, documentID int64, lock bool) ([]Line, error) {
	query := lineSelect + `
		WHERE l.tenant_id = ? AND l.document_id = ?
		ORDER BY l.line_no`
	if lock {
		query += " FOR UPDATE"
	}
	rows, err := q.QueryContext(ctx, query, tenantID, documentID)
	if err != nil {
		return nil, fmt.Errorf("load document lines: %w", err)
	}
	defer rows.Close()
	out := make([]Line, 0)
	for rows.Next() {
		var (
			line        Line
			spec        sql.NullString
			skuID       sql.NullInt64
			quantity    string
			unitDec     int
			baseUnitDec int
			baseQty     string
			unitPrice   string
			amount      string
			targetWH    sql.NullInt64
			targetName  sql.NullString
			batchNo     sql.NullString
			remark      sql.NullString
			sourceLine  sql.NullInt64
			fulfilled   string
			returned    string
			counted     sql.NullString
		)
		if err := rows.Scan(&line.ID, &line.LineNo, &line.ProductID, &line.ProductCode,
			&line.ProductName, &spec, &skuID, &line.UnitID, &line.UnitName,
			&unitDec, &baseUnitDec,
			&quantity, &baseQty, &unitPrice, &amount, &line.WarehouseID,
			&targetWH, &targetName, &batchNo, &remark, &sourceLine,
			&fulfilled, &returned, &counted); err != nil {
			return nil, fmt.Errorf("scan document line: %w", err)
		}
		line.Spec = spec.String
		line.UnitDecimals = unitDec
		line.BaseUnitDecimals = baseUnitDec
		if skuID.Valid {
			line.SKUID = skuID.Int64
		}
		if targetWH.Valid {
			line.TargetWarehouseID = targetWH.Int64
		}
		line.TargetWarehouseName = targetName.String
		line.BatchNo = batchNo.String
		line.Remark = remark.String
		if sourceLine.Valid {
			line.SourceLineID = sourceLine.Int64
		}
		var err error
		if line.Quantity, err = dec.FromDB(quantity); err != nil {
			return nil, err
		}
		if line.BaseQuantity, err = dec.FromDB(baseQty); err != nil {
			return nil, err
		}
		if line.UnitPrice, err = dec.FromDB(unitPrice); err != nil {
			return nil, err
		}
		if line.Amount, err = dec.FromDB(amount); err != nil {
			return nil, err
		}
		if line.FulfilledQuantity, err = dec.FromDB(fulfilled); err != nil {
			return nil, err
		}
		if line.ReturnedQuantity, err = dec.FromDB(returned); err != nil {
			return nil, err
		}
		if counted.Valid {
			v, err := dec.FromDB(counted.String)
			if err != nil {
				return nil, err
			}
			line.CountedQuantity = &v
		}
		out = append(out, line)
	}
	return out, rows.Err()
}

// LockSourceLines locks every line of a source document and returns it by id.
func (s *Store) LockSourceLines(ctx context.Context, tx *sql.Tx, tenantID, documentID int64) (map[int64]SourceLine, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT id, product_id, COALESCE(sku_id, 0), unit_id,
		       quantity, base_quantity, fulfilled_quantity, returned_quantity
		FROM biz_document_line
		WHERE tenant_id = ? AND document_id = ?
		ORDER BY id
		FOR UPDATE`, tenantID, documentID)
	if err != nil {
		return nil, fmt.Errorf("lock source lines: %w", err)
	}
	defer rows.Close()
	out := make(map[int64]SourceLine)
	for rows.Next() {
		var (
			line      SourceLine
			quantity  string
			baseQty   string
			fulfilled string
			returned  string
		)
		if err := rows.Scan(&line.ID, &line.ProductID, &line.SKUID, &line.UnitID,
			&quantity, &baseQty, &fulfilled, &returned); err != nil {
			return nil, fmt.Errorf("scan source line: %w", err)
		}
		var err error
		if line.Quantity, err = dec.FromDB(quantity); err != nil {
			return nil, err
		}
		if line.BaseQuantity, err = dec.FromDB(baseQty); err != nil {
			return nil, err
		}
		if line.Fulfilled, err = dec.FromDB(fulfilled); err != nil {
			return nil, err
		}
		if line.Returned, err = dec.FromDB(returned); err != nil {
			return nil, err
		}
		out[line.ID] = line
	}
	return out, rows.Err()
}

// NextDocNo reserves and formats the next document number in the current tx.
func (s *Store) NextDocNo(ctx context.Context, tx *sql.Tx, tenantID int64, docType, period, prefix string) (string, error) {
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sys_doc_sequence (tenant_id, doc_type, period, next_no)
		VALUES (?, ?, ?, 1)
		ON DUPLICATE KEY UPDATE next_no = next_no + 1`,
		tenantID, docType, period); err != nil {
		return "", fmt.Errorf("advance doc sequence: %w", err)
	}
	var next int64
	if err := tx.QueryRowContext(ctx, `
		SELECT next_no FROM sys_doc_sequence
		WHERE tenant_id = ? AND doc_type = ? AND period = ?
		FOR UPDATE`, tenantID, docType, period).Scan(&next); err != nil {
		return "", fmt.Errorf("read doc sequence: %w", err)
	}
	return fmt.Sprintf("%s-%s-%05d", prefix, period, next), nil
}

// InsertDocument inserts a draft header.
func (s *Store) InsertDocument(ctx context.Context, tx *sql.Tx, doc *Document) error {
	fulfillment := doc.FulfillmentStatus
	if fulfillment == "" {
		fulfillment = FulfillmentNone
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO biz_document
		    (id, tenant_id, doc_type, doc_no, doc_date, partner_id, warehouse_id,
		     status, fulfillment_status, source_doc_id, source_doc_no,
		     total_qty, total_amount, discount_amount, tax_amount, paid_amount, debt_amount,
		     custom_fields, remark, logistics_company, logistics_no, recipient_name,
		     recipient_phone, recipient_company, recipient_address, shipping_fee,
		     created_by, salesperson_id, handler_id, fin_account_id, version)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		doc.ID, doc.TenantID, doc.DocType, doc.DocNo, doc.DocDate, nullableID(doc.PartnerID),
		nullableID(doc.WarehouseID), doc.Status, fulfillment, nullableID(doc.SourceDocID),
		nullString(doc.SourceDocNo), dec.FormatQty(doc.TotalQty),
		dec.FormatAmount(doc.TotalAmount), dec.FormatAmount(doc.Discount),
		dec.FormatAmount(doc.Tax), dec.FormatAmount(doc.PaidAmount),
		dec.FormatAmount(doc.DebtAmount), customFieldsJSON(doc.PaymentMethod),
		nullString(doc.Remark), nullString(doc.LogisticsCompany), nullString(doc.LogisticsNo),
		nullString(doc.RecipientName), nullString(doc.RecipientPhone),
		nullString(doc.RecipientCompany), nullString(doc.RecipientAddress),
		dec.FormatAmount(doc.ShippingFee), doc.CreatedBy, nullableIDPtr(doc.SalespersonID),
		nullableIDPtr(doc.HandlerID), nullableID(doc.AccountID), doc.Version)
	if err != nil {
		return fmt.Errorf("insert document: %w", err)
	}
	return nil
}

// InsertLines inserts all document lines.
func (s *Store) InsertLines(ctx context.Context, tx *sql.Tx, tenantID, documentID, fallbackWarehouseID int64, lines []Line) error {
	for i := range lines {
		line := &lines[i]
		if line.ID == 0 {
			line.ID = s.ids.Next()
		}
		if line.LineNo == 0 {
			line.LineNo = i + 1
		}
		warehouseID := line.WarehouseID
		if warehouseID == 0 {
			warehouseID = fallbackWarehouseID
		}
		var counted any
		if line.CountedQuantity != nil {
			counted = dec.FormatQty(*line.CountedQuantity)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO biz_document_line
			    (id, tenant_id, document_id, line_no, product_id, sku_id, unit_id,
			     quantity, base_quantity, unit_price, tax_rate, amount, warehouse_id,
			     target_warehouse_id, batch_no, remark, source_line_id,
			     fulfilled_quantity, returned_quantity, counted_quantity)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			line.ID, tenantID, documentID, line.LineNo, line.ProductID,
			nullableID(line.SKUID), line.UnitID, dec.FormatQty(line.Quantity),
			dec.FormatQty(line.BaseQuantity), dec.FormatCost(line.UnitPrice),
			dec.FormatAmount(line.Amount), warehouseID, nullableID(line.TargetWarehouseID),
			nullString(line.BatchNo), nullString(line.Remark), nullableID(line.SourceLineID),
			dec.FormatQty(line.FulfilledQuantity), dec.FormatQty(line.ReturnedQuantity),
			counted); err != nil {
			return fmt.Errorf("insert document line: %w", err)
		}
	}
	return nil
}

// DeleteLines removes all lines of a draft.
func (s *Store) DeleteLines(ctx context.Context, tx *sql.Tx, tenantID, documentID int64) error {
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM biz_document_line WHERE tenant_id = ? AND document_id = ?`,
		tenantID, documentID); err != nil {
		return fmt.Errorf("delete document lines: %w", err)
	}
	return nil
}

// UpdateContent updates a draft with the optimistic version guard.
func (s *Store) UpdateContent(ctx context.Context, tx *sql.Tx, doc *Document, expectedVersion int) error {
	fulfillment := doc.FulfillmentStatus
	if fulfillment == "" {
		fulfillment = FulfillmentNone
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE biz_document
		SET doc_date = ?, partner_id = ?, warehouse_id = ?,
		    source_doc_id = ?, source_doc_no = ?, remark = ?,
		    logistics_company = ?, logistics_no = ?, recipient_name = ?,
		    recipient_phone = ?, recipient_company = ?, recipient_address = ?,
		    shipping_fee = ?,
		    total_qty = ?, total_amount = ?, discount_amount = ?, tax_amount = ?,
		    paid_amount = ?, debt_amount = ?, custom_fields = ?,
		    salesperson_id = ?, handler_id = ?, fin_account_id = ?,
		    fulfillment_status = ?, version = version + 1
		WHERE tenant_id = ? AND id = ? AND version = ? AND status = 'DRAFT'`,
		doc.DocDate, nullableID(doc.PartnerID), nullableID(doc.WarehouseID),
		nullableID(doc.SourceDocID), nullString(doc.SourceDocNo), nullString(doc.Remark),
		nullString(doc.LogisticsCompany), nullString(doc.LogisticsNo),
		nullString(doc.RecipientName), nullString(doc.RecipientPhone),
		nullString(doc.RecipientCompany), nullString(doc.RecipientAddress),
		dec.FormatAmount(doc.ShippingFee),
		dec.FormatQty(doc.TotalQty), dec.FormatAmount(doc.TotalAmount),
		dec.FormatAmount(doc.Discount), dec.FormatAmount(doc.Tax),
		dec.FormatAmount(doc.PaidAmount), dec.FormatAmount(doc.DebtAmount),
		customFieldsJSON(doc.PaymentMethod), nullableIDPtr(doc.SalespersonID),
		nullableIDPtr(doc.HandlerID), nullableID(doc.AccountID), fulfillment,
		doc.TenantID, doc.ID, expectedVersion)
	if err != nil {
		return fmt.Errorf("update document: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrVersionConflict
	}
	return nil
}

// UpdateStatus applies a state change and bumps the version. paidAmount is
// optional: nil leaves paid_amount untouched so the finance module's
// allocations survive non-retail transitions; retail documents pass an
// explicit value (total on sale approval, negative total on return approval,
// zero on unapprove/void).
func (s *Store) UpdateStatus(ctx context.Context, tx *sql.Tx, tenantID, id int64, status string, approvedBy *int64, approvedAt *time.Time, debtAmount decimal.Decimal, paidAmount *decimal.Decimal, fulfillmentStatus string) error {
	var approvedByArg any
	var approvedAtArg any
	if approvedBy != nil {
		approvedByArg = *approvedBy
	}
	if approvedAt != nil {
		approvedAtArg = *approvedAt
	}
	if fulfillmentStatus == "" {
		fulfillmentStatus = FulfillmentNone
	}
	setPaid := ""
	args := []any{status, approvedByArg, approvedAtArg, debtAmount.String()}
	if paidAmount != nil {
		setPaid = ", paid_amount = ?"
		args = append(args, dec.FormatAmount(*paidAmount))
	}
	args = append(args, fulfillmentStatus, tenantID, id)
	// #nosec G201 -- setPaid is a fixed literal, never user input.
	query := `UPDATE biz_document
		SET status = ?, approved_by = ?, approved_at = ?, debt_amount = ?` + setPaid + `,
		    fulfillment_status = ?, version = version + 1
		WHERE tenant_id = ? AND id = ?`
	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("update document status: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateLineQuantities applies signed fulfillment/return deltas to a source
// line, refusing any update that would make a quantity negative.
func (s *Store) UpdateLineQuantities(ctx context.Context, tx *sql.Tx, tenantID, lineID int64, fulfilledDelta, returnedDelta decimal.Decimal) error {
	if fulfilledDelta.IsZero() && returnedDelta.IsZero() {
		return nil
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE biz_document_line
		SET fulfilled_quantity = fulfilled_quantity + ?,
		    returned_quantity = returned_quantity + ?
		WHERE tenant_id = ? AND id = ?
		  AND fulfilled_quantity + ? >= 0
		  AND returned_quantity + ? >= 0`,
		fulfilledDelta.String(), returnedDelta.String(), tenantID, lineID,
		fulfilledDelta.String(), returnedDelta.String())
	if err != nil {
		return fmt.Errorf("update source line quantities: %w", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrQuantityConflict
	}
	return nil
}

// UpdateDocumentFulfillment writes an order fulfillment status.
func (s *Store) UpdateDocumentFulfillment(ctx context.Context, tx *sql.Tx, tenantID, id int64, status string) error {
	res, err := tx.ExecContext(ctx, `
		UPDATE biz_document
		SET fulfillment_status = ?, version = version + 1
		WHERE tenant_id = ? AND id = ?`,
		status, tenantID, id)
	if err != nil {
		return fmt.Errorf("update document fulfillment: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateRetailAccountTx persists the finance account resolved during retail
// approval. It does not bump the document version because it is bookkeeping,
// not a client-visible edit.
func (s *Store) UpdateRetailAccountTx(ctx context.Context, tx *sql.Tx, tenantID, documentID, accountID int64) error {
	res, err := tx.ExecContext(ctx, `
		UPDATE biz_document SET fin_account_id = ?
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`,
		nullableID(accountID), tenantID, documentID)
	if err != nil {
		return fmt.Errorf("update retail account: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// SourceLedgerCost returns the latest active ledger unit cost for one source
// line and direction (+1 inbound, -1 outbound). Legacy rows without a posting
// cycle are accepted.
func (s *Store) SourceLedgerCost(ctx context.Context, q queryer, tenantID, documentID, documentLineID int64, direction int) (decimal.Decimal, bool, error) {
	var raw string
	err := q.QueryRowContext(ctx, `
		SELECT l.unit_cost
		FROM inv_stock_ledger l
		LEFT JOIN inv_stock_posting p
		       ON p.tenant_id = l.tenant_id AND p.id = l.posting_id
		WHERE l.tenant_id = ? AND l.document_id = ? AND l.document_line_id = ?
		  AND l.direction = ?
		  AND (l.posting_id IS NULL OR p.reversed_at IS NULL)
		ORDER BY l.id DESC
		LIMIT 1`, tenantID, documentID, documentLineID, direction).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return decimal.Zero, false, nil
	}
	if err != nil {
		return decimal.Zero, false, fmt.Errorf("read source ledger cost: %w", err)
	}
	cost, err := dec.FromDB(raw)
	if err != nil {
		return decimal.Zero, false, err
	}
	return cost, true, nil
}

// RetailAggregate is one (doc_type, payment_method) bucket for the retail
// daily-close report.
type RetailAggregate struct {
	DocType       string
	PaymentMethod string
	Count         int64
	TotalAmount   decimal.Decimal
}

// AggregateRetailDaily sums APPROVED retail sale/return documents for one
// business date, optionally restricted to the data-scoped warehouses.
func (s *Store) AggregateRetailDaily(ctx context.Context, tenantID int64, businessDate time.Time, warehouseIDs []string, wRestricted bool) ([]RetailAggregate, error) {
	where := []string{
		"tenant_id = ?",
		"deleted_at IS NULL",
		"status = ?",
		"doc_date = ?",
		"doc_type IN (?, ?)",
	}
	args := []any{
		tenantID, StatusApproved, businessDate.UTC().Format("2006-01-02"),
		DocTypeRetailSale, DocTypeRetailReturn,
	}
	appendIn(&where, &args, "warehouse_id", warehouseIDs, wRestricted)
	rows, err := s.db.QueryContext(ctx, `
		SELECT doc_type,
		       COALESCE(NULLIF(JSON_UNQUOTE(JSON_EXTRACT(custom_fields, '$.payment_method')), ''), 'CASH') AS payment_method,
		       COUNT(*), COALESCE(SUM(total_amount), 0)
		FROM biz_document
		WHERE `+strings.Join(where, " AND ")+`
		GROUP BY doc_type, payment_method
		ORDER BY doc_type, payment_method`, args...)
	if err != nil {
		return nil, fmt.Errorf("aggregate retail daily close: %w", err)
	}
	defer rows.Close()
	out := make([]RetailAggregate, 0)
	for rows.Next() {
		var (
			bucket RetailAggregate
			total  string
		)
		if err := rows.Scan(&bucket.DocType, &bucket.PaymentMethod, &bucket.Count, &total); err != nil {
			return nil, fmt.Errorf("scan retail daily close: %w", err)
		}
		if bucket.TotalAmount, err = dec.FromDB(total); err != nil {
			return nil, err
		}
		out = append(out, bucket)
	}
	return out, rows.Err()
}

// paymentMethodFromCustomFields reads custom_fields.payment_method, defaulting
// to CASH so legacy/null retail rows still land in the cash drawer.
func paymentMethodFromCustomFields(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		return ""
	}
	value, _ := fields["payment_method"].(string)
	return strings.ToUpper(strings.TrimSpace(value))
}

// customFieldsJSON returns the JSON written to biz_document.custom_fields.
// Only payment_method is owned by this service; nil keeps the column empty for
// non-retail documents.
func customFieldsJSON(paymentMethod string) any {
	method := strings.ToUpper(strings.TrimSpace(paymentMethod))
	if method == "" {
		return nil
	}
	raw, err := json.Marshal(map[string]string{"payment_method": method})
	if err != nil {
		return nil
	}
	return string(raw)
}

type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func scanDocument(row interface{ Scan(dest ...any) error }) (Document, error) {
	var (
		doc             Document
		partnerID       sql.NullInt64
		partner         sql.NullString
		warehouse       sql.NullInt64
		warehouseN      sql.NullString
		sourceID        sql.NullInt64
		sourceNo        sql.NullString
		totalQty        string
		totalAmt        string
		discount        string
		tax             string
		paid            string
		debt            string
		custom          []byte
		remark          sql.NullString
		shippingFee     string
		createdByName   sql.NullString
		approvedBy      sql.NullInt64
		approvedByName  sql.NullString
		approvedAt      sql.NullTime
		salespersonID   sql.NullInt64
		salespersonName sql.NullString
		handlerID       sql.NullInt64
		handlerName     sql.NullString
		accountID       sql.NullInt64
		accountName     sql.NullString
		fulfillment     sql.NullString
	)
	if err := row.Scan(&doc.ID, &doc.TenantID, &doc.DocType, &doc.DocNo, &doc.DocDate,
		&partnerID, &partner, &warehouse, &warehouseN, &doc.Status, &fulfillment,
		&sourceID, &sourceNo, &totalQty, &totalAmt, &discount, &tax, &paid, &debt, &custom,
		&remark, &doc.LogisticsCompany, &doc.LogisticsNo, &doc.RecipientName,
		&doc.RecipientPhone, &doc.RecipientCompany, &doc.RecipientAddress, &shippingFee,
		&doc.CreatedBy, &createdByName, &approvedBy, &approvedByName, &approvedAt,
		&salespersonID, &salespersonName, &handlerID, &handlerName,
		&accountID, &accountName, &doc.Version, &doc.UpdatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Document{}, sql.ErrNoRows
		}
		return Document{}, fmt.Errorf("scan document: %w", err)
	}
	if partnerID.Valid {
		doc.PartnerID = partnerID.Int64
	}
	doc.PartnerName = partner.String
	if warehouse.Valid {
		doc.WarehouseID = warehouse.Int64
	}
	doc.WarehouseName = warehouseN.String
	if sourceID.Valid {
		doc.SourceDocID = sourceID.Int64
	}
	doc.SourceDocNo = sourceNo.String
	doc.FulfillmentStatus = fulfillment.String
	if doc.FulfillmentStatus == "" {
		doc.FulfillmentStatus = FulfillmentNone
	}
	doc.Remark = remark.String
	var err error
	if doc.TotalQty, err = dec.FromDB(totalQty); err != nil {
		return Document{}, err
	}
	if doc.TotalAmount, err = dec.FromDB(totalAmt); err != nil {
		return Document{}, err
	}
	if doc.Discount, err = dec.FromDB(discount); err != nil {
		return Document{}, err
	}
	if doc.Tax, err = dec.FromDB(tax); err != nil {
		return Document{}, err
	}
	if doc.PaidAmount, err = dec.FromDB(paid); err != nil {
		return Document{}, err
	}
	if doc.DebtAmount, err = dec.FromDB(debt); err != nil {
		return Document{}, err
	}
	if doc.ShippingFee, err = dec.FromDB(shippingFee); err != nil {
		return Document{}, err
	}
	doc.PaymentMethod = paymentMethodFromCustomFields(custom)
	doc.CreatedByName = createdByName.String
	if approvedBy.Valid {
		v := approvedBy.Int64
		doc.ApprovedBy = &v
	}
	doc.ApprovedByName = approvedByName.String
	if approvedAt.Valid {
		t := approvedAt.Time.UTC()
		doc.ApprovedAt = &t
	}
	if salespersonID.Valid {
		v := salespersonID.Int64
		doc.SalespersonID = &v
	}
	doc.SalespersonName = salespersonName.String
	if handlerID.Valid {
		v := handlerID.Int64
		doc.HandlerID = &v
	}
	doc.HandlerName = handlerName.String
	if accountID.Valid {
		doc.AccountID = accountID.Int64
	}
	doc.AccountName = accountName.String
	return doc, nil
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

func nullableID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

func nullableIDPtr(id *int64) any {
	if id == nil || *id == 0 {
		return nil
	}
	return *id
}

func nullString(v string) any {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	return v
}
