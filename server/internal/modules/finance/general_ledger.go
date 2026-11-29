package finance

import (
	"context"
	"time"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/scope"
)

// GeneralLedgerPeriodDTO is the queried ledger window.
type GeneralLedgerPeriodDTO struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// GeneralLedgerAccountDTO is one enabled account row and its current balance.
type GeneralLedgerAccountDTO struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Balance string `json:"balance"`
}

// GeneralLedgerEntryDTO is one approved payment line on an account. Transfers
// produce two rows (source OUT and target IN) sharing the same payment id.
type GeneralLedgerEntryDTO struct {
	ID          string `json:"id"`
	DocNo       string `json:"doc_no"`
	DocDate     string `json:"doc_date"`
	PaymentType string `json:"payment_type"`
	AccountID   string `json:"account_id"`
	AccountName string `json:"account_name"`
	PartnerName string `json:"partner_name"`
	Amount      string `json:"amount"`
	Direction   int    `json:"direction"` // +1 inflow, -1 outflow
	Remark      string `json:"remark"`
	CreatedAt   string `json:"created_at"`
}

// GeneralLedgerDTO is the finance general-ledger read model.
type GeneralLedgerDTO struct {
	AsOf         string                    `json:"as_of"`
	Period       GeneralLedgerPeriodDTO    `json:"period"`
	TotalBalance string                    `json:"total_balance"`
	Receivable   string                    `json:"receivable"`
	Payable      string                    `json:"payable"`
	NetBalance   string                    `json:"net_balance"`
	Accounts     []GeneralLedgerAccountDTO `json:"accounts"`
	Entries      []GeneralLedgerEntryDTO   `json:"entries"`
}

// GeneralLedger returns enabled account balances, open AR/AP totals and the
// approved cash movements of the period. Account scope restricts balances and
// entries; AR/AP uses the AR/AP partner scope and entries use the payment
// partner scope, matching the dedicated list endpoints.
func (s *Service) GeneralLedger(ctx context.Context, tenantID int64, caps *authx.Capabilities, f LedgerFilter) (*GeneralLedgerDTO, error) {
	now := dateOnly(s.now.Now())
	from, to, err := resolveLedgerPeriod(now, f.From, f.To)
	if err != nil {
		return nil, err
	}

	accountIDs, accountRestricted := scope.AccountIDs(caps, ScopeAccount)
	accounts, totalBalance, err := s.store.GeneralLedgerAccounts(ctx, tenantID, accountIDs, accountRestricted)
	if err != nil {
		return nil, internal(err)
	}

	arapPartnerIDs, arapRestricted := scope.PartnerIDs(caps, ScopeARAP)
	receivable, err := s.store.OpenBillTotal(ctx, tenantID, arapPartnerIDs, arapRestricted, FamilyAR)
	if err != nil {
		return nil, internal(err)
	}
	payable, err := s.store.OpenBillTotal(ctx, tenantID, arapPartnerIDs, arapRestricted, FamilyAP)
	if err != nil {
		return nil, internal(err)
	}

	paymentPartnerIDs, paymentRestricted := scope.PartnerIDs(caps, ScopePayment)
	payments, err := s.store.GeneralLedgerPayments(ctx, tenantID,
		accountIDs, accountRestricted, paymentPartnerIDs, paymentRestricted, from, to)
	if err != nil {
		return nil, internal(err)
	}
	entries := expandGeneralLedgerEntries(payments, func(id int64) bool {
		return scope.Contains(accountIDs, accountRestricted, id)
	})

	accountRows := make([]GeneralLedgerAccountDTO, 0, len(accounts))
	for _, acc := range accounts {
		accountRows = append(accountRows, GeneralLedgerAccountDTO{
			ID:      idString(acc.ID),
			Name:    acc.Name,
			Type:    acc.AccountType,
			Balance: dec.FormatAmount(acc.Balance),
		})
	}

	return &GeneralLedgerDTO{
		AsOf:         now.Format("2006-01-02"),
		Period:       GeneralLedgerPeriodDTO{From: from.Format("2006-01-02"), To: to.Format("2006-01-02")},
		TotalBalance: dec.FormatAmount(totalBalance),
		Receivable:   dec.FormatAmount(receivable),
		Payable:      dec.FormatAmount(payable),
		NetBalance:   dec.FormatAmount(totalBalance.Add(receivable).Sub(payable)),
		Accounts:     accountRows,
		Entries:      entries,
	}, nil
}

// resolveLedgerPeriod defaults an omitted range to the current month through
// today, and rejects ranges whose end precedes their start.
func resolveLedgerPeriod(now time.Time, from, to *time.Time) (time.Time, time.Time, error) {
	now = dateOnly(now)
	end := now
	if to != nil {
		end = dateOnly(*to)
	}
	start := time.Date(end.Year(), end.Month(), 1, 0, 0, 0, 0, time.UTC)
	if from != nil {
		start = dateOnly(*from)
	}
	if end.Before(start) {
		return time.Time{}, time.Time{}, apperr.Validation("to must be on or after from")
	}
	return start, end, nil
}

// expandGeneralLedgerEntries turns approved payments into signed account rows.
// Transfers are split into their source (-1) and target (+1) sides so the
// ledger stays balanced. accountAllowed enforces the account data scope per
// side, including when only one side of a transfer is in scope.
func expandGeneralLedgerEntries(payments []Payment, accountAllowed func(int64) bool) []GeneralLedgerEntryDTO {
	out := make([]GeneralLedgerEntryDTO, 0, len(payments))
	entry := func(p Payment, accountID int64, accountName string, direction int) GeneralLedgerEntryDTO {
		return GeneralLedgerEntryDTO{
			ID:          idString(p.ID),
			DocNo:       p.DocNo,
			DocDate:     p.DocDate.UTC().Format("2006-01-02"),
			PaymentType: p.PaymentType,
			AccountID:   idString(accountID),
			AccountName: accountName,
			PartnerName: p.PartnerName,
			Amount:      dec.FormatAmount(p.Amount),
			Direction:   direction,
			Remark:      p.Remark,
			CreatedAt:   p.CreatedAt.UTC().Format(time.RFC3339),
		}
	}
	for _, p := range payments {
		switch p.PaymentType {
		case TypeReceipt:
			if accountAllowed(p.AccountID) {
				out = append(out, entry(p, p.AccountID, p.AccountName, 1))
			}
		case TypePayment:
			if accountAllowed(p.AccountID) {
				out = append(out, entry(p, p.AccountID, p.AccountName, -1))
			}
		case TypeTransfer:
			if accountAllowed(p.AccountID) {
				out = append(out, entry(p, p.AccountID, p.AccountName, -1))
			}
			if accountAllowed(p.TargetAccountID) {
				out = append(out, entry(p, p.TargetAccountID, p.TargetName, 1))
			}
		}
	}
	return out
}
