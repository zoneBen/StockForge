package dashboard

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/dec"
)

// Store executes dashboard read queries. It never writes.
type Store struct {
	db *sql.DB
}

// NewStore builds a store.
func NewStore(db *sql.DB) *Store { return &Store{db: db} }

const countedStatuses = "('APPROVED', 'COMPLETED', 'PARTIALLY_COMPLETED')"

// DocAggregate sums one document type over the period within scope.
func (s *Store) DocAggregate(ctx context.Context, tenantID int64, dt docType, from, to time.Time, warehouseIDs []string, whRestricted bool, partnerIDs []string, pRestricted bool) (aggregate, error) {
	where, args := docWhere(tenantID, dt, from, to, warehouseIDs, whRestricted, partnerIDs, pRestricted)
	var amountRaw, debtRaw string
	var count int64
	if err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(d.total_amount), 0), COALESCE(SUM(d.debt_amount), 0), COUNT(*)
		FROM biz_document d`+where, args...).Scan(&amountRaw, &debtRaw, &count); err != nil {
		return aggregate{}, fmt.Errorf("aggregate %s: %w", dt.Code, err)
	}
	amount, err := dec.FromDB(amountRaw)
	if err != nil {
		return aggregate{}, err
	}
	debt, err := dec.FromDB(debtRaw)
	if err != nil {
		return aggregate{}, err
	}
	return aggregate{Amount: amount, Debt: debt, Count: count}, nil
}

// DocDaily groups one document type by doc_date over the period.
func (s *Store) DocDaily(ctx context.Context, tenantID int64, dt docType, from, to time.Time, warehouseIDs []string, whRestricted bool, partnerIDs []string, pRestricted bool) ([]dailyAggregate, error) {
	where, args := docWhere(tenantID, dt, from, to, warehouseIDs, whRestricted, partnerIDs, pRestricted)
	rows, err := s.db.QueryContext(ctx, `
		SELECT d.doc_date, COALESCE(SUM(d.total_amount), 0), COUNT(*)
		FROM biz_document d`+where+`
		GROUP BY d.doc_date ORDER BY d.doc_date`, args...)
	if err != nil {
		return nil, fmt.Errorf("daily %s: %w", dt.Code, err)
	}
	defer rows.Close()
	out := make([]dailyAggregate, 0, 31)
	for rows.Next() {
		var (
			day       time.Time
			amountRaw string
			count     int64
		)
		if err := rows.Scan(&day, &amountRaw, &count); err != nil {
			return nil, fmt.Errorf("scan daily %s: %w", dt.Code, err)
		}
		amount, err := dec.FromDB(amountRaw)
		if err != nil {
			return nil, err
		}
		out = append(out, dailyAggregate{Date: day, Amount: amount, Count: count})
	}
	return out, rows.Err()
}

// DocStatusCount counts documents of one type in the given status.
func (s *Store) DocStatusCount(ctx context.Context, tenantID int64, dt docType, status string, warehouseIDs []string, whRestricted bool, partnerIDs []string, pRestricted bool) (int64, error) {
	where := []string{"d.tenant_id = ?", "d.deleted_at IS NULL", "d.doc_type = ?", "d.status = ?"}
	args := []any{tenantID, dt.Code, status}
	appendIn(&where, &args, "d.warehouse_id", warehouseIDs, whRestricted)
	appendIn(&where, &args, "d.partner_id", partnerIDs, pRestricted)
	var count int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM biz_document d WHERE `+strings.Join(where, " AND "), args...).Scan(&count); err != nil {
		return 0, fmt.Errorf("count %s %s: %w", dt.Code, status, err)
	}
	return count, nil
}

