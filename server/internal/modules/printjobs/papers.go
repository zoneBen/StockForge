package printjobs

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"strconv"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	pdfmodel "github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

// pageSizeFunc reads the first page's dimensions from a PDF (millimetres).
// It is a function field so tests can avoid constructing real PDFs.
type pageSizeFunc func(file string) (widthMM, heightMM float64, err error)

// paperMatchToleranceMM absorbs the small rounding differences between a PDF
// MediaBox and a paper form (e.g. 279.4 mm stored as 279 mm).
const paperMatchToleranceMM = 2.0

// isImpactFormPaper reports whether a PDF page is a fan-fold impact form:
// a 241/381 mm roll (printable width 210/345 mm) with a full, two-up or
// three-up feed length. The 210 mm printable width is what Epson's 241 mm
// driver actually exposes; 241 is accepted for older templates.
func isImpactFormPaper(widthMM, heightMM float64) bool {
	isRollWidth := func(v float64) bool {
		return approxMM(v, 210) || approxMM(v, 241) || approxMM(v, 345) || approxMM(v, 381)
	}
	isFeedLength := func(v float64) bool {
		return approxMM(v, 279.4) || approxMM(v, 140) || approxMM(v, 93)
	}
	return (isRollWidth(widthMM) && isFeedLength(heightMM)) ||
		(isRollWidth(heightMM) && isFeedLength(widthMM))
}

// formPaperSettings builds SumatraPDF -print-settings for a fan-fold page.
// Sumatra accepts a custom media size directly (`paper=140mm x 210mm`), so no
// Windows form has to be pre-created. The paper is normalised to portrait
// width x length and the page is marked landscape when it is wider than tall;
// this is the same convention Sumatra uses for per-page paper sizes.
func formPaperSettings(widthMM, heightMM float64) string {
	short, long := widthMM, heightMM
	if short > long {
		short, long = long, short
	}
	orientation := "portrait"
	if widthMM > heightMM {
		orientation = "landscape"
	}
	return fmt.Sprintf("paper=%smm x %smm,%s,noscale,monochrome,disable-auto-rotation",
		formatMM(short), formatMM(long), orientation)
}

func approxMM(a, b float64) bool {
	return math.Abs(a-b) <= paperMatchToleranceMM
}

// pdfPageSizeMM reads the first page's MediaBox in millimetres.
func pdfPageSizeMM(file string) (float64, float64, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return 0, 0, fmt.Errorf("read PDF for paper check: %w", err)
	}
	dims, err := api.PageDims(bytes.NewReader(data), pdfmodel.NewDefaultConfiguration())
	if err != nil {
		return 0, 0, fmt.Errorf("read PDF page size: %w", err)
	}
	if len(dims) == 0 {
		return 0, 0, fmt.Errorf("PDF reports no pages")
	}
	return dims[0].Width * 25.4 / 72, dims[0].Height * 25.4 / 72, nil
}

func formatMM(value float64) string {
	return strconv.FormatFloat(math.Round(value*10)/10, 'f', -1, 64)
}
