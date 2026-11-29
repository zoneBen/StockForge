package finance

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/scope"
)

// Ledger source kinds exposed by the chronological chain ledger.
const (
	LedgerSourcePayment    = "PAYMENT"
	LedgerSourceAdjustment = "ADJUSTMENT"
)

// LedgerChainFilter scopes the chronological ledger. AccountID zero means all
// visible accounts; otherwise only movements touching that account are chained.
type LedgerChainFilter struct {
	AccountID int64
	From      *time.Time
	To        *time.Time
}

// LedgerChainAccountDTO is one visible account with its current balance.
type LedgerChainAccountDTO struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	AccountType string `json:"account_type"`
	Balance     string `json:"balance"`
}

// LedgerChainRowDTO is one signed movement in the chronological chain.
type LedgerChainRowDTO struct {
	ID            string `json:"id"`
	OccurredAt    string `json:"occurred_at"`
	PartnerName   string `json:"partner_name"`
	Reason        string `json:"reason"`
	AccountID     string `json:"account_id"`
	AccountName   string `json:"account_name"`
	AccountType   string `json:"account_type"`
	Amount        string `json:"amount"`
	BalanceBefore string `json:"balance_before"`
	BalanceAfter  string `json:"balance_after"`
	SourceKind    string `json:"source_kind"`
	PaymentType   string `json:"payment_type"`
	DocNo         string `json:"doc_no"`
}

// LedgerChainPaginationDTO is the in-memory page descriptor.
type LedgerChainPaginationDTO struct {
	Page     int   `json:"page"`
	PageSize int   `json:"page_size"`
	Total    int64 `json:"total"`
}

// LedgerChainDTO is the chronological general ledger read model.
type LedgerChainDTO struct {
	AsOf           string                   `json:"as_of"`
	Scope          string                   `json:"scope"`
	Account        *LedgerChainAccountDTO   `json:"account,omitempty"`
	OpeningBalance string                   `json:"opening_balance"`
	ClosingBalance string                   `json:"closing_balance"`
	TotalBalance   string                   `json:"total_balance"`
	Accounts       []LedgerChainAccountDTO  `json:"accounts"`
	Rows           []LedgerChainRowDTO      `json:"rows"`
	Pagination     LedgerChainPaginationDTO `json:"pagination"`
}

// ledgerChainMovement is one signed side of a payment or an adjustment before
// it is assigned running balances.
type ledgerChainMovement struct {
	id          int64
	docNo       string
	sourceKind  string
	paymentType string
	occurredAt  time.Time
	partnerName string
	reason      string
	accountID   int64
	accountName string
	accountType string
	amount      decimal.Decimal
	sequence    int
}