// ARAPPosition returns the current open/overdue position of one family.
func (s *Store) ARAPPosition(ctx context.Context, tenantID int64, family string, partnerIDs []string, restricted bool, today time.Time) (BalanceSummary, error) {
	docTypes := arTypes
	if family == "AP" {
		docTypes = apTypes
	}
	where := []string{
		"d.tenant_id = ?",
		"d.deleted_at IS NULL",
		"d.status IN " + countedStatuses,
		"d.doc_type IN (" + placeholders(len(docTypes)) + ")",
		"d.debt_amount > 0",
	}
	args := []any{tenantID}
	for _, code := range docTypes {
		args = append(args, code)
	}
	appendIn(&where, &args, "d.partner_id", partnerIDs, restricted)

	var openRaw, overdueRaw string
	var openCount, overdueCount int64
	if err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(d.debt_amount), 0), COUNT(*),
		       COALESCE(SUM(CASE WHEN DATE_ADD(d.doc_date, INTERVAL COALESCE(mp.payment_days, 0) DAY) < ? THEN d.debt_amount ELSE 0 END), 0),
		       COALESCE(SUM(CASE WHEN DATE_ADD(d.doc_date, INTERVAL COALESCE(mp.payment_days, 0) DAY) < ? THEN 1 ELSE 0 END), 0)
		FROM biz_document d
		LEFT JOIN md_partner mp ON mp.tenant_id = d.tenant_id AND mp.id = d.partner_id
		WHERE `+strings.Join(where, " AND "), append([]any{today, today}, args...)...,
	).Scan(&openRaw, &openCount, &overdueRaw, &overdueCount); err != nil {
		return BalanceSummary{}, fmt.Errorf("ar/ap position %s: %w", family, err)
	}
	open, err := dec.FromDB(openRaw)
	if err != nil {
		return BalanceSummary{}, err
	}
	overdue, err := dec.FromDB(overdueRaw)
	if err != nil {
		return BalanceSummary{}, err
	}
	return BalanceSummary{
		OpenAmount:    dec.FormatAmount(open),
		OpenCount:     openCount,
		OverdueAmount: dec.FormatAmount(overdue),
		OverdueCount:  overdueCount,
	}, nil
}

// StockCounts returns scoped stock KPIs. The value is always computed; the
// service decides whether the caller may see it.
func (s *Store) StockCounts(ctx context.Context, tenantID int64, warehouseIDs []string, restricted bool) (skuCount, lowStockCount int64, value decimal.Decimal, err error) {
	stockWhere := []string{"b.tenant_id = ?", "b.quantity <> 0"}
	stockArgs := []any{tenantID}
	appendIn(&stockWhere, &stockArgs, "b.warehouse_id", warehouseIDs, restricted)
	var valueRaw string
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*), COALESCE(SUM(b.quantity * b.avg_cost), 0)
		FROM inv_stock_balance b
		WHERE `+strings.Join(stockWhere, " AND "), stockArgs...).Scan(&skuCount, &valueRaw); err != nil {
		return 0, 0, decimal.Zero, fmt.Errorf("stock counts: %w", err)
	}
	if value, err = dec.FromDB(valueRaw); err != nil {
		return 0, 0, decimal.Zero, err
	}

	lowWhere := []string{"p.tenant_id = ?", "p.deleted_at IS NULL", "p.enabled = 1", "p.low_safe_stock > 0"}
	join := " LEFT JOIN inv_stock_balance b ON b.tenant_id = p.tenant_id AND b.product_id = p.id"
	joinArgs := make([]any, 0, len(warehouseIDs))
	if restricted {
		if len(warehouseIDs) == 0 {
			// No warehouse in scope: every product counts as zero stock.
			join += " AND 1 = 0"
		} else {
			join += " AND b.warehouse_id IN (" + placeholders(len(warehouseIDs)) + ")"
			for _, id := range warehouseIDs {
				joinArgs = append(joinArgs, id)
			}
		}
	}
	lowArgs := append(joinArgs, tenantID)
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM (
			SELECT p.id
			FROM md_product p`+join+`
			WHERE `+strings.Join(lowWhere, " AND ")+`
			GROUP BY p.id, p.low_safe_stock
			HAVING COALESCE(SUM(b.quantity), 0) < p.low_safe_stock
		) low`, lowArgs...).Scan(&lowStockCount); err != nil {
		return 0, 0, decimal.Zero, fmt.Errorf("low stock count: %w", err)
	}
	return skuCount, lowStockCount, value, nil
}

// WorkOrderCounts returns scoped work-order KPIs.
func (s *Store) WorkOrderCounts(ctx context.Context, tenantID int64, warehouseIDs []string, restricted bool, from, to, today time.Time) (open, inProgress, overdue, completed int64, err error) {
	where := []string{"w.tenant_id = ?", "w.deleted_at IS NULL"}
	args := []any{today, from, to.Add(24 * time.Hour), tenantID}
	if restricted {
		if len(warehouseIDs) == 0 {
			return 0, 0, 0, 0, nil
		}
		where = append(where, `EXISTS (
			SELECT 1 FROM mfg_work_order_material m
			WHERE m.tenant_id = w.tenant_id AND m.work_order_id = w.id
			  AND m.warehouse_id IN (`+placeholders(len(warehouseIDs))+`))`)
		for _, id := range warehouseIDs {
			args = append(args, id)
		}
	}
	if err := s.db.QueryRowContext(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN w.status IN ('DRAFT','RELEASED','IN_PROGRESS') THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN w.status IN ('RELEASED','IN_PROGRESS') THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN w.status NOT IN ('COMPLETED','CLOSED')
				AND w.planned_end IS NOT NULL AND w.planned_end < ? THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN w.status = 'COMPLETED'
				AND w.actual_end >= ? AND w.actual_end < ? THEN 1 ELSE 0 END), 0)
		FROM mfg_work_order w
		WHERE `+strings.Join(where, " AND "), args...).Scan(&open, &inProgress, &overdue, &completed); err != nil {
		return 0, 0, 0, 0, fmt.Errorf("work order counts: %w", err)
	}
	return open, inProgress, overdue, completed, nil
}

