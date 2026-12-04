package printing

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"

	"stockforge/server/internal/core/apperr"
)

// mmToPt converts millimetres to PDF user-space points.
const mmToPt = 72.0 / 25.4

// naturalImageDPI is the assumed pixel density for an overlay image that does
// not declare an explicit millimetre width or height.
const naturalImageDPI = 96.0

// layerImageAsset is a decoded overlay image plus its natural pixel size.
type layerImageAsset struct {
	Data     []byte
	WidthPx  int
	HeightPx int
}

// stampLayers stamps every configured overlay in order onto an already-rendered
// PDF. Overlays are added after the HTML PDF (and after the legacy seal) so
// they sit above document content and can never affect pagination.
//
// The render cache stores the unstamped Chrome PDF; overlays are re-applied on
// every render (including cache hits). Template version already changes when a
// layer is saved, and the seal/company-asset fingerprints already participate in
// the cache key, so no extra layer fingerprint is required.
func stampLayers(ctx context.Context, tenantID int64, model *TemplateModel, data map[string]any, sealBytes, pdf []byte) ([]byte, error) {
	// Reserved for parity with the render pipeline; overlays are resolved from
	// data and sealBytes so no additional tenant IO is needed today.
	_ = ctx
	_ = tenantID
	if model == nil || len(model.Layers) == 0 {
		return pdf, nil
	}
	out := pdf
	for i := range model.Layers {
		layer := &model.Layers[i]
		asset, skip, err := layerImage(layer, data, sealBytes)
		if err != nil {
			return nil, fmt.Errorf("layers[%d]: %w", i, err)
		}
		if skip {
			continue
		}
		printScale, _, _ := model.Page.PrintTransform()
		targetWidthMM := layerTargetWidthMM(layer, asset) * printScale
		x, y := model.Page.TransformPoint(layer.X, layer.Y)
		scale := targetWidthMM * mmToPt / float64(asset.WidthPx)
		desc := layerWatermarkDesc(x, y, scale, layerOpacity(layer), layer.Rotation)
		next, err := addImageWatermark(out, asset.Data, desc, layerPageSelection(layer.Page))
		if err != nil {
			return nil, fmt.Errorf("layers[%d]: %w", i,
				apperr.Internal("cannot stamp print overlay").WithCause(err))
		}
		out = next
	}
	return out, nil
}

// layerImage resolves one layer to raw PNG/JPEG bytes. The bool result is true
// when the layer should be skipped (an optional image source resolved empty).
func layerImage(layer *TemplateLayer, data map[string]any, sealBytes []byte) (*layerImageAsset, bool, error) {
	switch layer.Type {
	case LayerSeal:
		if len(sealBytes) == 0 {
			return nil, false, apperr.Validation("请先在公司信息中上传电子签章图片")
		}
		asset, err := decodeLayerImage(sealBytes)
		if err != nil {
			return nil, false, apperr.Validation("公司电子签章必须是 PNG 或 JPEG 图片")
		}
		return asset, false, nil
	case LayerImage:
		uri, err := resolveImageSource(data, layer.Source)
		if err != nil {
			return nil, false, apperr.Validation(err.Error())
		}
		if strings.TrimSpace(uri) == "" {
			// Same behaviour as a flow image block: a missing optional image
			// prints nothing rather than failing the whole document.
			return nil, true, nil
		}
		if len(uri) > maxDataImageBytes {
			return nil, false, apperr.Validation("打印图层图片过大，请压缩后重新上传")
		}
		raw, err := decodeDataImageURI(uri)
		if err != nil {
			return nil, false, apperr.Validation("打印图层图片必须是 PNG 或 JPEG 的 base64 数据")
		}
		asset, err := decodeLayerImage(raw)
		if err != nil {
			return nil, false, apperr.Validation("打印图层图片必须是 PNG 或 JPEG 图片")
		}
		return asset, false, nil
	case LayerBarcode:
		content, err := renderPlainText(layer.Content, data)
		if err != nil {
			return nil, false, apperr.Validation(err.Error())
		}
		content = strings.TrimSpace(content)
		if content == "" {
			return nil, false, apperr.Validation("条码图层内容为空，请检查模板变量")
		}
		widthMM, heightMM := barcodeLayerBoxMM(layer)
		widthPx, heightPx := barcodePixelCanvas(widthMM, heightMM)
		kind := layer.BarcodeType
		if kind == "" {
			kind = BarcodeCode128
		}
		png, err := encodeBarcodeImage(content, kind, widthPx, heightPx, layer.ShowText)
		if err != nil {
			return nil, false, apperr.Validation(err.Error())
		}
		return &layerImageAsset{Data: png, WidthPx: widthPx, HeightPx: heightPx}, false, nil
	case LayerQRCode:
		content, err := renderPlainText(layer.Content, data)
		if err != nil {
			return nil, false, apperr.Validation(err.Error())
		}
		content = strings.TrimSpace(content)
		if content == "" {
			return nil, false, apperr.Validation("二维码图层内容为空，请检查模板变量")
		}
		png, size, err := encodeQRCodeImage(content)
		if err != nil {
			return nil, false, apperr.Validation(err.Error())
		}
		return &layerImageAsset{Data: png, WidthPx: size, HeightPx: size}, false, nil
	default:
		return nil, false, apperr.Validation("不支持的打印图层类型")
	}
}

// decodeLayerImage validates that bytes are a PNG or JPEG and returns them with
// their pixel dimensions. SVG, WebP and every other format are rejected.
func decodeLayerImage(raw []byte) (*layerImageAsset, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("empty image")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}
	if format != "png" && format != "jpeg" {
		return nil, fmt.Errorf("unsupported image format %q", format)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, fmt.Errorf("image has no pixels")
	}
	return &layerImageAsset{Data: raw, WidthPx: cfg.Width, HeightPx: cfg.Height}, nil
}

