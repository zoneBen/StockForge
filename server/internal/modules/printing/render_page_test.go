package printing

import (
	"bytes"
	"context"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	pdfmodel "github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

func TestPageNumberUsesMarginBox(t *testing.T) {
	model := businessModel("测试")
	html, err := RenderHTML(&model, SampleData(CompanyProfile{Name: "测试"}, nil, "制单人",
		"OTHER_IN", time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)))
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if !strings.Contains(html, "@bottom-center") || !strings.Contains(html, "counter(page)") {
		t.Fatalf("page counter margin box missing")
	}
	if strings.Contains(html, "sf-page-number") {
		t.Fatalf("legacy fixed page number should not be rendered")
	}
}

func TestPageNumberCSSConvertsCounters(t *testing.T) {
	got := pageNumberCSS("第 {{page.current}} 页 / 共 {{page.total}} 页")
	if !strings.Contains(got, `counter(page)`) || !strings.Contains(got, `counter(pages)`) {
		t.Fatalf("counters missing: %s", got)
	}
}

func TestFourLineOrderDoesNotCreateBlankPage(t *testing.T) {
	browser := os.Getenv("STOCKFORGE_TEST_BROWSER")
	if browser == "" {
		t.Skip("STOCKFORGE_TEST_BROWSER is not set")
	}
	renderer := NewChromeRenderer(RendererConfig{
		BrowserPath: browser, CacheDir: t.TempDir(), Timeout: 60 * time.Second, Enabled: true,
	}, nil)
	if !renderer.Available() {
		t.Skip("configured browser is unavailable")
	}
	model := businessModel("销售订单")
	terms := &Terms{Code: TermsSalesCode, Name: "销售标准条款", Content: string(builtinTermsList()[0].Content)}
	data := SampleData(CompanyProfile{Name: "测试制造有限公司"}, terms, "制单人",
		"OTHER_IN", time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC))
	doc := data["document"].(map[string]any)
	lines := doc["lines"].([]map[string]any)
	base := lines[0]
	for i := 0; i < 2; i++ {
		copyLine := map[string]any{}
		for k, v := range base {
			copyLine[k] = v
		}
		copyLine["line_no"] = len(lines) + 1
		lines = append(lines, copyLine)
	}
	doc["lines"] = lines
	html, err := RenderHTML(&model, data)
	if err != nil {
		t.Fatalf("render html: %v", err)
	}
	if out := os.Getenv("STOCKFORGE_TEST_HTML_OUT"); out != "" {
		_ = os.WriteFile(out, []byte(html), 0o644)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	result, err := renderer.Render(ctx, "blank-page-regression", html)
	if err != nil {
		t.Fatalf("render pdf: %v", err)
	}
	if out := os.Getenv("STOCKFORGE_TEST_PDF_OUT"); out != "" {
		_ = os.WriteFile(out, result.Data, 0o644)
	}
	pages, err := pdfPageCount(result.Data)
	if err != nil {
		t.Fatalf("page count: %v", err)
	}
	if pages != 1 {
		t.Fatalf("4-line order rendered %d pages, want 1", pages)
	}
}

func TestFormPaperSizesUseExactMillimetreCSS(t *testing.T) {
	cases := []struct {
		size string
		css  string
	}{
		{"241X279", "@page { size: 241mm 279.4mm;"},
		{"241X140", "@page { size: 241mm 140mm;"},
		{"241X93", "@page { size: 241mm 93mm;"},
		{"381X279", "@page { size: 381mm 279.4mm;"},
		{"381X140", "@page { size: 381mm 140mm;"},
		{"381X93", "@page { size: 381mm 93mm;"},
	}
	for _, tc := range cases {
		model := baseModel(Block{Type: BlockText, Content: "x"})
		model.Page.Size = tc.size
		out, err := RenderHTML(&model, nil)
		if err != nil {
			t.Fatalf("render %s: %v", tc.size, err)
		}
		if !strings.Contains(out, tc.css) {
			t.Fatalf("size %s CSS missing %q:\n%s", tc.size, tc.css, out)
		}
	}
}

func TestFormPaperIgnoresLandscape(t *testing.T) {
	// A fan-fold form is fed along its fixed width; rendering it sideways would
	// no longer match the paper loaded in the printer.
	model := baseModel(Block{Type: BlockText, Content: "x"})
	model.Page.Size = "241X140"
	model.Page.Orientation = "LANDSCAPE"
	out, err := RenderHTML(&model, nil)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if !strings.Contains(out, "@page { size: 241mm 140mm;") {
		t.Fatalf("form paper rotated in landscape:\n%s", out)
	}
}

