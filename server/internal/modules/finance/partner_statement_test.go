package finance

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
)

func psDate(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func TestPartnerMovementDirection(t *testing.T) {
	tests := []struct {
		moveType string
		increase bool
		decrease bool
	}{
		{DocSalesDelivery, true, false},
		{DocRetailSale, true, false},
		{DocPurchaseReceipt, true, false},
		{DocSalesReturn, false, true},
		{docRetailReturn, false, true},
		{DocPurchaseReturn, false, true},
		{TypeReceipt, false, true},
		{TypePayment, false, true},
		{TypeTransfer, false, false},
		{"UNKNOWN", false, false},
	}
	for _, tt := range tests {
		t.Run(tt.moveType, func(t *testing.T) {
			inc, dec := partnerMovementDirection(tt.moveType)
			if inc != tt.increase || dec != tt.decrease {
				t.Fatalf("direction(%s) = (%v,%v), want (%v,%v)", tt.moveType, inc, dec, tt.increase, tt.decrease)
			}
		})
	}
}

func TestPartnerStatementTypes(t *testing.T) {
	tests := []struct {
		partnerType string
		wantDocs    []string
		wantPays    []string
	}{
		{"CUSTOMER", []string{DocSalesDelivery, DocSalesReturn, DocRetailSale, docRetailReturn}, []string{TypeReceipt}},
		{"supplier", []string{DocPurchaseReceipt, DocPurchaseReturn}, []string{TypePayment}},
		{"BOTH", []string{DocSalesDelivery, DocSalesReturn, DocRetailSale, docRetailReturn, DocPurchaseReceipt, DocPurchaseReturn}, []string{TypeReceipt, TypePayment}},
		{"", []string{DocSalesDelivery, DocSalesReturn, DocRetailSale, docRetailReturn, DocPurchaseReceipt, DocPurchaseReturn}, []string{TypeReceipt, TypePayment}},
	}
	for _, tt := range tests {
		t.Run(tt.partnerType, func(t *testing.T) {
			docs, pays := partnerStatementTypes(tt.partnerType)
			if len(docs) != len(tt.wantDocs) || len(pays) != len(tt.wantPays) {
				t.Fatalf("types(%q) docs=%v pays=%v, want docs=%v pays=%v", tt.partnerType, docs, pays, tt.wantDocs, tt.wantPays)
			}
			for i := range docs {
				if docs[i] != tt.wantDocs[i] {
					t.Errorf("docs[%d] = %s, want %s", i, docs[i], tt.wantDocs[i])
				}
			}
			for i := range pays {
				if pays[i] != tt.wantPays[i] {
					t.Errorf("pays[%d] = %s, want %s", i, pays[i], tt.wantPays[i])
				}
			}
		})
	}
}

func TestPartnerStatementMonths(t *testing.T) {
	tests := []struct {
		name    string
		first   time.Time
		through time.Time
		max     int
		wantLen int
		wantEnd string
	}{
		{"inclusive range", psDate(2026, 1, 15), psDate(2026, 5, 31), 0, 5, "2026-01"},
		{"single month", psDate(2026, 3, 20), psDate(2026, 3, 1), 0, 1, "2026-03"},
		{"through before first", psDate(2026, 4, 1), psDate(2026, 3, 31), 0, 0, ""},
		{"cap keeps newest", psDate(2010, 1, 1), psDate(2026, 1, 1), 120, 120, "2016-02"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			months := partnerStatementMonths(tt.first, tt.through, tt.max)
			if len(months) != tt.wantLen {
				t.Fatalf("months = %d, want %d", len(months), tt.wantLen)
			}
			if tt.wantLen == 0 {
				return
			}
			if got := months[0].Format("2006-01"); got != tt.wantEnd {
				t.Errorf("first month = %s, want %s", got, tt.wantEnd)
			}
			last := months[len(months)-1].Format("2006-01")
			if last != tt.through.Format("2006-01") {
				t.Errorf("last month = %s, want %s", last, tt.through.Format("2006-01"))
			}
		})
	}
}