// decodeDataImageURI extracts and decodes the base64 payload of a data URI.
func decodeDataImageURI(uri string) ([]byte, error) {
	comma := strings.IndexByte(uri, ',')
	if comma < 0 {
		return nil, fmt.Errorf("malformed data URI")
	}
	meta := strings.ToLower(strings.TrimSpace(uri[:comma]))
	if !strings.HasSuffix(meta, ";base64") {
		return nil, fmt.Errorf("data URI is not base64 encoded")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(uri[comma+1:]))
	if err != nil {
		return nil, fmt.Errorf("decode data URI: %w", err)
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("data URI is empty")
	}
	return raw, nil
}

// layerTargetWidthMM is the physical width used to derive the watermark scale.
// The stamp keeps the image's native aspect ratio; barcode/QR PNGs are generated
// at the layer's box aspect ratio so their stamped size matches the box.
func layerTargetWidthMM(layer *TemplateLayer, asset *layerImageAsset) float64 {
	switch layer.Type {
	case LayerSeal:
		if layer.Width > 0 {
			return layer.Width
		}
		return defaultSealLayerWidthMM
	case LayerBarcode:
		widthMM, _ := barcodeLayerBoxMM(layer)
		return widthMM
	case LayerQRCode:
		if layer.Width > 0 {
			return layer.Width
		}
		return defaultQRCodeLayerSizeMM
	}
	naturalWidthMM := float64(asset.WidthPx) * 25.4 / naturalImageDPI
	naturalHeightMM := float64(asset.HeightPx) * 25.4 / naturalImageDPI
	if layer.Width > 0 {
		return layer.Width
	}
	if layer.Height > 0 && naturalHeightMM > 0 {
		return layer.Height * naturalWidthMM / naturalHeightMM
	}
	return naturalWidthMM
}

// barcodeLayerBoxMM returns the barcode box with its documented defaults.
func barcodeLayerBoxMM(layer *TemplateLayer) (float64, float64) {
	widthMM, heightMM := layer.Width, layer.Height
	if widthMM <= 0 {
		widthMM = defaultBarcodeLayerWMM
	}
	if heightMM <= 0 {
		heightMM = defaultBarcodeLayerHMM
	}
	return widthMM, heightMM
}

// barcodePixelCanvas chooses a pixel canvas whose aspect ratio matches the
// requested millimetre box, kept inside readable and safe bounds.
func barcodePixelCanvas(widthMM, heightMM float64) (int, int) {
	if widthMM <= 0 {
		widthMM = defaultBarcodeLayerWMM
	}
	if heightMM <= 0 {
		heightMM = defaultBarcodeLayerHMM
	}
	const maxPx = 4096.0
	w := 600.0
	h := w * heightMM / widthMM
	if h > maxPx {
		h = maxPx
		w = h * widthMM / heightMM
	}
	if w > maxPx {
		w = maxPx
	}
	if w < 200 {
		w = 200
	}
	if h < 120 {
		h = 120
	}
	return int(math.Round(w)), int(math.Round(h))
}

// layerPageSelection maps the public page code to pdfcpu's selected-page syntax.
func layerPageSelection(page string) []string {
	switch strings.ToUpper(strings.TrimSpace(page)) {
	case "FIRST":
		return []string{"1"}
	case "ALL":
		return nil
	default: // LAST (and the empty default)
		return []string{"l"}
	}
}

func layerOpacity(layer *TemplateLayer) float64 {
	if layer.Opacity <= 0 {
		return 1
	}
	if layer.Opacity > 1 {
		return 1
	}
	return layer.Opacity
}

// layerWatermarkDesc builds the pdfcpu image-watermark description. Origin is
// top-left, the y offset is negated because pdfcpu measures offsets upward.
//
// A rotation is always emitted. Without an explicit "rot" pdfcpu falls back to
// its default DiagonalLLToUR, which rotates every overlay along its box
// diagonal (square QR images end up at 45°). Passing rot sets Diagonal to
// NoDiagonal, so 0 keeps the overlay upright.
func layerWatermarkDesc(xMM, yMM, scale, opacity, rotation float64) string {
	return fmt.Sprintf("pos:tl, off:%.3f %.3f, scale:%.6f abs, op:%.3f, rot:%.2f",
		xMM*mmToPt, -(yMM * mmToPt), scale, opacity, normalizeLayerRotation(rotation))
}

// normalizeLayerRotation clamps an out-of-range rotation to 0 (upright).
// Validation rejects out-of-range values for new saves; this guard keeps a
// template stored by an older server from rotating unpredictably.
func normalizeLayerRotation(rotation float64) float64 {
	if rotation < -180 || rotation > 180 {
		return 0
	}
	return rotation
}

// addImageWatermark stamps one PNG/JPEG above the selected pages.
func addImageWatermark(pdf, img []byte, desc string, selected []string) ([]byte, error) {
	wm, err := api.ImageWatermarkForReader(bytes.NewReader(img), desc, true, false, types.POINTS)
	if err != nil {
		return nil, fmt.Errorf("prepare overlay watermark: %w", err)
	}
	var out bytes.Buffer
	if err := api.AddWatermarks(bytes.NewReader(pdf), &out, selected, wm,
		model.NewDefaultConfiguration()); err != nil {
		return nil, fmt.Errorf("stamp overlay: %w", err)
	}
	if out.Len() == 0 {
		return nil, fmt.Errorf("stamped PDF is empty")
	}
	return out.Bytes(), nil
}
