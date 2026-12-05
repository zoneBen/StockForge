package printjobs

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestIsImpactFormPaper(t *testing.T) {
	cases := []struct {
		width, height float64
		want          bool
	}{
		{241, 140, true},
		{241, 93, true},
		{210, 279.4, true},
		{381, 140, true},
		{210, 297, false}, // A4
		{148, 210, false}, // A5
		{58, 297, false},  // thermal
		{241, 150, false},
		{250, 140, false},
	}
	for _, tc := range cases {
		if got := isImpactFormPaper(tc.width, tc.height); got != tc.want {
			t.Fatalf("isImpactFormPaper(%v, %v) = %v, want %v", tc.width, tc.height, got, tc.want)
		}
	}
}

func TestFormPaperSettingsFallback(t *testing.T) {
	cases := []struct {
		width, height float64
		want          string
	}{
		{241, 140, "paper=140mm x 241mm,landscape,noscale,monochrome,disable-auto-rotation"},
		{241, 93, "paper=93mm x 241mm,landscape,noscale,monochrome,disable-auto-rotation"},
		{241, 279.4, "paper=241mm x 279.4mm,portrait,noscale,monochrome,disable-auto-rotation"},
	}
	for _, tc := range cases {
		if got := formPaperSettings(tc.width, tc.height); got != tc.want {
			t.Fatalf("formPaperSettings(%v, %v) = %q, want %q", tc.width, tc.height, got, tc.want)
		}
	}
}

func TestDecodeFormNames(t *testing.T) {
	forms, err := decodeFormNames([]byte(`["241*140","140x241","A4 Fanfold 210 毫米 x 11 2/3 英寸","A4"]`))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(forms) != 2 {
		t.Fatalf("forms = %+v, want 2 dimension-bearing forms", forms)
	}
	if forms[0].Name != "241*140" || !approxMM(forms[0].WidthMM, 241) || !approxMM(forms[0].HeightMM, 140) {
		t.Fatalf("241*140 = %+v", forms[0])
	}

	single, err := decodeFormNames([]byte(`"241x93"`))
	if err != nil || len(single) != 1 || single[0].Name != "241x93" {
		t.Fatalf("single = %+v, %v", single, err)
	}
}

func TestDecodeFormNamesKeepsLabelSizes(t *testing.T) {
	forms, err := decodeFormNames([]byte(`["40x30","40毫米×30","HPRT 50*30mm"]`))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(forms) != 3 {
		t.Fatalf("forms = %+v, want 3 label forms", forms)
	}
	if !approxMM(forms[0].WidthMM, 40) || !approxMM(forms[0].HeightMM, 30) {
		t.Fatalf("40x30 = %+v", forms[0])
	}
}

func TestDecodePrinterForms(t *testing.T) {
	forms, err := decodePrinterForms([]byte(`[{"name":"40mm x 30mm","width":157,"height":118},{"name":"A4","width":827,"height":1169}]`))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(forms) != 2 {
		t.Fatalf("forms = %+v, want 2", forms)
	}
	if !approxMM(forms[0].WidthMM, 39.9) || !approxMM(forms[0].HeightMM, 30) {
		t.Fatalf("40mm x 30mm = %+v", forms[0])
	}
	single, err := decodePrinterForms([]byte(`{"name":"100 x 80","width":394,"height":315}`))
	if err != nil || len(single) != 1 {
		t.Fatalf("single = %+v, %v", single, err)
	}
}

func TestMergeFormsPrefersDriverDimensions(t *testing.T) {
	forms := mergeForms(
		[]paperForm{{Name: "Label 40x30", WidthMM: 40, HeightMM: 30}},
		[]paperForm{{Name: "label 40x30", WidthMM: 99, HeightMM: 99}, {Name: "A4", WidthMM: 210, HeightMM: 297}},
	)
	if len(forms) != 2 {
		t.Fatalf("forms = %+v, want 2", forms)
	}
	if !approxMM(forms[0].WidthMM, 40) {
		t.Fatalf("driver form should win: %+v", forms[0])
	}
}

func TestMatchFormOrientation(t *testing.T) {
	forms := []paperForm{
		{Name: "A4", WidthMM: 210, HeightMM: 297},
		{Name: "241*140", WidthMM: 241, HeightMM: 140},
		{Name: "140x241", WidthMM: 140, HeightMM: 241},
	}
	name, portrait, ok := matchForm(forms, 241, 140)
	if !ok || !portrait || name != "241*140" {
		t.Fatalf("direct match = %q portrait=%v ok=%v", name, portrait, ok)
	}
	name, portrait, ok = matchForm([]paperForm{{Name: "140x241", WidthMM: 140, HeightMM: 241}}, 241, 140)
	if !ok || portrait || name != "140x241" {
		t.Fatalf("swapped match = %q portrait=%v ok=%v", name, portrait, ok)
	}
	if _, _, ok := matchForm([]paperForm{{Name: "A4", WidthMM: 210, HeightMM: 297}}, 241, 140); ok {
		t.Fatal("A4 unexpectedly matched 241x140")
	}
}