// AccountBalance sums enabled accounts inside the account data scope.
func (s *Store) AccountBalance(ctx context.Context, tenantID int64, accountIDs []string, restricted bool) (decimal.Decimal, error) {
	where := []string{"tenant_id = ?", "deleted_at IS NULL", "enabled = 1"}
	args := []any{tenantID}
	appendIn(&where, &args, "id", accountIDs, restricted)
	var raw string
	if err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(balance), 0) FROM fin_account WHERE `+strings.Join(where, " AND "), args...).Scan(&raw); err != nil {
		return decimal.Zero, fmt.Errorf("account balance: %w", err)
	}
	return dec.FromDB(raw)
}

var (
	arTypes = []string{DocSalesDelivery, DocSalesReturn, DocRetailSale}
	apTypes = []string{DocPurchaseReceipt, DocPurchaseReturn}
)

func docWhere(tenantID int64, dt docType, from, to time.Time, warehouseIDs []string, whRestricted bool, partnerIDs []string, pRestricted bool) (string, []any) {
	where := []string{
		"d.tenant_id = ?",
		"d.deleted_at IS NULL",
		"d.status IN " + countedStatuses,
		"d.doc_type = ?",
		"d.doc_date >= ?",
		"d.doc_date <= ?",
	}
	args := []any{tenantID, dt.Code, from, to}
	appendIn(&where, &args, "d.warehouse_id", warehouseIDs, whRestricted)
	appendIn(&where, &args, "d.partner_id", partnerIDs, pRestricted)
	return " WHERE " + strings.Join(where, " AND "), args
}

func appendIn(where *[]string, args *[]any, column string, ids []string, restricted bool) {
	if !restricted {
		return
	}
	if len(ids) == 0 {
		*where = append(*where, "1 = 0")
		return
	}
	*where = append(*where, column+" IN ("+placeholders(len(ids))+")")
	for _, id := range ids {
		*args = append(*args, id)
	}
}

func placeholders(n int) string {
	if n <= 0 {
		return "NULL"
	}
	return strings.TrimRight(strings.Repeat("?,", n), ",")
}
