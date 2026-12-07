package finance

import (
	"encoding/json"
	"testing"

	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/policy"
)

func TestFinanceFieldProjection(t *testing.T) {
	caps := &authx.Capabilities{
		FieldPolicies: map[string]map[string]string{
			PolicyAccount: {
				"balance":        policy.AccessMasked,
				"initial_amount": policy.AccessMasked,
			},
			PolicyPayment: {
				"amount": policy.AccessMasked,
			},
			PolicyARAP: {
				"total_amount": policy.AccessMasked,
				"open_debt":    policy.AccessHidden,
			},
		},
	}
	proj := policy.New()

	account := toAccountDTO(Account{ID: 1, Name: "现金", AccountType: AccountCash, InitialAmount: decOf("10"), Balance: decOf("20"), Enabled: true})
	raw, _ := json.Marshal(proj.Project(PolicyAccount, account, caps))
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("unmarshal account: %v", err)
	}
	if body["balance"] != nil || body["initial_amount"] != nil {
		t.Fatalf("account amounts not masked: %#v", body)
	}
	if body["name"] != "现金" || body["account_type"] != AccountCash {
		t.Fatalf("account text fields lost: %#v", body)
	}

	payment := toPaymentDTO(Payment{
		ID: 2, DocNo: "SK-1", PaymentType: TypeReceipt, AccountID: 1, AccountName: "现金",
		Amount: decOf("60"), DocDate: mustDate(t, "2026-11-28"), Status: StatusDraft,
	}, nil, nil, nil)
	raw, _ = json.Marshal(proj.Project(PolicyPayment, payment, caps))
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("unmarshal payment: %v", err)
	}
	if body["amount"] != nil {
		t.Fatalf("payment amount not masked: %#v", body)
	}
	if body["doc_no"] != "SK-1" {
		t.Fatalf("payment doc_no lost: %#v", body)
	}

	bill := toBillDTO(Bill{
		ID: 3, DocNo: "XSCK-1", DocType: DocSalesDelivery,
		DocDate: mustDate(t, "2026-11-28"), PartnerID: 9, PartnerName: "客户",
		TotalAmount: decOf("100"), PaidAmount: decOf("40"), DebtAmount: decOf("60"),
		OpenDebt: decOf("60"), Status: StatusApproved,
	})
	raw, _ = json.Marshal(proj.Project(PolicyARAP, bill, caps))
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("unmarshal bill: %v", err)
	}
	if body["total_amount"] != nil {
		t.Fatalf("bill total not masked: %#v", body)
	}
	if _, exists := body["open_debt"]; exists {
		t.Fatalf("bill open_debt should be hidden: %#v", body)
	}
	if body["doc_no"] != "XSCK-1" {
		t.Fatalf("bill doc_no lost: %#v", body)
	}
}
