package finance

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/httpx"
)

// billFilter builds the shared AR/AP WHERE clause. The caller validates the
// family and date order.
func billFilter(tenantID int64, partnerIDs []string, restricted bool, f ARAPFilter) (string, []any) {
	where := []string{
		"d.tenant_id = ?",
		"d.deleted_at IS NULL",
		"d.status IN ('APPROVED', 'COMPLETED', 'PARTIALLY_COMPLETED')",
	}
	args := []any{tenantID}
	docTypes := DocTypesForFamily(f.Family)
	placeholders := make([]string, len(docTypes))
	for i, dt := range docTypes {
		placeholders[i] = "?"
		args = append(args, dt)
	}
	where = append(where, "d.doc_type IN ("+strings.Join(placeholders, ",")+")")
	appendIn(&where, &args, "d.partner_id", partnerIDs, restricted)
	if f.PartnerID != 0 {
		where = append(where, "d.partner_id = ?")
		args = append(args, f.PartnerID)
	}
	if f.From != nil {
		where = append(where, "d.doc_date >= ?")
		args = append(args, *f.From)
	}
	if f.To != nil {
		where = append(where, "d.doc_date <= ?")
		args = append(args, *f.To)
	}
	return " WHERE " + strings.Join(where, " AND "), args
}

// ListBills returns one page of AR/AP bills plus whole-set totals.
func (s *Store) ListBills(ctx context.Context, tenantID int64, partnerIDs []string, restricted bool, f ARAPFilter, page httpx.Pagination) ([]Bill, int64, BillTotals, error) {
	whereSQL, args := billFilter(tenantID, partnerIDs, restricted, f)

	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM biz_document d`+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, BillTotals{}, fmt.Errorf("count ar/ap bills: %w", err)
	}

	// Returns are credits: present their total as negative so the summary is
	// internally consistent (total - paid = open debt) and the row is readable
	// as a credit rather than another payable.
	signedTotal := "d.total_amount"
	var signedTotalArgs []any
	returnTypes := make([]string, 0, 1)
	for _, docType := range DocTypesForFamily(f.Family) {
		if IsReturnDocType(docType) {
			returnTypes = append(returnTypes, docType)
		}
	}
	if len(returnTypes) > 0 {
		placeholders := make([]string, len(returnTypes))
		for i, docType := range returnTypes {
			placeholders[i] = "?"
			signedTotalArgs = append(signedTotalArgs, docType)
		}
		signedTotal = "CASE WHEN d.doc_type IN (" + strings.Join(placeholders, ",") +
			") THEN -d.total_amount ELSE d.total_amount END"
	}
	sumArgs := append(append([]any{}, signedTotalArgs...), args...)

	var totals BillTotals
	var totalRaw, paidRaw, debtRaw string
	if err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(`+signedTotal+`), 0), COALESCE(SUM(d.paid_amount), 0),
		       COALESCE(SUM(d.debt_amount), 0)
		FROM biz_document d`+whereSQL, sumArgs...).Scan(&totalRaw, &paidRaw, &debtRaw); err != nil {
		return nil, 0, BillTotals{}, fmt.Errorf("sum ar/ap bills: %w", err)
	}
	var err error
	if totals.Total, err = dec.FromDB(totalRaw); err != nil {
		return nil, 0, BillTotals{}, err
	}
	if totals.Paid, err = dec.FromDB(paidRaw); err != nil {
		return nil, 0, BillTotals{}, err
	}
	if totals.Debt, err = dec.FromDB(debtRaw); err != nil {
		return nil, 0, BillTotals{}, err
	}

	queryArgs := append(append([]any{}, args...), page.PageSize, page.Offset())
	rows, err := s.db.QueryContext(ctx, `
		SELECT d.id, d.doc_no, d.doc_type, d.doc_date, d.partner_id,
		       COALESCE(mp.name, ''), mp.payment_days,
		       d.total_amount, d.paid_amount, d.debt_amount, d.status,
		       d.source_doc_id, COALESCE(sd.doc_no, ''), COALESCE(sd.doc_type, ''),
		       COALESCE(lp.serial_no, ''),
		       COALESCE((
		         SELECT COUNT(*) FROM fin_payment_attachment fa
		         WHERE fa.tenant_id = d.tenant_id AND fa.payment_id = lp.id
		       ), 0)
		FROM biz_document d
		LEFT JOIN md_partner mp ON mp.tenant_id = d.tenant_id AND mp.id = d.partner_id
		LEFT JOIN biz_document sd ON sd.tenant_id = d.tenant_id AND sd.id = d.source_doc_id
		LEFT JOIN fin_payment lp ON lp.tenant_id = d.tenant_id AND lp.id = (
		  SELECT p.id FROM fin_payment p
		  JOIN fin_payment_allocation a ON a.tenant_id = p.tenant_id AND a.payment_id = p.id
		  WHERE a.tenant_id = d.tenant_id AND a.bill_id = d.id
		    AND p.status = 'APPROVED' AND p.deleted_at IS NULL
		  ORDER BY p.doc_date DESC, p.id DESC LIMIT 1
		)`+
		whereSQL+`
		ORDER BY d.doc_date DESC, d.id DESC
		LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, BillTotals{}, fmt.Errorf("list ar/ap bills: %w", err)
	}
	defer rows.Close()
	out := make([]Bill, 0, page.PageSize)
	for rows.Next() {
		var (
			b             Bill
			partnerID     sql.NullInt64
			partnerName   sql.NullString
			paymentDays   sql.NullInt64
			totalAmt      string
			paidAmt       string
			debtAmt       string
			sourceID      sql.NullInt64
			sourceDocNo   sql.NullString
			sourceDocType sql.NullString
			serialNo      sql.NullString
			voucherCount  int
		)
		if err := rows.Scan(&b.ID, &b.DocNo, &b.DocType, &b.DocDate, &partnerID,
			&partnerName, &paymentDays, &totalAmt, &paidAmt, &debtAmt, &b.Status,
			&sourceID, &sourceDocNo, &sourceDocType, &serialNo, &voucherCount); err != nil {
			return nil, 0, BillTotals{}, fmt.Errorf("scan ar/ap bill: %w", err)
		}
		b.SerialNo = serialNo.String
		b.VoucherCount = voucherCount
		if sourceID.Valid {
			b.SourceDocID = sourceID.Int64
		}
		b.SourceDocNo = sourceDocNo.String
		b.SourceDocType = sourceDocType.String
		if partnerID.Valid {
			b.PartnerID = partnerID.Int64
		}
		b.PartnerName = partnerName.String
		if paymentDays.Valid {
			b.PaymentDays = int(paymentDays.Int64)
		}
		if b.TotalAmount, err = dec.FromDB(totalAmt); err != nil {
			return nil, 0, BillTotals{}, err
		}
		if b.PaidAmount, err = dec.FromDB(paidAmt); err != nil {
			return nil, 0, BillTotals{}, err
		}
		if b.DebtAmount, err = dec.FromDB(debtAmt); err != nil {
			return nil, 0, BillTotals{}, err
		}
		if IsReturnDocType(b.DocType) {
			b.TotalAmount = b.TotalAmount.Neg()
		}
		b.OpenDebt = b.DebtAmount
		out = append(out, b)
	}
	return out, total, totals, rows.Err()
}

// AgingBills returns the positive open-debt rows used for aging aggregation.
func (s *Store) AgingBills(ctx context.Context, tenantID int64, partnerIDs []string, restricted bool, f AgingFilter) ([]AgingBill, error) {
	whereSQL, args := billFilter(tenantID, partnerIDs, restricted, ARAPFilter{
		Family: f.Family, PartnerID: f.PartnerID,
	})
	whereSQL += " AND d.debt_amount > 0"
	rows, err := s.db.QueryContext(ctx, `
		SELECT d.partner_id, COALESCE(mp.name, ''), d.doc_date, d.debt_amount
		FROM biz_document d
		LEFT JOIN md_partner mp ON mp.tenant_id = d.tenant_id AND mp.id = d.partner_id`+
		whereSQL, args...)
	if err != nil {
		return nil, fmt.Errorf("list aging bills: %w", err)
	}
	defer rows.Close()
	out := make([]AgingBill, 0)
	for rows.Next() {
		var (
			b         AgingBill
			partnerID sql.NullInt64
			debtRaw   string
		)
		if err := rows.Scan(&partnerID, &b.PartnerName, &b.DocDate, &debtRaw); err != nil {
			return nil, fmt.Errorf("scan aging bill: %w", err)
		}
		if partnerID.Valid {
			b.PartnerID = partnerID.Int64
		}
		debt, err := dec.FromDB(debtRaw)
		if err != nil {
			return nil, err
		}
		b.OpenDebt = debt
		out = append(out, b)
	}
	return out, rows.Err()
}

// LoadBills loads the requested bills, optionally locking them, ordered by id
// so concurrent allocations take locks in a stable order.
func (s *Store) LoadBills(ctx context.Context, q queryer, tenantID int64, ids []int64, lock bool) (map[int64]OpenBill, error) {
	unique := uniqueSorted(ids)
	out := make(map[int64]OpenBill, len(unique))
	if len(unique) == 0 {
		return out, nil
	}
	placeholders, args := inArgs(tenantID, unique)
	query := `
		SELECT id, doc_no, doc_type, partner_id, status, paid_amount, debt_amount
		FROM biz_document
		WHERE tenant_id = ? AND deleted_at IS NULL AND id IN (` + placeholders + `)
		ORDER BY id`
	if lock {
		query += " FOR UPDATE"
	}
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("load bills: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			b         OpenBill
			partnerID sql.NullInt64
			paidRaw   string
			debtRaw   string
		)
		if err := rows.Scan(&b.ID, &b.DocNo, &b.DocType, &partnerID, &b.Status,
			&paidRaw, &debtRaw); err != nil {
			return nil, fmt.Errorf("scan bill: %w", err)
		}
		if partnerID.Valid {
			b.PartnerID = partnerID.Int64
		}
		if b.PaidAmount, err = dec.FromDB(paidRaw); err != nil {
			return nil, err
		}
		if b.DebtAmount, err = dec.FromDB(debtRaw); err != nil {
			return nil, err
		}
		b.OpenDebt = b.DebtAmount
		out[b.ID] = b
	}
	return out, rows.Err()
}

// UpdateBillAllocation writes the post-allocation paid/debt pair and bumps the
// bill version. The row must already be locked.
func (s *Store) UpdateBillAllocation(ctx context.Context, tx *sql.Tx, tenantID, billID int64, paid, debt decimal.Decimal) error {
	res, err := tx.ExecContext(ctx, `
		UPDATE biz_document
		SET paid_amount = ?, debt_amount = ?, version = version + 1
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`,
		paid.String(), debt.String(), tenantID, billID)
	if err != nil {
		return fmt.Errorf("update bill allocation: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// AccountLedger returns approved payments touching accountID (including both
// sides of a transfer).
func (s *Store) AccountLedger(ctx context.Context, tenantID, accountID int64, partnerIDs []string, restricted bool, f LedgerFilter, page httpx.Pagination) ([]LedgerRow, int64, error) {
	where := []string{
		"p.tenant_id = ?",
		"p.deleted_at IS NULL",
		"p.status = 'APPROVED'",
		"(p.account_id = ? OR (p.payment_type = 'TRANSFER_FUND' AND p.target_account_id = ?))",
	}
	args := []any{tenantID, accountID, accountID}
	appendIn(&where, &args, "p.partner_id", partnerIDs, restricted)
	if f.From != nil {
		where = append(where, "p.doc_date >= ?")
		args = append(args, *f.From)
	}
	if f.To != nil {
		where = append(where, "p.doc_date <= ?")
		args = append(args, *f.To)
	}
	whereSQL := " WHERE " + strings.Join(where, " AND ")

	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM fin_payment p`+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count account ledger: %w", err)
	}

	queryArgs := append([]any{accountID}, args...)
	queryArgs = append(queryArgs, page.PageSize, page.Offset())
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.id, p.doc_no, p.payment_type, p.doc_date, p.partner_id,
		       COALESCE(mp.name, ''), p.amount, p.remark,
		       CASE
		         WHEN p.payment_type = 'RECEIPT' THEN 'IN'
		         WHEN p.payment_type = 'PAYMENT' THEN 'OUT'
		         WHEN p.account_id = ? THEN 'OUT'
		         ELSE 'IN'
		       END AS direction
		FROM fin_payment p
		LEFT JOIN md_partner mp ON mp.tenant_id = p.tenant_id AND mp.id = p.partner_id`+
		whereSQL+`
		ORDER BY p.doc_date DESC, p.id DESC
		LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list account ledger: %w", err)
	}
	defer rows.Close()
	out := make([]LedgerRow, 0, page.PageSize)
	for rows.Next() {
		var (
			row       LedgerRow
			partnerID sql.NullInt64
			partner   sql.NullString
			amountRaw string
			remark    sql.NullString
		)
		if err := rows.Scan(&row.ID, &row.DocNo, &row.PaymentType, &row.DocDate,
			&partnerID, &partner, &amountRaw, &remark, &row.Direction); err != nil {
			return nil, 0, fmt.Errorf("scan account ledger: %w", err)
		}
		if partnerID.Valid {
			row.PartnerID = partnerID.Int64
		}
		row.PartnerName = partner.String
		row.Remark = remark.String
		var err error
		if row.Amount, err = dec.FromDB(amountRaw); err != nil {
			return nil, 0, err
		}
		out = append(out, row)
	}
	return out, total, rows.Err()
}
