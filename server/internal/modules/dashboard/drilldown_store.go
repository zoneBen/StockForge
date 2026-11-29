package dashboard

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/httpx"
)

const (
	documentFrom = `
FROM biz_document d
LEFT JOIN md_partner mp ON mp.tenant_id = d.tenant_id AND mp.id = d.partner_id
LEFT JOIN md_warehouse w ON w.tenant_id = d.tenant_id AND w.id = d.warehouse_id`
	receivableFrom = `
FROM biz_document d
LEFT JOIN md_partner mp ON mp.tenant_id = d.tenant_id AND mp.id = d.partner_id`
)

// ListDocuments returns one page of sales/purchase documents plus totals over
// the whole filtered set. The per-type predicates carry each type's data scope.
func (s *Store) ListDocuments(ctx context.Context, tenantID int64, types []scopedDocType, f DocumentListFilter, page httpx.Pagination) ([]DocumentRow, DocumentTotals, error) {
	where, args := documentWhere(tenantID, types, f)
	whereSQL := " WHERE " + strings.Join(where, " AND ")

	var total int64
	var amountRaw string
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*), COALESCE(SUM(d.total_amount), 0)`+documentFrom+whereSQL, args...).
		Scan(&total, &amountRaw); err != nil {
		return nil, DocumentTotals{}, fmt.Errorf("count documents: %w", err)
	}
	amount, err := dec.FromDB(amountRaw)
	if err != nil {
		return nil, DocumentTotals{}, err
	}

	queryArgs := append(append([]any{}, args...), page.PageSize, page.Offset())
	rows, err := s.db.QueryContext(ctx, `
		SELECT d.id, d.doc_no, d.doc_type, d.doc_date,
		       COALESCE(mp.name, ''), COALESCE(w.name, ''),
		       d.total_amount, d.debt_amount, d.status`+documentFrom+whereSQL+`
		ORDER BY d.doc_date DESC, d.id DESC
		LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, DocumentTotals{}, fmt.Errorf("list documents: %w", err)
	}
	defer rows.Close()

	out := make([]DocumentRow, 0, page.PageSize)
	for rows.Next() {
		var (
			row               DocumentRow
			docDate           time.Time
			totalRaw, debtRaw string
		)
		if err := rows.Scan(&row.ID, &row.DocNo, &row.DocType, &docDate,
			&row.PartnerName, &row.WarehouseName, &totalRaw, &debtRaw, &row.Status); err != nil {
			return nil, DocumentTotals{}, fmt.Errorf("scan document: %w", err)
		}
		row.DocDate = docDate
		if row.TotalAmount, err = dec.FromDB(totalRaw); err != nil {
			return nil, DocumentTotals{}, err
		}
		if row.DebtAmount, err = dec.FromDB(debtRaw); err != nil {
			return nil, DocumentTotals{}, err
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, DocumentTotals{}, err
	}
	return out, DocumentTotals{Amount: amount, Count: total}, nil
}

