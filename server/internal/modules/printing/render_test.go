package printing

import (
	"strings"
	"testing"
	"time"

	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/modules/masterdata"
	"stockforge/server/internal/modules/purchasing"
)

func baseModel(blocks ...Block) TemplateModel {
	return TemplateModel{
		SchemaVersion: SchemaVersion,
		Page: PageSpec{
			Size: "A4", Orientation: "PORTRAIT",
			Margin: Margin{Top: 18, Right: 15, Bottom: 18, Left: 15},
		},
		Theme: ThemeSpec{
			FontFamily: `"Noto Sans CJK SC", sans-serif`,
			FontSize:   10.5, LineHeight: 1.5, Color: "#1f2328", AccentColor: "#1a5fb4",
		},
		Blocks: blocks,
	}
}

func TestRenderEscapesLiteralAndVariableHTML(t *testing.T) {
	model := baseModel(Block{
		Type:    BlockText,
		Content: `<script>alert(1)</script> {{partner.name}}`,
	})
	out, err := RenderHTML(&model, map[string]any{
		"partner": map[string]any{"name": `<b>Alice</b>`},
	})
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if strings.Contains(out, "<script>") {
		t.Fatalf("literal script tag was not escaped:\n%s", out)
	}
	if strings.Contains(out, "<b>Alice</b>") {
		t.Fatalf("variable HTML was not escaped:\n%s", out)
	}
	if !strings.Contains(out, "&lt;script&gt;") || !strings.Contains(out, "&lt;b&gt;Alice&lt;/b&gt;") {
		t.Fatalf("expected escaped text, got:\n%s", out)
	}
}

func TestRenderRejectsMissingVariable(t *testing.T) {
	model := baseModel(Block{Type: BlockText, Content: "电话：{{partner.phone}}"})
	if _, err := RenderHTML(&model, map[string]any{"partner": map[string]any{}}); err == nil {
		t.Fatal("missing variable was accepted")
	} else if !strings.Contains(err.Error(), "missing") {
		t.Fatalf("unexpected error: %v", err)
	}
	// A known variable with a default filter is allowed to be absent.
	model = baseModel(Block{Type: BlockText, Content: "电话：{{partner.phone | default(\"-\")}}"})
	out, err := RenderHTML(&model, map[string]any{"partner": map[string]any{}})
	if err != nil {
		t.Fatalf("default filter render: %v", err)
	}
	if !strings.Contains(out, "电话：-") {
		t.Fatalf("default filter output = %s", out)
	}
}

func TestModelValidation(t *testing.T) {
	tests := []struct {
		name  string
		model TemplateModel
		want  string
	}{
		{
			name: "schema",
			model: func() TemplateModel {
				m := baseModel(Block{Type: BlockText, Content: "x"})
				m.SchemaVersion = 2
				return m
			}(),
			want: "schema_version",
		},
		{
			name:  "unknown block",
			model: baseModel(Block{Type: "iframe"}),
			want:  "unsupported block type",
		},
		{
			name:  "unknown variable",
			model: baseModel(Block{Type: BlockText, Content: "{{partner.nope}}"}),
			want:  "unknown template variable",
		},
		{
			name:  "unknown filter",
			model: baseModel(Block{Type: BlockText, Content: "{{document.no | raw}}"}),
			want:  "unknown template filter",
		},
		{
			name:  "arbitrary image path",
			model: baseModel(Block{Type: BlockImage, Source: "/etc/passwd"}),
			want:  "image source",
		},
		{
			name: "unknown table field",
			model: baseModel(Block{
				Type: BlockTable, Source: "document.lines",
				Columns: []Column{{Field: "cost_price", Title: "成本"}},
			}),
			want: "unknown table field",
		},
		{
			name: "bad page size",
			model: func() TemplateModel {
				m := baseModel(Block{Type: BlockText, Content: "x"})
				m.Page.Size = "A9"
				return m
			}(),
			want: "page.size",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.model.Validate()
			if err == nil {
				t.Fatalf("expected validation error containing %q", tt.want)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want substring %q", err, tt.want)
			}
		})
	}
}

