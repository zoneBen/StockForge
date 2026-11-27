package finance

import (
	"testing"
	"time"

	"stockforge/server/internal/core/apperr"
)

func TestEnsureAction(t *testing.T) {
	tests := []struct {
		current string
		action  string
		want    string
		wantErr bool
	}{
		{StatusDraft, ActionSubmit, StatusDraft, false},
		{StatusDraft, ActionApprove, StatusApproved, false},
		{StatusApproved, ActionUnapprove, StatusDraft, false},
		{StatusApproved, ActionVoid, StatusVoid, false},
		{StatusDraft, ActionVoid, StatusVoid, false},
		{StatusApproved, ActionApprove, "", true},
		{StatusVoid, ActionVoid, "", true},
		{StatusVoid, ActionUnapprove, "", true},
		{StatusDraft, ActionUnapprove, "", true},
		{"", ActionApprove, "", true},
	}
	for _, tt := range tests {
		got, err := EnsureAction(tt.current, tt.action)
		if tt.wantErr {
			if err == nil {
				t.Errorf("%s/%s should fail", tt.current, tt.action)
				continue
			}
			e, ok := apperr.As(err)
			if !ok || e.Code != apperr.CodeInvalidState || e.GetStatus() != 409 {
				t.Errorf("%s/%s error = %#v, want INVALID_STATE 409", tt.current, tt.action, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s/%s: %v", tt.current, tt.action, err)
			continue
		}
		if got != tt.want {
			t.Errorf("%s/%s = %s, want %s", tt.current, tt.action, got, tt.want)
		}
	}
}

func TestNormalizePaymentInput(t *testing.T) {
	docDate := mustDate(t, "2026-11-28")
	receipt := PaymentInput{
		PaymentType: "receipt", PartnerID: 7, AccountID: 1,
		Amount: decOf("60"), DocDate: docDate,
		Allocations: []AllocationInput{{BillID: 9, Amount: decOf("40")}},
	}
	out, err := normalizePaymentInput(receipt)
	if err != nil {
		t.Fatalf("receipt rejected: %v", err)
	}
	if out.PaymentType != TypeReceipt || !out.Amount.Equal(decOf("60")) {
		t.Fatalf("normalized = %#v", out)
	}

	transfer := PaymentInput{
		PaymentType: "transfer_fund", AccountID: 1, TargetAccountID: 2,
		Amount: decOf("10"), DocDate: docDate,
	}
	if _, err := normalizePaymentInput(transfer); err != nil {
		t.Fatalf("transfer rejected: %v", err)
	}

	cases := []struct {
		name string
		in   PaymentInput
	}{
		{"unknown type", PaymentInput{PaymentType: "CHEQUE", AccountID: 1, Amount: decOf("1"), DocDate: docDate}},
		{"receipt missing partner", PaymentInput{PaymentType: TypeReceipt, AccountID: 1, Amount: decOf("1"), DocDate: docDate}},
		{"receipt with target", PaymentInput{PaymentType: TypeReceipt, PartnerID: 1, AccountID: 1, TargetAccountID: 2, Amount: decOf("1"), DocDate: docDate}},
		{"transfer with partner", PaymentInput{PaymentType: TypeTransfer, PartnerID: 1, AccountID: 1, TargetAccountID: 2, Amount: decOf("1"), DocDate: docDate}},
		{"transfer same account", PaymentInput{PaymentType: TypeTransfer, AccountID: 1, TargetAccountID: 1, Amount: decOf("1"), DocDate: docDate}},
		{"transfer allocations", PaymentInput{PaymentType: TypeTransfer, AccountID: 1, TargetAccountID: 2, Amount: decOf("1"), DocDate: docDate, Allocations: []AllocationInput{{BillID: 1, Amount: decOf("1")}}}},
		{"zero amount", PaymentInput{PaymentType: TypeReceipt, PartnerID: 1, AccountID: 1, Amount: decOf("0"), DocDate: docDate}},
		{"missing date", PaymentInput{PaymentType: TypeReceipt, PartnerID: 1, AccountID: 1, Amount: decOf("1")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := normalizePaymentInput(tc.in); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func mustDate(t *testing.T, raw string) time.Time {
	t.Helper()
	parsed, err := parseDate(raw)
	if err != nil {
		t.Fatalf("parse date: %v", err)
	}
	return parsed
}
