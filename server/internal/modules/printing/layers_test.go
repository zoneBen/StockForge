package printing

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"strconv"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"

	"stockforge/server/internal/core/apperr"
)

func layerTestPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: 200, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode test png: %v", err)
	}
	return buf.Bytes()
}

func layerTestDataURI(t *testing.T, width, height int) string {
	t.Helper()
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(layerTestPNG(t, width, height))
}

// syntheticPDF builds a real multi-page PDF via pdfcpu's JSON create API so the
// overlay stamping path is exercised end-to-end without Chrome.
func syntheticPDF(t *testing.T, pages int) []byte {
	t.Helper()
	pageMap := make(map[string]map[string]any, pages)
	for i := 1; i <= pages; i++ {
		pageMap[strconv.Itoa(i)] = map[string]any{
			"content": map[string]any{
				"text": []map[string]any{{
					"value": "page " + strconv.Itoa(i),
					"pos":   []float64{20, 20},
					"font":  map[string]any{"name": "Helvetica", "size": 12},
				}},
			},
		}
	}
	raw, err := json.Marshal(map[string]any{"paper": "A4P", "pages": pageMap})
	if err != nil {
		t.Fatalf("marshal synthetic pdf spec: %v", err)
	}
	var out bytes.Buffer
	if err := api.Create(nil, bytes.NewReader(raw), &out, model.NewDefaultConfiguration()); err != nil {
		t.Fatalf("create synthetic pdf: %v", err)
	}
	if !bytes.HasPrefix(out.Bytes(), []byte("%PDF")) {
		t.Fatal("synthetic pdf is not a PDF")
	}
	return out.Bytes()
}

func TestValidateLayersDefaults(t *testing.T) {
	model := baseModel(Block{Type: BlockText, Content: "x"})
	model.Layers = []TemplateLayer{
		{Type: "BARCODE", Content: "{{document.no}}", X: 10, Y: 10},
		{Type: "qrcode", Content: "{{document.no}}", X: 10, Y: 40},
		{Type: "seal", X: 10, Y: 80, Source: "company.logo"},
		{Type: "image", Source: "company.logo", X: 10, Y: 120},
	}
	if err := model.Validate(); err != nil {
		t.Fatalf("valid layers rejected: %v", err)
	}
	bc := model.Layers[0]
	if bc.Type != LayerBarcode || bc.Page != "LAST" || bc.BarcodeType != BarcodeCode128 {
		t.Fatalf("barcode defaults missing: %+v", bc)
	}
	if bc.Width != 50 || bc.Height != 15 || bc.Opacity != 1 {
		t.Fatalf("barcode size/opacity defaults = %vx%v op=%v", bc.Width, bc.Height, bc.Opacity)
	}
	qr := model.Layers[1]
	if qr.Width != 25 || qr.Height != 25 {
		t.Fatalf("qrcode defaults = %vx%v", qr.Width, qr.Height)
	}
	seal := model.Layers[2]
	if seal.Width != 42 || seal.Source != "" {
		t.Fatalf("seal defaults = width %v source %q", seal.Width, seal.Source)
	}
	if model.Layers[3].Width != 0 || model.Layers[3].Height != 0 {
		t.Fatalf("image intrinsic size must stay 0: %+v", model.Layers[3])
	}
}

func TestValidateLayersRejectsBadInput(t *testing.T) {
	many := make([]TemplateLayer, maxLayers+1)
	for i := range many {
		many[i] = TemplateLayer{Type: LayerSeal, X: 1, Y: 1}
	}
	tests := []struct {
		name  string
		layer TemplateLayer
		want  string
	}{
		{"unknown type", TemplateLayer{Type: "sticker", X: 1, Y: 1}, "type must be"},
		{"bad page", TemplateLayer{Type: LayerSeal, Page: "MIDDLE", X: 1, Y: 1}, "page must be"},
		{"negative x", TemplateLayer{Type: LayerSeal, X: -1, Y: 1}, "position"},
		{"negative y", TemplateLayer{Type: LayerSeal, X: 1, Y: -1}, "position"},
		{"outside page", TemplateLayer{Type: LayerSeal, X: 500, Y: 1}, "outside"},
		{"too narrow", TemplateLayer{Type: LayerImage, Source: "company.logo", X: 1, Y: 1, Width: 4}, "width"},
		{"too tall", TemplateLayer{Type: LayerImage, Source: "company.logo", X: 1, Y: 1, Height: 201}, "height"},
		{"opacity high", TemplateLayer{Type: LayerSeal, X: 1, Y: 1, Opacity: 2}, "opacity"},
		{"opacity negative", TemplateLayer{Type: LayerSeal, X: 1, Y: 1, Opacity: -0.1}, "opacity"},
		{"rotation high", TemplateLayer{Type: LayerSeal, X: 1, Y: 1, Rotation: 181}, "旋转"},
		{"rotation low", TemplateLayer{Type: LayerSeal, X: 1, Y: 1, Rotation: -181}, "旋转"},
		{"barcode no content", TemplateLayer{Type: LayerBarcode, X: 1, Y: 1}, "requires content"},
		{"barcode bad symbology", TemplateLayer{Type: LayerBarcode, Content: "ABC", BarcodeType: "PDF417", X: 1, Y: 1}, "barcode_type"},
		{"barcode bad expression", TemplateLayer{Type: LayerBarcode, Content: "{{document.nope}}", X: 1, Y: 1}, "unknown template variable"},
		{"qrcode no content", TemplateLayer{Type: LayerQRCode, X: 1, Y: 1}, "requires content"},
		{"image no source", TemplateLayer{Type: LayerImage, X: 1, Y: 1}, "requires source"},
		{"image network source", TemplateLayer{Type: LayerImage, Source: "https://example.com/a.png", X: 1, Y: 1}, "image source"},
		{"image svg source", TemplateLayer{Type: LayerImage, Source: "data:image/svg+xml;base64,PHN2Zz48L3N2Zz4=", X: 1, Y: 1}, "image source"},
		{"extends beyond width", TemplateLayer{Type: LayerSeal, X: 200, Y: 1}, "beyond"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model := baseModel(Block{Type: BlockText, Content: "x"})
			model.Layers = []TemplateLayer{tt.layer}
			err := model.Validate()
			if err == nil {
				t.Fatalf("layer %+v was accepted", tt.layer)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want substring %q", err, tt.want)
			}
		})
	}

	model := baseModel(Block{Type: BlockText, Content: "x"})
	model.Layers = many
	if err := model.Validate(); err == nil || !strings.Contains(err.Error(), "more than") {
		t.Fatalf("too many layers = %v, want count error", err)
	}
}

