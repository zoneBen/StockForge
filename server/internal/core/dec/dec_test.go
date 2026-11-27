package dec

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestParseAndFormat(t *testing.T) {
	d, err := Parse(" 1.2345678 ")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := FormatQty(d); got != "1.234568" {
		t.Fatalf("FormatQty = %q", got)
	}
	if got := FormatAmount(d); got != "1.2346" {
		t.Fatalf("FormatAmount = %q", got)
	}
	if _, err := Parse(""); err == nil {
		t.Fatal("empty string must fail")
	}
	if _, err := Parse("abc"); err == nil {
		t.Fatal("non-numeric string must fail")
	}
}

func TestDivRounded(t *testing.T) {
	got := DivRounded(decimal.NewFromInt(1), decimal.NewFromInt(3), ScaleCost)
	if got.StringFixed(ScaleCost) != "0.333333" {
		t.Fatalf("div = %s", got.StringFixed(ScaleCost))
	}
}

func TestNonNegative(t *testing.T) {
	if err := NonNegative(decimal.NewFromInt(-1), "price"); err == nil {
		t.Fatal("negative must fail")
	}
	if err := NonNegative(decimal.Zero, "price"); err != nil {
		t.Fatalf("zero must pass: %v", err)
	}
}
