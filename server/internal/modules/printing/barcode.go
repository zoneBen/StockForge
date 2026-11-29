package printing

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html"
	"image"
	"image/png"
	"strings"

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
