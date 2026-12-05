package printing

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"html"
	"strconv"
	"strings"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/modules/masterdata"
)

// Product label scenes. Each scene renders the same 40×30 mm label with a
// scene-specific footer (source document) or no footer for a bare product.
const (
	LabelSceneSalesDelivery   = "SALES_DELIVERY"
	LabelScenePurchaseReceipt = "PURCHASE_RECEIPT"
	LabelSceneProduct         = "PRODUCT"
)

// LabelRenderInput is one product-label render request.
type LabelRenderInput struct {
	Scene      string
	DocumentID string
	ProductIDs []string
	Copies     int
	Device     string
}

// LabelRenderDTO is the rendered label PDF.
type LabelRenderDTO struct {
	FileName    string `json:"file_name"`
	ContentType string `json:"content_type"`
	SHA256      string `json:"sha256"`
	SizeBytes   int64  `json:"size_bytes"`
	PDFBase64   string `json:"pdf_base64"`
	PageCount   *int   `json:"page_count"`
	Cached      bool   `json:"cached"`
}

type labelProduct struct {
	Code     string
	Name     string
	Spec     string
	Unit     string
	Barcode  string
	DocLabel string
}

const maxLabelCopies = 20
const maxLabelPages = 300

// RenderLabels renders 40×30 mm product labels for a document's lines or for
// explicitly selected products.
func (s *Service) RenderLabels(ctx context.Context, tenantID int64, caps *authx.Capabilities, actor audit.Actor, in LabelRenderInput) (*LabelRenderDTO, error) {
	scene := strings.ToUpper(strings.TrimSpace(in.Scene))
	if scene != LabelSceneSalesDelivery && scene != LabelScenePurchaseReceipt && scene != LabelSceneProduct {
		return nil, apperr.Validation("scene must be SALES_DELIVERY, PURCHASE_RECEIPT or PRODUCT")
	}
	copies := in.Copies
	if copies == 0 {
		copies = 1
	}
	if copies < 1 || copies > maxLabelCopies {
		return nil, apperr.Validation(fmt.Sprintf("copies must be between 1 and %d", maxLabelCopies))
	}
	if s.catalog == nil {
		return nil, apperr.Internal("master data catalog is not configured")
	}

	products, err := s.labelProducts(ctx, tenantID, caps, scene, in)
	if err != nil {
		return nil, err
	}
	if len(products) == 0 {
		return nil, apperr.Validation("no products selected for label printing")
	}
	if len(products)*copies > maxLabelPages {
		return nil, apperr.Validation("too many labels in one request")
	}

	htmlDoc := buildLabelHTML(products, copies)
	if !s.rendererAvailable() {
		return nil, rendererUnavailable()
	}
	sum := sha256.Sum256([]byte(htmlDoc))
	key := "labels-" + hex.EncodeToString(sum[:])
	result, err := s.renderer.Render(ctx, key, htmlDoc)
	if err != nil {
		return nil, mapRendererError(err)
	}
	pageCount, err := pdfPageCount(result.Data)
	if err != nil {
		return nil, apperr.Internal("cannot read the rendered PDF").WithCause(err)
	}
	fileName := labelFileName(scene, products[0], len(products))
	dto := &LabelRenderDTO{
		FileName:    fileName,
		ContentType: "application/pdf",
		SHA256:      hex.EncodeToString(sum[:]),
		SizeBytes:   int64(len(result.Data)),
		PDFBase64:   base64.StdEncoding.EncodeToString(result.Data),
		PageCount:   &pageCount,
		Cached:      result.Cached,
	}
	_ = actor
	return dto, nil
}

func (s *Service) labelProducts(ctx context.Context, tenantID int64, caps *authx.Capabilities, scene string, in LabelRenderInput) ([]labelProduct, error) {
	if scene == LabelSceneProduct {
		if caps == nil || !caps.Has("masterdata.product.view") {
			return nil, apperr.Forbidden("missing permission: masterdata.product.view")
		}
		ids, err := parseLabelIDs(in.ProductIDs)
		if err != nil {
			return nil, err
		}
		if len(ids) == 0 {
			return nil, apperr.Validation("product_ids is required for PRODUCT labels")
		}
		out := make([]labelProduct, 0, len(ids))
		for _, id := range ids {
			product, err := s.catalog.GetProduct(ctx, tenantID, id)
			if err != nil {
				return nil, err
			}
			out = append(out, toLabelProduct(product, ""))
		}
		return out, nil
	}

	docID, err := parseID(in.DocumentID, "document_id")
	if err != nil {
		return nil, err
	}
	doc, err := s.loadDocument(ctx, tenantID, caps, scene, docID)
	if err != nil {
		return nil, err
	}
	selected := make(map[int64]struct{})
	if len(in.ProductIDs) > 0 {
		ids, err := parseLabelIDs(in.ProductIDs)
		if err != nil {
			return nil, err
		}
		for _, id := range ids {
			selected[id] = struct{}{}
		}
	}
	footer := doc.DocNo
	if scene == LabelSceneSalesDelivery {
		footer = "出库 " + doc.DocNo
	} else {
		footer = "入库 " + doc.DocNo
	}
	out := make([]labelProduct, 0, len(doc.Lines))
	for _, line := range doc.Lines {
		productID, err := strconv.ParseInt(strings.TrimSpace(line.ProductID), 10, 64)
		if err != nil || productID <= 0 {
			continue
		}
		if len(selected) > 0 {
			if _, ok := selected[productID]; !ok {
				continue
			}
		}
		product, err := s.catalog.GetProduct(ctx, tenantID, productID)
		if err != nil {
			return nil, err
		}
		out = append(out, toLabelProduct(product, footer))
	}
	return out, nil
}

