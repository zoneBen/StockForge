package inventory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/dec"
)

// traceDocRow is the header data needed for authorization and display.
type traceDocRow struct {
	ID            int64
	DocNo         string
	DocType       string
	DocDate       time.Time
	Status        string
	WarehouseID   int64
	WarehouseName string
	SourceDocID   int64
}

// traceLineRow is one document line joined with display fields.
type traceLineRow struct {
	ID          int64
	LineNo      int
	ProductID   int64
	ProductCode string
	ProductName string
	SKUID       int64
	UnitName    string
	Quantity    decimal.Decimal
	BatchNo     string
	WarehouseID int64
}

// traceLedgerRow is one ledger row of the active posting cycle.
type traceLedgerRow struct {
	ID        int64
	LineID    int64
	Direction int
	Quantity  decimal.Decimal
	UnitCost  decimal.Decimal
	Amount    decimal.Decimal
	BatchNo   string
}

// traceSourceRow is one lot consumed by an outbound line of the traced document.
type traceSourceRow struct {
	LotID             int64
	OutLineID         int64
	Quantity          decimal.Decimal
	SourceUnitCost    decimal.Decimal
	SourceAmount      decimal.Decimal
	AllocatedUnitCost decimal.Decimal
	AllocatedAmount   decimal.Decimal
	BatchNo           string
	OriginType        string
	OriginLotID       int64
	InLedgerID        int64
	InDocumentID      int64
	InDocumentLineID  int64
	DocID             int64
	DocNo             string
	DocType           string
	DocDate           *time.Time
	WarehouseID       int64
	SourceDocID       int64
}

// traceConsumedRow is one outbound consumption of a line of the traced
// (inbound) document.
type traceConsumedRow struct {
	InLineID        int64
	OutDocumentID   int64
	OutLineID       int64
	Quantity        decimal.Decimal
	AllocatedAmount decimal.Decimal
	DocNo           string
	DocType         string
	DocDate         time.Time
	WarehouseID     int64
}

// traceLotRow is the lot metadata needed to expand an origin chain.
type traceLotRow struct {
	ID               int64
	BatchNo          string
	OriginType       string
	UnitCost         decimal.Decimal
	InLedgerID       int64
	InDocumentID     int64
	InDocumentLineID int64
	OriginLotID      int64
}

// traceComponentRow is one component lot consumed by a production document of
// the work order behind a PRODUCTION_RECEIPT.
type traceComponentRow struct {
	LotID             int64
	Quantity          decimal.Decimal
	SourceUnitCost    decimal.Decimal
	AllocatedAmount   decimal.Decimal
	BatchNo           string
	OriginType        string
	OriginLotID       int64
	InLedgerID        int64
	InDocumentID      int64
	InDocumentLineID  int64
	DocID             int64
	DocNo             string
	DocType           string
	DocDate           *time.Time
	WarehouseID       int64
	SourceDocID       int64
	OutDocumentLineID int64
}

