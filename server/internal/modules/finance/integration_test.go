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

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/database"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/idgen"
	"stockforge/server/internal/meta"
	"stockforge/server/internal/modules/identity"
	"stockforge/server/internal/modules/inventory"
	"stockforge/server/internal/modules/masterdata"
	"stockforge/server/internal/modules/purchasing"
)

// TestFinanceLifecycle exercises accounts, receipts/payments/transfers, AR/AP
// and aging against real MySQL. Skipped unless STOCKFORGE_TEST_DSN is set.
func TestFinanceLifecycle(t *testing.T) {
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
	if err := identity.Seed(ctx, db, idgen.MustNew(983), nil); err != nil {
		t.Fatalf("identity seed: %v", err)
	}

	ids := idgen.MustNew(984)
	now := clock.System{}
	mdSvc := masterdata.NewService(masterdata.NewStore(db, ids, now))
	posting := inventory.NewPostingService(db, ids, now)
	purSvc := purchasing.NewService(purchasing.NewStore(db, ids, now), mdSvc, posting, now)
	finSvc := NewService(NewStore(db, ids, now), mdSvc, now)

	actor := audit.Actor{TenantID: 1, UserID: 1}
	caps := &authx.Capabilities{TenantID: 1, UserID: 1}
	// A restricted capability set proves partner/account scopes apply.
	capsScoped := &authx.Capabilities{
		TenantID: 1, UserID: 1,
		DataScopes: map[string]authx.DataScope{
			ScopeARAP:    {Type: "CUSTOM", PartnerIDs: []string{""}},
			ScopeAccount: {Type: "CUSTOM", AccountIDs: []string{""}},
		},
	}
	suffix := strconv.FormatInt(time.Now().UnixNano()%1_000_000_000, 10)

	var (
		unitID, categoryID, warehouseID, supplierID, customerID, productID, skuID int64
		cashID, bankID                                                            int64
	)
	docIDs := make(map[int64]struct{})
	paymentIDs := make(map[int64]struct{})

	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanupCancel()
		for id := range paymentIDs {
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM fin_payment_allocation WHERE tenant_id = 1 AND payment_id = ?`, id)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM fin_payment WHERE tenant_id = 1 AND id = ?`, id)
		}
		for _, id := range []int64{cashID, bankID} {
			if id != 0 {
				_, _ = db.ExecContext(cleanupCtx, `DELETE FROM fin_account_adjustment WHERE tenant_id = 1 AND account_id = ?`, id)
				_, _ = db.ExecContext(cleanupCtx, `DELETE FROM fin_account WHERE tenant_id = 1 AND id = ?`, id)
			}
		}
		for docID := range docIDs {
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM inv_stock_ledger WHERE tenant_id = 1 AND document_id = ?`, docID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM inv_stock_posting WHERE tenant_id = 1 AND document_id = ?`, docID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM biz_document_line WHERE tenant_id = 1 AND document_id = ?`, docID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM biz_document WHERE tenant_id = 1 AND id = ?`, docID)
		}
		if productID != 0 {
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM inv_stock_balance WHERE tenant_id = 1 AND product_id = ?`, productID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM md_unit_conversion WHERE tenant_id = 1 AND product_id = ?`, productID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM md_product_sku WHERE tenant_id = 1 AND product_id = ?`, productID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM md_product WHERE tenant_id = 1 AND id = ?`, productID)
		}
		for _, id := range []int64{supplierID, customerID} {
			if id != 0 {
				_, _ = db.ExecContext(cleanupCtx, `DELETE FROM md_partner WHERE tenant_id = 1 AND id = ?`, id)
			}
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
	capsScoped.DataScopes[ScopeARAP] = authx.DataScope{Type: "CUSTOM", PartnerIDs: []string{strconv.FormatInt(customerID, 10)}}

	unit, err := mdSvc.CreateUnit(ctx, actor, "FU"+suffix, 0)
	if err != nil {
		t.Fatalf("create unit: %v", err)
	}
	unitID = mustInt64(t, unit.ID)
	category, err := mdSvc.CreateCategory(ctx, actor, "FC"+suffix, 0, 0)
	if err != nil {
		t.Fatalf("create category: %v", err)
	}
	categoryID = mustInt64(t, category.ID)
	wh, err := mdSvc.CreateWarehouse(ctx, actor, masterdata.WarehouseInput{Code: "FW" + suffix, Name: "财务仓" + suffix})
	if err != nil {
		t.Fatalf("create warehouse: %v", err)
	}
	warehouseID = mustInt64(t, wh.ID)
	supplier, err := mdSvc.CreatePartner(ctx, actor, masterdata.PartnerInput{
		Code: "FSUP" + suffix, Name: "财务供应商" + suffix, PartnerType: masterdata.PartnerSupplier,
		PaymentDays: 15,
	})
	if err != nil {
		t.Fatalf("create supplier: %v", err)
	}
	supplierID = mustInt64(t, supplier.ID)
	customer, err := mdSvc.CreatePartner(ctx, actor, masterdata.PartnerInput{
		Code: "FCUS" + suffix, Name: "财务客户" + suffix, PartnerType: masterdata.PartnerCustomer,
		PaymentDays: 30,
	})
	if err != nil {
		t.Fatalf("create customer: %v", err)
	}
	customerID = mustInt64(t, customer.ID)
	capsScoped.DataScopes[ScopeARAP] = authx.DataScope{Type: "CUSTOM", PartnerIDs: []string{strconv.FormatInt(customerID, 10)}}
	enabled := true
	product, err := mdSvc.CreateProduct(ctx, actor, masterdata.ProductInput{
		Code: "FP" + suffix, Name: "财务商品" + suffix,
		CategoryID: categoryID, ProductType: masterdata.ProductFinished, BaseUnitID: unitID,
		Enabled: &enabled, PurchasePrice: decOf("10"), RetailPrice: decOf("20"),
	})
	if err != nil {
		t.Fatalf("create product: %v", err)
	}
	productID = mustInt64(t, product.ID)
	skuID = mustInt64(t, product.DefaultSKUID)
	today := time.Now().UTC()

	// Verify the seeded warehouse role has no finance permissions while admin
	// receives the whole catalog.
	var whFinance, adminFinance int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM sys_role_permission rp
		JOIN sys_role r ON r.id = rp.role_id AND r.tenant_id = 1
		WHERE r.code = 'warehouse' AND rp.permission LIKE 'finance.%'`).Scan(&whFinance); err != nil {
		t.Fatalf("count warehouse finance perms: %v", err)
	}
	if whFinance != 0 {
		t.Fatalf("warehouse role has %d finance permissions", whFinance)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM sys_role_permission rp
		JOIN sys_role r ON r.id = rp.role_id AND r.tenant_id = 1
		WHERE r.code = 'admin' AND rp.permission LIKE 'finance.%'`).Scan(&adminFinance); err != nil {
		t.Fatalf("count admin finance perms: %v", err)
	}
	var catalogFinance int
	for _, code := range meta.AllCodes() {
		if len(code) >= 8 && code[:8] == "finance." {
			catalogFinance++
		}
	}
	if adminFinance != catalogFinance {
		t.Fatalf("admin finance perms = %d, catalog = %d", adminFinance, catalogFinance)
	}

	// Create and approve a purchase receipt (AP +100) and sales delivery
	// (AR +100) to give the finance module real bills.
	receipt, err := purSvc.Create(ctx, 1, caps, actor, purchasing.DocumentInput{
		DocType: purchasing.DocTypePurchaseReceipt, DocDate: today,
		PartnerID: supplierID, WarehouseID: warehouseID,
		Lines: []purchasing.LineInput{{ProductID: productID, Quantity: decOf("10"), UnitPrice: decOf("10")}},
	})
	if err != nil {
		t.Fatalf("create purchase receipt: %v", err)
	}
	receiptID := mustInt64(t, receipt.ID)
	docIDs[receiptID] = struct{}{}
	receipt = approveDoc(t, ctx, purSvc, caps, actor, receipt)
	if receipt.DebtAmount != "100.0000" {
		t.Fatalf("purchase receipt AP = %s, want 100.0000", receipt.DebtAmount)
	}

	delivery, err := purSvc.Create(ctx, 1, caps, actor, purchasing.DocumentInput{
		DocType: purchasing.DocTypeSalesDelivery, DocDate: today,
		PartnerID: customerID, WarehouseID: warehouseID,
		Lines: []purchasing.LineInput{{ProductID: productID, Quantity: decOf("5"), UnitPrice: decOf("20")}},
	})
	if err != nil {
		t.Fatalf("create sales delivery: %v", err)
	}
	deliveryID := mustInt64(t, delivery.ID)
	docIDs[deliveryID] = struct{}{}
	delivery = approveDoc(t, ctx, purSvc, caps, actor, delivery)
	if delivery.DebtAmount != "100.0000" {
		t.Fatalf("sales delivery AR = %s, want 100.0000", delivery.DebtAmount)
	}
	_ = skuID

	// Accounts: opening balance == initial amount.
	cash, err := finSvc.CreateAccount(ctx, actor, AccountInput{
		Name: "现金" + suffix, AccountType: AccountCash, InitialAmount: decPtr("1000"), Enabled: &enabled,
	})
	if err != nil {
		t.Fatalf("create cash account: %v", err)
	}
	cashID = mustInt64(t, cash.ID)
	if cash.Balance != "1000.0000" || cash.InitialAmount != "1000.0000" {
		t.Fatalf("cash account = %#v", cash)
	}
	bank, err := finSvc.CreateAccount(ctx, actor, AccountInput{
		Name: "银行" + suffix, AccountType: AccountBank, InitialAmount: decPtr("500"), Enabled: &enabled,
	})
	if err != nil {
		t.Fatalf("create bank account: %v", err)
	}
	bankID = mustInt64(t, bank.ID)
	if _, err := finSvc.UpdateAccount(ctx, actor, caps, cashID, AccountInput{
		Name: cash.Name, AccountType: AccountCash, InitialAmount: decPtr("1"), Enabled: &enabled,
	}); err == nil {
		t.Fatal("changing initial_amount was accepted")
	}
	// A no-op update (same values) must still succeed, not return 404.
	if _, err := finSvc.UpdateAccount(ctx, actor, caps, cashID, AccountInput{
		Name: cash.Name, AccountType: AccountCash, Enabled: &enabled,
	}); err != nil {
		t.Fatalf("no-op account update: %v", err)
	}

	// Receipt 60 allocated 40 to the AR bill.
	moneyReceipt, err := finSvc.CreatePayment(ctx, 1, caps, actor, PaymentInput{
		PaymentType: TypeReceipt, PartnerID: customerID, AccountID: cashID,
		Amount: decOf("60"), DocDate: today,
		Allocations: []AllocationInput{{BillID: deliveryID, Amount: decOf("40")}},
	})
	if err != nil {
		t.Fatalf("create receipt: %v", err)
	}
	receiptPaymentID := mustInt64(t, moneyReceipt.ID)
	paymentIDs[receiptPaymentID] = struct{}{}
	if moneyReceipt.DocNo[:3] != "SK-" {
		t.Fatalf("receipt doc_no = %s", moneyReceipt.DocNo)
	}
	moneyReceipt = approvePayment(t, ctx, finSvc, caps, actor, receiptPaymentID)
	if moneyReceipt.Status != StatusApproved {
		t.Fatalf("receipt status = %s", moneyReceipt.Status)
	}
	// 100 total - 40 allocated = 60 open debt, paid 40.
	if len(moneyReceipt.Allocations) != 1 || moneyReceipt.Allocations[0].BillOpenDebt != "60.0000" {
		t.Fatalf("receipt allocations = %#v", moneyReceipt.Allocations)
	}
	assertAccountBalance(t, ctx, db, cashID, "1060.0000")
	assertBill(t, ctx, db, deliveryID, "40.0000", "60.0000")
	if _, err := finSvc.ApprovePayment(ctx, 1, caps, actor, receiptPaymentID); err == nil {
		t.Fatal("double approve accepted")
	} else {
		requireInvalidState(t, err)
	}

	// Over-allocation and over-sum are rejected at create.
	if _, err := finSvc.CreatePayment(ctx, 1, caps, actor, PaymentInput{
		PaymentType: TypeReceipt, PartnerID: customerID, AccountID: cashID,
		Amount: decOf("100"), DocDate: today,
		Allocations: []AllocationInput{{BillID: deliveryID, Amount: decOf("100")}},
	}); err == nil {
		t.Fatal("over-allocation against the open bill was accepted")
	}
	if _, err := finSvc.CreatePayment(ctx, 1, caps, actor, PaymentInput{
		PaymentType: TypeReceipt, PartnerID: customerID, AccountID: cashID,
		Amount: decOf("10"), DocDate: today,
		Allocations: []AllocationInput{{BillID: deliveryID, Amount: decOf("20")}},
	}); err == nil {
		t.Fatal("allocations above the payment amount were accepted")
	}

	// A bill with an active allocation cannot be unapproved.
	if _, err := purSvc.Unapprove(ctx, 1, caps, actor, deliveryID); err == nil {
		t.Fatal("bill with an approved allocation was unapproved")
	} else {
		requireInvalidState(t, err)
	}

	// Unapprove reverses both account and bill effects.
	unapproved, err := finSvc.UnapprovePayment(ctx, 1, caps, actor, receiptPaymentID)
	if err != nil {
		t.Fatalf("unapprove receipt: %v", err)
	}
	if unapproved.Status != StatusDraft {
		t.Fatalf("unapproved status = %s", unapproved.Status)
	}
	assertAccountBalance(t, ctx, db, cashID, "1000.0000")
	assertBill(t, ctx, db, deliveryID, "0.0000", "100.0000")

	// Re-approve and void: the account and bill return to pre-payment state.
	if _, err := finSvc.ApprovePayment(ctx, 1, caps, actor, receiptPaymentID); err != nil {
		t.Fatalf("re-approve receipt: %v", err)
	}
	voided, err := finSvc.VoidPayment(ctx, 1, caps, actor, receiptPaymentID)
	if err != nil {
		t.Fatalf("void receipt: %v", err)
	}
	if voided.Status != StatusVoid {
		t.Fatalf("void status = %s", voided.Status)
	}
	assertAccountBalance(t, ctx, db, cashID, "1000.0000")
	assertBill(t, ctx, db, deliveryID, "0.0000", "100.0000")
	if _, err := finSvc.VoidPayment(ctx, 1, caps, actor, receiptPaymentID); err == nil {
		t.Fatal("double void accepted")
	} else {
		requireInvalidState(t, err)
	}

	// Payment 30 allocated 20 against the purchase receipt.
	moneyPayment, err := finSvc.CreatePayment(ctx, 1, caps, actor, PaymentInput{
		PaymentType: TypePayment, PartnerID: supplierID, AccountID: bankID,
		Amount: decOf("30"), DocDate: today,
		Allocations: []AllocationInput{{BillID: receiptID, Amount: decOf("20")}},
	})
	if err != nil {
		t.Fatalf("create payment: %v", err)
	}
	paymentID := mustInt64(t, moneyPayment.ID)
	paymentIDs[paymentID] = struct{}{}
	if moneyPayment.DocNo[:3] != "FK-" {
		t.Fatalf("payment doc_no = %s", moneyPayment.DocNo)
	}
	if _, err := finSvc.ApprovePayment(ctx, 1, caps, actor, paymentID); err != nil {
		t.Fatalf("approve payment: %v", err)
	}
	assertAccountBalance(t, ctx, db, bankID, "470.0000")
	assertBill(t, ctx, db, receiptID, "20.0000", "80.0000")

	// Transfer 100 cash -> bank.
	transfer, err := finSvc.CreatePayment(ctx, 1, caps, actor, PaymentInput{
		PaymentType: TypeTransfer, AccountID: cashID, TargetAccountID: bankID,
		Amount: decOf("100"), DocDate: today,
	})
	if err != nil {
		t.Fatalf("create transfer: %v", err)
	}
	transferID := mustInt64(t, transfer.ID)
	paymentIDs[transferID] = struct{}{}
	if transfer.DocNo[:3] != "ZZ-" {
		t.Fatalf("transfer doc_no = %s", transfer.DocNo)
	}
	if _, err := finSvc.ApprovePayment(ctx, 1, caps, actor, transferID); err != nil {
		t.Fatalf("approve transfer: %v", err)
	}
	assertAccountBalance(t, ctx, db, cashID, "900.0000")
	assertAccountBalance(t, ctx, db, bankID, "570.0000")

	// Insufficient balance is rejected for payments and transfers.
	huge, err := finSvc.CreatePayment(ctx, 1, caps, actor, PaymentInput{
		PaymentType: TypePayment, PartnerID: supplierID, AccountID: bankID,
		Amount: decOf("100000"), DocDate: today,
	})
	if err != nil {
		t.Fatalf("create huge payment: %v", err)
	}
	hugeID := mustInt64(t, huge.ID)
	paymentIDs[hugeID] = struct{}{}
	if _, err := finSvc.ApprovePayment(ctx, 1, caps, actor, hugeID); err == nil {
		t.Fatal("payment with insufficient balance approved")
	}
	if _, err := finSvc.VoidPayment(ctx, 1, caps, actor, hugeID); err != nil {
		t.Fatalf("void huge draft payment: %v", err)
	}

	// AR/AP: AR open 100 (delivery), AP open 80 (receipt after 20 allocation).
	ar, arTotal, err := finSvc.ListARAP(ctx, 1, caps, ARAPFilter{Family: FamilyAR, PartnerID: customerID}, httpx.DefaultPagination())
	if err != nil {
		t.Fatalf("list AR: %v", err)
	}
	if arTotal != 1 || len(ar.Rows) != 1 {
		t.Fatalf("AR total/rows = %d/%d", arTotal, len(ar.Rows))
	}
	if ar.Rows[0].OpenDebt != "100.0000" || ar.Totals.OpenDebt != "100.0000" {
		t.Fatalf("AR open/totals = %s/%s", ar.Rows[0].OpenDebt, ar.Totals.OpenDebt)
	}
	if ar.Rows[0].DueDate != today.AddDate(0, 0, 30).Format("2006-01-02") {
		t.Fatalf("AR due date = %s", ar.Rows[0].DueDate)
	}
	ap, apTotal, err := finSvc.ListARAP(ctx, 1, caps, ARAPFilter{Family: FamilyAP, PartnerID: supplierID}, httpx.DefaultPagination())
	if err != nil {
		t.Fatalf("list AP: %v", err)
	}
	if apTotal != 1 || len(ap.Rows) != 1 {
		t.Fatalf("AP total/rows = %d/%d", apTotal, len(ap.Rows))
	}
	if ap.Rows[0].OpenDebt != "80.0000" || ap.Totals.OpenDebt != "80.0000" || ap.Totals.PaidAmount != "20.0000" {
		t.Fatalf("AP row/totals = %#v", ap)
	}

	// Aging buckets.
	arAging, err := finSvc.Aging(ctx, 1, caps, AgingFilter{Family: FamilyAR, PartnerID: customerID, AsOf: today})
	if err != nil {
		t.Fatalf("AR aging: %v", err)
	}
	if len(arAging.Partners) != 1 || arAging.Totals.Bucket0To30 != "100.0000" || arAging.Totals.Total != "100.0000" {
		t.Fatalf("AR aging = %#v", arAging)
	}
	apAging, err := finSvc.Aging(ctx, 1, caps, AgingFilter{Family: FamilyAP, PartnerID: supplierID, AsOf: today})
	if err != nil {
		t.Fatalf("AP aging: %v", err)
	}
	if apAging.Totals.Total != "80.0000" {
		t.Fatalf("AP aging total = %s", apAging.Totals.Total)
	}

	// Data scopes: partner restriction hides the AP supplier, account
	// restriction hides the bank account.
	scopedAccounts, total, err := finSvc.ListAccounts(ctx, 1, capsScoped, AccountFilter{}, httpx.DefaultPagination())
	if err != nil {
		t.Fatalf("scoped accounts: %v", err)
	}
	if total != 0 || len(scopedAccounts) != 0 {
		t.Fatalf("scoped account list returned %d/%d (account id not set yet)", total, len(scopedAccounts))
	}
	capsScoped.DataScopes[ScopeAccount] = authx.DataScope{Type: "CUSTOM", AccountIDs: []string{strconv.FormatInt(cashID, 10)}}
	scopedAccounts, total, err = finSvc.ListAccounts(ctx, 1, capsScoped, AccountFilter{}, httpx.DefaultPagination())
	if err != nil {
		t.Fatalf("scoped accounts 2: %v", err)
	}
	if total != 1 || len(scopedAccounts) != 1 || scopedAccounts[0].ID != strconv.FormatInt(cashID, 10) {
		t.Fatalf("scoped accounts = %#v", scopedAccounts)
	}
	scopedAP, _, err := finSvc.ListARAP(ctx, 1, capsScoped, ARAPFilter{Family: FamilyAP, PartnerID: supplierID}, httpx.DefaultPagination())
	if err != nil {
		t.Fatalf("scoped AP: %v", err)
	}
	if len(scopedAP.Rows) != 0 {
		t.Fatalf("partner scope leaked AP rows: %#v", scopedAP.Rows)
	}
	scopedAR, _, err := finSvc.ListARAP(ctx, 1, capsScoped, ARAPFilter{Family: FamilyAR, PartnerID: customerID}, httpx.DefaultPagination())
	if err != nil {
		t.Fatalf("scoped AR: %v", err)
	}
	if len(scopedAR.Rows) != 1 {
		t.Fatalf("partner scope hid the customer AR row: %#v", scopedAR.Rows)
	}

	// Account ledger: bank has one payment OUT and one transfer IN.
	bankLedger, ledgerTotal, err := finSvc.AccountLedger(ctx, 1, caps, bankID, LedgerFilter{}, httpx.DefaultPagination())
	if err != nil {
		t.Fatalf("bank ledger: %v", err)
	}
	if ledgerTotal != 2 || len(bankLedger) != 2 {
		t.Fatalf("bank ledger rows = %d/%d", ledgerTotal, len(bankLedger))
	}
	var directions []string
	for _, row := range bankLedger {
		directions = append(directions, row.Direction)
	}
	if !(directions[0] == "OUT" && directions[1] == "IN") && !(directions[0] == "IN" && directions[1] == "OUT") {
		t.Fatalf("bank ledger directions = %v", directions)
	}

	// General ledger: enabled account balances (900 + 570), open AR 100 and
	// open AP 80, with the approved payment and both transfer sides as entries.
	ledger, err := finSvc.GeneralLedger(ctx, 1, caps, LedgerFilter{})
	if err != nil {
		t.Fatalf("general ledger: %v", err)
	}
	if len(ledger.Accounts) != 2 {
		t.Fatalf("general ledger accounts = %#v", ledger.Accounts)
	}
	if ledger.TotalBalance != "1470.0000" {
		t.Fatalf("general ledger total balance = %s, want 1470.0000", ledger.TotalBalance)
	}
	if ledger.Receivable != "100.0000" || ledger.Payable != "80.0000" {
		t.Fatalf("general ledger AR/AP = %s/%s, want 100.0000/80.0000", ledger.Receivable, ledger.Payable)
	}
	if ledger.NetBalance != "1490.0000" {
		t.Fatalf("general ledger net balance = %s, want 1490.0000", ledger.NetBalance)
	}
	var ledgerRows int
	for _, entry := range ledger.Entries {
		if entry.ID == idString(paymentID) || entry.ID == idString(transferID) {
			ledgerRows++
		}
	}
	if ledgerRows != 3 {
		t.Fatalf("general ledger entry rows = %d, want 3 (payment + transfer sides)", ledgerRows)
	}

	// Chronological chain ledger: all visible accounts (cash 1000 + bank 500),
	// payment OUT, then both transfer sides netting to zero.
	chainAll, err := finSvc.LedgerChain(ctx, 1, caps, LedgerChainFilter{}, httpx.DefaultPagination())
	if err != nil {
		t.Fatalf("chain ledger all: %v", err)
	}
	if chainAll.Scope != "ALL" || chainAll.Account != nil {
		t.Fatalf("chain all scope = %q account = %#v", chainAll.Scope, chainAll.Account)
	}
	if chainAll.TotalBalance != "1470.0000" || chainAll.OpeningBalance != "1500.0000" ||
		chainAll.ClosingBalance != "1470.0000" {
		t.Fatalf("chain all balances = %s/%s/%s", chainAll.TotalBalance,
			chainAll.OpeningBalance, chainAll.ClosingBalance)
	}
	if len(chainAll.Accounts) != 2 || len(chainAll.Rows) != 3 ||
		chainAll.Pagination.Total != 3 || chainAll.Pagination.Page != 1 {
		t.Fatalf("chain all accounts/rows/pagination = %d/%d/%#v",
			len(chainAll.Accounts), len(chainAll.Rows), chainAll.Pagination)
	}
	var transferOut, transferIn bool
	for _, row := range chainAll.Rows {
		if row.ID == idString(paymentID) && row.Amount != "-30.0000" {
			t.Fatalf("chain payment amount = %s", row.Amount)
		}
		if row.ID == idString(transferID) {
			if row.Amount == "-100.0000" {
				transferOut = true
			}
			if row.Amount == "+100.0000" {
				transferIn = true
			}
		}
	}
	if !transferOut || !transferIn {
		t.Fatalf("chain transfer sides missing: out=%v in=%v", transferOut, transferIn)
	}

	// Per-account chain: bank starts at its initial 500, payment -30, transfer +100.
	chainBank, err := finSvc.LedgerChain(ctx, 1, caps, LedgerChainFilter{AccountID: bankID}, httpx.DefaultPagination())
	if err != nil {
		t.Fatalf("chain ledger bank: %v", err)
	}
	if chainBank.Scope != idString(bankID) || chainBank.Account == nil ||
		chainBank.Account.Balance != "570.0000" {
		t.Fatalf("chain bank scope/account = %q/%#v", chainBank.Scope, chainBank.Account)
	}
	if chainBank.OpeningBalance != "500.0000" || chainBank.ClosingBalance != "570.0000" ||
		len(chainBank.Rows) != 2 {
		t.Fatalf("chain bank balances/rows = %s/%s/%d", chainBank.OpeningBalance,
			chainBank.ClosingBalance, len(chainBank.Rows))
	}
	// Newest movement first: transfer +100 today, payment -30 earlier.
	if chainBank.Rows[0].Amount != "+100.0000" || chainBank.Rows[1].Amount != "-30.0000" {
		t.Fatalf("chain bank amounts = %s/%s", chainBank.Rows[0].Amount, chainBank.Rows[1].Amount)
	}

	// Account data scope restricts both the account list and the ALL chain.
	chainScoped, err := finSvc.LedgerChain(ctx, 1, capsScoped, LedgerChainFilter{}, httpx.DefaultPagination())
	if err != nil {
		t.Fatalf("scoped chain ledger: %v", err)
	}
	if len(chainScoped.Accounts) != 1 || chainScoped.Accounts[0].ID != idString(cashID) {
		t.Fatalf("scoped chain accounts = %#v", chainScoped.Accounts)
	}
	if chainScoped.TotalBalance != "900.0000" || chainScoped.OpeningBalance != "1000.0000" ||
		chainScoped.ClosingBalance != "900.0000" || len(chainScoped.Rows) != 1 ||
		chainScoped.Rows[0].Amount != "-100.0000" {
		t.Fatalf("scoped chain = %#v", chainScoped)
	}

	// Adjustments join the same chain with their stored sign and reason.
	if _, err := finSvc.AdjustAccount(ctx, actor, caps, bankID, decOf("-20"), "银行手续费"); err != nil {
		t.Fatalf("adjust bank balance: %v", err)
	}
	chainAdjusted, err := finSvc.LedgerChain(ctx, 1, caps, LedgerChainFilter{AccountID: bankID}, httpx.DefaultPagination())
	if err != nil {
		t.Fatalf("adjusted chain ledger: %v", err)
	}
	if chainAdjusted.ClosingBalance != "550.0000" || len(chainAdjusted.Rows) != 3 {
		t.Fatalf("adjusted chain = %s/%d", chainAdjusted.ClosingBalance, len(chainAdjusted.Rows))
	}
	// Newest first: the just-created adjustment is the first row.
	first := chainAdjusted.Rows[0]
	if first.SourceKind != LedgerSourceAdjustment || first.Amount != "-20.0000" ||
		first.Reason != "银行手续费" || first.BalanceAfter != "550.0000" {
		t.Fatalf("adjusted chain first row = %#v", first)
	}

	// Audit rows exist for finance writes.
	var auditCount int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM sys_audit_log
		WHERE tenant_id = 1 AND entity_type IN ('fin_account', 'fin_payment')`).Scan(&auditCount); err != nil {
		t.Fatalf("count finance audit: %v", err)
	}
	if auditCount < 6 {
		t.Fatalf("finance audit rows = %d, want >= 6", auditCount)
	}
}

func approveDoc(t *testing.T, ctx context.Context, svc *purchasing.Service, caps *authx.Capabilities, actor audit.Actor, doc *purchasing.DocumentDTO) *purchasing.DocumentDTO {
	t.Helper()
	id := mustInt64(t, doc.ID)
	if _, err := svc.Submit(ctx, 1, caps, actor, id); err != nil {
		t.Fatalf("submit %s: %v", doc.DocType, err)
	}
	out, err := svc.Approve(ctx, 1, caps, actor, id)
	if err != nil {
		t.Fatalf("approve %s: %v", doc.DocType, err)
	}
	return out
}

func approvePayment(t *testing.T, ctx context.Context, svc *Service, caps *authx.Capabilities, actor audit.Actor, id int64) *PaymentDTO {
	t.Helper()
	out, err := svc.ApprovePayment(ctx, 1, caps, actor, id)
	if err != nil {
		t.Fatalf("approve payment %d: %v", id, err)
	}
	return out
}

func assertAccountBalance(t *testing.T, ctx context.Context, db *sql.DB, accountID int64, want string) {
	t.Helper()
	var balance string
	if err := db.QueryRowContext(ctx, `SELECT balance FROM fin_account WHERE tenant_id = 1 AND id = ?`, accountID).Scan(&balance); err != nil {
		t.Fatalf("read account balance: %v", err)
	}
	if balance != want {
		t.Fatalf("account %d balance = %s, want %s", accountID, balance, want)
	}
}

func assertBill(t *testing.T, ctx context.Context, db *sql.DB, billID int64, wantPaid, wantDebt string) {
	t.Helper()
	var paid, debt string
	if err := db.QueryRowContext(ctx, `
		SELECT paid_amount, debt_amount FROM biz_document WHERE tenant_id = 1 AND id = ?`,
		billID).Scan(&paid, &debt); err != nil {
		t.Fatalf("read bill: %v", err)
	}
	if paid != wantPaid || debt != wantDebt {
		t.Fatalf("bill %d paid/debt = %s/%s, want %s/%s", billID, paid, debt, wantPaid, wantDebt)
	}
}

func requireInvalidState(t *testing.T, err error) {
	t.Helper()
	e, ok := apperr.As(err)
	if !ok || e.Code != apperr.CodeInvalidState || e.GetStatus() != 409 {
		t.Fatalf("error = %v, want INVALID_STATE 409", err)
	}
}

func mustInt64(t *testing.T, raw string) int64 {
	t.Helper()
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		t.Fatalf("parse id %q: %v", raw, err)
	}
	return id
}

func decPtr(raw string) *decimal.Decimal {
	v := decOf(raw)
	return &v
}
