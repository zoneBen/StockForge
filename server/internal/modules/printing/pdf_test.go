package printing

import (
	"bytes"
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

func TestMissingBrowserIsUnavailable(t *testing.T) {
	r := NewChromeRenderer(RendererConfig{
		BrowserPath: filepath.Join(t.TempDir(), "missing-chrome.exe"),
		CacheDir:    t.TempDir(),
		Timeout:     time.Second,
		Enabled:     true,
	}, nil)
	if r.Available() {
		t.Fatal("a missing explicit browser path must be unavailable")
	}
	if _, err := r.Render(context.Background(), "key", "<html></html>"); !errors.Is(err, ErrRendererUnavailable) {
		t.Fatalf("render error = %v, want ErrRendererUnavailable", err)
	}
}

func TestChromeRendererSmoke(t *testing.T) {
	if os.Getenv("STOCKFORGE_TEST_DSN") == "" {
		t.Skip("STOCKFORGE_TEST_DSN is not set")
	}
	r := NewChromeRenderer(RendererConfig{
		BrowserPath: os.Getenv("STOCKFORGE_PRINT_BROWSER_PATH"),
		CacheDir:    t.TempDir(),
		Timeout:     60 * time.Second,
		Enabled:     true,
	}, nil)
	if !r.Available() {
		t.Skip("Chrome/Edge is unavailable")
	}
	htmlDoc := `<!DOCTYPE html><html><head><meta charset="utf-8"><style>@page{size:A4;margin:15mm}body{font-family:"Microsoft YaHei"}</style></head><body><h1>打印渲染测试</h1><p>Hello PDF</p></body></html>`
	result, err := r.Render(context.Background(), "smoke", htmlDoc)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if !bytes.HasPrefix(result.Data, []byte("%PDF")) {
		t.Fatal("not a PDF")
	}
	if len(result.Data) < 1000 {
		t.Fatalf("pdf only %d bytes", len(result.Data))
	}
}

// TestRetailReceiptPDFIsNarrowerThanA4 verifies through real headless Chrome
// that a 58mm template produces a narrow roll page (not a Letter fallback) and
// that its width is well below the A4 business template.
func TestRetailReceiptPDFIsNarrowerThanA4(t *testing.T) {
	if os.Getenv("STOCKFORGE_TEST_DSN") == "" {
		t.Skip("STOCKFORGE_TEST_DSN is not set")
	}
	r := NewChromeRenderer(RendererConfig{
		BrowserPath: os.Getenv("STOCKFORGE_PRINT_BROWSER_PATH"),
		CacheDir:    t.TempDir(),
		Timeout:     60 * time.Second,
		Enabled:     true,
	}, nil)
	if !r.Available() {
		t.Skip("Chrome/Edge is unavailable")
	}

	company := CompanyProfile{Name: "测试零售有限公司", Phone: "010-00000000"}
	now := time.Date(2026, 11, 28, 10, 30, 0, 0, time.UTC)
	data := SampleData(company, nil, "收银员", DocTypeRetailSale, now)

	var receiptModel *TemplateModel
	builtins := builtinTemplates()
	for i := range builtins {
		if builtins[i].code == BuiltinRetailSaleCode {
			receiptModel = &builtins[i].model
			break
		}
	}
	if receiptModel == nil {
		t.Fatal("retail sale built-in template is missing")
	}
	a4Model := businessModel("送货单")

	receiptHTML, err := RenderHTML(receiptModel, data)
	if err != nil {
		t.Fatalf("render receipt HTML: %v", err)
	}
	a4HTML, err := RenderHTML(&a4Model, data)
	if err != nil {
		t.Fatalf("render A4 HTML: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	receiptPDF, err := r.Render(ctx, "size-58mm", receiptHTML)
	if err != nil {
		t.Fatalf("render 58mm PDF: %v", err)
	}
	a4PDF, err := r.Render(ctx, "size-a4", a4HTML)
	if err != nil {
		t.Fatalf("render A4 PDF: %v", err)
	}

	receiptDims, err := api.PageDims(bytes.NewReader(receiptPDF.Data), model.NewDefaultConfiguration())
	if err != nil || len(receiptDims) == 0 {
		t.Skipf("pdfcpu page dimensions unavailable for the 58mm PDF: %v", err)
	}
	a4Dims, err := api.PageDims(bytes.NewReader(a4PDF.Data), model.NewDefaultConfiguration())
	if err != nil || len(a4Dims) == 0 {
		t.Skipf("pdfcpu page dimensions unavailable for the A4 PDF: %v", err)
	}

	want58mm := 58.0 / 25.4 * 72.0 // PDF points
	if math.Abs(receiptDims[0].Width-want58mm) > 3 {
		t.Fatalf("58mm receipt width = %.2fpt, want %.2fpt", receiptDims[0].Width, want58mm)
	}
	if receiptDims[0].Height <= receiptDims[0].Width {
		t.Fatalf("58mm receipt should be a portrait roll, got %.2fx%.2fpt",
			receiptDims[0].Width, receiptDims[0].Height)
	}
	wantA4mm := 210.0 / 25.4 * 72.0
	if math.Abs(a4Dims[0].Width-wantA4mm) > 3 {
		t.Fatalf("A4 width = %.2fpt, want %.2fpt", a4Dims[0].Width, wantA4mm)
	}
	if receiptDims[0].Width >= a4Dims[0].Width/2 {
		t.Fatalf("58mm receipt width %.2fpt is not clearly narrower than A4 %.2fpt",
			receiptDims[0].Width, a4Dims[0].Width)
	}
}
