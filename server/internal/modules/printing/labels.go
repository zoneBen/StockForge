package printing

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strconv"
	"strings"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/modules/masterdata"
	"stockforge/server/internal/modules/purchasing"
)

// maxLabelPages caps one label render to keep PDF size and response time sane.
const maxLabelPages = 500

// labelSourceDocType maps a label template type to the business document it
// reads. The product scene has no source document.
func labelSourceDocType(labelDocType string) (string, bool) {
	switch strings.ToUpper(strings.TrimSpace(labelDocType)) {
	case DocTypeLabelSalesOrder:
		return purchasing.DocTypeSalesOrder, true
	case DocTypeLabelSalesDelivery:
		return purchasing.DocTypeSalesDelivery, true
	case DocTypeLabelPurchaseReceipt:
		return purchasing.DocTypePurchaseReceipt, true
	default:
		return "", false
	}
}

// renderLabelTemplates renders all selected products through the active label
// template. Each product becomes its own PDF page, so the template's page size
// (40×30 mm, 50×30 mm, 100×80 mm, …) applies uniformly.
func (s *Service) renderLabelTemplates(ctx context.Context, tenantID int64, caps *authx.Capabilities, actor audit.Actor, docType string, docID int64, copies int, in RenderInput) (*RenderDTO, error) {
	var t *Template
	var err error
	if strings.TrimSpace(in.TemplateID) != "" {
		templateID, parseErr := parseID(in.TemplateID, "template_id")
		if parseErr != nil {
			return nil, parseErr
		}
		t, err = s.store.GetTemplate(ctx, tenantID, templateID)
		if err != nil {
			return nil, mapStoreError(err)
		}
		if t.DocType != docType {
			return nil, apperr.Validation("template does not belong to doc_type " + docType)
		}
		if t.Status != StatusActive {
			return nil, apperr.Validation("template is not active")
		}
	} else {
		t, err = s.resolveTemplateFor(ctx, tenantID, docType, 0, "")
		if err != nil {
			return nil, err
		}
	}

	var (
		doc     *purchasing.DocumentDTO
		partner *masterdata.PartnerDTO
	)
	sourceType, hasSource := labelSourceDocType(docType)
	if hasSource {
		doc, err = s.loadDocument(ctx, tenantID, caps, sourceType, docID)
		if err != nil {
			return nil, err
		}
		partner, _, _ = s.loadPartner(ctx, tenantID, caps, doc)
	}

	productIDs, err := parseLabelProductIDs(in.ProductIDs)
	if err != nil {
		return nil, err
	}
	products, err := s.labelProducts(ctx, tenantID, caps, docType, docID, doc, productIDs)
	if err != nil {
		return nil, err
	}
	if len(products) == 0 {
		return nil, apperr.Validation("no products selected for label printing")
	}
	if len(products) > maxLabelPages {
		return nil, apperr.Validation("too many labels in one request")
	}

	logDocType, logDocID, logDocNo := docType, docID, ""
	if doc != nil {
		logDocID = documentNumericID(doc)
		logDocNo = doc.DocNo
	} else if len(products) == 1 {
		logDocNo = products[0].Code
	}
	fail := func(message string) {
		s.logFailureRef(ctx, tenantID, actor, t, logDocType, logDocID, logDocNo, copies, in, "FAILED", message)
	}

	terms, err := s.loadTermsForTemplate(ctx, tenantID, t)
	if err != nil {
		fail(err.Error())
		return nil, internal(err)
	}
	company, err := s.store.CompanyProfile(ctx, tenantID)
	if err != nil {
		fail(err.Error())
		return nil, internal(err)
	}
	seal, err := s.loadSeal(ctx, tenantID, company)
	if err != nil {
		fail(err.Error())
		return nil, err
	}
	logo, err := s.loadLogo(ctx, tenantID, company)
	if err != nil {
		fail(err.Error())
		return nil, err
	}
	assets, err := s.loadCompanyAssets(ctx, tenantID)
	if err != nil {
		fail(err.Error())
		return nil, err
	}

	base := buildPrintData(company, terms, partner, doc, displayName(caps), PageInfo{Current: 1, Total: len(products)}, s.now.Now())
	ApplyMasking(base, caps, policyResourceFor(docType))
	attachSealImage(base, seal)
	attachLogoImage(base, logo)
	attachCompanyAssets(base, assets)

	pages := make([]map[string]any, 0, len(products))
	for i, product := range products {
		page := clonePrintData(base)
		page["product"] = labelProductMap(product)
		page["page"] = map[string]any{
			"current": strconv.Itoa(i + 1),
			"total":   strconv.Itoa(len(products)),
		}
		pages = append(pages, page)
	}
	htmlDoc, err := RenderHTMLPages(&t.Model, pages)
	if err != nil {
		fail(err.Error())
		return nil, apperr.Validation(err.Error())
	}
	if !s.rendererAvailable() {
		fail(ErrRendererUnavailable.Error())
		return nil, rendererUnavailable()
	}

	fingerprint := labelProductsFingerprint(products)
	key := cacheKey(tenantID, t, idString(docID), fingerprint, MaskingFingerprint(caps, policyResourceFor(docType)))
	result, err := s.renderer.Render(ctx, key, htmlDoc)
	if err != nil {
		fail(err.Error())
		return nil, mapRendererError(err)
	}
	result.Data, err = sealPDFIfNeeded(t.Model.Seal, seal, result.Data, t.Model.Page)
	if err != nil {
		fail(err.Error())
		return nil, err
	}
	result.Data, err = stampLayers(ctx, tenantID, &t.Model, pages[0], seal, result.Data)
	if err != nil {
		fail(err.Error())
		return nil, err
	}
	if len(result.Data) > MaxPDFBytes {
		fail("pdf exceeds size limit")
		return nil, apperr.Internal("rendered PDF exceeds the response size limit")
	}
	pageCount, err := pdfPageCount(result.Data)
	if err != nil {
		fail("cannot read PDF page count: " + err.Error())
		return nil, apperr.Internal("cannot read the rendered PDF").WithCause(err)
	}
	fileName := labelFileName(docType, doc, products)
	archivedPath, err := s.archivePDF(result.Data, fileName)
	if err != nil {
		fail("archive pdf: " + err.Error())
		return nil, apperr.Internal("cannot archive the rendered PDF").WithCause(err)
	}
	sum := sha256.Sum256(result.Data)
	sha := hex.EncodeToString(sum[:])
	dto := &RenderDTO{
		FileName:        fileName,
		ContentType:     "application/pdf",
		SHA256:          sha,
		SizeBytes:       int64(len(result.Data)),
		PDFBase64:       base64.StdEncoding.EncodeToString(result.Data),
		PageCount:       &pageCount,
		TemplateID:      idString(t.ID),
		TemplateVersion: t.CurrentVersion,
		PaperName:       t.Model.Page.PaperName,
		Cached:          result.Cached,
	}
	if err := s.store.InsertPrintLog(ctx, PrintLog{
		TenantID: tenantID, UserID: actor.UserID, TemplateID: t.ID,
		TemplateVersion: t.CurrentVersion, DocType: logDocType, DocID: logDocID,
		DocNo: logDocNo, Copies: copies, PageCount: &pageCount, Result: "SUCCESS",
		IP: in.IP, Device: in.Device, FileName: fileName, FilePath: archivedPath,
		TriggerSource: normalizeTriggerSource(in.TriggerSource), SHA256: sha,
		SizeBytes: int64(len(result.Data)),
	}); err != nil {
		return nil, internal(err)
	}
	return dto, nil
}

