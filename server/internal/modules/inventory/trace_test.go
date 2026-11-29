package inventory

import "testing"

func TestDirectionFromSet(t *testing.T) {
	cases := []struct {
		name string
		dirs map[int]struct{}
		want string
	}{
		{"none", map[int]struct{}{}, ""},
		{"inbound", map[int]struct{}{1: {}}, "IN"},
		{"outbound", map[int]struct{}{-1: {}}, "OUT"},
		{"mixed", map[int]struct{}{1: {}, -1: {}}, "NONE"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := directionFromSet(tc.dirs); got != tc.want {
				t.Fatalf("directionFromSet = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestEffectDirectionFallback(t *testing.T) {
	cases := map[string]string{
		"PURCHASE_RECEIPT":   "IN",
		"SALES_DELIVERY":     "OUT",
		"PRODUCTION_ISSUE":   "OUT",
		"PRODUCTION_RECEIPT": "IN",
		"SALES_ORDER":        "NONE",
		"STOCKTAKE_ENTRY":    "NONE",
		"TRANSFER":           "NONE",
	}
	for docType, want := range cases {
		if got := effectDirection(docType); got != want {
			t.Errorf("effectDirection(%s) = %q, want %q", docType, got, want)
		}
	}
}

func TestNoSourceReason(t *testing.T) {
	cases := []struct {
		docType   string
		direction string
		hasData   bool
		want      string
	}{
		{"SALES_DELIVERY", "OUT", true, ""},
		{"SALES_DELIVERY", "OUT", false, "HISTORICAL"},
		{"PURCHASE_RECEIPT", "IN", false, "NOT_CONSUMED"},
		{"SALES_ORDER", "NONE", false, "NO_INVENTORY_EFFECT"},
		{"STOCKTAKE_ENTRY", "NONE", false, "NO_INVENTORY_EFFECT"},
		{"TRANSFER", "NONE", false, ""},
	}
	for _, tc := range cases {
		if got := noSourceReason(tc.docType, tc.direction, tc.hasData); got != tc.want {
			t.Errorf("noSourceReason(%s,%s,%v) = %q, want %q",
				tc.docType, tc.direction, tc.hasData, got, tc.want)
		}
	}
}
