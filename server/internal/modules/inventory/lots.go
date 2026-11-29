package inventory

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/dec"
)

// Lot origin types. Inbound documents use their doc type; the remaining values
// are internal synthetic origins.
const (
	originOpening         = "OPENING"
	originTransfer        = "TRANSFER"
	originAdjustmentGain  = "ADJUSTMENT_GAIN"
	originReversalRestore = "REVERSAL_RESTORE"
)

// lotCandidate is one remaining inbound quantity that an outbound line may
// consume. Candidates are returned in FIFO order (created_at, id).
type lotCandidate struct {
	ID               int64
	BatchNo          string
	Remaining        decimal.Decimal
	UnitCost         decimal.Decimal
	InLedgerID       int64
	InDocumentID     int64
	InDocumentLineID int64
	OriginLotID      int64
}

// lotAllocation is one planned consumption of a lot.
type lotAllocation struct {
	LotID            int64
	BatchNo          string
	Quantity         decimal.Decimal
	UnitCost         decimal.Decimal
	InLedgerID       int64
	InDocumentID     int64
	InDocumentLineID int64
	OriginLotID      int64
}

// newLot is the input for creating one inv_stock_lot row.
type newLot struct {
	ProductID        int64
	SKUID            int64
	WarehouseID      int64
	BatchNo          string
	Quantity         decimal.Decimal
	UnitCost         decimal.Decimal
	InLedgerID       int64
	InDocumentID     int64
	InDocumentLineID int64
	OriginLotID      int64
	OriginType       string
}

// reversalConsumption is one unreversed inv_lot_consumption row used while
// reversing an outbound ledger line.
type reversalConsumption struct {
	ID       int64
	LotID    int64
	Quantity decimal.Decimal
}

// filterLotCandidates applies the batch and source-document restrictions. SQL
// already filters for lock efficiency; this re-check keeps the pure planner
// safe if a caller passes a broader candidate set.
func filterLotCandidates(all []lotCandidate, batchNo string, sourceDocID, sourceLineID int64) []lotCandidate {
	out := make([]lotCandidate, 0, len(all))
	for _, c := range all {
		if batchNo != "" && c.BatchNo != batchNo {
			continue
		}
		if sourceDocID > 0 {
			if c.InDocumentID != sourceDocID {
				continue
			}
			if sourceLineID > 0 && c.InDocumentLineID != sourceLineID {
				continue
			}
		}
		out = append(out, c)
	}
	return out
}

// planLotAllocation consumes candidates in FIFO order. It never falls back to
// another batch or source document: an insufficient filtered set returns
// ErrInsufficientStock.
func planLotAllocation(all []lotCandidate, quantity decimal.Decimal) ([]lotAllocation, error) {
	if !quantity.IsPositive() {
		return nil, fmt.Errorf("allocation quantity must be > 0")
	}
	needed := quantity
	out := make([]lotAllocation, 0, len(all))
	for _, c := range all {
		if !needed.IsPositive() {
			break
		}
		if !c.Remaining.IsPositive() {
			continue
		}
		take := c.Remaining
		if take.GreaterThan(needed) {
			take = needed
		}
		out = append(out, lotAllocation{
			LotID:            c.ID,
			BatchNo:          c.BatchNo,
			Quantity:         take,
			UnitCost:         c.UnitCost,
			InLedgerID:       c.InLedgerID,
			InDocumentID:     c.InDocumentID,
			InDocumentLineID: c.InDocumentLineID,
			OriginLotID:      c.OriginLotID,
		})
		needed = needed.Sub(take)
	}
	if needed.IsPositive() {
		return nil, ErrInsufficientStock
	}
	return out, nil
}

// allocationAmounts splits totalAmount (the absolute outbound amount) across
// allocations at unitCost. The last row absorbs rounding so the sum is exactly
// totalAmount.
func allocationAmounts(allocs []lotAllocation, unitCost, totalAmount decimal.Decimal) []decimal.Decimal {
	out := make([]decimal.Decimal, len(allocs))
	if len(allocs) == 0 {
		return out
	}
	total := totalAmount.Round(dec.ScaleAmount)
	sum := decimal.Zero
	for i, a := range allocs {
		if i == len(allocs)-1 {
			out[i] = total.Sub(sum)
			break
		}
		amount := a.Quantity.Mul(unitCost).Round(dec.ScaleAmount)
		out[i] = amount
		sum = sum.Add(amount)
	}
	return out
}

func sourceAmount(a lotAllocation) decimal.Decimal {
	return a.Quantity.Mul(a.UnitCost).Round(dec.ScaleAmount)
}

