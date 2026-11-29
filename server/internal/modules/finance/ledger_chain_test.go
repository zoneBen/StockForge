package finance

import (
	"testing"
	"time"
)

func TestSplitLedgerChainOpening(t *testing.T) {
	start := time.Date(2026, 11, 3, 0, 0, 0, 0, time.UTC)
	before := []ledgerChainMovement{
		{occurredAt: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), amount: decOf("100")},
		{occurredAt: time.Date(2026, 11, 2, 10, 0, 0, 0, time.UTC), amount: decOf("-50")},
	}
	inRange := []ledgerChainMovement{
		{occurredAt: start, amount: decOf("-30")},
		{occurredAt: time.Date(2026, 11, 4, 0, 0, 0, 0, time.UTC), amount: decOf("20")},
	}
	opening, rows := splitLedgerChainOpening(append(before, inRange...), &start, decOf("1000"))
	if got := opening.StringFixed(4); got != "1050.0000" {
		t.Fatalf("opening = %s, want 1050.0000", got)
	}
	if len(rows) != 2 {
		t.Fatalf("in-range rows = %d, want 2", len(rows))
	}
	if rows[0].amount.StringFixed(4) != "-30.0000" || rows[1].amount.StringFixed(4) != "20.0000" {
		t.Fatalf("in-range rows = %#v", rows)
	}

	// No start bound means the opening is just the initial amount.
	opening, rows = splitLedgerChainOpening(append(before, inRange...), nil, decOf("1000"))
	if got := opening.StringFixed(4); got != "1000.0000" {
		t.Fatalf("unbounded opening = %s, want 1000.0000", got)
	}
	if len(rows) != 4 {
		t.Fatalf("unbounded rows = %d, want 4", len(rows))
	}
}

func TestBuildLedgerChainRows(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 11, d, 0, 0, 0, 0, time.UTC) }
	at := func(d, hour int) time.Time { return time.Date(2026, 11, d, hour, 0, 0, 0, time.UTC) }
	movements := []ledgerChainMovement{
		{id: 3, sourceKind: LedgerSourcePayment, paymentType: TypeReceipt, occurredAt: day(5), amount: decOf("50")},
		{id: 2, sourceKind: LedgerSourcePayment, paymentType: TypeTransfer, occurredAt: day(4), amount: decOf("100"), sequence: 1},
		{id: 2, sourceKind: LedgerSourcePayment, paymentType: TypeTransfer, occurredAt: day(4), amount: decOf("-100"), sequence: 0},
		{id: 1, sourceKind: LedgerSourcePayment, paymentType: TypePayment, occurredAt: day(3), amount: decOf("-30")},
		{id: 9, sourceKind: LedgerSourceAdjustment, paymentType: LedgerSourceAdjustment, occurredAt: at(3, 8), amount: decOf("-5")},
		// Same timestamp as the adjustment: source kind is the tie breaker.
		{id: 8, sourceKind: LedgerSourcePayment, paymentType: TypeReceipt, occurredAt: at(3, 8), amount: decOf("10")},
	}
	rows, closing := buildLedgerChainRows(movements, decOf("1000"))
	if got := closing.StringFixed(4); got != "1025.0000" {
		t.Fatalf("closing = %s, want 1025.0000", got)
	}
	wantAmounts := []string{"-30.0000", "-5.0000", "+10.0000", "-100.0000", "+100.0000", "+50.0000"}
	wantBefore := []string{"1000.0000", "970.0000", "965.0000", "975.0000", "875.0000", "975.0000"}
	wantAfter := []string{"970.0000", "965.0000", "975.0000", "875.0000", "975.0000", "1025.0000"}
	if len(rows) != len(wantAmounts) {
		t.Fatalf("rows = %d, want %d", len(rows), len(wantAmounts))
	}
	for i := range rows {
		if rows[i].Amount != wantAmounts[i] {
			t.Errorf("row %d amount = %s, want %s", i, rows[i].Amount, wantAmounts[i])
		}
		if rows[i].BalanceBefore != wantBefore[i] || rows[i].BalanceAfter != wantAfter[i] {
			t.Errorf("row %d balances = %s/%s, want %s/%s",
				i, rows[i].BalanceBefore, rows[i].BalanceAfter, wantBefore[i], wantAfter[i])
		}
	}
}

