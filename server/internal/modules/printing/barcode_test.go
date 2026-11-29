package printing

import (
	"strings"
	"testing"
)

func TestBarcodeBlockRendersPNGDataURI(t *testing.T) {
	model := baseModel(Block{
		Type: BlockBarcode, Content: "{{document.no}}", BarcodeType: BarcodeCode128,
		Width: 50, Height: 15, ShowText: true,
	})
	out, err := RenderHTML(&model, map[string]any{
		"document": map[string]any{"no": "SO-2026-001"},
	})
	if err != nil {
		t.Fatalf("render barcode: %v", err)
	}
	if !strings.Contains(out, "data:image/png;base64,") {
		t.Fatalf("barcode PNG data URI missing:\n%s", out)
	}
	if !strings.Contains(out, "width:50mm") || !strings.Contains(out, "height:15mm") {
		t.Fatalf("barcode physical size missing:\n%s", out)
	}
	if !strings.Contains(out, "SO-2026-001") {
		t.Fatalf("show_text caption missing:\n%s", out)
	}
}

func TestBarcodeTypesRender(t *testing.T) {
	for _, kind := range []string{BarcodeCode128, BarcodeCode39} {
		model := baseModel(Block{
			Type: BlockBarcode, Content: "ABC-123", BarcodeType: kind,
			Width: 40, Height: 12,
		})
		out, err := RenderHTML(&model, nil)
		if err != nil {
			t.Fatalf("%s render: %v", kind, err)
		}
		if !strings.Contains(out, "data:image/png;base64,") {
			t.Fatalf("%s did not produce a PNG", kind)
		}
	}

	eanModel := baseModel(Block{
		Type: BlockBarcode, Content: "400638133393", BarcodeType: BarcodeEAN13,
		Width: 40, Height: 12,
	})
	if _, err := RenderHTML(&eanModel, nil); err != nil {
		t.Fatalf("EAN13 render: %v", err)
	}
}

func TestQRCodeBlockRendersPNGDataURI(t *testing.T) {
	model := baseModel(Block{
		Type: BlockQRCode, Content: "{{document.no}}",
		Width: 30, Height: 30,
	})
	out, err := RenderHTML(&model, map[string]any{
		"document": map[string]any{"no": "QR-中文-001"},
	})
	if err != nil {
		t.Fatalf("render qrcode: %v", err)
	}
	if !strings.Contains(out, "data:image/png;base64,") {
		t.Fatalf("QR PNG data URI missing:\n%s", out)
	}
	if !strings.Contains(out, "width:30mm") || !strings.Contains(out, "height:30mm") {
		t.Fatalf("QR physical size missing:\n%s", out)
	}
}

func TestBarcodeEncodingRejectsUnencodableValues(t *testing.T) {
	model := baseModel(Block{
		Type: BlockBarcode, Content: "not-a-number", BarcodeType: BarcodeEAN13,
		Width: 40, Height: 12,
	})
	if err := model.Validate(); err != nil {
		t.Fatalf("model should validate structurally: %v", err)
	}
	if _, err := RenderHTML(&model, nil); err == nil {
		t.Fatal("invalid EAN13 content was accepted")
	}
}

func TestBarcodeValidation(t *testing.T) {
	tooLong := strings.Repeat("x", maxLinearBarcodeContent+1)
	qrTooLong := strings.Repeat("x", maxQRCodeContent+1)
	tests := []struct {
		name  string
		block Block
		want  string
	}{
		{
			name:  "empty content",
			block: Block{Type: BlockBarcode, Content: "  ", Width: 40, Height: 12},
			want:  "requires content",
		},
		{
			name:  "unknown symbology",
			block: Block{Type: BlockBarcode, Content: "ABC", BarcodeType: "PDF417", Width: 40, Height: 12},
			want:  "barcode_type",
		},
		{
			name:  "too narrow",
			block: Block{Type: BlockBarcode, Content: "ABC", Width: 4, Height: 12},
			want:  "width",
		},
		{
			name:  "too tall",
			block: Block{Type: BlockBarcode, Content: "ABC", Width: 40, Height: 121},
			want:  "height",
		},
		{
			name:  "bad expression",
			block: Block{Type: BlockBarcode, Content: "{{document.nope}}", Width: 40, Height: 12},
			want:  "unknown template variable",
		},
		{
			name:  "content too long",
			block: Block{Type: BlockBarcode, Content: tooLong, Width: 40, Height: 12},
			want:  "longer than",
		},
		{
			name:  "qr too narrow",
			block: Block{Type: BlockQRCode, Content: "x", Width: 4, Height: 20},
			want:  "width",
		},
		{
			name:  "qr content too long",
			block: Block{Type: BlockQRCode, Content: qrTooLong, Width: 20, Height: 20},
			want:  "longer than",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			model := baseModel(tt.block)
			err := model.Validate()
			if err == nil {
				t.Fatalf("expected validation error containing %q", tt.want)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want substring %q", err, tt.want)
			}
		})
	}
}

func TestBarcodeDefaults(t *testing.T) {
	model := baseModel(Block{Type: BlockBarcode, Content: "ABC"})
	if err := model.Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}
	block := model.Blocks[0]
	if block.BarcodeType != BarcodeCode128 {
		t.Fatalf("barcode_type default = %q, want CODE128", block.BarcodeType)
	}
	if block.Width != 50 || block.Height != 15 {
		t.Fatalf("barcode default size = %vx%v, want 50x15", block.Width, block.Height)
	}

	qrModel := baseModel(Block{Type: BlockQRCode, Content: "ABC"})
	if err := qrModel.Validate(); err != nil {
		t.Fatalf("validate qr: %v", err)
	}
	qrBlock := qrModel.Blocks[0]
	if qrBlock.Width != 25 || qrBlock.Height != 25 {
		t.Fatalf("qrcode default size = %vx%v, want 25x25", qrBlock.Width, qrBlock.Height)
	}
}
