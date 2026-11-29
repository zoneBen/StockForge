package finance

import (
	"context"
	"database/sql"
	"os"
	"strconv"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/database"
	"stockforge/server/internal/core/idgen"
	"stockforge/server/internal/modules/inventory"
	"stockforge/server/internal/modules/masterdata"
	"stockforge/server/internal/modules/purchasing"
)

func TestAccountTypeForPaymentMethod(t *testing.T) {
	cases := []struct {
		method string
		want   string
	}{
		{method: purchasing.PaymentCash, want: AccountCash},
		{method: "cash", want: AccountCash},
		{method: purchasing.PaymentWechat, want: AccountWeChat},
		{method: purchasing.PaymentAlipay, want: AccountAlipay},
		{method: purchasing.PaymentBank, want: AccountBank},
		{method: "card", want: AccountBank},
		{method: "", want: ""},
		{method: "UNKNOWN", want: ""},
	}
	for _, tc := range cases {
		if got := accountTypeForPaymentMethod(tc.method); got != tc.want {
			t.Errorf("accountTypeForPaymentMethod(%q) = %q, want %q", tc.method, got, tc.want)
		}
	}
}

// retailPayment is the subset of a fin_payment row the settlement tests assert.
type retailPayment struct {
	id        int64
	status    string
	docNo     string
	docType   string
	accountID int64
	amount    string
	remark    string
}

