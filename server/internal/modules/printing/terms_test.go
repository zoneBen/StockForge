package printing

import (
	"strings"
	"testing"
	"time"
)

func TestDefaultLogoDataURI(t *testing.T) {
	uri := defaultLogo()
	if !strings.HasPrefix(uri, "data:image/png;base64,") {
		t.Fatalf("default logo is not a PNG data URI: %.40s", uri)
	}
	if len(uri) < 200 {
		t.Fatalf("default logo data URI is unexpectedly short: %d bytes", len(uri))
	}
}

func TestExpandTermsContent(t *testing.T) {
	now := time.Date(2026, 1, 31, 9, 30, 0, 0, time.UTC)
	content := strings.Join([]string{
		"签订日：{{today}}",
		"到期：{{today+30d}} / {{today+1m}} / {{today+3m}} / {{today+1y}}",
		"单据：{{doc.no}}（{{doc.date}}，{{doc.date+30d}}，{{doc.date+1m}}）",
		"客户：{{partner.name}}　公司：{{company.name}}",
		"{{unknown}}",
	}, "\n")
	got := expandTermsContent(content, "2026-03-01", "SO-001", "示例客户", "示例公司", now)
	want := strings.Join([]string{
		"签订日：2026-01-31",
		"到期：2026-03-02 / 2026-02-28 / 2026-04-30 / 2027-01-31",
		"单据：SO-001（2026-03-01，2026-03-31，2026-04-01）",
		"客户：示例客户　公司：示例公司",
		"{{unknown}}",
	}, "\n")
	if got != want {
		t.Fatalf("expanded terms mismatch:\n got: %s\nwant: %s", got, want)
	}
}

func TestExpandTermsContentWithoutDocDate(t *testing.T) {
	now := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	got := expandTermsContent("{{doc.date}}|{{today}}", "", "", "", "", now)
	if got != "|2026-05-01" {
		t.Fatalf("unexpected expansion without doc date: %q", got)
	}
}

func TestPathWithin(t *testing.T) {
	root := t.TempDir()
	if !pathWithin(root, root+"/20260101/a.pdf") {
		t.Fatal("archive file should be inside the root")
	}
	if pathWithin(root, root+"/../outside.pdf") {
		t.Fatal("parent traversal must be rejected")
	}
}

func TestNormalizeTriggerSource(t *testing.T) {
	cases := map[string]string{
		"":            "SERVER",
		"desktop":     "DESKTOP",
		" Mobile ":    "MOBILE",
		"batch\n":     "BATCH",
		"foo/bar.baz": "FOOBARBAZ",
	}
	for input, want := range cases {
		if got := normalizeTriggerSource(input); got != want {
			t.Errorf("normalizeTriggerSource(%q) = %q, want %q", input, got, want)
		}
	}
}
