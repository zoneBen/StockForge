// Package dashboard implements the M4-B workbench: period KPIs, daily trends
// and the todo center. Every aggregate is scoped and permission-gated so a
// masked user never receives money totals they cannot see elsewhere.
package dashboard

import (
	"time"

	"github.com/shopspring/decimal"
)

// Permission codes used by the dashboard.
const (
	PermView     = "reporting.dashboard.view"
	PermSales    = "reporting.sales.view"
	PermPurchase = "reporting.purchase.view"
	PermStock    = "reporting.stock.view"

	PermARAP      = "finance.ar_ap.view"
	PermAccounts  = "finance.account.view"
	PermWorkOrder = "manufacturing.work_order.view"
	PermStockCost = "inventory.stock.view_cost"
)

// Document types used in aggregates.
const (
	DocSalesDelivery   = "SALES_DELIVERY"
	DocSalesReturn     = "SALES_RETURN"
	DocRetailSale      = "RETAIL_SALE"
	DocRetailReturn    = "RETAIL_RETURN"
	DocPurchaseReceipt = "PURCHASE_RECEIPT"
	DocPurchaseReturn  = "PURCHASE_RETURN"
)

// docType describes one document type and its data-scope resource.
type docType struct {
	Code     string
	Resource string
}

var (
	salesTypes = []docType{
		{Code: DocSalesDelivery, Resource: "sales.sales_delivery"},
		{Code: DocRetailSale, Resource: "sales.retail_sale"},
	}
	salesReturnTypes = []docType{
		{Code: DocSalesReturn, Resource: "sales.sales_return"},
		{Code: DocRetailReturn, Resource: "sales.retail_return"},
	}
	purchaseTypes       = []docType{{Code: DocPurchaseReceipt, Resource: "purchasing.purchase_receipt"}}
	purchaseReturnTypes = []docType{{Code: DocPurchaseReturn, Resource: "purchasing.purchase_return"}}
)

// allDocTypes is used by the todo center to discover pending approvals and
// drafts with the caller's per-type permissions.
var allDocTypes = []docType{
	{Code: DocPurchaseReceipt, Resource: "purchasing.purchase_receipt"},
	{Code: DocPurchaseReturn, Resource: "purchasing.purchase_return"},
	{Code: "SALES_ORDER", Resource: "sales.sales_order"},
	{Code: DocSalesDelivery, Resource: "sales.sales_delivery"},
	{Code: DocSalesReturn, Resource: "sales.sales_return"},
	{Code: "TRANSFER", Resource: "inventory.transfer"},
	{Code: "STOCKTAKE_ENTRY", Resource: "inventory.stocktake"},
	{Code: "STOCKTAKE_ADJUST", Resource: "inventory.stocktake"},
	{Code: "OTHER_IN", Resource: "inventory.other_in"},
	{Code: "OTHER_OUT", Resource: "inventory.other_out"},
	{Code: DocRetailSale, Resource: "sales.retail_sale"},
	{Code: DocRetailReturn, Resource: "sales.retail_return"},
}

// PeriodDTO is the inclusive date range of a report.
type PeriodDTO struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// SalesSummary is the period sales picture.
type SalesSummary struct {
	Amount       string `json:"amount"`
	DocCount     int64  `json:"doc_count"`
	RetailAmount string `json:"retail_amount"`
	RetailCount  int64  `json:"retail_count"`
	ReturnAmount string `json:"return_amount"`
	DebtAmount   string `json:"debt_amount"`
}

// PurchaseSummary is the period purchasing picture.
type PurchaseSummary struct {
	Amount       string `json:"amount"`
	DocCount     int64  `json:"doc_count"`
	ReturnAmount string `json:"return_amount"`
}

// BalanceSummary is the current AR or AP position.
type BalanceSummary struct {
	OpenAmount    string `json:"open_amount"`
	OpenCount     int64  `json:"open_count"`
	OverdueAmount string `json:"overdue_amount"`
	OverdueCount  int64  `json:"overdue_count"`
}

// StockSummary is the scoped inventory position. StockValue is null when the
// caller lacks inventory.stock.view_cost.
type StockSummary struct {
	SKUCount      int64   `json:"sku_count"`
	LowStockCount int64   `json:"low_stock_count"`
	StockValue    *string `json:"stock_value"`
}

// ManufacturingSummary is the scoped work-order picture.
type ManufacturingSummary struct {
	OpenCount         int64 `json:"open_count"`
	InProgressCount   int64 `json:"in_progress_count"`
	OverdueCount      int64 `json:"overdue_count"`
	CompletedInPeriod int64 `json:"completed_in_period"`
}

// CashSummary is the scoped account balance. NetBalance subtracts open
// payables when the caller may see them; otherwise it equals Balance.
type CashSummary struct {
	Balance    string  `json:"balance"`
	Payables   *string `json:"payables"`
	NetBalance string  `json:"net_balance"`
}

// SummaryDTO is the dashboard KPI payload. A null section means the caller
// lacks the permission for that domain.
type SummaryDTO struct {
	Period        PeriodDTO             `json:"period"`
	Sales         *SalesSummary         `json:"sales"`
	Purchases     *PurchaseSummary      `json:"purchases"`
	Receivables   *BalanceSummary       `json:"receivables"`
	Payables      *BalanceSummary       `json:"payables"`
	Stock         *StockSummary         `json:"stock"`
	Manufacturing *ManufacturingSummary `json:"manufacturing"`
	Cash          *CashSummary          `json:"cash"`
	GeneratedAt   string                `json:"generated_at"`
}

// TrendPoint is one day of one series.
type TrendPoint struct {
	Date  string `json:"date"`
	Value string `json:"value"`
}

// TrendSeries is one named daily series.
type TrendSeries struct {
	Code   string       `json:"code"`
	Label  string       `json:"label"`
	Total  string       `json:"total"`
	Points []TrendPoint `json:"points"`
}

// TrendsDTO is the daily trend payload.
type TrendsDTO struct {
	Period      PeriodDTO     `json:"period"`
	Series      []TrendSeries `json:"series"`
	GeneratedAt string        `json:"generated_at"`
}

// TodoItem is one actionable category in the todo center.
type TodoItem struct {
	Code     string  `json:"code"`
	Title    string  `json:"title"`
	Detail   string  `json:"detail"`
	Count    int64   `json:"count"`
	Amount   *string `json:"amount"`
	Severity string  `json:"severity"`
	Link     string  `json:"link"`
}

// TodosDTO is the todo center payload.
type TodosDTO struct {
	Items       []TodoItem `json:"items"`
	GeneratedAt string     `json:"generated_at"`
}

// aggregate is one SUM/COUNT over a document type or date range.
type aggregate struct {
	Amount decimal.Decimal
	Debt   decimal.Decimal
	Count  int64
}

// dailyAggregate is one day of SUM/COUNT.
type dailyAggregate struct {
	Date   time.Time
	Amount decimal.Decimal
	Count  int64
}
