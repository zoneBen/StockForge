package dashboard

import (
	"time"

	"github.com/shopspring/decimal"
)

// scopedDocType pairs a document type with the caller's resolved data scope for
// that type. It mirrors how Summary resolves warehouse/partner scopes per
// document type before aggregating.
type scopedDocType struct {
	Code                string
	WarehouseIDs        []string
	WarehouseRestricted bool
	PartnerIDs          []string
	PartnerRestricted   bool
}

// DocumentListFilter is the validated filter for sales/purchase drill-downs.
type DocumentListFilter struct {
	From      time.Time
	To        time.Time
	PartnerID int64
	Q         string
}

// ReceivableFilter is the validated filter for the open-AR drill-down.
type ReceivableFilter struct {
	Q string
}

// StockAlertFilter is the validated filter for the low-stock drill-down.
type StockAlertFilter struct {
	Q           string
	WarehouseID int64
}

// WorkOrderFilter is the validated filter for the work-order drill-down.
type WorkOrderFilter struct {
	Q string
}

// DocumentRow is one raw sales/purchase document row.
type DocumentRow struct {
	ID            int64
	DocNo         string
	DocType       string
	DocDate       time.Time
	PartnerName   string
	WarehouseName string
	TotalAmount   decimal.Decimal
	DebtAmount    decimal.Decimal
	Status        string
}

// DocumentTotals aggregates the whole filtered document set.
type DocumentTotals struct {
	Amount decimal.Decimal
	Count  int64
}

// ReceivableRow is one open receivable bill.
type ReceivableRow struct {
	ID          int64
	DocNo       string
	DocType     string
	DocDate     time.Time
	Customer    string
	TotalAmount decimal.Decimal
	PaidAmount  decimal.Decimal
	DebtAmount  decimal.Decimal
	DueDate     time.Time
	Status      string
}

// ReceivablesTotals aggregates the whole open-AR set.
type ReceivablesTotals struct {
	OpenAmount    decimal.Decimal
	OpenCount     int64
	OverdueAmount decimal.Decimal
	OverdueCount  int64
}

// StockAlertRow is one product-level low-stock position. SKU and warehouse are
// null because alerts aggregate across the scoped warehouses (the same
// definition Summary uses for low_stock_count).
type StockAlertRow struct {
	ProductID     int64
	ProductCode   string
	ProductName   string
	Spec          *string
	SKU           *string
	WarehouseID   *string
	WarehouseName *string
	CurrentQty    decimal.Decimal
	SafeStock     decimal.Decimal
	UnitName      string
}

// WorkOrderRow is one open/in-progress work order.
type WorkOrderRow struct {
	ID           int64
	DocNo        string
	ProductCode  string
	ProductName  string
	UnitName     string
	PlannedQty   decimal.Decimal
	CompletedQty decimal.Decimal
	Status       string
	PlannedEnd   *time.Time
}

// WorkOrderTotals aggregates the filtered open work orders.
type WorkOrderTotals struct {
	Open       int64
	InProgress int64
	Overdue    int64
}

// CashAccountRow is one enabled finance account.
type CashAccountRow struct {
	ID          int64
	Name        string
	AccountType string
	Balance     decimal.Decimal
}

/* ------------------------------------------------------------------ */
/* Public DTOs                                                        */
/* ------------------------------------------------------------------ */

// DashboardPaginationDTO carries the page window of a drill-down list. Pagination lives
// inside data because these payloads also carry a totals block.
type DashboardPaginationDTO struct {
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
	Total    int64 `json:"total"`
}

// DashboardDocumentDTO is one sales/purchase document row.
type DashboardDocumentDTO struct {
	ID            string `json:"id"`
	DocNo         string `json:"doc_no"`
	DocType       string `json:"doc_type"`
	DocDate       string `json:"doc_date"`
	PartnerName   string `json:"partner_name"`
	WarehouseName string `json:"warehouse_name"`
	TotalAmount   string `json:"total_amount"`
	DebtAmount    string `json:"debt_amount"`
	Status        string `json:"status"`
}

// DashboardDocumentTotalsDTO is the amount/count block for a document drill-down.
type DashboardDocumentTotalsDTO struct {
	Amount string `json:"amount"`
	Count  int64  `json:"count"`
}

// DashboardDocumentPageDTO is the sales-documents / purchase-documents payload.
type DashboardDocumentPageDTO struct {
	Period     PeriodDTO                  `json:"period"`
	Items      []DashboardDocumentDTO     `json:"items"`
	Totals     DashboardDocumentTotalsDTO `json:"totals"`
	Pagination DashboardPaginationDTO     `json:"pagination"`
}

