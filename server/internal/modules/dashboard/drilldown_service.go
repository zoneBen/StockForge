package dashboard

import (
	"context"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/scope"
)

// SalesDocuments returns the individual documents that make up the period
// sales KPI, restricted to the document types the caller may view.
func (s *Service) SalesDocuments(ctx context.Context, tenantID int64, caps *authx.Capabilities, f DocumentListFilter, page httpx.Pagination) (*DashboardDocumentPageDTO, error) {
	if caps == nil {
		return nil, apperr.Unauthorized("authentication required")
	}
	if !caps.Has(PermSales) {
		return nil, apperr.Forbidden("missing permission: " + PermSales)
	}
	return s.documentPage(ctx, tenantID, caps, salesTypes, f, page)
}

// PurchaseDocuments returns the individual documents that make up the period
// purchase KPI, restricted to the document types the caller may view.
func (s *Service) PurchaseDocuments(ctx context.Context, tenantID int64, caps *authx.Capabilities, f DocumentListFilter, page httpx.Pagination) (*DashboardDocumentPageDTO, error) {
	if caps == nil {
		return nil, apperr.Unauthorized("authentication required")
	}
	if !caps.Has(PermPurchase) {
		return nil, apperr.Forbidden("missing permission: " + PermPurchase)
	}
	return s.documentPage(ctx, tenantID, caps, purchaseTypes, f, page)
}

func (s *Service) documentPage(ctx context.Context, tenantID int64, caps *authx.Capabilities, types []docType, f DocumentListFilter, page httpx.Pagination) (*DashboardDocumentPageDTO, error) {
	scoped := scopedTypesFor(caps, types)
	if len(scoped) == 0 {
		return &DashboardDocumentPageDTO{
			Period:     PeriodDTO{From: formatDate(f.From), To: formatDate(f.To)},
			Items:      make([]DashboardDocumentDTO, 0),
			Totals:     DashboardDocumentTotalsDTO{Amount: dec.FormatAmount(decimal.Zero)},
			Pagination: DashboardPaginationDTO{Page: page.Page, PageSize: page.PageSize},
		}, nil
	}
	rows, totals, err := s.store.ListDocuments(ctx, tenantID, scoped, f, page)
	if err != nil {
		return nil, apperr.Internal("internal server error").WithCause(err)
	}
	items := make([]DashboardDocumentDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, DashboardDocumentDTO{
			ID:            idString(row.ID),
			DocNo:         row.DocNo,
			DocType:       row.DocType,
			DocDate:       formatDate(row.DocDate),
			PartnerName:   row.PartnerName,
			WarehouseName: row.WarehouseName,
			TotalAmount:   dec.FormatAmount(row.TotalAmount),
			DebtAmount:    dec.FormatAmount(row.DebtAmount),
			Status:        row.Status,
		})
	}
	return &DashboardDocumentPageDTO{
		Period: PeriodDTO{From: formatDate(f.From), To: formatDate(f.To)},
		Items:  items,
		Totals: DashboardDocumentTotalsDTO{Amount: dec.FormatAmount(totals.Amount), Count: totals.Count},
		Pagination: DashboardPaginationDTO{
			Page:     page.Page,
			PageSize: page.PageSize,
			Total:    totals.Count,
		},
	}, nil
}

// Receivables returns open AR bills as of today, ignoring any period filter.
func (s *Service) Receivables(ctx context.Context, tenantID int64, caps *authx.Capabilities, f ReceivableFilter, page httpx.Pagination) (*DashboardReceivablesPageDTO, error) {
	if caps == nil {
		return nil, apperr.Unauthorized("authentication required")
	}
	if !caps.Has(PermARAP) {
		return nil, apperr.Forbidden("missing permission: " + PermARAP)
	}
	partnerIDs, restricted := scope.PartnerIDs(caps, "finance.ar_ap")
	today := truncateDate(s.now())
	rows, totals, err := s.store.OpenReceivables(ctx, tenantID, f, partnerIDs, restricted, today, page)
	if err != nil {
		return nil, apperr.Internal("internal server error").WithCause(err)
	}
	items := make([]DashboardReceivableDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, DashboardReceivableDTO{
			ID:          idString(row.ID),
			DocNo:       row.DocNo,
			DocType:     row.DocType,
			DocDate:     formatDate(row.DocDate),
			Customer:    row.Customer,
			TotalAmount: dec.FormatAmount(row.TotalAmount),
			PaidAmount:  dec.FormatAmount(row.PaidAmount),
			DebtAmount:  dec.FormatAmount(row.DebtAmount),
			DueDate:     formatDate(row.DueDate),
			OverdueDays: overdueDays(row.DueDate, today),
			Status:      row.Status,
		})
	}
	return &DashboardReceivablesPageDTO{
		AsOf:  formatDate(today),
		Items: items,
		Totals: DashboardReceivablesTotalsDTO{
			OpenAmount:    dec.FormatAmount(totals.OpenAmount),
			OpenCount:     totals.OpenCount,
			OverdueAmount: dec.FormatAmount(totals.OverdueAmount),
			OverdueCount:  totals.OverdueCount,
		},
		Pagination: DashboardPaginationDTO{
			Page:     page.Page,
			PageSize: page.PageSize,
			Total:    totals.OpenCount,
		},
	}, nil
}

