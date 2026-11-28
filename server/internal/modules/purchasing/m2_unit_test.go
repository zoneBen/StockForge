package purchasing

import (
	"testing"

	"stockforge/server/internal/core/apperr"
)

func TestEnsureActionForType(t *testing.T) {
	types := []string{
		DocTypePurchaseReceipt, DocTypePurchaseReturn, DocTypeSalesOrder,
		DocTypeSalesDelivery, DocTypeSalesReturn, DocTypeTransfer,
		DocTypeStocktakeEntry, DocTypeStocktakeAdjust,
		DocTypeRetailSale, DocTypeRetailReturn,
	}
	for _, docType := range types {
		if _, err := EnsureActionForType(docType, StatusDraft, ActionSubmit); err != nil {
			t.Errorf("%s draft->submit: %v", docType, err)
		}
		if _, err := EnsureActionForType(docType, StatusSubmitted, ActionApprove); err != nil {
			t.Errorf("%s submitted->approve: %v", docType, err)
		}
		if _, err := EnsureActionForType(docType, StatusApproved, ActionUnapprove); err != nil {
			t.Errorf("%s approved->unapprove: %v", docType, err)
		}
		if _, err := EnsureActionForType(docType, StatusApproved, ActionVoid); err != nil {
			t.Errorf("%s approved->void: %v", docType, err)
		}
		if _, err := EnsureActionForType(docType, StatusSubmitted, ActionApprove); err != nil {
			t.Errorf("%s second approve guard: %v", docType, err)
		}
		if _, err := EnsureActionForType(docType, StatusApproved, ActionApprove); err == nil {
			t.Errorf("%s double approve accepted", docType)
		}
		if _, err := EnsureActionForType(docType, StatusVoid, ActionSubmit); err == nil {
			t.Errorf("%s void->submit accepted", docType)
		}
	}
	if _, err := EnsureActionForType("NOPE", StatusDraft, ActionSubmit); err == nil {
		t.Fatal("unknown type accepted")
	}
	if _, err := EnsureActionForType(DocTypeSalesOrder, StatusSubmitted, ActionApprove); err != nil {
		t.Fatalf("sales order approve: %v", err)
	}
}

func TestRetailPaymentMethodResolution(t *testing.T) {
	cases := []struct {
		name   string
		raw    string
		source *Document
		want   string
		ok     bool
	}{
		{name: "default cash", raw: "", want: PaymentCash, ok: true},
		{name: "lowercase normalized", raw: "wechat", want: PaymentWechat, ok: true},
		{name: "inherit from source", raw: "", source: &Document{PaymentMethod: PaymentAlipay}, want: PaymentAlipay, ok: true},
		{name: "invalid", raw: "CHEQUE", ok: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolvePaymentMethod(DocTypeRetailReturn, tc.raw, tc.source)
			if tc.ok && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !tc.ok {
				if err == nil {
					t.Fatal("expected an error")
				}
				return
			}
			if got != tc.want {
				t.Fatalf("method = %q, want %q", got, tc.want)
			}
		})
	}
	// Non-retail documents must not carry a payment method.
	if _, err := resolvePaymentMethod(DocTypePurchaseReceipt, PaymentCash, nil); err == nil {
		t.Fatal("payment_method on a purchase receipt was accepted")
	}
	if got, err := resolvePaymentMethod(DocTypePurchaseReceipt, "", nil); err != nil || got != "" {
		t.Fatalf("purchase receipt method = %q err = %v", got, err)
	}

	paid := retailPaidAmount(DocTypeRetailSale, ActionApprove, decOf("37.5"))
	if paid == nil || paid.String() != "37.5" {
		t.Fatalf("sale paid = %v", paid)
	}
	refund := retailPaidAmount(DocTypeRetailReturn, ActionApprove, decOf("12.5"))
	if refund == nil || refund.String() != "-12.5" {
		t.Fatalf("return paid = %v", refund)
	}
	reset := retailPaidAmount(DocTypeRetailSale, ActionUnapprove, decOf("37.5"))
	if reset == nil || !reset.IsZero() {
		t.Fatalf("unapprove paid = %v", reset)
	}
	if retailPaidAmount(DocTypePurchaseReceipt, ActionApprove, decOf("10")) != nil {
		t.Fatal("non-retail paid must be nil so finance is untouched")
	}
}

