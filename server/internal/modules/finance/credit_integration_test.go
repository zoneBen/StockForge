package finance

import (
	"context"
	"database/sql"
	"os"
	"strconv"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/database"
	"stockforge/server/internal/core/idgen"
	"stockforge/server/internal/modules/identity"
	"stockforge/server/internal/modules/masterdata"
)

// creditPartnerCatalog returns one enabled supplier for every lookup.
type creditPartnerCatalog struct{ id int64 }

func (c creditPartnerCatalog) GetPartner(_ context.Context, _ int64, _ *authx.Capabilities, _ int64) (*masterdata.PartnerDTO, error) {
	return &masterdata.PartnerDTO{
		ID:          strconv.FormatInt(c.id, 10),
		Name:        "测试供应商",
		PartnerType: masterdata.PartnerSupplier,
		Enabled:     true,
	}, nil
}

// TestPaymentReturnCredit pays a purchase bill with cash plus a return credit
// and asserts both bills net to zero. Skipped unless STOCKFORGE_TEST_DSN is set.
func TestPaymentReturnCredit(t *testing.T) {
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
	if err := identity.Seed(ctx, db, idgen.MustNew(985), nil); err != nil {
		t.Fatalf("identity seed: %v", err)
	}

	ids := idgen.MustNew(986)
	now := clock.System{}
	svc := NewService(NewStore(db, ids, now), creditPartnerCatalog{id: 999}, now)

	const (
		tenantID  = int64(1)
		partnerID = int64(999)
	)
	mustDecimal := func(raw string) decimal.Decimal { return decimal.RequireFromString(raw) }
	mustParseID := func(t *testing.T, raw string) int64 {
		t.Helper()
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			t.Fatalf("parse id %q: %v", raw, err)
		}
		return id
	}
	accountID := ids.Next()
	billID := ids.Next()
	returnID := ids.Next()

	cleanup := func() {
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancelCleanup()
		_, _ = db.ExecContext(cleanupCtx, `DELETE FROM fin_payment_credit WHERE tenant_id = ?`, tenantID)
		_, _ = db.ExecContext(cleanupCtx, `DELETE FROM fin_payment_allocation WHERE tenant_id = ?`, tenantID)
		_, _ = db.ExecContext(cleanupCtx, `DELETE FROM fin_payment WHERE tenant_id = ?`, tenantID)
		_, _ = db.ExecContext(cleanupCtx, `DELETE FROM biz_document WHERE tenant_id = ? AND id IN (?, ?)`, tenantID, billID, returnID)
		_, _ = db.ExecContext(cleanupCtx, `DELETE FROM fin_account WHERE tenant_id = ? AND id = ?`, tenantID, accountID)
	}
	cleanup()
	defer cleanup()

	if _, err := db.ExecContext(ctx, `
		INSERT INTO fin_account (id, tenant_id, name, account_type, initial_amount, balance, enabled)
		VALUES (?, ?, '测试银行', 'BANK', 100000, 100000, 1)`, accountID, tenantID); err != nil {
		t.Fatalf("insert account: %v", err)
	}
	insertBill := func(id int64, docNo, docType, total, debt string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, `
			INSERT INTO biz_document
			    (id, tenant_id, doc_type, doc_no, doc_date, partner_id, status,
			     total_qty, total_amount, discount_amount, tax_amount, paid_amount, debt_amount,
			     created_by)
			VALUES (?, ?, ?, ?, CURDATE(), ?, 'APPROVED', 0, ?, 0, 0, 0, ?, 1)`,
			id, tenantID, docType, docNo, partnerID, total, debt); err != nil {
			t.Fatalf("insert bill %s: %v", docNo, err)
		}
	}
	insertBill(billID, "CG-TEST-1", DocPurchaseReceipt, "1000.0000", "1000.0000")
	insertBill(returnID, "CT-TEST-1", DocPurchaseReturn, "300.0000", "-300.0000")

	actor := audit.Actor{TenantID: tenantID, UserID: 1}
	caps := &authx.Capabilities{TenantID: tenantID, UserID: 1}

	created, err := svc.CreatePayment(ctx, tenantID, caps, actor, PaymentInput{
		PaymentType: TypePayment,
		PartnerID:   partnerID,
		AccountID:   accountID,
		Amount:      mustDecimal("700"),
		DocDate:     time.Now(),
		Allocations: []AllocationInput{{BillID: billID, Amount: mustDecimal("700")}},
		Credits: []PaymentCreditInput{{
			ReturnBillID: returnID,
			TargetBillID: billID,
			Amount:       mustDecimal("300"),
		}},
	})
	if err != nil {
		t.Fatalf("create payment: %v", err)
	}
	if len(created.Credits) != 1 {
		t.Fatalf("credits = %d, want 1", len(created.Credits))
	}

	if _, err := svc.ApprovePayment(ctx, tenantID, caps, actor, mustParseID(t, created.ID)); err != nil {
		t.Fatalf("approve payment: %v", err)
	}

	var billPaid, billDebt, returnPaid, returnDebt string
	if err := db.QueryRowContext(ctx, `
		SELECT paid_amount, debt_amount FROM biz_document WHERE tenant_id = ? AND id = ?`,
		tenantID, billID).Scan(&billPaid, &billDebt); err != nil {
		t.Fatalf("load target bill: %v", err)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT paid_amount, debt_amount FROM biz_document WHERE tenant_id = ? AND id = ?`,
		tenantID, returnID).Scan(&returnPaid, &returnDebt); err != nil {
		t.Fatalf("load return bill: %v", err)
	}
	if billPaid != "1000.0000" || billDebt != "0.0000" {
		t.Fatalf("target bill paid/debt = %s/%s, want 1000.0000/0.0000", billPaid, billDebt)
	}
	if returnPaid != "0.0000" || returnDebt != "0.0000" {
		t.Fatalf("return bill paid/debt = %s/%s, want 0.0000/0.0000", returnPaid, returnDebt)
	}
}
