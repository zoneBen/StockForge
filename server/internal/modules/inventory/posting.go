package inventory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/idgen"
)

// ErrInsufficientStock is returned when an outbound posting would go negative.
var ErrInsufficientStock = errors.New("inventory: insufficient stock")

// ApplyMovement implements the moving-average rules (docs/03 §10.2).
func ApplyMovement(balance Balance, quantity, unitCost decimal.Decimal, direction int, explicitCost bool) (Movement, error) {
	if direction != 1 && direction != -1 {
		return Movement{}, fmt.Errorf("direction must be +1 or -1")
	}
	if !quantity.IsPositive() {
		return Movement{}, fmt.Errorf("quantity must be > 0")
	}
	if unitCost.IsNegative() {
		return Movement{}, fmt.Errorf("unit_cost must be >= 0")
	}
	switch direction {
	case 1:
		newQty := balance.Quantity.Add(quantity)
		newCost := balance.Quantity.Mul(balance.AvgCost)
		newCost = newCost.Add(quantity.Mul(unitCost))
		newCost = newCost.DivRound(newQty, dec.ScaleCost)
		return Movement{
			Quantity:          newQty,
			AvgCost:           newCost,
			EffectiveUnitCost: unitCost,
			Amount:            quantity.Mul(unitCost).Round(dec.ScaleAmount),
		}, nil
	default:
		if balance.Quantity.LessThan(quantity) {
			return Movement{}, ErrInsufficientStock
		}
		effective := balance.AvgCost
		if explicitCost {
			effective = unitCost
		}
		newQty := balance.Quantity.Sub(quantity)
		newCost := balance.AvgCost
		if !newQty.IsPositive() {
			newCost = decimal.Zero
		}
		return Movement{
			Quantity:          newQty,
			AvgCost:           newCost,
			EffectiveUnitCost: effective,
			Amount:            quantity.Mul(effective).Round(dec.ScaleAmount),
		}, nil
	}
}

// PostingService posts inventory movements. It never writes through any other
// module's tables.
type PostingService struct {
	db  *sql.DB
	ids *idgen.Generator
	now clock.Clock
}

// NewPostingService builds a posting service.
func NewPostingService(db *sql.DB, ids *idgen.Generator, now clock.Clock) *PostingService {
	if now == nil {
		now = clock.System{}
	}
	return &PostingService{db: db, ids: ids, now: now}
}

// Post posts standalone inside a new transaction.
func (p *PostingService) Post(ctx context.Context, in PostingInput) error {
	if p == nil || p.db == nil {
		return apperr.Internal("inventory posting service is not configured")
	}
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin stock posting: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := p.PostTx(ctx, tx, in); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit stock posting: %w", err)
	}
	return nil
}

// PostTx posts inside an existing transaction (used by document approval).
func (p *PostingService) PostTx(ctx context.Context, tx *sql.Tx, in PostingInput) error {
	if err := validatePosting(in); err != nil {
		return err
	}
	occurredAt := in.Document.OccurredAt.UTC()
	if occurredAt.IsZero() {
		occurredAt = p.now.Now()
	}
	bizType := in.BizType
	if bizType == "" {
		bizType = in.Document.DocType
	}

	groups := groupLines(in.Lines)
	for _, key := range sortedKeys(groups) {
		lines := groups[key]
		if err := lockBalance(ctx, tx, in.TenantID, key); err != nil {
			return err
		}
		balance, err := selectBalance(ctx, tx, in.TenantID, key)
		if err != nil {
			return err
		}
		for _, line := range lines {
			movement, err := ApplyMovement(balance, line.BaseQuantity, line.UnitCost, in.Direction, line.ExplicitCost)
			if err != nil {
				return mapMovementError(err, line, balance.Quantity)
			}
			balance = Balance{Quantity: movement.Quantity, AvgCost: movement.AvgCost}
			ledgerID, err := p.insertLedger(ctx, tx, in, bizType, line, movement, occurredAt)
			if err != nil {
				return err
			}
			if in.Direction > 0 {
				originType := in.Document.DocType
				if originType == "" {
					originType = bizType
				}
				if _, err := p.insertLot(ctx, tx, in.TenantID, newLot{
					ProductID: line.ProductID, SKUID: line.SKUID, WarehouseID: line.WarehouseID,
					BatchNo: line.BatchNo, Quantity: line.BaseQuantity,
					UnitCost: movement.EffectiveUnitCost, InLedgerID: ledgerID,
					InDocumentID: in.Document.ID, InDocumentLineID: line.DocumentLineID,
					OriginType: originType,
				}); err != nil {
					return err
				}
			} else {
				allocs, err := p.allocateLots(ctx, tx, in.TenantID, line)
				if err != nil {
					return err
				}
				if err := p.writeConsumptions(ctx, tx, in.TenantID, in.Document.ID,
					line.DocumentLineID, ledgerID, allocs, movement.EffectiveUnitCost,
					movement.Amount.Abs(), occurredAt); err != nil {
					return err
				}
			}
		}
		if err := updateBalance(ctx, tx, in.TenantID, key, balance, p.now.Now()); err != nil {
			return err
		}
		if err := assertLotInvariant(ctx, tx, in.TenantID, key, balance.Quantity); err != nil {
			return err
		}
	}
	return nil
}

