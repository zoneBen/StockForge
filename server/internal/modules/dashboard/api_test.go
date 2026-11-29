package dashboard

import (
	"testing"
	"time"
)

func TestParseSummaryPeriod(t *testing.T) {
	now := time.Date(2026, 11, 28, 15, 4, 5, 0, time.UTC)

	from, to, err := parseSummaryPeriod("", "", now)
	if err != nil {
		t.Fatalf("default period: %v", err)
	}
	if formatDate(from) != "2026-11-01" || formatDate(to) != "2026-11-28" {
		t.Fatalf("unexpected default period: %s .. %s", formatDate(from), formatDate(to))
	}

	if _, _, err := parseSummaryPeriod("2026-11-30", "2026-11-01", now); err == nil {
		t.Fatal("expected from>to validation error")
	}
	if _, _, err := parseSummaryPeriod("2025-01-01", "2026-11-01", now); err == nil {
		t.Fatal("expected >366 days validation error")
	}
	if _, _, err := parseSummaryPeriod("not-a-date", "", now); err == nil {
		t.Fatal("expected date validation error")
	}
}

func TestParseOptionalID(t *testing.T) {
	if id, err := parseOptionalID("", "partner_id"); err != nil || id != 0 {
		t.Fatalf("empty id should mean no filter, got %d err=%v", id, err)
	}
	if id, err := parseOptionalID("42", "partner_id"); err != nil || id != 42 {
		t.Fatalf("valid id rejected: %d err=%v", id, err)
	}
	for _, raw := range []string{"0", "-1", "abc"} {
		if _, err := parseOptionalID(raw, "partner_id"); err == nil {
			t.Fatalf("expected validation error for %q", raw)
		}
	}
}

func TestParseTrendsArgs(t *testing.T) {
	now := time.Date(2026, 11, 28, 15, 4, 5, 0, time.UTC)

	days, to, err := parseTrendsArgs("", "", now)
	if err != nil || days != 14 || formatDate(to) != "2026-11-28" {
		t.Fatalf("unexpected defaults: days=%d to=%s err=%v", days, formatDate(to), err)
	}
	if _, _, err := parseTrendsArgs("6", "", now); err == nil {
		t.Fatal("days below 7 must fail")
	}
	if _, _, err := parseTrendsArgs("91", "", now); err == nil {
		t.Fatal("days above 90 must fail")
	}
	if _, _, err := parseTrendsArgs("30", "2026-11-01", now); err != nil {
		t.Fatalf("valid args rejected: %v", err)
	}
}