func TestPartnerStatementOpeningAndTotals(t *testing.T) {
	moves := []PartnerMovement{
		{DocDate: psDate(2025, 12, 20), Increase: decOf("500")},
		{DocDate: psDate(2026, 1, 10), Increase: decOf("1000")},
		{DocDate: psDate(2026, 1, 20), Decrease: decOf("200")},
		{DocDate: psDate(2026, 1, 25), Decrease: decOf("50")},
	}
	opening := partnerStatementOpening(moves, psDate(2026, 1, 1))
	if !opening.Equal(decOf("500")) {
		t.Fatalf("opening = %s, want 500", opening)
	}
	monthMoves := partnerStatementMovesInMonth(moves, psDate(2026, 1, 1))
	increase, decrease, closing := partnerStatementMonthTotals(opening, monthMoves)
	if !increase.Equal(decOf("1000")) || !decrease.Equal(decOf("250")) {
		t.Fatalf("totals = (%s,%s), want (1000,250)", increase, decrease)
	}
	if !closing.Equal(decOf("1250")) {
		t.Fatalf("closing = %s, want 1250", closing)
	}
	lines := partnerStatementLines(monthMoves, opening)
	if len(lines) != 3 {
		t.Fatalf("lines = %d, want 3", len(lines))
	}
	if lines[0].Balance != "1500.0000" || lines[2].Balance != "1250.0000" {
		t.Fatalf("line balances = %s..%s", lines[0].Balance, lines[2].Balance)
	}
	if lines[1].Decrease != "200.0000" || lines[1].Increase != "0.0000" {
		t.Fatalf("line amounts = %#v", lines[1])
	}
}

func TestPartnerLedgerSequence(t *testing.T) {
	moves := []PartnerMovement{
		{SourceKind: "DOCUMENT", SourceID: 1, DocNo: "XS-1", MoveType: DocSalesDelivery, DocDate: psDate(2026, 1, 10), Increase: decOf("100")},
		{SourceKind: "PAYMENT", SourceID: 2, DocNo: "SK-1", MoveType: TypeReceipt, DocDate: psDate(2026, 2, 5), Decrease: decOf("30")},
		{SourceKind: "DOCUMENT", SourceID: 3, DocNo: "XT-1", MoveType: DocSalesReturn, DocDate: psDate(2026, 2, 20), Decrease: decOf("10")},
		{SourceKind: "DOCUMENT", SourceID: 4, DocNo: "LS-1", MoveType: DocRetailSale, DocDate: psDate(2026, 3, 1), Increase: decOf("50")},
	}
	from := psDate(2026, 2, 1)
	to := psDate(2026, 2, 28)
	opening, rows, closing, increase, decrease := partnerLedgerSequence(moves, &from, &to)
	if !opening.Equal(decOf("100")) {
		t.Fatalf("opening = %s, want 100", opening)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}
	if rows[0].Balance.String() != "70" || rows[1].Balance.String() != "60" {
		t.Fatalf("balances = %s,%s, want 70,60", rows[0].Balance, rows[1].Balance)
	}
	if !closing.Equal(decOf("60")) || !increase.Equal(decimal.Zero) || !decrease.Equal(decOf("40")) {
		t.Fatalf("closing/inc/dec = %s/%s/%s, want 60/0/40", closing, increase, decrease)
	}

	// An unbounded range starts at zero and includes the full history.
	opening, rows, closing, _, _ = partnerLedgerSequence(moves, nil, nil)
	if !opening.Equal(decimal.Zero) || len(rows) != 4 || !closing.Equal(decOf("110")) {
		t.Fatalf("full history = opening %s rows %d closing %s", opening, len(rows), closing)
	}
}

func TestPartnerStatementApproveTransition(t *testing.T) {
	tests := []struct {
		name    string
		current string
		want    string
		wantErr bool
	}{
		{"pending approves", PartnerStatementStatusPending, PartnerStatementStatusApproved, false},
		{"approved is idempotent-rejected", PartnerStatementStatusApproved, "", true},
		{"unknown status rejected", "VOID", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := partnerStatementApprove(tt.current)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected an error, got %q", got)
				}
				e, ok := apperr.As(err)
				if !ok || e.GetStatus() != 409 {
					t.Fatalf("error = %#v, want 409 conflict", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("approve: %v", err)
			}
			if got != tt.want {
				t.Fatalf("status = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestPartnerStatementLatestClosingBefore(t *testing.T) {
	existing := map[string]decimal.Decimal{
		"2025-10": decOf("10"),
		"2025-12": decOf("40"),
	}
	closing, ok := partnerStatementLatestClosingBefore(existing, psDate(2026, 2, 1))
	if !ok || !closing.Equal(decOf("40")) {
		t.Fatalf("latest closing = %s,%v, want 40,true", closing, ok)
	}
	if _, ok := partnerStatementLatestClosingBefore(existing, psDate(2025, 1, 1)); ok {
		t.Fatal("expected no closing before the first existing period")
	}
}

func TestPartnerStatementValidPeriod(t *testing.T) {
	tests := []struct {
		period string
		want   bool
	}{
		{"2026-01", true},
		{"2026-12", true},
		{"2026-13", false},
		{"2026-00", false},
		{"26-01", false},
		{"2026/01", false},
		{"abcd-01", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := partnerStatementValidPeriod(tt.period); got != tt.want {
			t.Errorf("validPeriod(%q) = %v, want %v", tt.period, got, tt.want)
		}
	}
}