func TestValidateSourceQuantity(t *testing.T) {
	cases := []struct {
		ordered, fulfilled, requested string
		ok                            bool
	}{
		{"10", "0", "10", true},
		{"10", "4", "6", true},
		{"10", "4", "6.000001", false},
		{"10", "10", "0.000001", false},
		{"10", "0", "0", false},
	}
	for _, tc := range cases {
		err := ValidateSourceQuantity(decOf(tc.ordered), decOf(tc.fulfilled), decOf(tc.requested))
		if tc.ok && err != nil {
			t.Errorf("%+v: unexpected error %v", tc, err)
		}
		if !tc.ok && err == nil {
			t.Errorf("%+v: expected error", tc)
		}
		if !tc.ok && err != nil {
			if e, ok := apperr.As(err); !ok || e.Code != apperr.CodeValidation {
				t.Errorf("%+v: err = %v, want VALIDATION_FAILED", tc, err)
			}
		}
	}
	if !RemainingQuantity(decOf("10"), decOf("12")).IsZero() {
		t.Fatal("remaining must clamp to zero")
	}
}

func TestFulfillmentFor(t *testing.T) {
	lines := map[int64]SourceLine{
		1: {BaseQuantity: decOf("10"), Fulfilled: decOf("0")},
		2: {BaseQuantity: decOf("5"), Fulfilled: decOf("0")},
	}
	if got := FulfillmentFor(lines); got != FulfillmentNone {
		t.Fatalf("none = %s", got)
	}
	lines[1] = SourceLine{BaseQuantity: decOf("10"), Fulfilled: decOf("4")}
	if got := FulfillmentFor(lines); got != FulfillmentPartial {
		t.Fatalf("partial = %s", got)
	}
	lines[2] = SourceLine{BaseQuantity: decOf("5"), Fulfilled: decOf("5")}
	if got := FulfillmentFor(lines); got != FulfillmentPartial {
		t.Fatalf("still partial = %s", got)
	}
	lines[1] = SourceLine{BaseQuantity: decOf("10"), Fulfilled: decOf("10")}
	if got := FulfillmentFor(lines); got != FulfillmentComplete {
		t.Fatalf("complete = %s", got)
	}
	if got := FulfillmentFor(map[int64]SourceLine{}); got != FulfillmentNone {
		t.Fatalf("empty = %s", got)
	}
}

func TestDocSpecsAndPermissions(t *testing.T) {
	cases := []struct{ docType, prefix, resource, effect string }{
		{DocTypeSalesOrder, "XS", "sales.sales_order", EffectNone},
		{DocTypeSalesDelivery, "XSCK", "sales.sales_delivery", EffectOut},
		{DocTypeSalesReturn, "XSTH", "sales.sales_return", EffectIn},
		{DocTypePurchaseReturn, "CGTH", "purchasing.purchase_return", EffectOut},
		{DocTypeTransfer, "DB", "inventory.transfer", EffectBoth},
		{DocTypeStocktakeAdjust, "PDTZ", "inventory.stocktake", EffectBoth},
	}
	for _, tc := range cases {
		spec, ok := LookupSpec(tc.docType)
		if !ok {
			t.Fatalf("%s missing spec", tc.docType)
		}
		if spec.Prefix != tc.prefix || spec.Resource != tc.resource || spec.Effect != tc.effect {
			t.Errorf("%s spec = %#v", tc.docType, spec)
		}
		code, ok := PermissionFor(tc.docType, "approve")
		if !ok || code != tc.resource+".approve" {
			t.Errorf("%s approve permission = %q", tc.docType, code)
		}
	}
	if _, ok := PermissionFor("NOPE", "view"); ok {
		t.Fatal("unknown type returned permission")
	}
	if SourceAllowed(DocTypeSalesDelivery, DocTypeSalesOrder) != true {
		t.Fatal("sales order should feed delivery")
	}
	if SourceAllowed(DocTypeSalesDelivery, DocTypePurchaseReceipt) {
		t.Fatal("purchase receipt must not feed delivery")
	}
}

func TestValidateCounted(t *testing.T) {
	if err := ValidateCounted(decOf("0")); err != nil {
		t.Fatalf("zero count rejected: %v", err)
	}
	if err := ValidateCounted(decOf("1.5")); err != nil {
		t.Fatalf("positive count rejected: %v", err)
	}
	if err := ValidateCounted(decOf("-0.000001")); err == nil {
		t.Fatal("negative count accepted")
	}
}
