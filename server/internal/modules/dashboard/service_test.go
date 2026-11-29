package dashboard

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/httpx"
)

type fakeStore struct {
	aggregates map[string]aggregate
	daily      map[string][]dailyAggregate
	status     map[string]int64
	arap       map[string]BalanceSummary
	skuCount   int64
	lowStock   int64
	stockValue decimal.Decimal
	workOrders [4]int64
	balance    decimal.Decimal
	calls      int

	documents      []DocumentRow
	documentTotals DocumentTotals
	lastDocTypes   []scopedDocType

	receivables      []ReceivableRow
	receivableTotals ReceivablesTotals

	stockAlerts []StockAlertRow
	alertCount  int64

	workOrderRows   []WorkOrderRow
	workOrderTotals WorkOrderTotals

	cashAccounts []CashAccountRow
	cashTotal    decimal.Decimal
}

func (f *fakeStore) DocAggregate(_ context.Context, _ int64, dt docType, _, _ time.Time, _ []string, _ bool, _ []string, _ bool) (aggregate, error) {
	f.calls++
	return f.aggregates[dt.Code], nil
}

func (f *fakeStore) DocDaily(_ context.Context, _ int64, dt docType, _, _ time.Time, _ []string, _ bool, _ []string, _ bool) ([]dailyAggregate, error) {
	f.calls++
	return f.daily[dt.Code], nil
}

func (f *fakeStore) DocStatusCount(_ context.Context, _ int64, dt docType, status string, _ []string, _ bool, _ []string, _ bool) (int64, error) {
	f.calls++
	return f.status[dt.Code+":"+status], nil
}

func (f *fakeStore) ARAPPosition(_ context.Context, _ int64, family string, _ []string, _ bool, _ time.Time) (BalanceSummary, error) {
	f.calls++
	return f.arap[family], nil
}

func (f *fakeStore) StockCounts(_ context.Context, _ int64, _ []string, _ bool) (int64, int64, decimal.Decimal, error) {
	f.calls++
	return f.skuCount, f.lowStock, f.stockValue, nil
}

func (f *fakeStore) WorkOrderCounts(_ context.Context, _ int64, _ []string, _ bool, _, _, _ time.Time) (int64, int64, int64, int64, error) {
	f.calls++
	return f.workOrders[0], f.workOrders[1], f.workOrders[2], f.workOrders[3], nil
}

func (f *fakeStore) AccountBalance(_ context.Context, _ int64, _ []string, _ bool) (decimal.Decimal, error) {
	f.calls++
	return f.balance, nil
}

func (f *fakeStore) ListDocuments(_ context.Context, _ int64, types []scopedDocType, _ DocumentListFilter, _ httpx.Pagination) ([]DocumentRow, DocumentTotals, error) {
	f.calls++
	f.lastDocTypes = types
	return f.documents, f.documentTotals, nil
}

func (f *fakeStore) OpenReceivables(_ context.Context, _ int64, _ ReceivableFilter, _ []string, _ bool, _ time.Time, _ httpx.Pagination) ([]ReceivableRow, ReceivablesTotals, error) {
	f.calls++
	return f.receivables, f.receivableTotals, nil
}

func (f *fakeStore) StockAlerts(_ context.Context, _ int64, _ StockAlertFilter, _ []string, _ bool, _ httpx.Pagination) ([]StockAlertRow, int64, error) {
	f.calls++
	return f.stockAlerts, f.alertCount, nil
}

func (f *fakeStore) OpenWorkOrders(_ context.Context, _ int64, _ WorkOrderFilter, _ []string, _ bool, _ time.Time, _ httpx.Pagination) ([]WorkOrderRow, WorkOrderTotals, error) {
	f.calls++
	return f.workOrderRows, f.workOrderTotals, nil
}

func (f *fakeStore) CashAccounts(_ context.Context, _ int64, _ []string, _ bool) ([]CashAccountRow, decimal.Decimal, error) {
	f.calls++
	return f.cashAccounts, f.cashTotal, nil
}