func TestReceiptPageSizesValidateAndNormalize(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  string
	}{
		{"58MM", "58MM"},
		{"80mm", "80MM"},
		{" 58mm ", "58MM"},
	} {
		model := baseModel(Block{Type: BlockText, Content: "x"})
		model.Page.Size = tc.input
		if err := model.Validate(); err != nil {
			t.Fatalf("size %q rejected: %v", tc.input, err)
		}
		if model.Page.Size != tc.want {
			t.Fatalf("size %q normalized to %q, want %q", tc.input, model.Page.Size, tc.want)
		}
	}

	for _, bad := range []string{"58", "80", "58mmx", "100MM"} {
		model := baseModel(Block{Type: BlockText, Content: "x"})
		model.Page.Size = bad
		if err := model.Validate(); err == nil {
			t.Fatalf("invalid size %q was accepted", bad)
		} else if !strings.Contains(err.Error(), "page.size") {
			t.Fatalf("size %q error = %v, want page.size", bad, err)
		}
	}
}

func TestReceiptPageCSSUsesFixedLongHeight(t *testing.T) {
	// Chromium rejects `size: 58mm auto` and falls back to Letter, so the
	// renderer must emit a fixed long height.
	for _, tc := range []struct {
		size string
		css  string
	}{
		{"58mm", "@page { size: 58mm 297mm;"},
		{"80MM", "@page { size: 80mm 297mm;"},
	} {
		model := baseModel(Block{Type: BlockText, Content: "x"})
		model.Page.Size = tc.size
		out, err := RenderHTML(&model, nil)
		if err != nil {
			t.Fatalf("render %s: %v", tc.size, err)
		}
		if !strings.Contains(out, tc.css) {
			t.Fatalf("size %s CSS missing %q:\n%s", tc.size, tc.css, out)
		}
		if strings.Contains(out, "size: 58mm portrait") || strings.Contains(out, "size: 80mm portrait") {
			t.Fatalf("size %s must not emit an orientation keyword", tc.size)
		}
	}

	model := baseModel(Block{Type: BlockText, Content: "x"})
	model.Page.Size = "58MM"
	model.Page.Orientation = "LANDSCAPE"
	out, err := RenderHTML(&model, nil)
	if err != nil {
		t.Fatalf("render landscape receipt: %v", err)
	}
	if !strings.Contains(out, "@page { size: 297mm 58mm;") {
		t.Fatalf("landscape receipt CSS missing swapped size:\n%s", out)
	}
}

func TestRetailBuiltinTemplatesValidateAndRender(t *testing.T) {
	company := CompanyProfile{Name: "测试零售有限公司", Address: "测试市", Phone: "010-00000000", TaxNo: "TAX-1"}
	now := time.Date(2026, 11, 28, 10, 30, 0, 0, time.UTC)
	cases := []struct {
		code    string
		docType string
		title   string
	}{
		{BuiltinRetailSaleCode, DocTypeRetailSale, "零售小票"},
		{BuiltinRetailReturnCode, DocTypeRetailReturn, "零售退货小票"},
	}
	found := 0
	for _, builtin := range builtinTemplates() {
		for _, tc := range cases {
			if builtin.code != tc.code {
				continue
			}
			found++
			model := builtin.model
			if model.Page.Size != "58MM" {
				t.Fatalf("%s page size = %q, want 58MM", tc.code, model.Page.Size)
			}
			if err := model.Validate(); err != nil {
				t.Fatalf("%s does not validate: %v", tc.code, err)
			}
			out, err := RenderHTML(&model, SampleData(company, nil, "收银员", tc.docType, now))
			if err != nil {
				t.Fatalf("%s render: %v", tc.code, err)
			}
			if !strings.Contains(out, "<title>"+tc.title) {
				t.Fatalf("%s HTML title does not contain %q:\n%s", tc.code, tc.title, out)
			}
			if !strings.Contains(out, "金属书签") {
				t.Fatalf("%s did not render sample lines", tc.code)
			}
			if !strings.Contains(out, "￥156.00") {
				t.Fatalf("%s did not render the total", tc.code)
			}
			if strings.Contains(out, "10.000000") {
				t.Fatalf("%s rendered an unformatted quantity:\n%s", tc.code, out)
			}
			if !strings.Contains(out, "数量合计：12") {
				t.Fatalf("%s did not render the compact total quantity", tc.code)
			}
			if strings.Contains(out, "{{") {
				t.Fatalf("%s left an unrendered expression:\n%s", tc.code, out)
			}
		}
	}
	if found != len(cases) {
		t.Fatalf("found %d retail built-ins, want %d", found, len(cases))
	}
}

