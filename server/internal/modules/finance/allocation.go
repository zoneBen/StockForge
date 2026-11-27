package finance

import (
	"strconv"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/dec"
)

// TotalAllocated sums allocation amounts after rounding each to the amount
// scale. It is the value compared against the payment amount.
func TotalAllocated(allocations []AllocationInput) decimal.Decimal {
	total := decimal.Zero
	for _, a := range allocations {
		total = total.Add(dec.Round(a.Amount, dec.ScaleAmount))
	}
	return dec.Round(total, dec.ScaleAmount)
}

// ValidateAllocationTotals checks per-row positivity, duplicate bills and the
// sum against the payment amount. The unallocated remainder is allowed and is
// treated as an advance/prepayment.
func ValidateAllocationTotals(paymentAmount decimal.Decimal, allocations []AllocationInput) error {
	seen := make(map[int64]struct{}, len(allocations))
	for i, a := range allocations {
		if a.BillID <= 0 {
			return apperr.Validation("allocations[" + strconv.Itoa(i) + "].bill_id is invalid")
		}
		if _, dup := seen[a.BillID]; dup {
			return apperr.Validation("allocations contains a duplicate bill_id")
		}
		seen[a.BillID] = struct{}{}
		amount := dec.Round(a.Amount, dec.ScaleAmount)
		if !amount.IsPositive() {
			return apperr.Validation("allocations[" + strconv.Itoa(i) + "].amount must be > 0")
		}
	}
	if TotalAllocated(allocations).GreaterThan(dec.Round(paymentAmount, dec.ScaleAmount)) {
		return apperr.Validation("allocated amount must not exceed the payment amount")
	}
	return nil
}

// ValidateAllocationAgainstBill checks one allocation against the bill's
// current open debt (debt_amount - paid_amount). Bills without a positive
// open amount cannot be allocated; returns/credits are not cash-collectable.
func ValidateAllocationAgainstBill(bill OpenBill, amount decimal.Decimal) error {
	amount = dec.Round(amount, dec.ScaleAmount)
	if !amount.IsPositive() {
		return apperr.Validation("allocation amount must be > 0")
	}
	if !bill.OpenDebt.IsPositive() {
		return apperr.Validation("bill " + bill.DocNo + " has no open amount")
	}
	if amount.GreaterThan(bill.OpenDebt) {
		return apperr.Validation("allocation exceeds the open amount of bill "+bill.DocNo).
			WithField("amount", "open "+dec.FormatAmount(bill.OpenDebt)+", allocated "+dec.FormatAmount(amount))
	}
	return nil
}

// ValidateBillMatch checks that a bill belongs to the payment's partner and
// AR/AP family and is still financially effective.
func ValidateBillMatch(bill OpenBill, partnerID int64, family string) error {
	if bill.PartnerID != partnerID {
		return apperr.Validation("allocation bill " + bill.DocNo + " belongs to a different partner")
	}
	if FamilyForDocType(bill.DocType) != family {
		return apperr.Validation("allocation bill " + bill.DocNo + " is not a " + family + " bill")
	}
	switch bill.Status {
	case StatusApproved, "COMPLETED", "PARTIALLY_COMPLETED":
		return nil
	default:
		return apperr.Validation("allocation bill " + bill.DocNo + " is not approved")
	}
}