func toLabelProduct(product *masterdata.ProductDTO, footer string) labelProduct {
	code := strings.TrimSpace(product.Code)
	barcode := code
	if product.BarcodeDefault != nil && strings.TrimSpace(*product.BarcodeDefault) != "" {
		barcode = strings.TrimSpace(*product.BarcodeDefault)
	}
	spec := ""
	if product.Spec != nil {
		spec = strings.TrimSpace(*product.Spec)
	}
	return labelProduct{
		Code:     code,
		Name:     strings.TrimSpace(product.Name),
		Spec:     spec,
		Unit:     strings.TrimSpace(product.BaseUnitName),
		Barcode:  barcode,
		DocLabel: footer,
	}
}

func parseLabelIDs(raw []string) ([]int64, error) {
	out := make([]int64, 0, len(raw))
	seen := make(map[int64]struct{})
	for _, item := range raw {
		id, err := strconv.ParseInt(strings.TrimSpace(item), 10, 64)
		if err != nil || id <= 0 {
			return nil, apperr.Validation("product_ids must contain positive integer ids")
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out, nil
}

func buildLabelHTML(products []labelProduct, copies int) string {
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"zh-CN\"><head><meta charset=\"utf-8\">\n")
	b.WriteString("<style>\n")
	b.WriteString("@page { size: 40mm 30mm; margin: 0; }\n")
	b.WriteString("html, body { margin: 0; padding: 0; }\n")
	b.WriteString(".label { width: 40mm; height: 30mm; box-sizing: border-box; padding: 1.6mm 2mm; overflow: hidden; font-family: \"Microsoft YaHei\", \"PingFang SC\", sans-serif; color: #111; background: #fff; }\n")
	b.WriteString(".label + .label { page-break-before: always; }\n")
	b.WriteString(".name { font-size: 8.4pt; font-weight: 700; line-height: 1.18; max-height: 9.6mm; overflow: hidden; }\n")
	b.WriteString(".meta { margin-top: 0.6mm; font-size: 6.6pt; color: #333; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }\n")
	b.WriteString(".barcode { margin-top: 0.8mm; text-align: center; }\n")
	b.WriteString(".barcode img { width: 33mm; height: 7.6mm; object-fit: contain; }\n")
	b.WriteString(".code { text-align: center; font-size: 6.2pt; letter-spacing: 0.4pt; font-family: Consolas, monospace; }\n")
	b.WriteString(".footer { display: flex; justify-content: space-between; margin-top: 0.5mm; font-size: 5.8pt; color: #555; }\n")
	b.WriteString("</style></head><body>\n")

	for _, product := range products {
		for copyIndex := 0; copyIndex < copies; copyIndex++ {
			b.WriteString("<div class=\"label\">\n")
			b.WriteString("<div class=\"name\">" + html.EscapeString(product.Name) + "</div>\n")
			meta := product.Code
			if product.Spec != "" {
				meta += " · " + product.Spec
			}
			b.WriteString("<div class=\"meta\">" + html.EscapeString(meta) + "</div>\n")
			if product.Barcode != "" {
				if uri, err := encodeBarcodePNG(product.Barcode, "CODE128"); err == nil {
					b.WriteString("<div class=\"barcode\"><img src=\"" + html.EscapeString(uri) + "\" alt=\"\"></div>\n")
					b.WriteString("<div class=\"code\">" + html.EscapeString(product.Barcode) + "</div>\n")
				}
			}
			b.WriteString("<div class=\"footer\"><span>" + html.EscapeString(product.Unit) + "</span><span>" + html.EscapeString(product.DocLabel) + "</span></div>\n")
			b.WriteString("</div>\n")
		}
	}
	b.WriteString("</body></html>\n")
	return b.String()
}

func labelFileName(scene string, product labelProduct, count int) string {
	base := strings.TrimSpace(product.Code)
	if base == "" {
		base = "product"
	}
	base = strings.NewReplacer("/", "-", "\\", "-", ":", "-", " ", "_").Replace(base)
	return "label-" + strings.ToLower(scene) + "-" + base + "-" + strconv.Itoa(count) + ".pdf"
}
