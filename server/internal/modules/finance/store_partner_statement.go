package finance

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/httpx"
)

// partnerStatementCoreColumns is the header projection shared by list and
// detail. Detail queries append lines_json after these columns.
const partnerStatementCoreColumns = `
	id, tenant_id, partner_id, partner_name, partner_code, partner_type,
	period, period_start, period_end, opening_balance, increase_total,
	decrease_total, closing_balance, line_count, status, generated_at,
	approved_by, approved_at, created_at, updated_at`

const partnerStatementHeaderSelect = `SELECT ` + partnerStatementCoreColumns + `
	FROM biz_partner_statement`

const partnerStatementDetailSelect = `SELECT ` + partnerStatementCoreColumns + `,
	lines_json
	FROM biz_partner_statement`

// GetPartnerInfo loads the live master-data row for one partner.
func (s *Store) GetPartnerInfo(ctx context.Context, q queryer, tenantID, id int64) (*PartnerInfo, error) {
	var p PartnerInfo
	err := q.QueryRowContext(ctx, `
		SELECT id, code, name, partner_type
		FROM md_partner
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`,
		tenantID, id).Scan(&p.ID, &p.Code, &p.Name, &p.PartnerType)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get partner info: %w", err)
	}
	return &p, nil
}

// PartnerStatementCandidates returns partners with approved document or
// payment activity before the cutoff, within the optional partner scope.
func (s *Store) PartnerStatementCandidates(ctx context.Context, tenantID int64, partnerIDs []string, restricted bool, before time.Time) ([]PartnerInfo, error) {
	docTypes, _ := partnerStatementTypes("BOTH")
	docPlaceholders := partnerStatementPlaceholders(len(docTypes))
	docArgs := make([]any, 0, len(docTypes))
	for _, dt := range docTypes {
		docArgs = append(docArgs, dt)
	}

	where := []string{"p.tenant_id = ?", "p.deleted_at IS NULL"}
	args := []any{tenantID}
	appendIn(&where, &args, "p.id", partnerIDs, restricted)
	where = append(where, `(
		EXISTS (
			SELECT 1 FROM biz_document d
			WHERE d.tenant_id = p.tenant_id AND d.partner_id = p.id
			  AND d.deleted_at IS NULL
			  AND d.status IN ('APPROVED', 'COMPLETED', 'PARTIALLY_COMPLETED')
			  AND d.doc_type IN (`+docPlaceholders+`)
			  AND d.doc_date < ?
		)
		OR EXISTS (
			SELECT 1 FROM fin_payment fp
			WHERE fp.tenant_id = p.tenant_id AND fp.partner_id = p.id
			  AND fp.deleted_at IS NULL
			  AND fp.status = 'APPROVED'
			  AND fp.payment_type IN ('RECEIPT', 'PAYMENT')
			  AND fp.doc_date < ?
		)
	)`)
	args = append(args, docArgs...)
	args = append(args, before, before)

	rows, err := s.db.QueryContext(ctx, `
		SELECT p.id, p.code, p.name, p.partner_type
		FROM md_partner p
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY p.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("list partner statement candidates: %w", err)
	}
	defer rows.Close()
	out := make([]PartnerInfo, 0)
	for rows.Next() {
		var p PartnerInfo
		if err := rows.Scan(&p.ID, &p.Code, &p.Name, &p.PartnerType); err != nil {
			return nil, fmt.Errorf("scan partner statement candidate: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// PartnerMovements returns the chronological approved ledger rows of one
// partner. Document and payment types follow the partner's CUSTOMER/SUPPLIER
// role; before optionally bounds the history to dates strictly earlier.
func (s *Store) PartnerMovements(ctx context.Context, q queryer, tenantID, partnerID int64, partnerType string, before *time.Time) ([]PartnerMovement, error) {
	docTypes, paymentTypes := partnerStatementTypes(partnerType)
	parts := make([]string, 0, 2)
	args := make([]any, 0, 16)

	if len(docTypes) > 0 {
		args = append(args, tenantID, partnerID)
		docPH := make([]string, len(docTypes))
		for i, dt := range docTypes {
			docPH[i] = "?"
			args = append(args, dt)
		}
		beforeSQL := ""
		if before != nil {
			beforeSQL = " AND d.doc_date < ?"
			args = append(args, *before)
		}
		parts = append(parts, `
			SELECT 'DOCUMENT' AS source_kind, d.id AS source_id, d.doc_no AS doc_no,
			       d.doc_type AS move_type, d.doc_date AS occurred_on,
			       COALESCE(NULLIF(d.remark, ''), d.doc_type) AS summary,
			       CASE WHEN d.doc_type IN ('`+DocSalesDelivery+`', '`+DocRetailSale+`', '`+DocPurchaseReceipt+`')
			            THEN d.total_amount ELSE 0 END AS increase_amount,
			       CASE WHEN d.doc_type IN ('`+DocSalesReturn+`', '`+docRetailReturn+`', '`+DocPurchaseReturn+`')
			            THEN d.total_amount ELSE 0 END AS decrease_amount
			FROM biz_document d
			WHERE d.tenant_id = ? AND d.partner_id = ?
			  AND d.deleted_at IS NULL
			  AND d.status IN ('APPROVED', 'COMPLETED', 'PARTIALLY_COMPLETED')
			  AND d.doc_type IN (`+strings.Join(docPH, ",")+`)`+beforeSQL)
	}

	if len(paymentTypes) > 0 {
		args = append(args, tenantID, partnerID)
		payPH := make([]string, len(paymentTypes))
		for i, pt := range paymentTypes {
			payPH[i] = "?"
			args = append(args, pt)
		}
		beforeSQL := ""
		if before != nil {
			beforeSQL = " AND p.doc_date < ?"
			args = append(args, *before)
		}
		parts = append(parts, `
			SELECT 'PAYMENT' AS source_kind, p.id AS source_id, p.doc_no AS doc_no,
			       p.payment_type AS move_type, p.doc_date AS occurred_on,
			       COALESCE(NULLIF(p.remark, ''), p.payment_type) AS summary,
			       0 AS increase_amount, p.amount AS decrease_amount
			FROM fin_payment p
			WHERE p.tenant_id = ? AND p.partner_id = ?
			  AND p.deleted_at IS NULL
			  AND p.status = 'APPROVED'
			  AND p.payment_type IN (`+strings.Join(payPH, ",")+`)`+beforeSQL)
	}

	if len(parts) == 0 {
		return nil, nil
	}

	query := strings.Join(parts, "\nUNION ALL\n") + `
		ORDER BY occurred_on, source_id, source_kind`
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list partner movements: %w", err)
	}
	defer rows.Close()
	out := make([]PartnerMovement, 0)
	for rows.Next() {
		m, err := scanPartnerMovement(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// PartnerStatementClosings returns existing statements' period -> closing
// balance so generation can chain openings without touching approved rows.
func (s *Store) PartnerStatementClosings(ctx context.Context, q queryer, tenantID, partnerID int64) (map[string]decimal.Decimal, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT period, closing_balance
		FROM biz_partner_statement
		WHERE tenant_id = ? AND partner_id = ?`, tenantID, partnerID)
	if err != nil {
		return nil, fmt.Errorf("list partner statement closings: %w", err)
	}
	defer rows.Close()
	out := make(map[string]decimal.Decimal)
	for rows.Next() {
		var period, raw string
		if err := rows.Scan(&period, &raw); err != nil {
			return nil, fmt.Errorf("scan partner statement closing: %w", err)
		}
		closing, err := dec.FromDB(raw)
		if err != nil {
			return nil, err
		}
		out[period] = closing
	}
	return out, rows.Err()
}

