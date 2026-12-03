package printjobs

import (
	"errors"
	"testing"
)

func TestIsImpactFormPaper(t *testing.T) {
	cases := []struct {
		width, height float64
		want          bool
	}{
		{210, 140, true},   // 241 mm roll, printable width
		{241, 140, true},   // legacy 241 mm templates
		{210, 93, true},    // 241 mm three-up
		{210, 279.4, true}, // 241 mm full sheet
		{345, 140, true},   // 381 mm roll, printable width
		{381, 140, true},
		{210, 297, false}, // A4
		{148, 210, false}, // A5
		{58, 297, false},  // thermal
		{210, 150, false},
		{250, 140, false},
	}
	for _, tc := range cases {
		if got := isImpactFormPaper(tc.width, tc.height); got != tc.want {
			t.Fatalf("isImpactFormPaper(%v, %v) = %v, want %v", tc.width, tc.height, got, tc.want)
		}
	}
}

func TestFormPaperSettings(t *testing.T) {
	cases := []struct {
		width, height float64
		want          string
	}{
		{241, 140, "paper=140mm x 241mm,landscape,noscale,monochrome,disable-auto-rotation"},
		{241, 93, "paper=93mm x 241mm,landscape,noscale,monochrome,disable-auto-rotation"},
		{241, 279.4, "paper=241mm x 279.4mm,portrait,noscale,monochrome,disable-auto-rotation"},
		{140, 241, "paper=140mm x 241mm,portrait,noscale,monochrome,disable-auto-rotation"},
	}
	for _, tc := range cases {
		if got := formPaperSettings(tc.width, tc.height); got != tc.want {
			t.Fatalf("formPaperSettings(%v, %v) = %q, want %q", tc.width, tc.height, got, tc.want)
		}
	}
}

func TestPrintSettingsForFanFoldOnly(t *testing.T) {
	newDispatcher := func(widthMM, heightMM float64, pageErr error) *NativeDispatcher {
		return &NativeDispatcher{
			goos: "windows",
			pageSize: func(string) (float64, float64, error) {
				return widthMM, heightMM, pageErr
			},
		}
	}

	settings := newDispatcher(241, 140, nil).printSettings("job.pdf")
	if settings != "paper=140mm x 241mm,landscape,noscale,monochrome,disable-auto-rotation" {
		t.Fatalf("241 two-up settings = %q", settings)
	}

	if settings := newDispatcher(210, 297, nil).printSettings("job.pdf"); settings != "" {
		t.Fatalf("A4 settings = %q, want empty", settings)
	}
	if settings := newDispatcher(0, 0, errors.New("bad pdf")).printSettings("job.pdf"); settings != "" {
		t.Fatalf("bad PDF settings = %q, want empty", settings)
	}
	if settings := (&NativeDispatcher{goos: "linux"}).printSettings("job.pdf"); settings != "" {
		t.Fatalf("linux settings = %q, want empty", settings)
	}
}

func TestBuildArgsWithSettings(t *testing.T) {
	windows := &NativeDispatcher{goos: "windows"}
	assertArgs(t, windows.buildArgsWithSettings("/tmp/job.pdf", "Office",
		"paper=140mm x 241mm,landscape,noscale,monochrome,disable-auto-rotation"),
		[]string{"SumatraPDF.exe", "-silent", "-exit-when-done", "-print-to", "Office",
			"-print-settings", "paper=140mm x 241mm,landscape,noscale,monochrome,disable-auto-rotation",
			"/tmp/job.pdf"})
	assertArgs(t, windows.buildArgsWithSettings("/tmp/job.pdf", "", ""),
		[]string{"SumatraPDF.exe", "-silent", "-exit-when-done", "-print-to-default", "/tmp/job.pdf"})
}
