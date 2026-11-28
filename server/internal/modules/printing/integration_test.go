package printing

import (
	"context"
	"database/sql"
	"encoding/base64"
	"os"
	"path/filepath"
	"strconv"
	"strings"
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
	"stockforge/server/internal/modules/inventory"
	"stockforge/server/internal/modules/manufacturing"
	"stockforge/server/internal/modules/masterdata"
	"stockforge/server/internal/modules/purchasing"
)

// TestPrintPipelineIntegration exercises template seeding, document rendering,
// the PDF cache and the print log against real MySQL + Chrome. It is skipped
// unless STOCKFORGE_TEST_DSN is set. Set STOCKFORGE_M2C_PDF_DIR to also write
// the three sample PDFs used by the M2-C report.
func TestPrintPipelineIntegration(t *testing.T) {
	dsn := os.Getenv("STOCKFORGE_TEST_DSN")
	if dsn == "" {
		t.Skip("STOCKFORGE_TEST_DSN is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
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
	if err := identity.Seed(ctx, db, ids, nil); err != nil {
		t.Fatalf("identity seed: %v", err)
	}
	if err := Seed(ctx, db, ids, nil); err != nil {
		t.Fatalf("printing seed: %v", err)
	}

	renderer := NewChromeRenderer(RendererConfig{
		BrowserPath: os.Getenv("STOCKFORGE_PRINT_BROWSER_PATH"),
		CacheDir:    t.TempDir(),
		Timeout:     60 * time.Second,
		Enabled:     true,
	}, nil)
	if !renderer.Available() {
		t.Skip("Chrome/Edge is unavailable; set STOCKFORGE_PRINT_BROWSER_PATH to run the PDF integration test")
	}

	mdSvc := masterdata.NewService(masterdata.NewStore(db, ids, now))
	posting := inventory.NewPostingService(db, ids, now)
	docSvc := purchasing.NewService(purchasing.NewStore(db, ids, now), mdSvc, posting, now)
	printStore := NewStore(db, ids, now)
	printSvc := NewService(printStore, docSvc, mdSvc, renderer, now, nil)

	actor := audit.Actor{TenantID: identity.TenantID, UserID: 1}
	adminCaps := &authx.Capabilities{
		UserID: 1, TenantID: identity.TenantID, DisplayName: "系统管理员",
		Permissions: []string{
			"purchasing.purchase_receipt.view",
			"sales.sales_order.view",
			"sales.sales_delivery.view",
			"printing.template.view", "printing.print.execute",
			"manufacturing.work_order.view",
		},
	}
	suffix := strconv.FormatInt(time.Now().UnixNano()%1_000_000_000, 10)

	var (
		unitID, categoryID, warehouseID, supplierID, customerID, productID int64
	)
	docIDs := map[int64]struct{}{}
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanupCancel()
		for docID := range docIDs {
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM doc_print_log WHERE tenant_id = 1 AND doc_id = ?`, docID)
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

	unit, err := mdSvc.CreateUnit(ctx, actor, "个"+suffix, 0)
	if err != nil {
		t.Fatalf("create unit: %v", err)
	}
	unitID = mustInt(t, unit.ID)
	category, err := mdSvc.CreateCategory(ctx, actor, "打印分类"+suffix, 0, 0)
	if err != nil {
		t.Fatalf("create category: %v", err)
	}
	categoryID = mustInt(t, category.ID)
	warehouse, err := mdSvc.CreateWarehouse(ctx, actor, masterdata.WarehouseInput{Code: "PW" + suffix, Name: "打印测试仓", IsDefault: boolPtr(true)})
	if err != nil {
		t.Fatalf("create warehouse: %v", err)
	}
	warehouseID = mustInt(t, warehouse.ID)
	supplier, err := mdSvc.CreatePartner(ctx, actor, masterdata.PartnerInput{
		Code: "PSUP" + suffix, Name: "打印供应商" + suffix, PartnerType: masterdata.PartnerSupplier,
		Contact: "李四", Phone: "13800000000", Address: "供应商地址",
	})
	if err != nil {
		t.Fatalf("create supplier: %v", err)
	}
	supplierID = mustInt(t, supplier.ID)
	customer, err := mdSvc.CreatePartner(ctx, actor, masterdata.PartnerInput{
		Code: "PCUS" + suffix, Name: "打印客户" + suffix, PartnerType: masterdata.PartnerCustomer,
		Contact: "王五", Phone: "13900000000", Address: "客户地址",
	})
	if err != nil {
		t.Fatalf("create customer: %v", err)
	}
	customerID = mustInt(t, customer.ID)
	enabled := true
	product, err := mdSvc.CreateProduct(ctx, actor, masterdata.ProductInput{
		Code: "PP" + suffix, Name: "金属书签" + suffix, CategoryID: categoryID,
		ProductType: masterdata.ProductFinished, BaseUnitID: unitID, Enabled: &enabled,
		Spec: "标准款 80×30mm", PurchasePrice: decOf("10"), RetailPrice: decOf("15"),
	})
	if err != nil {
		t.Fatalf("create product: %v", err)
	}
	productID = mustInt(t, product.ID)
	skuID := mustInt(t, product.DefaultSKUID)
	today := time.Now().UTC()

	create := func(in purchasing.DocumentInput) *purchasing.DocumentDTO {
		t.Helper()
		dto, err := docSvc.Create(ctx, identity.TenantID, adminCaps, actor, in)
		if err != nil {
			t.Fatalf("create %s: %v", in.DocType, err)
		}
		docIDs[mustInt(t, dto.ID)] = struct{}{}
		return dto
	}
	approve := func(dto *purchasing.DocumentDTO) *purchasing.DocumentDTO {
		t.Helper()
		id := mustInt(t, dto.ID)
		if _, err := docSvc.Submit(ctx, identity.TenantID, adminCaps, actor, id); err != nil {
			t.Fatalf("submit %s: %v", dto.DocType, err)
		}
		out, err := docSvc.Approve(ctx, identity.TenantID, adminCaps, actor, id)
		if err != nil {
			t.Fatalf("approve %s: %v", dto.DocType, err)
		}
		return out
	}

	// Purchase receipt establishes stock and is one of the sample documents.
	receipt := approve(create(purchasing.DocumentInput{
		DocType: purchasing.DocTypePurchaseReceipt, DocDate: today, PartnerID: supplierID, WarehouseID: warehouseID,
		Remark: "M2-C 打印样例：采购入库",
		Lines: []purchasing.LineInput{{
			ProductID: productID, SKUID: skuID, UnitID: unitID, Quantity: decOf("10"), UnitPrice: decOf("12.5"),
		}},
	}))
	order := approve(create(purchasing.DocumentInput{
		DocType: purchasing.DocTypeSalesOrder, DocDate: today, PartnerID: customerID, WarehouseID: warehouseID,
		Remark: "M2-C 打印样例：销售订单",
		Lines: []purchasing.LineInput{{
			ProductID: productID, SKUID: skuID, UnitID: unitID, Quantity: decOf("10"), UnitPrice: decOf("15"),
		}},
	}))
	delivery := approve(create(purchasing.DocumentInput{
		DocType: purchasing.DocTypeSalesDelivery, DocDate: today, PartnerID: customerID, WarehouseID: warehouseID,
		SourceDocID: mustInt(t, order.ID), Remark: "M2-C 打印样例：送货单",
		Lines: []purchasing.LineInput{{
			ProductID: productID, SKUID: skuID, UnitID: unitID, Quantity: decOf("4"),
			UnitPrice: decOf("15"), SourceLineID: mustInt(t, order.Lines[0].ID),
		}},
	}))
	delivery2 := approve(create(purchasing.DocumentInput{
		DocType: purchasing.DocTypeSalesDelivery, DocDate: today, PartnerID: customerID, WarehouseID: warehouseID,
		SourceDocID: mustInt(t, order.ID), Remark: "M3 批量打印样例：送货单 2",
		Lines: []purchasing.LineInput{{
			ProductID: productID, SKUID: skuID, UnitID: unitID, Quantity: decOf("3"),
			UnitPrice: decOf("15"), SourceLineID: mustInt(t, order.Lines[0].ID),
		}},
	}))

	render := func(caps *authx.Capabilities, doc *purchasing.DocumentDTO, templateID string) *RenderDTO {
		t.Helper()
		out, err := printSvc.Render(ctx, identity.TenantID, caps, actor, RenderInput{
			DocType: doc.DocType, DocID: doc.ID, TemplateID: templateID,
			Copies: 1, Device: "go-test",
		})
		if err != nil {
			t.Fatalf("render %s: %v", doc.DocType, err)
		}
		return out
	}

	adminOrder := render(adminCaps, order, "")
	adminDelivery := render(adminCaps, delivery, "")
	adminReceipt := render(adminCaps, receipt, "")
	for name, dto := range map[string]*RenderDTO{
		"sales order": adminOrder, "delivery": adminDelivery, "purchase receipt": adminReceipt,
	} {
		data, err := base64.StdEncoding.DecodeString(dto.PDFBase64)
		if err != nil {
			t.Fatalf("decode %s pdf: %v", name, err)
		}
		if !strings.HasPrefix(string(data), "%PDF") {
			t.Fatalf("%s PDF does not start with %%PDF", name)
		}
		if len(data) <= 10*1024 {
			t.Fatalf("%s PDF is only %d bytes, want > 10KB", name, len(data))
		}
		if dto.SHA256 == "" || dto.SizeBytes != int64(len(data)) {
			t.Fatalf("%s pdf metadata mismatch: %+v", name, dto)
		}
		wantPages, err := pdfPageCount(data)
		if err != nil {
			t.Fatalf("count %s PDF pages: %v", name, err)
		}
		if dto.PageCount == nil {
			t.Fatalf("%s page_count is nil", name)
		}
		if *dto.PageCount != wantPages {
			t.Fatalf("%s page_count = %d, want %d", name, *dto.PageCount, wantPages)
		}
	}
	// Second identical render is a cache hit but still logs the print attempt.
	again := render(adminCaps, delivery, "")
	if !again.Cached || again.SHA256 != adminDelivery.SHA256 {
		t.Fatalf("second render was not a cache hit: cached=%v", again.Cached)
	}
	// Cached PDFs must also carry a real page count.
	if again.PageCount == nil || adminDelivery.PageCount == nil || *again.PageCount != *adminDelivery.PageCount {
		t.Fatalf("cached page_count mismatch: cached=%v fresh=%v", again.PageCount, adminDelivery.PageCount)
	}
	var loggedPages sql.NullInt64
	if err := db.QueryRowContext(ctx, `
		SELECT page_count FROM doc_print_log
		WHERE tenant_id = 1 AND doc_id = ? AND result = 'SUCCESS'
		ORDER BY created_at DESC, id DESC LIMIT 1`, mustInt(t, delivery.ID)).Scan(&loggedPages); err != nil {
		t.Fatalf("load logged page_count: %v", err)
	}
	if !loggedPages.Valid || int(loggedPages.Int64) != *adminDelivery.PageCount {
		t.Fatalf("doc_print_log.page_count = %v, want %d", loggedPages, *adminDelivery.PageCount)
	}

	logCount := func(docID int64) int {
		t.Helper()
		var n int
		if err := db.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM doc_print_log
			WHERE tenant_id = 1 AND doc_id = ? AND result = 'SUCCESS'`, docID).Scan(&n); err != nil {
			t.Fatalf("count print logs: %v", err)
		}
		return n
	}
	if n := logCount(mustInt(t, order.ID)); n != 1 {
		t.Fatalf("sales order log rows = %d, want 1", n)
	}
	if n := logCount(mustInt(t, delivery.ID)); n != 2 {
		t.Fatalf("delivery log rows = %d, want 2 (initial + cache hit)", n)
	}
	if n := logCount(mustInt(t, receipt.ID)); n != 1 {
		t.Fatalf("receipt log rows = %d, want 1", n)
	}

	// Warehouse role: prices are masked in HTML and in the PDF generated from
	// that HTML, and its PDF differs from the administrator's PDF.
	warehouseCaps := &authx.Capabilities{
		UserID: 2, TenantID: identity.TenantID, DisplayName: "仓库管理员",
		Permissions: []string{
			"purchasing.purchase_receipt.view", "sales.sales_delivery.view",
			"printing.template.view", "printing.print.execute",
			"manufacturing.work_order.view",
		},
		FieldPolicies: map[string]map[string]string{
			"sales.sales_delivery":        maskedPolicyFields(),
			"purchasing.purchase_receipt": maskedPolicyFields(),
		},
	}
	deliveryTemplate, err := printStore.GetTemplateByCode(ctx, identity.TenantID, BuiltinSalesDeliveryCode)
	if err != nil {
		t.Fatalf("load delivery template: %v", err)
	}
	receiptTemplate, err := printStore.GetTemplateByCode(ctx, identity.TenantID, BuiltinPurchaseReceiptCode)
	if err != nil {
		t.Fatalf("load receipt template: %v", err)
	}
	deliveryPreview, err := printSvc.Preview(ctx, identity.TenantID, warehouseCaps, deliveryTemplate.ID, mustInt(t, delivery.ID), "html")
	if err != nil {
		t.Fatalf("warehouse delivery preview: %v", err)
	}
	if deliveryPreview.HTML == nil {
		t.Fatal("preview did not return HTML")
	}
	assertNoPrices(t, "delivery HTML", *deliveryPreview.HTML, []string{"15.00", "60.00", "15.000000", "60.0000", "陆拾元"})
	if !strings.Contains(*deliveryPreview.HTML, MaskedText) {
		t.Fatal("warehouse delivery HTML should contain the mask placeholder")
	}
	receiptPreview, err := printSvc.Preview(ctx, identity.TenantID, warehouseCaps, receiptTemplate.ID, mustInt(t, receipt.ID), "html")
	if err != nil {
		t.Fatalf("warehouse receipt preview: %v", err)
	}
	assertNoPrices(t, "receipt HTML", *receiptPreview.HTML, []string{"12.50", "125.00", "12.500000", "125.0000", "壹佰贰拾伍元"})

	whDelivery := render(warehouseCaps, delivery, idString(deliveryTemplate.ID))
	whReceipt := render(warehouseCaps, receipt, idString(receiptTemplate.ID))
	if whDelivery.SHA256 == adminDelivery.SHA256 {
		t.Fatal("warehouse PDF must not reuse the administrator's cached PDF")
	}
	if whDelivery.PDFBase64 == "" || whReceipt.PDFBase64 == "" {
		t.Fatal("warehouse PDFs are missing")
	}
	if n := logCount(mustInt(t, delivery.ID)); n != 3 {
		t.Fatalf("delivery log rows after warehouse render = %d, want 3", n)
	}

	batch, err := printSvc.RenderBatch(ctx, identity.TenantID, adminCaps, actor, BatchRenderInput{
		DocType: purchasing.DocTypeSalesDelivery,
		DocIDs:  []string{delivery.ID, delivery2.ID}, Device: "go-test",
	})
	if err != nil {
		t.Fatalf("batch render deliveries: %v", err)
	}
	if batch.DocCount != 2 {
		t.Fatalf("batch doc count = %d", batch.DocCount)
	}
	batchData, err := base64.StdEncoding.DecodeString(batch.PDFBase64)
	if err != nil {
		t.Fatalf("decode batch PDF: %v", err)
	}
	if !strings.HasPrefix(string(batchData), "%PDF") || len(batchData) < 20*1024 {
		t.Fatalf("batch PDF invalid: %d bytes", len(batchData))
	}
	if batch.SizeBytes != int64(len(batchData)) || batch.SHA256 == "" {
		t.Fatalf("batch metadata mismatch: %+v", batch)
	}
	wantBatchPages, err := pdfPageCount(batchData)
	if err != nil {
		t.Fatalf("count batch PDF pages: %v", err)
	}
	if batch.PageCount == nil || *batch.PageCount != wantBatchPages {
		t.Fatalf("batch page_count = %v, want %d", batch.PageCount, wantBatchPages)
	}

	// Copies duplicate each selected document's stream while merging.
	if adminDelivery.PageCount == nil {
		t.Fatal("delivery page count missing")
	}
	perCopyPages := *adminDelivery.PageCount
	copiedBatch, err := printSvc.RenderBatch(ctx, identity.TenantID, adminCaps, actor, BatchRenderInput{
		DocType: purchasing.DocTypeSalesDelivery,
		DocIDs:  []string{delivery.ID}, Copies: 2, Device: "go-test",
	})
	if err != nil {
		t.Fatalf("batch render with copies: %v", err)
	}
	if copiedBatch.DocCount != 1 || copiedBatch.Copies != 2 {
		t.Fatalf("copied batch metadata: %+v", copiedBatch)
	}
	if copiedBatch.PageCount == nil || *copiedBatch.PageCount != perCopyPages*2 {
		t.Fatalf("copied batch page_count = %v, want %d", copiedBatch.PageCount, perCopyPages*2)
	}
	if !strings.Contains(copiedBatch.FileName, "2份") {
		t.Fatalf("copied batch file name %q should reflect 2 copies", copiedBatch.FileName)
	}

	// Template and binding CRUD must append sys_audit_log rows. The created
	// template is soft-deleted and then hard-deleted during cleanup.
	auditModel := deliveryTemplate.Model
	auditTemplate, err := printSvc.CreateTemplate(ctx, actor, TemplateInput{
		Code: "AUDIT_TPL_" + suffix, Name: "审计模板" + suffix,
		DocType: purchasing.DocTypeSalesDelivery, Status: StatusActive, Model: &auditModel,
	})
	if err != nil {
		t.Fatalf("create audit template: %v", err)
	}
	auditTemplateID := mustInt(t, auditTemplate.ID)
	if _, err := printSvc.UpdateTemplate(ctx, actor, auditTemplateID, TemplateUpdate{
		Name: "审计模板-改" + suffix, ChangeNote: "audit test",
	}); err != nil {
		t.Fatalf("update audit template: %v", err)
	}
	auditBinding, err := printSvc.CreateBinding(ctx, actor, BindingInput{
		TemplateID: auditTemplate.ID, DocType: purchasing.DocTypeSalesDelivery, Priority: 50,
	})
	if err != nil {
		t.Fatalf("create audit binding: %v", err)
	}
	auditBindingID := mustInt(t, auditBinding.ID)
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cleanupCancel()
		_, _ = db.ExecContext(cleanupCtx, `DELETE FROM doc_template_binding WHERE tenant_id = 1 AND template_id = ?`, auditTemplateID)
		_, _ = db.ExecContext(cleanupCtx, `DELETE FROM doc_template_version WHERE tenant_id = 1 AND template_id = ?`, auditTemplateID)
		_, _ = db.ExecContext(cleanupCtx, `DELETE FROM doc_template WHERE tenant_id = 1 AND id = ?`, auditTemplateID)
		_, _ = db.ExecContext(cleanupCtx, `
			DELETE FROM sys_audit_log
			WHERE tenant_id = 1
			  AND ((entity_type = 'doc_template' AND entity_id = ?)
			       OR (entity_type = 'doc_template_binding' AND entity_id = ?))`, auditTemplateID, auditBindingID)
	}()
	if _, err := printSvc.UpdateBinding(ctx, actor, auditBindingID, BindingInput{
		TemplateID: auditTemplate.ID, DocType: purchasing.DocTypeSalesDelivery, Priority: 60,
	}); err != nil {
		t.Fatalf("update audit binding: %v", err)
	}
	if err := printSvc.DeleteBindingAs(ctx, actor, identity.TenantID, auditBindingID); err != nil {
		t.Fatalf("delete audit binding: %v", err)
	}
	if err := printSvc.DeleteTemplate(ctx, actor, identity.TenantID, auditTemplateID); err != nil {
		t.Fatalf("delete audit template: %v", err)
	}
	var templateAudit, bindingAudit int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM sys_audit_log
		WHERE tenant_id = 1 AND entity_type = 'doc_template' AND entity_id = ?`,
		auditTemplateID).Scan(&templateAudit); err != nil {
		t.Fatalf("count template audit: %v", err)
	}
	if templateAudit != 3 {
		t.Fatalf("template audit rows = %d, want 3 (create/update/delete)", templateAudit)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM sys_audit_log
		WHERE tenant_id = 1 AND entity_type = 'doc_template_binding' AND entity_id = ?`,
		auditBindingID).Scan(&bindingAudit); err != nil {
		t.Fatalf("count binding audit: %v", err)
	}
	if bindingAudit != 3 {
		t.Fatalf("binding audit rows = %d, want 3 (create/update/delete)", bindingAudit)
	}

	// Print logs are owner-scoped unless the caller can manage jobs.
	if _, total, err := printSvc.ListLogs(ctx, identity.TenantID, 2, purchasing.DocTypeSalesDelivery, "", "1", "20"); err != nil || total != 0 {
		t.Fatalf("other user's print logs visible: total=%d err=%v", total, err)
	}

	// M3: production receipts are printed through the manufacturing adapter.
	mfgSvc := manufacturing.NewService(
		manufacturing.NewStore(db, ids, now), mdSvc, docSvc, posting, now,
	)
	printSvc.SetProductionDocuments(mfgSvc)
	workOrder, err := mfgSvc.CreateWorkOrder(ctx, actor, adminCaps, manufacturing.WorkOrderInput{
		ProductID: productID, WarehouseID: warehouseID, PlannedQty: decOf("1"),
		Remark: "M3 打印验收",
	})
	if err != nil {
		t.Fatalf("create production work order: %v", err)
	}
	workOrderID := mustInt(t, workOrder.ID)
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cleanupCancel()
		_, _ = db.ExecContext(cleanupCtx, `DELETE FROM mfg_work_order_material WHERE work_order_id = ?`, workOrderID)
		_, _ = db.ExecContext(cleanupCtx, `DELETE FROM mfg_work_order_operation WHERE work_order_id = ?`, workOrderID)
		_, _ = db.ExecContext(cleanupCtx, `DELETE FROM mfg_work_order WHERE id = ?`, workOrderID)
	}()
	if _, err := mfgSvc.ReleaseWorkOrder(ctx, identity.TenantID, adminCaps, workOrderID); err != nil {
		t.Fatalf("release production work order: %v", err)
	}
	completed, err := mfgSvc.CompleteWorkOrder(ctx, actor, adminCaps, workOrderID, manufacturing.CompletionInput{
		Quantity: decOf("1"), WarehouseID: warehouseID,
	})
	if err != nil {
		t.Fatalf("complete production work order: %v", err)
	}
	var receiptDocID int64
	for _, doc := range completed.ProductionDocs {
		if doc.DocType == manufacturing.DocTypeProductionReceipt {
			receiptDocID = mustInt(t, doc.ID)
		}
	}
	if receiptDocID == 0 {
		t.Fatalf("production receipt document missing")
	}
	docIDs[receiptDocID] = struct{}{}
	productionPDF, err := printSvc.Render(ctx, identity.TenantID, adminCaps, actor, RenderInput{
		DocType: manufacturing.DocTypeProductionReceipt, DocID: idString(receiptDocID),
		Copies: 1, Device: "go-test",
	})
	if err != nil {
		t.Fatalf("render production receipt: %v", err)
	}
	productionData, err := base64.StdEncoding.DecodeString(productionPDF.PDFBase64)
	if err != nil {
		t.Fatalf("decode production PDF: %v", err)
	}
	if !strings.HasPrefix(string(productionData), "%PDF") || len(productionData) < 5*1024 {
		t.Fatalf("production PDF invalid: %d bytes", len(productionData))
	}
	if productionPDF.TemplateVersion == 0 {
		t.Fatalf("production PDF template version missing")
	}

	if dir := os.Getenv("STOCKFORGE_M2C_PDF_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("create sample pdf dir: %v", err)
		}
		samples := map[string]*RenderDTO{
			"sales-order-SAMPLE.pdf":      adminOrder,
			"delivery-note-SAMPLE.pdf":    adminDelivery,
			"purchase-receipt-SAMPLE.pdf": adminReceipt,
		}
		for name, dto := range samples {
			data, err := base64.StdEncoding.DecodeString(dto.PDFBase64)
			if err != nil {
				t.Fatalf("decode %s: %v", name, err)
			}
			if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
				t.Fatalf("write %s: %v", name, err)
			}
		}
	}
}

func maskedPolicyFields() map[string]string {
	out := make(map[string]string)
	for _, f := range []string{
		"unit_price", "amount", "total_amount", "discount_amount", "tax_amount",
		"debt_amount", "paid_amount", "purchase_price", "avg_cost", "unit_cost",
		"stock_amount", "gross_profit", "retail_price", "wholesale_price", "min_price",
	} {
		out[f] = "MASKED"
	}
	out["gross_profit"] = "HIDDEN"
	return out
}

func assertNoPrices(t *testing.T, label, body string, needles []string) {
	t.Helper()
	for _, needle := range needles {
		if strings.Contains(body, needle) {
			t.Fatalf("%s leaked %q", label, needle)
		}
	}
}

func mustInt(t *testing.T, raw string) int64 {
	t.Helper()
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		t.Fatalf("parse id %q: %v", raw, err)
	}
	return id
}

func decOf(raw string) decimal.Decimal {
	d, err := decimal.NewFromString(raw)
	if err != nil {
		panic(err)
	}
	return d
}

func boolPtr(v bool) *bool { return &v }
