package purchasing

import (
	"fmt"
	"net/http"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/dec"
)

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