// OpenReceivables returns open AR bills as of today (ignoring any period).
func (s *Store) OpenReceivables(ctx context.Context, tenantID int64, f ReceivableFilter, partnerIDs []string, restricted bool, today time.Time, page httpx.Pagination) ([]ReceivableRow, ReceivablesTotals, error) {
	where := []string{
		"d.tenant_id = ?",
		"d.deleted_at IS NULL",
		"d.status IN " + countedStatuses,
		"d.doc_type IN (" + placeholders(len(arTypes)) + ")",
		"d.debt_amount > 0",
	}
	args := []any{tenantID}
	for _, code := range arTypes {
		args = append(args, code)
	}
	appendIn(&where, &args, "d.partner_id", partnerIDs, restricted)
	if f.Q != "" {
		like := likeArg(f.Q)
		where = append(where, "(d.doc_no LIKE ? OR mp.name LIKE ?)")
		args = append(args, like, like)
	}
	whereSQL := " WHERE " + strings.Join(where, " AND ")
	dueExpr := "DATE_ADD(d.doc_date, INTERVAL COALESCE(mp.payment_days, 0) DAY)"

	var openRaw, overdueRaw string
	var openCount, overdueCount int64
	totalsArgs := append([]any{today, today}, args...)
	if err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(d.debt_amount), 0), COUNT(*),
		       COALESCE(SUM(CASE WHEN `+dueExpr+` < ? THEN d.debt_amount ELSE 0 END), 0),
		       COALESCE(SUM(CASE WHEN `+dueExpr+` < ? THEN 1 ELSE 0 END), 0)`+receivableFrom+whereSQL, totalsArgs...).
		Scan(&openRaw, &openCount, &overdueRaw, &overdueCount); err != nil {
		return nil, ReceivablesTotals{}, fmt.Errorf("receivables totals: %w", err)
	}
	open, err := dec.FromDB(openRaw)
	if err != nil {
		return nil, ReceivablesTotals{}, err
	}
	overdue, err := dec.FromDB(overdueRaw)
	if err != nil {
		return nil, ReceivablesTotals{}, err
	}

	queryArgs := append(append([]any{}, args...), page.PageSize, page.Offset())
	rows, err := s.db.QueryContext(ctx, `
		SELECT d.id, d.doc_no, d.doc_type, d.doc_date, COALESCE(mp.name, ''),
		       d.total_amount, d.paid_amount, d.debt_amount,
		       `+dueExpr+`, d.status`+receivableFrom+whereSQL+`
		ORDER BY `+dueExpr+` ASC, d.id DESC
		LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, ReceivablesTotals{}, fmt.Errorf("list receivables: %w", err)
	}
	defer rows.Close()

	out := make([]ReceivableRow, 0, page.PageSize)
	for rows.Next() {
		var (
			row                        ReceivableRow
			docDate, dueDate           time.Time
			totalRaw, paidRaw, debtRaw string
		)
		if err := rows.Scan(&row.ID, &row.DocNo, &row.DocType, &docDate, &row.Customer,
			&totalRaw, &paidRaw, &debtRaw, &dueDate, &row.Status); err != nil {
			return nil, ReceivablesTotals{}, fmt.Errorf("scan receivable: %w", err)
		}
		row.DocDate = docDate
		row.DueDate = dueDate
		if row.TotalAmount, err = dec.FromDB(totalRaw); err != nil {
			return nil, ReceivablesTotals{}, err
		}
		if row.PaidAmount, err = dec.FromDB(paidRaw); err != nil {
			return nil, ReceivablesTotals{}, err
		}
		if row.DebtAmount, err = dec.FromDB(debtRaw); err != nil {
			return nil, ReceivablesTotals{}, err
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, ReceivablesTotals{}, err
	}
	return out, ReceivablesTotals{
		OpenAmount:    open,
		OpenCount:     openCount,
		OverdueAmount: overdue,
		OverdueCount:  overdueCount,
	}, nil
}