// LedgerChain builds the chronological chain ledger. Balances are computed over
// the whole filtered range before the requested page is sliced, so a page never
// shows a partial chain.
func (s *Service) LedgerChain(ctx context.Context, tenantID int64, caps *authx.Capabilities, f LedgerChainFilter, page httpx.Pagination) (*LedgerChainDTO, error) {
	now := dateOnly(s.now.Now())
	end := now
	if f.To != nil {
		end = dateOnly(*f.To)
	}
	var start *time.Time
	if f.From != nil {
		value := dateOnly(*f.From)
		start = &value
	}
	if start != nil && end.Before(*start) {
		return nil, apperr.Validation("to must be on or after from")
	}

	accountIDs, restricted := scope.AccountIDs(caps, ScopeAccount)
	visible, totalBalance, err := s.store.LedgerChainAccounts(ctx, tenantID, accountIDs, restricted)
	if err != nil {
		return nil, internal(err)
	}

	accountRows := make([]LedgerChainAccountDTO, 0, len(visible))
	initialTotal := decimal.Zero
	visibleSet := make(map[int64]struct{}, len(visible))
	visibleIDs := make([]int64, 0, len(visible))
	for _, acc := range visible {
		accountRows = append(accountRows, toLedgerChainAccountDTO(acc))
		initialTotal = initialTotal.Add(acc.InitialAmount)
		visibleSet[acc.ID] = struct{}{}
		visibleIDs = append(visibleIDs, acc.ID)
	}

	var (
		selected     *Account
		filterIDs    []int64
		openingStart decimal.Decimal
	)
	if f.AccountID != 0 {
		if err := ensureAccountScope(caps, f.AccountID); err != nil {
			return nil, err
		}
		acc, err := s.store.GetAccount(ctx, tenantID, f.AccountID)
		if err != nil {
			return nil, mapStoreError(err)
		}
		selected = acc
		openingStart = acc.InitialAmount
		// A selected account contributes only its own side of a transfer.
		filterIDs = []int64{acc.ID}
		visibleSet = map[int64]struct{}{acc.ID: {}}
	} else {
		openingStart = dec.Round(initialTotal, dec.ScaleAmount)
		filterIDs = visibleIDs
	}

	movements := make([]ledgerChainMovement, 0)
	if len(filterIDs) > 0 {
		payments, err := s.store.LedgerChainPayments(ctx, tenantID, filterIDs, end)
		if err != nil {
			return nil, internal(err)
		}
		movements = append(movements, expandLedgerChainPayments(payments, visibleSet)...)

		adjustments, err := s.store.LedgerChainAdjustments(ctx, tenantID, filterIDs, end)
		if err != nil {
			return nil, internal(err)
		}
		movements = append(movements, expandLedgerChainAdjustments(adjustments)...)
	}

	opening, inRange := splitLedgerChainOpening(movements, start, openingStart)
	rows, closing := buildLedgerChainRows(inRange, opening)
	// Newest first. Running balances were computed chronologically, so the
	// before/after values stay correct per row after reversing.
	for i, j := 0, len(rows)-1; i < j; i, j = i+1, j-1 {
		rows[i], rows[j] = rows[j], rows[i]
	}

	total := int64(len(rows))
	fromIndex := page.Offset()
	if fromIndex > len(rows) {
		fromIndex = len(rows)
	}
	toIndex := fromIndex + page.PageSize
	if toIndex > len(rows) {
		toIndex = len(rows)
	}
	pageRows := rows[fromIndex:toIndex]
	if pageRows == nil {
		pageRows = []LedgerChainRowDTO{}
	}

	out := &LedgerChainDTO{
		AsOf:           now.Format("2006-01-02"),
		Scope:          "ALL",
		OpeningBalance: dec.FormatAmount(opening),
		ClosingBalance: dec.FormatAmount(closing),
		TotalBalance:   dec.FormatAmount(totalBalance),
		Accounts:       accountRows,
		Rows:           pageRows,
		Pagination: LedgerChainPaginationDTO{
			Page:     page.Page,
			PageSize: page.PageSize,
			Total:    total,
		},
	}
	if selected != nil {
		dto := toLedgerChainAccountDTO(LedgerChainAccount{
			ID:          selected.ID,
			Name:        selected.Name,
			AccountType: selected.AccountType,
			Balance:     selected.Balance,
		})
		out.Scope = idString(selected.ID)
		out.Account = &dto
	}
	return out, nil
}

func toLedgerChainAccountDTO(acc LedgerChainAccount) LedgerChainAccountDTO {
	return LedgerChainAccountDTO{
		ID:          idString(acc.ID),
		Name:        acc.Name,
		AccountType: acc.AccountType,
		Balance:     dec.FormatAmount(acc.Balance),
	}
}

// expandLedgerChainPayments turns approved payments into signed chain sides.
// Transfers yield a source OUT row and a target IN row; only sides whose
// account is visible are kept.
func expandLedgerChainPayments(payments []ledgerPaymentMovement, visible map[int64]struct{}) []ledgerChainMovement {
	out := make([]ledgerChainMovement, 0, len(payments))
	add := func(p ledgerPaymentMovement, accountID int64, accountName, accountType string, amount decimal.Decimal, sequence int) {
		if _, ok := visible[accountID]; !ok {
			return
		}
		out = append(out, ledgerChainMovement{
			id:          p.ID,
			docNo:       p.DocNo,
			sourceKind:  LedgerSourcePayment,
			paymentType: p.PaymentType,
			occurredAt:  p.DocDate.UTC(),
			partnerName: p.PartnerName,
			reason:      ledgerPaymentReason(p.PaymentType, p.Remark, p.HasAR, p.HasAP),
			accountID:   accountID,
			accountName: accountName,
			accountType: accountType,
			amount:      amount,
			sequence:    sequence,
		})
	}

	for _, p := range payments {
		switch p.PaymentType {
		case TypeReceipt:
			add(p, p.AccountID, p.AccountName, p.AccountType, p.Amount, 0)
		case TypePayment:
			add(p, p.AccountID, p.AccountName, p.AccountType, p.Amount.Neg(), 0)
		case TypeTransfer:
			add(p, p.AccountID, p.AccountName, p.AccountType, p.Amount.Neg(), 0)
			add(p, p.TargetAccountID, p.TargetName, p.TargetType, p.Amount, 1)
		}
	}
	return out
}