func TestLayerJSONShape(t *testing.T) {
	model := baseModel(Block{Type: BlockText, Content: "x"})
	model.Layers = []TemplateLayer{{
		ID: "l1", Type: LayerBarcode, Page: "FIRST", X: 1, Y: 2,
		Width: 40, Height: 12, Content: "{{document.no}}",
		BarcodeType: BarcodeCode39, ShowText: true, Opacity: 0.5, Rotation: 90,
	}}
	raw, err := json.Marshal(model)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, key := range []string{`"layers"`, `"type":"barcode"`, `"page":"FIRST"`, `"barcode_type":"CODE39"`, `"show_text":true`, `"opacity":0.5`, `"rotation":90`} {
		if !strings.Contains(string(raw), key) {
			t.Fatalf("marshalled model missing %s:\n%s", key, raw)
		}
	}
	var round TemplateModel
	if err := json.Unmarshal(raw, &round); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(round.Layers) != 1 || round.Layers[0].ID != "l1" || round.Layers[0].Content != "{{document.no}}" {
		t.Fatalf("round trip lost layer: %+v", round.Layers)
	}
}

func TestLayerPageSelection(t *testing.T) {
	cases := map[string]int{"FIRST": 1, "LAST": 1, "ALL": 0, "": 1, "last": 1}
	for page, want := range cases {
		got := layerPageSelection(page)
		if len(got) != want {
			t.Fatalf("page %q -> %v, want len %d", page, got, want)
		}
		if page == "FIRST" && got[0] != "1" {
			t.Fatalf("FIRST -> %v", got)
		}
		if page == "LAST" && got[0] != "l" {
			t.Fatalf("LAST -> %v", got)
		}
	}
}

func TestLayerWatermarkDesc(t *testing.T) {
	desc := layerWatermarkDesc(10, 20, 0.5, 0.75, 0)
	for _, want := range []string{"pos:tl", "off:", "scale:0.500000 abs", "op:0.750", "rot:0.00"} {
		if !strings.Contains(desc, want) {
			t.Fatalf("desc %q missing %q", desc, want)
		}
	}
	// 10mm right, 20mm down (negative offset in pdfcpu top-left space).
	if !strings.Contains(desc, "off:28.346 -56.693") {
		t.Fatalf("unexpected offset in %q", desc)
	}
	// A rotation is always emitted so pdfcpu never applies its diagonal default.
	if !strings.Contains(layerWatermarkDesc(10, 20, 0.5, 0.75, 45), "rot:45.00") {
		t.Fatalf("45 degree rotation missing from %q", layerWatermarkDesc(10, 20, 0.5, 0.75, 45))
	}
	if !strings.Contains(layerWatermarkDesc(10, 20, 0.5, 0.75, -90), "rot:-90.00") {
		t.Fatal("negative rotation was not emitted")
	}
	// Out-of-range values normalize to upright rather than rotating oddly.
	if !strings.Contains(layerWatermarkDesc(10, 20, 0.5, 0.75, 270), "rot:0.00") {
		t.Fatal("out-of-range rotation was not normalized")
	}
}

func TestBarcodePixelCanvasMatchesBoxAspect(t *testing.T) {
	w, h := barcodePixelCanvas(50, 15)
	if w != 600 || h != 180 {
		t.Fatalf("50x15 canvas = %dx%d, want 600x180", w, h)
	}
	w, h = barcodePixelCanvas(0, 0)
	if w != 600 || h != 180 {
		t.Fatalf("default canvas = %dx%d", w, h)
	}
}