// CreatePostingTx creates an inventory posting cycle inside the caller's
// transaction. Ledger rows written with the returned id belong to this cycle.
func (p *PostingService) CreatePostingTx(ctx context.Context, tx *sql.Tx, tenantID, documentID int64, postedAt time.Time) (int64, error) {
	if p == nil || p.ids == nil {
		return 0, apperr.Internal("inventory posting service is not configured")
	}
	if tenantID <= 0 || documentID <= 0 {
		return 0, apperr.Validation("tenant and document are required")
	}
	if postedAt.IsZero() {
		postedAt = p.now.Now()
	}
	id := p.ids.Next()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO inv_stock_posting (id, tenant_id, document_id, posted_at)
		VALUES (?, ?, ?, ?)`, id, tenantID, documentID, postedAt.UTC()); err != nil {
		return 0, fmt.Errorf("insert stock posting: %w", err)
	}
	return id, nil
}

// ReverseDocumentTx appends opposite-direction ledger rows for the latest
// unreversed posting cycle of a document and restores balances. Reversals from
// earlier cycles are never touched.
func (p *PostingService) ReverseDocumentTx(ctx context.Context, tx *sql.Tx, tenantID, documentID, actorID int64) error {
	var postingID sql.NullInt64
	err := tx.QueryRowContext(ctx, `
		SELECT id FROM inv_stock_posting
		WHERE tenant_id = ? AND document_id = ? AND reversed_at IS NULL
		ORDER BY id DESC
		LIMIT 1
		FOR UPDATE`, tenantID, documentID).Scan(&postingID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("lock stock posting: %w", err)
	}
	if !postingID.Valid {
		// No active cycle. Pre-00003 ledger rows cannot be attributed to a
		// cycle, so refuse to guess rather than risk reversing old reversals.
		var legacy int
		if err := tx.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM inv_stock_ledger
			WHERE tenant_id = ? AND document_id = ? AND posting_id IS NULL`,
			tenantID, documentID).Scan(&legacy); err != nil {
			return fmt.Errorf("check legacy ledger rows: %w", err)
		}
		if legacy > 0 {
			return apperr.Conflict("document inventory has no posting cycle; rebuild balances before reversing")
		}
		return nil
	}

	rows, err := tx.QueryContext(ctx, `
		SELECT id, document_line_id, product_id, sku_id, warehouse_id, batch_no,
		       direction, quantity, unit_cost, amount, biz_type
		FROM inv_stock_ledger
		WHERE tenant_id = ? AND document_id = ? AND posting_id = ?
		ORDER BY id`, tenantID, documentID, postingID.Int64)
	if err != nil {
		return fmt.Errorf("load document ledger: %w", err)
	}
	var entries []ledgerEntry
	for rows.Next() {
		var (
			e         ledgerEntry
			quantity  string
			unitCost  string
			amount    string
			direction int
		)
		if err := rows.Scan(&e.id, &e.lineID, &e.productID, &e.skuID, &e.warehouseID, &e.batchNo,
			&direction, &quantity, &unitCost, &amount, &e.bizType); err != nil {
			rows.Close()
			return fmt.Errorf("scan document ledger: %w", err)
		}
		qty, err := dec.FromDB(quantity)
		if err != nil {
			rows.Close()
			return err
		}
		cost, err := dec.FromDB(unitCost)
		if err != nil {
			rows.Close()
			return err
		}
		amt, err := dec.FromDB(amount)
		if err != nil {
			rows.Close()
			return err
		}
		e.direction = direction
		e.quantity = qty
		e.unitCost = cost
		e.amount = amt
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if len(entries) == 0 {
		// A posting cycle with no ledger rows is inconsistent but harmless;
		// mark it reversed so it can never be selected again.
		return markPostingReversed(ctx, tx, tenantID, postingID.Int64, actorID, p.now.Now())
	}

	// Lock every affected balance in deterministic key order before touching
	// lots, so a reversal is atomic across mixed-direction cycles (transfers and
	// stocktake adjustments write both directions in one cycle).
	keys := make([]groupKey, 0, len(entries))
	for _, e := range entries {
		keys = append(keys, groupKey{productID: e.productID, skuID: e.skuID, warehouseID: e.warehouseID})
	}
	balances, err := p.lockBalances(ctx, tx, tenantID, keys)
	if err != nil {
		return err
	}

	now := p.now.Now()
	for _, e := range entries {
		key := groupKey{productID: e.productID, skuID: e.skuID, warehouseID: e.warehouseID}
		balance := balances[key]
		quantity := e.quantity.Abs()

		if e.direction > 0 {
			// Original inbound: consume exactly the lots it created. If a later
			// outbound already consumed them, the caller must reverse downstream
			// documents first.
			lots, err := p.lotsByInLedger(ctx, tx, tenantID, e.id)
			if err != nil {
				return err
			}
			allocs, planErr := planLotAllocation(lots, quantity)
			if planErr != nil {
				return apperr.Conflict("inbound stock has already been consumed by a later outbound document; reverse that document first (入库批次已被后续出库消耗，请先冲销下游出库)")
			}
			ledgerID, err := p.insertReversalLedger(ctx, tx, tenantID, postingID.Int64, documentID, e, now)
			if err != nil {
				return err
			}
			if err := p.writeConsumptions(ctx, tx, tenantID, documentID, e.lineID, ledgerID,
				allocs, e.unitCost, e.amount.Abs(), now); err != nil {
				return err
			}
			movement, err := ApplyMovement(balance, quantity, e.unitCost, -1, true)
			if err != nil {
				return mapMovementError(err, PostingLine{ProductID: e.productID, WarehouseID: e.warehouseID})
			}
			balances[key] = Balance{Quantity: movement.Quantity, AvgCost: movement.AvgCost}
			continue
		}

		// Original outbound: restore every lot it consumed and close the
		// consumption rows. Pre-upgrade rows have no consumption trail, so a
		// REVERSAL_RESTORE lot keeps the balance/lot invariant intact.
		consumptions, err := p.unreversedConsumptionsByOutLedger(ctx, tx, tenantID, e.id)
		if err != nil {
			return err
		}
		ledgerID, err := p.insertReversalLedger(ctx, tx, tenantID, postingID.Int64, documentID, e, now)
		if err != nil {
			return err
		}
		if len(consumptions) == 0 {
			if _, err := p.insertLot(ctx, tx, tenantID, newLot{
				ProductID: e.productID, SKUID: e.skuID, WarehouseID: e.warehouseID,
				BatchNo: e.batchNo, Quantity: quantity, UnitCost: e.unitCost,
				InLedgerID: ledgerID, InDocumentID: documentID, InDocumentLineID: e.lineID,
				OriginType: originReversalRestore,
			}); err != nil {
				return err
			}
		} else {
			for _, c := range consumptions {
				if err := restoreLot(ctx, tx, tenantID, c.LotID, c.Quantity); err != nil {
					return err
				}
				if err := markConsumptionReversed(ctx, tx, tenantID, c.ID, now); err != nil {
					return err
				}
			}
		}
		movement, err := ApplyMovement(balance, quantity, e.unitCost, 1, true)
		if err != nil {
			return mapMovementError(err, PostingLine{ProductID: e.productID, WarehouseID: e.warehouseID})
		}
		balances[key] = Balance{Quantity: movement.Quantity, AvgCost: movement.AvgCost}
	}

	if err := p.updateBalances(ctx, tx, tenantID, balances); err != nil {
		return err
	}
	for key, balance := range balances {
		if err := assertLotInvariant(ctx, tx, tenantID, key, balance.Quantity); err != nil {
			return err
		}
	}
	return markPostingReversed(ctx, tx, tenantID, postingID.Int64, actorID, now)
}

