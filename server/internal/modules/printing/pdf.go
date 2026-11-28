package printing

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// ErrRendererUnavailable means no usable Chrome/Edge binary is configured.
var ErrRendererUnavailable = errors.New("print renderer unavailable")

// PDFResult is a rendered or cache-hit PDF.
type PDFResult struct {
	Data   []byte
	Cached bool
}

// PDFRenderer is the port used by the printing service. Tests can substitute
// a fake; production uses ChromeRenderer.
type PDFRenderer interface {
	Available() bool
	BrowserPath() string
	Render(ctx context.Context, cacheKey, html string) (PDFResult, error)
}

// RendererConfig is the resolved print configuration.
type RendererConfig struct {
	BrowserPath string
	CacheDir    string
	Timeout     time.Duration
	Enabled     bool
}

// ChromeRenderer writes HTML to a temp file and invokes Chrome/Edge headless.
// Paths are passed as argv entries; no shell is involved.
type ChromeRenderer struct {
	browserPath string
	cacheDir    string
	timeout     time.Duration
	enabled     bool
	logger      *slog.Logger
}

// NewChromeRenderer builds the renderer and auto-detects a browser when the
// configured path is empty.
func NewChromeRenderer(cfg RendererConfig, logger *slog.Logger) *ChromeRenderer {
	path := strings.TrimSpace(cfg.BrowserPath)
	if path == "" {
		path = detectBrowser()
	} else if info, err := os.Stat(path); err != nil || info.IsDir() {
		// A configured but missing browser must surface as 503, not as a
		// generic render failure.
		path = ""
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	cacheDir := strings.TrimSpace(cfg.CacheDir)
	if cacheDir == "" {
		cacheDir = "./data/pdf-cache"
	}
	if abs, err := filepath.Abs(cacheDir); err == nil {
		cacheDir = abs
	}
	return &ChromeRenderer{
		browserPath: path,
		cacheDir:    cacheDir,
		timeout:     timeout,
		enabled:     cfg.Enabled,
		logger:      logger,
	}
}

// Available reports whether a browser binary is configured and enabled.
func (r *ChromeRenderer) Available() bool {
	return r != nil && r.enabled && strings.TrimSpace(r.browserPath) != ""
}

// BrowserPath returns the resolved browser executable ("" when unavailable).
func (r *ChromeRenderer) BrowserPath() string {
	if r == nil {
		return ""
	}
	return r.browserPath
}

// Render returns a cached PDF when present; otherwise renders HTML with
// headless Chromium and stores the result under cache_dir.
func (r *ChromeRenderer) Render(ctx context.Context, cacheKey, htmlDoc string) (PDFResult, error) {
	if !r.Available() {
		return PDFResult{}, ErrRendererUnavailable
	}
	key := cacheKey
	if !isHexSHA256(key) {
		sum := sha256.Sum256([]byte(cacheKey))
		key = hex.EncodeToString(sum[:])
	}
	if err := os.MkdirAll(r.cacheDir, 0o755); err != nil {
		return PDFResult{}, fmt.Errorf("create pdf cache dir: %w", err)
	}
	finalPath := filepath.Join(r.cacheDir, key+".pdf")
	if data, ok := readCachedPDF(finalPath); ok {
		return PDFResult{Data: data, Cached: true}, nil
	}

	tmpDir, err := os.MkdirTemp(r.cacheDir, "render-")
	if err != nil {
		return PDFResult{}, fmt.Errorf("create render temp dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	htmlPath := filepath.Join(tmpDir, "document.html")
	pdfPath := filepath.Join(tmpDir, "document.pdf")
	if err := os.WriteFile(htmlPath, []byte(htmlDoc), 0o600); err != nil {
		return PDFResult{}, fmt.Errorf("write render html: %w", err)
	}
	fileURL, err := localFileURL(htmlPath)
	if err != nil {
		return PDFResult{}, err
	}

	renderCtx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	args := []string{
		"--headless=new",
		"--disable-gpu",
		"--no-sandbox",
		"--no-pdf-header-footer",
		"--disable-background-networking",
		"--disable-extensions",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-javascript",
		"--user-data-dir=" + filepath.Join(tmpDir, "profile"),
		"--print-to-pdf=" + pdfPath,
		fileURL,
	}
	cmd := exec.CommandContext(renderCtx, r.browserPath, args...)
	cmd.Dir = tmpDir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	cmd.Stdout = &stderr
	err = cmd.Run()
	if renderCtx.Err() == context.DeadlineExceeded {
		return PDFResult{}, fmt.Errorf("browser timed out after %s", r.timeout)
	}
	if err != nil {
		return PDFResult{}, fmt.Errorf("browser render failed: %w: %s", err, tail(stderr.String(), 600))
	}
	data, err := os.ReadFile(pdfPath)
	if err != nil {
		return PDFResult{}, fmt.Errorf("read rendered pdf: %w: %s", err, tail(stderr.String(), 600))
	}
	if !bytes.HasPrefix(data, []byte("%PDF")) {
		return PDFResult{}, fmt.Errorf("browser produced a non-PDF file: %s", tail(stderr.String(), 600))
	}
	if len(data) == 0 {
		return PDFResult{}, errors.New("browser produced an empty PDF")
	}
	if err := writeCachePDF(finalPath, data); err != nil && r.logger != nil {
		r.logger.Warn("could not write pdf cache", slog.String("path", finalPath), slog.Any("error", err))
	}
	return PDFResult{Data: data, Cached: false}, nil
}

// pdfPageCount returns the number of pages in data. It is called for both
// freshly rendered and cache-hit PDFs so RenderDTO and doc_print_log always
// carry a real page count.
func pdfPageCount(data []byte) (int, error) {
	if len(data) == 0 {
		return 0, errors.New("empty PDF")
	}
	count, err := api.PageCount(bytes.NewReader(data), model.NewDefaultConfiguration())
	if err != nil {
		return 0, fmt.Errorf("read PDF page count: %w", err)
	}
	if count <= 0 {
		return 0, fmt.Errorf("PDF reports %d pages", count)
	}
	return count, nil
}

func readCachedPDF(path string) ([]byte, bool) {
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 || !bytes.HasPrefix(data, []byte("%PDF")) {
		if err == nil {
			_ = os.Remove(path)
		}
		return nil, false
	}
	return data, true
}

func writeCachePDF(finalPath string, data []byte) error {
	tmp := finalPath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, finalPath); err != nil {
		_ = os.Remove(tmp)
		if _, statErr := os.Stat(finalPath); statErr == nil {
			return nil // another render won the race; both bytes are valid
		}
		return err
	}
	return nil
}

func localFileURL(absPath string) (string, error) {
	abs, err := filepath.Abs(absPath)
	if err != nil {
		return "", fmt.Errorf("resolve render html path: %w", err)
	}
	p := filepath.ToSlash(abs)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return "file://" + p, nil
}

func isHexSHA256(v string) bool {
	if len(v) != 64 {
		return false
	}
	for _, r := range v {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'f':
		default:
			return false
		}
	}
	return true
}

func tail(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[len(s)-n:]
}

// detectBrowser probes the common Chrome/Edge install locations for the host
// OS. It returns "" when nothing is found; callers then return 503.
func detectBrowser() string {
	var candidates []string
	switch runtime.GOOS {
	case "windows":
		for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "LOCALAPPDATA"} {
			base := os.Getenv(env)
			if base == "" {
				continue
			}
			candidates = append(candidates,
				filepath.Join(base, `Google\Chrome\Application\chrome.exe`),
				filepath.Join(base, `Microsoft\Edge\Application\msedge.exe`),
			)
		}
	case "darwin":
		candidates = append(candidates,
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
		)
	default:
		candidates = append(candidates,
			"/usr/bin/google-chrome",
			"/usr/bin/google-chrome-stable",
			"/usr/bin/chromium",
			"/usr/bin/chromium-browser",
			"/snap/bin/chromium",
			"/usr/bin/microsoft-edge",
		)
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}
