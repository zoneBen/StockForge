package purchasing

import (
	"context"
	"database/sql"
	"os"
	"strconv"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/database"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/idgen"
)

func TestMergeUnapproveBlockers(t *testing.T) {
	downstream := map[int64]bool{1: true, 2: true}
	inventory := map[int64]bool{2: true, 3: true, 4: true}
	historical := map[int64]bool{4: true, 5: true}
	finance := map[int64]bool{2: true, 3: true, 4: true, 5: true, 6: true}
	got := mergeUnapproveBlockers(downstream, inventory, historical, finance)
	if got[1] != UnapproveBlockedDownstream {
		t.Fatalf("id 1 = %q, want DOWNSTREAM", got[1])
	}
	if got[2] != UnapproveBlockedDownstream {
		t.Fatalf("id 2 = %q, want DOWNSTREAM to win over INVENTORY/FINANCE", got[2])
	}
	if got[3] != UnapproveBlockedInventory {
		t.Fatalf("id 3 = %q, want INVENTORY to win over FINANCE", got[3])
	}
	if got[4] != UnapproveBlockedInventory {
		t.Fatalf("id 4 = %q, want INVENTORY to win over HISTORICAL/FINANCE", got[4])
	}
	if got[5] != UnapproveBlockedHistorical {
		t.Fatalf("id 5 = %q, want HISTORICAL to win over FINANCE", got[5])
	}
	if got[6] != UnapproveBlockedFinance {
		t.Fatalf("id 6 = %q, want FINANCE", got[6])
	}
	if _, ok := got[7]; ok {
		t.Fatal("unblocked id 7 must not appear")
	}
}