// ledgerEntry is one persisted ledger row used for reversal.
type ledgerEntry struct {
	id          int64
	lineID      int64
	productID   int64
	skuID       int64
	warehouseID int64
	batchNo     string
	direction   int
	quantity    decimal.Decimal
	unitCost    decimal.Decimal
	amount      decimal.Decimal
	bizType     string
}

// PostTransferTx moves stock between warehouses inside the caller's
// transaction. Source outbound uses the moving average; target inbound uses the
// same cost snapshot. All affected balances are locked in key order first, so
// a failure on either leg rolls back the whole transfer.
func (p *PostingService) PostTransferTx(ctx context.Context, tx *sql.Tx, tenantID, postingID int64, doc PostingDocument, lines []TransferLine, actorID int64) error {
	if p == nil {
		return apperr.Internal("inventory posting service is not configured")
	}
	if tenantID <= 0 || postingID <= 0 {
		return apperr.Validation("tenant and posting are required")
	}
	if len(lines) == 0 {
		return apperr.Validation("posting lines are required")
	}
	keys := make([]groupKey, 0, len(lines)*2)
	for i, line := range lines {
		if line.ProductID <= 0 || line.SourceWarehouseID <= 0 || line.TargetWarehouseID <= 0 {
			return apperr.Validation("transfer line product and warehouses are required").
				WithField(fmt.Sprintf("lines[%d]", i), "product_id, source and target warehouse are required")
		}
		if line.SourceWarehouseID == line.TargetWarehouseID {
			return apperr.Validation("transfer source and target warehouse must differ").
				WithField(fmt.Sprintf("lines[%d].target_warehouse_id", i), "must differ from the source warehouse")
		}
		if !line.BaseQuantity.IsPositive() {
			return apperr.Validation("transfer quantity must be > 0").
				WithField(fmt.Sprintf("lines[%d].quantity", i), "must be > 0")
		}
		keys = append(keys,
			groupKey{productID: line.ProductID, skuID: line.SKUID, warehouseID: line.SourceWarehouseID},
			groupKey{productID: line.ProductID, skuID: line.SKUID, warehouseID: line.TargetWarehouseID},
		)
	}
	balances, err := p.lockBalances(ctx, tx, tenantID, keys)
	if err != nil {
		return err
	}
	occurredAt := doc.OccurredAt.UTC()
	if occurredAt.IsZero() {
		occurredAt = p.now.Now()
	}
	bizType := doc.DocType

	sort.SliceStable(lines, func(i, j int) bool {
		if lines[i].ProductID != lines[j].ProductID {
			return lines[i].ProductID < lines[j].ProductID
		}
		if lines[i].SKUID != lines[j].SKUID {
			return lines[i].SKUID < lines[j].SKUID
		}
		if lines[i].SourceWarehouseID != lines[j].SourceWarehouseID {
			return lines[i].SourceWarehouseID < lines[j].SourceWarehouseID
		}
		if lines[i].TargetWarehouseID != lines[j].TargetWarehouseID {
			return lines[i].TargetWarehouseID < lines[j].TargetWarehouseID
		}
		return lines[i].DocumentLineID < lines[j].DocumentLineID
	})

	for _, line := range lines {
		srcKey := groupKey{productID: line.ProductID, skuID: line.SKUID, warehouseID: line.SourceWarehouseID}
		src := balances[srcKey]
		out, err := ApplyMovement(src, line.BaseQuantity, decimal.Zero, -1, false)
		if err != nil {
			return mapMovementError(err, PostingLine{ProductID: line.ProductID, WarehouseID: line.SourceWarehouseID})
		}
		balances[srcKey] = Balance{Quantity: out.Quantity, AvgCost: out.AvgCost}
		outLedgerID, err := p.insertLedger(ctx, tx, PostingInput{
			TenantID: tenantID, PostingID: postingID, Document: doc, Direction: -1, BizType: bizType,
		}, bizType, PostingLine{
			DocumentLineID: line.DocumentLineID, ProductID: line.ProductID, SKUID: line.SKUID,
			WarehouseID: line.SourceWarehouseID, BaseQuantity: line.BaseQuantity,
			UnitCost: out.EffectiveUnitCost, ExplicitCost: true, BatchNo: line.BatchNo,
		}, out, occurredAt)
		if err != nil {
			return err
		}

		allocs, err := p.allocateLots(ctx, tx, tenantID, PostingLine{
			DocumentLineID: line.DocumentLineID, ProductID: line.ProductID, SKUID: line.SKUID,
			WarehouseID: line.SourceWarehouseID, BaseQuantity: line.BaseQuantity, BatchNo: line.BatchNo,
		})
		if err != nil {
			return err
		}
		if err := p.writeConsumptions(ctx, tx, tenantID, doc.ID, line.DocumentLineID,
			outLedgerID, allocs, out.EffectiveUnitCost, out.Amount.Abs(), occurredAt); err != nil {
			return err
		}

		tgtKey := groupKey{productID: line.ProductID, skuID: line.SKUID, warehouseID: line.TargetWarehouseID}
		tgt := balances[tgtKey]
		in, err := ApplyMovement(tgt, line.BaseQuantity, out.EffectiveUnitCost, 1, true)
		if err != nil {
			return mapMovementError(err, PostingLine{ProductID: line.ProductID, WarehouseID: line.TargetWarehouseID})
		}
		balances[tgtKey] = Balance{Quantity: in.Quantity, AvgCost: in.AvgCost}
		inLedgerID, err := p.insertLedger(ctx, tx, PostingInput{
			TenantID: tenantID, PostingID: postingID, Document: doc, Direction: 1, BizType: bizType,
		}, bizType, PostingLine{
			DocumentLineID: line.DocumentLineID, ProductID: line.ProductID, SKUID: line.SKUID,
			WarehouseID: line.TargetWarehouseID, BaseQuantity: line.BaseQuantity,
			UnitCost: out.EffectiveUnitCost, ExplicitCost: true, BatchNo: line.BatchNo,
		}, in, occurredAt)
		if err != nil {
			return err
		}

		// One target lot per consumed source lot keeps the cross-warehouse
		// source chain (origin_lot_id) intact. The defensive fallback covers a
		// source that somehow had no lots.
		if len(allocs) == 0 {
			if _, err := p.insertLot(ctx, tx, tenantID, newLot{
				ProductID: line.ProductID, SKUID: line.SKUID, WarehouseID: line.TargetWarehouseID,
				BatchNo: line.BatchNo, Quantity: line.BaseQuantity, UnitCost: out.EffectiveUnitCost,
				InLedgerID: inLedgerID, InDocumentID: doc.ID, InDocumentLineID: line.DocumentLineID,
				OriginType: originTransfer,
			}); err != nil {
				return err
			}
			continue
		}
		for _, a := range allocs {
			if _, err := p.insertLot(ctx, tx, tenantID, newLot{
				ProductID: line.ProductID, SKUID: line.SKUID, WarehouseID: line.TargetWarehouseID,
				BatchNo: a.BatchNo, Quantity: a.Quantity, UnitCost: a.UnitCost,
				InLedgerID: inLedgerID, InDocumentID: doc.ID, InDocumentLineID: line.DocumentLineID,
				OriginLotID: a.LotID, OriginType: originTransfer,
			}); err != nil {
				return err
			}
		}
	}

	if err := p.updateBalances(ctx, tx, tenantID, balances); err != nil {
		return err
	}
	for key, balance := range balances {
		if err := assertLotInvariant(ctx, tx, tenantID, key, balance.Quantity); err != nil {
			return err
		}
	}
	return nil
}

