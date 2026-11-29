package printing

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/code128"
	"github.com/boombuler/barcode/code39"
	"github.com/boombuler/barcode/ean"
	"github.com/boombuler/barcode/qr"
)

// renderPlainText evaluates a {{variable}} expression and returns unescaped
// text suitable for barcode payloads (renderText escapes for HTML).
func renderPlainText(content string, data map[string]any) (string, error) {
	rendered, err := renderText(content, data)
	if err != nil {
		return "", err
	}
	return html.UnescapeString(rendered), nil
}

func renderBarcodeBlock(b *Block, data map[string]any) (string, error) {
	content, err := renderPlainText(b.Content, data)
	if err != nil {
		return "", err
	}
	uri, err := encodeBarcodePNG(content, b.BarcodeType)
	if err != nil {
		return "", err
	}
	img := `<img class="sf-barcode-img" src="` + html.EscapeString(uri) +
		`" alt="" style="width:` + mm(b.Width) + `;height:` + mm(b.Height) + `;object-fit:contain;">`
	if !b.ShowText {
		return `<div class="sf-barcode">` + img + `</div>` + "\n", nil
	}
	return `<div class="sf-barcode">` + img +
		`<div class="sf-barcode-text">` + html.EscapeString(content) + `</div></div>` + "\n", nil
}

func renderQRCodeBlock(b *Block, data map[string]any) (string, error) {
	content, err := renderPlainText(b.Content, data)
	if err != nil {
		return "", err
	}
	uri, err := encodeQRCodePNG(content)
	if err != nil {
		return "", err
	}
	img := `<img class="sf-qrcode-img" src="` + html.EscapeString(uri) +
		`" alt="" style="width:` + mm(b.Width) + `;height:` + mm(b.Height) + `;object-fit:contain;">`
	return `<div class="sf-qrcode">` + img + `</div>` + "\n", nil
}

// encodeBarcodePNG encodes a 1D payload and returns a PNG data URI. All size
// and payload errors become render errors (the service maps them to a 422).
func encodeBarcodePNG(content, kind string) (string, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return "", fmt.Errorf("barcode content is empty")
	}
	if len(content) > maxLinearBarcodeContent {
		return "", fmt.Errorf("barcode content is longer than %d characters", maxLinearBarcodeContent)
	}
	var code barcode.Barcode
	var err error
	switch kind {
	case BarcodeCode128:
		code, err = code128.Encode(content)
	case BarcodeCode39:
		// fullASCIIMode keeps lowercase and punctuation printable.
		code, err = code39.Encode(content, true, true)
	case BarcodeEAN13:
		code, err = ean.Encode(content)
	default:
		return "", fmt.Errorf("unsupported barcode type %q", kind)
	}
	if err != nil {
		return "", fmt.Errorf("cannot encode %s barcode: %w", kind, err)
	}
	targetWidth := code.Bounds().Dx() * 3
	if targetWidth < 200 {
		targetWidth = 200
	}
	if targetWidth > 4096 {
		targetWidth = 4096
	}
	scaled, err := barcode.Scale(code, targetWidth, 120)
	if err != nil {
		return "", fmt.Errorf("cannot scale %s barcode: %w", kind, err)
	}
	return pngDataURI(scaled)
}

func encodeQRCodePNG(content string) (string, error) {
	if strings.TrimSpace(content) == "" {
		return "", fmt.Errorf("qrcode content is empty")
	}
	if len(content) > maxQRCodeContent {
		return "", fmt.Errorf("qrcode content is longer than %d characters", maxQRCodeContent)
	}
	code, err := qr.Encode(content, qr.M, qr.Auto)
	if err != nil {
		return "", fmt.Errorf("cannot encode QR code: %w", err)
	}
	size := code.Bounds().Dx() * 4
	if size < 256 {
		size = 256
	}
	if size > 1024 {
		size = 1024
	}
	scaled, err := barcode.Scale(code, size, size)
	if err != nil {
		return "", fmt.Errorf("cannot scale QR code: %w", err)
	}
	return pngDataURI(scaled)
}

