package finance

import (
	"net/http"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/dec"
)

// EnsureAction validates a payment transition and returns the next status.
// DRAFT -> APPROVED for approve, APPROVED -> DRAFT for unapprove and
// DRAFT/APPROVED -> VOID for void. Submit is accepted as a compatibility
// no-op so shared clients can call it before approve.
func EnsureAction(current, action string) (string, error) {
	switch action {
	case ActionSubmit:
		if current != StatusDraft {
			return "", invalidState("only a draft can be submitted")
		}
		return StatusDraft, nil
	case ActionApprove:
		if current != StatusDraft {
			return "", invalidState("only a draft payment can be approved")
		}
		return StatusApproved, nil
	case ActionUnapprove:
		if current != StatusApproved {
			return "", invalidState("only an approved payment can be unapproved")
		}
		return StatusDraft, nil
	case ActionVoid:
		switch current {
		case StatusDraft, StatusApproved:
			return StatusVoid, nil
		default:
			return "", invalidState("payment cannot be voided from its current status")
		}
	default:
		return "", invalidState("unknown payment action")
	}
}

// invalidState uses 409 for duplicate approve/void and other state races, as
// required by the M2-B contract.
func invalidState(message string) *apperr.Error {
	return apperr.InvalidState(message).WithStatus(http.StatusConflict)
}

// ValidateAmount enforces a positive amount at the schema scale.
func ValidateAmount(amount decimal.Decimal, field string) (decimal.Decimal, error) {
	rounded := dec.Round(amount, dec.ScaleAmount)
	if !rounded.IsPositive() {
		return decimal.Zero, apperr.Validation(field + " must be > 0")
	}
	return rounded, nil
}

// ValidateAccountType reports whether t is an accepted fin_account type.
func ValidateAccountType(t string) error {
	switch t {
	case AccountCash, AccountBank, AccountWeChat, AccountAlipay, AccountOther:
		return nil
	default:
		return apperr.Validation("account_type must be CASH, BANK, WECHAT, ALIPAY or OTHER")
	}
}

// ValidPaymentStatus reports whether s is a stored status filter.
func ValidPaymentStatus(s string) bool {
	switch s {
	case StatusDraft, StatusApproved, StatusVoid:
		return true
	default:
		return false
	}
}
