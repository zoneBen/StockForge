package masterdata

import (
	"strings"
	"testing"
)

func TestRecentSalesScopeClauseUnrestricted(t *testing.T) {
	clause, args := recentSalesScopeClause(nil, false, nil, false)
	if len(args) != 0 {
		t.Fatalf("expected no args, got %v", args)
	}
	for _, want := range []string{"SALES_DELIVERY", "RETAIL_SALE", " OR "} {
		if !strings.Contains(clause, want) {
			t.Fatalf("clause %q does not contain %q", clause, want)
		}
	}
}

func TestRecentSalesScopeClauseRestrictedEmpty(t *testing.T) {
	// A restricted scope with no partners hides that document type entirely.
	clause, args := recentSalesScopeClause(nil, true, nil, true)
	if clause != "" || len(args) != 0 {
		t.Fatalf("expected empty clause, got %q with args %v", clause, args)
	}

	clause, args = recentSalesScopeClause(nil, true, nil, false)
	if strings.Contains(clause, "SALES_DELIVERY") {
		t.Fatalf("delivery should be hidden: %q", clause)
	}
	if !strings.Contains(clause, "RETAIL_SALE") || len(args) != 0 {
		t.Fatalf("unexpected retail clause %q args %v", clause, args)
	}
}

func TestRecentSalesScopeClausePartnerIDs(t *testing.T) {
	clause, args := recentSalesScopeClause(
		[]string{"11", "22"}, true,
		[]string{"33"}, true,
	)
	if len(args) != 3 {
		t.Fatalf("expected 3 partner args, got %v", args)
	}
	if !strings.Contains(clause, "d.partner_id IN (?,?)") {
		t.Fatalf("delivery placeholders missing: %q", clause)
	}
	if !strings.Contains(clause, "d.partner_id IN (?)") {
		t.Fatalf("retail placeholders missing: %q", clause)
	}
	if args[0] != "11" || args[1] != "22" || args[2] != "33" {
		t.Fatalf("unexpected arg order: %v", args)
	}
}

func TestNormalizeProductTrimsDetailNote(t *testing.T) {
	in := normalizeProduct(ProductInput{DetailNote: "  长文本说明  "})
	if in.DetailNote != "长文本说明" {
		t.Fatalf("detail note not trimmed: %q", in.DetailNote)
	}
}