func TestStampLayersNoLayersIsNoop(t *testing.T) {
	pdf := syntheticPDF(t, 1)
	model := baseModel(Block{Type: BlockText, Content: "x"})
	out, err := stampLayers(context.Background(), 1, &model, nil, nil, pdf)
	if err != nil {
		t.Fatalf("stamp: %v", err)
	}
	if !bytes.Equal(out, pdf) {
		t.Fatal("a model without layers must return the input PDF unchanged")
	}
}

func TestStampLayersPageSelectionsPreservePageCount(t *testing.T) {
	pdf := syntheticPDF(t, 2)
	uri := layerTestDataURI(t, 8, 8)
	for _, page := range []string{"FIRST", "LAST", "ALL"} {
		t.Run(page, func(t *testing.T) {
			model := baseModel(Block{Type: BlockText, Content: "x"})
			model.Layers = []TemplateLayer{{
				Type: LayerImage, Page: page, X: 20, Y: 20, Width: 40,
				Source: uri, Opacity: 0.6,
			}}
			out, err := stampLayers(context.Background(), 1, &model, nil, nil, pdf)
			if err != nil {
				t.Fatalf("stamp %s: %v", page, err)
			}
			if !bytes.HasPrefix(out, []byte("%PDF")) {
				t.Fatalf("%s output is not a PDF", page)
			}
			count, err := pdfPageCount(out)
			if err != nil {
				t.Fatalf("%s page count: %v", page, err)
			}
			if count != 2 {
				t.Fatalf("%s changed page count to %d", page, count)
			}
		})
	}
}

func TestStampLayersBarcodeAndQR(t *testing.T) {
	pdf := syntheticPDF(t, 1)
	model := baseModel(Block{Type: BlockText, Content: "x"})
	model.Layers = []TemplateLayer{
		{Type: LayerBarcode, Page: "LAST", X: 15, Y: 250, Width: 50, Height: 15, Content: "{{document.no}}"},
		{Type: LayerQRCode, Page: "LAST", X: 150, Y: 250, Width: 25, Height: 25, Content: "{{document.no}}", Opacity: 0.9},
	}
	data := map[string]any{"document": map[string]any{"no": "SO-2026-0001"}}
	out, err := stampLayers(context.Background(), 1, &model, data, nil, pdf)
	if err != nil {
		t.Fatalf("stamp barcode/qr: %v", err)
	}
	if count, err := pdfPageCount(out); err != nil || count != 1 {
		t.Fatalf("page count = %d err=%v, want 1", count, err)
	}
}

func TestStampLayersSeal(t *testing.T) {
	pdf := syntheticPDF(t, 1)
	seal := layerTestPNG(t, 40, 40)
	model := baseModel(Block{Type: BlockText, Content: "x"})
	model.Layers = []TemplateLayer{{Type: LayerSeal, Page: "LAST", X: 140, Y: 220}}
	out, err := stampLayers(context.Background(), 1, &model, nil, seal, pdf)
	if err != nil {
		t.Fatalf("stamp seal layer: %v", err)
	}
	if !bytes.HasPrefix(out, []byte("%PDF")) {
		t.Fatal("seal layer output is not a PDF")
	}
}

func TestStampLayersSealNeedsUploadedBytes(t *testing.T) {
	pdf := syntheticPDF(t, 1)
	model := baseModel(Block{Type: BlockText, Content: "x"})
	model.Layers = []TemplateLayer{{Type: LayerSeal, X: 10, Y: 10}}
	_, err := stampLayers(context.Background(), 1, &model, nil, nil, pdf)
	if err == nil {
		t.Fatal("seal layer without uploaded bytes must fail")
	}
	if _, ok := apperr.As(err); !ok {
		t.Fatalf("error is not an app error: %v", err)
	}
}

func TestStampLayersRejectsUnsupportedImage(t *testing.T) {
	pdf := syntheticPDF(t, 1)
	img := image.NewPaletted(image.Rect(0, 0, 4, 4), color.Palette{color.Black, color.White})
	var buf bytes.Buffer
	if err := gif.Encode(&buf, img, nil); err != nil {
		t.Fatalf("gif encode: %v", err)
	}
	uri := "data:image/gif;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
	model := baseModel(Block{Type: BlockText, Content: "x"})
	model.Layers = []TemplateLayer{{Type: LayerImage, X: 10, Y: 10, Source: uri}}
	if _, err := stampLayers(context.Background(), 1, &model, nil, nil, pdf); err == nil {
		t.Fatal("GIF overlay image was accepted")
	}
}

func TestStampLayersMissingOptionalImageIsSkipped(t *testing.T) {
	pdf := syntheticPDF(t, 1)
	model := baseModel(Block{Type: BlockText, Content: "x"})
	model.Layers = []TemplateLayer{{
		Type: LayerImage, X: 10, Y: 10, Source: "company.asset.missing",
	}}
	data := map[string]any{"company": map[string]any{"asset": map[string]any{}}}
	out, err := stampLayers(context.Background(), 1, &model, data, nil, pdf)
	if err != nil {
		t.Fatalf("missing optional image must be skipped: %v", err)
	}
	if !bytes.Equal(out, pdf) {
		t.Fatal("skipped layer still modified the PDF")
	}
}
