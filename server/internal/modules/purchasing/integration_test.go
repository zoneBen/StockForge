package purchasing

import (
	"context"
	"database/sql"
	"os"
	"strconv"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/database"
	"stockforge/server/internal/core/idgen"
	"stockforge/server/internal/modules/inventory"
	"stockforge/server/internal/modules/masterdata"
)

// TestPurchaseReceiptLifecycle runs against a real MySQL database. It is
// skipped unless STOCKFORGE_TEST_DSN is set (see server/README.md).
func TestPurchaseReceiptLifecycle(t *testing.T) {
	dsn := os.Getenv("STOCKFORGE_TEST_DSN")
	if dsn == "" {
		t.Skip("STOCKFORGE_TEST_DSN is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("ping db: %v", err)
	}
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	ids := idgen.MustNew(987)
	now := clock.System{}
	mdSvc := masterdata.NewService(masterdata.NewStore(db, ids, now))
	posting := inventory.NewPostingService(db, ids, now)
	svc := NewService(NewStore(db, ids, now), mdSvc, posting, now)

	actor := audit.Actor{TenantID: 1, UserID: 1}
	caps := &authx.Capabilities{TenantID: 1, UserID: 1}
	suffix := strconv.FormatInt(time.Now().UnixNano()%1_000_000_000, 10)

	var (
		unitID, categoryID, warehouseID, partnerID, productID, skuID, documentID int64
	)
	// Register with defer (not t.Cleanup) so it runs before the deferred
	// db.Close above. t.Cleanup runs after all defers, when the pool is gone.
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cleanupCancel()
		if documentID != 0 {
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM inv_stock_ledger WHERE tenant_id = 1 AND document_id = ?`, documentID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM inv_stock_posting WHERE tenant_id = 1 AND document_id = ?`, documentID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM biz_document_line WHERE tenant_id = 1 AND document_id = ?`, documentID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM biz_document WHERE tenant_id = 1 AND id = ?`, documentID)
		}
		if productID != 0 {
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM inv_stock_balance WHERE tenant_id = 1 AND product_id = ?`, productID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM md_unit_conversion WHERE tenant_id = 1 AND product_id = ?`, productID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM md_product_sku WHERE tenant_id = 1 AND product_id = ?`, productID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM md_product WHERE tenant_id = 1 AND id = ?`, productID)
		}
		if partnerID != 0 {
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM md_partner WHERE tenant_id = 1 AND id = ?`, partnerID)
		}
		if warehouseID != 0 {
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM md_warehouse WHERE tenant_id = 1 AND id = ?`, warehouseID)
		}
		if categoryID != 0 {
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM md_category WHERE tenant_id = 1 AND id = ?`, categoryID)
		}
		if unitID != 0 {
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM md_unit WHERE tenant_id = 1 AND id = ?`, unitID)
		}
	}()

	unit, err := mdSvc.CreateUnit(ctx, actor, "U"+suffix, 0)
	if err != nil {
		t.Fatalf("create unit: %v", err)
	}
	unitID = mustInt(t, unit.ID)

	category, err := mdSvc.CreateCategory(ctx, actor, "C"+suffix, 0, 0)
	if err != nil {
		t.Fatalf("create category: %v", err)
	}
	categoryID = mustInt(t, category.ID)

	warehouse, err := mdSvc.CreateWarehouse(ctx, actor, masterdata.WarehouseInput{
		Code: "ITWH" + suffix, Name: "测试仓" + suffix,
	})
	if err != nil {
		t.Fatalf("create warehouse: %v", err)
	}
	warehouseID = mustInt(t, warehouse.ID)

	partner, err := mdSvc.CreatePartner(ctx, actor, masterdata.PartnerInput{
		Code: "ITSUP" + suffix, Name: "测试供应商", PartnerType: masterdata.PartnerSupplier,
	})
	if err != nil {
		t.Fatalf("create partner: %v", err)
	}
	partnerID = mustInt(t, partner.ID)

	enabled := true
	product, err := mdSvc.CreateProduct(ctx, actor, masterdata.ProductInput{
		Code:           "ITP" + suffix,
		Name:           "测试商品",
		CategoryID:     categoryID,
		ProductType:    masterdata.ProductFinished,
		BaseUnitID:     unitID,
		Enabled:        &enabled,
		PurchasePrice:  decOf("10"),
		RetailPrice:    decOf("20"),
		WholesalePrice: decOf("18"),
		MinPrice:       decOf("1"),
	})
	if err != nil {
		t.Fatalf("create product: %v", err)
	}
	productID = mustInt(t, product.ID)
	skuID = mustInt(t, product.DefaultSKUID)

	doc, err := svc.Create(ctx, 1, caps, actor, DocumentInput{
		DocType:     DocTypePurchaseReceipt,
		DocDate:     time.Now().UTC(),
		PartnerID:   partnerID,
		WarehouseID: warehouseID,
		Lines: []LineInput{{
			ProductID: productID,
			Quantity:  decOf("10"),
			UnitPrice: decOf("10"),
		}},
	})
	if err != nil {
		t.Fatalf("create receipt: %v", err)
	}
	documentID = mustInt(t, doc.ID)
	if doc.Status != StatusDraft {
		t.Fatalf("new status = %s", doc.Status)
	}
	if doc.Version != 0 || doc.UpdatedAt == "" {
		t.Fatalf("new document version/updated_at = %d/%q", doc.Version, doc.UpdatedAt)
	}

	updated, err := svc.Update(ctx, 1, caps, actor, documentID, DocumentInput{
		DocType:     DocTypePurchaseReceipt,
		DocDate:     time.Now().UTC(),
		PartnerID:   partnerID,
		WarehouseID: warehouseID,
		Remark:      "updated line",
		Version:     doc.Version,
		Lines: []LineInput{{
			ProductID: productID,
			Quantity:  decOf("10"),
			UnitPrice: decOf("10"),
		}},
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Version != 1 {
		t.Fatalf("updated version = %d, want 1 (response must reflect the increment)", updated.Version)
	}
	if updated.UpdatedAt == "" {
		t.Fatal("updated_at must be present in the update response")
	}
	if updated.TotalAmount != "100.0000" || updated.Remark != "updated line" {
		t.Fatalf("updated response totals/remark = %s/%q", updated.TotalAmount, updated.Remark)
	}

	if _, err := svc.Submit(ctx, 1, caps, actor, documentID); err != nil {
		t.Fatalf("submit: %v", err)
	}
	approved, err := svc.Approve(ctx, 1, caps, actor, documentID)
	if err != nil {
		t.Fatalf("approve: %v", err)
	}
	if approved.Status != StatusApproved {
		t.Fatalf("approved status = %s", approved.Status)
	}

	assertBalance(t, ctx, db, productID, skuID, warehouseID, "10.000000", "10.000000")
	rows := readLedger(t, ctx, db, documentID)
	if len(rows) != 1 {
		t.Fatalf("ledger rows = %d, want 1", len(rows))
	}
	if rows[0].direction != 1 || rows[0].quantity != "10.000000" ||
		rows[0].unitCost != "10.000000" || rows[0].amount != "100.0000" {
		t.Fatalf("ledger row = %#v", rows[0])
	}
	firstPosting := rows[0].postingID

	unapproved, err := svc.Unapprove(ctx, 1, caps, actor, documentID)
	if err != nil {
		t.Fatalf("unapprove: %v", err)
	}
	if unapproved.Status != StatusDraft {
		t.Fatalf("unapproved status = %s", unapproved.Status)
	}
	assertBalance(t, ctx, db, productID, skuID, warehouseID, "0.000000", "0.000000")
	rows = readLedger(t, ctx, db, documentID)
	if len(rows) != 2 {
		t.Fatalf("ledger rows after unapprove = %d, want 2", len(rows))
	}
	if rows[1].direction != -1 || rows[1].quantity != "-10.000000" ||
		rows[1].unitCost != "10.000000" || rows[1].postingID != firstPosting {
		t.Fatalf("reverse ledger row = %#v, first posting %d", rows[1], firstPosting)
	}
	assertPostings(t, ctx, db, documentID, 1, 1)

	// Second cycle: approve -> unapprove must only reverse the new posting.
	if _, err := svc.Submit(ctx, 1, caps, actor, documentID); err != nil {
		t.Fatalf("submit 2: %v", err)
	}
	if _, err := svc.Approve(ctx, 1, caps, actor, documentID); err != nil {
		t.Fatalf("approve 2: %v", err)
	}
	assertBalance(t, ctx, db, productID, skuID, warehouseID, "10.000000", "10.000000")
	rows = readLedger(t, ctx, db, documentID)
	if len(rows) != 3 {
		t.Fatalf("ledger rows after second approve = %d, want 3", len(rows))
	}
	secondPosting := rows[2].postingID
	if secondPosting == firstPosting || secondPosting == 0 {
		t.Fatalf("second posting id = %d (first %d)", secondPosting, firstPosting)
	}
	if _, err := svc.Unapprove(ctx, 1, caps, actor, documentID); err != nil {
		t.Fatalf("unapprove 2: %v", err)
	}
	assertBalance(t, ctx, db, productID, skuID, warehouseID, "0.000000", "0.000000")
	rows = readLedger(t, ctx, db, documentID)
	if len(rows) != 4 {
		t.Fatalf("ledger rows after second unapprove = %d, want 4", len(rows))
	}
	wantDirections := []int{1, -1, 1, -1}
	for i, want := range wantDirections {
		if rows[i].direction != want {
			t.Fatalf("row %d direction = %d, want %d", i, rows[i].direction, want)
		}
	}
	if rows[3].postingID != secondPosting || rows[3].quantity != "-10.000000" {
		t.Fatalf("second reverse row = %#v", rows[3])
	}
	// The first cycle must remain untouched (2 rows), second cycle also 2.
	assertPostings(t, ctx, db, documentID, 2, 2)

	// Void after a third approval must reverse only the third cycle.
	if _, err := svc.Submit(ctx, 1, caps, actor, documentID); err != nil {
		t.Fatalf("submit 3: %v", err)
	}
	if _, err := svc.Approve(ctx, 1, caps, actor, documentID); err != nil {
		t.Fatalf("approve 3: %v", err)
	}
	assertBalance(t, ctx, db, productID, skuID, warehouseID, "10.000000", "10.000000")
	if _, err := svc.Void(ctx, 1, caps, actor, documentID); err != nil {
		t.Fatalf("void 3: %v", err)
	}
	assertBalance(t, ctx, db, productID, skuID, warehouseID, "0.000000", "0.000000")
	rows = readLedger(t, ctx, db, documentID)
	if len(rows) != 6 {
		t.Fatalf("ledger rows after void = %d, want 6", len(rows))
	}
	if rows[5].direction != -1 || rows[5].quantity != "-10.000000" {
		t.Fatalf("void reverse row = %#v", rows[5])
	}
	assertPostings(t, ctx, db, documentID, 3, 3)
}

type ledgerRow struct {
	direction int
	quantity  string
	unitCost  string
	amount    string
	postingID int64
}

func readLedger(t *testing.T, ctx context.Context, db *sql.DB, documentID int64) []ledgerRow {
	t.Helper()
	rows, err := db.QueryContext(ctx, `
		SELECT direction, quantity, unit_cost, amount, COALESCE(posting_id, 0)
		FROM inv_stock_ledger
		WHERE tenant_id = 1 AND document_id = ?
		ORDER BY id`, documentID)
	if err != nil {
		t.Fatalf("query ledger: %v", err)
	}
	defer rows.Close()
	var out []ledgerRow
	for rows.Next() {
		var row ledgerRow
		if err := rows.Scan(&row.direction, &row.quantity, &row.unitCost, &row.amount, &row.postingID); err != nil {
			t.Fatalf("scan ledger: %v", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("ledger rows: %v", err)
	}
	return out
}

func assertPostings(t *testing.T, ctx context.Context, db *sql.DB, documentID int64, wantTotal, wantReversed int) {
	t.Helper()
	var total, reversed int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*), COALESCE(SUM(reversed_at IS NOT NULL), 0)
		FROM inv_stock_posting
		WHERE tenant_id = 1 AND document_id = ?`, documentID).Scan(&total, &reversed); err != nil {
		t.Fatalf("query postings: %v", err)
	}
	if total != wantTotal || reversed != wantReversed {
		t.Fatalf("postings total/reversed = %d/%d, want %d/%d", total, reversed, wantTotal, wantReversed)
	}
}

func assertBalance(t *testing.T, ctx context.Context, db *sql.DB, productID, skuID, warehouseID int64, wantQty, wantCost string) {
	t.Helper()
	var quantity, avgCost string
	err := db.QueryRowContext(ctx, `
		SELECT quantity, avg_cost FROM inv_stock_balance
		WHERE tenant_id = 1 AND product_id = ? AND sku_id = ? AND warehouse_id = ?`,
		productID, skuID, warehouseID).Scan(&quantity, &avgCost)
	if err != nil {
		t.Fatalf("query balance: %v", err)
	}
	if quantity != wantQty || avgCost != wantCost {
		t.Fatalf("balance = %s @ %s, want %s @ %s", quantity, avgCost, wantQty, wantCost)
	}
}

func mustInt(t *testing.T, raw string) int64 {
	t.Helper()
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		t.Fatalf("invalid id %q", raw)
	}
	return id
}
