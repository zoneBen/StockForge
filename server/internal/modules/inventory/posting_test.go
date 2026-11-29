package inventory

import (
	"errors"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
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

func TestAdjustmentDifference(t *testing.T) {
	cases := []struct{ counted, onHand, want string }{
		{"12", "10", "2"},
		{"9", "10", "-1"},
		{"0", "0", "0"},
	}
	for _, tc := range cases {
		got := AdjustmentDifference(d(tc.counted), d(tc.onHand))
		if !got.Equal(d(tc.want)) {
			t.Errorf("difference(%s,%s) = %s, want %s", tc.counted, tc.onHand, got, tc.want)
		}
	}
}

func TestPlanLotAllocationFIFO(t *testing.T) {
	lots := []lotCandidate{
		{ID: 1, Remaining: d("5"), UnitCost: d("4")},
		{ID: 2, Remaining: d("5"), UnitCost: d("6")},
	}
	allocs, err := planLotAllocation(lots, d("7"))
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if len(allocs) != 2 {
		t.Fatalf("allocations = %d, want 2", len(allocs))
	}
	if allocs[0].LotID != 1 || !allocs[0].Quantity.Equal(d("5")) {
		t.Fatalf("first allocation = %#v", allocs[0])
	}
	if allocs[1].LotID != 2 || !allocs[1].Quantity.Equal(d("2")) {
		t.Fatalf("second allocation = %#v", allocs[1])
	}
}

func TestPlanLotAllocationInsufficient(t *testing.T) {
	lots := []lotCandidate{{ID: 1, Remaining: d("2")}}
	if _, err := planLotAllocation(lots, d("2.000001")); !errors.Is(err, ErrInsufficientStock) {
		t.Fatalf("err = %v, want ErrInsufficientStock", err)
	}
}

func TestPlanLotAllocationReversalRequiresRemaining(t *testing.T) {
	// Reversing an inbound consumes exactly the lots that inbound created; the
	// planner here is the same one used by the reversal path.
	lots := []lotCandidate{{ID: 1, Remaining: d("2")}, {ID: 2, Remaining: d("1")}}
	allocs, err := planLotAllocation(lots, d("3"))
	if err != nil || len(allocs) != 2 {
		t.Fatalf("allocs = %#v err = %v", allocs, err)
	}
	if _, err := planLotAllocation(lots, d("3.000001")); !errors.Is(err, ErrInsufficientStock) {
		t.Fatalf("over-reversal err = %v, want ErrInsufficientStock", err)
	}
}

func TestFilterLotCandidatesBatchAndSource(t *testing.T) {
	all := []lotCandidate{
		{ID: 1, BatchNo: "B1", InDocumentID: 100, InDocumentLineID: 10, Remaining: d("1")},
		{ID: 2, BatchNo: "B2", InDocumentID: 100, InDocumentLineID: 10, Remaining: d("1")},
		{ID: 3, BatchNo: "B1", InDocumentID: 200, InDocumentLineID: 20, Remaining: d("1")},
	}
	batchAndSource := filterLotCandidates(all, "B1", 100, 10)
	if len(batchAndSource) != 1 || batchAndSource[0].ID != 1 {
		t.Fatalf("batch+source = %#v", batchAndSource)
	}
	batchOnly := filterLotCandidates(all, "B1", 0, 0)
	if len(batchOnly) != 2 {
		t.Fatalf("batch only = %#v", batchOnly)
	}
	sourceOnly := filterLotCandidates(all, "", 200, 0)
	if len(sourceOnly) != 1 || sourceOnly[0].ID != 3 {
		t.Fatalf("source only = %#v", sourceOnly)
	}
	if unrestricted := filterLotCandidates(all, "", 0, 0); len(unrestricted) != 3 {
		t.Fatalf("unrestricted = %#v", unrestricted)
	}
}

func TestAllocationAmountsLastRowAbsorbsRounding(t *testing.T) {
	allocs := []lotAllocation{{Quantity: d("1")}, {Quantity: d("2")}}
	amounts := allocationAmounts(allocs, d("0.333333"), d("1.0000"))
	if !amounts[0].Equal(d("0.3333")) {
		t.Fatalf("first amount = %s, want 0.3333", amounts[0])
	}
	sum := amounts[0].Add(amounts[1])
	if !sum.Equal(d("1.0000")) {
		t.Fatalf("sum = %s, want 1.0000", sum)
	}
}

func TestSourceAmountUsesLotCost(t *testing.T) {
	a := lotAllocation{Quantity: d("3"), UnitCost: d("2.5")}
	if got := sourceAmount(a); !got.Equal(d("7.5")) {
		t.Fatalf("source amount = %s, want 7.5", got)
	}
}

func TestInsufficientStockMessageNamesProductAndWarehouse(t *testing.T) {
	err := mapMovementError(ErrInsufficientStock, PostingLine{
		ProductID: 1, ProductCode: "P-1", ProductName: "测试商品",
		WarehouseID: 2, WarehouseName: "主仓", BaseQuantity: decimal.NewFromInt(3),
	}, decimal.NewFromInt(1))
	domain, ok := apperr.As(err)
	if !ok || domain.Code != apperr.CodeInsufficientStock {
		t.Fatalf("error = %v, want INSUFFICIENT_STOCK", err)
	}
	if !strings.Contains(domain.MessageZh, "测试商品") || !strings.Contains(domain.MessageZh, "主仓") ||
		!strings.Contains(domain.MessageZh, "可用 1") || !strings.Contains(domain.MessageZh, "需要 3") {
		t.Fatalf("message_zh = %q", domain.MessageZh)
	}
}