// TestDocumentUnapproveBlockers exercises the batch blocker query and the
// server-computed list flags against real MySQL. Skipped unless
// STOCKFORGE_TEST_DSN is set.
func TestDocumentUnapproveBlockers(t *testing.T) {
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

	ids := idgen.MustNew(991)
	now := clock.System{}
	store := NewStore(db, ids, now)
	svc := NewService(store, nil, nil, now)
	caps := &authx.Capabilities{TenantID: 1, UserID: 1}
	suffix := strconv.FormatInt(time.Now().UnixNano()%1_000_000_000, 10)
	docDate := time.Now().UTC().Format("2006-01-02")

	var docIDs []int64
	var paymentID, workOrderID int64
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cleanupCancel()
		if workOrderID != 0 {
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM mfg_work_order WHERE tenant_id = 1 AND id = ?`, workOrderID)
		}
		if paymentID != 0 {
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM fin_payment_allocation WHERE tenant_id = 1 AND payment_id = ?`, paymentID)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM fin_payment WHERE tenant_id = 1 AND id = ?`, paymentID)
		}
		for _, id := range docIDs {
			// Ledger rows have a RESTRICT foreign key to biz_document.
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM inv_lot_consumption WHERE tenant_id = 1 AND (in_document_id = ? OR out_document_id = ?)`, id, id)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM inv_stock_lot WHERE tenant_id = 1 AND in_document_id = ?`, id)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM inv_stock_ledger WHERE tenant_id = 1 AND document_id = ?`, id)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM inv_stock_posting WHERE tenant_id = 1 AND document_id = ?`, id)
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM biz_document WHERE tenant_id = 1 AND id = ?`, id)
		}
	}()

	insertDoc := func(docType, docNo, status string, sourceDocID int64) int64 {
		t.Helper()
		id := ids.Next()
		var source any
		if sourceDocID != 0 {
			source = sourceDocID
		}
		if _, err := db.ExecContext(ctx, `
			INSERT INTO biz_document
			    (id, tenant_id, doc_type, doc_no, doc_date, status, source_doc_id,
			     total_qty, total_amount, discount_amount, tax_amount, paid_amount, debt_amount,
			     currency, created_by, version)
			VALUES (?, 1, ?, ?, ?, ?, ?, 0, 0, 0, 0, 0, 0, 'CNY', 1, 0)`,
			id, docType, docNo, docDate, status, source); err != nil {
			t.Fatalf("insert document %s: %v", docNo, err)
		}
		docIDs = append(docIDs, id)
		return id
	}

	// A: approved with a non-void downstream document -> DOWNSTREAM.
	docA := insertDoc(DocTypePurchaseReceipt, "BLKA"+suffix, StatusApproved, 0)
	downA := insertDoc(DocTypePurchaseReceipt, "BLKA-DN"+suffix, StatusDraft, docA)
	// B: approved with an approved finance allocation -> FINANCE.
	docB := insertDoc(DocTypePurchaseReceipt, "BLKB"+suffix, StatusApproved, 0)
	paymentID = ids.Next()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO fin_payment
		    (id, tenant_id, doc_no, payment_type, account_id, amount, doc_date, status, created_by, version)
		VALUES (?, 1, ?, 'RECEIPT', 1, 10, ?, 'APPROVED', 1, 0)`,
		paymentID, "BLKSK"+suffix, docDate); err != nil {
		t.Fatalf("insert finance payment: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO fin_payment_allocation (id, tenant_id, payment_id, bill_id, amount)
		VALUES (?, 1, ?, ?, 10)`, ids.Next(), paymentID, docB); err != nil {
		t.Fatalf("insert finance allocation: %v", err)
	}
	// C: approved without blockers.
	docC := insertDoc(DocTypePurchaseReceipt, "BLKC"+suffix, StatusApproved, 0)
	// D: draft with a downstream document; draft is never unapprovable.
	docD := insertDoc(DocTypePurchaseReceipt, "BLKD"+suffix, StatusDraft, 0)
	insertDoc(DocTypePurchaseReceipt, "BLKD-DN"+suffix, StatusDraft, docD)
	// F: approved with only a VOID downstream document -> no blocker.
	docF := insertDoc(DocTypePurchaseReceipt, "BLKF"+suffix, StatusApproved, 0)
	insertDoc(DocTypePurchaseReceipt, "BLKF-DN"+suffix, StatusVoid, docF)
	// E: approved sales order consumed by a manufacturing work order.
	docE := insertDoc(DocTypeSalesOrder, "BLKE"+suffix, StatusApproved, 0)
	workOrderID = ids.Next()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO mfg_work_order
		    (id, tenant_id, doc_no, product_id, source_doc_id, planned_qty, status, created_by, version)
		VALUES (?, 1, ?, 1, ?, 1, 'DRAFT', 1, 0)`,
		workOrderID, "BLKWO"+suffix, docE); err != nil {
		t.Fatalf("insert work order: %v", err)
	}

	insertPosting := func(docID int64, reversed bool) int64 {
		t.Helper()
		id := ids.Next()
		var reversedAt any
		if reversed {
			reversedAt = time.Now().UTC()
		}
		if _, err := db.ExecContext(ctx, `
			INSERT INTO inv_stock_posting (id, tenant_id, document_id, posted_at, reversed_at)
			VALUES (?, 1, ?, ?, ?)`, id, docID, time.Now().UTC(), reversedAt); err != nil {
			t.Fatalf("insert posting for %d: %v", docID, err)
		}
		return id
	}
	insertInboundLedger := func(docID, postingID, reversalOfID int64) int64 {
		t.Helper()
		id := ids.Next()
		var posting, reversalOf any
		if postingID != 0 {
			posting = postingID
		}
		if reversalOfID != 0 {
			reversalOf = reversalOfID
		}
		if _, err := db.ExecContext(ctx, `
			INSERT INTO inv_stock_ledger
			    (id, tenant_id, product_id, sku_id, warehouse_id, batch_no, document_id,
			     document_line_id, posting_id, biz_type, direction, quantity, unit_cost, amount,
			     occurred_at, reversal_of_id)
			VALUES (?, 1, 1, 0, 1, '', ?, 1, ?, 'PURCHASE_RECEIPT', 1, 5, 0, 0, ?, ?)`,
			id, docID, posting, time.Now().UTC(), reversalOf); err != nil {
			t.Fatalf("insert inbound ledger for %d: %v", docID, err)
		}
		return id
	}
	insertLot := func(docID, ledgerID int64, received, remaining string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, `
			INSERT INTO inv_stock_lot
			    (id, tenant_id, product_id, sku_id, warehouse_id, batch_no, received_qty,
			     remaining_qty, unit_cost, in_ledger_id, in_document_id, in_document_line_id, origin_type)
			VALUES (?, 1, 1, 0, 1, '', ?, ?, 0, ?, ?, 1, 'PURCHASE_RECEIPT')`,
			ids.Next(), received, remaining, ledgerID, docID); err != nil {
			t.Fatalf("insert lot for %d: %v", docID, err)
		}
	}
	allocate := func(billID int64, amount string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, `
			INSERT INTO fin_payment_allocation (id, tenant_id, payment_id, bill_id, amount)
			VALUES (?, 1, ?, ?, ?)`, ids.Next(), paymentID, billID, amount); err != nil {
			t.Fatalf("insert finance allocation for %d: %v", billID, err)
		}
	}

	// G: active inbound lot partially consumed + a finance allocation ->
	// INVENTORY wins over FINANCE.
	docG := insertDoc(DocTypePurchaseReceipt, "BLKG"+suffix, StatusApproved, 0)
	postingG := insertPosting(docG, false)
	insertLot(docG, insertInboundLedger(docG, postingG, 0), "5", "3")
	allocate(docG, "5")
	// H: untouched active lot -> not blocked.
	docH := insertDoc(DocTypePurchaseReceipt, "BLKH"+suffix, StatusApproved, 0)
	postingH := insertPosting(docH, false)
	insertLot(docH, insertInboundLedger(docH, postingH, 0), "5", "5")
	// I: transfer target lot consumed downstream -> INVENTORY.
	docI := insertDoc(DocTypeTransfer, "BLKI"+suffix, StatusApproved, 0)
	postingI := insertPosting(docI, false)
	insertLot(docI, insertInboundLedger(docI, postingI, 0), "4", "1")
	// J: legacy inbound ledger with no lot -> HISTORICAL.
	docJ := insertDoc(DocTypePurchaseReceipt, "BLKJ"+suffix, StatusApproved, 0)
	insertInboundLedger(docJ, 0, 0)
	// K: reversal ledger rows (reversal_of_id set) must never block.
	docK := insertDoc(DocTypePurchaseReceipt, "BLKK"+suffix, StatusApproved, 0)
	insertInboundLedger(docK, 0, docG)
	// L: a consumed lot from an already reversed cycle is not a dependency of
	// the active cycle, so it must not block.
	docL := insertDoc(DocTypePurchaseReceipt, "BLKL"+suffix, StatusApproved, 0)
	oldPosting := insertPosting(docL, true)
	insertLot(docL, insertInboundLedger(docL, oldPosting, 0), "5", "0")
	activePosting := insertPosting(docL, false)
	insertLot(docL, insertInboundLedger(docL, activePosting, 0), "5", "5")
	// M: downstream + inventory + finance -> DOWNSTREAM.
	docM := insertDoc(DocTypePurchaseReceipt, "BLKM"+suffix, StatusApproved, 0)
	postingM := insertPosting(docM, false)
	insertLot(docM, insertInboundLedger(docM, postingM, 0), "5", "2")
	insertDoc(DocTypePurchaseReceipt, "BLKM-DN"+suffix, StatusDraft, docM)
	allocate(docM, "5")

	blockers, err := store.DocumentUnapproveBlockers(ctx, 1, []int64{
		docA, docB, docC, docE, docF, docG, docH, docI, docJ, docK, docL, docM,
	})
	if err != nil {
		t.Fatalf("blockers: %v", err)
	}
	if blockers[docA] != UnapproveBlockedDownstream {
		t.Fatalf("A blocker = %q, want DOWNSTREAM", blockers[docA])
	}
	if blockers[docB] != UnapproveBlockedFinance {
		t.Fatalf("B blocker = %q, want FINANCE", blockers[docB])
	}
	if blockers[docE] != UnapproveBlockedDownstream {
		t.Fatalf("E (work order) blocker = %q, want DOWNSTREAM", blockers[docE])
	}
	if _, ok := blockers[docC]; ok {
		t.Fatalf("C must not be blocked, got %q", blockers[docC])
	}
	if _, ok := blockers[docF]; ok {
		t.Fatalf("F with only a void downstream must not be blocked, got %q", blockers[docF])
	}
	if blockers[docG] != UnapproveBlockedInventory {
		t.Fatalf("G (consumed lot) blocker = %q, want INVENTORY over FINANCE", blockers[docG])
	}
	if _, ok := blockers[docH]; ok {
		t.Fatalf("H (untouched lot) must not be blocked, got %q", blockers[docH])
	}
	if blockers[docI] != UnapproveBlockedInventory {
		t.Fatalf("I (transfer target consumed) blocker = %q, want INVENTORY", blockers[docI])
	}
	if blockers[docJ] != UnapproveBlockedHistorical {
		t.Fatalf("J (legacy ledger) blocker = %q, want HISTORICAL", blockers[docJ])
	}
	if _, ok := blockers[docK]; ok {
		t.Fatalf("K (reversal row) must not be blocked, got %q", blockers[docK])
	}
	if _, ok := blockers[docL]; ok {
		t.Fatalf("L (consumed lot from a reversed cycle) must not be blocked, got %q", blockers[docL])
	}
	if blockers[docM] != UnapproveBlockedDownstream {
		t.Fatalf("M (downstream+inventory+finance) blocker = %q, want DOWNSTREAM", blockers[docM])
	}

	for _, tc := range []struct {
		name string
		id   int64
		want bool
	}{
		{name: "draft downstream", id: docA, want: true},
		{name: "work order source", id: docE, want: true},
		{name: "void downstream only", id: docF, want: false},
		{name: "consumed lot", id: docG, want: true},
		{name: "untouched lot", id: docH, want: false},
		{name: "transfer target consumed", id: docI, want: true},
		{name: "legacy ledger", id: docJ, want: true},
		{name: "reversal row", id: docK, want: false},
		{name: "consumed lot from reversed cycle", id: docL, want: false},
		{name: "downstream plus inventory", id: docM, want: true},
	} {
		has, err := store.HasDownstream(ctx, db, 1, tc.id)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if has != tc.want {
			t.Fatalf("%s: HasDownstream = %v, want %v", tc.name, has, tc.want)
		}
	}

	// The service list must expose DOWNSTREAM/FINANCE and never offer unapprove
	// for a non-approved document.
	dtos, _, err := svc.List(ctx, 1, caps, ListFilter{DocType: DocTypePurchaseReceipt, Q: suffix}, httpx.DefaultPagination())
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	byID := make(map[string]DocumentSummaryDTO, len(dtos))
	for _, dto := range dtos {
		byID[dto.ID] = dto
	}
	assertFlags := func(name, id string, canUnapprove bool, reason string) {
		t.Helper()
		dto, ok := byID[id]
		if !ok {
			t.Fatalf("%s: document %s missing from list", name, id)
		}
		if dto.CanUnapprove != canUnapprove || dto.UnapproveBlockedReason != reason {
			t.Fatalf("%s: flags = %v/%q, want %v/%q", name, dto.CanUnapprove,
				dto.UnapproveBlockedReason, canUnapprove, reason)
		}
	}
	assertFlags("A", idString(docA), false, UnapproveBlockedDownstream)
	assertFlags("B", idString(docB), false, UnapproveBlockedFinance)
	assertFlags("C", idString(docC), true, "")
	assertFlags("D draft", idString(docD), false, "")
	assertFlags("F", idString(docF), true, "")
	assertFlags("downstream doc", idString(downA), false, "")
	assertFlags("G consumed lot", idString(docG), false, UnapproveBlockedInventory)
	assertFlags("H untouched lot", idString(docH), true, "")
	assertFlags("J legacy", idString(docJ), false, UnapproveBlockedHistorical)
	assertFlags("K reversal row", idString(docK), true, "")
	assertFlags("L reversed cycle lot", idString(docL), true, "")
	assertFlags("M priority", idString(docM), false, UnapproveBlockedDownstream)

	transfers, _, err := svc.List(ctx, 1, caps, ListFilter{DocType: DocTypeTransfer, Q: suffix}, httpx.DefaultPagination())
	if err != nil {
		t.Fatalf("list transfers: %v", err)
	}
	transferFound := false
	for _, dto := range transfers {
		if dto.ID == idString(docI) {
			transferFound = true
			if dto.CanUnapprove || dto.UnapproveBlockedReason != UnapproveBlockedInventory {
				t.Fatalf("I flags = %v/%q, want false/INVENTORY", dto.CanUnapprove, dto.UnapproveBlockedReason)
			}
		}
	}
	if !transferFound {
		t.Fatalf("transfer %s missing from list", idString(docI))
	}

	orders, _, err := svc.List(ctx, 1, caps, ListFilter{DocType: DocTypeSalesOrder, Q: suffix}, httpx.DefaultPagination())
	if err != nil {
		t.Fatalf("list sales orders: %v", err)
	}
	found := false
	for _, dto := range orders {
		if dto.ID == idString(docE) {
			found = true
			if dto.CanUnapprove || dto.UnapproveBlockedReason != UnapproveBlockedDownstream {
				t.Fatalf("E flags = %v/%q, want false/DOWNSTREAM", dto.CanUnapprove, dto.UnapproveBlockedReason)
			}
		}
	}
	if !found {
		t.Fatalf("sales order %s missing from list", idString(docE))
	}
}
