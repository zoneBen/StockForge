package finance

import (
	"testing"
	"time"

	"stockforge/server/internal/core/apperr"
)

func TestResolveLedgerPeriod(t *testing.T) {
	now := time.Date(2026, 11, 29, 15, 30, 0, 0, time.UTC)
	date := func(y int, m time.Month, d int) *time.Time {
		v := time.Date(y, m, d, 13, 45, 0, 0, time.UTC)
		return &v
	}
	tests := []struct {
		name     string
		from     *time.Time
		to       *time.Time
		wantFrom string
		wantTo   string
		wantErr  bool
	}{
		{name: "defaults to current month", wantFrom: "2026-11-01", wantTo: "2026-11-29"},
		{name: "explicit range", from: date(2026, 10, 15), to: date(2026, 11, 5), wantFrom: "2026-10-15", wantTo: "2026-11-05"},
		{name: "only to uses its month start", to: date(2025, 2, 10), wantFrom: "2025-02-01", wantTo: "2025-02-10"},
		{name: "only from keeps today as end", from: date(2026, 11, 2), wantFrom: "2026-11-02", wantTo: "2026-11-29"},
		{name: "reversed explicit range", from: date(2026, 11, 30), to: date(2026, 11, 1), wantErr: true},
		{name: "future start with default end", from: date(2026, 12, 1), wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			from, to, err := resolveLedgerPeriod(now, tt.from, tt.to)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected an error, got %s..%s", from, to)
				}
				e, ok := apperr.As(err)
				if !ok || e.Code != apperr.CodeValidation {
					t.Fatalf("error = %#v, want VALIDATION_FAILED", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveLedgerPeriod: %v", err)
			}
			if got := from.Format("2006-01-02"); got != tt.wantFrom {
				t.Errorf("from = %s, want %s", got, tt.wantFrom)
			}
			if got := to.Format("2006-01-02"); got != tt.wantTo {
				t.Errorf("to = %s, want %s", got, tt.wantTo)
			}
		})
	}
}

func TestExpandGeneralLedgerEntries(t *testing.T) {
	docDate := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	createdAt := time.Date(2026, 11, 20, 9, 30, 0, 0, time.UTC)
	payments := []Payment{
		{
			ID: 1, DocNo: "SK-1", PaymentType: TypeReceipt, AccountID: 10, AccountName: "现金",
			PartnerName: "客户甲", Amount: decOf("50"), DocDate: docDate, CreatedAt: createdAt,
		},
		{
			ID: 2, DocNo: "FK-1", PaymentType: TypePayment, AccountID: 11, AccountName: "银行",
			PartnerName: "供应商乙", Amount: decOf("30"), DocDate: docDate, CreatedAt: createdAt,
		},
		{
			ID: 3, DocNo: "ZZ-1", PaymentType: TypeTransfer, AccountID: 10, AccountName: "现金",
			TargetAccountID: 12, TargetName: "微信", Amount: decOf("100"), DocDate: docDate, CreatedAt: createdAt,
		},
	}

	entries := expandGeneralLedgerEntries(payments, func(int64) bool { return true })
	if len(entries) != 4 {
		t.Fatalf("entries = %d, want 4", len(entries))
	}
	want := []struct {
		id        string
		accountID string
		direction int
		amount    string
	}{
		{"1", "10", 1, "50.0000"},
		{"2", "11", -1, "30.0000"},
		{"3", "10", -1, "100.0000"},
		{"3", "12", 1, "100.0000"},
	}
	for i, w := range want {
		got := entries[i]
		if got.ID != w.id || got.AccountID != w.accountID || got.Direction != w.direction || got.Amount != w.amount {
			t.Errorf("entry %d = %#v, want id=%s account=%s direction=%d amount=%s",
				i, got, w.id, w.accountID, w.direction, w.amount)
		}
	}
	if entries[3].AccountName != "微信" {
		t.Errorf("transfer target account name = %q", entries[3].AccountName)
	}

	// Only the target side of the transfer is in scope.
	scoped := expandGeneralLedgerEntries(payments, func(id int64) bool { return id == 12 })
	if len(scoped) != 1 {
		t.Fatalf("scoped entries = %d, want 1", len(scoped))
	}
	if scoped[0].ID != "3" || scoped[0].AccountID != "12" || scoped[0].Direction != 1 {
		t.Fatalf("scoped entry = %#v", scoped[0])
	}

	// No account in scope yields no rows.
	if got := expandGeneralLedgerEntries(payments, func(int64) bool { return false }); len(got) != 0 {
		t.Fatalf("empty scope entries = %d, want 0", len(got))
	}
}