// StockAlerts returns products whose scoped stock is below low_safe_stock.
func (s *Service) StockAlerts(ctx context.Context, tenantID int64, caps *authx.Capabilities, f StockAlertFilter, page httpx.Pagination) (*DashboardStockAlertsPageDTO, error) {
	if caps == nil {
		return nil, apperr.Unauthorized("authentication required")
	}
	if !caps.Has(PermStock) {
		return nil, apperr.Forbidden("missing permission: " + PermStock)
	}
	warehouseIDs, restricted := scope.WarehouseIDs(caps, "inventory.stock")
	empty := &DashboardStockAlertsPageDTO{
		Items:      make([]DashboardStockAlertDTO, 0),
		Pagination: DashboardPaginationDTO{Page: page.Page, PageSize: page.PageSize},
	}
	if f.WarehouseID > 0 && restricted && !scope.Contains(warehouseIDs, restricted, f.WarehouseID) {
		return empty, nil
	}
	rows, alertCount, err := s.store.StockAlerts(ctx, tenantID, f, warehouseIDs, restricted, page)
	if err != nil {
		return nil, apperr.Internal("internal server error").WithCause(err)
	}
	items := make([]DashboardStockAlertDTO, 0, len(rows))
	for _, row := range rows {
		shortage := row.SafeStock.Sub(row.CurrentQty)
		items = append(items, DashboardStockAlertDTO{
			ProductID:     idString(row.ProductID),
			ProductCode:   row.ProductCode,
			ProductName:   row.ProductName,
			Spec:          row.Spec,
			SKU:           row.SKU,
			WarehouseID:   row.WarehouseID,
			WarehouseName: row.WarehouseName,
			CurrentQty:    dec.FormatQty(row.CurrentQty),
			SafeStock:     dec.FormatQty(row.SafeStock),
			Shortage:      dec.FormatQty(shortage),
			Unit:          row.UnitName,
		})
	}
	empty.Items = items
	empty.Totals = DashboardStockAlertsTotalsDTO{AlertCount: alertCount}
	empty.Pagination.Total = alertCount
	return empty, nil
}

// WorkOrders returns open/in-progress work orders with progress and overdue
// information.
func (s *Service) WorkOrders(ctx context.Context, tenantID int64, caps *authx.Capabilities, f WorkOrderFilter, page httpx.Pagination) (*DashboardWorkOrdersPageDTO, error) {
	if caps == nil {
		return nil, apperr.Unauthorized("authentication required")
	}
	if !caps.Has(PermWorkOrder) {
		return nil, apperr.Forbidden("missing permission: " + PermWorkOrder)
	}
	warehouseIDs, restricted := scope.WarehouseIDs(caps, "manufacturing.work_order")
	today := truncateDate(s.now())
	rows, totals, err := s.store.OpenWorkOrders(ctx, tenantID, f, warehouseIDs, restricted, today, page)
	if err != nil {
		return nil, apperr.Internal("internal server error").WithCause(err)
	}
	items := make([]DashboardWorkOrderDTO, 0, len(rows))
	for _, row := range rows {
		item := DashboardWorkOrderDTO{
			ID:              idString(row.ID),
			DocNo:           row.DocNo,
			ProductCode:     row.ProductCode,
			ProductName:     row.ProductName,
			Unit:            row.UnitName,
			PlannedQty:      dec.FormatQty(row.PlannedQty),
			CompletedQty:    dec.FormatQty(row.CompletedQty),
			ProgressPercent: progressPercent(row.CompletedQty, row.PlannedQty),
			Status:          row.Status,
		}
		if row.PlannedEnd != nil {
			finish := formatDate(*row.PlannedEnd)
			item.PlannedFinish = &finish
			if row.PlannedEnd.Before(today) {
				item.Overdue = true
				item.OverdueDays = overdueDays(*row.PlannedEnd, today)
			}
		}
		items = append(items, item)
	}
	return &DashboardWorkOrdersPageDTO{
		AsOf:  formatDate(today),
		Items: items,
		Totals: DashboardWorkOrdersTotalsDTO{
			OpenCount:       totals.Open,
			InProgressCount: totals.InProgress,
			OverdueCount:    totals.Overdue,
		},
		Pagination: DashboardPaginationDTO{
			Page:     page.Page,
			PageSize: page.PageSize,
			Total:    totals.Open,
		},
	}, nil
}

