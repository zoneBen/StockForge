package purchasing

import (
	"testing"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/dec"
)

func decOf(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func TestEnsureAction(t *testing.T) {
	cases := []struct {
		current string
		action  string
		want    string
		ok      bool
	}{
		{StatusDraft, ActionSubmit, StatusSubmitted, true},
		{StatusSubmitted, ActionApprove, StatusApproved, true},
		{StatusApproved, ActionUnapprove, StatusDraft, true},
		{StatusDraft, ActionVoid, StatusVoid, true},
		{StatusSubmitted, ActionVoid, StatusVoid, true},
		{StatusApproved, ActionVoid, StatusVoid, true},
		{StatusVoid, ActionSubmit, "", false},
		{StatusDraft, ActionApprove, "", false},
		{StatusApproved, ActionApprove, "", false},
		{StatusVoid, ActionVoid, "", false},
		{StatusDraft, ActionUnapprove, "", false},
	}
	for _, tc := range cases {
		got, err := EnsureAction(tc.current, tc.action)
		if tc.ok {
			if err != nil {
				t.Errorf("%s/%s: unexpected error %v", tc.current, tc.action, err)
				continue
			}
			if got != tc.want {
				t.Errorf("%s/%s: got %s want %s", tc.current, tc.action, got, tc.want)
			}
			continue
		}
		if err == nil {
			t.Errorf("%s/%s: expected error", tc.current, tc.action)
			continue
		}
		if e, ok := apperr.As(err); !ok || e.Code != apperr.CodeInvalidState {
			t.Errorf("%s/%s: err = %v, want INVALID_STATE", tc.current, tc.action, err)
		}
	}
}

func TestComputeLineAndUnitConversion(t *testing.T) {
	base, amount, err := ComputeLine(decOf("2"), decOf("100"), decOf("12"))
	if err != nil {
		t.Fatalf("compute: %v", err)
	}
	if !base.Equal(decOf("24")) {
		t.Fatalf("base quantity = %s", base)
	}
	if !amount.Equal(decOf("200")) {
		t.Fatalf("amount = %s", amount)
	}
	cost, err := CostPerBaseUnit(amount, base)
	if err != nil {
		t.Fatalf("cost: %v", err)
	}
	if dec.FormatCost(cost) != "8.333333" {
		t.Fatalf("cost per base = %s", dec.FormatCost(cost))
	}

	if _, _, err := ComputeLine(decOf("1"), decOf("1"), decimal.Zero); err == nil {
		t.Fatal("zero ratio must fail")
	}
	if _, _, err := ComputeLine(decOf("0"), decOf("1"), decOf("1")); err == nil {
		t.Fatal("zero quantity must fail")
	}
	if _, _, err := ComputeLine(decOf("1"), decOf("-1"), decOf("1")); err == nil {
		t.Fatal("negative price must fail")
	}
	if _, err := CostPerBaseUnit(decOf("1"), decimal.Zero); err == nil {
		t.Fatal("zero base quantity must fail")
	}
}

func TestValidateLine(t *testing.T) {
	if err := ValidateLine(decOf("0.000001"), decimal.Zero); err != nil {
		t.Fatalf("valid line rejected: %v", err)
	}
	if err := ValidateLine(decimal.Zero, decimal.Zero); err == nil {
		t.Fatal("zero quantity accepted")
	}
}