// labelProducts loads the selected products in document line order. For the
// product scene docID itself is the product id.
func (s *Service) labelProducts(ctx context.Context, tenantID int64, caps *authx.Capabilities, docType string, docID int64, doc *purchasing.DocumentDTO, selected []int64) ([]*masterdata.ProductDTO, error) {
	if s.catalog == nil {
		return nil, apperr.Internal("master data catalog is not configured")
	}
	if docType == DocTypeLabelProduct {
		if caps == nil || !caps.Has("masterdata.product.view") {
			return nil, apperr.Forbidden("missing permission: masterdata.product.view")
		}
		ids := selected
		if len(ids) == 0 {
			ids = []int64{docID}
		}
		out := make([]*masterdata.ProductDTO, 0, len(ids))
		for _, id := range ids {
			product, err := s.catalog.GetProduct(ctx, tenantID, id)
			if err != nil {
				return nil, err
			}
			out = append(out, product)
		}
		return out, nil
	}
	if doc == nil {
		return nil, apperr.NotFound("document not found")
	}
	// Repeated ids are meaningful: the label drawer repeats a product once per
	// ordered unit so the rendered PDF contains the requested number of pages.
	if len(selected) > 0 {
		allowed := make(map[int64]struct{}, len(doc.Lines))
		for _, line := range doc.Lines {
			productID, err := strconv.ParseInt(strings.TrimSpace(line.ProductID), 10, 64)
			if err == nil && productID > 0 {
				allowed[productID] = struct{}{}
			}
		}
		out := make([]*masterdata.ProductDTO, 0, len(selected))
		for _, productID := range selected {
			if _, ok := allowed[productID]; !ok {
				return nil, apperr.Validation("product does not belong to the document")
			}
			product, err := s.catalog.GetProduct(ctx, tenantID, productID)
			if err != nil {
				return nil, err
			}
			out = append(out, product)
		}
		return out, nil
	}
	out := make([]*masterdata.ProductDTO, 0, len(doc.Lines))
	for _, line := range doc.Lines {
		productID, err := strconv.ParseInt(strings.TrimSpace(line.ProductID), 10, 64)
		if err != nil || productID <= 0 {
			continue
		}
		product, err := s.catalog.GetProduct(ctx, tenantID, productID)
		if err != nil {
			return nil, err
		}
		out = append(out, product)
	}
	return out, nil
}