// StockAlerts returns products whose aggregate scoped quantity is below
// low_safe_stock, matching the low-stock definition used by StockCounts.
func (s *Store) StockAlerts(ctx context.Context, tenantID int64, f StockAlertFilter, warehouseIDs []string, restricted bool, page httpx.Pagination) ([]StockAlertRow, int64, error) {
	join := " LEFT JOIN inv_stock_balance b ON b.tenant_id = p.tenant_id AND b.product_id = p.id"
	joinArgs := make([]any, 0, len(warehouseIDs)+1)
	if restricted {
		if len(warehouseIDs) == 0 {
			join += " AND 1 = 0"
		} else {
			join += " AND b.warehouse_id IN (" + placeholders(len(warehouseIDs)) + ")"
			for _, id := range warehouseIDs {
				joinArgs = append(joinArgs, id)
			}
		}
	}

	whJoin := ""
	whSelect := "NULL, NULL"
	whArgs := make([]any, 0, 1)
	if f.WarehouseID > 0 {
		whJoin = " LEFT JOIN md_warehouse w ON w.tenant_id = p.tenant_id AND w.id = ?"
		whSelect = "MAX(w.id), MAX(w.name)"
		whArgs = append(whArgs, f.WarehouseID)
	}

	where := []string{
		"p.tenant_id = ?",
		"p.deleted_at IS NULL",
		"p.enabled = 1",
		"p.low_safe_stock > 0",
	}
	args := []any{tenantID}
	if f.Q != "" {
		like := likeArg(f.Q)
		where = append(where, "(p.code LIKE ? OR p.name LIKE ? OR p.spec LIKE ?)")
		args = append(args, like, like, like)
	}
	var alertCount int64
	countArgs := append(append([]any{}, joinArgs...), args...)
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM (
			SELECT p.id
			FROM md_product p`+join+`
			WHERE `+strings.Join(where, " AND ")+`
			GROUP BY p.id, p.low_safe_stock
			HAVING COALESCE(SUM(b.quantity), 0) < p.low_safe_stock
		) low`, countArgs...).Scan(&alertCount); err != nil {
		return nil, 0, fmt.Errorf("stock alerts count: %w", err)
	}

	queryArgs := append([]any{}, joinArgs...)
	queryArgs = append(queryArgs, whArgs...)
	queryArgs = append(queryArgs, args...)
	queryArgs = append(queryArgs, page.PageSize, page.Offset())
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.id, p.code, p.name, p.spec, COALESCE(MAX(u.name), ''),
		       p.low_safe_stock, `+whSelect+`, COALESCE(SUM(b.quantity), 0)
		FROM md_product p`+join+whJoin+`
		LEFT JOIN md_unit u ON u.tenant_id = p.tenant_id AND u.id = p.base_unit_id
		WHERE `+strings.Join(where, " AND ")+`
		GROUP BY p.id, p.code, p.name, p.spec, p.low_safe_stock
		HAVING COALESCE(SUM(b.quantity), 0) < p.low_safe_stock
		ORDER BY (p.low_safe_stock - COALESCE(SUM(b.quantity), 0)) DESC, p.code
		LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("stock alerts: %w", err)
	}
	defer rows.Close()

	out := make([]StockAlertRow, 0, page.PageSize)
	for rows.Next() {
		var (
			row             StockAlertRow
			spec            sql.NullString
			safeRaw, qtyRaw string
			warehouseID     sql.NullInt64
			warehouseName   sql.NullString
		)
		if err := rows.Scan(&row.ProductID, &row.ProductCode, &row.ProductName, &spec,
			&row.UnitName, &safeRaw, &warehouseID, &warehouseName, &qtyRaw); err != nil {
			return nil, 0, fmt.Errorf("scan stock alert: %w", err)
		}
		row.Spec = nullStringPtr(spec)
		row.WarehouseID = nullIDPtr(warehouseID)
		row.WarehouseName = nullStringPtr(warehouseName)
		if row.SafeStock, err = dec.FromDB(safeRaw); err != nil {
			return nil, 0, err
		}
		if row.CurrentQty, err = dec.FromDB(qtyRaw); err != nil {
			return nil, 0, err
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, alertCount, nil
}

// OpenWorkOrders returns open/in-progress work orders with scoped counts.
func (s *Store) OpenWorkOrders(ctx context.Context, tenantID int64, f WorkOrderFilter, warehouseIDs []string, restricted bool, today time.Time, page httpx.Pagination) ([]WorkOrderRow, WorkOrderTotals, error) {
	where := []string{
		"w.tenant_id = ?",
		"w.deleted_at IS NULL",
		"w.status NOT IN ('COMPLETED', 'CLOSED')",
	}
	args := []any{tenantID}
	if restricted {
		if len(warehouseIDs) == 0 {
			where = append(where, "1 = 0")
		} else {
			where = append(where, `EXISTS (
				SELECT 1 FROM mfg_work_order_material m
				WHERE m.tenant_id = w.tenant_id AND m.work_order_id = w.id
				  AND m.warehouse_id IN (`+placeholders(len(warehouseIDs))+`))`)
			for _, id := range warehouseIDs {
				args = append(args, id)
			}
		}
	}
	if f.Q != "" {
		like := likeArg(f.Q)
		where = append(where, "(w.doc_no LIKE ? OR p.code LIKE ? OR p.name LIKE ?)")
		args = append(args, like, like, like)
	}
	whereSQL := " WHERE " + strings.Join(where, " AND ")

	var open, inProgress, overdue int64
	totalsArgs := append([]any{today}, args...)
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*),
		       COALESCE(SUM(CASE WHEN w.status IN ('RELEASED', 'IN_PROGRESS') THEN 1 ELSE 0 END), 0),
		       COALESCE(SUM(CASE WHEN w.planned_end IS NOT NULL AND w.planned_end < ? THEN 1 ELSE 0 END), 0)
		FROM mfg_work_order w
		JOIN md_product p ON p.tenant_id = w.tenant_id AND p.id = w.product_id
		`+whereSQL, totalsArgs...).Scan(&open, &inProgress, &overdue); err != nil {
		return nil, WorkOrderTotals{}, fmt.Errorf("work order totals: %w", err)
	}

	queryArgs := append(append([]any{}, args...), page.PageSize, page.Offset())
	rows, err := s.db.QueryContext(ctx, `
		SELECT w.id, w.doc_no, p.code, p.name, COALESCE(u.name, ''),
		       w.planned_qty, w.completed_qty, w.status, w.planned_end
		FROM mfg_work_order w
		JOIN md_product p ON p.tenant_id = w.tenant_id AND p.id = w.product_id
		LEFT JOIN md_unit u ON u.tenant_id = p.tenant_id AND u.id = p.base_unit_id
		`+whereSQL+`
		ORDER BY (w.planned_end IS NULL), w.planned_end ASC, w.id DESC
		LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, WorkOrderTotals{}, fmt.Errorf("list work orders: %w", err)
	}
	defer rows.Close()

	out := make([]WorkOrderRow, 0, page.PageSize)
	for rows.Next() {
		var (
			row                      WorkOrderRow
			plannedRaw, completedRaw string
			plannedEnd               sql.NullTime
		)
		if err := rows.Scan(&row.ID, &row.DocNo, &row.ProductCode, &row.ProductName,
			&row.UnitName, &plannedRaw, &completedRaw, &row.Status, &plannedEnd); err != nil {
			return nil, WorkOrderTotals{}, fmt.Errorf("scan work order: %w", err)
		}
		if row.PlannedQty, err = dec.FromDB(plannedRaw); err != nil {
			return nil, WorkOrderTotals{}, err
		}
		if row.CompletedQty, err = dec.FromDB(completedRaw); err != nil {
			return nil, WorkOrderTotals{}, err
		}
		if plannedEnd.Valid {
			t := plannedEnd.Time
			row.PlannedEnd = &t
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, WorkOrderTotals{}, err
	}
	return out, WorkOrderTotals{Open: open, InProgress: inProgress, Overdue: overdue}, nil
}

// CashAccounts returns enabled accounts in scope and their summed balance.
func (s *Store) CashAccounts(ctx context.Context, tenantID int64, accountIDs []string, restricted bool) ([]CashAccountRow, decimal.Decimal, error) {
	where := []string{"tenant_id = ?", "deleted_at IS NULL", "enabled = 1"}
	args := []any{tenantID}
	appendIn(&where, &args, "id", accountIDs, restricted)
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, account_type, balance
		FROM fin_account
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY name, id`, args...)
	if err != nil {
		return nil, decimal.Zero, fmt.Errorf("list cash accounts: %w", err)
	}
	defer rows.Close()

	out := make([]CashAccountRow, 0, 16)
	total := decimal.Zero
	for rows.Next() {
		var (
			row    CashAccountRow
			balRaw string
		)
		if err := rows.Scan(&row.ID, &row.Name, &row.AccountType, &balRaw); err != nil {
			return nil, decimal.Zero, fmt.Errorf("scan cash account: %w", err)
		}
		if row.Balance, err = dec.FromDB(balRaw); err != nil {
			return nil, decimal.Zero, err
		}
		total = total.Add(row.Balance)
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, decimal.Zero, err
	}
	return out, total, nil
}