// AdjustmentDifference returns counted - onHand.
func AdjustmentDifference(counted, onHand decimal.Decimal) decimal.Decimal {
	return counted.Sub(onHand)
}

// PostAdjustmentTx compares each counted quantity with the locked on-hand
// balance and posts gains inbound / losses outbound at the current moving
// average cost. A loss that would drive stock negative is rejected.
func (p *PostingService) PostAdjustmentTx(ctx context.Context, tx *sql.Tx, tenantID, postingID int64, doc PostingDocument, lines []AdjustmentLine, actorID int64) error {
	if p == nil {
		return apperr.Internal("inventory posting service is not configured")
	}
	if tenantID <= 0 || postingID <= 0 {
		return apperr.Validation("tenant and posting are required")
	}
	if len(lines) == 0 {
		return apperr.Validation("posting lines are required")
	}
	keys := make([]groupKey, 0, len(lines))
	for i, line := range lines {
		if line.ProductID <= 0 || line.WarehouseID <= 0 {
			return apperr.Validation("adjustment line product and warehouse are required").
				WithField(fmt.Sprintf("lines[%d]", i), "product_id and warehouse_id are required")
		}
		if line.CountedQuantity.IsNegative() {
			return apperr.Validation("counted quantity must be >= 0").
				WithField(fmt.Sprintf("lines[%d].counted_quantity", i), "must be >= 0")
		}
		keys = append(keys, groupKey{productID: line.ProductID, skuID: line.SKUID, warehouseID: line.WarehouseID})
	}
	balances, err := p.lockBalances(ctx, tx, tenantID, keys)
	if err != nil {
		return err
	}
	occurredAt := doc.OccurredAt.UTC()
	if occurredAt.IsZero() {
		occurredAt = p.now.Now()
	}
	bizType := doc.DocType

	sort.SliceStable(lines, func(i, j int) bool {
		if lines[i].ProductID != lines[j].ProductID {
			return lines[i].ProductID < lines[j].ProductID
		}
		if lines[i].SKUID != lines[j].SKUID {
			return lines[i].SKUID < lines[j].SKUID
		}
		return lines[i].WarehouseID < lines[j].WarehouseID
	})

	for _, line := range lines {
		key := groupKey{productID: line.ProductID, skuID: line.SKUID, warehouseID: line.WarehouseID}
		balance := balances[key]
		diff := AdjustmentDifference(line.CountedQuantity, balance.Quantity)
		if diff.IsZero() {
			continue
		}
		if diff.IsNegative() {
			qty := diff.Abs()
			movement, err := ApplyMovement(balance, qty, decimal.Zero, -1, false)
			if err != nil {
				return mapMovementError(err, PostingLine{ProductID: line.ProductID, WarehouseID: line.WarehouseID})
			}
			balances[key] = Balance{Quantity: movement.Quantity, AvgCost: movement.AvgCost}
			lossLine := PostingLine{
				DocumentLineID: line.DocumentLineID, ProductID: line.ProductID, SKUID: line.SKUID,
				WarehouseID: line.WarehouseID, BaseQuantity: qty, UnitCost: movement.EffectiveUnitCost,
				ExplicitCost: true, BatchNo: line.BatchNo,
			}
			ledgerID, err := p.insertLedger(ctx, tx, PostingInput{
				TenantID: tenantID, PostingID: postingID, Document: doc, Direction: -1, BizType: bizType,
			}, bizType, lossLine, movement, occurredAt)
			if err != nil {
				return err
			}
			allocs, err := p.allocateLots(ctx, tx, tenantID, lossLine)
			if err != nil {
				return err
			}
			if err := p.writeConsumptions(ctx, tx, tenantID, doc.ID, line.DocumentLineID,
				ledgerID, allocs, movement.EffectiveUnitCost, movement.Amount.Abs(), occurredAt); err != nil {
				return err
			}
			continue
		}
		movement, err := ApplyMovement(balance, diff, balance.AvgCost, 1, true)
		if err != nil {
			return mapMovementError(err, PostingLine{ProductID: line.ProductID, WarehouseID: line.WarehouseID})
		}
		balances[key] = Balance{Quantity: movement.Quantity, AvgCost: movement.AvgCost}
		ledgerID, err := p.insertLedger(ctx, tx, PostingInput{
			TenantID: tenantID, PostingID: postingID, Document: doc, Direction: 1, BizType: bizType,
		}, bizType, PostingLine{
			DocumentLineID: line.DocumentLineID, ProductID: line.ProductID, SKUID: line.SKUID,
			WarehouseID: line.WarehouseID, BaseQuantity: diff, UnitCost: movement.EffectiveUnitCost,
			ExplicitCost: true, BatchNo: line.BatchNo,
		}, movement, occurredAt)
		if err != nil {
			return err
		}
		if _, err := p.insertLot(ctx, tx, tenantID, newLot{
			ProductID: line.ProductID, SKUID: line.SKUID, WarehouseID: line.WarehouseID,
			BatchNo: line.BatchNo, Quantity: diff, UnitCost: movement.EffectiveUnitCost,
			InLedgerID: ledgerID, InDocumentID: doc.ID, InDocumentLineID: line.DocumentLineID,
			OriginType: originAdjustmentGain,
		}); err != nil {
			return err
		}
	}
	if err := p.updateBalances(ctx, tx, tenantID, balances); err != nil {
		return err
	}
	for key, balance := range balances {
		if err := assertLotInvariant(ctx, tx, tenantID, key, balance.Quantity); err != nil {
			return err
		}
	}
	return nil
}

