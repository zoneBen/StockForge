package inventory_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sync/atomic"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/database"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/idgen"
	"stockforge/server/internal/modules/inventory"
	"stockforge/server/internal/modules/masterdata"
)

// One generator per test process keeps snowflake ids unique across envs.
var integrationIDs = idgen.MustNew(991)

var envSequence atomic.Int64

type testDocLine struct {
	quantity          decimal.Decimal
	batchNo           string
	sourceLineID      int64
	targetWarehouseID int64
}

type lotTestEnv struct {
	t          *testing.T
	ctx        context.Context
	db         *sql.DB
	ids        *idgen.Generator
	posting    *inventory.PostingService
	store      *inventory.Store
	svc        *inventory.Service
	caps       *authx.Capabilities
	tenantID   int64
	productID  int64
	skuID      int64
	unitID     int64
	categoryID int64
	wh1        int64
	wh2        int64
	suffix     string
	docIDs     []int64
}

func newLotTestEnv(t *testing.T) *lotTestEnv {
	t.Helper()
	dsn := os.Getenv("STOCKFORGE_TEST_DSN")
	if dsn == "" {
		t.Skip("STOCKFORGE_TEST_DSN is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	t.Cleanup(cancel)

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("ping db: %v", err)
	}
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	ids := integrationIDs
	now := clock.System{}
	mdSvc := masterdata.NewService(masterdata.NewStore(db, ids, now))
	actor := audit.Actor{TenantID: 1, UserID: 1}
	suffix := fmt.Sprintf("%d_%d", time.Now().UnixNano()%1_000_000_000, envSequence.Add(1))

	env := &lotTestEnv{
		t: t, ctx: ctx, db: db, ids: ids, tenantID: 1, suffix: suffix,
		caps: &authx.Capabilities{TenantID: 1, UserID: 1},
	}
	unit, err := mdSvc.CreateUnit(ctx, actor, "U"+suffix, 0)
	if err != nil {
		t.Fatalf("create unit: %v", err)
	}
	env.unitID = mustInt(t, unit.ID)
	category, err := mdSvc.CreateCategory(ctx, actor, "C"+suffix, 0, 0)
	if err != nil {
		t.Fatalf("create category: %v", err)
	}
	env.categoryID = mustInt(t, category.ID)
	wh1, err := mdSvc.CreateWarehouse(ctx, actor, masterdata.WarehouseInput{Code: "W1" + suffix, Name: "主仓" + suffix})
	if err != nil {
		t.Fatalf("create warehouse 1: %v", err)
	}
	env.wh1 = mustInt(t, wh1.ID)
	wh2, err := mdSvc.CreateWarehouse(ctx, actor, masterdata.WarehouseInput{Code: "W2" + suffix, Name: "分仓" + suffix})
	if err != nil {
		t.Fatalf("create warehouse 2: %v", err)
	}
	env.wh2 = mustInt(t, wh2.ID)
	enabled := true
	product, err := mdSvc.CreateProduct(ctx, actor, masterdata.ProductInput{
		Code: "P" + suffix, Name: "追溯商品" + suffix,
		CategoryID: env.categoryID, ProductType: masterdata.ProductFinished, BaseUnitID: env.unitID,
		Enabled: &enabled, PurchasePrice: decOf("10"), RetailPrice: decOf("15"),
	})
	if err != nil {
		t.Fatalf("create product: %v", err)
	}
	env.productID = mustInt(t, product.ID)
	env.skuID = mustInt(t, product.DefaultSKUID)

	env.store = inventory.NewStore(db)
	env.posting = inventory.NewPostingService(db, ids, now)
	env.svc = inventory.NewService(env.store)
	env.svc.SetDocumentAccess(func(*authx.Capabilities, string, int64) bool { return true })

	t.Cleanup(func() { env.cleanup() })
	return env
}

func (e *lotTestEnv) cleanup() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for _, docID := range e.docIDs {
		_, _ = e.db.ExecContext(ctx, `DELETE FROM inv_lot_consumption WHERE tenant_id = ? AND (out_document_id = ? OR in_document_id = ?)`, e.tenantID, docID, docID)
		_, _ = e.db.ExecContext(ctx, `DELETE FROM inv_stock_ledger WHERE tenant_id = ? AND document_id = ?`, e.tenantID, docID)
		_, _ = e.db.ExecContext(ctx, `DELETE FROM inv_stock_posting WHERE tenant_id = ? AND document_id = ?`, e.tenantID, docID)
		_, _ = e.db.ExecContext(ctx, `DELETE FROM biz_document_line WHERE tenant_id = ? AND document_id = ?`, e.tenantID, docID)
		_, _ = e.db.ExecContext(ctx, `DELETE FROM biz_document WHERE tenant_id = ? AND id = ?`, e.tenantID, docID)
	}
	_, _ = e.db.ExecContext(ctx, `DELETE FROM inv_lot_consumption WHERE tenant_id = ? AND lot_id IN (SELECT id FROM inv_stock_lot WHERE tenant_id = ? AND product_id = ?)`, e.tenantID, e.tenantID, e.productID)
	_, _ = e.db.ExecContext(ctx, `DELETE FROM inv_stock_lot WHERE tenant_id = ? AND product_id = ?`, e.tenantID, e.productID)
	_, _ = e.db.ExecContext(ctx, `DELETE FROM inv_stock_balance WHERE tenant_id = ? AND product_id = ?`, e.tenantID, e.productID)
	_, _ = e.db.ExecContext(ctx, `DELETE FROM md_unit_conversion WHERE tenant_id = ? AND product_id = ?`, e.tenantID, e.productID)
	_, _ = e.db.ExecContext(ctx, `DELETE FROM md_product_sku WHERE tenant_id = ? AND product_id = ?`, e.tenantID, e.productID)
	_, _ = e.db.ExecContext(ctx, `DELETE FROM md_product WHERE tenant_id = ? AND id = ?`, e.tenantID, e.productID)
	for _, id := range []int64{e.wh1, e.wh2} {
		_, _ = e.db.ExecContext(ctx, `DELETE FROM md_warehouse WHERE tenant_id = ? AND id = ?`, e.tenantID, id)
	}
	_, _ = e.db.ExecContext(ctx, `DELETE FROM md_category WHERE tenant_id = ? AND id = ?`, e.tenantID, e.categoryID)
	_, _ = e.db.ExecContext(ctx, `DELETE FROM md_unit WHERE tenant_id = ? AND id = ?`, e.tenantID, e.unitID)
	_ = e.db.Close()
}

