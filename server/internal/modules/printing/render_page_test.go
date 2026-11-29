package printing

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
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
