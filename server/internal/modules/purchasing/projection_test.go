package purchasing

import (
	"encoding/json"
	"testing"

	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/policy"
)

func TestPurchaseReceiptFieldProjection(t *testing.T) {
	dto := DocumentDTO{
		DocumentSummaryDTO: DocumentSummaryDTO{
			ID:             "1",
			DocNo:          "CG-202611-00001",
			DocType:        DocTypePurchaseReceipt,
			DocDate:        "2026-11-27",
			Status:         StatusSubmitted,
			Version:        0,
			TotalQty:       "10.000000",
			TotalAmount:    "100.0000",
			DiscountAmount: "0.0000",
			TaxAmount:      "0.0000",
			Remark:         "test",
			CreatedBy:      "1",
			UpdatedAt:      "2026-11-27T10:00:00Z",
			Partner:        &PartnerRef{ID: "2", Name: "供应商"},
			Warehouse:      &WarehouseRef{ID: "3", Name: "主仓"},
		},
		Lines: []LineDTO{
			{
				ID: "4", LineNo: 1, ProductID: "5", ProductCode: "P", ProductName: "商品",
				SKUID: "6", UnitID: "7", UnitName: "片",
				Quantity: "10.000000", BaseQuantity: "10.000000",
				UnitPrice: "10.000000", Amount: "100.0000",
			},
		},
	}
	caps := &authx.Capabilities{
		FieldPolicies: map[string]map[string]string{
			PolicyResource: {
				"unit_price":   policy.AccessMasked,
				"amount":       policy.AccessHidden,
				"total_amount": policy.AccessMasked,
				"gross_profit": policy.AccessHidden,
			},
		},
	}
	projected := policy.New().Project(PolicyResource, dto, caps)
	raw, err := json.Marshal(projected)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if body["doc_no"] != "CG-202611-00001" {
		t.Fatalf("embedded summary fields were not flattened: %#v", body["doc_no"])
	}
	if body["updated_at"] != "2026-11-27T10:00:00Z" {
		t.Fatalf("updated_at = %v", body["updated_at"])
	}
	total, ok := body["total_amount"]
	if !ok {
		t.Fatal("masked total_amount key should remain with a null value")
	}
	if total != nil {
		t.Fatalf("total_amount = %v, want null", total)
	}
	lines := body["lines"].([]any)
	line := lines[0].(map[string]any)
	price, ok := line["unit_price"]
	if !ok || price != nil {
		t.Fatalf("unit_price = %#v, want present null", price)
	}
	if _, exists := line["amount"]; exists {
		t.Fatal("hidden amount key must be removed")
	}
	if _, exists := body["gross_profit"]; exists {
		t.Fatal("hidden gross_profit key must be removed")
	}
	if line["product_name"] != "商品" {
		t.Fatalf("unmasked field lost: %#v", line["product_name"])
	}
}