func capsWith(permissions ...string) *authx.Capabilities {
	return &authx.Capabilities{Permissions: permissions}
}

func newTestService(store queryStore) *Service {
	fixed := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	return &Service{store: store, now: func() time.Time { return fixed }}
}

func TestSummaryHidesSectionsWithoutPermission(t *testing.T) {
	fake := &fakeStore{aggregates: map[string]aggregate{}, arap: map[string]BalanceSummary{}}
	svc := newTestService(fake)
	from := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)

	out, err := svc.Summary(context.Background(), 1, capsWith(PermView), from, to)
	if err != nil {
		t.Fatalf("Summary: %v", err)
	}
	if out.Sales != nil || out.Purchases != nil || out.Receivables != nil ||
		out.Payables != nil || out.Stock != nil || out.Manufacturing != nil || out.Cash != nil {
		t.Fatalf("expected all sections to be nil, got %+v", out)
	}
	if out.Period.From != "2026-11-01" || out.Period.To != "2026-11-28" {
		t.Fatalf("unexpected period: %+v", out.Period)
	}
	if fake.calls != 0 {
		t.Fatalf("store should not be queried without section permissions, calls=%d", fake.calls)
	}
}

func TestSummaryAggregatesPermittedSections(t *testing.T) {
	fake := &fakeStore{
		aggregates: map[string]aggregate{
			DocSalesDelivery:   {Amount: decimal.NewFromInt(100), Debt: decimal.NewFromInt(30), Count: 2},
			DocRetailSale:      {Amount: decimal.NewFromInt(50), Count: 3},
			DocSalesReturn:     {Amount: decimal.NewFromInt(10), Count: 1},
			DocRetailReturn:    {Amount: decimal.NewFromInt(5), Count: 1},
			DocPurchaseReceipt: {Amount: decimal.NewFromInt(200), Count: 4},
			DocPurchaseReturn:  {Amount: decimal.NewFromInt(20), Count: 1},
		},
		arap: map[string]BalanceSummary{
			"AR": {OpenAmount: "50.0000", OpenCount: 2, OverdueAmount: "10.0000", OverdueCount: 1},
			"AP": {OpenAmount: "80.0000", OpenCount: 3, OverdueAmount: "20.0000", OverdueCount: 2},
		},
		skuCount:   12,
		lowStock:   4,
		stockValue: decimal.NewFromInt(999),
		workOrders: [4]int64{5, 2, 1, 3},
		balance:    decimal.NewFromInt(1234),
	}
	svc := newTestService(fake)
	from := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)

	out, err := svc.Summary(context.Background(), 1, capsWith(
		PermView, PermSales, PermPurchase, PermARAP, PermStock, PermStockCost,
		PermWorkOrder, PermAccounts), from, to)
	if err != nil {
		t.Fatalf("Summary: %v", err)
	}
	if out.Sales == nil || out.Sales.Amount != "150.0000" || out.Sales.DocCount != 5 ||
		out.Sales.RetailAmount != "50.0000" || out.Sales.ReturnAmount != "15.0000" ||
		out.Sales.DebtAmount != "30.0000" {
		t.Fatalf("unexpected sales: %+v", out.Sales)
	}
	if out.Purchases == nil || out.Purchases.Amount != "200.0000" || out.Purchases.ReturnAmount != "20.0000" {
		t.Fatalf("unexpected purchases: %+v", out.Purchases)
	}
	if out.Receivables == nil || out.Receivables.OverdueCount != 1 ||
		out.Payables == nil || out.Payables.OpenCount != 3 {
		t.Fatalf("unexpected AR/AP: %+v / %+v", out.Receivables, out.Payables)
	}
	if out.Stock == nil || out.Stock.SKUCount != 12 || out.Stock.LowStockCount != 4 ||
		out.Stock.StockValue == nil || *out.Stock.StockValue != "999.0000" {
		t.Fatalf("unexpected stock: %+v", out.Stock)
	}
	if out.Manufacturing == nil || out.Manufacturing.CompletedInPeriod != 3 {
		t.Fatalf("unexpected manufacturing: %+v", out.Manufacturing)
	}
	if out.Cash == nil || out.Cash.Balance != "1234.0000" {
		t.Fatalf("unexpected cash: %+v", out.Cash)
	}
}