// InsertPartnerStatement inserts a PENDING snapshot. The unique key makes a
// concurrent ensure a no-op; the bool reports whether this call inserted.
func (s *Store) InsertPartnerStatement(ctx context.Context, tx *sql.Tx, st *PartnerStatement) (bool, error) {
	res, err := tx.ExecContext(ctx, `
		INSERT INTO biz_partner_statement
		    (id, tenant_id, partner_id, partner_name, partner_code, partner_type,
		     period, period_start, period_end, opening_balance, increase_total,
		     decrease_total, closing_balance, line_count, status, lines_json,
		     generated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE id = id`,
		st.ID, st.TenantID, st.PartnerID, st.PartnerName, st.PartnerCode, st.PartnerType,
		st.Period, st.PeriodStart, st.PeriodEnd,
		dec.FormatAmount(st.OpeningBalance), dec.FormatAmount(st.IncreaseTotal),
		dec.FormatAmount(st.DecreaseTotal), dec.FormatAmount(st.ClosingBalance),
		st.LineCount, st.Status, st.LinesJSON, st.GeneratedAt)
	if err != nil {
		return false, fmt.Errorf("insert partner statement: %w", err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ListPartnerStatements returns a page of statement headers within scope.
func (s *Store) ListPartnerStatements(ctx context.Context, tenantID int64, partnerIDs []string, restricted bool, f PartnerStatementFilter, page httpx.Pagination) ([]PartnerStatement, int64, error) {
	where := []string{"tenant_id = ?"}
	args := []any{tenantID}
	appendIn(&where, &args, "partner_id", partnerIDs, restricted)
	if f.PartnerID != 0 {
		where = append(where, "partner_id = ?")
		args = append(args, f.PartnerID)
	}
	if f.Period != "" {
		where = append(where, "period = ?")
		args = append(args, f.Period)
	}
	if f.Status != "" {
		where = append(where, "status = ?")
		args = append(args, f.Status)
	}
	whereSQL := " WHERE " + strings.Join(where, " AND ")

	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM biz_partner_statement`+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count partner statements: %w", err)
	}
	queryArgs := append(append([]any{}, args...), page.PageSize, page.Offset())
	rows, err := s.db.QueryContext(ctx, partnerStatementHeaderSelect+whereSQL+`
		ORDER BY period DESC, id DESC
		LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list partner statements: %w", err)
	}
	defer rows.Close()
	out := make([]PartnerStatement, 0, page.PageSize)
	for rows.Next() {
		st, err := scanPartnerStatement(rows, false)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, st)
	}
	return out, total, rows.Err()
}

// GetPartnerStatement loads one statement header plus its line snapshot.
func (s *Store) GetPartnerStatement(ctx context.Context, q queryer, tenantID, id int64) (*PartnerStatement, error) {
	st, err := scanPartnerStatement(q.QueryRowContext(ctx, partnerStatementDetailSelect+`
		WHERE tenant_id = ? AND id = ?`, tenantID, id), true)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &st, nil
}

// ApprovePartnerStatement performs the guarded PENDING -> APPROVED update.
// The bool reports whether the row moved.
func (s *Store) ApprovePartnerStatement(ctx context.Context, tx *sql.Tx, tenantID, id, approvedBy int64, approvedAt time.Time) (bool, error) {
	res, err := tx.ExecContext(ctx, `
		UPDATE biz_partner_statement
		SET status = 'APPROVED', approved_by = ?, approved_at = ?
		WHERE tenant_id = ? AND id = ? AND status = 'PENDING'`,
		approvedBy, approvedAt, tenantID, id)
	if err != nil {
		return false, fmt.Errorf("approve partner statement: %w", err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func scanPartnerMovement(row interface{ Scan(dest ...any) error }) (PartnerMovement, error) {
	var (
		m           PartnerMovement
		increaseRaw string
		decreaseRaw string
	)
	if err := row.Scan(&m.SourceKind, &m.SourceID, &m.DocNo, &m.MoveType,
		&m.DocDate, &m.Summary, &increaseRaw, &decreaseRaw); err != nil {
		return PartnerMovement{}, fmt.Errorf("scan partner movement: %w", err)
	}
	var err error
	if m.Increase, err = dec.FromDB(increaseRaw); err != nil {
		return PartnerMovement{}, err
	}
	if m.Decrease, err = dec.FromDB(decreaseRaw); err != nil {
		return PartnerMovement{}, err
	}
	return m, nil
}

func scanPartnerStatement(row interface{ Scan(dest ...any) error }, withLines bool) (PartnerStatement, error) {
	var (
		st         PartnerStatement
		opening    string
		increase   string
		decrease   string
		closing    string
		approvedBy sql.NullInt64
		approvedAt sql.NullTime
		lines      string
	)
	dest := []any{
		&st.ID, &st.TenantID, &st.PartnerID, &st.PartnerName, &st.PartnerCode, &st.PartnerType,
		&st.Period, &st.PeriodStart, &st.PeriodEnd, &opening, &increase,
		&decrease, &closing, &st.LineCount, &st.Status, &st.GeneratedAt,
		&approvedBy, &approvedAt, &st.CreatedAt, &st.UpdatedAt,
	}
	if withLines {
		dest = append(dest, &lines)
	}
	if err := row.Scan(dest...); err != nil {
		return PartnerStatement{}, err
	}
	var err error
	if st.OpeningBalance, err = dec.FromDB(opening); err != nil {
		return PartnerStatement{}, err
	}
	if st.IncreaseTotal, err = dec.FromDB(increase); err != nil {
		return PartnerStatement{}, err
	}
	if st.DecreaseTotal, err = dec.FromDB(decrease); err != nil {
		return PartnerStatement{}, err
	}
	if st.ClosingBalance, err = dec.FromDB(closing); err != nil {
		return PartnerStatement{}, err
	}
	st.LinesJSON = lines
	if approvedBy.Valid {
		v := approvedBy.Int64
		st.ApprovedBy = &v
	}
	if approvedAt.Valid {
		t := approvedAt.Time.UTC()
		st.ApprovedAt = &t
	}
	return st, nil
}

func partnerStatementPlaceholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimRight(strings.Repeat("?,", n), ",")
}
