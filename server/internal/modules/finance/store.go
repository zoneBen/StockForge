package finance

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/idgen"
)

// Store errors.
var (
	ErrNotFound        = errors.New("finance: not found")
	ErrVersionConflict = errors.New("finance: version conflict")
	ErrInsufficient    = errors.New("finance: insufficient account balance")
)

// Store persists fin_account, fin_payment and fin_payment_allocation.
type Store struct {
	db  *sql.DB
	ids *idgen.Generator
	now clock.Clock
}

// NewStore builds a store.
func NewStore(db *sql.DB, ids *idgen.Generator, now clock.Clock) *Store {
	if now == nil {
		now = clock.System{}
	}
	return &Store{db: db, ids: ids, now: now}
}

// NextID returns a new application id.
func (s *Store) NextID() int64 { return s.ids.Next() }

// NextDocNo reserves and formats the next document number in the current tx.
func (s *Store) NextDocNo(ctx context.Context, tx *sql.Tx, tenantID int64, docType, period, prefix string) (string, error) {
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sys_doc_sequence (tenant_id, doc_type, period, next_no)
		VALUES (?, ?, ?, 1)
		ON DUPLICATE KEY UPDATE next_no = next_no + 1`,
		tenantID, docType, period); err != nil {
		return "", fmt.Errorf("advance finance doc sequence: %w", err)
	}
	var next int64
	if err := tx.QueryRowContext(ctx, `
		SELECT next_no FROM sys_doc_sequence
		WHERE tenant_id = ? AND doc_type = ? AND period = ?
		FOR UPDATE`, tenantID, docType, period).Scan(&next); err != nil {
		return "", fmt.Errorf("read finance doc sequence: %w", err)
	}
	return fmt.Sprintf("%s-%s-%05d", prefix, period, next), nil
}

// ---------- accounts ----------

const accountSelect = `
	SELECT id, tenant_id, name, account_type, initial_amount, balance, enabled
	FROM fin_account`

// ListAccounts returns a page of accounts within the account scope.
func (s *Store) ListAccounts(ctx context.Context, tenantID int64, accountIDs []string, restricted bool, f AccountFilter, page httpx.Pagination) ([]Account, int64, error) {
	where := []string{"tenant_id = ?", "deleted_at IS NULL"}
	args := []any{tenantID}
	appendIn(&where, &args, "id", accountIDs, restricted)
	if f.AccountType != "" {
		where = append(where, "account_type = ?")
		args = append(args, f.AccountType)
	}
	if f.Enabled != nil {
		where = append(where, "enabled = ?")
		args = append(args, boolToInt(*f.Enabled))
	}
	if f.Q != "" {
		like := "%" + strings.TrimSpace(f.Q) + "%"
		where = append(where, "(name LIKE ? OR account_type LIKE ?)")
		args = append(args, like, like)
	}
	whereSQL := " WHERE " + strings.Join(where, " AND ")

	var total int64
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM fin_account"+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count accounts: %w", err)
	}
	queryArgs := append(append([]any{}, args...), page.PageSize, page.Offset())
	rows, err := s.db.QueryContext(ctx, accountSelect+whereSQL+`
		ORDER BY id DESC LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list accounts: %w", err)
	}
	defer rows.Close()
	out := make([]Account, 0, page.PageSize)
	for rows.Next() {
		acc, err := scanAccount(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, acc)
	}
	return out, total, rows.Err()
}

// GetAccount loads one account.
func (s *Store) GetAccount(ctx context.Context, tenantID, id int64) (*Account, error) {
	acc, err := scanAccount(s.db.QueryRowContext(ctx, accountSelect+`
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, tenantID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &acc, nil
}

// AccountNameTaken reports whether another live account uses name.
func (s *Store) AccountNameTaken(ctx context.Context, tenantID int64, name string, excludeID int64) (bool, error) {
	var count int
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM fin_account
		WHERE tenant_id = ? AND name = ? AND id <> ? AND deleted_at IS NULL`,
		tenantID, name, excludeID).Scan(&count); err != nil {
		return false, fmt.Errorf("check account name: %w", err)
	}
	return count > 0, nil
}

// InsertAccount inserts a new account with balance = initial_amount.
func (s *Store) InsertAccount(ctx context.Context, tx *sql.Tx, acc *Account) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO fin_account
		    (id, tenant_id, name, account_type, initial_amount, balance, enabled)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		acc.ID, acc.TenantID, acc.Name, acc.AccountType,
		dec.FormatAmount(acc.InitialAmount), dec.FormatAmount(acc.Balance), boolToInt(acc.Enabled))
	if err != nil {
		return fmt.Errorf("insert account: %w", err)
	}
	return nil
}

