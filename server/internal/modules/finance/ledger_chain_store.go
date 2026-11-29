package finance

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/dec"
)

// LedgerChainAccount is one enabled account visible to the caller. InitialAmount
// is the balance before any movement, which anchors the opening balance.
type LedgerChainAccount struct {
	ID            int64
	Name          string
	AccountType   string
	InitialAmount decimal.Decimal
	Balance       decimal.Decimal
}

// ledgerPaymentMovement is one approved payment touching a ledger account. A
// transfer carries both the source and target account so the service can expand
// it into two signed rows.
type ledgerPaymentMovement struct {
	ID              int64
	DocNo           string
	PaymentType     string
	PartnerName     string
	AccountID       int64
	AccountName     string
	AccountType     string
	TargetAccountID int64
	TargetName      string
	TargetType      string
	Amount          decimal.Decimal
	DocDate         time.Time
	Remark          string
	HasAR           bool
	HasAP           bool
}

// ledgerAdjustmentMovement is one signed balance correction.
type ledgerAdjustmentMovement struct {
	ID          int64
	DocNo       string
	AccountID   int64
	AccountName string
	AccountType string
	Amount      decimal.Decimal
	Reason      string
	CreatedAt   time.Time
}

// LedgerChainAccounts returns enabled accounts inside the account data scope
// together with the sum of their current balance.
func (s *Store) LedgerChainAccounts(ctx context.Context, tenantID int64, accountIDs []string, restricted bool) ([]LedgerChainAccount, decimal.Decimal, error) {
	where := []string{"tenant_id = ?", "deleted_at IS NULL", "enabled = 1"}
	args := []any{tenantID}
	appendIn(&where, &args, "id", accountIDs, restricted)

	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, account_type, initial_amount, balance
		FROM fin_account
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY id`, args...)
	if err != nil {
		return nil, decimal.Zero, fmt.Errorf("list ledger chain accounts: %w", err)
	}
	defer rows.Close()

	out := make([]LedgerChainAccount, 0)
	total := decimal.Zero
	for rows.Next() {
		var (
			acc              LedgerChainAccount
			initial, balance string
		)
		if err := rows.Scan(&acc.ID, &acc.Name, &acc.AccountType, &initial, &balance); err != nil {
			return nil, decimal.Zero, fmt.Errorf("scan ledger chain account: %w", err)
		}
		var perr error
		if acc.InitialAmount, perr = dec.FromDB(initial); perr != nil {
			return nil, decimal.Zero, perr
		}
		if acc.Balance, perr = dec.FromDB(balance); perr != nil {
			return nil, decimal.Zero, perr
		}
		total = total.Add(acc.Balance)
		out = append(out, acc)
	}
	return out, total, rows.Err()
}

// LedgerChainPayments returns approved payments up to and including to that
// touch any of the account ids on either side of a transfer.
func (s *Store) LedgerChainPayments(ctx context.Context, tenantID int64, accountIDs []int64, to time.Time) ([]ledgerPaymentMovement, error) {
	if len(accountIDs) == 0 {
		return nil, nil
	}
	where := []string{
		"p.tenant_id = ?",
		"p.deleted_at IS NULL",
		"p.status = ?",
		"p.doc_date <= ?",
	}
	args := []any{tenantID, StatusApproved, to}

	srcCond, srcArgs := int64In("p.account_id", accountIDs)
	tgtCond, tgtArgs := int64In("p.target_account_id", accountIDs)
	where = append(where, "("+srcCond+" OR (p.payment_type = '"+TypeTransfer+"' AND "+tgtCond+"))")
	args = append(args, srcArgs...)
	args = append(args, tgtArgs...)

	query := `
		SELECT p.id, p.doc_no, p.payment_type, COALESCE(mp.name, ''),
		       p.account_id, COALESCE(a.name, ''), COALESCE(a.account_type, ''),
		       p.target_account_id, COALESCE(ta.name, ''), COALESCE(ta.account_type, ''),
		       p.amount, p.doc_date, COALESCE(p.remark, ''),
		       EXISTS (
		         SELECT 1 FROM fin_payment_allocation al
		         JOIN biz_document d
		           ON d.tenant_id = al.tenant_id AND d.id = al.bill_id AND d.deleted_at IS NULL
		         WHERE al.tenant_id = p.tenant_id AND al.payment_id = p.id
		           AND d.doc_type IN (` + sqlStringList(DocTypesForFamily(FamilyAR)) + `)
		       ) AS has_ar,
		       EXISTS (
		         SELECT 1 FROM fin_payment_allocation al
		         JOIN biz_document d
		           ON d.tenant_id = al.tenant_id AND d.id = al.bill_id AND d.deleted_at IS NULL
		         WHERE al.tenant_id = p.tenant_id AND al.payment_id = p.id
		           AND d.doc_type IN (` + sqlStringList(DocTypesForFamily(FamilyAP)) + `)
		       ) AS has_ap
		FROM fin_payment p
		LEFT JOIN md_partner mp ON mp.tenant_id = p.tenant_id AND mp.id = p.partner_id
		LEFT JOIN fin_account a ON a.tenant_id = p.tenant_id AND a.id = p.account_id
		LEFT JOIN fin_account ta ON ta.tenant_id = p.tenant_id AND ta.id = p.target_account_id
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY p.doc_date, p.id`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list ledger chain payments: %w", err)
	}
	defer rows.Close()

	out := make([]ledgerPaymentMovement, 0)
	for rows.Next() {
		var (
			row          ledgerPaymentMovement
			targetID     sql.NullInt64
			amountRaw    string
			hasAR, hasAP int
		)
		if err := rows.Scan(&row.ID, &row.DocNo, &row.PaymentType, &row.PartnerName,
			&row.AccountID, &row.AccountName, &row.AccountType,
			&targetID, &row.TargetName, &row.TargetType,
			&amountRaw, &row.DocDate, &row.Remark, &hasAR, &hasAP); err != nil {
			return nil, fmt.Errorf("scan ledger chain payment: %w", err)
		}
		if targetID.Valid {
			row.TargetAccountID = targetID.Int64
		}
		if row.Amount, err = dec.FromDB(amountRaw); err != nil {
			return nil, err
		}
		row.HasAR = hasAR != 0
		row.HasAP = hasAP != 0
		out = append(out, row)
	}
	return out, rows.Err()
}

// LedgerChainAdjustments returns signed corrections up to and including the
// end date. Reversed originals stay in the chain because the reversal is an
// additional opposing row.
func (s *Store) LedgerChainAdjustments(ctx context.Context, tenantID int64, accountIDs []int64, to time.Time) ([]ledgerAdjustmentMovement, error) {
	if len(accountIDs) == 0 {
		return nil, nil
	}
	where := []string{
		"a.tenant_id = ?",
		"a.created_at < DATE_ADD(?, INTERVAL 1 DAY)",
	}
	args := []any{tenantID, to}
	accCond, accArgs := int64In("a.account_id", accountIDs)
	where = append(where, accCond)
	args = append(args, accArgs...)

	rows, err := s.db.QueryContext(ctx, `
		SELECT a.id, a.doc_no, a.account_id, COALESCE(acc.name, ''),
		       COALESCE(acc.account_type, ''), a.amount, a.reason, a.created_at
		FROM fin_account_adjustment a
		LEFT JOIN fin_account acc
		  ON acc.tenant_id = a.tenant_id AND acc.id = a.account_id
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY a.created_at, a.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("list ledger chain adjustments: %w", err)
	}
	defer rows.Close()

	out := make([]ledgerAdjustmentMovement, 0)
	for rows.Next() {
		var (
			row       ledgerAdjustmentMovement
			amountRaw string
		)
		if err := rows.Scan(&row.ID, &row.DocNo, &row.AccountID, &row.AccountName,
			&row.AccountType, &amountRaw, &row.Reason, &row.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan ledger chain adjustment: %w", err)
		}
		if row.Amount, err = dec.FromDB(amountRaw); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// int64In renders an IN list for ids trusted from the store.
func int64In(column string, ids []int64) (string, []any) {
	placeholders := make([]string, len(ids))
	args := make([]any, 0, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		args = append(args, id)
	}
	return column + " IN (" + strings.Join(placeholders, ",") + ")", args
}

// sqlStringList quotes a trusted constant list for SQL. Only compile-time
// document types pass through here.
func sqlStringList(values []string) string {
	quoted := make([]string, len(values))
	for i, value := range values {
		quoted[i] = "'" + strings.ReplaceAll(value, "'", "''") + "'"
	}
	return strings.Join(quoted, ",")
}
