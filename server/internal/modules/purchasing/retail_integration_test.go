package purchasing

import (
	"context"
	"database/sql"
	"os"
	"strconv"
	"strings"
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

// TestRetailLifecycleAndDailyClose covers the M4-A retail vertical slice
// against real MySQL: sale/return postings, paid/debt treatment, source links,
// payment-method persistence and the daily-close aggregation. Skipped unless
// STOCKFORGE_TEST_DSN is set.
func TestRetailLifecycleAndDailyClose(t *testing.T) {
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

	ids := idgen.MustNew(989)
	now := clock.System{}
	mdSvc := masterdata.NewService(masterdata.NewStore(db, ids, now))
	posting := inventory.NewPostingService(db, ids, now)
	svc := NewService(NewStore(db, ids, now), mdSvc, posting, now)

	actor := audit.Actor{TenantID: 1, UserID: 1}
	caps := &authx.Capabilities{TenantID: 1, UserID: 1}
	suffix := strconv.FormatInt(time.Now().UnixNano()%1_000_000_000, 10)

	var (
		unitID, categoryID, wh1, wh2, productID, skuID, partnerID int64
	)
	docIDs := make(map[int64]struct{})

	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanupCancel()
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
		if partnerID != 0 {
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM md_partner WHERE tenant_id = 1 AND id = ?`, partnerID)
		}
		for _, id := range []int64{wh1, wh2} {
			if id != 0 {
				_, _ = db.ExecContext(cleanupCtx, `DELETE FROM md_warehouse WHERE tenant_id = 1 AND id = ?`, id)
			}
		}
		if categoryID != 0 {
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM md_category WHERE tenant_id = 1 AND id = ?`, categoryID)
		}
		if unitID != 0 {
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM md_unit WHERE tenant_id = 1 AND id = ?`, unitID)
		}
	}()

	create := func(in DocumentInput) *DocumentDTO {
		t.Helper()
		dto, err := svc.Create(ctx, 1, caps, actor, in)
		if err != nil {
			t.Fatalf("create %s: %v", in.DocType, err)
		}
		docIDs[mustInt(t, dto.ID)] = struct{}{}
		return dto
	}
	approve := func(dto *DocumentDTO) *DocumentDTO {
		t.Helper()
		id := mustInt(t, dto.ID)
		if _, err := svc.Submit(ctx, 1, caps, actor, id); err != nil {
			t.Fatalf("submit %s %d: %v", dto.DocType, id, err)
		}
		out, err := svc.Approve(ctx, 1, caps, actor, id)
		if err != nil {
			t.Fatalf("approve %s %d: %v", dto.DocType, id, err)
		}
		return out
	}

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
	w1, err := mdSvc.CreateWarehouse(ctx, actor, masterdata.WarehouseInput{Code: "RW1" + suffix, Name: "零售仓" + suffix})
	if err != nil {
		t.Fatalf("create warehouse 1: %v", err)
	}
	wh1 = mustInt(t, w1.ID)
	w2, err := mdSvc.CreateWarehouse(ctx, actor, masterdata.WarehouseInput{Code: "RW2" + suffix, Name: "二号店" + suffix})
	if err != nil {
		t.Fatalf("create warehouse 2: %v", err)
	}
	wh2 = mustInt(t, w2.ID)
	enabled := true
	product, err := mdSvc.CreateProduct(ctx, actor, masterdata.ProductInput{
		Code: "RP" + suffix, Name: "零售商品" + suffix,
		CategoryID: categoryID, ProductType: masterdata.ProductFinished, BaseUnitID: unitID,
		Enabled: &enabled, PurchasePrice: decOf("8"), RetailPrice: decOf("12.5"),
	})
	if err != nil {
		t.Fatalf("create product: %v", err)
	}
	productID = mustInt(t, product.ID)
	skuID = mustInt(t, product.DefaultSKUID)
	today := time.Now().UTC()

	// Opening stock: 20 @ 8 in each store so sales can post out.
	for _, warehouseID := range []int64{wh1, wh2} {
		opening := create(DocumentInput{
			DocType: DocTypeOtherIn, DocDate: today, WarehouseID: warehouseID,
			Lines: []LineInput{{ProductID: productID, Quantity: decOf("20"), UnitPrice: decOf("8")}},
		})
		approve(opening)
	}

	partnerDoc, err := mdSvc.CreatePartner(ctx, actor, masterdata.PartnerInput{
		Code: "RCUS" + suffix, Name: "零售客户" + suffix, PartnerType: masterdata.PartnerCustomer,
	})
	if err != nil {
		t.Fatalf("create partner: %v", err)
	}
	partnerID = mustInt(t, partnerDoc.ID)

	// 1. Retail documents reject a partner (no partner/AR by design).
	if _, err := svc.Create(ctx, 1, caps, actor, DocumentInput{
		DocType: DocTypeRetailSale, DocDate: today, PartnerID: partnerID, WarehouseID: wh1,
		Lines: []LineInput{{ProductID: productID, Quantity: decOf("1"), UnitPrice: decOf("12.5")}},
	}); err == nil {
		t.Fatal("retail sale with a partner was accepted")
	}
	// 2. Payment method is validated.
	if _, err := svc.Create(ctx, 1, caps, actor, DocumentInput{
		DocType: DocTypeRetailSale, DocDate: today, WarehouseID: wh1, PaymentMethod: "CHEQUE",
		Lines: []LineInput{{ProductID: productID, Quantity: decOf("1"), UnitPrice: decOf("12.5")}},
	}); err == nil {
		t.Fatal("unsupported payment_method was accepted")
	}
	if _, err := svc.Create(ctx, 1, caps, actor, DocumentInput{
		DocType: DocTypeRetailSale, DocDate: today, WarehouseID: wh1,
		Lines: []LineInput{{ProductID: productID, Quantity: decOf("1"), UnitPrice: decOf("0")}},
	}); err == nil {
		t.Fatal("zero retail unit_price was accepted")
	}

	// 3. Cash sale 3 @ 12.5: stock out, paid = total, debt = 0.
	sale := create(DocumentInput{
		DocType: DocTypeRetailSale, DocDate: today, WarehouseID: wh1, PaymentMethod: "cash",
		Lines: []LineInput{{ProductID: productID, Quantity: decOf("3"), UnitPrice: decOf("12.5")}},
	})
	if !strings.HasPrefix(sale.DocNo, "LS-") {
		t.Fatalf("retail sale doc no = %s", sale.DocNo)
	}
	if sale.PaymentMethod != PaymentCash {
		t.Fatalf("retail sale payment method = %q", sale.PaymentMethod)
	}
	sale = approve(sale)
	if sale.PaidAmount != "37.5000" || sale.DebtAmount != "0.0000" {
		t.Fatalf("retail sale paid/debt = %s/%s", sale.PaidAmount, sale.DebtAmount)
	}
	assertBalance(t, ctx, db, productID, skuID, wh1, "17.000000", "8.000000")
	ledger := readLedger(t, ctx, db, mustInt(t, sale.ID))
	if len(ledger) != 1 || ledger[0].direction != -1 || ledger[0].quantity != "-3.000000" ||
		ledger[0].unitCost != "8.000000" {
		t.Fatalf("retail sale ledger = %#v", ledger)
	}

	// 4. WeChat sale 2 @ 12.5.
	wechat := create(DocumentInput{
		DocType: DocTypeRetailSale, DocDate: today, WarehouseID: wh1, PaymentMethod: PaymentWechat,
		Lines: []LineInput{{ProductID: productID, Quantity: decOf("2"), UnitPrice: decOf("12.5")}},
	})
	wechat = approve(wechat)
	assertBalance(t, ctx, db, productID, skuID, wh1, "15.000000", "8.000000")

	// 5. A second-store cash sale must be filtered out by warehouse_id.
	store2 := create(DocumentInput{
		DocType: DocTypeRetailSale, DocDate: today, WarehouseID: wh2, PaymentMethod: PaymentCash,
		Lines: []LineInput{{ProductID: productID, Quantity: decOf("1"), UnitPrice: decOf("12.5")}},
	})
	store2 = approve(store2)
	assertBalance(t, ctx, db, productID, skuID, wh2, "19.000000", "8.000000")

	// 6. Retail return 1 linked to the cash sale: stock back at the sale cost,
	// refund inherits the source unit price and payment method.
	saleLineID := mustInt(t, sale.Lines[0].ID)
	if _, err := svc.Create(ctx, 1, caps, actor, DocumentInput{
		DocType: DocTypeRetailReturn, DocDate: today, WarehouseID: wh1, SourceDocID: mustInt(t, sale.ID),
		Lines: []LineInput{{
			ProductID: productID, Quantity: decOf("1"), UnitPrice: decOf("9.99"), SourceLineID: saleLineID,
		}},
	}); err == nil {
		t.Fatal("retail return at a price different from the source sale was accepted")
	}
	ret := create(DocumentInput{
		DocType: DocTypeRetailReturn, DocDate: today, WarehouseID: wh1, SourceDocID: mustInt(t, sale.ID),
		Lines: []LineInput{{
			ProductID: productID, Quantity: decOf("1"), SourceLineID: saleLineID,
		}},
	})
	if !strings.HasPrefix(ret.DocNo, "LSTH-") {
		t.Fatalf("retail return doc no = %s", ret.DocNo)
	}
	if ret.PaymentMethod != PaymentCash {
		t.Fatalf("retail return inherited payment method = %q", ret.PaymentMethod)
	}
	ret = approve(ret)
	if ret.PaidAmount != "-12.5000" || ret.DebtAmount != "0.0000" {
		t.Fatalf("retail return paid/debt = %s/%s", ret.PaidAmount, ret.DebtAmount)
	}
	assertBalance(t, ctx, db, productID, skuID, wh1, "16.000000", "8.000000")
	returnLedger := readLedger(t, ctx, db, mustInt(t, ret.ID))
	if len(returnLedger) != 1 || returnLedger[0].direction != 1 ||
		returnLedger[0].quantity != "1.000000" || returnLedger[0].unitCost != "8.000000" {
		t.Fatalf("retail return ledger = %#v", returnLedger)
	}
	saleAfter, err := svc.Get(ctx, 1, caps, mustInt(t, sale.ID))
	if err != nil {
		t.Fatalf("get sale: %v", err)
	}
	if saleAfter.Lines[0].ReturnedQuantity != "1.000000" {
		t.Fatalf("sale returned quantity = %s", saleAfter.Lines[0].ReturnedQuantity)
	}

	// 7. Daily close per method and warehouse.
	closeWH1, err := svc.RetailDailyClose(ctx, 1, caps, today, wh1)
	if err != nil {
		t.Fatalf("daily close wh1: %v", err)
	}
	if closeWH1.Date != today.Format("2006-01-02") {
		t.Fatalf("daily close date = %s", closeWH1.Date)
	}
	cash1 := findMethod(t, closeWH1, PaymentCash)
	if cash1.SaleCount != 1 || cash1.SalesAmount != "37.5000" ||
		cash1.ReturnCount != 1 || cash1.ReturnAmount != "12.5000" || cash1.NetAmount != "25.0000" {
		t.Fatalf("cash bucket = %#v", cash1)
	}
	wx1 := findMethod(t, closeWH1, PaymentWechat)
	if wx1.SaleCount != 1 || wx1.SalesAmount != "25.0000" || wx1.ReturnCount != 0 || wx1.NetAmount != "25.0000" {
		t.Fatalf("wechat bucket = %#v", wx1)
	}
	if closeWH1.Totals.SaleCount != 2 || closeWH1.Totals.SalesAmount != "62.5000" ||
		closeWH1.Totals.ReturnCount != 1 || closeWH1.Totals.ReturnAmount != "12.5000" ||
		closeWH1.Totals.NetAmount != "50.0000" || closeWH1.Totals.CashExpected != "25.0000" {
		t.Fatalf("wh1 totals = %#v", closeWH1.Totals)
	}

	closeWH2, err := svc.RetailDailyClose(ctx, 1, caps, today, wh2)
	if err != nil {
		t.Fatalf("daily close wh2: %v", err)
	}
	cash2 := findMethod(t, closeWH2, PaymentCash)
	if cash2.SaleCount != 1 || cash2.SalesAmount != "12.5000" || cash2.ReturnCount != 0 ||
		closeWH2.Totals.CashExpected != "12.5000" {
		t.Fatalf("wh2 close = %#v totals=%#v", cash2, closeWH2.Totals)
	}

	all, err := svc.RetailDailyClose(ctx, 1, caps, today, 0)
	if err != nil {
		t.Fatalf("daily close all: %v", err)
	}
	// The shared test database may contain retail documents created by other
	// smoke runs on the same date, so the all-store view must contain at least
	// this test's documents (per-warehouse checks above assert exact values).
	if all.Totals.SaleCount < 3 || all.Totals.ReturnCount < 1 ||
		all.Totals.SalesAmount == "0.0000" || all.Totals.CashExpected == "0.0000" {
		t.Fatalf("all-store totals = %#v", all.Totals)
	}

	// 8. Data scope restricts the report to one warehouse.
	scoped := &authx.Capabilities{
		TenantID: 1, UserID: 1,
		DataScopes: map[string]authx.DataScope{
			"sales.retail_sale": {Type: "CUSTOM", WarehouseIDs: []string{strconv.FormatInt(wh2, 10)}},
		},
	}
	scopedClose, err := svc.RetailDailyClose(ctx, 1, scoped, today, 0)
	if err != nil {
		t.Fatalf("scoped daily close: %v", err)
	}
	if scopedClose.Totals.SaleCount != 1 || scopedClose.Totals.SalesAmount != "12.5000" {
		t.Fatalf("scoped close totals = %#v", scopedClose.Totals)
	}
	if _, err := svc.RetailDailyClose(ctx, 1, scoped, today, wh1); err == nil {
		t.Fatal("out-of-scope warehouse filter was accepted")
	}

	// 9. A sale with an approved return cannot be unapproved or voided; an
	// independent sale can be unapproved and resets paid_amount.
	if _, err := svc.Unapprove(ctx, 1, caps, actor, mustInt(t, sale.ID)); err == nil {
		t.Fatal("sale with a downstream return was unapproved")
	}
	if _, err := svc.Void(ctx, 1, caps, actor, mustInt(t, sale.ID)); err == nil {
		t.Fatal("sale with a downstream return was voided")
	}
	reverted, err := svc.Unapprove(ctx, 1, caps, actor, mustInt(t, wechat.ID))
	if err != nil {
		t.Fatalf("unapprove wechat sale: %v", err)
	}
	if reverted.PaidAmount != "0.0000" || reverted.Status != StatusDraft {
		t.Fatalf("unapproved sale paid/status = %s/%s", reverted.PaidAmount, reverted.Status)
	}
	assertBalance(t, ctx, db, productID, skuID, wh1, "18.000000", "8.000000")

	// 10. Empty days return zero totals (and no method buckets).
	emptyDay := today.AddDate(0, 0, -1)
	empty, err := svc.RetailDailyClose(ctx, 1, caps, emptyDay, wh1)
	if err != nil {
		t.Fatalf("empty daily close: %v", err)
	}
	if len(empty.Methods) != 0 || empty.Totals.SaleCount != 0 ||
		empty.Totals.CashExpected != "0.0000" {
		t.Fatalf("empty close = %#v", empty)
	}
}

func findMethod(t *testing.T, close *RetailDailyCloseDTO, method string) PaymentMethodTotalDTO {
	t.Helper()
	for _, item := range close.Methods {
		if item.PaymentMethod == method {
			return item
		}
	}
	t.Fatalf("payment method %s missing from %#v", method, close.Methods)
	return PaymentMethodTotalDTO{}
}