// AverageCostTx returns the current average cost for a stock key (zero when
// no balance row exists yet). It is used by sales-return fallback costing.
func (p *PostingService) AverageCostTx(ctx context.Context, tx *sql.Tx, tenantID, productID, skuID, warehouseID int64) (decimal.Decimal, error) {
	if tx == nil {
		return decimal.Zero, apperr.Internal("transaction is required")
	}
	var avg string
	err := tx.QueryRowContext(ctx, `
		SELECT avg_cost FROM inv_stock_balance
		WHERE tenant_id = ? AND product_id = ? AND sku_id = ? AND warehouse_id = ?`,
		tenantID, productID, skuID, warehouseID).Scan(&avg)
	if errors.Is(err, sql.ErrNoRows) {
		return decimal.Zero, nil
	}
	if err != nil {
		return decimal.Zero, fmt.Errorf("read average cost: %w", err)
	}
	return dec.FromDB(avg)
}

// lockBalances ensures and locks every distinct stock key in deterministic
// order, returning the locked balances.
func (p *PostingService) lockBalances(ctx context.Context, tx *sql.Tx, tenantID int64, keys []groupKey) (map[groupKey]Balance, error) {
	unique := make(map[groupKey]struct{}, len(keys))
	for _, key := range keys {
		unique[key] = struct{}{}
	}
	sorted := make([]groupKey, 0, len(unique))
	for key := range unique {
		sorted = append(sorted, key)
	}
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].productID != sorted[j].productID {
			return sorted[i].productID < sorted[j].productID
		}
		if sorted[i].skuID != sorted[j].skuID {
			return sorted[i].skuID < sorted[j].skuID
		}
		return sorted[i].warehouseID < sorted[j].warehouseID
	})
	balances := make(map[groupKey]Balance, len(sorted))
	for _, key := range sorted {
		if err := lockBalance(ctx, tx, tenantID, key); err != nil {
			return nil, err
		}
		balance, err := selectBalance(ctx, tx, tenantID, key)
		if err != nil {
			return nil, err
		}
		balances[key] = balance
	}
	return balances, nil
}

