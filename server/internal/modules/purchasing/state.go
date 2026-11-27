package purchasing

import (
	"fmt"
	"net/http"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/dec"
)

// EnsureActionForType validates that docType is implemented and then applies
// the shared state machine. All M2-A types use DRAFT/SUBMITTED/APPROVED/VOID.
func EnsureActionForType(docType, current, action string) (string, error) {
	if !SupportedDocType(docType) {
		return "", apperr.Validation("unsupported document type: " + docType)
	}
	return EnsureAction(current, action)
}

// EnsureAction validates a state transition and returns the next status.
func EnsureAction(current, action string) (string, error) {
	switch action {
	case ActionSubmit:
		if current != StatusDraft {
			return "", invalidState("only a draft can be submitted")
		}
		return StatusSubmitted, nil
	case ActionApprove:
		if current != StatusSubmitted {
			return "", invalidState("only a submitted document can be approved")
		}
		return StatusApproved, nil
	case ActionUnapprove:
		if current != StatusApproved {
			return "", invalidState("only an approved document can be unapproved")
		}
		return StatusDraft, nil
	case ActionVoid:
		switch current {
		case StatusDraft, StatusSubmitted, StatusApproved:
			return StatusVoid, nil
		default:
			return "", invalidState("document cannot be voided from its current status")
		}
	default:
		return "", invalidState("unknown document action")
	}
}

// invalidState keeps the stable INVALID_STATE code but uses 409 for document
// state transitions, as required for double-approve protection.
func invalidState(message string) *apperr.Error {
	return apperr.InvalidState(message).WithStatus(http.StatusConflict)
}

// ValidateLine checks quantity and price boundaries.
func ValidateLine(quantity, unitPrice decimal.Decimal) error {
	if !quantity.IsPositive() {
		return apperr.Validation("quantity must be > 0")
	}
	if unitPrice.IsNegative() {
		return apperr.Validation("unit_price must be >= 0")
	}
	return nil
}

// ComputeLine returns base quantity and amount for one line.
func ComputeLine(quantity, unitPrice, ratio decimal.Decimal) (baseQuantity, amount decimal.Decimal, err error) {
	if err := ValidateLine(quantity, unitPrice); err != nil {
		return decimal.Zero, decimal.Zero, err
	}
	if !ratio.IsPositive() {
		return decimal.Zero, decimal.Zero, apperr.Validation("unit conversion ratio must be > 0")
	}
	baseQuantity = dec.MulRounded(quantity, ratio, dec.ScaleQty)
	amount = dec.MulRounded(quantity, unitPrice, dec.ScaleAmount)
	return baseQuantity, amount, nil
}

// CostPerBaseUnit converts a line amount into a per-base-unit cost snapshot.
func CostPerBaseUnit(amount, baseQuantity decimal.Decimal) (decimal.Decimal, error) {
	if !baseQuantity.IsPositive() {
		return decimal.Zero, fmt.Errorf("base quantity must be > 0")
	}
	return dec.DivRounded(amount, baseQuantity, dec.ScaleCost), nil
}

// RemainingQuantity returns ordered - fulfilled, clamped at zero.
func RemainingQuantity(ordered, fulfilled decimal.Decimal) decimal.Decimal {
	remaining := ordered.Sub(fulfilled)
	if remaining.IsNegative() {
		return decimal.Zero
	}
	return remaining
}

// ValidateSourceQuantity rejects a requested quantity above the remaining
// (ordered - already fulfilled/returned) quantity.
func ValidateSourceQuantity(ordered, fulfilled, requested decimal.Decimal) error {
	if requested.IsNegative() || requested.IsZero() {
		return apperr.Validation("quantity must be > 0")
	}
	remaining := RemainingQuantity(ordered, fulfilled)
	if requested.GreaterThan(remaining) {
		return apperr.Validation("quantity exceeds the remaining source quantity").
			WithField("quantity", fmt.Sprintf("remaining %s, requested %s", dec.FormatQty(remaining), dec.FormatQty(requested)))
	}
	return nil
}

// ValidateCounted checks the non-negative absolute count used by stocktake.
func ValidateCounted(counted decimal.Decimal) error {
	if counted.IsNegative() {
		return apperr.Validation("counted_quantity must be >= 0")
	}
	return nil
}

// FulfillmentFor computes an order fulfillment status from its lines.
func FulfillmentFor(lines map[int64]SourceLine) string {
	any := false
	complete := len(lines) > 0
	for _, line := range lines {
		if line.Fulfilled.IsPositive() {
			any = true
		}
		if line.Fulfilled.LessThan(line.BaseQuantity) {
			complete = false
		}
	}
	switch {
	case complete:
		return FulfillmentComplete
	case any:
		return FulfillmentPartial
	default:
		return FulfillmentNone
	}
}
