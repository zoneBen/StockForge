package printing

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"

	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/policy"
)

// MaskedText is what a field-policy-masked value renders as. It deliberately
// contains no digits so a warehouse printout cannot leak a price indirectly.
const MaskedText = "***"

// maskedValue is the sentinel stored in a print context for a masked field.
// Keeping it distinct from nil lets the renderer distinguish "masked" (print
// ***) from "missing" (a template error).
type maskedValue struct{}

func (maskedValue) String() string { return MaskedText }

var maskedSentinel = maskedValue{}

func isMasked(value any) bool {
	_, ok := value.(maskedValue)
	return ok
}

// documentSensitiveFields are masked at the header level when the role's
// field policy says so (docs/04 §5.4 aggregation guard).
var documentSensitiveFields = []string{
	"total_amount", "discount_amount", "tax_amount", "debt_amount", "paid_amount",
}

// lineSensitiveFields are masked on every document line.
var lineSensitiveFields = []string{
	"unit_price", "amount", "purchase_price", "cost_price", "avg_cost",
	"unit_cost", "gross_profit", "stock_amount", "retail_price",
	"wholesale_price", "min_price",
}

// ApplyMasking mutates the print context before rendering: any field whose
// role policy is MASKED or HIDDEN becomes the masked sentinel. This is the
// only place print contexts are redacted (docs/08 §7.5).
func ApplyMasking(data map[string]any, caps *authx.Capabilities, resource string) {
	if data == nil || caps == nil || resource == "" {
		return
	}
	doc, ok := data["document"].(map[string]any)
	if !ok {
		return
	}
	for _, field := range documentSensitiveFields {
		if fieldMasked(caps, resource, field) {
			doc[field] = maskedSentinel
		}
	}
	lines, ok := doc["lines"].([]map[string]any)
	if !ok {
		return
	}
	for _, line := range lines {
		for _, field := range lineSensitiveFields {
			if _, exists := line[field]; !exists {
				continue
			}
			if fieldMasked(caps, resource, field) {
				line[field] = maskedSentinel
			}
		}
	}
}

func fieldMasked(caps *authx.Capabilities, resource, field string) bool {
	switch caps.FieldAccess(resource, field) {
	case policy.AccessMasked, policy.AccessHidden:
		return true
	default:
		return false
	}
}

// MaskingFingerprint returns a stable hash of the effective masking policy for
// a resource. It is part of the PDF cache key so a warehouse-rendered PDF can
// never be served to an administrator (or vice versa).
func MaskingFingerprint(caps *authx.Capabilities, resource string) string {
	var entries []string
	if caps != nil && caps.FieldPolicies != nil {
		for field, access := range caps.FieldPolicies[resource] {
			switch access {
			case policy.AccessMasked, policy.AccessHidden:
				entries = append(entries, field+"="+access)
			}
		}
	}
	sort.Strings(entries)
	sum := sha256.Sum256([]byte(resource + "|" + strings.Join(entries, ",")))
	return hex.EncodeToString(sum[:])
}
