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
	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/database"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/idgen"
	"stockforge/server/internal/modules/inventory"
	"stockforge/server/internal/modules/masterdata"
)

// TestM2DocumentLifecycle exercises sales order -> delivery -> returns,
// purchase return, transfer and stocktake against real MySQL. It is skipped
// unless STOCKFORGE_TEST_DSN is set.
func TestM2DocumentLifecycle(t *testing.T) {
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

	ids := idgen.MustNew(985)
	now := clock.System{}
	mdSvc := masterdata.NewService(masterdata.NewStore(db, ids, now))
	posting := inventory.NewPostingService(db, ids, now)
	svc := NewService(NewStore(db, ids, now), mdSvc, posting, now)

	actor := audit.Actor{TenantID: 1, UserID: 1}
	caps := &authx.Capabilities{TenantID: 1, UserID: 1}
	suffix := strconv.FormatInt(time.Now().UnixNano()%1_000_000_000, 10)

	var (
		unitID, categoryID, wh1, wh2, supplierID, customerID, productID, skuID int64
	)
	docIDs := make(map[int64]struct{})

	// Register before db.Close: defers run LIFO, so this cleanup runs while the
	// pool is still open.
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
		for _, id := range []int64{supplierID, customerID} {
			if id != 0 {
				_, _ = db.ExecContext(cleanupCtx, `DELETE FROM md_partner WHERE tenant_id = 1 AND id = ?`, id)
			}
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
	unapprove := func(dto *DocumentDTO) *DocumentDTO {
		t.Helper()
		out, err := svc.Unapprove(ctx, 1, caps, actor, mustInt(t, dto.ID))
		if err != nil {
			t.Fatalf("unapprove %s: %v", dto.DocType, err)
		}
		return out
	}
	requireInvalidState := func(err error) {
		t.Helper()
		e, ok := apperr.As(err)
		if !ok || e.Code != apperr.CodeInvalidState {
			t.Fatalf("error = %v, want INVALID_STATE", err)
		}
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
	w1, err := mdSvc.CreateWarehouse(ctx, actor, masterdata.WarehouseInput{Code: "W1" + suffix, Name: "调出仓" + suffix})
	if err != nil {
		t.Fatalf("create warehouse 1: %v", err)
	}
	wh1 = mustInt(t, w1.ID)
	w2, err := mdSvc.CreateWarehouse(ctx, actor, masterdata.WarehouseInput{Code: "W2" + suffix, Name: "调入仓" + suffix})
	if err != nil {
		t.Fatalf("create warehouse 2: %v", err)
	}
	wh2 = mustInt(t, w2.ID)
	supplier, err := mdSvc.CreatePartner(ctx, actor, masterdata.PartnerInput{
		Code: "SUP" + suffix, Name: "供应商" + suffix, PartnerType: masterdata.PartnerSupplier,
	})
	if err != nil {
		t.Fatalf("create supplier: %v", err)
	}
	supplierID = mustInt(t, supplier.ID)
	customer, err := mdSvc.CreatePartner(ctx, actor, masterdata.PartnerInput{
		Code: "CUS" + suffix, Name: "客户" + suffix, PartnerType: masterdata.PartnerCustomer,
	})
	if err != nil {
		t.Fatalf("create customer: %v", err)
	}
	customerID = mustInt(t, customer.ID)
	enabled := true
	product, err := mdSvc.CreateProduct(ctx, actor, masterdata.ProductInput{
		Code: "P" + suffix, Name: "测试商品" + suffix,
		CategoryID: categoryID, ProductType: masterdata.ProductFinished, BaseUnitID: unitID,
		Enabled: &enabled, PurchasePrice: decOf("10"), RetailPrice: decOf("15"),
	})
	if err != nil {
		t.Fatalf("create product: %v", err)
	}
	productID = mustInt(t, product.ID)
	skuID = mustInt(t, product.DefaultSKUID)
	today := time.Now().UTC()

	// 1. Purchase receipt 20 @ 10 establishes the moving average.
	receipt := create(DocumentInput{
		DocType: DocTypePurchaseReceipt, DocDate: today, PartnerID: supplierID, WarehouseID: wh1,
		Lines: []LineInput{{ProductID: productID, Quantity: decOf("20"), UnitPrice: decOf("10")}},
	})
	receipt = approve(receipt)
	// M2-B AP foundation: an approved receipt is a payable (20 @ 10 = 200).
	if receipt.Status != StatusApproved || receipt.DebtAmount != "200.0000" {
		t.Fatalf("receipt status/debt = %s/%s", receipt.Status, receipt.DebtAmount)
	}
	receiptID := mustInt(t, receipt.ID)
	receiptLineID := mustInt(t, receipt.Lines[0].ID)
	assertBalance(t, ctx, db, productID, skuID, wh1, "20.000000", "10.000000")

	// 2. Sales order 10 @ 15: no stock or debt effect.
	order := create(DocumentInput{
		DocType: DocTypeSalesOrder, DocDate: today, PartnerID: customerID, WarehouseID: wh1,
		Lines: []LineInput{{ProductID: productID, Quantity: decOf("10"), UnitPrice: decOf("15")}},
	})
	order = approve(order)
	if order.Status != StatusApproved || order.FulfillmentStatus != FulfillmentNone || order.DebtAmount != "0.0000" {
		t.Fatalf("order status/fulfillment/debt = %s/%s/%s", order.Status, order.FulfillmentStatus, order.DebtAmount)
	}
	orderID := mustInt(t, order.ID)
	orderLineID := mustInt(t, order.Lines[0].ID)
	assertBalance(t, ctx, db, productID, skuID, wh1, "20.000000", "10.000000")
	if rows := readLedger(t, ctx, db, orderID); len(rows) != 0 {
		t.Fatalf("sales order wrote %d ledger rows", len(rows))
	}

	// 3. Delivery 4: partial fulfillment, stock -4, AR +60.
	delivery1 := create(DocumentInput{
		DocType: DocTypeSalesDelivery, DocDate: today, PartnerID: customerID, WarehouseID: wh1,
		SourceDocID: orderID,
		Lines: []LineInput{{
			ProductID: productID, Quantity: decOf("4"), UnitPrice: decOf("15"), SourceLineID: orderLineID,
		}},
	})
	delivery1 = approve(delivery1)
	delivery1ID := mustInt(t, delivery1.ID)
	delivery1LineID := mustInt(t, delivery1.Lines[0].ID)
	if delivery1.DebtAmount != "60.0000" {
		t.Fatalf("delivery AR = %s, want 60.0000", delivery1.DebtAmount)
	}
	assertBalance(t, ctx, db, productID, skuID, wh1, "16.000000", "10.000000")
	orderAfter1, err := svc.Get(ctx, 1, caps, orderID)
	if err != nil {
		t.Fatalf("get order: %v", err)
	}
	if orderAfter1.FulfillmentStatus != FulfillmentPartial || orderAfter1.Lines[0].FulfilledQuantity != "4.000000" {
		t.Fatalf("order fulfillment = %s line fulfilled = %s", orderAfter1.FulfillmentStatus, orderAfter1.Lines[0].FulfilledQuantity)
	}
	deliveryLedger := readLedger(t, ctx, db, delivery1ID)
	if len(deliveryLedger) != 1 || deliveryLedger[0].direction != -1 ||
		deliveryLedger[0].unitCost != "10.000000" || deliveryLedger[0].quantity != "-4.000000" {
		t.Fatalf("delivery ledger = %#v", deliveryLedger)
	}

	// 4. Over-delivery (7 > remaining 6) is rejected at create.
	if _, err := svc.Create(ctx, 1, caps, actor, DocumentInput{
		DocType: DocTypeSalesDelivery, DocDate: today, PartnerID: customerID, WarehouseID: wh1,
		SourceDocID: orderID,
		Lines: []LineInput{{
			ProductID: productID, Quantity: decOf("7"), UnitPrice: decOf("15"), SourceLineID: orderLineID,
		}},
	}); err == nil {
		t.Fatal("over-delivery was accepted")
	}

	// 5. Second delivery 6 completes the order.
	delivery2 := create(DocumentInput{
		DocType: DocTypeSalesDelivery, DocDate: today, PartnerID: customerID, WarehouseID: wh1,
		SourceDocID: orderID,
		Lines: []LineInput{{
			ProductID: productID, Quantity: decOf("6"), UnitPrice: decOf("15"), SourceLineID: orderLineID,
		}},
	})
	delivery2 = approve(delivery2)
	assertBalance(t, ctx, db, productID, skuID, wh1, "10.000000", "10.000000")
	orderAfter2, err := svc.Get(ctx, 1, caps, orderID)
	if err != nil {
		t.Fatalf("get order 2: %v", err)
	}
	if orderAfter2.FulfillmentStatus != FulfillmentComplete || orderAfter2.Lines[0].FulfilledQuantity != "10.000000" {
		t.Fatalf("order complete = %s line fulfilled = %s", orderAfter2.FulfillmentStatus, orderAfter2.Lines[0].FulfilledQuantity)
	}
	// Unapproving the second delivery rolls back stock and order fulfillment;
	// re-approving restores both through a fresh posting cycle.
	delivery2 = unapprove(delivery2)
	if delivery2.DebtAmount != "0.0000" {
		t.Fatalf("unapproved delivery debt = %s, want 0.0000", delivery2.DebtAmount)
	}
	assertBalance(t, ctx, db, productID, skuID, wh1, "16.000000", "10.000000")
	orderAfterUnapprove, err := svc.Get(ctx, 1, caps, orderID)
	if err != nil {
		t.Fatalf("get order after unapprove: %v", err)
	}
	if orderAfterUnapprove.FulfillmentStatus != FulfillmentPartial || orderAfterUnapprove.Lines[0].FulfilledQuantity != "4.000000" {
		t.Fatalf("order after unapprove = %s/%s", orderAfterUnapprove.FulfillmentStatus, orderAfterUnapprove.Lines[0].FulfilledQuantity)
	}
	delivery2 = approve(delivery2)
	if delivery2.DebtAmount != "90.0000" {
		t.Fatalf("re-approved delivery debt = %s, want 90.0000", delivery2.DebtAmount)
	}
	assertBalance(t, ctx, db, productID, skuID, wh1, "10.000000", "10.000000")
	orderAfterReapprove, err := svc.Get(ctx, 1, caps, orderID)
	if err != nil {
		t.Fatalf("get order after reapprove: %v", err)
	}
	if orderAfterReapprove.FulfillmentStatus != FulfillmentComplete || orderAfterReapprove.Lines[0].FulfilledQuantity != "10.000000" {
		t.Fatalf("order after reapprove = %s/%s", orderAfterReapprove.FulfillmentStatus, orderAfterReapprove.Lines[0].FulfilledQuantity)
	}

	// 6. Sales return 2 at the original delivery cost (10).
	salesReturn := create(DocumentInput{
		DocType: DocTypeSalesReturn, DocDate: today, PartnerID: customerID, WarehouseID: wh1,
		SourceDocID: delivery1ID,
		Lines: []LineInput{{
			ProductID: productID, Quantity: decOf("2"), UnitPrice: decOf("15"), SourceLineID: delivery1LineID,
		}},
	})
	salesReturn = approve(salesReturn)
	if salesReturn.DebtAmount != "-30.0000" {
		t.Fatalf("sales return AR = %s, want -30.0000", salesReturn.DebtAmount)
	}
	assertBalance(t, ctx, db, productID, skuID, wh1, "12.000000", "10.000000")
	returnLedger := readLedger(t, ctx, db, mustInt(t, salesReturn.ID))
	if len(returnLedger) != 1 || returnLedger[0].direction != 1 ||
		returnLedger[0].unitCost != "10.000000" || returnLedger[0].quantity != "2.000000" {
		t.Fatalf("sales return ledger = %#v", returnLedger)
	}
	deliveryAfter, err := svc.Get(ctx, 1, caps, delivery1ID)
	if err != nil {
		t.Fatalf("get delivery: %v", err)
	}
	if deliveryAfter.Lines[0].ReturnedQuantity != "2.000000" {
		t.Fatalf("delivery returned = %s", deliveryAfter.Lines[0].ReturnedQuantity)
	}
	if _, err := svc.Unapprove(ctx, 1, caps, actor, delivery1ID); err == nil {
		t.Fatal("delivery with an approved sales return was unapproved")
	} else {
		requireInvalidState(err)
	}
	// Over-return (3 > remaining 2) is rejected.
	if _, err := svc.Create(ctx, 1, caps, actor, DocumentInput{
		DocType: DocTypeSalesReturn, DocDate: today, PartnerID: customerID, WarehouseID: wh1,
		SourceDocID: delivery1ID,
		Lines: []LineInput{{
			ProductID: productID, Quantity: decOf("3"), UnitPrice: decOf("15"), SourceLineID: delivery1LineID,
		}},
	}); err == nil {
		t.Fatal("over-return was accepted")
	}

	// 7. Purchase return 2 at the original receipt cost (10).
	purchaseReturn := create(DocumentInput{
		DocType: DocTypePurchaseReturn, DocDate: today, PartnerID: supplierID, WarehouseID: wh1,
		SourceDocID: receiptID,
		Lines: []LineInput{{
			ProductID: productID, Quantity: decOf("2"), UnitPrice: decOf("10"), SourceLineID: receiptLineID,
		}},
	})
	purchaseReturn = approve(purchaseReturn)
	if purchaseReturn.DebtAmount != "-20.0000" {
		t.Fatalf("purchase return AP = %s, want -20.0000", purchaseReturn.DebtAmount)
	}
	assertBalance(t, ctx, db, productID, skuID, wh1, "10.000000", "10.000000")
	purchaseLedger := readLedger(t, ctx, db, mustInt(t, purchaseReturn.ID))
	if len(purchaseLedger) != 1 || purchaseLedger[0].direction != -1 ||
		purchaseLedger[0].unitCost != "10.000000" || purchaseLedger[0].quantity != "-2.000000" {
		t.Fatalf("purchase return ledger = %#v", purchaseLedger)
	}
	receiptAfter, err := svc.Get(ctx, 1, caps, receiptID)
	if err != nil {
		t.Fatalf("get receipt: %v", err)
	}
	if receiptAfter.Lines[0].ReturnedQuantity != "2.000000" {
		t.Fatalf("receipt returned = %s", receiptAfter.Lines[0].ReturnedQuantity)
	}
	if _, err := svc.Unapprove(ctx, 1, caps, actor, receiptID); err == nil {
		t.Fatal("receipt with an approved purchase return was unapproved")
	} else {
		requireInvalidState(err)
	}

	// 8. Transfer 3 from wh1 to wh2, then unapprove (mixed-direction reversal),
	//    re-approve and void.
	transfer := create(DocumentInput{
		DocType: DocTypeTransfer, DocDate: today, WarehouseID: wh1,
		Lines: []LineInput{{
			ProductID: productID, Quantity: decOf("3"), TargetWarehouseID: wh2,
		}},
	})
	transfer = approve(transfer)
	transferID := mustInt(t, transfer.ID)
	assertBalance(t, ctx, db, productID, skuID, wh1, "7.000000", "10.000000")
	assertBalance(t, ctx, db, productID, skuID, wh2, "3.000000", "10.000000")
	transferLedger := readLedger(t, ctx, db, transferID)
	if len(transferLedger) != 2 {
		t.Fatalf("transfer ledger rows = %d, want 2", len(transferLedger))
	}
	if transferLedger[0].direction != -1 || transferLedger[0].quantity != "-3.000000" ||
		transferLedger[1].direction != 1 || transferLedger[1].quantity != "3.000000" {
		t.Fatalf("transfer ledger = %#v", transferLedger)
	}
	if transferLedger[0].unitCost != "10.000000" || transferLedger[1].unitCost != "10.000000" {
		t.Fatalf("transfer costs = %s/%s", transferLedger[0].unitCost, transferLedger[1].unitCost)
	}
	transfer = unapprove(transfer)
	assertBalance(t, ctx, db, productID, skuID, wh1, "10.000000", "10.000000")
	assertBalance(t, ctx, db, productID, skuID, wh2, "0.000000", "0.000000")
	if _, err := svc.Unapprove(ctx, 1, caps, actor, transferID); err == nil {
		t.Fatal("double unapprove accepted")
	} else {
		requireInvalidState(err)
	}
	transfer = approve(transfer)
	assertBalance(t, ctx, db, productID, skuID, wh1, "7.000000", "10.000000")
	assertBalance(t, ctx, db, productID, skuID, wh2, "3.000000", "10.000000")
	if _, err := svc.Void(ctx, 1, caps, actor, transferID); err != nil {
		t.Fatalf("void transfer: %v", err)
	}
	assertBalance(t, ctx, db, productID, skuID, wh1, "10.000000", "10.000000")
	assertBalance(t, ctx, db, productID, skuID, wh2, "0.000000", "0.000000")
	assertPostings(t, ctx, db, transferID, 2, 2)

	// 9. Stocktake adjustment: gain then loss, each reversible.
	gain := create(DocumentInput{
		DocType: DocTypeStocktakeAdjust, DocDate: today, WarehouseID: wh1,
		Lines: []LineInput{{ProductID: productID, CountedQuantity: decPtr("12")}},
	})
	gain = approve(gain)
	assertBalance(t, ctx, db, productID, skuID, wh1, "12.000000", "10.000000")
	gainLedger := readLedger(t, ctx, db, mustInt(t, gain.ID))
	if len(gainLedger) != 1 || gainLedger[0].direction != 1 ||
		gainLedger[0].quantity != "2.000000" || gainLedger[0].unitCost != "10.000000" {
		t.Fatalf("stocktake gain ledger = %#v", gainLedger)
	}
	gain = unapprove(gain)
	assertBalance(t, ctx, db, productID, skuID, wh1, "10.000000", "10.000000")

	loss := create(DocumentInput{
		DocType: DocTypeStocktakeAdjust, DocDate: today, WarehouseID: wh1,
		Lines: []LineInput{{ProductID: productID, CountedQuantity: decPtr("7")}},
	})
	loss = approve(loss)
	assertBalance(t, ctx, db, productID, skuID, wh1, "7.000000", "10.000000")
	lossLedger := readLedger(t, ctx, db, mustInt(t, loss.ID))
	if len(lossLedger) != 1 || lossLedger[0].direction != -1 ||
		lossLedger[0].quantity != "-3.000000" || lossLedger[0].unitCost != "10.000000" {
		t.Fatalf("stocktake loss ledger = %#v", lossLedger)
	}
	if _, err := svc.Approve(ctx, 1, caps, actor, mustInt(t, loss.ID)); err == nil {
		t.Fatal("double stocktake approve accepted")
	} else {
		requireInvalidState(err)
	}
	loss = unapprove(loss)
	assertBalance(t, ctx, db, productID, skuID, wh1, "10.000000", "10.000000")
	if _, err := svc.Void(ctx, 1, caps, actor, mustInt(t, loss.ID)); err != nil {
		t.Fatalf("void draft stocktake: %v", err)
	}

	// 10. Stocktake entry records counts without touching stock.
	entry := create(DocumentInput{
		DocType: DocTypeStocktakeEntry, DocDate: today, WarehouseID: wh1,
		Lines: []LineInput{{ProductID: productID, CountedQuantity: decPtr("10")}},
	})
	entry = approve(entry)
	assertBalance(t, ctx, db, productID, skuID, wh1, "10.000000", "10.000000")
	if rows := readLedger(t, ctx, db, mustInt(t, entry.ID)); len(rows) != 0 {
		t.Fatalf("stocktake entry wrote %d ledger rows", len(rows))
	}
	if entry.Lines[0].CountedQuantity == nil || *entry.Lines[0].CountedQuantity != "10.000000" {
		t.Fatalf("stocktake counted = %#v", entry.Lines[0].CountedQuantity)
	}
	if _, err := svc.Create(ctx, 1, caps, actor, DocumentInput{
		DocType: DocTypeStocktakeAdjust, DocDate: today, WarehouseID: wh1,
		Lines: []LineInput{{ProductID: productID, CountedQuantity: decPtr("-1")}},
	}); err == nil {
		t.Fatal("negative stocktake count was accepted")
	}

	// 11. Return without a source uses the current average cost and warns.
	noSource := create(DocumentInput{
		DocType: DocTypeSalesReturn, DocDate: today, PartnerID: customerID, WarehouseID: wh1,
		Lines: []LineInput{{ProductID: productID, Quantity: decOf("1"), UnitPrice: decOf("15")}},
	})
	noSource = approve(noSource)
	if len(noSource.Warnings) == 0 {
		t.Fatal("no-source return should carry a cost warning")
	}
	assertBalance(t, ctx, db, productID, skuID, wh1, "11.000000", "10.000000")
	noSourceLedger := readLedger(t, ctx, db, mustInt(t, noSource.ID))
	if len(noSourceLedger) != 1 || noSourceLedger[0].unitCost != "10.000000" {
		t.Fatalf("no-source return ledger = %#v", noSourceLedger)
	}
	noSource = unapprove(noSource)
	assertBalance(t, ctx, db, productID, skuID, wh1, "10.000000", "10.000000")

	// 12. List filtering by doc_type.
	list, total, err := svc.List(ctx, 1, caps, ListFilter{DocType: DocTypeSalesDelivery, PartnerID: customerID}, httpx.DefaultPagination())
	if err != nil {
		t.Fatalf("list deliveries: %v", err)
	}
	if total != 2 || len(list) != 2 {
		t.Fatalf("delivery list total/len = %d/%d, want 2/2", total, len(list))
	}
	for _, item := range list {
		if item.DocType != DocTypeSalesDelivery {
			t.Fatalf("unexpected doc type %s", item.DocType)
		}
		if !strings.HasPrefix(item.DocNo, "XSCK-") {
			t.Fatalf("delivery doc no = %s", item.DocNo)
		}
	}
}

func decPtr(raw string) *decimal.Decimal {
	v := decOf(raw)
	return &v
}
