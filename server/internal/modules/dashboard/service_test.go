package dashboard

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/authx"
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