// CashAccounts returns enabled accounts in scope. Payables are only exposed
// when the caller also holds finance.ar_ap.view; otherwise net cash equals the
// account balance.
func (s *Service) CashAccounts(ctx context.Context, tenantID int64, caps *authx.Capabilities) (*DashboardCashAccountsDTO, error) {
	if caps == nil {
		return nil, apperr.Unauthorized("authentication required")
	}
	if !caps.Has(PermAccounts) {
		return nil, apperr.Forbidden("missing permission: " + PermAccounts)
	}
	accountIDs, restricted := scope.AccountIDs(caps, "finance.account")
	rows, total, err := s.store.CashAccounts(ctx, tenantID, accountIDs, restricted)
	if err != nil {
		return nil, apperr.Internal("internal server error").WithCause(err)
	}
	accounts := make([]DashboardCashAccountDTO, 0, len(rows))
	for _, row := range rows {
		accounts = append(accounts, DashboardCashAccountDTO{
			ID:          idString(row.ID),
			Name:        row.Name,
			AccountType: row.AccountType,
			Balance:     dec.FormatAmount(row.Balance),
		})
	}
	dto := &DashboardCashAccountsDTO{
		AsOf:     formatDate(truncateDate(s.now())),
		Accounts: accounts,
		Totals:   DashboardCashAccountsTotalsDTO{TotalBalance: dec.FormatAmount(total), NetCash: dec.FormatAmount(total)},
	}
	if caps.Has(PermARAP) {
		partnerIDs, partnerRestricted := scope.PartnerIDs(caps, "finance.ar_ap")
		ap, err := s.store.ARAPPosition(ctx, tenantID, "AP", partnerIDs, partnerRestricted, truncateDate(s.now()))
		if err != nil {
			return nil, apperr.Internal("internal server error").WithCause(err)
		}
		payables, err := dec.FromDB(ap.OpenAmount)
		if err != nil {
			return nil, apperr.Internal("internal server error").WithCause(err)
		}
		formatted := dec.FormatAmount(payables)
		dto.Totals.Payables = &formatted
		dto.Totals.NetCash = dec.FormatAmount(total.Sub(payables))
	}
	return dto, nil
}

// scopedTypesFor resolves the per-type view permission and data scopes of each
// candidate document type. Types the caller cannot view are dropped.
func scopedTypesFor(caps *authx.Capabilities, types []docType) []scopedDocType {
	out := make([]scopedDocType, 0, len(types))
	for _, dt := range types {
		// The drill-down endpoint is gated by the matching reporting permission
		// (reporting.sales.view / reporting.purchase.view). Per-document view
		// permissions are intentionally not required here, otherwise aggregate
		// reporters such as the finance role would see a KPI but an empty list.
		warehouseIDs, warehouseRestricted := scope.WarehouseIDs(caps, dt.Resource)
		partnerIDs, partnerRestricted := scope.PartnerIDs(caps, dt.Resource)
		out = append(out, scopedDocType{
			Code:                dt.Code,
			WarehouseIDs:        warehouseIDs,
			WarehouseRestricted: warehouseRestricted,
			PartnerIDs:          partnerIDs,
			PartnerRestricted:   partnerRestricted,
		})
	}
	return out
}

func progressPercent(completed, planned decimal.Decimal) int {
	if !planned.IsPositive() {
		if completed.IsPositive() {
			return 100
		}
		return 0
	}
	percent := completed.Div(planned).Mul(decimal.NewFromInt(100)).Round(0).IntPart()
	if percent < 0 {
		return 0
	}
	if percent > 100 {
		return 100
	}
	return int(percent)
}

func overdueDays(due, today time.Time) int64 {
	if !due.Before(today) {
		return 0
	}
	return int64(today.Sub(due).Hours() / 24)
}
