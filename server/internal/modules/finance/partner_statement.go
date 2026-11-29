package finance

import (
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/dec"
)

// Partner statement statuses. A statement is an immutable snapshot and may
// only move PENDING -> APPROVED.
const (
	PartnerStatementStatusPending  = "PENDING"
	PartnerStatementStatusApproved = "APPROVED"
)

// PermPartnerStatementApprove is the approval permission code. It is checked
// through authx.RequirePerm; the code is registered centrally with the rest of
// the permission catalog.
const PermPartnerStatementApprove = "finance.partner_statement.approve"

// docRetailReturn is the retail refund document type. It is declared here
// because the shared finance bill constants only cover the AR/AP subset.
const docRetailReturn = "RETAIL_RETURN"

// partnerStatementMaxMonths caps the backfill work per partner so calling
// ensure on every app start stays bounded.
const partnerStatementMaxMonths = 120

// PartnerInfo is the master-data projection needed for a partner ledger.
type PartnerInfo struct {
	ID          int64
	Code        string
	Name        string
	PartnerType string
}

// PartnerMovement is one approved source row on a partner ledger: either an
// approved business document or an approved RECEIPT/PAYMENT.
type PartnerMovement struct {
	SourceKind string // DOCUMENT / PAYMENT
	SourceID   int64
	DocNo      string
	MoveType   string // doc_type or payment_type
	DocDate    time.Time
	Summary    string
	Increase   decimal.Decimal
	Decrease   decimal.Decimal
}