func TestRetailDocTypesSupported(t *testing.T) {
	for _, docType := range []string{DocTypeRetailSale, DocTypeRetailReturn, "retail_sale", " RETAIL_RETURN "} {
		if !supportedDocType(docType) {
			t.Fatalf("supportedDocType(%q) = false, want true", docType)
		}
	}
	if supportedDocType("RETAIL_UNKNOWN") {
		t.Fatal("unsupported retail doc type was accepted")
	}
	if got := docTypeName(DocTypeRetailSale); got != "零售小票" {
		t.Fatalf("docTypeName(RETAIL_SALE) = %q", got)
	}
	if got := docTypeName(DocTypeRetailReturn); got != "零售退货小票" {
		t.Fatalf("docTypeName(RETAIL_RETURN) = %q", got)
	}
}

func TestBuiltinTemplatesValidateAndRender(t *testing.T) {
	company := CompanyProfile{Name: "测试制造有限公司", Address: "测试市", Phone: "010-00000000", TaxNo: "TAX-1"}
	data := SampleData(company, nil, "张三", purchasing.DocTypeSalesDelivery, time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC))
	for _, builtin := range builtinTemplates() {
		model := builtin.model
		if err := model.Validate(); err != nil {
			t.Fatalf("%s does not validate: %v", builtin.code, err)
		}
		sample := data
		if builtin.docType == purchasing.DocTypePurchaseReceipt {
			sample = SampleData(company, nil, "张三", builtin.docType, time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC))
		}
		if builtin.docType == DocTypeReceipt || builtin.docType == DocTypePayment {
			sample = PaymentSampleData(company, nil, "张三", builtin.docType, time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC))
		}
		if IsLabelDocType(builtin.docType) {
			sample = make(map[string]any, len(data)+1)
			for key, value := range data {
				sample[key] = value
			}
			sample["product"] = map[string]any{
				"name": "金属书签", "code": "P-001", "spec": "金色", "barcode": "6900000000001",
			}
		}
		out, err := RenderHTML(&model, sample)
		if err != nil {
			t.Fatalf("%s render: %v", builtin.code, err)
		}
		if builtin.docType == DocTypeReceipt || builtin.docType == DocTypePayment {
			if !strings.Contains(out, "SAMPLE-BILL-1") {
				t.Fatalf("%s did not render sample allocations", builtin.code)
			}
			continue
		}
		if !strings.Contains(out, "金属书签") {
			t.Fatalf("%s did not render sample lines", builtin.code)
		}
	}
}

func warehouseCaps() *authx.Capabilities {
	return &authx.Capabilities{
		UserID: 2, TenantID: 1, DisplayName: "仓库管理员",
		Permissions: []string{
			"printing.template.view", "printing.print.execute",
			"sales.sales_delivery.view",
		},
		FieldPolicies: map[string]map[string]string{
			"sales.sales_delivery": {
				"unit_price":   "MASKED",
				"amount":       "MASKED",
				"total_amount": "MASKED",
				"debt_amount":  "MASKED",
			},
		},
	}
}

func maskingDocData(t *testing.T) map[string]any {
	t.Helper()
	doc := &purchasing.DocumentDTO{
		DocumentSummaryDTO: purchasing.DocumentSummaryDTO{
			ID: "10", DocNo: "XSCK-202611-00001", DocType: purchasing.DocTypeSalesDelivery,
			DocDate: "2026-11-28", Status: purchasing.StatusApproved,
			TotalQty: "10.000000", TotalAmount: "150.0000", DebtAmount: "150.0000",
			Partner:   &purchasing.PartnerRef{ID: "20", Name: "示例客户"},
			Warehouse: &purchasing.WarehouseRef{ID: "1", Name: "主仓"},
		},
		Lines: []purchasing.LineDTO{{
			LineNo: 1, ProductCode: "FIN-001", ProductName: "金属书签", UnitName: "片",
			Quantity: "10.000000", UnitPrice: "15.000000", Amount: "150.0000",
			FulfilledQuantity: "0.000000", ReturnedQuantity: "0.000000",
		}},
	}
	partner := &masterdata.PartnerDTO{Name: "示例客户", Code: "CUS-1", PartnerType: masterdata.PartnerCustomer}
	return buildPrintData(CompanyProfile{Name: "测试公司"}, nil, partner, doc, "仓库管理员",
		PageInfo{Current: 1, Total: 1}, time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC))
}