func TestSummaryMasksStockValueWithoutCostPermission(t *testing.T) {
	fake := &fakeStore{stockValue: decimal.NewFromInt(5), lowStock: 1}
	svc := newTestService(fake)
	out, err := svc.Summary(context.Background(), 1, capsWith(PermStock),
		time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("Summary: %v", err)
	}
	if out.Stock == nil || out.Stock.StockValue != nil {
		t.Fatalf("stock value must be null without inventory.stock.view_cost: %+v", out.Stock)
	}
}

func TestTrendsFillZeroDaysAndGateSeries(t *testing.T) {
	day := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	fake := &fakeStore{daily: map[string][]dailyAggregate{
		DocSalesDelivery: {{Date: day, Amount: decimal.NewFromInt(100)}},
		DocRetailSale:    {{Date: day, Amount: decimal.NewFromInt(40)}},
		DocPurchaseReceipt: {
			{Date: day, Amount: decimal.NewFromInt(70)},
		},
	}}
	svc := newTestService(fake)

	out, err := svc.Trends(context.Background(), 1, capsWith(PermSales, PermPurchase), 7, time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("Trends: %v", err)
	}
	if len(out.Series) != 3 {
		t.Fatalf("expected 3 series, got %+v", out.Series)
	}
	sales := out.Series[0]
	if len(sales.Points) != 7 || sales.Points[0].Date != "2026-11-20" || sales.Points[0].Value != "140.0000" {
		t.Fatalf("unexpected sales series: %+v", sales)
	}
	for _, point := range sales.Points[1:] {
		if point.Value != "0.0000" {
			t.Fatalf("expected zero-filled point, got %+v", point)
		}
	}
	if sales.Total != "140.0000" {
		t.Fatalf("unexpected total: %s", sales.Total)
	}

	if _, err := svc.Trends(context.Background(), 1, capsWith(PermView), 7, day); err == nil {
		t.Fatal("expected forbidden without any reporting permission")
	}
}

func TestTodosGateCategoriesByPermission(t *testing.T) {
	fake := &fakeStore{
		status: map[string]int64{
			"PURCHASE_RECEIPT:SUBMITTED": 2,
			"DRAFT:SUBMITTED":            0,
			"PURCHASE_RECEIPT:DRAFT":     1,
		},
		arap: map[string]BalanceSummary{
			"AR": {OverdueCount: 2, OverdueAmount: "88.0000"},
			"AP": {OverdueCount: 0},
		},
		lowStock:   3,
		workOrders: [4]int64{0, 0, 1, 0},
	}
	svc := newTestService(fake)

	out, err := svc.Todos(context.Background(), 1, capsWith(
		PermView, "purchasing.purchase_receipt.approve", "purchasing.purchase_receipt.view",
		PermStock, PermARAP, PermWorkOrder))
	if err != nil {
		t.Fatalf("Todos: %v", err)
	}
	byCode := map[string]TodoItem{}
	for _, item := range out.Items {
		byCode[item.Code] = item
	}
	if byCode["PENDING_APPROVAL"].Count != 2 {
		t.Fatalf("unexpected pending count: %+v", byCode["PENDING_APPROVAL"])
	}
	if byCode["DRAFTS"].Count != 1 {
		t.Fatalf("unexpected draft count: %+v", byCode["DRAFTS"])
	}
	if byCode["LOW_STOCK"].Count != 3 {
		t.Fatalf("unexpected low stock: %+v", byCode["LOW_STOCK"])
	}
	if byCode["OVERDUE_AR"].Amount == nil || *byCode["OVERDUE_AR"].Amount != "88.0000" {
		t.Fatalf("unexpected overdue AR: %+v", byCode["OVERDUE_AR"])
	}
	if byCode["OVERDUE_AP"].Amount != nil {
		t.Fatalf("overdue AP amount should be nil when count is zero: %+v", byCode["OVERDUE_AP"])
	}
	if byCode["WORK_ORDER_DUE"].Count != 1 {
		t.Fatalf("unexpected work order todo: %+v", byCode["WORK_ORDER_DUE"])
	}
	if byCode["LOW_STOCK"].Link != "/dashboard/stock-alerts" {
		t.Fatalf("low-stock todo must link to drill-down, got %q", byCode["LOW_STOCK"].Link)
	}
	if byCode["WORK_ORDER_DUE"].Link != "/dashboard/work-orders" {
		t.Fatalf("work-order todo must link to drill-down, got %q", byCode["WORK_ORDER_DUE"].Link)
	}
	if byCode["PENDING_APPROVAL"].Link != "/documents?doc_type=PURCHASE_RECEIPT&status=SUBMITTED" {
		t.Fatalf("approval todo must keep the documents link, got %q", byCode["PENDING_APPROVAL"].Link)
	}

	minimal, err := svc.Todos(context.Background(), 1, capsWith(PermView))
	if err != nil {
		t.Fatalf("Todos minimal: %v", err)
	}
	for _, item := range minimal.Items {
		if item.Code != "PENDING_APPROVAL" && item.Code != "DRAFTS" {
			t.Fatalf("unexpected category without permission: %+v", item)
		}
	}
}

