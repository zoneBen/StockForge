package dashboard

import (
	"strings"
	"testing"
	"time"
)

func TestDocumentWhereScopesAndArgs(t *testing.T) {
	from := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	types := []scopedDocType{
		{
			Code:                DocSalesDelivery,
			WarehouseIDs:        []string{"1", "2"},
			WarehouseRestricted: true,
			PartnerIDs:          []string{"9"},
			PartnerRestricted:   true,
		},
		{Code: DocRetailSale},
	}
	where, args := documentWhere(7, types, DocumentListFilter{
		From: from, To: to, PartnerID: 5, Q: "abc",
	})
	query := strings.Join(where, " AND ")

	for _, want := range []string{
		"d.tenant_id = ?",
		"d.partner_id = ?",
		"(d.doc_no LIKE ? OR mp.name LIKE ?)",
		"(d.doc_type = ? AND d.warehouse_id IN (?,?) AND d.partner_id IN (?))",
		"(d.doc_type = ?)",
	} {
		if !strings.Contains(query, want) {
			t.Fatalf("query missing %q: %s", want, query)
		}
	}

	// tenant, from, to, partner_id, two LIKE args, then type[0] code,
	// its warehouse ids and partner id, then type[1] code.
	if len(args) != 11 {
		t.Fatalf("unexpected arg count %d: %#v", len(args), args)
	}
	if args[6] != DocSalesDelivery || args[10] != DocRetailSale {
		t.Fatalf("doc-type args out of order: %#v", args)
	}
}

func TestDocumentWhereWithoutVisibleTypes(t *testing.T) {
	where, _ := documentWhere(7, nil, DocumentListFilter{
		From: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
		To:   time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC),
	})
	if !strings.Contains(strings.Join(where, " AND "), "1 = 0") {
		t.Fatalf("empty type list must produce a false predicate: %v", where)
	}
}

func TestOverdueDays(t *testing.T) {
	today := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	if got := overdueDays(today, today); got != 0 {
		t.Fatalf("due today is not overdue, got %d", got)
	}
	if got := overdueDays(today.AddDate(0, 0, -8), today); got != 8 {
		t.Fatalf("expected 8 overdue days, got %d", got)
	}
	if got := overdueDays(today.AddDate(0, 0, 3), today); got != 0 {
		t.Fatalf("future due date is not overdue, got %d", got)
	}
}