func TestExpandLedgerChainPaymentsVisibility(t *testing.T) {
	payments := []ledgerPaymentMovement{
		{
			ID: 1, DocNo: "SK-1", PaymentType: TypeReceipt, PartnerName: "客户甲",
			AccountID: 10, AccountName: "现金", AccountType: AccountCash,
			Amount: decOf("50"), DocDate: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC),
		},
		{
			ID: 2, DocNo: "FK-1", PaymentType: TypePayment, PartnerName: "供应商乙",
			AccountID: 11, AccountName: "银行", AccountType: AccountBank,
			Amount: decOf("30"), DocDate: time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC),
		},
		{
			ID: 3, DocNo: "ZZ-1", PaymentType: TypeTransfer,
			AccountID: 10, AccountName: "现金", AccountType: AccountCash,
			TargetAccountID: 12, TargetName: "微信", TargetType: AccountWeChat,
			Amount: decOf("100"), DocDate: time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC),
		},
	}

	all := expandLedgerChainPayments(payments, map[int64]struct{}{10: {}, 11: {}, 12: {}})
	if len(all) != 4 {
		t.Fatalf("all rows = %d, want 4", len(all))
	}
	if all[2].accountID != 10 || all[2].amount.StringFixed(4) != "-100.0000" {
		t.Errorf("transfer source = %#v", all[2])
	}
	if all[3].accountID != 12 || all[3].amount.StringFixed(4) != "100.0000" {
		t.Errorf("transfer target = %#v", all[3])
	}
	if all[3].accountType != AccountWeChat {
		t.Errorf("transfer target type = %q", all[3].accountType)
	}

	// Per-account view: only the side that touches the selected account.
	sourceOnly := expandLedgerChainPayments(payments, map[int64]struct{}{10: {}})
	if len(sourceOnly) != 2 {
		t.Fatalf("source-only rows = %d, want 2", len(sourceOnly))
	}
	if sourceOnly[1].accountID != 10 || sourceOnly[1].amount.StringFixed(4) != "-100.0000" {
		t.Errorf("source-only transfer = %#v", sourceOnly[1])
	}

	targetOnly := expandLedgerChainPayments(payments, map[int64]struct{}{12: {}})
	if len(targetOnly) != 1 {
		t.Fatalf("target-only rows = %d, want 1", len(targetOnly))
	}
	if targetOnly[0].accountID != 12 || targetOnly[0].amount.StringFixed(4) != "100.0000" {
		t.Errorf("target-only transfer = %#v", targetOnly[0])
	}

	if got := expandLedgerChainPayments(payments, map[int64]struct{}{}); len(got) != 0 {
		t.Fatalf("empty scope rows = %d, want 0", len(got))
	}
}

func TestLedgerPaymentReason(t *testing.T) {
	tests := []struct {
		name        string
		paymentType string
		remark      string
		hasAR       bool
		hasAP       bool
		want        string
	}{
		{name: "remark wins", paymentType: TypeReceipt, remark: "客户 A 首款", hasAR: true, want: "客户 A 首款"},
		{name: "transfer", paymentType: TypeTransfer, want: "账户转账"},
		{name: "sale receipt", paymentType: TypeReceipt, hasAR: true, want: "销售收款"},
		{name: "plain receipt", paymentType: TypeReceipt, want: "收款"},
		{name: "purchase payment", paymentType: TypePayment, hasAP: true, want: "采购付款"},
		{name: "plain payment", paymentType: TypePayment, want: "付款"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ledgerPaymentReason(tt.paymentType, tt.remark, tt.hasAR, tt.hasAP); got != tt.want {
				t.Fatalf("reason = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestExpandLedgerChainAdjustments(t *testing.T) {
	createdAt := time.Date(2026, 11, 22, 9, 30, 0, 0, time.UTC)
	rows := expandLedgerChainAdjustments([]ledgerAdjustmentMovement{
		{
			ID: 7, DocNo: "TZ-1", AccountID: 10, AccountName: "现金",
			AccountType: AccountCash, Amount: decOf("-25.5"), Reason: "盘点差异", CreatedAt: createdAt,
		},
	})
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	row := rows[0]
	if row.sourceKind != LedgerSourceAdjustment || row.paymentType != LedgerSourceAdjustment {
		t.Errorf("adjustment kinds = %s/%s", row.sourceKind, row.paymentType)
	}
	if row.amount.StringFixed(4) != "-25.5000" || row.reason != "盘点差异" {
		t.Errorf("adjustment = %#v", row)
	}
	if got := row.occurredAt; !got.Equal(createdAt) {
		t.Errorf("occurredAt = %s, want %s", got, createdAt)
	}
}