// createDoc writes an approved document with its lines and returns the ids.
func (e *lotTestEnv) createDoc(t *testing.T, docType string, warehouseID, sourceDocID int64, lines []testDocLine) (int64, []int64) {
	t.Helper()
	docID := e.ids.Next()
	docNo := fmt.Sprintf("T%s-%d", e.suffix, docID)
	today := time.Now().UTC().Format("2006-01-02")
	var totalQty decimal.Decimal
	for _, line := range lines {
		totalQty = totalQty.Add(line.quantity)
	}
	if _, err := e.db.ExecContext(e.ctx, `
		INSERT INTO biz_document
		    (id, tenant_id, doc_type, doc_no, doc_date, status, source_doc_id,
		     warehouse_id, total_qty, total_amount, created_by)
		VALUES (?, ?, ?, ?, ?, 'APPROVED', ?, ?, ?, 0, 1)`,
		docID, e.tenantID, docType, docNo, today, testNullableID(sourceDocID),
		warehouseID, dec.FormatQty(totalQty)); err != nil {
		t.Fatalf("insert document: %v", err)
	}
	lineIDs := make([]int64, 0, len(lines))
	for i, line := range lines {
		lineID := e.ids.Next()
		lineIDs = append(lineIDs, lineID)
		if _, err := e.db.ExecContext(e.ctx, `
			INSERT INTO biz_document_line
			    (id, tenant_id, document_id, line_no, product_id, sku_id, unit_id,
			     quantity, base_quantity, unit_price, amount, warehouse_id,
			     target_warehouse_id, batch_no, source_line_id)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 0, ?, ?, ?, ?)`,
			lineID, e.tenantID, docID, i+1, e.productID, e.skuID, e.unitID,
			dec.FormatQty(line.quantity), dec.FormatQty(line.quantity), warehouseID,
			testNullableID(line.targetWarehouseID), line.batchNo, testNullableID(line.sourceLineID)); err != nil {
			t.Fatalf("insert document line: %v", err)
		}
	}
	e.docIDs = append(e.docIDs, docID)
	return docID, lineIDs
}

