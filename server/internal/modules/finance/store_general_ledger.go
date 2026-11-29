package finance

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/dec"
)

// GeneralLedgerAccount is one enabled account and its current balance.
type GeneralLedgerAccount struct {
	ID          int64
	Name        string
	AccountType string
	Balance     decimal.Decimal
}

// GeneralLedgerAccounts returns enabled accounts within the account scope and
// their summed balance, which is the ledger's total_balance.
func (s *Store) GeneralLedgerAccounts(ctx context.Context, tenantID int64, accountIDs []string, restricted bool) ([]GeneralLedgerAccount, decimal.Decimal, error) {
	where := []string{"tenant_id = ?", "deleted_at IS NULL", "enabled = 1"}
	args := []any{tenantID}
	appendIn(&where, &args, "id", accountIDs, restricted)

	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, account_type, balance
		FROM fin_account
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY id`, args...)
	if err != nil {
		return nil, decimal.Zero, fmt.Errorf("list general ledger accounts: %w", err)
	}
	defer rows.Close()

	out := make([]GeneralLedgerAccount, 0)
	total := decimal.Zero
	for rows.Next() {
		var (
			acc     GeneralLedgerAccount
			balance string
		)
		if err := rows.Scan(&acc.ID, &acc.Name, &acc.AccountType, &balance); err != nil {
			return nil, decimal.Zero, fmt.Errorf("scan general ledger account: %w", err)
		}
		if acc.Balance, err = dec.FromDB(balance); err != nil {
			return nil, decimal.Zero, err
		}
		total = total.Add(acc.Balance)
		out = append(out, acc)
	}
	return out, total, rows.Err()
}

// OpenBillTotal sums the positive open debt of one AR/AP family within the
// partner scope, reusing the shared bill filter used by the AR/AP endpoint.
func (s *Store) OpenBillTotal(ctx context.Context, tenantID int64, partnerIDs []string, restricted bool, family string) (decimal.Decimal, error) {
	whereSQL, args := billFilter(tenantID, partnerIDs, restricted, ARAPFilter{Family: family})
	whereSQL += " AND d.debt_amount > 0"

	var raw string
	if err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(d.debt_amount), 0)
		FROM biz_document d`+whereSQL, args...).Scan(&raw); err != nil {
		return decimal.Zero, fmt.Errorf("sum open %s bills: %w", family, err)
	}
	return dec.FromDB(raw)
}

// GeneralLedgerPayments returns approved payments in the period touching an
// account in scope (either side of a transfer). Partner scope is applied the
// same way as the payment list.
func (s *Store) GeneralLedgerPayments(ctx context.Context, tenantID int64, accountIDs []string, accountRestricted bool, partnerIDs []string, partnerRestricted bool, from, to time.Time) ([]Payment, error) {
	where := []string{
		"p.tenant_id = ?",
		"p.deleted_at IS NULL",
		"p.status = 'APPROVED'",
		"p.doc_date >= ?",
		"p.doc_date <= ?",
	}
	args := []any{tenantID, from, to}
	appendAccountEitherSide(&where, &args, []string{"p.account_id", "p.target_account_id"}, accountIDs, accountRestricted)
	appendIn(&where, &args, "p.partner_id", partnerIDs, partnerRestricted)

	rows, err := s.db.QueryContext(ctx,
		paymentSelect+" WHERE "+strings.Join(where, " AND ")+`
		ORDER BY p.doc_date DESC, p.id DESC`, args...)
	if err != nil {
		return nil, fmt.Errorf("list general ledger payments: %w", err)
	}
	defer rows.Close()

	out := make([]Payment, 0)
	for rows.Next() {
		p, err := scanPaymentJoined(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// appendAccountEitherSide restricts a payment query to rows whose account or
// transfer target is in the allowed set.
func appendAccountEitherSide(where *[]string, args *[]any, columns []string, accountIDs []string, restricted bool) {
	if !restricted {
		return
	}
	if len(accountIDs) == 0 {
		*where = append(*where, "1 = 0")
		return
	}
	conds := make([]string, 0, len(columns))
	for _, column := range columns {
		placeholders := make([]string, len(accountIDs))
		for i, id := range accountIDs {
			placeholders[i] = "?"
			*args = append(*args, id)
		}
		conds = append(conds, column+" IN ("+strings.Join(placeholders, ",")+")")
	}
	*where = append(*where, "("+strings.Join(conds, " OR ")+")")
}
