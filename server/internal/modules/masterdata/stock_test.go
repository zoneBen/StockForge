package masterdata

import (
	"strings"
	"testing"
)

func TestStockScopeFilterUnrestricted(t *testing.T) {
	clause, args := stockScopeFilter(nil, false)
	if clause != "" || len(args) != 0 {
		t.Fatalf("unrestricted clause = %q args %v", clause, args)
	}
}

func TestStockScopeFilterRestrictedEmpty(t *testing.T) {
	clause, args := stockScopeFilter(nil, true)
	if !strings.Contains(clause, "1 = 0") || len(args) != 0 {
		t.Fatalf("empty scope clause = %q args %v", clause, args)
	}
}

func TestStockScopeFilterWarehouseIDs(t *testing.T) {
	clause, args := stockScopeFilter([]string{"11", "22"}, true)
	if !strings.Contains(clause, "b.warehouse_id IN (?,?)") {
		t.Fatalf("placeholders missing: %q", clause)
	}
	if len(args) != 2 || args[0] != "11" || args[1] != "22" {
		t.Fatalf("unexpected args: %v", args)
	}
}