// PartnerStatement is one biz_partner_statement row.
type PartnerStatement struct {
	ID             int64
	TenantID       int64
	PartnerID      int64
	PartnerName    string
	PartnerCode    string
	PartnerType    string
	Period         string
	PeriodStart    time.Time
	PeriodEnd      time.Time
	OpeningBalance decimal.Decimal
	IncreaseTotal  decimal.Decimal
	DecreaseTotal  decimal.Decimal
	ClosingBalance decimal.Decimal
	LineCount      int
	Status         string
	LinesJSON      string
	GeneratedAt    time.Time
	ApprovedBy     *int64
	ApprovedAt     *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// PartnerStatementLine is the immutable line snapshot stored in lines_json and
// returned in statement details.
type PartnerStatementLine struct {
	Date     string `json:"date"`
	DocNo    string `json:"doc_no"`
	Type     string `json:"type"`
	Summary  string `json:"summary"`
	Increase string `json:"increase"`
	Decrease string `json:"decrease"`
	Balance  string `json:"balance"`
}

// PartnerStatementFilter holds validated statement-list options.
type PartnerStatementFilter struct {
	PartnerID int64
	Period    string
	Status    string
}

// partnerLedgerRow is one ledger movement plus its running balance.
type partnerLedgerRow struct {
	Movement PartnerMovement
	Balance  decimal.Decimal
}

// partnerStatementMonthStart normalizes t to the first day of its UTC month.
func partnerStatementMonthStart(t time.Time) time.Time {
	t = dateOnly(t)
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// partnerStatementAddMonths returns the first day of the month n months after
// t. Go normalizes month overflow, so negative n walks backwards correctly.
func partnerStatementAddMonths(t time.Time, n int) time.Time {
	return time.Date(t.Year(), t.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
}

// partnerStatementMonthEnd returns the last calendar day of t's month.
func partnerStatementMonthEnd(t time.Time) time.Time {
	return partnerStatementAddMonths(t, 1).AddDate(0, 0, -1)
}

// partnerStatementMonths enumerates each month start from first through
// through (inclusive). When the range exceeds max it keeps the newest max
// months, because backfill always works backwards from the previous month.
func partnerStatementMonths(first, through time.Time, max int) []time.Time {
	start := partnerStatementMonthStart(first)
	end := partnerStatementMonthStart(through)
	if end.Before(start) {
		return nil
	}
	months := make([]time.Time, 0, 12)
	for m := start; !m.After(end); m = partnerStatementAddMonths(m, 1) {
		months = append(months, m)
	}
	if max > 0 && len(months) > max {
		months = months[len(months)-max:]
	}
	return months
}

// partnerStatementTypes returns the document and payment types that belong on
// a partner's ledger. CUSTOMER partners see sales documents and receipts;
// SUPPLIER partners see purchase documents and payments. BOTH (and an unknown
// type, kept tolerant for legacy rows) sees the union.
func partnerStatementTypes(partnerType string) (docTypes []string, paymentTypes []string) {
	customerDocs := []string{DocSalesDelivery, DocSalesReturn, DocRetailSale, docRetailReturn}
	supplierDocs := []string{DocPurchaseReceipt, DocPurchaseReturn}
	switch strings.ToUpper(strings.TrimSpace(partnerType)) {
	case "CUSTOMER":
		return customerDocs, []string{TypeReceipt}
	case "SUPPLIER":
		return supplierDocs, []string{TypePayment}
	default: // BOTH, empty or unrecognized
		docs := make([]string, 0, len(customerDocs)+len(supplierDocs))
		docs = append(docs, customerDocs...)
		docs = append(docs, supplierDocs...)
		return docs, []string{TypeReceipt, TypePayment}
	}
}

// partnerMovementDirection maps a document/payment type to its ledger side.
// Sales and retail deliveries plus purchase receipts increase the balance;
// returns and approved receipts/payments decrease it.
func partnerMovementDirection(moveType string) (increase, decrease bool) {
	switch moveType {
	case DocSalesDelivery, DocRetailSale, DocPurchaseReceipt:
		return true, false
	case DocSalesReturn, docRetailReturn, DocPurchaseReturn, TypeReceipt, TypePayment:
		return false, true
	default:
		return false, false
	}
}

// partnerStatementOpening sums the signed net movement strictly before
// periodStart.
func partnerStatementOpening(moves []PartnerMovement, periodStart time.Time) decimal.Decimal {
	cutoff := dateOnly(periodStart)
	net := decimal.Zero
	for _, m := range moves {
		if dateOnly(m.DocDate).Before(cutoff) {
			net = net.Add(m.Increase).Sub(m.Decrease)
		}
	}
	return net
}

// partnerStatementSums totals the two sides of a movement slice.
func partnerStatementSums(moves []PartnerMovement) (increase, decrease decimal.Decimal) {
	for _, m := range moves {
		increase = increase.Add(m.Increase)
		decrease = decrease.Add(m.Decrease)
	}
	return increase, decrease
}

// partnerStatementLines builds the in-month running balance snapshot.
func partnerStatementLines(moves []PartnerMovement, opening decimal.Decimal) []PartnerStatementLine {
	lines := make([]PartnerStatementLine, 0, len(moves))
	balance := opening
	for _, m := range moves {
		balance = balance.Add(m.Increase).Sub(m.Decrease)
		lines = append(lines, PartnerStatementLine{
			Date:     m.DocDate.UTC().Format("2006-01-02"),
			DocNo:    m.DocNo,
			Type:     m.MoveType,
			Summary:  m.Summary,
			Increase: dec.FormatAmount(m.Increase),
			Decrease: dec.FormatAmount(m.Decrease),
			Balance:  dec.FormatAmount(balance),
		})
	}
	return lines
}

// partnerStatementMonthTotals returns the month's increase/decrease and the
// resulting closing balance.
func partnerStatementMonthTotals(opening decimal.Decimal, moves []PartnerMovement) (increase, decrease, closing decimal.Decimal) {
	increase, decrease = partnerStatementSums(moves)
	return increase, decrease, opening.Add(increase).Sub(decrease)
}

// partnerLedgerSequence splits the full movement history at the optional
// range, returning the opening balance, the in-range rows with running
// balances, and the range totals. Moves are expected in ascending order.
func partnerLedgerSequence(moves []PartnerMovement, from, to *time.Time) (opening decimal.Decimal, rows []partnerLedgerRow, closing, increase, decrease decimal.Decimal) {
	var fromDate, toDate time.Time
	if from != nil {
		fromDate = dateOnly(*from)
	}
	if to != nil {
		toDate = dateOnly(*to)
	}
	if from != nil {
		opening = partnerStatementOpening(moves, fromDate)
	}
	rows = make([]partnerLedgerRow, 0, len(moves))
	balance := opening
	for _, m := range moves {
		on := dateOnly(m.DocDate)
		if from != nil && on.Before(fromDate) {
			continue
		}
		if to != nil && on.After(toDate) {
			continue
		}
		balance = balance.Add(m.Increase).Sub(m.Decrease)
		increase = increase.Add(m.Increase)
		decrease = decrease.Add(m.Decrease)
		rows = append(rows, partnerLedgerRow{Movement: m, Balance: balance})
	}
	return opening, rows, balance, increase, decrease
}

// partnerStatementApprove validates the only legal statement transition.
func partnerStatementApprove(current string) (string, error) {
	if current != PartnerStatementStatusPending {
		return "", invalidState("only a pending statement can be approved")
	}
	return PartnerStatementStatusApproved, nil
}