// UpdateAccount updates name/type/enabled. initial_amount and balance are
// intentionally immutable outside approved finance documents.
func (s *Store) UpdateAccount(ctx context.Context, tx *sql.Tx, acc *Account) error {
	// MySQL reports 0 affected rows when the row exists but the values are
	// unchanged, so existence is validated by the caller's read instead of
	// RowsAffected.
	if _, err := tx.ExecContext(ctx, `
		UPDATE fin_account SET name = ?, account_type = ?, enabled = ?
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`,
		acc.Name, acc.AccountType, boolToInt(acc.Enabled), acc.TenantID, acc.ID); err != nil {
		return fmt.Errorf("update account: %w", err)
	}
	return nil
}

// LockAccounts locks the requested account rows in ascending id order. The
// stable order prevents deadlocks between transfers in both directions.
func (s *Store) LockAccounts(ctx context.Context, tx *sql.Tx, tenantID int64, ids []int64) (map[int64]Account, error) {
	unique := uniqueSorted(ids)
	out := make(map[int64]Account, len(unique))
	if len(unique) == 0 {
		return out, nil
	}
	placeholders, args := inArgs(tenantID, unique)
	rows, err := tx.QueryContext(ctx, `
		SELECT id, tenant_id, name, account_type, initial_amount, balance, enabled
		FROM fin_account
		WHERE tenant_id = ? AND deleted_at IS NULL AND id IN (`+placeholders+`)
		ORDER BY id
		FOR UPDATE`, args...)
	if err != nil {
		return nil, fmt.Errorf("lock accounts: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		acc, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		out[acc.ID] = acc
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) != len(unique) {
		return nil, ErrNotFound
	}
	return out, nil
}

// UpdateAccountBalance writes an already-computed balance.
func (s *Store) UpdateAccountBalance(ctx context.Context, tx *sql.Tx, tenantID, id int64, balance decimal.Decimal) error {
	res, err := tx.ExecContext(ctx, `
		UPDATE fin_account SET balance = ?
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`,
		dec.FormatAmount(balance), tenantID, id)
	if err != nil {
		return fmt.Errorf("update account balance: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------- payments ----------

const paymentCoreSelect = `
	SELECT id, tenant_id, doc_no, payment_type, partner_id, account_id,
	       target_account_id, source_doc_id, source_doc_type,
	       amount, doc_date, status, remark, serial_no, created_by,
	       approved_by, approved_at, created_at, version
	FROM fin_payment`

const paymentSelect = `
	SELECT p.id, p.tenant_id, p.doc_no, p.payment_type, p.partner_id,
	       COALESCE(mp.name, ''), p.account_id, COALESCE(a.name, ''),
	       p.target_account_id, COALESCE(ta.name, ''),
	       p.source_doc_id, p.source_doc_type,
	       p.amount, p.doc_date, p.status, p.remark, p.serial_no, p.created_by,
	       p.approved_by, p.approved_at, p.created_at, p.version
	FROM fin_payment p
	LEFT JOIN md_partner mp ON mp.tenant_id = p.tenant_id AND mp.id = p.partner_id
	LEFT JOIN fin_account a ON a.tenant_id = p.tenant_id AND a.id = p.account_id
	LEFT JOIN fin_account ta ON ta.tenant_id = p.tenant_id AND ta.id = p.target_account_id`

// ListPayments returns a page of payments within the partner/account scopes.
func (s *Store) ListPayments(ctx context.Context, tenantID int64, partnerIDs []string, pRestricted bool, accountIDs []string, aRestricted bool, f PaymentFilter, page httpx.Pagination) ([]Payment, int64, error) {
	where := []string{"p.tenant_id = ?", "p.deleted_at IS NULL"}
	args := []any{tenantID}
	appendIn(&where, &args, "p.partner_id", partnerIDs, pRestricted)
	if aRestricted {
		if len(accountIDs) == 0 {
			where = append(where, "1 = 0")
		} else {
			condArgs := append([]any{}, args...)
			conds := make([]string, 0, 2)
			for _, col := range []string{"p.account_id", "p.target_account_id"} {
				placeholders := make([]string, len(accountIDs))
				for i, id := range accountIDs {
					placeholders[i] = "?"
					condArgs = append(condArgs, id)
				}
				conds = append(conds, col+" IN ("+strings.Join(placeholders, ",")+")")
			}
			where = append(where, "("+strings.Join(conds, " OR ")+")")
			args = condArgs
		}
	}
	if f.PaymentType != "" {
		where = append(where, "p.payment_type = ?")
		args = append(args, f.PaymentType)
	}
	if f.PartnerID != 0 {
		where = append(where, "p.partner_id = ?")
		args = append(args, f.PartnerID)
	}
	if f.Status != "" {
		where = append(where, "p.status = ?")
		args = append(args, f.Status)
	}
	if f.From != nil {
		where = append(where, "p.doc_date >= ?")
		args = append(args, *f.From)
	}
	if f.To != nil {
		where = append(where, "p.doc_date <= ?")
		args = append(args, *f.To)
	}
	if f.Q != "" {
		like := "%" + strings.TrimSpace(f.Q) + "%"
		where = append(where, "(p.doc_no LIKE ? OR mp.name LIKE ? OR p.remark LIKE ?)")
		args = append(args, like, like, like)
	}
	whereSQL := " WHERE " + strings.Join(where, " AND ")

	var total int64
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM fin_payment p
		LEFT JOIN md_partner mp ON mp.tenant_id = p.tenant_id AND mp.id = p.partner_id`+whereSQL,
		args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count payments: %w", err)
	}
	queryArgs := append(append([]any{}, args...), page.PageSize, page.Offset())
	rows, err := s.db.QueryContext(ctx, paymentSelect+whereSQL+`
		ORDER BY p.doc_date DESC, p.id DESC LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list payments: %w", err)
	}
	defer rows.Close()
	out := make([]Payment, 0, page.PageSize)
	for rows.Next() {
		p, err := scanPaymentJoined(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, p)
	}
	return out, total, rows.Err()
}

// GetPayment loads one payment with partner/account names.
func (s *Store) GetPayment(ctx context.Context, q queryer, tenantID, id int64) (*Payment, error) {
	p, err := scanPaymentJoined(q.QueryRowContext(ctx, paymentSelect+`
		WHERE p.tenant_id = ? AND p.id = ? AND p.deleted_at IS NULL`, tenantID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// LockPayment locks and returns the payment header without joined tables.
func (s *Store) LockPayment(ctx context.Context, tx *sql.Tx, tenantID, id int64) (*Payment, error) {
	p, err := scanPaymentCore(tx.QueryRowContext(ctx, paymentCoreSelect+`
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL FOR UPDATE`, tenantID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// ResolveDefaultAccount returns the first enabled account of accountType, or
// the first enabled account of any type when accountType is empty. Used to pick
// the settlement account of a retail document.
func (s *Store) ResolveDefaultAccount(ctx context.Context, q queryer, tenantID int64, accountType string) (*Account, error) {
	query := accountSelect + ` WHERE tenant_id = ? AND deleted_at IS NULL AND enabled = 1`
	args := []any{tenantID}
	if accountType != "" {
		query += " AND account_type = ?"
		args = append(args, accountType)
	}
	query += " ORDER BY id LIMIT 1"
	acc, err := scanAccount(q.QueryRowContext(ctx, query, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &acc, nil
}

// FindPaymentBySourceTx locks and returns the latest payment created for a
// source document (retail settlement). Returns ErrNotFound when none exists.
func (s *Store) FindPaymentBySourceTx(ctx context.Context, tx *sql.Tx, tenantID, sourceDocID int64, sourceDocType string) (*Payment, error) {
	p, err := scanPaymentCore(tx.QueryRowContext(ctx, paymentCoreSelect+`
		WHERE tenant_id = ? AND source_doc_id = ? AND source_doc_type = ?
		  AND deleted_at IS NULL
		ORDER BY id DESC LIMIT 1 FOR UPDATE`,
		tenantID, sourceDocID, sourceDocType))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// InsertRetailPaymentTx inserts an already-approved retail settlement payment,
// including its source link and approver.
func (s *Store) InsertRetailPaymentTx(ctx context.Context, tx *sql.Tx, p *Payment) error {
	var approvedBy, approvedAt any
	if p.ApprovedBy != nil {
		approvedBy = *p.ApprovedBy
	}
	if p.ApprovedAt != nil {
		approvedAt = *p.ApprovedAt
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO fin_payment
		    (id, tenant_id, doc_no, payment_type, partner_id, account_id,
		     target_account_id, source_doc_id, source_doc_type, amount, doc_date,
		     status, remark, created_by, approved_by, approved_at, version)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.TenantID, p.DocNo, p.PaymentType, nullableID(p.PartnerID), p.AccountID,
		nullableID(p.TargetAccountID), nullableID(p.SourceDocID), nullString(p.SourceDocType),
		dec.FormatAmount(p.Amount), p.DocDate, p.Status, nullString(p.Remark),
		p.CreatedBy, approvedBy, approvedAt, p.Version)
	if err != nil {
		return fmt.Errorf("insert retail payment: %w", err)
	}
	return nil
}

// UpdateRetailPaymentTx re-approves an existing (voided) retail payment with
// the resolved account/content and bumps its version.
func (s *Store) UpdateRetailPaymentTx(ctx context.Context, tx *sql.Tx, p *Payment, approvedBy *int64, approvedAt *time.Time) error {
	var approvedByArg, approvedAtArg any
	if approvedBy != nil {
		approvedByArg = *approvedBy
	}
	if approvedAt != nil {
		approvedAtArg = *approvedAt
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE fin_payment
		SET account_id = ?, amount = ?, doc_date = ?, remark = ?,
		    status = ?, approved_by = ?, approved_at = ?, version = version + 1
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`,
		p.AccountID, dec.FormatAmount(p.Amount), p.DocDate, nullString(p.Remark),
		p.Status, approvedByArg, approvedAtArg, p.TenantID, p.ID)
	if err != nil {
		return fmt.Errorf("update retail payment: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// LoadAllocations returns a payment's allocations joined with bill state.
func (s *Store) LoadAllocations(ctx context.Context, q queryer, tenantID, paymentID int64) ([]Allocation, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT al.id, al.bill_id, COALESCE(d.doc_no, ''), COALESCE(d.doc_type, ''),
		       d.doc_date, d.total_amount, d.paid_amount, d.debt_amount, al.amount
		FROM fin_payment_allocation al
		LEFT JOIN biz_document d
		       ON d.tenant_id = al.tenant_id AND d.id = al.bill_id AND d.deleted_at IS NULL
		WHERE al.tenant_id = ? AND al.payment_id = ?
		ORDER BY al.id`, tenantID, paymentID)
	if err != nil {
		return nil, fmt.Errorf("load allocations: %w", err)
	}
	defer rows.Close()
	out := make([]Allocation, 0)
	for rows.Next() {
		var (
			a         Allocation
			billID    sql.NullInt64
			docDate   sql.NullTime
			total     sql.NullString
			paid      sql.NullString
			debt      sql.NullString
			amountRaw string
		)
		if err := rows.Scan(&a.ID, &billID, &a.BillDocNo, &a.BillDocType,
			&docDate, &total, &paid, &debt, &amountRaw); err != nil {
			return nil, fmt.Errorf("scan allocation: %w", err)
		}
		if billID.Valid {
			a.BillID = billID.Int64
		}
		if docDate.Valid {
			a.BillDate = docDate.Time.UTC()
		}
		var err error
		if a.BillTotal, err = dec.FromDB(total.String); err != nil {
			return nil, err
		}
		if a.BillPaid, err = dec.FromDB(paid.String); err != nil {
			return nil, err
		}
		if a.BillDebt, err = dec.FromDB(debt.String); err != nil {
			return nil, err
		}
		if a.Amount, err = dec.FromDB(amountRaw); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// LoadCredits returns the return-credit applications of one payment.
func (s *Store) LoadCredits(ctx context.Context, q queryer, tenantID, paymentID int64) ([]PaymentCredit, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT c.id, c.return_bill_id, COALESCE(rb.doc_no, ''),
		       c.target_bill_id, COALESCE(tb.doc_no, ''), c.amount
		FROM fin_payment_credit c
		LEFT JOIN biz_document rb
		       ON rb.tenant_id = c.tenant_id AND rb.id = c.return_bill_id
		LEFT JOIN biz_document tb
		       ON tb.tenant_id = c.tenant_id AND tb.id = c.target_bill_id
		WHERE c.tenant_id = ? AND c.payment_id = ?
		ORDER BY c.id`, tenantID, paymentID)
	if err != nil {
		return nil, fmt.Errorf("load payment credits: %w", err)
	}
	defer rows.Close()
	out := make([]PaymentCredit, 0)
	for rows.Next() {
		var (
			c         PaymentCredit
			amountRaw string
		)
		if err := rows.Scan(&c.ID, &c.ReturnBillID, &c.ReturnDocNo,
			&c.TargetBillID, &c.TargetDocNo, &amountRaw); err != nil {
			return nil, fmt.Errorf("scan payment credit: %w", err)
		}
		if c.Amount, err = dec.FromDB(amountRaw); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// InsertCredits inserts return-credit applications.
func (s *Store) InsertCredits(ctx context.Context, tx *sql.Tx, tenantID, paymentID int64, credits []PaymentCreditInput) error {
	for _, c := range credits {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO fin_payment_credit
			    (id, tenant_id, payment_id, return_bill_id, target_bill_id, amount)
			VALUES (?, ?, ?, ?, ?, ?)`,
			s.ids.Next(), tenantID, paymentID, c.ReturnBillID, c.TargetBillID,
			dec.FormatAmount(c.Amount)); err != nil {
			return fmt.Errorf("insert payment credit: %w", err)
		}
	}
	return nil
}

// DeleteCredits removes a draft's credits before a full replace.
func (s *Store) DeleteCredits(ctx context.Context, tx *sql.Tx, tenantID, paymentID int64) error {
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM fin_payment_credit WHERE tenant_id = ? AND payment_id = ?`,
		tenantID, paymentID); err != nil {
		return fmt.Errorf("delete payment credits: %w", err)
	}
	return nil
}

// LoadAttachments returns the voucher attachments of one payment, joined with
// their file metadata.
func (s *Store) LoadAttachments(ctx context.Context, q queryer, tenantID, paymentID int64) ([]PaymentAttachment, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT a.id, a.file_id, f.original_name, f.content_type, f.size_bytes, a.sort_order
		FROM fin_payment_attachment a
		JOIN sys_file f ON f.tenant_id = a.tenant_id AND f.id = a.file_id AND f.deleted_at IS NULL
		WHERE a.tenant_id = ? AND a.payment_id = ?
		ORDER BY a.sort_order, a.id`, tenantID, paymentID)
	if err != nil {
		return nil, fmt.Errorf("load payment attachments: %w", err)
	}
	defer rows.Close()
	out := make([]PaymentAttachment, 0)
	for rows.Next() {
		var a PaymentAttachment
		if err := rows.Scan(&a.ID, &a.FileID, &a.FileName, &a.ContentType,
			&a.SizeBytes, &a.SortOrder); err != nil {
			return nil, fmt.Errorf("scan payment attachment: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// InsertAttachments inserts voucher attachment rows in the given order.
func (s *Store) InsertAttachments(ctx context.Context, tx *sql.Tx, tenantID, paymentID int64, fileIDs []int64) error {
	for i, fileID := range fileIDs {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO fin_payment_attachment
			    (id, tenant_id, payment_id, file_id, sort_order)
			VALUES (?, ?, ?, ?, ?)`,
			s.ids.Next(), tenantID, paymentID, fileID, i); err != nil {
			return fmt.Errorf("insert payment attachment: %w", err)
		}
	}
	return nil
}

// DeleteAttachments removes a draft's voucher rows before a full replace.
func (s *Store) DeleteAttachments(ctx context.Context, tx *sql.Tx, tenantID, paymentID int64) error {
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM fin_payment_attachment WHERE tenant_id = ? AND payment_id = ?`,
		tenantID, paymentID); err != nil {
		return fmt.Errorf("delete payment attachments: %w", err)
	}
	return nil
}

// CountLiveFiles returns how many of the requested file ids exist in the
// tenant. Used to validate voucher attachments before insert.
func (s *Store) CountLiveFiles(ctx context.Context, q queryer, tenantID int64, fileIDs []int64) (int, error) {
	unique := uniqueSorted(fileIDs)
	if len(unique) == 0 {
		return 0, nil
	}
	placeholders, args := inArgs(tenantID, unique)
	var count int
	err := q.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM sys_file
		WHERE tenant_id = ? AND deleted_at IS NULL AND id IN (`+placeholders+`)`,
		args...).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count voucher files: %w", err)
	}
	return count, nil
}

// InsertPayment inserts a draft header.
func (s *Store) InsertPayment(ctx context.Context, tx *sql.Tx, p *Payment) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO fin_payment
		    (id, tenant_id, doc_no, payment_type, partner_id, account_id,
		     target_account_id, amount, doc_date, status, remark, serial_no,
		     created_by, version)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.TenantID, p.DocNo, p.PaymentType, nullableID(p.PartnerID),
		p.AccountID, nullableID(p.TargetAccountID), dec.FormatAmount(p.Amount),
		p.DocDate, p.Status, nullString(p.Remark), nullString(p.SerialNo),
		p.CreatedBy, p.Version)
	if err != nil {
		return fmt.Errorf("insert payment: %w", err)
	}
	return nil
}

// InsertAllocations inserts allocation rows.
func (s *Store) InsertAllocations(ctx context.Context, tx *sql.Tx, tenantID, paymentID int64, allocations []AllocationInput) error {
	for _, a := range allocations {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO fin_payment_allocation (id, tenant_id, payment_id, bill_id, amount)
			VALUES (?, ?, ?, ?, ?)`,
			s.ids.Next(), tenantID, paymentID, a.BillID, dec.FormatAmount(a.Amount)); err != nil {
			return fmt.Errorf("insert allocation: %w", err)
		}
	}
	return nil
}

// DeleteAllocations removes a draft's allocations before a full replace.
func (s *Store) DeleteAllocations(ctx context.Context, tx *sql.Tx, tenantID, paymentID int64) error {
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM fin_payment_allocation WHERE tenant_id = ? AND payment_id = ?`,
		tenantID, paymentID); err != nil {
		return fmt.Errorf("delete allocations: %w", err)
	}
	return nil
}

// UpdatePaymentContent updates a draft with the optimistic version guard.
func (s *Store) UpdatePaymentContent(ctx context.Context, tx *sql.Tx, p *Payment, expectedVersion int) error {
	res, err := tx.ExecContext(ctx, `
		UPDATE fin_payment
		SET partner_id = ?, account_id = ?, target_account_id = ?, amount = ?,
		    doc_date = ?, remark = ?, serial_no = ?, version = version + 1
		WHERE tenant_id = ? AND id = ? AND version = ? AND status = 'DRAFT'`,
		nullableID(p.PartnerID), p.AccountID, nullableID(p.TargetAccountID),
		dec.FormatAmount(p.Amount), p.DocDate, nullString(p.Remark),
		nullString(p.SerialNo), p.TenantID, p.ID, expectedVersion)
	if err != nil {
		return fmt.Errorf("update payment: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrVersionConflict
	}
	return nil
}

// UpdatePaymentStatus writes the next state and bumps the version.
func (s *Store) UpdatePaymentStatus(ctx context.Context, tx *sql.Tx, p *Payment, approvedBy *int64, approvedAt *time.Time) error {
	var approvedByArg, approvedAtArg any
	if approvedBy != nil {
		approvedByArg = *approvedBy
	}
	if approvedAt != nil {
		approvedAtArg = *approvedAt
	}
	res, err := tx.ExecContext(ctx, `
		UPDATE fin_payment
		SET status = ?, approved_by = ?, approved_at = ?, version = version + 1
		WHERE tenant_id = ? AND id = ?`,
		p.Status, approvedByArg, approvedAtArg, p.TenantID, p.ID)
	if err != nil {
		return fmt.Errorf("update payment status: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ---------- scanners and helpers ----------

func scanAccount(row interface{ Scan(dest ...any) error }) (Account, error) {
	var (
		acc     Account
		initial string
		balance string
		enabled int
	)
	if err := row.Scan(&acc.ID, &acc.TenantID, &acc.Name, &acc.AccountType,
		&initial, &balance, &enabled); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Account{}, sql.ErrNoRows
		}
		return Account{}, fmt.Errorf("scan account: %w", err)
	}
	var err error
	if acc.InitialAmount, err = dec.FromDB(initial); err != nil {
		return Account{}, err
	}
	if acc.Balance, err = dec.FromDB(balance); err != nil {
		return Account{}, err
	}
	acc.Enabled = enabled == 1
	return acc, nil
}

func scanPaymentCore(row interface{ Scan(dest ...any) error }) (Payment, error) {
	var (
		p          Payment
		partnerID  sql.NullInt64
		targetID   sql.NullInt64
		sourceID   sql.NullInt64
		sourceType sql.NullString
		amount     string
		remark     sql.NullString
		serialNo   sql.NullString
		approved   sql.NullInt64
		approvedAt sql.NullTime
	)
	if err := row.Scan(&p.ID, &p.TenantID, &p.DocNo, &p.PaymentType, &partnerID,
		&p.AccountID, &targetID, &sourceID, &sourceType, &amount, &p.DocDate, &p.Status, &remark,
		&serialNo, &p.CreatedBy, &approved, &approvedAt, &p.CreatedAt, &p.Version); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Payment{}, sql.ErrNoRows
		}
		return Payment{}, fmt.Errorf("scan payment: %w", err)
	}
	if partnerID.Valid {
		p.PartnerID = partnerID.Int64
	}
	if targetID.Valid {
		p.TargetAccountID = targetID.Int64
	}
	if sourceID.Valid {
		p.SourceDocID = sourceID.Int64
	}
	p.SourceDocType = sourceType.String
	p.Remark = remark.String
	p.SerialNo = serialNo.String
	var err error
	if p.Amount, err = dec.FromDB(amount); err != nil {
		return Payment{}, err
	}
	if approved.Valid {
		v := approved.Int64
		p.ApprovedBy = &v
	}
	if approvedAt.Valid {
		t := approvedAt.Time.UTC()
		p.ApprovedAt = &t
	}
	return p, nil
}

func scanPaymentJoined(row interface{ Scan(dest ...any) error }) (Payment, error) {
	var (
		p          Payment
		partnerID  sql.NullInt64
		partner    sql.NullString
		targetID   sql.NullInt64
		targetName sql.NullString
		sourceID   sql.NullInt64
		sourceType sql.NullString
		amount     string
		remark     sql.NullString
		serialNo   sql.NullString
		approved   sql.NullInt64
		approvedAt sql.NullTime
	)
	if err := row.Scan(&p.ID, &p.TenantID, &p.DocNo, &p.PaymentType, &partnerID,
		&partner, &p.AccountID, &p.AccountName, &targetID, &targetName,
		&sourceID, &sourceType, &amount, &p.DocDate, &p.Status, &remark,
		&serialNo, &p.CreatedBy, &approved, &approvedAt, &p.CreatedAt, &p.Version); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Payment{}, sql.ErrNoRows
		}
		return Payment{}, fmt.Errorf("scan payment: %w", err)
	}
	if partnerID.Valid {
		p.PartnerID = partnerID.Int64
	}
	p.PartnerName = partner.String
	if targetID.Valid {
		p.TargetAccountID = targetID.Int64
	}
	p.TargetName = targetName.String
	if sourceID.Valid {
		p.SourceDocID = sourceID.Int64
	}
	p.SourceDocType = sourceType.String
	p.Remark = remark.String
	p.SerialNo = serialNo.String
	var err error
	if p.Amount, err = dec.FromDB(amount); err != nil {
		return Payment{}, err
	}
	if approved.Valid {
		v := approved.Int64
		p.ApprovedBy = &v
	}
	if approvedAt.Valid {
		t := approvedAt.Time.UTC()
		p.ApprovedAt = &t
	}
	return p, nil
}

type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func uniqueSorted(ids []int64) []int64 {
	seen := make(map[int64]struct{}, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func inArgs(tenantID int64, ids []int64) (string, []any) {
	placeholders := make([]string, len(ids))
	args := make([]any, 0, len(ids)+1)
	args = append(args, tenantID)
	for i, id := range ids {
		placeholders[i] = "?"
		args = append(args, id)
	}
	return strings.Join(placeholders, ","), args
}

func appendIn(where *[]string, args *[]any, col string, ids []string, restricted bool) {
	if !restricted {
		return
	}
	if len(ids) == 0 {
		*where = append(*where, "1 = 0")
		return
	}
	placeholders := make([]string, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		*args = append(*args, id)
	}
	*where = append(*where, col+" IN ("+strings.Join(placeholders, ",")+")")
}

func nullableID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

func nullString(v string) any {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	return v
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
