package dashboard

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/scope"
)

// queryStore is the read surface the service needs. It is an interface so the
// permission/aggregation rules can be unit tested without MySQL.
type queryStore interface {
	DocAggregate(ctx context.Context, tenantID int64, dt docType, from, to time.Time, warehouseIDs []string, whRestricted bool, partnerIDs []string, pRestricted bool) (aggregate, error)
	DocDaily(ctx context.Context, tenantID int64, dt docType, from, to time.Time, warehouseIDs []string, whRestricted bool, partnerIDs []string, pRestricted bool) ([]dailyAggregate, error)
	DocStatusCount(ctx context.Context, tenantID int64, dt docType, status string, warehouseIDs []string, whRestricted bool, partnerIDs []string, pRestricted bool) (int64, error)
	ARAPPosition(ctx context.Context, tenantID int64, family string, partnerIDs []string, restricted bool, today time.Time) (BalanceSummary, error)
	StockCounts(ctx context.Context, tenantID int64, warehouseIDs []string, restricted bool) (skuCount, lowStockCount int64, value decimal.Decimal, err error)
	WorkOrderCounts(ctx context.Context, tenantID int64, warehouseIDs []string, restricted bool, from, to, today time.Time) (open, inProgress, overdue, completed int64, err error)
	AccountBalance(ctx context.Context, tenantID int64, accountIDs []string, restricted bool) (decimal.Decimal, error)

	ListDocuments(ctx context.Context, tenantID int64, types []scopedDocType, f DocumentListFilter, page httpx.Pagination) ([]DocumentRow, DocumentTotals, error)
	OpenReceivables(ctx context.Context, tenantID int64, f ReceivableFilter, partnerIDs []string, restricted bool, today time.Time, page httpx.Pagination) ([]ReceivableRow, ReceivablesTotals, error)
	StockAlerts(ctx context.Context, tenantID int64, f StockAlertFilter, warehouseIDs []string, restricted bool, page httpx.Pagination) ([]StockAlertRow, int64, error)
	OpenWorkOrders(ctx context.Context, tenantID int64, f WorkOrderFilter, warehouseIDs []string, restricted bool, today time.Time, page httpx.Pagination) ([]WorkOrderRow, WorkOrderTotals, error)
	CashAccounts(ctx context.Context, tenantID int64, accountIDs []string, restricted bool) ([]CashAccountRow, decimal.Decimal, error)
}

// Service assembles permission-gated dashboard payloads.
type Service struct {
	store queryStore
	now   func() time.Time
}

// NewService builds the dashboard service.
func NewService(store *Store) *Service {
	return &Service{store: store, now: func() time.Time { return time.Now().UTC() }}
}