func labelProductMap(product *masterdata.ProductDTO) map[string]any {
	spec := ""
	if product.Spec != nil {
		spec = strings.TrimSpace(*product.Spec)
	}
	barcode := strings.TrimSpace(product.Code)
	if product.BarcodeDefault != nil && strings.TrimSpace(*product.BarcodeDefault) != "" {
		barcode = strings.TrimSpace(*product.BarcodeDefault)
	}
	brand, model, category := "", "", ""
	if product.Brand != nil {
		brand = strings.TrimSpace(*product.Brand)
	}
	if product.Model != nil {
		model = strings.TrimSpace(*product.Model)
	}
	if product.CategoryName != nil {
		category = strings.TrimSpace(*product.CategoryName)
	}
	return map[string]any{
		"id":            product.ID,
		"code":          product.Code,
		"name":          product.Name,
		"spec":          spec,
		"model":         model,
		"brand":         brand,
		"barcode":       barcode,
		"unit_name":     product.BaseUnitName,
		"category_name": category,
		"product_type":  product.ProductType,
		"track_batch":   product.TrackBatch,
		"track_serial":  product.TrackSerial,
	}
}

func parseLabelProductIDs(raw []string) ([]int64, error) {
	out := make([]int64, 0, len(raw))
	for _, item := range raw {
		id, err := strconv.ParseInt(strings.TrimSpace(item), 10, 64)
		if err != nil || id <= 0 {
			return nil, apperr.Validation("product_ids must contain positive integer ids")
		}
		out = append(out, id)
	}
	return out, nil
}

func labelProductsFingerprint(products []*masterdata.ProductDTO) string {
	var b strings.Builder
	for _, product := range products {
		b.WriteString(product.ID)
		b.WriteByte('|')
		b.WriteString(product.Code)
		b.WriteByte('|')
		b.WriteString(product.Name)
		b.WriteByte('|')
		if product.Spec != nil {
			b.WriteString(*product.Spec)
		}
		b.WriteByte('|')
		if product.BarcodeDefault != nil {
			b.WriteString(*product.BarcodeDefault)
		}
		b.WriteByte(';')
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

func clonePrintData(base map[string]any) map[string]any {
	out := make(map[string]any, len(base)+2)
	for key, value := range base {
		out[key] = value
	}
	return out
}

func labelFileName(docType string, doc *purchasing.DocumentDTO, products []*masterdata.ProductDTO) string {
	base := strings.ToLower(docType)
	if doc != nil && strings.TrimSpace(doc.DocNo) != "" {
		base += "-" + doc.DocNo
	} else if len(products) == 1 {
		base += "-" + products[0].Code
	}
	base = strings.NewReplacer("/", "-", "\\", "-", ":", "-", " ", "_").Replace(base)
	return base + ".pdf"
}
