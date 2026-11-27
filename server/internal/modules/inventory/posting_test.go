package inventory

import (
	"errors"
	"testing"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/dec"
)

func d(s string) decimal.Decimal { return decimal.RequireFromString(s) }

func TestApplyMovement(t *testing.T) {
	t.Run("first inbound", func(t *testing.T) {
		got, err := ApplyMovement(Balance{}, d("10"), d("5"), 1, true)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !got.Quantity.Equal(d("10")) || !got.AvgCost.Equal(d("5")) {
			t.Fatalf("balance = %s @ %s", got.Quantity, got.AvgCost)
		}
		if !got.EffectiveUnitCost.Equal(d("5")) || !got.Amount.Equal(d("50")) {
			t.Fatalf("ledger = %s / %s", got.EffectiveUnitCost, got.Amount)
		}
	})

	t.Run("second inbound moving average", func(t *testing.T) {
		got, err := ApplyMovement(Balance{Quantity: d("10"), AvgCost: d("5")}, d("10"), d("7"), 1, true)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !got.Quantity.Equal(d("20")) || !got.AvgCost.Equal(d("6")) {
			t.Fatalf("balance = %s @ %s", got.Quantity, got.AvgCost)
		}
		if !got.Amount.Equal(d("70")) {
			t.Fatalf("amount = %s", got.Amount)
		}
	})

	t.Run("outbound uses current average", func(t *testing.T) {
		got, err := ApplyMovement(Balance{Quantity: d("20"), AvgCost: d("6")}, d("5"), d("999"), -1, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !got.Quantity.Equal(d("15")) || !got.AvgCost.Equal(d("6")) {
			t.Fatalf("balance = %s @ %s", got.Quantity, got.AvgCost)
		}
		if !got.EffectiveUnitCost.Equal(d("6")) || !got.Amount.Equal(d("30")) {
			t.Fatalf("ledger = %s / %s", got.EffectiveUnitCost, got.Amount)
		}
	})

	t.Run("outbound explicit cost keeps average", func(t *testing.T) {
		got, err := ApplyMovement(Balance{Quantity: d("20"), AvgCost: d("6")}, d("5"), d("4"), -1, true)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !got.EffectiveUnitCost.Equal(d("4")) || !got.Amount.Equal(d("20")) {
			t.Fatalf("ledger = %s / %s", got.EffectiveUnitCost, got.Amount)
		}
		if !got.AvgCost.Equal(d("6")) {
			t.Fatalf("avg cost changed to %s", got.AvgCost)
		}
	})

	t.Run("outbound to zero clears average", func(t *testing.T) {
		got, err := ApplyMovement(Balance{Quantity: d("10"), AvgCost: d("5")}, d("10"), d("0"), -1, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !got.Quantity.IsZero() || !got.AvgCost.IsZero() {
			t.Fatalf("balance = %s @ %s", got.Quantity, got.AvgCost)
		}
		if !got.Amount.Equal(d("50")) {
			t.Fatalf("amount = %s", got.Amount)
		}
	})

	t.Run("insufficient stock", func(t *testing.T) {
		_, err := ApplyMovement(Balance{Quantity: d("5"), AvgCost: d("5")}, d("6"), d("0"), -1, false)
		if !errors.Is(err, ErrInsufficientStock) {
			t.Fatalf("err = %v, want ErrInsufficientStock", err)
		}
	})

	t.Run("invalid inputs", func(t *testing.T) {
		if _, err := ApplyMovement(Balance{}, d("0"), d("1"), 1, true); err == nil {
			t.Fatal("zero quantity must fail")
		}
		if _, err := ApplyMovement(Balance{}, d("1"), d("-1"), 1, true); err == nil {
			t.Fatal("negative cost must fail")
		}
		if _, err := ApplyMovement(Balance{}, d("1"), d("1"), 0, true); err == nil {
			t.Fatal("invalid direction must fail")
		}
	})

	t.Run("six-decimal rounding", func(t *testing.T) {
		got, err := ApplyMovement(Balance{}, d("3"), d("3.333333"), 1, true)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if dec.FormatCost(got.AvgCost) != "3.333333" {
			t.Fatalf("avg cost = %s", dec.FormatCost(got.AvgCost))
		}
	})

	t.Run("amount formatting", func(t *testing.T) {
		got, err := ApplyMovement(Balance{}, d("1"), d("2.345678"), 1, true)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if dec.FormatAmount(got.Amount) != "2.3457" {
			t.Fatalf("amount = %s", dec.FormatAmount(got.Amount))
		}
	})
}