// expandLedgerChainAdjustments keeps the stored signed correction amount.
func expandLedgerChainAdjustments(rows []ledgerAdjustmentMovement) []ledgerChainMovement {
	out := make([]ledgerChainMovement, 0, len(rows))
	for _, row := range rows {
		out = append(out, ledgerChainMovement{
			id:          row.ID,
			docNo:       row.DocNo,
			sourceKind:  LedgerSourceAdjustment,
			paymentType: LedgerSourceAdjustment,
			occurredAt:  row.CreatedAt.UTC(),
			reason:      row.Reason,
			accountID:   row.AccountID,
			accountName: row.AccountName,
			accountType: row.AccountType,
			amount:      row.Amount,
		})
	}
	return out
}

// ledgerPaymentReason prefers the operator remark, then derives a Chinese
// summary from the payment type and whether it was allocated to AR/AP bills.
func ledgerPaymentReason(paymentType, remark string, hasAR, hasAP bool) string {
	if trimmed := strings.TrimSpace(remark); trimmed != "" {
		return trimmed
	}
	switch paymentType {
	case TypeTransfer:
		return "账户转账"
	case TypeReceipt:
		if hasAR {
			return "销售收款"
		}
		return "收款"
	case TypePayment:
		if hasAP {
			return "采购付款"
		}
		return "付款"
	default:
		return paymentType
	}
}

// splitLedgerChainOpening folds movements before the start date into the
// opening balance and returns the movements inside the requested window.
func splitLedgerChainOpening(movements []ledgerChainMovement, start *time.Time, initial decimal.Decimal) (decimal.Decimal, []ledgerChainMovement) {
	opening := initial
	inRange := make([]ledgerChainMovement, 0, len(movements))
	for _, movement := range movements {
		if start != nil && movement.occurredAt.Before(*start) {
			opening = opening.Add(movement.amount)
			continue
		}
		inRange = append(inRange, movement)
	}
	return dec.Round(opening, dec.ScaleAmount), inRange
}

// buildLedgerChainRows sorts movements and assigns before/after balances using
// signed amounts. The returned closing balance is the final running balance.
func buildLedgerChainRows(movements []ledgerChainMovement, opening decimal.Decimal) ([]LedgerChainRowDTO, decimal.Decimal) {
	sortLedgerChainMovements(movements)

	rows := make([]LedgerChainRowDTO, 0, len(movements))
	balance := opening
	for _, movement := range movements {
		before := balance
		balance = dec.Round(balance.Add(movement.amount), dec.ScaleAmount)
		rows = append(rows, ledgerChainRowFromMovement(movement, before, balance))
	}
	return rows, balance
}

func sortLedgerChainMovements(movements []ledgerChainMovement) {
	sort.SliceStable(movements, func(i, j int) bool {
		a, b := movements[i], movements[j]
		if !a.occurredAt.Equal(b.occurredAt) {
			return a.occurredAt.Before(b.occurredAt)
		}
		if a.sourceKind != b.sourceKind {
			return a.sourceKind < b.sourceKind
		}
		if a.id != b.id {
			return a.id < b.id
		}
		if a.sequence != b.sequence {
			return a.sequence < b.sequence
		}
		return a.accountID < b.accountID
	})
}

func ledgerChainRowFromMovement(m ledgerChainMovement, before, after decimal.Decimal) LedgerChainRowDTO {
	return LedgerChainRowDTO{
		ID:            idString(m.id),
		OccurredAt:    m.occurredAt.UTC().Format(time.RFC3339),
		PartnerName:   m.partnerName,
		Reason:        m.reason,
		AccountID:     idString(m.accountID),
		AccountName:   m.accountName,
		AccountType:   m.accountType,
		Amount:        formatLedgerChainAmount(m.amount),
		BalanceBefore: dec.FormatAmount(before),
		BalanceAfter:  dec.FormatAmount(after),
		SourceKind:    m.sourceKind,
		PaymentType:   m.paymentType,
		DocNo:         m.docNo,
	}
}

// formatLedgerChainAmount renders the signed amount, including an explicit +
// for inflows.
func formatLedgerChainAmount(amount decimal.Decimal) string {
	formatted := dec.FormatAmount(amount)
	if amount.IsPositive() && !strings.HasPrefix(formatted, "+") {
		return "+" + formatted
	}
	return formatted
}
