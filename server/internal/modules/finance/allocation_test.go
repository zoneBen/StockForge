package finance

import (
	"testing"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
)

func decOf(raw string) decimal.Decimal {
	d, err := decimal.NewFromString(raw)
	if err != nil {
		panic(err)
	}
	return d
}

func TestTotalAllocated(t *testing.T) {
	got := TotalAllocated([]AllocationInput{
		{BillID: 1, Amount: decOf("10.12345")},
		{BillID: 2, Amount: decOf("5")},
	})
	if !got.Equal(decOf("15.1235")) {
		t.Fatalf("total = %s, want 15.1235", got)
	}
}

func TestValidateAllocationTotals(t *testing.T) {
	tests := []struct {
		name    string
		payment string
		allocs  []AllocationInput
		wantErr bool
	}{
		{name: "equal to payment", payment: "100", allocs: []AllocationInput{{BillID: 1, Amount: decOf("60")}, {BillID: 2, Amount: decOf("40")}}},
		{name: "unallocated remainder allowed", payment: "100", allocs: []AllocationInput{{BillID: 1, Amount: decOf("40")}}},
		{name: "no allocations allowed", payment: "100"},
		{name: "over payment", payment: "100", allocs: []AllocationInput{{BillID: 1, Amount: decOf("101")}}, wantErr: true},
		{name: "zero amount", payment: "100", allocs: []AllocationInput{{BillID: 1, Amount: decimal.Zero}}, wantErr: true},
		{name: "negative amount", payment: "100", allocs: []AllocationInput{{BillID: 1, Amount: decOf("-1")}}, wantErr: true},
		{name: "duplicate bill", payment: "100", allocs: []AllocationInput{{BillID: 1, Amount: decOf("10")}, {BillID: 1, Amount: decOf("20")}}, wantErr: true},
		{name: "missing bill id", payment: "100", allocs: []AllocationInput{{BillID: 0, Amount: decOf("10")}}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateAllocationTotals(decOf(tt.payment), tt.allocs)
			if tt.wantErr && err == nil {
				t.Fatal("expected an error")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestValidateAllocationAgainstBill(t *testing.T) {
	bill := OpenBill{ID: 1, DocNo: "XSCK-1", DebtAmount: decOf("100"), PaidAmount: decOf("40"), OpenDebt: decOf("60")}
	if err := ValidateAllocationAgainstBill(bill, decOf("60")); err != nil {
		t.Fatalf("exact open amount rejected: %v", err)
	}
	if err := ValidateAllocationAgainstBill(bill, decOf("60.0001")); err == nil {
		t.Fatal("over-allocation was accepted")
	}
	credit := OpenBill{ID: 2, DocNo: "XSTH-1", OpenDebt: decOf("-30")}
	if err := ValidateAllocationAgainstBill(credit, decOf("1")); err == nil {
		t.Fatal("credit bill allocation was accepted")
	}
	if err := ValidateAllocationAgainstBill(bill, decimal.Zero); err == nil {
		t.Fatal("zero allocation was accepted")
	}
}

func TestValidateBillMatch(t *testing.T) {
	ar := OpenBill{ID: 1, DocNo: "XSCK-1", DocType: DocSalesDelivery, PartnerID: 7, Status: StatusApproved}
	if err := ValidateBillMatch(ar, 7, FamilyAR); err != nil {
		t.Fatalf("matching bill rejected: %v", err)
	}
	if err := ValidateBillMatch(ar, 8, FamilyAR); err == nil {
		t.Fatal("partner mismatch accepted")
	}
	if err := ValidateBillMatch(ar, 7, FamilyAP); err == nil {
		t.Fatal("family mismatch accepted")
	}
	ar.Status = StatusVoid
	if err := ValidateBillMatch(ar, 7, FamilyAR); err == nil {
		t.Fatal("void bill accepted")
	}
}

func TestValidateAmountAndAccountType(t *testing.T) {
	if _, err := ValidateAmount(decOf("0.0001"), "amount"); err != nil {
		t.Fatalf("minimum-scale amount rejected: %v", err)
	}
	if _, err := ValidateAmount(decOf("0.00001"), "amount"); err == nil {
		t.Fatal("amount rounding to zero accepted")
	}
	if _, err := ValidateAmount(decOf("0"), "amount"); err == nil {
		t.Fatal("zero amount accepted")
	}
	if _, err := ValidateAmount(decOf("-1"), "amount"); err == nil {
		t.Fatal("negative amount accepted")
	}
	for _, typ := range []string{AccountCash, AccountBank, AccountWeChat, AccountAlipay, AccountOther} {
		if err := ValidateAccountType(typ); err != nil {
			t.Fatalf("%s rejected: %v", typ, err)
		}
	}
	if err := ValidateAccountType("CARD"); err == nil {
		t.Fatal("unknown account type accepted")
	}
}

func TestStoreErrorsAreTyped(t *testing.T) {
	if _, ok := apperr.As(internal(nil)); !ok {
		t.Fatal("internal should return *apperr.Error")
	}
}