func TestMaskingRemovesPricesFromHTML(t *testing.T) {
	model := baseModel(
		Block{Type: BlockText, Content: "合计：{{document.total_amount | money}}"},
		Block{Type: BlockText, Content: "大写：{{document.total_amount | amount_cn}}"},
		Block{
			Type: BlockTable, Source: "document.lines",
			Columns: []Column{
				{Field: "product_name", Title: "商品"},
				{Field: "unit_price", Title: "单价", Format: "money"},
				{Field: "amount", Title: "金额", Format: "money"},
			},
		},
	)
	admin := &authx.Capabilities{UserID: 1, TenantID: 1}
	adminData := maskingDocData(t)
	outAdmin, err := RenderHTML(&model, adminData)
	if err != nil {
		t.Fatalf("admin render: %v", err)
	}
	if !strings.Contains(outAdmin, "150.00") || !strings.Contains(outAdmin, "15.00") {
		t.Fatalf("admin output should contain prices:\n%s", outAdmin)
	}

	caps := warehouseCaps()
	whData := maskingDocData(t)
	ApplyMasking(whData, caps, "sales.sales_delivery")
	outWh, err := RenderHTML(&model, whData)
	if err != nil {
		t.Fatalf("warehouse render: %v", err)
	}
	for _, leak := range []string{"150.00", "15.00", "150.0000", "15.000000", "壹佰伍拾元"} {
		if strings.Contains(outWh, leak) {
			t.Fatalf("warehouse output leaked %q:\n%s", leak, outWh)
		}
	}
	if !strings.Contains(outWh, MaskedText) {
		t.Fatalf("warehouse output should show the mask:\n%s", outWh)
	}
	if MaskingFingerprint(caps, "sales.sales_delivery") == MaskingFingerprint(admin, "sales.sales_delivery") {
		t.Fatal("masking fingerprint must differ between admin and warehouse")
	}
}

func TestApplyMaskingSetsSentinels(t *testing.T) {
	data := maskingDocData(t)
	ApplyMasking(data, warehouseCaps(), "sales.sales_delivery")
	doc := data["document"].(map[string]any)
	if !isMasked(doc["total_amount"]) || !isMasked(doc["debt_amount"]) {
		t.Fatalf("document amounts not masked: %#v", doc)
	}
	lines := doc["lines"].([]map[string]any)
	if !isMasked(lines[0]["unit_price"]) || !isMasked(lines[0]["amount"]) {
		t.Fatalf("line amounts not masked: %#v", lines[0])
	}
	if isMasked(lines[0]["product_name"]) { // product name is not sensitive
		t.Fatal("product_name must not be masked")
	}
}

func TestTableRenderFormatsAndEscapes(t *testing.T) {
	model := baseModel(Block{
		Type: BlockTable, Source: "document.lines", HeaderRepeat: true,
		Columns: []Column{
			{Field: "product_name", Title: "商品"},
			{Field: "quantity", Title: "数量", Align: "right"},
			{Field: "amount", Title: "金额", Align: "right", Format: "money"},
		},
	})
	data := map[string]any{
		"document": map[string]any{
			"lines": []map[string]any{{
				"product_name": `<b>书签</b>`,
				"quantity":     "2.000000",
				"amount":       "31.5000",
			}},
		},
	}
	out, err := RenderHTML(&model, data)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if strings.Contains(out, "<b>书签</b>") {
		t.Fatalf("table cell was not escaped:\n%s", out)
	}
	if !strings.Contains(out, "31.50") {
		t.Fatalf("money format missing:\n%s", out)
	}
}