// TestRetailSettlementLifecycle covers retail cash settlement against real
// MySQL: default/override account resolution, account balance changes, ledger
// inclusion, idempotent re-approval, void on unapprove and refunds. Skipped
// unless STOCKFORGE_TEST_DSN is set.
func TestRetailSettlementLifecycle(t *testing.T) {
	dsn := os.Getenv("STOCKFORGE_TEST_DSN")
	if dsn == "" {
		t.Skip("STOCKFORGE_TEST_DSN is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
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

	ids := idgen.MustNew(992)
	now := clock.System{}
	mdSvc := masterdata.NewService(masterdata.NewStore(db, ids, now))
	posting := inventory.NewPostingService(db, ids, now)
	purSvc := purchasing.NewService(purchasing.NewStore(db, ids, now), mdSvc, posting, now)
	finSvc := NewService(NewStore(db, ids, now), mdSvc, now)
	purSvc.SetRetailFinance(finSvc)

	actor := audit.Actor{TenantID: 1, UserID: 1}
	caps := &authx.Capabilities{TenantID: 1, UserID: 1}
	suffix := strconv.FormatInt(time.Now().UnixNano()%1_000_000_000, 10)
	docIDs := make(map[int64]struct{})

	var unitID, categoryID, warehouseID, productID, skuID, cashID, bankID int64
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanupCancel()
		for docID := range docIDs {
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM fin_payment_allocation WHERE tenant_id = 1 AND payment_id IN (SELECT id FROM fin_payment WHERE tenant_id = 1 AND source_doc_id = ?)`, docID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM fin_payment WHERE tenant_id = 1 AND source_doc_id = ?`, docID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM inv_stock_ledger WHERE tenant_id = 1 AND document_id = ?`, docID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM inv_stock_posting WHERE tenant_id = 1 AND document_id = ?`, docID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM biz_document_line WHERE tenant_id = 1 AND document_id = ?`, docID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM biz_document WHERE tenant_id = 1 AND id = ?`, docID)
		}
		for _, id := range []int64{cashID, bankID} {
			if id != 0 {
				_, _ = db.ExecContext(cleanupCtx, `DELETE FROM fin_account WHERE tenant_id = 1 AND id = ?`, id)
			}
		}
		if productID != 0 {
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM inv_stock_balance WHERE tenant_id = 1 AND product_id = ?`, productID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM md_unit_conversion WHERE tenant_id = 1 AND product_id = ?`, productID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM md_product_sku WHERE tenant_id = 1 AND product_id = ?`, productID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM md_product WHERE tenant_id = 1 AND id = ?`, productID)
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

	unit, err := mdSvc.CreateUnit(ctx, actor, "RU"+suffix, 0)
	if err != nil {
		t.Fatalf("create unit: %v", err)
	}
	unitID = mustInt64(t, unit.ID)
	category, err := mdSvc.CreateCategory(ctx, actor, "RC"+suffix, 0, 0)
	if err != nil {
		t.Fatalf("create category: %v", err)
	}
	categoryID = mustInt64(t, category.ID)
	wh, err := mdSvc.CreateWarehouse(ctx, actor, masterdata.WarehouseInput{Code: "RWH" + suffix, Name: "零售结算仓" + suffix})
	if err != nil {
		t.Fatalf("create warehouse: %v", err)
	}
	warehouseID = mustInt64(t, wh.ID)
	enabled := true
	product, err := mdSvc.CreateProduct(ctx, actor, masterdata.ProductInput{
		Code: "RP" + suffix, Name: "零售结算商品" + suffix,
		CategoryID: categoryID, ProductType: masterdata.ProductFinished, BaseUnitID: unitID,
		Enabled: &enabled, PurchasePrice: decOf("8"), RetailPrice: decOf("12.5"),
	})
	if err != nil {
		t.Fatalf("create product: %v", err)
	}
	productID = mustInt64(t, product.ID)
	skuID = mustInt64(t, product.DefaultSKUID)
	today := time.Now().UTC()

	cash, err := finSvc.CreateAccount(ctx, actor, AccountInput{
		Name: "零售现金" + suffix, AccountType: AccountCash, InitialAmount: decPtr("100"), Enabled: &enabled,
	})
	if err != nil {
		t.Fatalf("create cash account: %v", err)
	}
	cashID = mustInt64(t, cash.ID)
	bank, err := finSvc.CreateAccount(ctx, actor, AccountInput{
		Name: "零售银行" + suffix, AccountType: AccountBank, InitialAmount: decPtr("500"), Enabled: &enabled,
	})
	if err != nil {
		t.Fatalf("create bank account: %v", err)
	}
	bankID = mustInt64(t, bank.ID)

	// Opening stock 20 @ 8.
	opening, err := purSvc.Create(ctx, 1, caps, actor, purchasing.DocumentInput{
		DocType: purchasing.DocTypeOtherIn, DocDate: today, WarehouseID: warehouseID,
		Lines: []purchasing.LineInput{{ProductID: productID, Quantity: decOf("20"), UnitPrice: decOf("8")}},
	})
	if err != nil {
		t.Fatalf("create opening stock: %v", err)
	}
	docIDs[mustInt64(t, opening.ID)] = struct{}{}
	approveDoc(t, ctx, purSvc, caps, actor, opening)

	// 1. Cash sale 2 @ 12.5 with no account: resolves the CASH account.
	saleDoc, err := purSvc.Create(ctx, 1, caps, actor, purchasing.DocumentInput{
		DocType: purchasing.DocTypeRetailSale, DocDate: today, WarehouseID: warehouseID,
		PaymentMethod: purchasing.PaymentCash,
		Lines:         []purchasing.LineInput{{ProductID: productID, Quantity: decOf("2"), UnitPrice: decOf("12.5")}},
	})
	if err != nil {
		t.Fatalf("create retail sale: %v", err)
	}
	saleID := mustInt64(t, saleDoc.ID)
	docIDs[saleID] = struct{}{}
	sale := approveDoc(t, ctx, purSvc, caps, actor, saleDoc)
	if sale.AccountID == nil || *sale.AccountID != strconv.FormatInt(cashID, 10) || sale.AccountName != cash.Name {
		t.Fatalf("sale account = %v/%q, want %d/%q", sale.AccountID, sale.AccountName, cashID, cash.Name)
	}
	salePay := loadRetailPayment(t, ctx, db, saleID, purchasing.DocTypeRetailSale)
	if salePay.status != StatusApproved || salePay.docType != purchasing.DocTypeRetailSale ||
		salePay.accountID != cashID || salePay.amount != "25.0000" {
		t.Fatalf("sale payment = %#v", salePay)
	}
	if got := accountBalance(t, ctx, db, cashID); got != "125.0000" {
		t.Fatalf("cash balance after sale = %s, want 125.0000", got)
	}
	ledger, err := finSvc.GeneralLedger(ctx, 1, caps, LedgerFilter{})
	if err != nil {
		t.Fatalf("general ledger: %v", err)
	}
	ledgerFound := false
	for _, entry := range ledger.Entries {
		if entry.ID == strconv.FormatInt(salePay.id, 10) {
			ledgerFound = true
			if entry.Direction != 1 || entry.Amount != "25.0000" || entry.DocNo != salePay.docNo {
				t.Fatalf("ledger entry = %#v", entry)
			}
		}
	}
	if !ledgerFound {
		t.Fatalf("retail receipt %d missing from the general ledger", salePay.id)
	}

	// 2. Unapprove voids the receipt and restores the balance.
	unapproved, err := purSvc.Unapprove(ctx, 1, caps, actor, saleID)
	if err != nil {
		t.Fatalf("unapprove sale: %v", err)
	}
	if unapproved.Status != purchasing.StatusDraft || unapproved.PaidAmount != "0.0000" {
		t.Fatalf("unapproved sale = %s/%s", unapproved.Status, unapproved.PaidAmount)
	}
	voided := loadRetailPayment(t, ctx, db, saleID, purchasing.DocTypeRetailSale)
	if voided.id != salePay.id || voided.status != StatusVoid {
		t.Fatalf("voided payment = %#v, want id %d status VOID", voided, salePay.id)
	}
	if got := accountBalance(t, ctx, db, cashID); got != "100.0000" {
		t.Fatalf("cash balance after unapprove = %s, want 100.0000", got)
	}

	// 3. Re-approve reuses the same payment id and re-posts once.
	reapproved := approveDoc(t, ctx, purSvc, caps, actor, unapproved)
	if reapproved.AccountID == nil || *reapproved.AccountID != strconv.FormatInt(cashID, 10) {
		t.Fatalf("re-approved sale account = %v", reapproved.AccountID)
	}
	reused := loadRetailPayment(t, ctx, db, saleID, purchasing.DocTypeRetailSale)
	if reused.id != salePay.id || reused.status != StatusApproved {
		t.Fatalf("re-approved payment = %#v, want reused id %d", reused, salePay.id)
	}
	var paymentCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM fin_payment
		WHERE tenant_id = 1 AND source_doc_id = ? AND source_doc_type = ?`,
		saleID, purchasing.DocTypeRetailSale).Scan(&paymentCount); err != nil {
		t.Fatalf("count retail payments: %v", err)
	}
	if paymentCount != 1 {
		t.Fatalf("retail payment rows = %d, want 1", paymentCount)
	}
	if got := accountBalance(t, ctx, db, cashID); got != "125.0000" {
		t.Fatalf("cash balance after re-approve = %s, want 125.0000", got)
	}

	// 4. Retail return inherits the source sale account and posts a PAYMENT.
	saleLineID := mustInt64(t, sale.Lines[0].ID)
	returnDoc, err := purSvc.Create(ctx, 1, caps, actor, purchasing.DocumentInput{
		DocType: purchasing.DocTypeRetailReturn, DocDate: today, WarehouseID: warehouseID,
		SourceDocID: saleID,
		Lines:       []purchasing.LineInput{{ProductID: productID, Quantity: decOf("1"), SourceLineID: saleLineID}},
	})
	if err != nil {
		t.Fatalf("create retail return: %v", err)
	}
	returnID := mustInt64(t, returnDoc.ID)
	docIDs[returnID] = struct{}{}
	ret := approveDoc(t, ctx, purSvc, caps, actor, returnDoc)
	if ret.AccountID == nil || *ret.AccountID != strconv.FormatInt(cashID, 10) {
		t.Fatalf("return account = %v, want inherited %d", ret.AccountID, cashID)
	}
	retPay := loadRetailPayment(t, ctx, db, returnID, purchasing.DocTypeRetailReturn)
	if retPay.status != StatusApproved || retPay.docType != purchasing.DocTypeRetailReturn ||
		retPay.accountID != cashID || retPay.amount != "12.5000" {
		t.Fatalf("return payment = %#v", retPay)
	}
	var retType string
	if err := db.QueryRowContext(ctx, `SELECT payment_type FROM fin_payment WHERE tenant_id = 1 AND id = ?`,
		retPay.id).Scan(&retType); err != nil {
		t.Fatalf("read return payment type: %v", err)
	}
	if retType != TypePayment {
		t.Fatalf("return payment type = %s, want PAYMENT", retType)
	}
	if got := accountBalance(t, ctx, db, cashID); got != "112.5000" {
		t.Fatalf("cash balance after return = %s, want 112.5000", got)
	}

	// 5. An explicit account overrides the payment-method default.
	overrideDoc, err := purSvc.Create(ctx, 1, caps, actor, purchasing.DocumentInput{
		DocType: purchasing.DocTypeRetailSale, DocDate: today, WarehouseID: warehouseID,
		PaymentMethod: purchasing.PaymentCash, AccountID: bankID,
		Lines: []purchasing.LineInput{{ProductID: productID, Quantity: decOf("1"), UnitPrice: decOf("12.5")}},
	})
	if err != nil {
		t.Fatalf("create override sale: %v", err)
	}
	overrideID := mustInt64(t, overrideDoc.ID)
	docIDs[overrideID] = struct{}{}
	override := approveDoc(t, ctx, purSvc, caps, actor, overrideDoc)
	if override.AccountID == nil || *override.AccountID != strconv.FormatInt(bankID, 10) {
		t.Fatalf("override account = %v, want %d", override.AccountID, bankID)
	}
	overridePay := loadRetailPayment(t, ctx, db, overrideID, purchasing.DocTypeRetailSale)
	if overridePay.accountID != bankID || overridePay.amount != "12.5000" {
		t.Fatalf("override payment = %#v", overridePay)
	}
	if got := accountBalance(t, ctx, db, bankID); got != "512.5000" {
		t.Fatalf("bank balance = %s, want 512.5000", got)
	}
	if got := accountBalance(t, ctx, db, cashID); got != "112.5000" {
		t.Fatalf("cash balance changed by override = %s", got)
	}

	// 6. No configured account of the payment method: approval fails cleanly
	// and rolls back (no WECHAT account exists in this fixture).
	noAccountDoc, err := purSvc.Create(ctx, 1, caps, actor, purchasing.DocumentInput{
		DocType: purchasing.DocTypeRetailSale, DocDate: today, WarehouseID: warehouseID,
		PaymentMethod: purchasing.PaymentWechat,
		Lines:         []purchasing.LineInput{{ProductID: productID, Quantity: decOf("1"), UnitPrice: decOf("12.5")}},
	})
	if err != nil {
		t.Fatalf("create no-account sale: %v", err)
	}
	noAccountID := mustInt64(t, noAccountDoc.ID)
	docIDs[noAccountID] = struct{}{}
	if _, err := purSvc.Submit(ctx, 1, caps, actor, noAccountID); err != nil {
		t.Fatalf("submit no-account sale: %v", err)
	}
	stockBefore := stockQuantity(t, ctx, db, productID, skuID, warehouseID)
	if _, err := purSvc.Approve(ctx, 1, caps, actor, noAccountID); err == nil {
		t.Fatal("approving a retail sale without a configured account was accepted")
	} else if e, ok := apperr.As(err); !ok || e.Code != apperr.CodeValidation {
		t.Fatalf("no-account approval error = %v, want VALIDATION_FAILED", err)
	}
	stillSubmitted, err := purSvc.Get(ctx, 1, caps, noAccountID)
	if err != nil {
		t.Fatalf("get no-account sale: %v", err)
	}
	if stillSubmitted.Status != purchasing.StatusSubmitted {
		t.Fatalf("no-account sale status = %s, want SUBMITTED", stillSubmitted.Status)
	}
	if got := stockQuantity(t, ctx, db, productID, skuID, warehouseID); got != stockBefore {
		t.Fatalf("stock changed by failed settlement: %s -> %s", stockBefore, got)
	}
}

func loadRetailPayment(t *testing.T, ctx context.Context, db *sql.DB, docID int64, docType string) retailPayment {
	t.Helper()
	var p retailPayment
	if err := db.QueryRowContext(ctx, `
		SELECT id, status, doc_no, source_doc_type, account_id, amount, COALESCE(remark, '')
		FROM fin_payment
		WHERE tenant_id = 1 AND source_doc_id = ? AND source_doc_type = ?
		ORDER BY id DESC LIMIT 1`, docID, docType).Scan(
		&p.id, &p.status, &p.docNo, &p.docType, &p.accountID, &p.amount, &p.remark); err != nil {
		t.Fatalf("load retail payment for %d/%s: %v", docID, docType, err)
	}
	return p
}

func accountBalance(t *testing.T, ctx context.Context, db *sql.DB, accountID int64) string {
	t.Helper()
	var balance string
	if err := db.QueryRowContext(ctx, `
		SELECT balance FROM fin_account WHERE tenant_id = 1 AND id = ?`, accountID).Scan(&balance); err != nil {
		t.Fatalf("read account balance: %v", err)
	}
	return balance
}

func stockQuantity(t *testing.T, ctx context.Context, db *sql.DB, productID, skuID, warehouseID int64) string {
	t.Helper()
	var qty string
	if err := db.QueryRowContext(ctx, `
		SELECT quantity FROM inv_stock_balance
		WHERE tenant_id = 1 AND product_id = ? AND sku_id = ? AND warehouse_id = ?`,
		productID, skuID, warehouseID).Scan(&qty); err != nil {
		t.Fatalf("read stock balance: %v", err)
	}
	return qty
}
