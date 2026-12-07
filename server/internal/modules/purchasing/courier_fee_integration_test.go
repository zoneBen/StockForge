package purchasing

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/database"
	"stockforge/server/internal/core/idgen"
	"stockforge/server/internal/modules/identity"
)

// TestCourierFeeBill creates and removes the synthetic courier payable for a
// sales delivery. Skipped unless STOCKFORGE_TEST_DSN is set.
func TestCourierFeeBill(t *testing.T) {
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
	if err := identity.Seed(ctx, db, idgen.MustNew(987), nil); err != nil {
		t.Fatalf("identity seed: %v", err)
	}

	ids := idgen.MustNew(988)
	now := clock.System{}
	svc := NewService(NewStore(db, ids, now), nil, nil, now)

	const tenantID = int64(1)
	deliveryID := ids.Next()
	courierName := "测试快递" + time.Now().Format("150405")
	doc := &Document{
		ID:               deliveryID,
		TenantID:         tenantID,
		DocType:          DocTypeSalesDelivery,
		DocNo:            "XSCK-TEST-" + time.Now().Format("150405"),
		DocDate:          time.Now().UTC(),
		ShippingFee:      decOf("12.5"),
		LogisticsCompany: courierName,
	}
	cleanup := func() {
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancelCleanup()
		_, _ = db.ExecContext(cleanupCtx, `
			DELETE FROM biz_document WHERE tenant_id = ? AND doc_type = ? AND source_doc_id = ?`,
			tenantID, courierFeeDocType, deliveryID)
		_, _ = db.ExecContext(cleanupCtx, `
			DELETE FROM md_partner WHERE tenant_id = ? AND name = ?`, tenantID, courierName)
	}
	cleanup()
	defer cleanup()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if err := svc.createCourierFeeBill(ctx, tx, doc, 1); err != nil {
		_ = tx.Rollback()
		t.Fatalf("create courier fee: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}

	var (
		partnerID   int64
		status      string
		total, debt string
	)
	if err := db.QueryRowContext(ctx, `
		SELECT partner_id, status, total_amount, debt_amount FROM biz_document
		WHERE tenant_id = ? AND doc_type = ? AND source_doc_id = ? AND deleted_at IS NULL`,
		tenantID, courierFeeDocType, deliveryID).Scan(&partnerID, &status, &total, &debt); err != nil {
		t.Fatalf("load courier fee bill: %v", err)
	}
	if status != StatusApproved || total != "12.5000" || debt != "12.5000" {
		t.Fatalf("courier fee status/total/debt = %s/%s/%s", status, total, debt)
	}
	var partnerType, partnerName string
	if err := db.QueryRowContext(ctx, `
		SELECT partner_type, name FROM md_partner WHERE tenant_id = ? AND id = ?`,
		tenantID, partnerID).Scan(&partnerType, &partnerName); err != nil {
		t.Fatalf("load courier partner: %v", err)
	}
	if partnerType != "SUPPLIER" || partnerName != courierName {
		t.Fatalf("courier partner = %s/%s, want SUPPLIER/%s", partnerType, partnerName, courierName)
	}

	// Reversal removes the unpaid fee bill.
	tx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("begin remove: %v", err)
	}
	if err := svc.removeCourierFeeBill(ctx, tx, doc); err != nil {
		_ = tx.Rollback()
		t.Fatalf("remove courier fee: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit remove: %v", err)
	}
	var live int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM biz_document
		WHERE tenant_id = ? AND doc_type = ? AND source_doc_id = ? AND deleted_at IS NULL`,
		tenantID, courierFeeDocType, deliveryID).Scan(&live); err != nil {
		t.Fatalf("count live fee: %v", err)
	}
	if live != 0 {
		t.Fatalf("courier fee bill still live after removal")
	}
}