// DashboardReceivableDTO is one open AR bill.
type DashboardReceivableDTO struct {
	ID          string `json:"id"`
	DocNo       string `json:"doc_no"`
	DocType     string `json:"doc_type"`
	DocDate     string `json:"doc_date"`
	Customer    string `json:"customer"`
	TotalAmount string `json:"total_amount"`
	PaidAmount  string `json:"paid_amount"`
	DebtAmount  string `json:"debt_amount"`
	DueDate     string `json:"due_date"`
	OverdueDays int64  `json:"overdue_days"`
	Status      string `json:"status"`
}

// DashboardReceivablesTotalsDTO is the open/overdue block for receivables.
type DashboardReceivablesTotalsDTO struct {
	OpenAmount    string `json:"open_amount"`
	OpenCount     int64  `json:"open_count"`
	OverdueAmount string `json:"overdue_amount"`
	OverdueCount  int64  `json:"overdue_count"`
}

// DashboardReceivablesPageDTO is the receivables drill-down payload.
type DashboardReceivablesPageDTO struct {
	AsOf       string                        `json:"as_of"`
	Items      []DashboardReceivableDTO      `json:"items"`
	Totals     DashboardReceivablesTotalsDTO `json:"totals"`
	Pagination DashboardPaginationDTO        `json:"pagination"`
}

// DashboardStockAlertDTO is one product-level low-stock alert.
type DashboardStockAlertDTO struct {
	ProductID     string  `json:"product_id"`
	ProductCode   string  `json:"product_code"`
	ProductName   string  `json:"product_name"`
	Spec          *string `json:"spec"`
	SKU           *string `json:"sku"`
	WarehouseID   *string `json:"warehouse_id"`
	WarehouseName *string `json:"warehouse_name"`
	CurrentQty    string  `json:"current_qty"`
	SafeStock     string  `json:"safe_stock"`
	Shortage      string  `json:"shortage"`
	Unit          string  `json:"unit"`
}

// DashboardStockAlertsTotalsDTO is the alert-count block.
type DashboardStockAlertsTotalsDTO struct {
	AlertCount int64 `json:"alert_count"`
}

// DashboardStockAlertsPageDTO is the stock-alerts drill-down payload.
type DashboardStockAlertsPageDTO struct {
	Items      []DashboardStockAlertDTO      `json:"items"`
	Totals     DashboardStockAlertsTotalsDTO `json:"totals"`
	Pagination DashboardPaginationDTO        `json:"pagination"`
}

// DashboardWorkOrderDTO is one open/in-progress work order.
type DashboardWorkOrderDTO struct {
	ID              string  `json:"id"`
	DocNo           string  `json:"doc_no"`
	ProductCode     string  `json:"product_code"`
	ProductName     string  `json:"product_name"`
	Unit            string  `json:"unit"`
	PlannedQty      string  `json:"planned_qty"`
	CompletedQty    string  `json:"completed_qty"`
	ProgressPercent int     `json:"progress_percent"`
	Status          string  `json:"status"`
	PlannedFinish   *string `json:"planned_finish"`
	Overdue         bool    `json:"overdue"`
	OverdueDays     int64   `json:"overdue_days"`
}

// DashboardWorkOrdersTotalsDTO is the open/in-progress/overdue block.
type DashboardWorkOrdersTotalsDTO struct {
	OpenCount       int64 `json:"open_count"`
	InProgressCount int64 `json:"in_progress_count"`
	OverdueCount    int64 `json:"overdue_count"`
}

// DashboardWorkOrdersPageDTO is the work-orders drill-down payload.
type DashboardWorkOrdersPageDTO struct {
	AsOf       string                       `json:"as_of"`
	Items      []DashboardWorkOrderDTO      `json:"items"`
	Totals     DashboardWorkOrdersTotalsDTO `json:"totals"`
	Pagination DashboardPaginationDTO       `json:"pagination"`
}

// DashboardCashAccountDTO is one enabled finance account.
type DashboardCashAccountDTO struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	AccountType string `json:"account_type"`
	Balance     string `json:"balance"`
}

// DashboardCashAccountsTotalsDTO is the balance/payables/net-cash block.
type DashboardCashAccountsTotalsDTO struct {
	TotalBalance string  `json:"total_balance"`
	Payables     *string `json:"payables"`
	NetCash      string  `json:"net_cash"`
}

// DashboardCashAccountsDTO is the cash-accounts drill-down payload.
type DashboardCashAccountsDTO struct {
	AsOf     string                         `json:"as_of"`
	Accounts []DashboardCashAccountDTO      `json:"accounts"`
	Totals   DashboardCashAccountsTotalsDTO `json:"totals"`
}
