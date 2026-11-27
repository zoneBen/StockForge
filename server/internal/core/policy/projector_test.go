package policy

import (
	"encoding/json"
	"testing"

	"stockforge/server/internal/core/authx"
)

type testSupplier struct {
	Name          string `json:"name"`
	PurchasePrice string `json:"purchase_price"`
}

type testLine struct {
	ProductName string `json:"product_name"`
	UnitPrice   string `json:"unit_price"`
	CostPrice   string `json:"cost_price"`
}

type testProduct struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	CostPrice   string        `json:"cost_price"`
	GrossProfit string        `json:"gross_profit,omitempty"`
	Internal    string        `json:"-"`
	Supplier    testSupplier  `json:"supplier"`
	Lines       []testLine    `json:"lines"`
	Optional    *testSupplier `json:"optional"`
}

func productCaps() *authx.Capabilities {
	return &authx.Capabilities{
		FieldPolicies: map[string]map[string]string{
			"masterdata.product": {
				"cost_price":     AccessHidden,
				"purchase_price": AccessMasked,
				"unit_price":     AccessMasked,
				"gross_profit":   AccessHidden,
			},
		},
	}
}

func TestProjectHidesAndMasks(t *testing.T) {
	p := New()
	payload := testProduct{
		ID:          "9007199254740993",
		Name:        "金属书签",
		CostPrice:   "12.3400",
		GrossProfit: "5.0000",
		Internal:    "secret",
		Supplier:    testSupplier{Name: "供应商A", PurchasePrice: "8.1000"},
		Lines: []testLine{
			{ProductName: "书签", UnitPrice: "20.0000", CostPrice: "12.3400"},
		},
	}

	out := p.Project("masterdata.product", payload, productCaps())
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("marshal projected payload: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal projected payload: %v", err)
	}

	if _, ok := got["cost_price"]; ok {
		t.Error("cost_price should be hidden")
	}
	if _, ok := got["gross_profit"]; ok {
		t.Error("gross_profit should be hidden")
	}
	if _, ok := got["Internal"]; ok {
		t.Error("json:\"-\" field should not be serialized")
	}
	if got["id"] != "9007199254740993" {
		t.Errorf("id must stay a string, got %v", got["id"])
	}

	supplier, ok := got["supplier"].(map[string]any)
	if !ok {
		t.Fatalf("supplier should be an object, got %T", got["supplier"])
	}
	if v, exists := supplier["purchase_price"]; !exists || v != nil {
		t.Errorf("nested purchase_price should be null, got %v (exists=%v)", v, exists)
	}
	if supplier["name"] != "供应商A" {
		t.Errorf("nested name changed: %v", supplier["name"])
	}

	lines, ok := got["lines"].([]any)
	if !ok || len(lines) != 1 {
		t.Fatalf("lines should be a one-element array, got %#v", got["lines"])
	}
	line := lines[0].(map[string]any)
	if v, exists := line["unit_price"]; !exists || v != nil {
		t.Errorf("array unit_price should be null, got %v (exists=%v)", v, exists)
	}
	if _, exists := line["cost_price"]; exists {
		t.Error("array cost_price should be hidden")
	}
	if line["product_name"] != "书签" {
		t.Errorf("array product_name changed: %v", line["product_name"])
	}
}

type testEmbeddedBase struct {
	TenantID  string `json:"tenant_id"`
	CostPrice string `json:"cost_price"`
}

type testEmbedded struct {
	testEmbeddedBase
	Name string `json:"name"`
}

func TestProjectFlattensAnonymousStruct(t *testing.T) {
	p := New()
	out := p.Project("masterdata.product", testEmbedded{
		testEmbeddedBase: testEmbeddedBase{TenantID: "1", CostPrice: "9.99"},
		Name:             "书签",
	}, productCaps())

	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got["tenant_id"] != "1" {
		t.Errorf("embedded tenant_id should be flattened, got %v", got["tenant_id"])
	}
	if _, exists := got["cost_price"]; exists {
		t.Error("embedded cost_price should be hidden")
	}
	if _, exists := got["testEmbeddedBase"]; exists {
		t.Error("anonymous struct must not appear as a nested object")
	}
}

func TestProjectNoPoliciesReturnsOriginal(t *testing.T) {
	p := New()
	payload := testProduct{ID: "1", CostPrice: "9.99"}
	out := p.Project("masterdata.product", payload, &authx.Capabilities{})
	if _, ok := out.(testProduct); !ok {
		t.Fatalf("expected original payload when no policies, got %T", out)
	}
}

func TestProjectNilAndPointers(t *testing.T) {
	p := New()
	if got := p.Project("x", nil, productCaps()); got != nil {
		t.Fatalf("nil payload should project to nil, got %v", got)
	}
	out := p.Project("masterdata.product", &testProduct{ID: "1", Optional: nil}, productCaps())
	raw, _ := json.Marshal(out)
	var got map[string]any
	_ = json.Unmarshal(raw, &got)
	if v, ok := got["optional"]; !ok || v != nil {
		t.Errorf("nil pointer should stay null, got %v", v)
	}
}