func TestSalesDocumentsGateAndScopedTypes(t *testing.T) {
	fake := &fakeStore{
		documents: []DocumentRow{{
			ID: 1, DocNo: "SD-1", DocType: DocSalesDelivery,
			DocDate:     time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC),
			PartnerName: "客户A", WarehouseName: "主仓",
			TotalAmount: decimal.NewFromInt(100), DebtAmount: decimal.NewFromInt(30),
			Status: "APPROVED",
		}},
		documentTotals: DocumentTotals{Amount: decimal.NewFromInt(100), Count: 1},
	}
	svc := newTestService(fake)
	from := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	filter := DocumentListFilter{From: from, To: to}
	page := httpx.Pagination{Page: 1, PageSize: 20}

	if _, err := svc.SalesDocuments(context.Background(), 1, capsWith(PermView), filter, page); err == nil {
		t.Fatal("expected forbidden without reporting.sales.view")
	}

	out, err := svc.SalesDocuments(context.Background(), 1, capsWith(PermSales), filter, page)
	if err != nil {
		t.Fatalf("SalesDocuments: %v", err)
	}
	if len(fake.lastDocTypes) != 2 {
		t.Fatalf("expected both sales document types: %+v", fake.lastDocTypes)
	}
	if len(out.Items) != 1 || out.Items[0].DocDate != "2026-11-20" ||
		out.Items[0].TotalAmount != "100.0000" || out.Items[0].DebtAmount != "30.0000" {
		t.Fatalf("unexpected items: %+v", out.Items)
	}
	if out.Totals.Amount != "100.0000" || out.Totals.Count != 1 || out.Pagination.Total != 1 ||
		out.Period.From != "2026-11-01" || out.Period.To != "2026-11-28" {
		t.Fatalf("unexpected totals/pagination: %+v", out)
	}
}

func TestPurchaseDocumentsGate(t *testing.T) {
	fake := &fakeStore{}
	svc := newTestService(fake)
	filter := DocumentListFilter{
		From: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
		To:   time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC),
	}
	if _, err := svc.PurchaseDocuments(context.Background(), 1, capsWith(PermSales), filter, httpx.DefaultPagination()); err == nil {
		t.Fatal("expected forbidden without reporting.purchase.view")
	}
	if _, err := svc.PurchaseDocuments(context.Background(), 1,
		capsWith(PermPurchase, "purchasing.purchase_receipt.view"), filter, httpx.DefaultPagination()); err != nil {
		t.Fatalf("PurchaseDocuments: %v", err)
	}
	if len(fake.lastDocTypes) != 1 || fake.lastDocTypes[0].Code != DocPurchaseReceipt {
		t.Fatalf("unexpected purchase types: %+v", fake.lastDocTypes)
	}
}