// TraceDocument loads one document header. It returns (nil, nil) when missing.
func (s *Store) TraceDocument(ctx context.Context, tenantID, documentID int64) (*traceDocRow, error) {
	var (
		doc           traceDocRow
		docDate       time.Time
		warehouseID   sql.NullInt64
		warehouseName sql.NullString
		sourceDocID   sql.NullInt64
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT d.id, d.doc_no, d.doc_type, d.doc_date, d.status,
		       d.warehouse_id, w.name, d.source_doc_id
		FROM biz_document d
		LEFT JOIN md_warehouse w ON w.tenant_id = d.tenant_id AND w.id = d.warehouse_id
		WHERE d.tenant_id = ? AND d.id = ? AND d.deleted_at IS NULL`,
		tenantID, documentID).Scan(&doc.ID, &doc.DocNo, &doc.DocType, &docDate, &doc.Status,
		&warehouseID, &warehouseName, &sourceDocID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load trace document: %w", err)
	}
	doc.DocDate = docDate
	if warehouseID.Valid {
		doc.WarehouseID = warehouseID.Int64
	}
	if warehouseName.Valid {
		doc.WarehouseName = warehouseName.String
	}
	if sourceDocID.Valid {
		doc.SourceDocID = sourceDocID.Int64
	}
	return &doc, nil
}

// TraceLines loads the traced document lines.
func (s *Store) TraceLines(ctx context.Context, tenantID, documentID int64) ([]traceLineRow, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT l.id, l.line_no, l.product_id, p.code, p.name,
		       COALESCE(l.sku_id, 0), COALESCE(u.name, ''), l.quantity,
		       COALESCE(l.batch_no, ''), COALESCE(l.warehouse_id, 0)
		FROM biz_document_line l
		JOIN md_product p ON p.tenant_id = l.tenant_id AND p.id = l.product_id
		LEFT JOIN md_product_sku s ON s.tenant_id = l.tenant_id AND s.id = l.sku_id
		LEFT JOIN md_unit u ON u.tenant_id = l.tenant_id
		     AND u.id = COALESCE(s.unit_id, p.base_unit_id)
		WHERE l.tenant_id = ? AND l.document_id = ?
		ORDER BY l.line_no, l.id`, tenantID, documentID)
	if err != nil {
		return nil, fmt.Errorf("load trace lines: %w", err)
	}
	defer rows.Close()
	out := make([]traceLineRow, 0)
	for rows.Next() {
		var (
			line     traceLineRow
			quantity string
		)
		if err := rows.Scan(&line.ID, &line.LineNo, &line.ProductID, &line.ProductCode,
			&line.ProductName, &line.SKUID, &line.UnitName, &quantity,
			&line.BatchNo, &line.WarehouseID); err != nil {
			return nil, fmt.Errorf("scan trace line: %w", err)
		}
		if line.Quantity, err = dec.FromDB(quantity); err != nil {
			return nil, err
		}
		out = append(out, line)
	}
	return out, rows.Err()
}

// ActivePosting returns the latest unreversed posting id, or 0 when none.
func (s *Store) ActivePosting(ctx context.Context, tenantID, documentID int64) (int64, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `
		SELECT id FROM inv_stock_posting
		WHERE tenant_id = ? AND document_id = ? AND reversed_at IS NULL
		ORDER BY id DESC
		LIMIT 1`, tenantID, documentID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("load active posting: %w", err)
	}
	return id, nil
}