// allocateLots locks and plans the FIFO consumption for one outbound line.
func (p *PostingService) allocateLots(ctx context.Context, tx *sql.Tx, tenantID int64, line PostingLine) ([]lotAllocation, error) {
	query := `
		SELECT id, batch_no, remaining_qty, unit_cost,
		       COALESCE(in_ledger_id, 0), COALESCE(in_document_id, 0),
		       COALESCE(in_document_line_id, 0), COALESCE(origin_lot_id, 0)
		FROM inv_stock_lot
		WHERE tenant_id = ? AND product_id = ? AND sku_id = ? AND warehouse_id = ?
		  AND remaining_qty > 0`
	args := []any{tenantID, line.ProductID, line.SKUID, line.WarehouseID}
	if line.BatchNo != "" {
		query += " AND batch_no = ?"
		args = append(args, line.BatchNo)
	}
	if line.SourceDocumentID > 0 {
		query += " AND in_document_id = ?"
		args = append(args, line.SourceDocumentID)
		if line.SourceLineID > 0 {
			query += " AND in_document_line_id = ?"
			args = append(args, line.SourceLineID)
		}
	}
	query += " ORDER BY created_at, id FOR UPDATE"

	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("lock stock lots: %w", err)
	}
	candidates := make([]lotCandidate, 0)
	for rows.Next() {
		var (
			c         lotCandidate
			remaining string
			unitCost  string
		)
		if err := rows.Scan(&c.ID, &c.BatchNo, &remaining, &unitCost,
			&c.InLedgerID, &c.InDocumentID, &c.InDocumentLineID, &c.OriginLotID); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan stock lot: %w", err)
		}
		if c.Remaining, err = dec.FromDB(remaining); err != nil {
			rows.Close()
			return nil, err
		}
		if c.UnitCost, err = dec.FromDB(unitCost); err != nil {
			rows.Close()
			return nil, err
		}
		candidates = append(candidates, c)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	candidates = filterLotCandidates(candidates, line.BatchNo, line.SourceDocumentID, line.SourceLineID)
	allocs, err := planLotAllocation(candidates, line.BaseQuantity)
	if err != nil {
		return nil, insufficientLotError(line)
	}
	return allocs, nil
}

// insufficientLotError returns the stock conflict used when the requested batch
// or source document cannot cover the outbound quantity.
func insufficientLotError(line PostingLine) error {
	label := line.ProductName
	if line.ProductCode != "" {
		label = line.ProductCode + " " + line.ProductName
	}
	if label == "" {
		label = fmt.Sprintf("product %d", line.ProductID)
	}
	warehouse := line.WarehouseName
	if warehouse == "" {
		warehouse = fmt.Sprintf("warehouse %d", line.WarehouseID)
	}
	msg := fmt.Sprintf("库存不足：商品 %s 在仓库 %s 的可用批次数量不足，需要 %s",
		label, warehouse, dec.FormatQty(line.BaseQuantity))
	if line.BatchNo != "" {
		msg += fmt.Sprintf("（指定批次 %s）", line.BatchNo)
	}
	if line.SourceDocumentID > 0 {
		msg += "（指定来源单据的批次数量不足）"
	}
	return apperr.New(apperr.CodeInsufficientStock, msg).WithField("product_id", msg)
}

// insertLot creates one inbound lot and returns its id.
func (p *PostingService) insertLot(ctx context.Context, tx *sql.Tx, tenantID int64, l newLot) (int64, error) {
	id := p.ids.Next()
	originType := l.OriginType
	if originType == "" {
		originType = "RECEIPT"
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO inv_stock_lot
		    (id, tenant_id, product_id, sku_id, warehouse_id, batch_no,
		     received_qty, remaining_qty, unit_cost, in_ledger_id,
		     in_document_id, in_document_line_id, origin_lot_id, origin_type)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, tenantID, l.ProductID, l.SKUID, l.WarehouseID, l.BatchNo,
		dec.FormatQty(l.Quantity), dec.FormatQty(l.Quantity), dec.FormatCost(l.UnitCost),
		nullableID(l.InLedgerID), nullableID(l.InDocumentID), nullableID(l.InDocumentLineID),
		nullableID(l.OriginLotID), originType,
	); err != nil {
		return 0, fmt.Errorf("insert stock lot: %w", err)
	}
	return id, nil
}

// writeConsumptions records the FIFO allocation and decrements lot remainders.
func (p *PostingService) writeConsumptions(ctx context.Context, tx *sql.Tx, tenantID, documentID, documentLineID, outLedgerID int64, allocs []lotAllocation, unitCost, totalAmount decimal.Decimal, at time.Time) error {
	amounts := allocationAmounts(allocs, unitCost, totalAmount)
	for i, a := range allocs {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO inv_lot_consumption
			    (id, tenant_id, lot_id, out_ledger_id, in_ledger_id, quantity,
			     source_unit_cost, source_amount, allocated_unit_cost, allocated_amount,
			     out_document_id, out_document_line_id, in_document_id, in_document_line_id,
			     created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			p.ids.Next(), tenantID, a.LotID, outLedgerID, nullableID(a.InLedgerID),
			dec.FormatQty(a.Quantity), dec.FormatCost(a.UnitCost), dec.FormatAmount(sourceAmount(a)),
			dec.FormatCost(unitCost), dec.FormatAmount(amounts[i]),
			documentID, documentLineID, nullableID(a.InDocumentID), nullableID(a.InDocumentLineID),
			at.UTC(),
		); err != nil {
			return fmt.Errorf("insert lot consumption: %w", err)
		}
		res, err := tx.ExecContext(ctx, `
			UPDATE inv_stock_lot
			SET remaining_qty = remaining_qty - ?
			WHERE tenant_id = ? AND id = ? AND remaining_qty >= ?`,
			dec.FormatQty(a.Quantity), tenantID, a.LotID, dec.FormatQty(a.Quantity))
		if err != nil {
			return fmt.Errorf("decrement stock lot: %w", err)
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return apperr.Internal("stock lot remaining quantity changed during posting")
		}
	}
	return nil
}