func TestReceivablesGateAndOverdueDays(t *testing.T) {
	fake := &fakeStore{
		receivables: []ReceivableRow{{
			ID: 7, DocNo: "AR-1", DocType: DocSalesDelivery,
			DocDate:  time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC),
			Customer: "客户A", TotalAmount: decimal.NewFromInt(100), PaidAmount: decimal.NewFromInt(40),
			DebtAmount: decimal.NewFromInt(60),
			DueDate:    time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC),
			Status:     "APPROVED",
		}},
		receivableTotals: ReceivablesTotals{
			OpenAmount: decimal.NewFromInt(60), OpenCount: 1,
			OverdueAmount: decimal.NewFromInt(60), OverdueCount: 1,
		},
	}
	svc := newTestService(fake)

	if _, err := svc.Receivables(context.Background(), 1, capsWith(PermSales), ReceivableFilter{}, httpx.DefaultPagination()); err == nil {
		t.Fatal("expected forbidden without finance.ar_ap.view")
	}
	out, err := svc.Receivables(context.Background(), 1, capsWith(PermARAP), ReceivableFilter{}, httpx.DefaultPagination())
	if err != nil {
		t.Fatalf("Receivables: %v", err)
	}
	if out.AsOf != "2026-11-28" {
		t.Fatalf("unexpected as_of: %s", out.AsOf)
	}
	if len(out.Items) != 1 || out.Items[0].OverdueDays != 8 || out.Items[0].DueDate != "2026-11-20" ||
		out.Items[0].DebtAmount != "60.0000" {
		t.Fatalf("unexpected receivable row: %+v", out.Items)
	}
	if out.Totals.OpenAmount != "60.0000" || out.Totals.OpenCount != 1 || out.Totals.OverdueCount != 1 {
		t.Fatalf("unexpected receivable totals: %+v", out.Totals)
	}
}

func TestStockAlertsGateShortageAndScope(t *testing.T) {
	fake := &fakeStore{
		stockAlerts: []StockAlertRow{{
			ProductID: 5, ProductCode: "P1", ProductName: "产品",
			SafeStock: decimal.NewFromInt(10), CurrentQty: decimal.NewFromInt(3), UnitName: "个",
		}},
		alertCount: 1,
	}
	svc := newTestService(fake)

	if _, err := svc.StockAlerts(context.Background(), 1, capsWith(PermView), StockAlertFilter{}, httpx.DefaultPagination()); err == nil {
		t.Fatal("expected forbidden without reporting.stock.view")
	}
	out, err := svc.StockAlerts(context.Background(), 1, capsWith(PermStock), StockAlertFilter{}, httpx.DefaultPagination())
	if err != nil {
		t.Fatalf("StockAlerts: %v", err)
	}
	if len(out.Items) != 1 || out.Items[0].Shortage != "7.000000" ||
		out.Items[0].CurrentQty != "3.000000" || out.Items[0].SafeStock != "10.000000" {
		t.Fatalf("unexpected stock alert: %+v", out.Items)
	}
	if out.Totals.AlertCount != 1 || out.Pagination.Total != 1 {
		t.Fatalf("unexpected stock alert totals: %+v", out.Totals)
	}

	scoped := &fakeStore{alertCount: 9}
	scopedSvc := newTestService(scoped)
	caps := &authx.Capabilities{
		Permissions: []string{PermStock},
		DataScopes: map[string]authx.DataScope{
			"inventory.stock": {Type: "CUSTOM", WarehouseIDs: []string{"10"}},
		},
	}
	out, err = scopedSvc.StockAlerts(context.Background(), 1, caps, StockAlertFilter{WarehouseID: 99}, httpx.DefaultPagination())
	if err != nil {
		t.Fatalf("StockAlerts out-of-scope warehouse: %v", err)
	}
	if len(out.Items) != 0 || out.Totals.AlertCount != 0 || scoped.calls != 0 {
		t.Fatalf("out-of-scope warehouse must not be queried: %+v calls=%d", out, scoped.calls)
	}
}