func (e *lotTestEnv) postDoc(t *testing.T, docID int64, docType string, direction int, lines []inventory.PostingLine) error {
	t.Helper()
	tx, err := e.db.BeginTx(e.ctx, nil)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	postingID, err := e.posting.CreatePostingTx(e.ctx, tx, e.tenantID, docID, time.Now())
	if err != nil {
		return err
	}
	occurredAt := time.Now().UTC()
	if err := e.posting.PostTx(e.ctx, tx, inventory.PostingInput{
		TenantID: e.tenantID, PostingID: postingID,
		Document: inventory.PostingDocument{ID: docID, DocType: docType, OccurredAt: occurredAt},
		Lines:    lines, Direction: direction, BizType: docType,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (e *lotTestEnv) mustPost(t *testing.T, docID int64, docType string, direction int, lines []inventory.PostingLine) {
	t.Helper()
	if err := e.postDoc(t, docID, docType, direction, lines); err != nil {
		t.Fatalf("post %s: %v", docType, err)
	}
}

func (e *lotTestEnv) postTransfer(t *testing.T, docID int64, lines []inventory.TransferLine) error {
	t.Helper()
	tx, err := e.db.BeginTx(e.ctx, nil)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	postingID, err := e.posting.CreatePostingTx(e.ctx, tx, e.tenantID, docID, time.Now())
	if err != nil {
		return err
	}
	if err := e.posting.PostTransferTx(e.ctx, tx, e.tenantID, postingID, inventory.PostingDocument{
		ID: docID, DocType: "TRANSFER", OccurredAt: time.Now().UTC(),
	}, lines, 1); err != nil {
		return err
	}
	return tx.Commit()
}

func (e *lotTestEnv) postAdjustment(t *testing.T, docID int64, lines []inventory.AdjustmentLine) error {
	t.Helper()
	tx, err := e.db.BeginTx(e.ctx, nil)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	postingID, err := e.posting.CreatePostingTx(e.ctx, tx, e.tenantID, docID, time.Now())
	if err != nil {
		return err
	}
	if err := e.posting.PostAdjustmentTx(e.ctx, tx, e.tenantID, postingID, inventory.PostingDocument{
		ID: docID, DocType: "STOCKTAKE_ADJUST", OccurredAt: time.Now().UTC(),
	}, lines, 1); err != nil {
		return err
	}
	return tx.Commit()
}

func (e *lotTestEnv) reverseDoc(docID int64) error {
	tx, err := e.db.BeginTx(e.ctx, nil)
	if err != nil {
		e.t.Fatalf("begin tx: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := e.posting.ReverseDocumentTx(e.ctx, tx, e.tenantID, docID, 1); err != nil {
		return err
	}
	return tx.Commit()
}

func (e *lotTestEnv) lotSum(t *testing.T, warehouseID int64) decimal.Decimal {
	t.Helper()
	var raw string
	if err := e.db.QueryRowContext(e.ctx, `
		SELECT COALESCE(SUM(remaining_qty), 0) FROM inv_stock_lot
		WHERE tenant_id = ? AND product_id = ? AND sku_id = ? AND warehouse_id = ?`,
		e.tenantID, e.productID, e.skuID, warehouseID).Scan(&raw); err != nil {
		t.Fatalf("sum lots: %v", err)
	}
	value, err := dec.FromDB(raw)
	if err != nil {
		t.Fatalf("parse lot sum: %v", err)
	}
	return value
}

func (e *lotTestEnv) assertLots(t *testing.T, warehouseID int64, want string) {
	t.Helper()
	if got := e.lotSum(t, warehouseID); !got.Equal(decOf(want)) {
		t.Fatalf("lot remainder wh%d = %s, want %s", warehouseID, got, want)
	}
}

func (e *lotTestEnv) balance(t *testing.T, warehouseID int64) decimal.Decimal {
	t.Helper()
	var raw string
	err := e.db.QueryRowContext(e.ctx, `
		SELECT quantity FROM inv_stock_balance
		WHERE tenant_id = ? AND product_id = ? AND sku_id = ? AND warehouse_id = ?`,
		e.tenantID, e.productID, e.skuID, warehouseID).Scan(&raw)
	if err == sql.ErrNoRows {
		return decimal.Zero
	}
	if err != nil {
		t.Fatalf("read balance: %v", err)
	}
	value, err := dec.FromDB(raw)
	if err != nil {
		t.Fatalf("parse balance: %v", err)
	}
	return value
}

func (e *lotTestEnv) assertInvariant(t *testing.T, warehouseID int64) {
	t.Helper()
	if got, want := e.lotSum(t, warehouseID), e.balance(t, warehouseID); !got.Equal(want) {
		t.Fatalf("lot invariant wh%d: lots %s vs balance %s", warehouseID, got, want)
	}
}

func (e *lotTestEnv) trace(t *testing.T, docID int64) *inventory.TraceDTO {
	t.Helper()
	out, err := e.svc.Trace(e.ctx, e.tenantID, e.caps, docID, inventory.TraceOptions{Depth: 3, MaxNodes: 200})
	if err != nil {
		t.Fatalf("trace %d: %v", docID, err)
	}
	return out
}

func (e *lotTestEnv) postingLine(lineID int64, warehouseID int64, qty, cost string, explicit bool, batchNo string) inventory.PostingLine {
	return inventory.PostingLine{
		DocumentLineID: lineID, ProductID: e.productID, SKUID: e.skuID,
		WarehouseID: warehouseID, BaseQuantity: decOf(qty),
		UnitCost: decOf(cost), ExplicitCost: explicit, BatchNo: batchNo,
	}
}

func TestInventoryLotFIFOTraceAndDirection(t *testing.T) {
	e := newLotTestEnv(t)

	receiptA, linesA := e.createDoc(t, "PURCHASE_RECEIPT", e.wh1, 0, []testDocLine{{quantity: decOf("10")}})
	e.mustPost(t, receiptA, "PURCHASE_RECEIPT", 1, []inventory.PostingLine{e.postingLine(linesA[0], e.wh1, "10", "10", true, "")})
	receiptB, linesB := e.createDoc(t, "PURCHASE_RECEIPT", e.wh1, 0, []testDocLine{{quantity: decOf("5")}})
	e.mustPost(t, receiptB, "PURCHASE_RECEIPT", 1, []inventory.PostingLine{e.postingLine(linesB[0], e.wh1, "5", "12", true, "")})
	e.assertInvariant(t, e.wh1)

	outDoc, outLines := e.createDoc(t, "OTHER_OUT", e.wh1, 0, []testDocLine{{quantity: decOf("12")}})
	e.mustPost(t, outDoc, "OTHER_OUT", -1, []inventory.PostingLine{e.postingLine(outLines[0], e.wh1, "12", "0", false, "")})
	e.assertInvariant(t, e.wh1)
	e.assertLots(t, e.wh1, "3")

	// Allocated amounts must sum to the outbound ledger amount exactly.
	var allocated string
	if err := e.db.QueryRowContext(e.ctx, `
		SELECT COALESCE(SUM(allocated_amount), 0) FROM inv_lot_consumption
		WHERE tenant_id = ? AND out_document_id = ?`, e.tenantID, outDoc).Scan(&allocated); err != nil {
		t.Fatalf("sum consumption: %v", err)
	}
	var ledgerAmount string
	if err := e.db.QueryRowContext(e.ctx, `
		SELECT amount FROM inv_stock_ledger
		WHERE tenant_id = ? AND document_id = ? AND direction = -1`, e.tenantID, outDoc).Scan(&ledgerAmount); err != nil {
		t.Fatalf("read ledger amount: %v", err)
	}
	allocatedValue, _ := dec.FromDB(allocated)
	ledgerValue, _ := dec.FromDB(ledgerAmount)
	if !allocatedValue.Equal(ledgerValue.Abs()) {
		t.Fatalf("allocated %s != ledger amount %s", allocatedValue, ledgerValue)
	}

	trace := e.trace(t, outDoc)
	if trace.Document.Direction != "OUT" || len(trace.Lines) != 1 {
		t.Fatalf("trace header = %#v", trace.Document)
	}
	line := trace.Lines[0]
	if len(line.Sources) != 2 || !line.HasSourceData || line.NoSourceReason != "" {
		t.Fatalf("sources = %d has=%v reason=%q", len(line.Sources), line.HasSourceData, line.NoSourceReason)
	}
	if line.Sources[0].Document == nil || line.Sources[0].Document.ID != idString(receiptA) {
		t.Fatalf("first source doc = %#v", line.Sources[0].Document)
	}
	if line.Sources[1].Document == nil || line.Sources[1].Document.ID != idString(receiptB) {
		t.Fatalf("second source doc = %#v", line.Sources[1].Document)
	}

	receiptTrace := e.trace(t, receiptA)
	if len(receiptTrace.Lines[0].ConsumedBy) != 1 {
		t.Fatalf("receipt consumed_by = %#v", receiptTrace.Lines[0].ConsumedBy)
	}
	if receiptTrace.Lines[0].ConsumedBy[0].Document.ID != idString(outDoc) {
		t.Fatalf("consumer doc = %#v", receiptTrace.Lines[0].ConsumedBy[0].Document)
	}

	// Ledger direction filter.
	inbound, totalIn, err := e.store.ListLedger(e.ctx, e.tenantID, nil, false,
		inventory.LedgerFilter{ProductID: e.productID, Direction: 1}, httpx.DefaultPagination())
	if err != nil || totalIn != 2 || len(inbound) != 2 {
		t.Fatalf("direction=1 total=%d err=%v", totalIn, err)
	}
	for _, row := range inbound {
		if row.Direction != 1 {
			t.Fatalf("direction=1 returned %d", row.Direction)
		}
	}
	outbound, totalOut, err := e.store.ListLedger(e.ctx, e.tenantID, nil, false,
		inventory.LedgerFilter{ProductID: e.productID, Direction: -1}, httpx.DefaultPagination())
	if err != nil || totalOut != 1 || len(outbound) != 1 || outbound[0].Direction != -1 {
		t.Fatalf("direction=-1 total=%d err=%v", totalOut, err)
	}
}

func TestInventoryLotBatchRestriction(t *testing.T) {
	e := newLotTestEnv(t)

	receiptA, linesA := e.createDoc(t, "PURCHASE_RECEIPT", e.wh1, 0, []testDocLine{{quantity: decOf("3"), batchNo: "B1"}})
	e.mustPost(t, receiptA, "PURCHASE_RECEIPT", 1, []inventory.PostingLine{e.postingLine(linesA[0], e.wh1, "3", "10", true, "B1")})
	receiptB, linesB := e.createDoc(t, "PURCHASE_RECEIPT", e.wh1, 0, []testDocLine{{quantity: decOf("5"), batchNo: "B2"}})
	e.mustPost(t, receiptB, "PURCHASE_RECEIPT", 1, []inventory.PostingLine{e.postingLine(linesB[0], e.wh1, "5", "12", true, "B2")})

	outB, outBLines := e.createDoc(t, "OTHER_OUT", e.wh1, 0, []testDocLine{{quantity: decOf("4"), batchNo: "B2"}})
	e.mustPost(t, outB, "OTHER_OUT", -1, []inventory.PostingLine{e.postingLine(outBLines[0], e.wh1, "4", "0", false, "B2")})
	traceB := e.trace(t, outB)
	if len(traceB.Lines[0].Sources) != 1 || traceB.Lines[0].Sources[0].BatchNo != "B2" ||
		traceB.Lines[0].Sources[0].Document.ID != idString(receiptB) {
		t.Fatalf("batch B2 sources = %#v", traceB.Lines[0].Sources)
	}

	outA, outALines := e.createDoc(t, "OTHER_OUT", e.wh1, 0, []testDocLine{{quantity: decOf("2"), batchNo: "B1"}})
	e.mustPost(t, outA, "OTHER_OUT", -1, []inventory.PostingLine{e.postingLine(outALines[0], e.wh1, "2", "0", false, "B1")})
	e.assertInvariant(t, e.wh1)
	e.assertLots(t, e.wh1, "2")

	// Only 1 B1 remains; a 5-unit B1 outbound must not fall back to B2.
	over, overLines := e.createDoc(t, "OTHER_OUT", e.wh1, 0, []testDocLine{{quantity: decOf("5"), batchNo: "B1"}})
	err := e.postDoc(t, over, "OTHER_OUT", -1, []inventory.PostingLine{e.postingLine(overLines[0], e.wh1, "5", "0", false, "B1")})
	domainErr, ok := apperr.As(err)
	if !ok || domainErr.Code != apperr.CodeInsufficientStock {
		t.Fatalf("over-batch error = %v, want INSUFFICIENT_STOCK", err)
	}
	e.assertInvariant(t, e.wh1)
}

func TestInventoryLotPurchaseReturnSourceRestriction(t *testing.T) {
	e := newLotTestEnv(t)

	receiptA, linesA := e.createDoc(t, "PURCHASE_RECEIPT", e.wh1, 0, []testDocLine{{quantity: decOf("5")}})
	e.mustPost(t, receiptA, "PURCHASE_RECEIPT", 1, []inventory.PostingLine{e.postingLine(linesA[0], e.wh1, "5", "10", true, "")})
	receiptB, linesB := e.createDoc(t, "PURCHASE_RECEIPT", e.wh1, 0, []testDocLine{{quantity: decOf("5")}})
	e.mustPost(t, receiptB, "PURCHASE_RECEIPT", 1, []inventory.PostingLine{e.postingLine(linesB[0], e.wh1, "5", "20", true, "")})

	ret, retLines := e.createDoc(t, "PURCHASE_RETURN", e.wh1, receiptA, []testDocLine{{quantity: decOf("5"), sourceLineID: linesA[0]}})
	returnLine := e.postingLine(retLines[0], e.wh1, "5", "10", true, "")
	returnLine.SourceDocumentID = receiptA
	returnLine.SourceLineID = linesA[0]
	e.mustPost(t, ret, "PURCHASE_RETURN", -1, []inventory.PostingLine{returnLine})
	e.assertInvariant(t, e.wh1)

	var remainingA, remainingB string
	_ = e.db.QueryRowContext(e.ctx, `SELECT remaining_qty FROM inv_stock_lot WHERE tenant_id = ? AND in_document_id = ?`, e.tenantID, receiptA).Scan(&remainingA)
	_ = e.db.QueryRowContext(e.ctx, `SELECT remaining_qty FROM inv_stock_lot WHERE tenant_id = ? AND in_document_id = ?`, e.tenantID, receiptB).Scan(&remainingB)
	if remainingA != "0.000000" || remainingB != "5.000000" {
		t.Fatalf("remaining A/B = %s/%s, want 0/5", remainingA, remainingB)
	}

	trace := e.trace(t, ret)
	if len(trace.Lines[0].Sources) != 1 || trace.Lines[0].Sources[0].Document.ID != idString(receiptA) {
		t.Fatalf("return sources = %#v", trace.Lines[0].Sources)
	}

	// The source receipt has no remaining lot, so a second sourced return fails.
	ret2, ret2Lines := e.createDoc(t, "PURCHASE_RETURN", e.wh1, receiptA, []testDocLine{{quantity: decOf("1"), sourceLineID: linesA[0]}})
	line2 := e.postingLine(ret2Lines[0], e.wh1, "1", "10", true, "")
	line2.SourceDocumentID = receiptA
	line2.SourceLineID = linesA[0]
	err := e.postDoc(t, ret2, "PURCHASE_RETURN", -1, []inventory.PostingLine{line2})
	domainErr, ok := apperr.As(err)
	if !ok || domainErr.Code != apperr.CodeInsufficientStock {
		t.Fatalf("second sourced return error = %v, want INSUFFICIENT_STOCK", err)
	}
}

func TestInventoryLotTransferChain(t *testing.T) {
	e := newLotTestEnv(t)

	receipt, receiptLines := e.createDoc(t, "PURCHASE_RECEIPT", e.wh1, 0, []testDocLine{{quantity: decOf("5")}})
	e.mustPost(t, receipt, "PURCHASE_RECEIPT", 1, []inventory.PostingLine{e.postingLine(receiptLines[0], e.wh1, "5", "10", true, "")})

	transfer, transferLines := e.createDoc(t, "TRANSFER", e.wh1, 0, []testDocLine{{quantity: decOf("3"), targetWarehouseID: e.wh2}})
	if err := e.postTransfer(t, transfer, []inventory.TransferLine{{
		DocumentLineID: transferLines[0], ProductID: e.productID, SKUID: e.skuID,
		SourceWarehouseID: e.wh1, TargetWarehouseID: e.wh2, BaseQuantity: decOf("3"),
	}}); err != nil {
		t.Fatalf("post transfer: %v", err)
	}
	e.assertInvariant(t, e.wh1)
	e.assertInvariant(t, e.wh2)
	e.assertLots(t, e.wh1, "2")
	e.assertLots(t, e.wh2, "3")

	var (
		originLotID int64
		originType  string
	)
	if err := e.db.QueryRowContext(e.ctx, `
		SELECT COALESCE(origin_lot_id, 0), origin_type FROM inv_stock_lot
		WHERE tenant_id = ? AND warehouse_id = ? AND remaining_qty > 0`,
		e.tenantID, e.wh2).Scan(&originLotID, &originType); err != nil {
		t.Fatalf("read target lot: %v", err)
	}
	if originLotID == 0 || originType != "TRANSFER" {
		t.Fatalf("target lot origin = %d/%s", originLotID, originType)
	}

	traceTransfer := e.trace(t, transfer)
	if traceTransfer.Document.Direction != "NONE" || len(traceTransfer.Lines[0].Sources) != 1 {
		t.Fatalf("transfer trace = %#v", traceTransfer.Lines[0])
	}
	if traceTransfer.Lines[0].Sources[0].Document.ID != idString(receipt) {
		t.Fatalf("transfer source doc = %#v", traceTransfer.Lines[0].Sources[0].Document)
	}

	out, outLines := e.createDoc(t, "OTHER_OUT", e.wh2, 0, []testDocLine{{quantity: decOf("2")}})
	e.mustPost(t, out, "OTHER_OUT", -1, []inventory.PostingLine{e.postingLine(outLines[0], e.wh2, "2", "0", false, "")})
	traceOut := e.trace(t, out)
	source := traceOut.Lines[0].Sources[0]
	if source.Document.ID != idString(transfer) {
		t.Fatalf("target outbound source = %#v", source.Document)
	}
	if len(source.Upstream) != 1 || source.Upstream[0].Document.ID != idString(receipt) {
		t.Fatalf("transfer upstream = %#v", source.Upstream)
	}

	traceTransfer = e.trace(t, transfer)
	if len(traceTransfer.Lines[0].ConsumedBy) != 1 ||
		traceTransfer.Lines[0].ConsumedBy[0].Document.ID != idString(out) {
		t.Fatalf("transfer consumed_by = %#v", traceTransfer.Lines[0].ConsumedBy)
	}

	// The target lot has been consumed, so the inbound leg cannot be reversed
	// until the downstream outbound is reversed.
	if err := e.reverseDoc(transfer); err == nil {
		t.Fatal("reversing a consumed transfer inbound was accepted")
	} else if domainErr, ok := apperr.As(err); !ok || domainErr.Code != apperr.CodeConflict {
		t.Fatalf("transfer reversal error = %v, want CONFLICT", err)
	}
	if err := e.reverseDoc(out); err != nil {
		t.Fatalf("reverse downstream outbound: %v", err)
	}
	if err := e.reverseDoc(transfer); err != nil {
		t.Fatalf("reverse transfer: %v", err)
	}
	e.assertInvariant(t, e.wh1)
	e.assertInvariant(t, e.wh2)
	e.assertLots(t, e.wh1, "5")
	e.assertLots(t, e.wh2, "0")
}

func TestInventoryProductionReceiptUpstream(t *testing.T) {
	e := newLotTestEnv(t)

	component, componentLines := e.createDoc(t, "PURCHASE_RECEIPT", e.wh1, 0, []testDocLine{{quantity: decOf("5")}})
	e.mustPost(t, component, "PURCHASE_RECEIPT", 1, []inventory.PostingLine{e.postingLine(componentLines[0], e.wh1, "5", "10", true, "")})

	// Production documents point at a work-order id in source_doc_id. Trace only
	// needs the business documents, not the work-order row itself.
	workOrderID := e.ids.Next()
	issue, issueLines := e.createDoc(t, "PRODUCTION_ISSUE", e.wh1, workOrderID, []testDocLine{{quantity: decOf("5")}})
	e.mustPost(t, issue, "PRODUCTION_ISSUE", -1, []inventory.PostingLine{e.postingLine(issueLines[0], e.wh1, "5", "0", false, "")})
	receipt, receiptLines := e.createDoc(t, "PRODUCTION_RECEIPT", e.wh1, workOrderID, []testDocLine{{quantity: decOf("2")}})
	e.mustPost(t, receipt, "PRODUCTION_RECEIPT", 1, []inventory.PostingLine{e.postingLine(receiptLines[0], e.wh1, "2", "30", true, "")})

	out, outLines := e.createDoc(t, "OTHER_OUT", e.wh1, 0, []testDocLine{{quantity: decOf("2")}})
	e.mustPost(t, out, "OTHER_OUT", -1, []inventory.PostingLine{e.postingLine(outLines[0], e.wh1, "2", "0", false, "")})

	source := e.trace(t, out).Lines[0].Sources[0]
	if source.Document == nil || source.Document.DocType != "PRODUCTION_RECEIPT" {
		t.Fatalf("production source doc = %#v", source.Document)
	}
	if len(source.Upstream) != 1 {
		t.Fatalf("production upstream = %#v", source.Upstream)
	}
	componentSource := source.Upstream[0]
	if componentSource.Document == nil || componentSource.Document.ID != idString(component) {
		t.Fatalf("component source = %#v", componentSource.Document)
	}
}

func TestInventoryReversalRestoresAndBlocksConsumedInbound(t *testing.T) {
	e := newLotTestEnv(t)

	receipt, receiptLines := e.createDoc(t, "PURCHASE_RECEIPT", e.wh1, 0, []testDocLine{{quantity: decOf("10")}})
	e.mustPost(t, receipt, "PURCHASE_RECEIPT", 1, []inventory.PostingLine{e.postingLine(receiptLines[0], e.wh1, "10", "10", true, "")})
	out, outLines := e.createDoc(t, "OTHER_OUT", e.wh1, 0, []testDocLine{{quantity: decOf("4")}})
	e.mustPost(t, out, "OTHER_OUT", -1, []inventory.PostingLine{e.postingLine(outLines[0], e.wh1, "4", "0", false, "")})

	// The receipt lot has been consumed, so its inbound reversal must be refused.
	if err := e.reverseDoc(receipt); err == nil {
		t.Fatal("reversing a consumed inbound was accepted")
	} else if domainErr, ok := apperr.As(err); !ok || domainErr.Code != apperr.CodeConflict {
		t.Fatalf("consumed inbound error = %v, want CONFLICT", err)
	}
	e.assertInvariant(t, e.wh1)

	if err := e.reverseDoc(out); err != nil {
		t.Fatalf("reverse outbound: %v", err)
	}
	e.assertInvariant(t, e.wh1)
	e.assertLots(t, e.wh1, "10")
	if len(e.trace(t, receipt).Lines[0].ConsumedBy) != 0 {
		t.Fatalf("reversed consumption still visible: %#v", e.trace(t, receipt).Lines[0].ConsumedBy)
	}

	if err := e.reverseDoc(receipt); err != nil {
		t.Fatalf("reverse receipt: %v", err)
	}
	e.assertInvariant(t, e.wh1)
	if balance := e.balance(t, e.wh1); !balance.IsZero() {
		t.Fatalf("balance after reversing receipt = %s", balance)
	}
	var reversalRows int
	if err := e.db.QueryRowContext(e.ctx, `
		SELECT COUNT(*) FROM inv_stock_ledger
		WHERE tenant_id = ? AND document_id = ? AND reversal_of_id IS NOT NULL`,
		e.tenantID, receipt).Scan(&reversalRows); err != nil {
		t.Fatalf("count reversal rows: %v", err)
	}
	if reversalRows != 1 {
		t.Fatalf("receipt reversal rows = %d, want 1", reversalRows)
	}
}

func TestInventoryAdjustmentLotsAndReversal(t *testing.T) {
	e := newLotTestEnv(t)

	receipt, receiptLines := e.createDoc(t, "PURCHASE_RECEIPT", e.wh1, 0, []testDocLine{{quantity: decOf("10")}})
	e.mustPost(t, receipt, "PURCHASE_RECEIPT", 1, []inventory.PostingLine{e.postingLine(receiptLines[0], e.wh1, "10", "10", true, "")})

	// Gain: create an ADJUSTMENT_GAIN lot.
	gain, gainLines := e.createDoc(t, "STOCKTAKE_ADJUST", e.wh1, 0, []testDocLine{{quantity: decOf("12")}})
	if err := e.postAdjustment(t, gain, []inventory.AdjustmentLine{{
		DocumentLineID: gainLines[0], ProductID: e.productID, SKUID: e.skuID,
		WarehouseID: e.wh1, CountedQuantity: decOf("12"),
	}}); err != nil {
		t.Fatalf("post gain: %v", err)
	}
	e.assertInvariant(t, e.wh1)
	e.assertLots(t, e.wh1, "12")
	var gainLots int
	_ = e.db.QueryRowContext(e.ctx, `SELECT COUNT(*) FROM inv_stock_lot
		WHERE tenant_id = ? AND product_id = ? AND origin_type = 'ADJUSTMENT_GAIN'`,
		e.tenantID, e.productID).Scan(&gainLots)
	if gainLots != 1 {
		t.Fatalf("adjustment gain lots = %d, want 1", gainLots)
	}
	if err := e.reverseDoc(gain); err != nil {
		t.Fatalf("reverse gain: %v", err)
	}
	e.assertInvariant(t, e.wh1)
	e.assertLots(t, e.wh1, "10")

	// Loss: consume lots outbound, then restore them on reversal.
	loss, lossLines := e.createDoc(t, "STOCKTAKE_ADJUST", e.wh1, 0, []testDocLine{{quantity: decOf("7")}})
	if err := e.postAdjustment(t, loss, []inventory.AdjustmentLine{{
		DocumentLineID: lossLines[0], ProductID: e.productID, SKUID: e.skuID,
		WarehouseID: e.wh1, CountedQuantity: decOf("7"),
	}}); err != nil {
		t.Fatalf("post loss: %v", err)
	}
	e.assertInvariant(t, e.wh1)
	e.assertLots(t, e.wh1, "7")
	var consumptions int
	_ = e.db.QueryRowContext(e.ctx, `SELECT COUNT(*) FROM inv_lot_consumption
		WHERE tenant_id = ? AND out_document_id = ?`, e.tenantID, loss).Scan(&consumptions)
	if consumptions != 1 {
		t.Fatalf("adjustment loss consumptions = %d, want 1", consumptions)
	}
	if err := e.reverseDoc(loss); err != nil {
		t.Fatalf("reverse loss: %v", err)
	}
	e.assertInvariant(t, e.wh1)
	e.assertLots(t, e.wh1, "10")
}

func TestInventoryOpeningLotTrace(t *testing.T) {
	e := newLotTestEnv(t)

	openingID := -e.ids.Next()
	if _, err := e.db.ExecContext(e.ctx, `
		INSERT INTO inv_stock_lot
		    (id, tenant_id, product_id, sku_id, warehouse_id, batch_no,
		     received_qty, remaining_qty, unit_cost, origin_type)
		VALUES (?, ?, ?, ?, ?, '', 4, 4, 7, 'OPENING')`,
		openingID, e.tenantID, e.productID, e.skuID, e.wh1); err != nil {
		t.Fatalf("insert opening lot: %v", err)
	}
	if _, err := e.db.ExecContext(e.ctx, `
		INSERT INTO inv_stock_balance (tenant_id, product_id, sku_id, warehouse_id, quantity, avg_cost)
		VALUES (?, ?, ?, ?, 4, 7)`, e.tenantID, e.productID, e.skuID, e.wh1); err != nil {
		t.Fatalf("insert opening balance: %v", err)
	}

	out, outLines := e.createDoc(t, "OTHER_OUT", e.wh1, 0, []testDocLine{{quantity: decOf("4")}})
	e.mustPost(t, out, "OTHER_OUT", -1, []inventory.PostingLine{e.postingLine(outLines[0], e.wh1, "4", "0", false, "")})
	e.assertInvariant(t, e.wh1)
	e.assertLots(t, e.wh1, "0")

	source := e.trace(t, out).Lines[0].Sources[0]
	if source.OriginType != "OPENING" || source.Document != nil {
		t.Fatalf("opening source = %#v", source)
	}
	if source.UnitCost == nil || *source.UnitCost != "7.000000" {
		t.Fatalf("opening unit cost = %#v", source.UnitCost)
	}
}

func TestInventoryLegacyOutboundHistorical(t *testing.T) {
	e := newLotTestEnv(t)

	legacy, _ := e.createDoc(t, "OTHER_OUT", e.wh1, 0, []testDocLine{{quantity: decOf("2")}})
	trace := e.trace(t, legacy)
	if trace.Document.Direction != "OUT" {
		t.Fatalf("legacy direction = %s", trace.Document.Direction)
	}
	line := trace.Lines[0]
	if line.HasSourceData || line.NoSourceReason != "HISTORICAL" || len(line.Sources) != 0 {
		t.Fatalf("legacy line = %#v", line)
	}

	order, _ := e.createDoc(t, "SALES_ORDER", e.wh1, 0, []testDocLine{{quantity: decOf("1")}})
	orderTrace := e.trace(t, order)
	if orderTrace.Lines[0].NoSourceReason != "NO_INVENTORY_EFFECT" || orderTrace.Lines[0].HasSourceData {
		t.Fatalf("sales order line = %#v", orderTrace.Lines[0])
	}
}

func decOf(raw string) decimal.Decimal { return decimal.RequireFromString(raw) }

func mustInt(t *testing.T, raw string) int64 {
	t.Helper()
	var value int64
	if _, err := fmt.Sscan(raw, &value); err != nil {
		t.Fatalf("parse id %q: %v", raw, err)
	}
	return value
}

func testNullableID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

func idString(id int64) string { return fmt.Sprintf("%d", id) }
