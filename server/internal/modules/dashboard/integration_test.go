package dashboard

import (
	"context"
	"database/sql"
	"os"
	"strconv"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/database"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/idgen"
)

// TestDashboardIntegration exercises the aggregate SQL against real MySQL. It
// uses a private tenant id so concurrently running package tests cannot affect
// the totals. Runs when STOCKFORGE_TEST_DSN or STOCKFORGE_TEST_DATABASE_DSN is
// set (the CI unit-test step supplies the latter).
func TestDashboardIntegration(t *testing.T) {
	dsn := os.Getenv("STOCKFORGE_TEST_DSN")
	if dsn == "" {
		dsn = os.Getenv("STOCKFORGE_TEST_DATABASE_DSN")
	}
	if dsn == "" {
		t.Skip("STOCKFORGE_TEST_DSN / STOCKFORGE_TEST_DATABASE_DSN is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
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

	tenantID := time.Now().UnixNano()
	if tenantID < 0 {
		tenantID = -tenantID
	}
	ids := idgen.MustNew(986)
	today := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	oldDay := today.AddDate(0, 0, -40)

	type doc struct {
		id, docType, docNo string
		date               time.Time
		total, paid, debt  string
	}
	docs := []doc{
		{id: strconv.FormatInt(ids.Next(), 10), docType: DocSalesDelivery, docNo: "DASH-SD-1", date: today, total: "100.0000", paid: "70.0000", debt: "30.0000"},
		{id: strconv.FormatInt(ids.Next(), 10), docType: DocRetailSale, docNo: "DASH-RS-1", date: today, total: "50.0000", paid: "50.0000", debt: "0.0000"},
		{id: strconv.FormatInt(ids.Next(), 10), docType: DocPurchaseReceipt, docNo: "DASH-PR-1", date: today, total: "70.0000", paid: "0.0000", debt: "70.0000"},
		{id: strconv.FormatInt(ids.Next(), 10), docType: DocSalesDelivery, docNo: "DASH-SD-OLD", date: oldDay, total: "10.0000", paid: "0.0000", debt: "10.0000"},
	}
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cleanupCancel()
		for _, d := range docs {
			_, _ = db.ExecContext(cleanupCtx, `DELETE FROM biz_document WHERE tenant_id = ? AND id = ?`, tenantID, d.id)
		}
	}()

	for _, d := range docs {
		if _, err := db.ExecContext(ctx, `
			INSERT INTO biz_document
				(id, tenant_id, doc_type, doc_no, doc_date, status, total_qty, total_amount,
				 discount_amount, tax_amount, paid_amount, debt_amount, currency, created_by)
			VALUES (?, ?, ?, ?, ?, 'APPROVED', 1, ?, 0, 0, ?, ?, 'CNY', 1)`,
			d.id, tenantID, d.docType, d.docNo, d.date, d.total, d.paid, d.debt); err != nil {
			t.Fatalf("insert %s: %v", d.docNo, err)
		}
	}

	svc := &Service{store: NewStore(db), now: func() time.Time { return today.Add(9 * time.Hour) }}
	caps := &authx.Capabilities{
		TenantID: tenantID, UserID: 1,
		Permissions: []string{PermView, PermSales, PermPurchase, PermARAP, PermStock,
			PermStockCost, PermWorkOrder, PermAccounts,
			"sales.sales_delivery.view", "sales.retail_sale.view", "purchasing.purchase_receipt.view"},
	}
	from := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)

	summary, err := svc.Summary(ctx, tenantID, caps, from, today)
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	if summary.Sales == nil || summary.Sales.Amount != "150.0000" || summary.Sales.DocCount != 2 ||
		summary.Sales.RetailAmount != "50.0000" || summary.Sales.DebtAmount != "30.0000" {
		t.Fatalf("unexpected sales: %+v", summary.Sales)
	}
	if summary.Purchases == nil || summary.Purchases.Amount != "70.0000" {
		t.Fatalf("unexpected purchases: %+v", summary.Purchases)
	}
	if summary.Receivables == nil || summary.Receivables.OpenAmount != "40.0000" ||
		summary.Receivables.OverdueCount != 1 || summary.Receivables.OverdueAmount != "10.0000" {
		t.Fatalf("unexpected receivables: %+v", summary.Receivables)
	}
	if summary.Payables == nil || summary.Payables.OpenAmount != "70.0000" ||
		summary.Payables.OverdueCount != 0 {
		t.Fatalf("unexpected payables: %+v", summary.Payables)
	}

	trends, err := svc.Trends(ctx, tenantID, caps, 7, today)
	if err != nil {
		t.Fatalf("trends: %v", err)
	}
	if len(trends.Series) != 3 {
		t.Fatalf("expected 3 series, got %d", len(trends.Series))
	}
	if trends.Series[0].Code != "SALES" || trends.Series[0].Total != "150.0000" {
		t.Fatalf("unexpected sales trend: %+v", trends.Series[0])
	}
	if trends.Series[2].Code != "PURCHASES" || trends.Series[2].Total != "70.0000" {
		t.Fatalf("unexpected purchase trend: %+v", trends.Series[2])
	}

	todos, err := svc.Todos(ctx, tenantID, caps)
	if err != nil {
		t.Fatalf("todos: %v", err)
	}
	byCode := map[string]TodoItem{}
	for _, item := range todos.Items {
		byCode[item.Code] = item
	}
	if byCode["OVERDUE_AR"].Count != 1 || byCode["OVERDUE_AR"].Amount == nil ||
		*byCode["OVERDUE_AR"].Amount != "10.0000" {
		t.Fatalf("unexpected overdue AR todo: %+v", byCode["OVERDUE_AR"])
	}

	salesDocs, err := svc.SalesDocuments(ctx, tenantID, caps,
		DocumentListFilter{From: from, To: today}, httpx.DefaultPagination())
	if err != nil {
		t.Fatalf("sales documents: %v", err)
	}
	if salesDocs.Totals.Amount != "150.0000" || salesDocs.Totals.Count != 2 || len(salesDocs.Items) != 2 {
		t.Fatalf("unexpected sales documents: %+v", salesDocs)
	}

	purchaseDocs, err := svc.PurchaseDocuments(ctx, tenantID, caps,
		DocumentListFilter{From: from, To: today}, httpx.DefaultPagination())
	if err != nil {
		t.Fatalf("purchase documents: %v", err)
	}
	if purchaseDocs.Totals.Amount != "70.0000" || purchaseDocs.Totals.Count != 1 {
		t.Fatalf("unexpected purchase documents: %+v", purchaseDocs)
	}

	receivables, err := svc.Receivables(ctx, tenantID, caps, ReceivableFilter{}, httpx.DefaultPagination())
	if err != nil {
		t.Fatalf("receivables: %v", err)
	}
	if receivables.Totals.OpenAmount != "40.0000" || receivables.Totals.OpenCount != 2 ||
		receivables.Totals.OverdueAmount != "10.0000" || receivables.Totals.OverdueCount != 1 {
		t.Fatalf("unexpected receivables: %+v", receivables)
	}

	stockAlerts, err := svc.StockAlerts(ctx, tenantID, caps, StockAlertFilter{}, httpx.DefaultPagination())
	if err != nil {
		t.Fatalf("stock alerts: %v", err)
	}
	if stockAlerts.Totals.AlertCount != 0 {
		t.Fatalf("unexpected stock alerts for private tenant: %+v", stockAlerts)
	}

	workOrders, err := svc.WorkOrders(ctx, tenantID, caps, WorkOrderFilter{}, httpx.DefaultPagination())
	if err != nil {
		t.Fatalf("work orders: %v", err)
	}
	if workOrders.Totals.OpenCount != 0 {
		t.Fatalf("unexpected work orders for private tenant: %+v", workOrders)
	}

	cash, err := svc.CashAccounts(ctx, tenantID, caps)
	if err != nil {
		t.Fatalf("cash accounts: %v", err)
	}
	if cash.Totals.TotalBalance != "0.0000" || cash.Totals.Payables == nil ||
		*cash.Totals.Payables != "70.0000" || cash.Totals.NetCash != "-70.0000" {
		t.Fatalf("unexpected cash accounts: %+v", cash.Totals)
	}
}
