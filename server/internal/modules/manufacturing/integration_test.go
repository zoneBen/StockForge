package manufacturing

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
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/idgen"
	"stockforge/server/internal/modules/identity"
	"stockforge/server/internal/modules/inventory"
	"stockforge/server/internal/modules/masterdata"
	"stockforge/server/internal/modules/purchasing"
)

// TestManufacturingIntegration exercises BOM costing, issue, reporting,
// completion and shortage against real MySQL. Skipped unless
// STOCKFORGE_TEST_DSN is set.
func TestManufacturingIntegration(t *testing.T) {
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
	ids := idgen.MustNew(988)
	now := clock.System{}
	if err := identity.Seed(ctx, db, ids, nil); err != nil {
		t.Fatalf("identity seed: %v", err)
	}

	mdSvc := masterdata.NewService(masterdata.NewStore(db, ids, now))
	posting := inventory.NewPostingService(db, ids, now)
	docSvc := purchasing.NewService(purchasing.NewStore(db, ids, now), mdSvc, posting, now)
	svc := NewService(NewStore(db, ids, now), mdSvc, docSvc, posting, now)

	actor := audit.Actor{TenantID: identity.TenantID, UserID: 1}
	caps := &authx.Capabilities{
		UserID: 1, TenantID: identity.TenantID, DisplayName: "系统管理员",
		Permissions: []string{
			"purchasing.purchase_receipt.view",
			"purchasing.purchase_receipt.create",
			"purchasing.purchase_receipt.edit",
			"purchasing.purchase_receipt.approve",
			PermWOView, PermBOMViewCost,
		},
	}
	suffix := strconv.FormatInt(time.Now().UnixNano()%1_000_000_000, 10)

	var (
		unitID, categoryID, warehouseID, supplierID int64
		productIDs                                  []int64
		docIDs                                      []int64
		workOrderIDs                                []int64
		bomID                                       int64
		extraBOMIDs                                 []int64
	)
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanupCancel()
		deleteProductionDoc := func(docID int64) {
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM inv_stock_ledger WHERE tenant_id = 1 AND document_id = ?`, docID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM inv_stock_posting WHERE tenant_id = 1 AND document_id = ?`, docID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM biz_document_line WHERE tenant_id = 1 AND document_id = ?`, docID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM biz_document WHERE tenant_id = 1 AND id = ?`, docID)
		}
		for _, woID := range workOrderIDs {
			var prodDocID sql.NullInt64
			for _, column := range []string{"issue_doc_id", "return_doc_id", "receipt_doc_id"} {
				_ = db.QueryRowContext(cleanupCtx, `SELECT `+column+` FROM mfg_work_order WHERE id = ?`, woID).Scan(&prodDocID)
				if prodDocID.Valid {
					deleteProductionDoc(prodDocID.Int64)
				}
			}
			// A work order can carry several production documents of one type
			// (for example repeated partial receipts), and only the latest id is
			// linked on the header, so clean every document sourced by it.
			docs, err := db.QueryContext(cleanupCtx, `
				SELECT id FROM biz_document
				WHERE tenant_id = 1 AND source_doc_id = ?
				  AND doc_type IN ('PRODUCTION_ISSUE', 'PRODUCTION_RETURN', 'PRODUCTION_RECEIPT')`, woID)
			if err == nil {
				var sourceDocIDs []int64
				for docs.Next() {
					var docID int64
					if docs.Scan(&docID) == nil {
						sourceDocIDs = append(sourceDocIDs, docID)
					}
				}
				_ = docs.Close()
				for _, docID := range sourceDocIDs {
					deleteProductionDoc(docID)
				}
			}
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM mfg_work_order_material WHERE work_order_id = ?`, woID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM mfg_work_order_operation WHERE work_order_id = ?`, woID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM mfg_work_order WHERE id = ?`, woID)
		}
		for _, id := range append([]int64{bomID}, extraBOMIDs...) {
			if id == 0 {
				continue
			}
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM mfg_bom_line WHERE bom_id = ?`, id)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM mfg_bom_operation WHERE bom_id = ?`, id)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM mfg_bom WHERE id = ?`, id)
		}
		for _, docID := range docIDs {
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM inv_stock_ledger WHERE tenant_id = 1 AND document_id = ?`, docID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM inv_stock_posting WHERE tenant_id = 1 AND document_id = ?`, docID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM biz_document_line WHERE tenant_id = 1 AND document_id = ?`, docID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM biz_document WHERE tenant_id = 1 AND id = ?`, docID)
		}
		for _, productID := range productIDs {
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM inv_stock_balance WHERE tenant_id = 1 AND product_id = ?`, productID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM md_unit_conversion WHERE tenant_id = 1 AND product_id = ?`, productID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM md_product_sku WHERE tenant_id = 1 AND product_id = ?`, productID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM md_product WHERE tenant_id = 1 AND id = ?`, productID)
		}
		if supplierID != 0 {
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM md_partner WHERE tenant_id = 1 AND id = ?`, supplierID)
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

	unit, err := mdSvc.CreateUnit(ctx, actor, "个"+suffix, 0)
	if err != nil {
		t.Fatalf("create unit: %v", err)
	}
	unitID = mustInt(t, unit.ID)
	category, err := mdSvc.CreateCategory(ctx, actor, "生产分类"+suffix, 0, 0)
	if err != nil {
		t.Fatalf("create category: %v", err)
	}
	categoryID = mustInt(t, category.ID)
	warehouse, err := mdSvc.CreateWarehouse(ctx, actor, masterdata.WarehouseInput{Code: "MW" + suffix, Name: "生产测试仓", IsDefault: boolPtr(true)})
	if err != nil {
		t.Fatalf("create warehouse: %v", err)
	}
	warehouseID = mustInt(t, warehouse.ID)
	supplier, err := mdSvc.CreatePartner(ctx, actor, masterdata.PartnerInput{
		Code: "MSUP" + suffix, Name: "生产供应商" + suffix, PartnerType: masterdata.PartnerSupplier,
	})
	if err != nil {
		t.Fatalf("create supplier: %v", err)
	}
	supplierID = mustInt(t, supplier.ID)
	enabled := true
	createProduct := func(code, name, productType, purchasePrice string) (int64, int64) {
		t.Helper()
		product, err := mdSvc.CreateProduct(ctx, actor, masterdata.ProductInput{
			Code: code + suffix, Name: name + suffix, CategoryID: categoryID,
			ProductType: productType, BaseUnitID: unitID, Enabled: &enabled,
			PurchasePrice: decOf(purchasePrice), RetailPrice: decOf("0"),
		})
		if err != nil {
			t.Fatalf("create product %s: %v", code, err)
		}
		id := mustInt(t, product.ID)
		productIDs = append(productIDs, id)
		return id, mustInt(t, product.DefaultSKUID)
	}
	finishedID, finishedSKU := createProduct("MFG", "组装成品", masterdata.ProductFinished, "0")
	component1ID, component1SKU := createProduct("C1", "金属片", masterdata.ProductRaw, "2")
	component2ID, component2SKU := createProduct("C2", "包装盒", masterdata.ProductRaw, "3")
	component3ID, _ := createProduct("C3", "缺料件", masterdata.ProductRaw, "0")

	receive := func(productID, skuID int64, qty, price string) {
		t.Helper()
		doc, err := docSvc.Create(ctx, identity.TenantID, caps, actor, purchasing.DocumentInput{
			DocType: purchasing.DocTypePurchaseReceipt, DocDate: time.Now().UTC(),
			PartnerID: supplierID, WarehouseID: warehouseID,
			Lines: []purchasing.LineInput{{
				ProductID: productID, SKUID: skuID, UnitID: unitID,
				Quantity: decOf(qty), UnitPrice: decOf(price),
			}},
		})
		if err != nil {
			t.Fatalf("create receipt: %v", err)
		}
		docIDs = append(docIDs, mustInt(t, doc.ID))
		if _, err := docSvc.Submit(ctx, identity.TenantID, caps, actor, mustInt(t, doc.ID)); err != nil {
			t.Fatalf("submit receipt: %v", err)
		}
		if _, err := docSvc.Approve(ctx, identity.TenantID, caps, actor, mustInt(t, doc.ID)); err != nil {
			t.Fatalf("approve receipt: %v", err)
		}
	}
	receive(component1ID, component1SKU, "100", "2")
	receive(component2ID, component2SKU, "100", "3")

	bom, err := svc.CreateBOM(ctx, actor, BOMInput{
		ProductID: finishedID, Version: "V1", Name: "组装 BOM", BaseQty: decOf("1"),
		Lines: []BOMLineInput{
			{ProductID: component1ID, QtyPer: decOf("1"), ScrapRate: decOf("0.1")},
			{ProductID: component2ID, QtyPer: decOf("2")},
			{ProductID: component3ID, QtyPer: decOf("1")},
		},
		Operations: []BOMOperationInput{
			{SeqNo: 10, OperationType: OpTypeAssembly, Name: "组装", CostMode: CostModeTime, RunMinutes: decOf("2"), CostRate: decOf("0.5")},
			{SeqNo: 20, OperationType: OpTypeLaser, Name: "激光", CostMode: CostModeTime, RunMinutes: decOf("1"), CostRate: decOf("2")},
		},
	})
	if err != nil {
		t.Fatalf("create BOM: %v", err)
	}
	bomID = mustInt(t, bom.ID)
	activated, err := svc.ActivateBOM(ctx, actor, bomID, bom.VersionNo)
	if err != nil {
		t.Fatalf("activate BOM: %v", err)
	}
	if activated.Status != BOMStatusActive {
		t.Fatalf("BOM status = %s", activated.Status)
	}
	replacement, err := svc.CreateBOM(ctx, actor, BOMInput{
		ProductID: finishedID, Version: "VA", Name: "替换生效 BOM", BaseQty: decOf("1"),
		Status: BOMStatusActive,
		Lines:  []BOMLineInput{{ProductID: component1ID, QtyPer: decOf("1")}},
	})
	if err != nil {
		t.Fatalf("create replacement active BOM: %v", err)
	}
	extraBOMIDs = append(extraBOMIDs, mustInt(t, replacement.ID))
	oldBOM, err := svc.GetBOM(ctx, identity.TenantID, bomID)
	if err != nil || oldBOM.Status == BOMStatusActive {
		t.Fatalf("old BOM should be inactive, status=%s err=%v", oldBOM.Status, err)
	}
	if _, err := svc.ActivateBOM(ctx, actor, bomID, 0); err != nil {
		t.Fatalf("reactivate original BOM: %v", err)
	}

	cost, err := svc.SimulateCost(ctx, identity.TenantID, bomID, CostSimulationInput{Quantity: 10})
	if err != nil {
		t.Fatalf("simulate cost: %v", err)
	}
	if cost.MaterialCost != "82.0000" || cost.OperationCost != "30.0000" || cost.UnitCost != "11.200000" {
		t.Fatalf("cost simulation = %+v", cost)
	}
	usage, err := svc.ReverseUsage(ctx, identity.TenantID, component1ID)
	if err != nil || len(usage) != 1 {
		t.Fatalf("reverse usage = %v, err=%v", usage, err)
	}

	order, err := svc.CreateWorkOrder(ctx, actor, caps, WorkOrderInput{
		ProductID: finishedID, WarehouseID: warehouseID, PlannedQty: decOf("10"),
		CustomFields: map[string]any{"laser_text": "M3 测试"},
	})
	if err != nil {
		t.Fatalf("create work order: %v", err)
	}
	woID := mustInt(t, order.ID)
	workOrderIDs = append(workOrderIDs, woID)
	if len(order.Materials) != 3 || len(order.Operations) != 2 {
		t.Fatalf("snapshot = %d materials / %d operations", len(order.Materials), len(order.Operations))
	}
	if order.Materials[0].RequiredQty != "11.000000" || order.Materials[1].RequiredQty != "20.000000" {
		t.Fatalf("material requirements = %s / %s", order.Materials[0].RequiredQty, order.Materials[1].RequiredQty)
	}
	maskedCaps := &authx.Capabilities{
		UserID: 3, TenantID: identity.TenantID, DisplayName: "仓库领料员",
		Permissions: []string{PermWOView},
	}
	masked, err := svc.GetWorkOrder(ctx, identity.TenantID, maskedCaps, woID)
	if err != nil {
		t.Fatalf("get masked work order: %v", err)
	}
	if masked.Cost.TotalCost != "***" || masked.Cost.UnitCost != "***" ||
		masked.Materials[0].IssuedAmount != "***" || masked.Operations[0].CostRate != "***" {
		t.Fatalf("work order cost not masked: %+v", masked.Cost)
	}
	if _, err := svc.ReleaseWorkOrder(ctx, identity.TenantID, caps, woID); err != nil {
		t.Fatalf("release: %v", err)
	}
	if _, err := svc.IssueMaterials(ctx, actor, caps, woID, MaterialMovementInput{
		WarehouseID: warehouseID,
		Lines: []IssueLineInput{
			{MaterialID: mustInt(t, order.Materials[0].ID), Quantity: decOf("11")},
			{MaterialID: mustInt(t, order.Materials[1].ID), Quantity: decOf("20")},
		},
	}); err != nil {
		t.Fatalf("issue materials: %v", err)
	}
	if _, err := svc.ReportOperation(ctx, actor, caps, woID, ReportInput{
		OperationID: mustInt(t, order.Operations[0].ID), GoodQty: decOf("10"),
	}); err != nil {
		t.Fatalf("report assembly: %v", err)
	}
	if _, err := svc.ReportOperation(ctx, actor, caps, woID, ReportInput{
		OperationID: mustInt(t, order.Operations[1].ID), GoodQty: decOf("10"),
	}); err != nil {
		t.Fatalf("report laser: %v", err)
	}
	completed, err := svc.CompleteWorkOrder(ctx, actor, caps, woID, CompletionInput{
		Quantity: decOf("10"), WarehouseID: warehouseID,
	})
	if err != nil {
		t.Fatalf("complete: %v", err)
	}
	if completed.Status != WOStatusCompleted {
		t.Fatalf("work order status = %s", completed.Status)
	}
	if completed.Cost.TotalCost != "112.0000" || completed.Cost.UnitCost != "11.200000" {
		t.Fatalf("work order cost = %+v", completed.Cost)
	}

	var finishedQty, finishedAvg string
	if err := db.QueryRowContext(ctx, `
		SELECT quantity, avg_cost FROM inv_stock_balance
		WHERE tenant_id = 1 AND product_id = ? AND sku_id = ? AND warehouse_id = ?`,
		finishedID, finishedSKU, warehouseID).Scan(&finishedQty, &finishedAvg); err != nil {
		t.Fatalf("read finished stock: %v", err)
	}
	finishedQtyValue, _ := decimal.NewFromString(finishedQty)
	finishedAvgValue, _ := decimal.NewFromString(finishedAvg)
	if !finishedQtyValue.Equal(decOf("10")) || !finishedAvgValue.Equal(decOf("11.2")) {
		t.Fatalf("finished stock = %s @ %s", finishedQty, finishedAvg)
	}

	// Partial completion with a cost change between receipts. Reporting a
	// later operation first must be rejected, and the final receipt must
	// absorb the remainder so receipt ledger amounts sum to the final total.
	batch, err := svc.CreateWorkOrder(ctx, actor, caps, WorkOrderInput{
		ProductID: finishedID, WarehouseID: warehouseID, PlannedQty: decOf("10"),
		CustomFields: map[string]any{"laser_text": "分批完工"},
	})
	if err != nil {
		t.Fatalf("create batch work order: %v", err)
	}
	batchID := mustInt(t, batch.ID)
	workOrderIDs = append(workOrderIDs, batchID)
	if _, err := svc.ReleaseWorkOrder(ctx, identity.TenantID, caps, batchID); err != nil {
		t.Fatalf("release batch work order: %v", err)
	}
	if _, err := svc.ReportOperation(ctx, actor, caps, batchID, ReportInput{
		OperationID: mustInt(t, batch.Operations[1].ID), GoodQty: decOf("4"),
	}); err == nil {
		t.Fatalf("reporting a later operation before its predecessor is DONE should fail")
	}
	if _, err := svc.IssueMaterials(ctx, actor, caps, batchID, MaterialMovementInput{
		WarehouseID: warehouseID,
		Lines: []IssueLineInput{
			{MaterialID: mustInt(t, batch.Materials[0].ID), Quantity: decOf("11")},
			{MaterialID: mustInt(t, batch.Materials[1].ID), Quantity: decOf("20")},
		},
	}); err != nil {
		t.Fatalf("issue batch materials: %v", err)
	}
	if _, err := svc.ReportOperation(ctx, actor, caps, batchID, ReportInput{
		OperationID: mustInt(t, batch.Operations[0].ID), GoodQty: decOf("10"),
	}); err != nil {
		t.Fatalf("report batch assembly: %v", err)
	}
	if _, err := svc.ReportOperation(ctx, actor, caps, batchID, ReportInput{
		OperationID: mustInt(t, batch.Operations[1].ID), GoodQty: decOf("4"),
	}); err != nil {
		t.Fatalf("report batch laser first batch: %v", err)
	}
	if _, err := svc.CompleteWorkOrder(ctx, actor, caps, batchID, CompletionInput{
		Quantity: decOf("4"), WarehouseID: warehouseID,
	}); err != nil {
		t.Fatalf("first batch completion: %v", err)
	}
	// More operation cost lands after the first receipt.
	if _, err := svc.ReportOperation(ctx, actor, caps, batchID, ReportInput{
		OperationID: mustInt(t, batch.Operations[1].ID), GoodQty: decOf("6"),
	}); err != nil {
		t.Fatalf("report batch laser second batch: %v", err)
	}
	batchDone, err := svc.CompleteWorkOrder(ctx, actor, caps, batchID, CompletionInput{
		Quantity: decOf("6"), WarehouseID: warehouseID,
	})
	if err != nil {
		t.Fatalf("second batch completion: %v", err)
	}
	if batchDone.Status != WOStatusCompleted {
		t.Fatalf("batch work order status = %s", batchDone.Status)
	}
	if batchDone.Cost.TotalCost != "112.0000" {
		t.Fatalf("batch total cost = %s, want 112.0000", batchDone.Cost.TotalCost)
	}
	var receiptSum, receiptCount string
	if err := db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(l.amount), 0), COUNT(*)
		FROM inv_stock_ledger l
		JOIN biz_document d ON d.id = l.document_id AND d.tenant_id = l.tenant_id
		WHERE l.tenant_id = 1 AND d.source_doc_id = ? AND d.doc_type = 'PRODUCTION_RECEIPT'`,
		batchID).Scan(&receiptSum, &receiptCount); err != nil {
		t.Fatalf("read receipt ledger amounts: %v", err)
	}
	if receiptCount != "2" {
		t.Fatalf("receipt ledger rows = %s, want 2", receiptCount)
	}
	receiptSumValue, _ := decimal.NewFromString(receiptSum)
	finalTotal := decOf(batchDone.Cost.TotalCost)
	if receiptSumValue.Sub(finalTotal).Abs().GreaterThan(decOf("0.0001")) {
		t.Fatalf("receipt ledger sum = %s, final total = %s", receiptSum, batchDone.Cost.TotalCost)
	}
	var costPosted string
	if err := db.QueryRowContext(ctx, `SELECT cost_posted FROM mfg_work_order WHERE id = ?`, batchID).Scan(&costPosted); err != nil {
		t.Fatalf("read cost_posted: %v", err)
	}
	postedValue, _ := decimal.NewFromString(costPosted)
	if !postedValue.Equal(receiptSumValue) || !postedValue.Equal(finalTotal) {
		t.Fatalf("cost_posted = %s, ledger sum = %s, final total = %s", costPosted, receiptSum, batchDone.Cost.TotalCost)
	}

	second, err := svc.CreateWorkOrder(ctx, actor, caps, WorkOrderInput{
		ProductID: finishedID, WarehouseID: warehouseID, PlannedQty: decOf("5"),
		CustomFields: map[string]any{"laser_text": "缺料"},
	})
	if err != nil {
		t.Fatalf("create second work order: %v", err)
	}
	secondID := mustInt(t, second.ID)
	workOrderIDs = append(workOrderIDs, secondID)
	if _, err := svc.ReleaseWorkOrder(ctx, identity.TenantID, caps, secondID); err != nil {
		t.Fatalf("release second: %v", err)
	}
	// Production documents are visible through the read-only document center.
	documents, docTotal, err := svc.ListProductionDocuments(ctx, identity.TenantID, caps,
		ProductionDocFilter{DocType: DocTypeProductionIssue}, httpx.Pagination{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("list production documents: %v", err)
	}
	if docTotal < 1 || len(documents) < 1 {
		t.Fatalf("production document list = %d/%d", len(documents), docTotal)
	}
	if documents[0].DocType != DocTypeProductionIssue || documents[0].TotalQty == "" {
		t.Fatalf("production document row = %+v", documents[0])
	}
	// Multi-level explosion: build a semi-finished BOM, then a finished BOM
	// that consumes the semi product, and verify leaf aggregation.
	semiID, _ := createProduct("MSEMI", "半成品组件", masterdata.ProductSemi, "0")
	semiBOM, err := svc.CreateBOM(ctx, actor, BOMInput{
		ProductID: semiID, Version: "V1", Name: "半成品 BOM", BaseQty: decOf("1"),
		Lines: []BOMLineInput{
			{ProductID: component1ID, QtyPer: decOf("2")},
			{ProductID: component2ID, QtyPer: decOf("1")},
		},
	})
	if err != nil {
		t.Fatalf("create semi BOM: %v", err)
	}
	extraBOMIDs = append(extraBOMIDs, mustInt(t, semiBOM.ID))
	if _, err := svc.ActivateBOM(ctx, actor, mustInt(t, semiBOM.ID), semiBOM.VersionNo); err != nil {
		t.Fatalf("activate semi BOM: %v", err)
	}
	topBOM, err := svc.CreateBOM(ctx, actor, BOMInput{
		ProductID: finishedID, Version: "V2", Name: "多级 BOM", BaseQty: decOf("1"),
		Lines: []BOMLineInput{{ProductID: semiID, QtyPer: decOf("3")}},
	})
	if err != nil {
		t.Fatalf("create top BOM: %v", err)
	}
	extraBOMIDs = append(extraBOMIDs, mustInt(t, topBOM.ID))
	if _, err := svc.ActivateBOM(ctx, actor, mustInt(t, topBOM.ID), topBOM.VersionNo); err != nil {
		t.Fatalf("activate top BOM: %v", err)
	}
	explosion, err := svc.ExplodeBOM(ctx, identity.TenantID, capsWithCost(), mustInt(t, topBOM.ID), 10, 5)
	if err != nil {
		t.Fatalf("explode BOM: %v", err)
	}
	if len(explosion.Tree) != 3 {
		t.Fatalf("explosion tree nodes = %d, want 3", len(explosion.Tree))
	}
	required := map[string]string{}
	for _, row := range explosion.Requirements {
		required[row.ProductCode] = row.RequiredQty
	}
	code1 := "C1" + suffix
	code2 := "C2" + suffix
	if required[code1] != "60.000000" || required[code2] != "30.000000" {
		t.Fatalf("explosion requirements = %+v", required)
	}
	if explosion.TotalMaterialCost == nil {
		t.Fatalf("explosion cost missing with bom.view_cost")
	}

	restricted := &authx.Capabilities{
		UserID: 2, TenantID: identity.TenantID, DisplayName: "受限仓库",
		Permissions: []string{PermWOView},
		DataScopes: map[string]authx.DataScope{
			"manufacturing.work_order": {Type: "CUSTOM", WarehouseIDs: []string{"999"}},
		},
	}
	restrictedList, err := svc.ListWorkOrders(ctx, identity.TenantID, restricted, WorkOrderListFilter{})
	if err != nil || len(restrictedList) != 0 {
		t.Fatalf("restricted work order list = %d, err=%v", len(restrictedList), err)
	}
	if _, err := svc.GetWorkOrder(ctx, identity.TenantID, restricted, secondID); err == nil {
		t.Fatalf("restricted work order get should be hidden")
	}
	secondDetail, err := svc.GetWorkOrder(ctx, identity.TenantID, caps, secondID)
	if err != nil {
		t.Fatalf("get second work order: %v", err)
	}
	_, err = svc.IssueMaterials(ctx, actor, restricted, secondID, MaterialMovementInput{
		WarehouseID: warehouseID,
		Lines: []IssueLineInput{{
			MaterialID: mustInt(t, secondDetail.Materials[0].ID), Quantity: decOf("0.1"),
		}},
	})
	if err == nil {
		t.Fatalf("restricted issue to out-of-scope warehouse should fail")
	}
	restrictedDocs, restrictedTotal, err := svc.ListProductionDocuments(ctx, identity.TenantID, restricted,
		ProductionDocFilter{}, httpx.Pagination{Page: 1, PageSize: 20})
	if err != nil || restrictedTotal != 0 || len(restrictedDocs) != 0 {
		t.Fatalf("restricted production documents = %d/%d, err=%v", len(restrictedDocs), restrictedTotal, err)
	}
	if _, err := svc.ReportOperation(ctx, actor, restricted, secondID, ReportInput{
		OperationID: mustInt(t, secondDetail.Operations[0].ID), GoodQty: decOf("0.1"),
	}); err == nil {
		t.Fatalf("restricted report on out-of-scope work order should fail")
	}

	shortage, err := svc.ShortageReport(ctx, identity.TenantID, nil)
	if err != nil {
		t.Fatalf("shortage: %v", err)
	}
	found := false
	for _, row := range shortage {
		qty, err := decimal.NewFromString(row.ShortageQty)
		if err != nil || !qty.IsPositive() {
			t.Fatalf("shortage row %+v has non-positive shortage %q", row, row.ShortageQty)
		}
		if row.ProductID == idString(component3ID) && row.ShortageQty == "5.000000" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected C3 shortage 5.000000, got %+v", shortage)
	}
}

func mustInt(t *testing.T, raw string) int64 {
	t.Helper()
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		t.Fatalf("parse id %q: %v", raw, err)
	}
	return value
}

func boolPtr(value bool) *bool { return &value }

func capsWithCost() *authx.Capabilities {
	return &authx.Capabilities{
		UserID: 1, TenantID: identity.TenantID, DisplayName: "成本用户",
		Permissions: []string{PermBOMViewCost},
	}
}