func TestPrintSettingsPrefersNamedForm(t *testing.T) {
	d := &NativeDispatcher{
		goos:     "windows",
		pageSize: func(string) (float64, float64, error) { return 241, 140, nil },
		formLister: func(context.Context) ([]paperForm, error) {
			return []paperForm{
				{Name: "A4", WidthMM: 210, HeightMM: 297},
				{Name: "241*140", WidthMM: 241, HeightMM: 140},
			}, nil
		},
	}
	settings, err := d.printSettings(context.Background(), "job.pdf", "", "")
	if err != nil {
		t.Fatalf("settings: %v", err)
	}
	if settings != "paper=241*140,portrait,noscale,monochrome,disable-auto-rotation" {
		t.Fatalf("named form settings = %q", settings)
	}
}

func TestPrintSettingsUsesExplicitPaper(t *testing.T) {
	d := &NativeDispatcher{
		goos:     "windows",
		pageSize: func(string) (float64, float64, error) { return 241, 140, nil },
		formLister: func(context.Context) ([]paperForm, error) {
			return []paperForm{
				{Name: "241*140", WidthMM: 241, HeightMM: 140},
				{Name: "140x241", WidthMM: 140, HeightMM: 241},
			}, nil
		},
	}
	settings, err := d.printSettings(context.Background(), "job.pdf", "", "241*140")
	if err != nil || settings != "paper=241*140,portrait,noscale,monochrome,disable-auto-rotation" {
		t.Fatalf("explicit paper = %q, %v", settings, err)
	}
	settings, err = d.printSettings(context.Background(), "job.pdf", "", "140x241")
	if err != nil || settings != "paper=140x241,landscape,noscale,monochrome,disable-auto-rotation" {
		t.Fatalf("swapped explicit paper = %q, %v", settings, err)
	}
}

func TestPrintSettingsRejectsDeletedPaper(t *testing.T) {
	d := &NativeDispatcher{
		goos:     "windows",
		pageSize: func(string) (float64, float64, error) { return 241, 140, nil },
		formLister: func(context.Context) ([]paperForm, error) {
			return []paperForm{{Name: "A4", WidthMM: 210, HeightMM: 297}}, nil
		},
	}
	_, err := d.printSettings(context.Background(), "job.pdf", "", "241*140")
	if err == nil {
		t.Fatal("deleted paper was accepted")
	}
	var unavailable *PaperUnavailableError
	if !errors.As(err, &unavailable) {
		t.Fatalf("error = %T, want *PaperUnavailableError", err)
	}
	for _, want := range []string{"241*140", "A4", "重新选择"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q missing %q", err.Error(), want)
		}
	}
}

func TestPrintSettingsFallsBackWithoutForm(t *testing.T) {
	d := &NativeDispatcher{
		goos:     "windows",
		pageSize: func(string) (float64, float64, error) { return 241, 140, nil },
		formLister: func(context.Context) ([]paperForm, error) {
			return []paperForm{{Name: "A4", WidthMM: 210, HeightMM: 297}}, nil
		},
	}
	settings, err := d.printSettings(context.Background(), "job.pdf", "", "")
	if err != nil {
		t.Fatalf("settings: %v", err)
	}
	if settings != "paper=140mm x 241mm,landscape,noscale,monochrome,disable-auto-rotation" {
		t.Fatalf("fallback settings = %q", settings)
	}

	// A failed form query must not block printing.
	d.formLister = func(context.Context) ([]paperForm, error) { return nil, errors.New("boom") }
	settings, err = d.printSettings(context.Background(), "job.pdf", "", "")
	if err != nil || settings == "" {
		t.Fatalf("form query failure settings = %q, %v", settings, err)
	}
}

func TestPrintSettingsSkipsStandardAndUnknown(t *testing.T) {
	d := &NativeDispatcher{
		goos:     "windows",
		pageSize: func(string) (float64, float64, error) { return 210, 297, nil },
		formLister: func(context.Context) ([]paperForm, error) {
			t.Fatal("form lister should not be called")
			return nil, nil
		},
	}
	if settings, err := d.printSettings(context.Background(), "job.pdf", "", ""); err != nil || settings != "" {
		t.Fatalf("A4 settings = %q, %v, want empty", settings, err)
	}

	d = &NativeDispatcher{
		goos:     "windows",
		pageSize: func(string) (float64, float64, error) { return 0, 0, errors.New("bad pdf") },
		formLister: func(context.Context) ([]paperForm, error) {
			t.Fatal("form lister should not be called")
			return nil, nil
		},
	}
	if settings, err := d.printSettings(context.Background(), "job.pdf", "", ""); err != nil || settings != "" {
		t.Fatalf("bad PDF settings = %q, %v, want empty", settings, err)
	}

	d = &NativeDispatcher{goos: "linux"}
	if settings, err := d.printSettings(context.Background(), "job.pdf", "", ""); err != nil || settings != "" {
		t.Fatalf("linux settings = %q, %v, want empty", settings, err)
	}
}

func TestBuildArgsWithSettings(t *testing.T) {
	windows := &NativeDispatcher{goos: "windows"}
	assertArgs(t, windows.buildArgsWithSettings("/tmp/job.pdf", "Office",
		"paper=241*140,portrait,noscale,monochrome,disable-auto-rotation"),
		[]string{"SumatraPDF.exe", "-silent", "-exit-when-done", "-print-to", "Office",
			"-print-settings", "paper=241*140,portrait,noscale,monochrome,disable-auto-rotation",
			"/tmp/job.pdf"})
	assertArgs(t, windows.buildArgsWithSettings("/tmp/job.pdf", "", ""),
		[]string{"SumatraPDF.exe", "-silent", "-exit-when-done", "-print-to-default", "/tmp/job.pdf"})
}