func (p *PostingService) updateBalances(ctx context.Context, tx *sql.Tx, tenantID int64, balances map[groupKey]Balance) error {
	keys := make([]groupKey, 0, len(balances))
	for key := range balances {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].productID != keys[j].productID {
			return keys[i].productID < keys[j].productID
		}
		if keys[i].skuID != keys[j].skuID {
			return keys[i].skuID < keys[j].skuID
		}
		return keys[i].warehouseID < keys[j].warehouseID
	})
	for _, key := range keys {
		if err := updateBalance(ctx, tx, tenantID, key, balances[key], p.now.Now()); err != nil {
			return err
		}
	}
	return nil
}

func markPostingReversed(ctx context.Context, tx *sql.Tx, tenantID, postingID, actorID int64, at time.Time) error {
	var reversedBy any
	if actorID != 0 {
		reversedBy = actorID
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE inv_stock_posting
		SET reversed_at = ?, reversed_by = ?
		WHERE tenant_id = ? AND id = ? AND reversed_at IS NULL`,
		at.UTC(), reversedBy, tenantID, postingID)
	if err != nil {
		return fmt.Errorf("mark stock posting reversed: %w", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return fmt.Errorf("stock posting was already reversed")
	}
	return nil
}

// ReverseDocument reverses inside a new transaction.
func (p *PostingService) ReverseDocument(ctx context.Context, tenantID, documentID, actorID int64) error {
	if p == nil || p.db == nil {
		return apperr.Internal("inventory posting service is not configured")
	}
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin reverse posting: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := p.ReverseDocumentTx(ctx, tx, tenantID, documentID, actorID); err != nil {
		return err
	}
	return tx.Commit()
}

type groupKey struct {
	productID   int64
	skuID       int64
	warehouseID int64
}

func groupLines(lines []PostingLine) map[groupKey][]PostingLine {
	groups := make(map[groupKey][]PostingLine, len(lines))
	for _, line := range lines {
		key := groupKey{productID: line.ProductID, skuID: line.SKUID, warehouseID: line.WarehouseID}
		groups[key] = append(groups[key], line)
	}
	return groups
}

func sortedKeys(groups map[groupKey][]PostingLine) []groupKey {
	keys := make([]groupKey, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].productID != keys[j].productID {
			return keys[i].productID < keys[j].productID
		}
		if keys[i].skuID != keys[j].skuID {
			return keys[i].skuID < keys[j].skuID
		}
		return keys[i].warehouseID < keys[j].warehouseID
	})
	return keys
}

func validatePosting(in PostingInput) error {
	if in.TenantID <= 0 {
		return apperr.Validation("tenant is required")
	}
	if in.Direction != 1 && in.Direction != -1 {
		return apperr.Validation("direction must be +1 or -1")
	}
	if len(in.Lines) == 0 {
		return apperr.Validation("posting lines are required")
	}
	for i, line := range in.Lines {
		if line.ProductID <= 0 || line.WarehouseID <= 0 {
			return apperr.Validation("posting line product and warehouse are required").
				WithField(fmt.Sprintf("lines[%d]", i), "product_id and warehouse_id are required")
		}
		if !line.BaseQuantity.IsPositive() {
			return apperr.Validation("posting quantity must be > 0").
				WithField(fmt.Sprintf("lines[%d].quantity", i), "must be > 0")
		}
		if line.UnitCost.IsNegative() {
			return apperr.Validation("posting unit cost must be >= 0").
				WithField(fmt.Sprintf("lines[%d].unit_cost", i), "must be >= 0")
		}
	}
	return nil
}

func lockBalance(ctx context.Context, tx *sql.Tx, tenantID int64, key groupKey) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO inv_stock_balance (tenant_id, product_id, sku_id, warehouse_id, quantity, avg_cost)
		VALUES (?, ?, ?, ?, 0, 0)
		ON DUPLICATE KEY UPDATE quantity = quantity`,
		tenantID, key.productID, key.skuID, key.warehouseID)
	if err != nil {
		return fmt.Errorf("ensure stock balance: %w", err)
	}
	return nil
}