// restoreLot adds quantity back to a lot when an outbound is reversed.
func restoreLot(ctx context.Context, tx *sql.Tx, tenantID, lotID int64, quantity decimal.Decimal) error {
	res, err := tx.ExecContext(ctx, `
		UPDATE inv_stock_lot
		SET remaining_qty = remaining_qty + ?
		WHERE tenant_id = ? AND id = ?`,
		dec.FormatQty(quantity), tenantID, lotID)
	if err != nil {
		return fmt.Errorf("restore stock lot: %w", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return fmt.Errorf("restore stock lot: lot %d not found", lotID)
	}
	return nil
}

// lotsByInLedger locks every lot created by one inbound ledger row.
func (p *PostingService) lotsByInLedger(ctx context.Context, tx *sql.Tx, tenantID, ledgerID int64) ([]lotCandidate, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT id, batch_no, remaining_qty, unit_cost,
		       COALESCE(in_ledger_id, 0), COALESCE(in_document_id, 0),
		       COALESCE(in_document_line_id, 0), COALESCE(origin_lot_id, 0)
		FROM inv_stock_lot
		WHERE tenant_id = ? AND in_ledger_id = ?
		ORDER BY created_at, id
		FOR UPDATE`, tenantID, ledgerID)
	if err != nil {
		return nil, fmt.Errorf("lock inbound lots: %w", err)
	}
	defer rows.Close()
	out := make([]lotCandidate, 0)
	for rows.Next() {
		var (
			c         lotCandidate
			remaining string
			unitCost  string
		)
		if err := rows.Scan(&c.ID, &c.BatchNo, &remaining, &unitCost,
			&c.InLedgerID, &c.InDocumentID, &c.InDocumentLineID, &c.OriginLotID); err != nil {
			return nil, fmt.Errorf("scan inbound lot: %w", err)
		}
		if c.Remaining, err = dec.FromDB(remaining); err != nil {
			return nil, err
		}
		if c.UnitCost, err = dec.FromDB(unitCost); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// unreversedConsumptionsByOutLedger locks the active consumption rows of one
// outbound ledger row.
func (p *PostingService) unreversedConsumptionsByOutLedger(ctx context.Context, tx *sql.Tx, tenantID, outLedgerID int64) ([]reversalConsumption, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT id, lot_id, quantity
		FROM inv_lot_consumption
		WHERE tenant_id = ? AND out_ledger_id = ? AND reversed_at IS NULL
		ORDER BY id
		FOR UPDATE`, tenantID, outLedgerID)
	if err != nil {
		return nil, fmt.Errorf("lock lot consumption: %w", err)
	}
	defer rows.Close()
	out := make([]reversalConsumption, 0)
	for rows.Next() {
		var (
			c        reversalConsumption
			quantity string
		)
		if err := rows.Scan(&c.ID, &c.LotID, &quantity); err != nil {
			return nil, fmt.Errorf("scan lot consumption: %w", err)
		}
		if c.Quantity, err = dec.FromDB(quantity); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func markConsumptionReversed(ctx context.Context, tx *sql.Tx, tenantID, consumptionID int64, at time.Time) error {
	res, err := tx.ExecContext(ctx, `
		UPDATE inv_lot_consumption
		SET reversed_at = ?
		WHERE tenant_id = ? AND id = ? AND reversed_at IS NULL`,
		at.UTC(), tenantID, consumptionID)
	if err != nil {
		return fmt.Errorf("mark lot consumption reversed: %w", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return fmt.Errorf("lot consumption was already reversed")
	}
	return nil
}

// assertLotInvariant verifies that the lot remainders of one stock key equal
// the freshly updated balance quantity. Any mismatch rolls back the posting.
func assertLotInvariant(ctx context.Context, tx *sql.Tx, tenantID int64, key groupKey, want decimal.Decimal) error {
	var raw string
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(remaining_qty), 0)
		FROM inv_stock_lot
		WHERE tenant_id = ? AND product_id = ? AND sku_id = ? AND warehouse_id = ?`,
		tenantID, key.productID, key.skuID, key.warehouseID).Scan(&raw); err != nil {
		return fmt.Errorf("read lot remainder: %w", err)
	}
	got, err := dec.FromDB(raw)
	if err != nil {
		return err
	}
	if !got.Equal(want) {
		return apperr.Internal("stock lot invariant violated: lot remainder does not match balance").
			WithField("product_id", fmt.Sprintf("product %d: lots %s vs balance %s",
				key.productID, dec.FormatQty(got), dec.FormatQty(want)))
	}
	return nil
}

func nullableID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}
