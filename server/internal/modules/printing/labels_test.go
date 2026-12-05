package printing

import (
	"strings"
	"testing"

	"stockforge/server/internal/modules/masterdata"
)

func TestBuildLabelHTML(t *testing.T) {
	htmlDoc := buildLabelHTML([]labelProduct{
		{Code: "P-001", Name: "测试<商品>", Spec: "500ml", Unit: "瓶", Barcode: "6901234567890", DocLabel: "出库 XSCK001"},
	}, 2)

	if !strings.Contains(htmlDoc, "size: 40mm 30mm") {
		t.Fatal("label HTML must declare a 40×30 mm page")
	}
	if got := strings.Count(htmlDoc, "class=\"label\""); got != 2 {
		t.Fatalf("expected 2 label pages, got %d", got)
	}
	if strings.Contains(htmlDoc, "测试<商品>") {
		t.Fatal("product name must be HTML-escaped")
	}
	if !strings.Contains(htmlDoc, "测试&lt;商品&gt;") {
		t.Fatal("escaped product name missing")
	}
	if !strings.Contains(htmlDoc, "data:image/png;base64,") {
		t.Fatal("expected an embedded barcode image")
	}
	if !strings.Contains(htmlDoc, "出库 XSCK001") {
		t.Fatal("expected the document footer")
	}
}

func TestBuildLabelHTMLWithoutBarcode(t *testing.T) {
	htmlDoc := buildLabelHTML([]labelProduct{{Code: "P-002", Name: "无条码"}}, 1)
	if strings.Contains(htmlDoc, "class=\"barcode\"") {
		t.Fatal("barcode markup should be omitted when the product has no barcode")
	}
}

func TestParseLabelIDs(t *testing.T) {
	ids, err := parseLabelIDs([]string{"1", " 2 ", "2", "3"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(ids) != 3 {
		t.Fatalf("expected duplicates removed, got %v", ids)
	}
	if _, err := parseLabelIDs([]string{"x"}); err == nil {
		t.Fatal("expected an error for a non-numeric id")
	}
	if _, err := parseLabelIDs([]string{"0"}); err == nil {
		t.Fatal("expected an error for a non-positive id")
	}
}

func TestToLabelProductPrefersBarcodeDefault(t *testing.T) {
	spec := " 500ml "
	barcode := " 6900000000001 "
	dto := &masterdata.ProductDTO{
		Code:           " P-003 ",
		Name:           " 商品 ",
		Spec:           &spec,
		BarcodeDefault: &barcode,
		BaseUnitName:   " 瓶 ",
	}
	product := toLabelProduct(dto, "入库 CGRK001")
	if product.Barcode != "6900000000001" {
		t.Fatalf("expected trimmed barcode_default, got %q", product.Barcode)
	}
	if product.Spec != "500ml" {
		t.Fatalf("expected trimmed spec, got %q", product.Spec)
	}
	if product.Code != "P-003" || product.Name != "商品" || product.Unit != "瓶" {
		t.Fatalf("unexpected label product: %+v", product)
	}
}
