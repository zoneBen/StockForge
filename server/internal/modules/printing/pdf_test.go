package printing

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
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