// Summary returns the KPI board. Sections the caller cannot see are null.
func (s *Service) Summary(ctx context.Context, tenantID int64, caps *authx.Capabilities, from, to time.Time) (*SummaryDTO, error) {
	if caps == nil {
		return nil, apperr.Unauthorized("authentication required")
	}
	out := &SummaryDTO{
		Period:      PeriodDTO{From: formatDate(from), To: formatDate(to)},
		GeneratedAt: s.now().Format(time.RFC3339),
	}

	if caps.Has(PermSales) {
		amount, count, debt, err := s.sumTypes(ctx, tenantID, caps, salesTypes, from, to)
		if err != nil {
			return nil, err
		}
		retail, retailCount, _, err := s.sumTypes(ctx, tenantID, caps, []docType{salesTypes[1]}, from, to)
		if err != nil {
			return nil, err
		}
		returned, _, _, err := s.sumTypes(ctx, tenantID, caps, salesReturnTypes, from, to)
		if err != nil {
			return nil, err
		}
		out.Sales = &SalesSummary{
			Amount:       dec.FormatAmount(amount),
			DocCount:     count,
			RetailAmount: dec.FormatAmount(retail),
			RetailCount:  retailCount,
			ReturnAmount: dec.FormatAmount(returned),
			DebtAmount:   dec.FormatAmount(debt),
		}
	}

	if caps.Has(PermPurchase) {
		amount, count, _, err := s.sumTypes(ctx, tenantID, caps, purchaseTypes, from, to)
		if err != nil {
			return nil, err
		}
		returned, _, _, err := s.sumTypes(ctx, tenantID, caps, purchaseReturnTypes, from, to)
		if err != nil {
			return nil, err
		}
		out.Purchases = &PurchaseSummary{
			Amount:       dec.FormatAmount(amount),
			DocCount:     count,
			ReturnAmount: dec.FormatAmount(returned),
		}
	}

	if caps.Has(PermARAP) {
		partnerIDs, restricted := scope.PartnerIDs(caps, "finance.ar_ap")
		today := truncateDate(s.now())
		ar, err := s.store.ARAPPosition(ctx, tenantID, "AR", partnerIDs, restricted, today)
		if err != nil {
			return nil, apperr.Internal("internal server error").WithCause(err)
		}
		ap, err := s.store.ARAPPosition(ctx, tenantID, "AP", partnerIDs, restricted, today)
		if err != nil {
			return nil, apperr.Internal("internal server error").WithCause(err)
		}
		out.Receivables = &ar
		out.Payables = &ap
	}

	if caps.Has(PermStock) {
		warehouseIDs, restricted := scope.WarehouseIDs(caps, "inventory.stock")
		skuCount, lowCount, value, err := s.store.StockCounts(ctx, tenantID, warehouseIDs, restricted)
		if err != nil {
			return nil, apperr.Internal("internal server error").WithCause(err)
		}
		stock := &StockSummary{SKUCount: skuCount, LowStockCount: lowCount}
		if caps.Has(PermStockCost) {
			formatted := dec.FormatAmount(value)
			stock.StockValue = &formatted
		}
		out.Stock = stock
	}

	if caps.Has(PermWorkOrder) {
		warehouseIDs, restricted := scope.WarehouseIDs(caps, "manufacturing.work_order")
		today := truncateDate(s.now())
		open, inProgress, overdue, completed, err := s.store.WorkOrderCounts(
			ctx, tenantID, warehouseIDs, restricted, from, to, today)
		if err != nil {
			return nil, apperr.Internal("internal server error").WithCause(err)
		}
		out.Manufacturing = &ManufacturingSummary{
			OpenCount:         open,
			InProgressCount:   inProgress,
			OverdueCount:      overdue,
			CompletedInPeriod: completed,
		}
	}

	if caps.Has(PermAccounts) {
		accountIDs, restricted := scope.AccountIDs(caps, "finance.account")
		balance, err := s.store.AccountBalance(ctx, tenantID, accountIDs, restricted)
		if err != nil {
			return nil, apperr.Internal("internal server error").WithCause(err)
		}
		cash := &CashSummary{
			Balance:    dec.FormatAmount(balance),
			NetBalance: dec.FormatAmount(balance),
		}
		if out.Payables != nil {
			payables := out.Payables.OpenAmount
			if payable, parseErr := dec.Parse(payables); parseErr == nil {
				net := dec.Round(balance.Sub(payable), dec.ScaleAmount)
				cash.NetBalance = dec.FormatAmount(net)
			}
			cash.Payables = &payables
		}
		out.Cash = cash
	}
	return out, nil
}

// Trends returns daily series for the allowed domains. Only series the caller
// may read are present; an empty result means no reporting permission.
func (s *Service) Trends(ctx context.Context, tenantID int64, caps *authx.Capabilities, days int, to time.Time) (*TrendsDTO, error) {
	if caps == nil {
		return nil, apperr.Unauthorized("authentication required")
	}
	to = truncateDate(to)
	from := to.AddDate(0, 0, -(days - 1))
	dto := &TrendsDTO{
		Period:      PeriodDTO{From: formatDate(from), To: formatDate(to)},
		Series:      make([]TrendSeries, 0, 3),
		GeneratedAt: s.now().Format(time.RFC3339),
	}

	if caps.Has(PermSales) {
		salesDaily, err := s.dailyTypes(ctx, tenantID, caps, salesTypes, from, to)
		if err != nil {
			return nil, err
		}
		retailDaily, err := s.dailyTypes(ctx, tenantID, caps, []docType{salesTypes[1]}, from, to)
		if err != nil {
			return nil, err
		}
		dto.Series = append(dto.Series, buildSeries("SALES", "销售额", salesDaily, from, days))
		dto.Series = append(dto.Series, buildSeries("RETAIL", "零售额", retailDaily, from, days))
	}

	if caps.Has(PermPurchase) {
		purchaseDaily, err := s.dailyTypes(ctx, tenantID, caps, purchaseTypes, from, to)
		if err != nil {
			return nil, err
		}
		dto.Series = append(dto.Series, buildSeries("PURCHASES", "采购额", purchaseDaily, from, days))
	}

	if len(dto.Series) == 0 {
		return nil, apperr.Forbidden("missing reporting permission")
	}
	return dto, nil
}

