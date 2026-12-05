package printing

import (
	"strings"
	"testing"

	"stockforge/server/internal/modules/masterdata"
	"stockforge/server/internal/modules/purchasing"
)

func TestLabelSourceDocType(t *testing.T) {
	if got, ok := labelSourceDocType(DocTypeLabelSalesOrder); !ok || got != purchasing.DocTypeSalesOrder {
		t.Fatalf("unexpected sales order label source: %q %v", got, ok)
	}
	if got, ok := labelSourceDocType(DocTypeLabelSalesDelivery); !ok || got != purchasing.DocTypeSalesDelivery {
		t.Fatalf("unexpected sales label source: %q %v", got, ok)
	}
	if got, ok := labelSourceDocType(DocTypeLabelPurchaseReceipt); !ok || got != purchasing.DocTypePurchaseReceipt {
		t.Fatalf("unexpected purchase label source: %q %v", got, ok)
	}
	if _, ok := labelSourceDocType(DocTypeLabelProduct); ok {
		t.Fatal("product labels must not have a source document")
	}
}

func TestBuildinLabelModelsValidate(t *testing.T) {
	for _, docType := range []string{
		DocTypeLabelSalesOrder,
		DocTypeLabelSalesDelivery,
		DocTypeLabelPurchaseReceipt,
		DocTypeLabelProduct,
	} {
		found := false
		for _, builtin := range builtinTemplates() {
			if builtin.docType != docType {
				continue
			}
			found = true
			if err := builtin.model.Validate(); err != nil {
				t.Fatalf("%s builtin is invalid: %v", docType, err)
			}
			if builtin.model.Page.Size != "40X30" {
				t.Fatalf("%s builtin should default to 40X30, got %s", docType, builtin.model.Page.Size)
			}
		}
		if !found {
			t.Fatalf("missing builtin label template for %s", docType)
		}
	}
}

func TestRenderHTMLPagesForLabels(t *testing.T) {
	var model *TemplateModel
	for _, builtin := range builtinTemplates() {
		if builtin.docType == DocTypeLabelProduct {
			copy := builtin.model
			model = &copy
			break
		}
	}
	if model == nil {
		t.Fatal("missing product label builtin")
	}
	pages := []map[string]any{
		{"product": map[string]any{"name": "商品甲", "code": "A", "spec": "", "barcode": "6900000000001"}},
		{"product": map[string]any{"name": "商品乙", "code": "B", "spec": "", "barcode": "6900000000002"}},
	}
	out, err := RenderHTMLPages(model, pages)
	if err != nil {
		t.Fatalf("render pages: %v", err)
	}
	if strings.Count(out, "class=\"sf-root\"") != 2 {
		t.Fatalf("expected 2 label pages, got %d", strings.Count(out, "class=\"sf-root\""))
	}
	if !strings.Contains(out, "break-before: page") {
		t.Fatal("expected a page break between labels")
	}
	if !strings.Contains(out, "商品甲") || !strings.Contains(out, "商品乙") {
		t.Fatal("expected both products in the rendered HTML")
	}
}

func TestLabelProductMap(t *testing.T) {
	spec := " 500ml "
	model := " X1 "
	brand := " 品牌 "
	barcode := " 6900000000001 "
	product := &masterdata.ProductDTO{
		ID:             "42",
		Code:           "P-001",
		Name:           "测试商品",
		Spec:           &spec,
		Model:          &model,
		Brand:          &brand,
		BarcodeDefault: &barcode,
		BaseUnitName:   "瓶",
	}
	data := labelProductMap(product)
	if data["code"] != "P-001" || data["name"] != "测试商品" {
		t.Fatalf("unexpected product map: %#v", data)
	}
	if data["spec"] != "500ml" || data["model"] != "X1" || data["brand"] != "品牌" {
		t.Fatalf("expected trimmed fields: %#v", data)
	}
	if data["barcode"] != "6900000000001" {
		t.Fatalf("expected barcode_default, got %#v", data["barcode"])
	}
}

func TestParseLabelProductIDs(t *testing.T) {
	ids, err := parseLabelProductIDs([]string{"1", " 2 ", "2", "3"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(ids) != 4 {
		t.Fatalf("expected repeated ids preserved for label quantities, got %v", ids)
	}
	if _, err := parseLabelProductIDs([]string{"x"}); err == nil {
		t.Fatal("expected an error for a non-numeric id")
	}
	if _, err := parseLabelProductIDs([]string{"0"}); err == nil {
		t.Fatal("expected an error for a non-positive id")
	}
}

func TestLabelFileName(t *testing.T) {
	doc := &purchasing.DocumentDTO{
		DocumentSummaryDTO: purchasing.DocumentSummaryDTO{DocNo: "XSCK-202612-00001"},
	}
	name := labelFileName(DocTypeLabelSalesDelivery, doc, nil)
	if !strings.HasPrefix(name, "label_sales_delivery-XSCK-202612-00001") || !strings.HasSuffix(name, ".pdf") {
		t.Fatalf("unexpected file name: %s", name)
	}
}