func selectBalance(ctx context.Context, tx *sql.Tx, tenantID int64, key groupKey) (Balance, error) {
	var quantity, avgCost string
	err := tx.QueryRowContext(ctx, `
		SELECT quantity, avg_cost
		FROM inv_stock_balance
		WHERE tenant_id = ? AND product_id = ? AND sku_id = ? AND warehouse_id = ?
		FOR UPDATE`, tenantID, key.productID, key.skuID, key.warehouseID).Scan(&quantity, &avgCost)
	if err != nil {
		return Balance{}, fmt.Errorf("lock stock balance: %w", err)
	}
	q, err := dec.FromDB(quantity)
	if err != nil {
		return Balance{}, err
	}
	c, err := dec.FromDB(avgCost)
	if err != nil {
		return Balance{}, err
	}
	return Balance{Quantity: q, AvgCost: c}, nil
}

func updateBalance(ctx context.Context, tx *sql.Tx, tenantID int64, key groupKey, balance Balance, now time.Time) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE inv_stock_balance
		SET quantity = ?, avg_cost = ?, updated_at = ?
		WHERE tenant_id = ? AND product_id = ? AND sku_id = ? AND warehouse_id = ?`,
		dec.FormatQty(balance.Quantity), dec.FormatCost(balance.AvgCost), now,
		tenantID, key.productID, key.skuID, key.warehouseID)
	if err != nil {
		return fmt.Errorf("update stock balance: %w", err)
	}
	return nil
}

func (p *PostingService) insertLedger(ctx context.Context, tx *sql.Tx, in PostingInput, bizType string, line PostingLine, movement Movement, occurredAt time.Time) (int64, error) {
	signedQty := line.BaseQuantity
	if in.Direction < 0 {
		signedQty = signedQty.Neg()
	}
	amount := signedQty.Mul(movement.EffectiveUnitCost).Round(dec.ScaleAmount)
	var postingID any
	if in.PostingID != 0 {
		postingID = in.PostingID
	}
	ledgerID := p.ids.Next()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO inv_stock_ledger
		    (id, tenant_id, product_id, sku_id, warehouse_id, batch_no, document_id,
		     document_line_id, posting_id, biz_type, direction, quantity, unit_cost,
		     amount, occurred_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ledgerID, in.TenantID, line.ProductID, line.SKUID, line.WarehouseID,
		line.BatchNo, in.Document.ID, line.DocumentLineID, postingID, bizType, in.Direction,
		dec.FormatQty(signedQty), dec.FormatCost(movement.EffectiveUnitCost),
		dec.FormatAmount(amount), occurredAt,
	); err != nil {
		return 0, fmt.Errorf("insert stock ledger: %w", err)
	}
	return ledgerID, nil
}

// insertReversalLedger writes one opposite-direction ledger row tied to the
// original row through reversal_of_id. It is never used for normal postings.
func (p *PostingService) insertReversalLedger(ctx context.Context, tx *sql.Tx, tenantID, postingID int64, documentID int64, e ledgerEntry, occurredAt time.Time) (int64, error) {
	id := p.ids.Next()
	var posting any
	if postingID != 0 {
		posting = postingID
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO inv_stock_ledger
		    (id, tenant_id, product_id, sku_id, warehouse_id, batch_no, document_id,
		     document_line_id, posting_id, biz_type, direction, quantity, unit_cost,
		     amount, occurred_at, reversal_of_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, tenantID, e.productID, e.skuID, e.warehouseID, e.batchNo, documentID,
		e.lineID, posting, e.bizType, -e.direction, dec.FormatQty(e.quantity.Neg()),
		dec.FormatCost(e.unitCost), dec.FormatAmount(e.amount.Neg()), occurredAt, e.id,
	); err != nil {
		return 0, fmt.Errorf("insert reversal ledger: %w", err)
	}
	return id, nil
}

func mapMovementError(err error, line PostingLine, available ...decimal.Decimal) error {
	if errors.Is(err, ErrInsufficientStock) {
		label := line.ProductName
		if line.ProductCode != "" {
			label = strings.TrimSpace(line.ProductCode + " " + line.ProductName)
		}
		if label == "" {
			label = fmt.Sprintf("product %d", line.ProductID)
		}
		warehouse := line.WarehouseName
		if warehouse == "" {
			warehouse = fmt.Sprintf("warehouse %d", line.WarehouseID)
		}
		msg := fmt.Sprintf("库存不足：商品 %s 在仓库 %s 可用数量不足，需要 %s",
			label, warehouse, dec.FormatQty(line.BaseQuantity))
		if len(available) > 0 {
			msg = fmt.Sprintf("库存不足：商品 %s 在仓库 %s 可用 %s，需要 %s",
				label, warehouse, dec.FormatQty(available[0]), dec.FormatQty(line.BaseQuantity))
		}
		return apperr.New(apperr.CodeInsufficientStock, msg).
			WithField("product_id", msg)
	}
	return apperr.Validation(err.Error())
}