// TraceLedgerRows loads the ledger rows of one posting cycle.
func (s *Store) TraceLedgerRows(ctx context.Context, tenantID, documentID, postingID int64) ([]traceLedgerRow, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, document_line_id, direction, quantity, unit_cost, amount, batch_no
		FROM inv_stock_ledger
		WHERE tenant_id = ? AND document_id = ? AND posting_id = ?
		ORDER BY id`, tenantID, documentID, postingID)
	if err != nil {
		return nil, fmt.Errorf("load trace ledger: %w", err)
	}
	defer rows.Close()
	out := make([]traceLedgerRow, 0)
	for rows.Next() {
		var (
			entry    traceLedgerRow
			quantity string
			unitCost string
			amount   string
		)
		if err := rows.Scan(&entry.ID, &entry.LineID, &entry.Direction, &quantity,
			&unitCost, &amount, &entry.BatchNo); err != nil {
			return nil, fmt.Errorf("scan trace ledger: %w", err)
		}
		if entry.Quantity, err = dec.FromDB(quantity); err != nil {
			return nil, err
		}
		if entry.UnitCost, err = dec.FromDB(unitCost); err != nil {
			return nil, err
		}
		if entry.Amount, err = dec.FromDB(amount); err != nil {
			return nil, err
		}
		out = append(out, entry)
	}
	return out, rows.Err()
}

// TraceOutboundConsumptions loads the effective lot sources of an outbound
// document in its active posting cycle.
func (s *Store) TraceOutboundConsumptions(ctx context.Context, tenantID, documentID, postingID int64) ([]traceSourceRow, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.lot_id, c.out_document_line_id, c.quantity,
		       c.source_unit_cost, c.source_amount,
		       c.allocated_unit_cost, c.allocated_amount,
		       l.batch_no, l.origin_type, COALESCE(l.origin_lot_id, 0),
		       COALESCE(l.in_ledger_id, 0),
		       COALESCE(c.in_document_id, 0), COALESCE(c.in_document_line_id, 0),
		       COALESCE(d.id, 0), COALESCE(d.doc_no, ''), COALESCE(d.doc_type, ''),
		       d.doc_date, COALESCE(d.warehouse_id, 0), COALESCE(d.source_doc_id, 0)
		FROM inv_lot_consumption c
		JOIN inv_stock_lot l ON l.tenant_id = c.tenant_id AND l.id = c.lot_id
		JOIN inv_stock_ledger ol ON ol.tenant_id = c.tenant_id
		     AND ol.id = c.out_ledger_id AND ol.posting_id = ?
		LEFT JOIN biz_document d ON d.tenant_id = c.tenant_id AND d.id = c.in_document_id
		WHERE c.tenant_id = ? AND c.out_document_id = ? AND c.reversed_at IS NULL
		ORDER BY c.id`, postingID, tenantID, documentID)
	if err != nil {
		return nil, fmt.Errorf("load trace sources: %w", err)
	}
	defer rows.Close()
	out := make([]traceSourceRow, 0)
	for rows.Next() {
		var (
			row       traceSourceRow
			quantity  string
			srcCost   string
			srcAmount string
			allocCost string
			allocAmt  string
			docDate   sql.NullTime
		)
		if err := rows.Scan(&row.LotID, &row.OutLineID, &quantity,
			&srcCost, &srcAmount, &allocCost, &allocAmt,
			&row.BatchNo, &row.OriginType, &row.OriginLotID, &row.InLedgerID,
			&row.InDocumentID, &row.InDocumentLineID,
			&row.DocID, &row.DocNo, &row.DocType, &docDate, &row.WarehouseID,
			&row.SourceDocID); err != nil {
			return nil, fmt.Errorf("scan trace source: %w", err)
		}
		if row.Quantity, err = dec.FromDB(quantity); err != nil {
			return nil, err
		}
		if row.SourceUnitCost, err = dec.FromDB(srcCost); err != nil {
			return nil, err
		}
		if row.SourceAmount, err = dec.FromDB(srcAmount); err != nil {
			return nil, err
		}
		if row.AllocatedUnitCost, err = dec.FromDB(allocCost); err != nil {
			return nil, err
		}
		if row.AllocatedAmount, err = dec.FromDB(allocAmt); err != nil {
			return nil, err
		}
		if docDate.Valid {
			date := docDate.Time
			row.DocDate = &date
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// TraceInboundConsumptions loads the outbound documents that consumed the lots
// created by the traced (inbound) document.
func (s *Store) TraceInboundConsumptions(ctx context.Context, tenantID, documentID, postingID int64) ([]traceConsumedRow, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.in_document_line_id, c.out_document_id, c.out_document_line_id,
		       c.quantity, c.allocated_amount,
		       d.doc_no, d.doc_type, d.doc_date, COALESCE(d.warehouse_id, 0)
		FROM inv_lot_consumption c
		JOIN inv_stock_ledger il ON il.tenant_id = c.tenant_id
		     AND il.id = c.in_ledger_id AND il.posting_id = ?
		JOIN biz_document d ON d.tenant_id = c.tenant_id AND d.id = c.out_document_id
		WHERE c.tenant_id = ? AND c.in_document_id = ? AND c.reversed_at IS NULL
		ORDER BY c.id`, postingID, tenantID, documentID)
	if err != nil {
		return nil, fmt.Errorf("load trace consumers: %w", err)
	}
	defer rows.Close()
	out := make([]traceConsumedRow, 0)
	for rows.Next() {
		var (
			row      traceConsumedRow
			quantity string
			amount   string
			docDate  time.Time
		)
		if err := rows.Scan(&row.InLineID, &row.OutDocumentID, &row.OutLineID,
			&quantity, &amount, &row.DocNo, &row.DocType, &docDate, &row.WarehouseID); err != nil {
			return nil, fmt.Errorf("scan trace consumer: %w", err)
		}
		if row.Quantity, err = dec.FromDB(quantity); err != nil {
			return nil, err
		}
		if row.AllocatedAmount, err = dec.FromDB(amount); err != nil {
			return nil, err
		}
		row.DocDate = docDate
		out = append(out, row)
	}
	return out, rows.Err()
}

// TraceLot loads one lot. It returns (nil, nil) when the lot does not exist.
func (s *Store) TraceLot(ctx context.Context, tenantID, lotID int64) (*traceLotRow, error) {
	var (
		lot      traceLotRow
		unitCost string
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT id, batch_no, origin_type, unit_cost,
		       COALESCE(in_ledger_id, 0), COALESCE(in_document_id, 0),
		       COALESCE(in_document_line_id, 0), COALESCE(origin_lot_id, 0)
		FROM inv_stock_lot
		WHERE tenant_id = ? AND id = ?`, tenantID, lotID).Scan(
		&lot.ID, &lot.BatchNo, &lot.OriginType, &unitCost,
		&lot.InLedgerID, &lot.InDocumentID, &lot.InDocumentLineID, &lot.OriginLotID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load trace lot: %w", err)
	}
	if lot.UnitCost, err = dec.FromDB(unitCost); err != nil {
		return nil, err
	}
	return &lot, nil
}

// TraceProductionComponents loads the component lots consumed by the issue and
// return documents of a work order (upstream of a PRODUCTION_RECEIPT).
func (s *Store) TraceProductionComponents(ctx context.Context, tenantID, workOrderID int64, limit int) ([]traceComponentRow, error) {
	if limit < 1 {
		limit = 1
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT c.lot_id, c.quantity, c.source_unit_cost, c.allocated_amount,
		       l.batch_no, l.origin_type, COALESCE(l.origin_lot_id, 0),
		       COALESCE(l.in_ledger_id, 0),
		       COALESCE(c.in_document_id, 0), COALESCE(c.in_document_line_id, 0),
		       COALESCE(d.id, 0), COALESCE(d.doc_no, ''), COALESCE(d.doc_type, ''),
		       d.doc_date, COALESCE(d.warehouse_id, 0), COALESCE(d.source_doc_id, 0),
		       c.out_document_line_id
		FROM biz_document pd
		JOIN inv_lot_consumption c ON c.tenant_id = pd.tenant_id
		     AND c.out_document_id = pd.id AND c.reversed_at IS NULL
		JOIN inv_stock_lot l ON l.tenant_id = c.tenant_id AND l.id = c.lot_id
		LEFT JOIN biz_document d ON d.tenant_id = c.tenant_id AND d.id = c.in_document_id
		WHERE pd.tenant_id = ? AND pd.source_doc_id = ?
		  AND pd.doc_type IN ('PRODUCTION_ISSUE', 'PRODUCTION_RETURN')
		  AND pd.deleted_at IS NULL
		ORDER BY c.id
		LIMIT ?`, tenantID, workOrderID, limit)
	if err != nil {
		return nil, fmt.Errorf("load production components: %w", err)
	}
	defer rows.Close()
	out := make([]traceComponentRow, 0)
	for rows.Next() {
		var (
			row      traceComponentRow
			quantity string
			srcCost  string
			amount   string
			docDate  sql.NullTime
		)
		if err := rows.Scan(&row.LotID, &quantity, &srcCost, &amount,
			&row.BatchNo, &row.OriginType, &row.OriginLotID, &row.InLedgerID,
			&row.InDocumentID, &row.InDocumentLineID,
			&row.DocID, &row.DocNo, &row.DocType, &docDate, &row.WarehouseID,
			&row.SourceDocID, &row.OutDocumentLineID); err != nil {
			return nil, fmt.Errorf("scan production component: %w", err)
		}
		if row.Quantity, err = dec.FromDB(quantity); err != nil {
			return nil, err
		}
		if row.SourceUnitCost, err = dec.FromDB(srcCost); err != nil {
			return nil, err
		}
		if row.AllocatedAmount, err = dec.FromDB(amount); err != nil {
			return nil, err
		}
		if docDate.Valid {
			date := docDate.Time
			row.DocDate = &date
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