func TestWorkOrdersGateProgressAndOverdue(t *testing.T) {
	plannedEnd := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	fake := &fakeStore{
		workOrderRows: []WorkOrderRow{{
			ID: 9, DocNo: "WO-1", ProductCode: "P1", ProductName: "产品", UnitName: "个",
			PlannedQty: decimal.NewFromInt(10), CompletedQty: decimal.NewFromInt(4),
			Status: "IN_PROGRESS", PlannedEnd: &plannedEnd,
		}},
		workOrderTotals: WorkOrderTotals{Open: 1, InProgress: 1, Overdue: 1},
	}
	svc := newTestService(fake)

	if _, err := svc.WorkOrders(context.Background(), 1, capsWith(PermView), WorkOrderFilter{}, httpx.DefaultPagination()); err == nil {
		t.Fatal("expected forbidden without manufacturing.work_order.view")
	}
	out, err := svc.WorkOrders(context.Background(), 1, capsWith(PermWorkOrder), WorkOrderFilter{}, httpx.DefaultPagination())
	if err != nil {
		t.Fatalf("WorkOrders: %v", err)
	}
	if len(out.Items) != 1 {
		t.Fatalf("unexpected work orders: %+v", out.Items)
	}
	item := out.Items[0]
	if item.ProgressPercent != 40 || !item.Overdue || item.OverdueDays != 8 ||
		item.PlannedFinish == nil || *item.PlannedFinish != "2026-11-20" {
		t.Fatalf("unexpected work order row: %+v", item)
	}
	if out.Totals.OpenCount != 1 || out.Totals.InProgressCount != 1 || out.Totals.OverdueCount != 1 {
		t.Fatalf("unexpected work order totals: %+v", out.Totals)
	}
}

func TestCashAccountsPayablesGating(t *testing.T) {
	fake := &fakeStore{
		cashAccounts: []CashAccountRow{{ID: 1, Name: "现金", AccountType: "CASH", Balance: decimal.NewFromInt(1000)}},
		cashTotal:    decimal.NewFromInt(1000),
		arap:         map[string]BalanceSummary{"AP": {OpenAmount: "200.0000", OpenCount: 1}},
	}
	svc := newTestService(fake)

	if _, err := svc.CashAccounts(context.Background(), 1, capsWith(PermView)); err == nil {
		t.Fatal("expected forbidden without finance.account.view")
	}
	out, err := svc.CashAccounts(context.Background(), 1, capsWith(PermAccounts))
	if err != nil {
		t.Fatalf("CashAccounts: %v", err)
	}
	if len(out.Accounts) != 1 || out.Accounts[0].Balance != "1000.0000" ||
		out.Totals.TotalBalance != "1000.0000" || out.Totals.Payables != nil || out.Totals.NetCash != "1000.0000" {
		t.Fatalf("unexpected cash accounts without AR/AP permission: %+v", out)
	}

	out, err = svc.CashAccounts(context.Background(), 1, capsWith(PermAccounts, PermARAP))
	if err != nil {
		t.Fatalf("CashAccounts with AR/AP: %v", err)
	}
	if out.Totals.Payables == nil || *out.Totals.Payables != "200.0000" || out.Totals.NetCash != "800.0000" {
		t.Fatalf("unexpected payables/net cash: %+v", out.Totals)
	}
}

func TestProgressPercent(t *testing.T) {
	cases := []struct {
		completed, planned string
		want               int
	}{
		{"0", "10", 0},
		{"4", "10", 40},
		{"10", "10", 100},
		{"12", "10", 100},
		{"1", "0", 100},
		{"0", "0", 0},
	}
	for _, tc := range cases {
		completed, _ := decimal.NewFromString(tc.completed)
		planned, _ := decimal.NewFromString(tc.planned)
		if got := progressPercent(completed, planned); got != tc.want {
			t.Fatalf("progressPercent(%s,%s)=%d want %d", tc.completed, tc.planned, got, tc.want)
		}
	}
}