func pngDataURI(img image.Image) (string, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return "", fmt.Errorf("encode barcode PNG: %w", err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

// encodeBarcodeImage encodes a 1D payload to raw PNG bytes with exactly the
// requested pixel canvas. Overlay layers call this with a canvas aspect ratio
// equal to their millimetre box so the stamp fills the configured area.
func encodeBarcodeImage(content, kind string, widthPx, heightPx int, showText bool) ([]byte, error) {
	content = strings.TrimSpace(content)
	if content == "" {
		return nil, fmt.Errorf("barcode content is empty")
	}
	if len(content) > maxLinearBarcodeContent {
		return nil, fmt.Errorf("barcode content is longer than %d characters", maxLinearBarcodeContent)
	}
	if widthPx <= 0 || heightPx <= 0 {
		return nil, fmt.Errorf("barcode canvas must be positive")
	}
	var code barcode.Barcode
	var err error
	switch kind {
	case BarcodeCode128:
		code, err = code128.Encode(content)
	case BarcodeCode39:
		code, err = code39.Encode(content, true, true)
	case BarcodeEAN13:
		code, err = ean.Encode(content)
	default:
		return nil, fmt.Errorf("unsupported barcode type %q", kind)
	}
	if err != nil {
		return nil, fmt.Errorf("cannot encode %s barcode: %w", kind, err)
	}
	if !showText {
		scaled, err := barcode.Scale(code, widthPx, heightPx)
		if err != nil {
			return nil, fmt.Errorf("cannot scale %s barcode: %w", kind, err)
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, scaled); err != nil {
			return nil, fmt.Errorf("encode barcode PNG: %w", err)
		}
		return buf.Bytes(), nil
	}

	captionHeight := heightPx / 5
	if captionHeight < 14 {
		captionHeight = 14
	}
	if captionHeight > 32 {
		captionHeight = 32
	}
	barHeight := heightPx - captionHeight
	if barHeight < 20 {
		barHeight = 20
		captionHeight = heightPx - barHeight
		if captionHeight < 10 {
			captionHeight = 10
		}
	}
	scaled, err := barcode.Scale(code, widthPx, barHeight)
	if err != nil {
		return nil, fmt.Errorf("cannot scale %s barcode: %w", kind, err)
	}
	canvas := image.NewRGBA(image.Rect(0, 0, widthPx, heightPx))
	draw.Draw(canvas, canvas.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	draw.Draw(canvas, image.Rect(0, 0, scaled.Bounds().Dx(), scaled.Bounds().Dy()),
		scaled, image.Point{}, draw.Over)
	caption := content
	maxChars := (widthPx - 8) / 7
	if maxChars < 2 {
		maxChars = 2
	}
	if len([]rune(caption)) > maxChars {
		caption = string([]rune(caption)[:maxChars])
	}
	textWidth := font.MeasureString(basicfont.Face7x13, caption).Round()
	baseline := heightPx - 4
	if baseline < barHeight+12 {
		baseline = barHeight + 12
	}
	drawer := &font.Drawer{
		Dst:  canvas,
		Src:  image.NewUniform(color.Black),
		Face: basicfont.Face7x13,
		Dot: fixed.Point26_6{
			X: fixed.I((widthPx - textWidth) / 2),
			Y: fixed.I(baseline),
		},
	}
	drawer.DrawString(caption)
	var buf bytes.Buffer
	if err := png.Encode(&buf, canvas); err != nil {
		return nil, fmt.Errorf("encode barcode PNG: %w", err)
	}
	return buf.Bytes(), nil
}

// encodeQRCodeImage encodes a payload to a square raw PNG. The caller stamps it
// at the requested physical size while preserving the square aspect ratio.
func encodeQRCodeImage(content string) ([]byte, int, error) {
	if strings.TrimSpace(content) == "" {
		return nil, 0, fmt.Errorf("qrcode content is empty")
	}
	if len(content) > maxQRCodeContent {
		return nil, 0, fmt.Errorf("qrcode content is longer than %d characters", maxQRCodeContent)
	}
	code, err := qr.Encode(content, qr.M, qr.Auto)
	if err != nil {
		return nil, 0, fmt.Errorf("cannot encode QR code: %w", err)
	}
	size := code.Bounds().Dx() * 4
	if size < 256 {
		size = 256
	}
	if size > 1024 {
		size = 1024
	}
	scaled, err := barcode.Scale(code, size, size)
	if err != nil {
		return nil, 0, fmt.Errorf("cannot scale QR code: %w", err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, scaled); err != nil {
		return nil, 0, fmt.Errorf("encode qrcode PNG: %w", err)
	}
	return buf.Bytes(), size, nil
}