// Todos returns the actionable categories the caller may see.
func (s *Service) Todos(ctx context.Context, tenantID int64, caps *authx.Capabilities) (*TodosDTO, error) {
	if caps == nil {
		return nil, apperr.Unauthorized("authentication required")
	}
	out := &TodosDTO{
		Items:       make([]TodoItem, 0, 6),
		GeneratedAt: s.now().Format(time.RFC3339),
	}

	pending, err := s.pendingTodos(ctx, tenantID, caps, "SUBMITTED")
	if err != nil {
		return nil, err
	}
	out.Items = append(out.Items, pending)
	drafts, err := s.pendingTodos(ctx, tenantID, caps, "DRAFT")
	if err != nil {
		return nil, err
	}
	out.Items = append(out.Items, drafts)

	if caps.Has(PermStock) {
		warehouseIDs, restricted := scope.WarehouseIDs(caps, "inventory.stock")
		_, lowCount, _, err := s.store.StockCounts(ctx, tenantID, warehouseIDs, restricted)
		if err != nil {
			return nil, apperr.Internal("internal server error").WithCause(err)
		}
		out.Items = append(out.Items, TodoItem{
			Code:     "LOW_STOCK",
			Title:    "库存低于安全库存",
			Detail:   "按商品汇总后低于安全库存的商品数",
			Count:    lowCount,
			Severity: "danger",
			Link:     "/dashboard/stock-alerts",
		})
	}

	if caps.Has(PermARAP) {
		partnerIDs, restricted := scope.PartnerIDs(caps, "finance.ar_ap")
		today := truncateDate(s.now())
		for _, family := range []string{"AR", "AP"} {
			position, err := s.store.ARAPPosition(ctx, tenantID, family, partnerIDs, restricted, today)
			if err != nil {
				return nil, apperr.Internal("internal server error").WithCause(err)
			}
			item := TodoItem{
				Code:     "OVERDUE_" + family,
				Title:    map[string]string{"AR": "逾期应收", "AP": "逾期应付"}[family],
				Detail:   "超过约定账期仍未结清的单据",
				Count:    position.OverdueCount,
				Severity: map[string]string{"AR": "danger", "AP": "warning"}[family],
				Link:     "/finance/ar-ap?type=" + family,
			}
			if position.OverdueCount > 0 {
				amount := position.OverdueAmount
				item.Amount = &amount
			}
			out.Items = append(out.Items, item)
		}
	}

	if caps.Has(PermWorkOrder) {
		warehouseIDs, restricted := scope.WarehouseIDs(caps, "manufacturing.work_order")
		today := truncateDate(s.now())
		_, _, overdue, _, err := s.store.WorkOrderCounts(
			ctx, tenantID, warehouseIDs, restricted, today, today, today)
		if err != nil {
			return nil, apperr.Internal("internal server error").WithCause(err)
		}
		out.Items = append(out.Items, TodoItem{
			Code:     "WORK_ORDER_DUE",
			Title:    "工作单交期已过",
			Detail:   "计划完工日早于今天且尚未完成/关闭",
			Count:    overdue,
			Severity: "warning",
			Link:     "/dashboard/work-orders",
		})
	}
	return out, nil
}