func TestDotMatrixCSSDisablesFillsAndEnlargesText(t *testing.T) {
	model := baseModel(Block{
		Type:    BlockText,
		Content: "x",
		Style:   &TextStyle{FontSize: 7, Color: "#777777"},
	})
	model.Page.PrinterType = PrinterTypeDotMatrix
	out, err := RenderHTML(&model, nil)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	for _, want := range []string{
		"background: transparent !important",
		"border: 0.75pt solid #000000",
		"color: #000000 !important",
		"font-size:12pt",
		"font-size: 12pt",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("dot-matrix CSS missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "color:#777777") {
		t.Fatalf("dot-matrix output kept a grey text colour:\n%s", out)
	}
	if strings.Contains(out, "background: #f2f4f7") {
		t.Fatalf("dot-matrix output kept the table header fill:\n%s", out)
	}
}

func TestDotMatrixDropsWatermark(t *testing.T) {
	model := baseModel(
		Block{Type: BlockWatermark, Text: "机密"},
		Block{Type: BlockText, Content: "x"},
	)
	model.Page.PrinterType = PrinterTypeDotMatrix
	out, err := RenderHTML(&model, nil)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if strings.Contains(out, "sf-watermark") {
		t.Fatalf("dot-matrix output kept a watermark:\n%s", out)
	}
}

func TestStandardOutputKeepsTableFill(t *testing.T) {
	model := baseModel(Block{Type: BlockText, Content: "x"})
	out, err := RenderHTML(&model, nil)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if !strings.Contains(out, "background: #f2f4f7") {
		t.Fatalf("standard output lost the table header fill:\n%s", out)
	}
}

func TestPrinterTypeValidation(t *testing.T) {
	model := baseModel(Block{Type: BlockText, Content: "x"})
	model.Page.PrinterType = "dot_matrix"
	if err := model.Validate(); err != nil {
		t.Fatalf("lowercase printer type rejected: %v", err)
	}
	if model.Page.PrinterType != PrinterTypeDotMatrix {
		t.Fatalf("printer type = %q, want %q", model.Page.PrinterType, PrinterTypeDotMatrix)
	}

	bad := baseModel(Block{Type: BlockText, Content: "x"})
	bad.Page.PrinterType = "THERMAL"
	if err := bad.Validate(); err == nil {
		t.Fatalf("unknown printer type was accepted")
	}
}

func TestFormPaperPDFMatchesPaperSize(t *testing.T) {
	browser := os.Getenv("STOCKFORGE_TEST_BROWSER")
	if browser == "" {
		t.Skip("STOCKFORGE_TEST_BROWSER is not set")
	}
	renderer := NewChromeRenderer(RendererConfig{
		BrowserPath: browser, CacheDir: t.TempDir(), Timeout: 60 * time.Second, Enabled: true,
	}, nil)
	if !renderer.Available() {
		t.Skip("configured browser is unavailable")
	}
	model := baseModel(Block{Type: BlockText, Content: "针式打印测试"})
	model.Page.Size = "241X140"
	model.Page.Orientation = "PORTRAIT"
	model.Page.Margin = Margin{Top: 8, Right: 8, Bottom: 8, Left: 8}
	model.Page.PrinterType = PrinterTypeDotMatrix
	html, err := RenderHTML(&model, nil)
	if err != nil {
		t.Fatalf("render html: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	result, err := renderer.Render(ctx, "form-size-241x140", html)
	if err != nil {
		t.Fatalf("render pdf: %v", err)
	}
	dims, err := api.PageDims(bytes.NewReader(result.Data), pdfmodel.NewDefaultConfiguration())
	if err != nil || len(dims) == 0 {
		t.Skipf("pdfcpu page dimensions unavailable: %v", err)
	}
	wantWidth := 241.0 / 25.4 * 72.0
	wantHeight := 140.0 / 25.4 * 72.0
	if math.Abs(dims[0].Width-wantWidth) > 3 || math.Abs(dims[0].Height-wantHeight) > 3 {
		t.Fatalf("241x140 PDF page = %.2fx%.2fpt, want %.2fx%.2fpt",
			dims[0].Width, dims[0].Height, wantWidth, wantHeight)
	}
}

func TestSalesOrderDotMatrixPresets(t *testing.T) {
	cases := []struct {
		code string
		size string
		css  string
	}{
		{BuiltinSalesOrderDotCode, "241X140", "@page { size: 241mm 140mm;"},
		{BuiltinSalesOrderDotThirdCode, "241X93", "@page { size: 241mm 93mm;"},
	}
	now := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	company := CompanyProfile{Name: "测试制造有限公司"}
	found := 0
	for _, builtin := range builtinTemplates() {
		for _, tc := range cases {
			if builtin.code != tc.code {
				continue
			}
			found++
			if builtin.model.Page.Size != tc.size {
				t.Fatalf("%s page size = %q, want %q", tc.code, builtin.model.Page.Size, tc.size)
			}
			if !builtin.model.IsDotMatrix() {
				t.Fatalf("%s is not a dot-matrix template", tc.code)
			}
			if builtin.model.Page.PrintOffsetX != -15 {
				t.Fatalf("%s print_offset_x = %v, want -15", tc.code, builtin.model.Page.PrintOffsetX)
			}
			if err := builtin.model.Validate(); err != nil {
				t.Fatalf("%s does not validate: %v", tc.code, err)
			}
			out, err := RenderHTML(&builtin.model, SampleData(company, nil, "张三", builtin.docType, now))
			if err != nil {
				t.Fatalf("%s render: %v", tc.code, err)
			}
			if !strings.Contains(out, tc.css) {
				t.Fatalf("%s CSS missing %q:\n%s", tc.code, tc.css, out)
			}
			if !strings.Contains(out, "background: transparent !important") {
				t.Fatalf("%s did not disable the table fill", tc.code)
			}
			if strings.Contains(out, "background: #f2f4f7") {
				t.Fatalf("%s kept the grey table fill", tc.code)
			}
			if !strings.Contains(out, "金属书签") {
				t.Fatalf("%s did not render sample lines", tc.code)
			}
		}
	}
	if found != len(cases) {
		t.Fatalf("found %d dot-matrix sales presets, want %d", found, len(cases))
	}
}

func TestSalesOrderDotMatrixPresetsFitOneForm(t *testing.T) {
	browser := os.Getenv("STOCKFORGE_TEST_BROWSER")
	if browser == "" {
		t.Skip("STOCKFORGE_TEST_BROWSER is not set")
	}
	renderer := NewChromeRenderer(RendererConfig{
		BrowserPath: browser, CacheDir: t.TempDir(), Timeout: 60 * time.Second, Enabled: true,
	}, nil)
	if !renderer.Available() {
		t.Skip("configured browser is unavailable")
	}
	now := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	company := CompanyProfile{Name: "测试制造有限公司"}
	for _, code := range []string{BuiltinSalesOrderDotCode, BuiltinSalesOrderDotThirdCode} {
		var model *TemplateModel
		for i := range builtinTemplates() {
			if builtinTemplates()[i].code == code {
				candidate := builtinTemplates()[i].model
				model = &candidate
				break
			}
		}
		if model == nil {
			t.Fatalf("%s built-in template is missing", code)
		}
		html, err := RenderHTML(model, SampleData(company, nil, "张三", "SALES_ORDER", now))
		if err != nil {
			t.Fatalf("%s render html: %v", code, err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		result, err := renderer.Render(ctx, "preset-"+code, html)
		cancel()
		if err != nil {
			t.Fatalf("%s render pdf: %v", code, err)
		}
		pages, err := pdfPageCount(result.Data)
		if err != nil {
			t.Fatalf("%s page count: %v", code, err)
		}
		if pages != 1 {
			t.Fatalf("%s rendered %d pages, want 1 for the two-line sample", code, pages)
		}
	}
}

func TestPrintTransformCSS(t *testing.T) {
	model := baseModel(Block{Type: BlockText, Content: "x"})
	model.Page.PrintScale = 0.95
	model.Page.PrintOffsetX = -15
	model.Page.PrintOffsetY = 3
	out, err := RenderHTML(&model, nil)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	want := "transform: translate(-15mm, 3mm) scale(0.95); transform-origin: top left;"
	if !strings.Contains(out, want) {
		t.Fatalf("print transform missing %q:\n%s", want, out)
	}
}

func TestPrintTransformDefaultsAndValidation(t *testing.T) {
	model := baseModel(Block{Type: BlockText, Content: "x"})
	out, err := RenderHTML(&model, nil)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if strings.Contains(out, "scale(") {
		t.Fatalf("default transform should be omitted:\n%s", out)
	}

	model.Page.PrintScale = 0.4
	if err := model.Validate(); err == nil || !strings.Contains(err.Error(), "print_scale") {
		t.Fatalf("scale validation = %v", err)
	}
	model.Page.PrintScale = 1
	model.Page.PrintOffsetX = 201
	if err := model.Validate(); err == nil || !strings.Contains(err.Error(), "print_offset_x") {
		t.Fatalf("offset validation = %v", err)
	}
}

func TestTransformPoint(t *testing.T) {
	page := PageSpec{
		Margin:       Margin{Top: 5, Left: 25},
		PrintScale:   0.9,
		PrintOffsetX: -15,
		PrintOffsetY: 2,
	}
	x, y := page.TransformPoint(25, 5)
	if x != 10 || y != 7 {
		t.Fatalf("origin transform = %v/%v, want 10/7", x, y)
	}
	x, y = page.TransformPoint(225, 145)
	if math.Abs(x-190) > 0.001 || math.Abs(y-133) > 0.001 {
		t.Fatalf("far point transform = %v/%v, want 190/133", x, y)
	}
}