func documentWhere(tenantID int64, types []scopedDocType, f DocumentListFilter) ([]string, []any) {
	where := []string{
		"d.tenant_id = ?",
		"d.deleted_at IS NULL",
		"d.status IN " + countedStatuses,
		"d.doc_date >= ?",
		"d.doc_date <= ?",
	}
	args := []any{tenantID, f.From, f.To}
	if f.PartnerID > 0 {
		where = append(where, "d.partner_id = ?")
		args = append(args, f.PartnerID)
	}
	if f.Q != "" {
		like := likeArg(f.Q)
		where = append(where, "(d.doc_no LIKE ? OR mp.name LIKE ?)")
		args = append(args, like, like)
	}

	if len(types) == 0 {
		where = append(where, "1 = 0")
		return where, args
	}
	parts := make([]string, 0, len(types))
	for _, dt := range types {
		part := []string{"d.doc_type = ?"}
		args = append(args, dt.Code)
		appendIn(&part, &args, "d.warehouse_id", dt.WarehouseIDs, dt.WarehouseRestricted)
		appendIn(&part, &args, "d.partner_id", dt.PartnerIDs, dt.PartnerRestricted)
		parts = append(parts, "("+strings.Join(part, " AND ")+")")
	}
	where = append(where, "("+strings.Join(parts, " OR ")+")")
	return where, args
}

func likeArg(q string) string { return "%" + strings.TrimSpace(q) + "%" }

func idString(id int64) string { return fmt.Sprintf("%d", id) }

func nullStringPtr(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	s := v.String
	return &s
}

func nullIDPtr(v sql.NullInt64) *string {
	if !v.Valid {
		return nil
	}
	return ptr(idString(v.Int64))
}

func ptr(s string) *string { return &s }
