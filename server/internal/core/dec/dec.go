// Package dec centralizes decimal parsing and formatting at the API boundary.
// All accounting math uses shopspring/decimal; floats never participate.
package dec

import (
	"fmt"
	"strings"

	"github.com/shopspring/decimal"
)

// Scales used by the schema (docs/09 §6).
const (
	ScaleQty    = 6
	ScaleCost   = 6
	ScaleAmount = 4
)

// Parse parses a non-empty decimal string from a request body.
func Parse(s string) (decimal.Decimal, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return decimal.Zero, fmt.Errorf("decimal value is required")
	}
	d, err := decimal.NewFromString(s)
	if err != nil {
		return decimal.Zero, fmt.Errorf("invalid decimal %q", s)
	}
	return d, nil
}

// ParseOrZero parses an optional decimal string; empty means zero.
func ParseOrZero(s string) (decimal.Decimal, error) {
	if strings.TrimSpace(s) == "" {
		return decimal.Zero, nil
	}
	return Parse(s)
}

// NonNegative returns an error when d is negative.
func NonNegative(d decimal.Decimal, field string) error {
	if d.IsNegative() {
		return fmt.Errorf("%s must be >= 0", field)
	}
	return nil
}

// Positive returns an error unless d > 0.
func Positive(d decimal.Decimal, field string) error {
	if !d.IsPositive() {
		return fmt.Errorf("%s must be > 0", field)
	}
	return nil
}

// Round rounds to scale decimals using half-away-from-zero.
func Round(d decimal.Decimal, scale int32) decimal.Decimal {
	return d.Round(scale)
}

// MulRounded multiplies then rounds to scale.
func MulRounded(a, b decimal.Decimal, scale int32) decimal.Decimal {
	return a.Mul(b).Round(scale)
}

// DivRounded divides then rounds to scale. Callers must ensure b != 0.
func DivRounded(a, b decimal.Decimal, scale int32) decimal.Decimal {
	return a.DivRound(b, scale)
}

// Format renders d with a fixed number of decimal places.
func Format(d decimal.Decimal, scale int32) string {
	return d.Round(scale).StringFixed(scale)
}

// FormatQty renders a quantity with 6 decimals.
func FormatQty(d decimal.Decimal) string { return Format(d, ScaleQty) }

// FormatQtyDecimals renders a quantity with the unit's configured decimal
// places. Values outside 0..ScaleQty fall back to the storage scale.
func FormatQtyDecimals(d decimal.Decimal, decimals int) string {
	if decimals < 0 || decimals > ScaleQty {
		decimals = ScaleQty
	}
	return Format(d, int32(decimals))
}

// FormatCost renders a unit price/cost with 6 decimals.
func FormatCost(d decimal.Decimal) string { return Format(d, ScaleCost) }

// FormatAmount renders a monetary amount with 4 decimals.
func FormatAmount(d decimal.Decimal) string { return Format(d, ScaleAmount) }

// FromDB parses a DECIMAL column scanned as a string.
func FromDB(s string) (decimal.Decimal, error) {
	if strings.TrimSpace(s) == "" {
		return decimal.Zero, nil
	}
	d, err := decimal.NewFromString(strings.TrimSpace(s))
	if err != nil {
		return decimal.Zero, fmt.Errorf("scan decimal %q: %w", s, err)
	}
	return d, nil
}