// pendingTodos aggregates one status (SUBMITTED or DRAFT) across the document
// types the caller can see; approvals additionally require the approve action.
func (s *Service) pendingTodos(ctx context.Context, tenantID int64, caps *authx.Capabilities, status string) (TodoItem, error) {
	total := int64(0)
	parts := make([]string, 0, 4)
	firstLink := ""
	for _, dt := range allDocTypes {
		permission := dt.Resource + ".view"
		if status == "SUBMITTED" {
			permission = dt.Resource + ".approve"
		}
		if !caps.Has(permission) {
			continue
		}
		warehouseIDs, whRestricted := scope.WarehouseIDs(caps, dt.Resource)
		partnerIDs, pRestricted := scope.PartnerIDs(caps, dt.Resource)
		count, err := s.store.DocStatusCount(ctx, tenantID, dt, status, warehouseIDs, whRestricted, partnerIDs, pRestricted)
		if err != nil {
			return TodoItem{}, apperr.Internal("internal server error").WithCause(err)
		}
		if count == 0 {
			continue
		}
		total += count
		if len(parts) < 4 {
			parts = append(parts, fmt.Sprintf("%s %d", docLabel(dt.Code), count))
		}
		if firstLink == "" {
			firstLink = "/documents?doc_type=" + dt.Code + "&status=" + status
		}
	}

	code, title, severity := "DRAFTS", "草稿单据", "info"
	if status == "SUBMITTED" {
		code, title, severity = "PENDING_APPROVAL", "待审核单据", "warning"
	}
	detail := "暂无待审核单据"
	if status == "DRAFT" {
		detail = "尚未提交的单据"
	}
	if len(parts) > 0 {
		detail = strings.Join(parts, " · ")
	}
	link := firstLink
	if link == "" {
		link = "/documents?status=" + status
	}
	return TodoItem{
		Code:     code,
		Title:    title,
		Detail:   detail,
		Count:    total,
		Severity: severity,
		Link:     link,
	}, nil
}

func (s *Service) sumTypes(ctx context.Context, tenantID int64, caps *authx.Capabilities, types []docType, from, to time.Time) (decimal.Decimal, int64, decimal.Decimal, error) {
	total := aggregate{Amount: decimal.Zero, Debt: decimal.Zero}
	for _, dt := range types {
		warehouseIDs, whRestricted := scope.WarehouseIDs(caps, dt.Resource)
		partnerIDs, pRestricted := scope.PartnerIDs(caps, dt.Resource)
		part, err := s.store.DocAggregate(ctx, tenantID, dt, from, to, warehouseIDs, whRestricted, partnerIDs, pRestricted)
		if err != nil {
			return decimal.Zero, 0, decimal.Zero, apperr.Internal("internal server error").WithCause(err)
		}
		total.Amount = total.Amount.Add(part.Amount)
		total.Debt = total.Debt.Add(part.Debt)
		total.Count += part.Count
	}
	return total.Amount, total.Count, total.Debt, nil
}

func (s *Service) dailyTypes(ctx context.Context, tenantID int64, caps *authx.Capabilities, types []docType, from, to time.Time) (map[string]decimal.Decimal, error) {
	out := make(map[string]decimal.Decimal, 31)
	for _, dt := range types {
		warehouseIDs, whRestricted := scope.WarehouseIDs(caps, dt.Resource)
		partnerIDs, pRestricted := scope.PartnerIDs(caps, dt.Resource)
		rows, err := s.store.DocDaily(ctx, tenantID, dt, from, to, warehouseIDs, whRestricted, partnerIDs, pRestricted)
		if err != nil {
			return nil, apperr.Internal("internal server error").WithCause(err)
		}
		for _, row := range rows {
			key := formatDate(row.Date)
			out[key] = out[key].Add(row.Amount)
		}
	}
	return out, nil
}

func buildSeries(code, label string, daily map[string]decimal.Decimal, from time.Time, days int) TrendSeries {
	points := make([]TrendPoint, 0, days)
	total := decimal.Zero
	for i := 0; i < days; i++ {
		day := from.AddDate(0, 0, i)
		value := daily[formatDate(day)]
		total = total.Add(value)
		points = append(points, TrendPoint{Date: formatDate(day), Value: dec.FormatAmount(value)})
	}
	return TrendSeries{
		Code:   code,
		Label:  label,
		Total:  dec.FormatAmount(total),
		Points: points,
	}
}

func docLabel(code string) string {
	switch code {
	case DocPurchaseReceipt:
		return "采购入库"
	case DocPurchaseReturn:
		return "采购退货"
	case "SALES_ORDER":
		return "销售订单"
	case DocSalesDelivery:
		return "销售出库"
	case DocSalesReturn:
		return "销售退货"
	case "TRANSFER":
		return "调拨"
	case "STOCKTAKE_ENTRY", "STOCKTAKE_ADJUST":
		return "盘点"
	case "OTHER_IN":
		return "其他入库"
	case "OTHER_OUT":
		return "其他出库"
	case DocRetailSale:
		return "零售出库"
	case DocRetailReturn:
		return "零售退货"
	default:
		return code
	}
}

func truncateDate(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func formatDate(t time.Time) string { return t.UTC().Format("2006-01-02") }
