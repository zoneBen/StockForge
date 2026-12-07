package printing

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"unicode"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/modules/finance"
	"stockforge/server/internal/modules/masterdata"
	"stockforge/server/internal/modules/purchasing"
)

// MaxPDFBytes caps the base64 PDF in the M2 render response.
const MaxPDFBytes = 25 << 20

// Production document types (M3). They live in biz_document but are served by
// the manufacturing module rather than the purchasing document service.
const (
	DocTypeProductionIssue   = "PRODUCTION_ISSUE"
	DocTypeProductionReturn  = "PRODUCTION_RETURN"
	DocTypeProductionReceipt = "PRODUCTION_RECEIPT"
)

// Retail ticket document types. The purchasing/meta registries own their full
// behaviour; these constants and the explicit supportedDocType cases keep the
// printing module buildable and testable before/without those registrations.
const (
	DocTypeRetailSale   = "RETAIL_SALE"
	DocTypeRetailReturn = "RETAIL_RETURN"
)

// DocTypePartnerStatement is the monthly partner statement. It is printed from
// the finance statement snapshot rather than a purchasing document.
const DocTypePartnerStatement = "PARTNER_STATEMENT"

// Product label document types. Each scene owns its own template collection so
// outbound, inbound and bare product labels can be designed independently.
const (
	DocTypeLabelSalesOrder      = "LABEL_SALES_ORDER"
	DocTypeLabelSalesDelivery   = "LABEL_SALES_DELIVERY"
	DocTypeLabelPurchaseReceipt = "LABEL_PURCHASE_RECEIPT"
	DocTypeLabelProduct         = "LABEL_PRODUCT"
)

// IsLabelDocType reports whether docType is a product-label template type.
func IsLabelDocType(docType string) bool {
	switch strings.ToUpper(strings.TrimSpace(docType)) {
	case DocTypeLabelSalesOrder, DocTypeLabelSalesDelivery,
		DocTypeLabelPurchaseReceipt, DocTypeLabelProduct:
		return true
	default:
		return false
	}
}

// ProductionDocuments is the manufacturing port used to print issue/return/
// receipt documents without coupling printing to manufacturing internals.
type ProductionDocuments interface {
	GetProductionDocument(ctx context.Context, tenantID int64, caps *authx.Capabilities, docType string, id int64) (*purchasing.DocumentDTO, error)
}

func supportedDocType(docType string) bool {
	switch strings.ToUpper(strings.TrimSpace(docType)) {
	case DocTypeProductionIssue, DocTypeProductionReturn, DocTypeProductionReceipt,
		DocTypeRetailSale, DocTypeRetailReturn, DocTypePartnerStatement,
		DocTypeReceipt, DocTypePayment,
		DocTypeLabelSalesOrder, DocTypeLabelSalesDelivery,
		DocTypeLabelPurchaseReceipt, DocTypeLabelProduct:
		return true
	default:
		return purchasing.SupportedDocType(docType)
	}
}

func policyResourceFor(docType string) string {
	switch strings.ToUpper(strings.TrimSpace(docType)) {
	case DocTypeProductionIssue, DocTypeProductionReturn, DocTypeProductionReceipt:
		return "manufacturing.work_order"
	case DocTypePartnerStatement:
		// Partner statements are finance AR/AP data.
		return "finance.ar_ap"
	case DocTypeReceipt, DocTypePayment:
		return "finance.payment"
	case DocTypeLabelSalesOrder:
		return "sales.sales_order"
	case DocTypeLabelSalesDelivery:
		return "sales.sales_delivery"
	case DocTypeLabelPurchaseReceipt:
		return purchasing.PolicyResourceFor(purchasing.DocTypePurchaseReceipt)
	case DocTypeLabelProduct:
		return "masterdata.product"
	default:
		return purchasing.PolicyResourceFor(docType)
	}
}

// Service implements template CRUD, bindings, preview, render and logs.
type Service struct {
	store           *Store
	docs            *purchasing.Service
	prodDocs        ProductionDocuments
	catalog         *masterdata.Service
	renderer        PDFRenderer
	now             clock.Clock
	logger          *slog.Logger
	archiveDir      string
	sealLoader      func(ctx context.Context, tenantID, fileID int64) ([]byte, error)
	statementLoader StatementLoader
	payments        PaymentDocuments
}

// NewService wires the printing use cases.
func NewService(store *Store, docs *purchasing.Service, catalog *masterdata.Service, renderer PDFRenderer, now clock.Clock, logger *slog.Logger) *Service {
	if now == nil {
		now = clock.System{}
	}
	return &Service{store: store, docs: docs, catalog: catalog, renderer: renderer, now: now, logger: logger}
}

// SetProductionDocuments wires the manufacturing print adapter after the
// manufacturing service is constructed (avoids a package cycle).
func (s *Service) SetProductionDocuments(prodDocs ProductionDocuments) {
	if s != nil {
		s.prodDocs = prodDocs
	}
}

// SetSealLoader wires the tenant file reader used to print the company seal.
func (s *Service) SetSealLoader(loader func(ctx context.Context, tenantID, fileID int64) ([]byte, error)) {
	if s != nil {
		s.sealLoader = loader
	}
}

// SetArchiveDir configures the permanent print-archive directory. When empty,
// archiving is skipped (useful for unit tests that construct the service
// directly); the server always sets this from print.archive_dir.
func (s *Service) SetArchiveDir(dir string) {
	if s != nil {
		s.archiveDir = strings.TrimSpace(dir)
	}
}

// TemplateDTO is the client-facing template.
type TemplateDTO struct {
	ID             string        `json:"id"`
	Code           string        `json:"code"`
	Name           string        `json:"name"`
	DocType        string        `json:"doc_type"`
	Engine         string        `json:"engine"`
	Status         string        `json:"status"`
	CurrentVersion int           `json:"current_version"`
	IsDefault      bool          `json:"is_default"`
	PageSize       string        `json:"page_size"`
	Orientation    string        `json:"orientation"`
	DefaultPrinter string        `json:"default_printer,omitempty"`
	Model          TemplateModel `json:"model"`
	TermsID        *string       `json:"terms_id"`
	TermsName      string        `json:"terms_name"`
	CreatedBy      string        `json:"created_by"`
	CreatedAt      string        `json:"created_at"`
	UpdatedAt      string        `json:"updated_at"`
}

// TemplateInput creates a template.
type TemplateInput struct {
	Code           string         `json:"code"`
	Name           string         `json:"name"`
	DocType        string         `json:"doc_type"`
	Engine         string         `json:"engine,omitempty"`
	Status         string         `json:"status,omitempty"`
	IsDefault      bool           `json:"is_default,omitempty"`
	Model          *TemplateModel `json:"model"`
	TermsID        string         `json:"terms_id,omitempty"`
	DefaultPrinter string         `json:"default_printer,omitempty"`
	ChangeNote     string         `json:"change_note,omitempty"`
}

// TemplateUpdate updates a template. A model change always creates a version.
// TermsID and DefaultPrinter are pointers so nil keeps the current value and
// "" clears it.
type TemplateUpdate struct {
	Name           string         `json:"name,omitempty"`
	Status         string         `json:"status,omitempty"`
	IsDefault      *bool          `json:"is_default,omitempty"`
	Model          *TemplateModel `json:"model,omitempty"`
	TermsID        *string        `json:"terms_id,omitempty"`
	DefaultPrinter *string        `json:"default_printer,omitempty"`
	ChangeNote     string         `json:"change_note,omitempty"`
}

// BindingDTO is the client-facing binding.
type BindingDTO struct {
	ID           string  `json:"id"`
	TemplateID   string  `json:"template_id"`
	TemplateCode string  `json:"template_code"`
	TemplateName string  `json:"template_name"`
	DocType      string  `json:"doc_type"`
	PartnerID    *string `json:"partner_id"`
	PartnerType  *string `json:"partner_type"`
	Priority     int     `json:"priority"`
	IsDefault    bool    `json:"is_default"`
}

// BindingInput creates/updates a binding.
type BindingInput struct {
	TemplateID  string `json:"template_id"`
	DocType     string `json:"doc_type"`
	PartnerID   string `json:"partner_id,omitempty"`
	PartnerType string `json:"partner_type,omitempty"`
	Priority    int    `json:"priority,omitempty"`
	IsDefault   bool   `json:"is_default,omitempty"`
}

// RenderInput is one print request.
type RenderInput struct {
	DocType    string
	DocID      string
	TemplateID string
	Copies     int
	IP         string
	Device     string
	// Force bypasses the renderer cache so changed company/partner/terms data
	// is reflected without waiting for a template version bump.
	Force bool
	// TriggerSource records where the render came from (DESKTOP, MOBILE,
	// SERVER, API, BATCH). It is stored on the print log.
	TriggerSource string
	// ProductIDs selects the products for a label template. Omit to label every
	// line of the source document.
	ProductIDs []string
}

// RenderDTO is the M2 render response (base64 PDF is acceptable for M2).
type RenderDTO struct {
	FileName        string `json:"file_name"`
	ContentType     string `json:"content_type"`
	SHA256          string `json:"sha256"`
	SizeBytes       int64  `json:"size_bytes"`
	PDFBase64       string `json:"pdf_base64"`
	PageCount       *int   `json:"page_count"`
	TemplateID      string `json:"template_id"`
	TemplateVersion int    `json:"template_version"`
	// PaperName is the template's default Windows printer form, if configured.
	// The print queue uses it unless the caller overrides the paper.
	PaperName string `json:"paper_name,omitempty"`
	Cached    bool   `json:"cached"`
}

// PreviewDTO is returned by template preview. Exactly one of HTML/PDFBase64
// is populated.
type PreviewDTO struct {
	FileName        string  `json:"file_name"`
	ContentType     string  `json:"content_type"`
	HTML            *string `json:"html,omitempty"`
	PDFBase64       *string `json:"pdf_base64,omitempty"`
	SHA256          string  `json:"sha256,omitempty"`
	SizeBytes       int64   `json:"size_bytes,omitempty"`
	TemplateID      string  `json:"template_id"`
	TemplateVersion int     `json:"template_version"`
}

// LogDTO is one print log row.
type LogDTO struct {
	ID              string `json:"id"`
	UserID          string `json:"user_id"`
	UserName        string `json:"user_name"`
	TemplateID      string `json:"template_id"`
	TemplateName    string `json:"template_name"`
	TemplateVersion int    `json:"template_version"`
	DocType         string `json:"doc_type"`
	DocID           string `json:"doc_id"`
	DocNo           string `json:"doc_no"`
	Copies          int    `json:"copies"`
	PageCount       *int   `json:"page_count"`
	Result          string `json:"result"`
	ErrorMessage    string `json:"error_message,omitempty"`
	IP              string `json:"ip,omitempty"`
	Device          string `json:"device,omitempty"`
	FileName        string `json:"file_name,omitempty"`
	FilePath        string `json:"file_path,omitempty"`
	TriggerSource   string `json:"trigger_source,omitempty"`
	SHA256          string `json:"sha256,omitempty"`
	SizeBytes       int64  `json:"size_bytes,omitempty"`
	CreatedAt       string `json:"created_at"`
}

// ListTemplates returns templates for a doc type.
func (s *Service) ListTemplates(ctx context.Context, tenantID int64, docType string) ([]TemplateDTO, error) {
	if docType != "" && !supportedDocType(docType) {
		return nil, apperr.Validation("unsupported doc_type: " + docType)
	}
	list, err := s.store.ListTemplates(ctx, tenantID, docType)
	if err != nil {
		return nil, internal(err)
	}
	out := make([]TemplateDTO, 0, len(list))
	for _, t := range list {
		out = append(out, toTemplateDTO(t))
	}
	return out, nil
}

// GetTemplate returns one template.
func (s *Service) GetTemplate(ctx context.Context, tenantID, id int64) (*TemplateDTO, error) {
	t, err := s.store.GetTemplate(ctx, tenantID, id)
	if err != nil {
		return nil, mapStoreError(err)
	}
	out := toTemplateDTO(*t)
	return &out, nil
}

// CreateTemplate creates a template and its version 1 snapshot.
func (s *Service) CreateTemplate(ctx context.Context, actor audit.Actor, in TemplateInput) (*TemplateDTO, error) {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	in.DocType = strings.ToUpper(strings.TrimSpace(in.DocType))
	if in.Code == "" || len(in.Code) > 64 {
		return nil, apperr.Validation("code is required and must be <= 64 characters")
	}
	if in.Name == "" || len(in.Name) > 128 {
		return nil, apperr.Validation("name is required and must be <= 128 characters")
	}
	if !supportedDocType(in.DocType) {
		return nil, apperr.Validation("unsupported doc_type: " + in.DocType)
	}
	engine := strings.ToUpper(strings.TrimSpace(in.Engine))
	if engine == "" {
		engine = EngineHTML
	}
	if engine != EngineHTML {
		return nil, apperr.Validation("only the HTML engine is supported")
	}
	status := normalizeStatus(in.Status)
	if status == "" {
		status = StatusActive
	}
	if !validStatus(status) {
		return nil, apperr.Validation("status must be DRAFT, ACTIVE or INACTIVE")
	}
	if in.Model == nil {
		return nil, apperr.Validation("model is required")
	}
	if err := in.Model.Validate(); err != nil {
		return nil, apperr.Validation(err.Error())
	}
	termsID, err := s.resolveTermsID(ctx, actor.TenantID, in.TermsID)
	if err != nil {
		return nil, err
	}
	defaultPrinter, err := normalizeDefaultPrinter(in.DefaultPrinter)
	if err != nil {
		return nil, err
	}
	t := &Template{
		ID:             s.store.ids.Next(),
		TenantID:       actor.TenantID,
		Code:           in.Code,
		Name:           in.Name,
		DocType:        in.DocType,
		Engine:         engine,
		Model:          *in.Model,
		PageSize:       in.Model.Page.Size,
		Orientation:    in.Model.Page.Orientation,
		DefaultPrinter: defaultPrinter,
		Status:         status,
		CurrentVersion: 1,
		IsDefault:      in.IsDefault,
		TermsID:        termsID,
		CreatedBy:      actor.UserID,
	}
	if status != StatusActive {
		t.IsDefault = false
	}
	if err := s.store.InsertTemplate(ctx, actor, t); err != nil {
		return nil, mapStoreError(err)
	}
	out := toTemplateDTO(*t)
	return &out, nil
}

// UpdateTemplate saves a new version and reapplies default/binding rules.
func (s *Service) UpdateTemplate(ctx context.Context, actor audit.Actor, id int64, in TemplateUpdate) (*TemplateDTO, error) {
	current, err := s.store.GetTemplate(ctx, actor.TenantID, id)
	if err != nil {
		return nil, mapStoreError(err)
	}
	before := *current
	if name := strings.TrimSpace(in.Name); name != "" {
		if len(name) > 128 {
			return nil, apperr.Validation("name must be <= 128 characters")
		}
		current.Name = name
	}
	if raw := strings.TrimSpace(in.Status); raw != "" {
		status := normalizeStatus(raw)
		if !validStatus(status) {
			return nil, apperr.Validation("status must be DRAFT, ACTIVE or INACTIVE")
		}
		current.Status = status
	}
	if in.Model != nil {
		if err := in.Model.Validate(); err != nil {
			return nil, apperr.Validation(err.Error())
		}
		current.Model = *in.Model
		current.PageSize = in.Model.Page.Size
		current.Orientation = in.Model.Page.Orientation
	}
	if in.IsDefault != nil {
		current.IsDefault = *in.IsDefault
	}
	if in.TermsID != nil {
		termsID, err := s.resolveTermsID(ctx, actor.TenantID, *in.TermsID)
		if err != nil {
			return nil, err
		}
		current.TermsID = termsID
	}
	if in.DefaultPrinter != nil {
		defaultPrinter, err := normalizeDefaultPrinter(*in.DefaultPrinter)
		if err != nil {
			return nil, err
		}
		current.DefaultPrinter = defaultPrinter
	}
	if current.Status != StatusActive {
		current.IsDefault = false
	}
	// Every PUT writes a version snapshot so the print log can always resolve
	// the exact model that was used.
	current.CurrentVersion++
	current.CreatedBy = actor.UserID
	if err := s.store.UpdateTemplate(ctx, actor, current, before, in.ChangeNote); err != nil {
		return nil, mapStoreError(err)
	}
	out := toTemplateDTO(*current)
	return &out, nil
}

// ListBindings returns bindings for a doc type.
func (s *Service) ListBindings(ctx context.Context, tenantID int64, docType string) ([]BindingDTO, error) {
	list, err := s.store.ListBindings(ctx, tenantID, docType)
	if err != nil {
		return nil, internal(err)
	}
	out := make([]BindingDTO, 0, len(list))
	for _, b := range list {
		out = append(out, toBindingDTO(b))
	}
	return out, nil
}

// CreateBinding creates a template binding.
func (s *Service) CreateBinding(ctx context.Context, actor audit.Actor, in BindingInput) (*BindingDTO, error) {
	b, err := s.validateBinding(ctx, actor.TenantID, in)
	if err != nil {
		return nil, err
	}
	b.ID = 0
	if err := s.store.InsertBinding(ctx, actor, b); err != nil {
		return nil, mapStoreError(err)
	}
	out := toBindingDTO(*b)
	return &out, nil
}

// UpdateBinding replaces a binding.
func (s *Service) UpdateBinding(ctx context.Context, actor audit.Actor, id int64, in BindingInput) (*BindingDTO, error) {
	existing, err := s.store.GetBinding(ctx, actor.TenantID, id)
	if err != nil {
		return nil, mapStoreError(err)
	}
	before := *existing
	b, err := s.validateBinding(ctx, actor.TenantID, in)
	if err != nil {
		return nil, err
	}
	b.ID = existing.ID
	b.TenantID = existing.TenantID
	if err := s.store.UpdateBinding(ctx, actor, b, before); err != nil {
		return nil, mapStoreError(err)
	}
	out := toBindingDTO(*b)
	return &out, nil
}

// DeleteBinding removes a binding. It keeps the original signature and derives
// the audit actor from the request context; HTTP handlers should call
// DeleteBindingAs so the audit row carries the full actor.
func (s *Service) DeleteBinding(ctx context.Context, tenantID, id int64) error {
	return s.DeleteBindingAs(ctx, actorFromContext(ctx, tenantID), tenantID, id)
}

// DeleteBindingAs removes a binding and writes its audit row atomically.
func (s *Service) DeleteBindingAs(ctx context.Context, actor audit.Actor, tenantID, id int64) error {
	if err := s.store.DeleteBinding(ctx, actor, tenantID, id); err != nil {
		return mapStoreError(err)
	}
	return nil
}

// DeleteTemplate soft-deletes a template and writes its audit row.
func (s *Service) DeleteTemplate(ctx context.Context, actor audit.Actor, tenantID, id int64) error {
	if err := s.store.DeleteTemplate(ctx, actor, tenantID, id); err != nil {
		return mapStoreError(err)
	}
	return nil
}

// actorFromContext builds an audit actor from the authenticated caller. It is
// only used by the signature-preserving DeleteBinding wrapper; the HTTP layer
// passes a fully populated actor to the *As methods.
func actorFromContext(ctx context.Context, tenantID int64) audit.Actor {
	ac := authx.FromContext(ctx)
	out := audit.Actor{TenantID: tenantID}
	if ac != nil {
		out.UserID = ac.UserID
		if out.TenantID == 0 {
			out.TenantID = ac.TenantID
		}
	}
	return out
}

func (s *Service) validateBinding(ctx context.Context, tenantID int64, in BindingInput) (*Binding, error) {
	docType := strings.ToUpper(strings.TrimSpace(in.DocType))
	if !supportedDocType(docType) {
		return nil, apperr.Validation("unsupported doc_type: " + in.DocType)
	}
	templateID, err := parseID(in.TemplateID, "template_id")
	if err != nil {
		return nil, err
	}
	t, err := s.store.GetTemplate(ctx, tenantID, templateID)
	if err != nil {
		return nil, mapStoreError(err)
	}
	if t.DocType != docType {
		return nil, apperr.Validation("template doc_type does not match binding doc_type")
	}
	var partnerID *int64
	if strings.TrimSpace(in.PartnerID) != "" {
		id, err := parseID(in.PartnerID, "partner_id")
		if err != nil {
			return nil, err
		}
		partnerID = &id
	}
	var partnerType *string
	if strings.TrimSpace(in.PartnerType) != "" {
		pt := strings.ToUpper(strings.TrimSpace(in.PartnerType))
		if !masterdata.ValidPartnerType(pt) {
			return nil, apperr.Validation("partner_type must be CUSTOMER, SUPPLIER or BOTH")
		}
		partnerType = &pt
	}
	if partnerID != nil && partnerType != nil {
		return nil, apperr.Validation("partner_id and partner_type are mutually exclusive")
	}
	priority := in.Priority
	if priority == 0 {
		priority = 100
	}
	if priority < 0 || priority > 10000 {
		return nil, apperr.Validation("priority must be between 0 and 10000")
	}
	return &Binding{
		TenantID:     tenantID,
		TemplateID:   templateID,
		TemplateCode: t.Code,
		TemplateName: t.Name,
		DocType:      docType,
		PartnerID:    partnerID,
		PartnerType:  partnerType,
		Priority:     priority,
		IsDefault:    in.IsDefault,
	}, nil
}

// Preview renders a sample or current document for a template.
func (s *Service) Preview(ctx context.Context, tenantID int64, caps *authx.Capabilities, templateID int64, docID int64, format string) (*PreviewDTO, error) {
	t, err := s.store.GetTemplate(ctx, tenantID, templateID)
	if err != nil {
		return nil, mapStoreError(err)
	}
	format = strings.ToLower(strings.TrimSpace(format))
	if format == "" {
		format = "html"
	}
	if format != "html" && format != "pdf" {
		return nil, apperr.Validation("format must be html or pdf")
	}
	company, err := s.store.CompanyProfile(ctx, tenantID)
	if err != nil {
		return nil, internal(err)
	}
	seal, err := s.loadSeal(ctx, tenantID, company)
	if err != nil {
		return nil, err
	}
	logo, err := s.loadLogo(ctx, tenantID, company)
	if err != nil {
		return nil, err
	}
	assets, err := s.loadCompanyAssets(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	terms, err := s.loadTermsForTemplate(ctx, tenantID, t)
	if err != nil {
		return nil, internal(err)
	}
	docType := t.DocType
	docVersion := "sample"
	var data map[string]any
	switch {
	case docType == DocTypePartnerStatement && docID > 0:
		if s.statementLoader == nil {
			return nil, apperr.Internal("statement loader is not configured")
		}
		st, err := s.statementLoader(ctx, tenantID, caps, docID)
		if err != nil {
			return nil, err
		}
		if st == nil {
			return nil, apperr.NotFound("partner statement not found")
		}
		docVersion = st.GeneratedAt
		data = buildStatementData(company, terms, st, displayName(caps), PageInfo{Current: 1, Total: 1}, s.now.Now())
	case docType == DocTypePartnerStatement:
		data = SampleData(company, terms, displayName(caps), docType, s.now.Now())
	case IsLabelDocType(docType):
		// Label templates are designed against one sample product; batch
		// rendering happens through /print/render with product_ids.
		data = SampleData(company, terms, displayName(caps), docType, s.now.Now())
	case isPaymentDocType(docType) && docID > 0:
		payment, doc, err := s.loadPayment(ctx, tenantID, caps, docType, docID)
		if err != nil {
			return nil, err
		}
		docVersion = payment.CreatedAt
		data = buildPaymentPrintData(company, terms, s.paymentPartner(ctx, tenantID, caps, payment), doc, payment, displayName(caps), PageInfo{Current: 1, Total: 1}, s.now.Now())
	case isPaymentDocType(docType):
		data = PaymentSampleData(company, terms, displayName(caps), docType, s.now.Now())
	case docID > 0:
		doc, err := s.loadDocument(ctx, tenantID, caps, docType, docID)
		if err != nil {
			return nil, err
		}
		docVersion = doc.UpdatedAt
		partner, _, _ := s.loadPartner(ctx, tenantID, caps, doc)
		data = buildPrintData(company, terms, partner, doc, displayName(caps), PageInfo{Current: 1, Total: 1}, s.now.Now())
	default:
		data = SampleData(company, terms, displayName(caps), docType, s.now.Now())
	}
	resource := policyResourceFor(docType)
	ApplyMasking(data, caps, resource)
	attachSealImage(data, seal)
	attachLogoImage(data, logo)
	attachCompanyAssets(data, assets)
	htmlDoc, err := RenderHTML(&t.Model, data)
	if err != nil {
		return nil, apperr.Validation(err.Error())
	}
	out := &PreviewDTO{
		FileName:        previewFileName(t, docID),
		ContentType:     "text/html; charset=utf-8",
		TemplateID:      idString(t.ID),
		TemplateVersion: t.CurrentVersion,
	}
	if format == "html" {
		out.HTML = &htmlDoc
		out.SizeBytes = int64(len(htmlDoc))
		sum := sha256.Sum256([]byte(htmlDoc))
		out.SHA256 = hex.EncodeToString(sum[:])
		return out, nil
	}
	if !s.rendererAvailable() {
		return nil, rendererUnavailable()
	}
	key := cacheKey(tenantID, t, idString(docID), docVersion, MaskingFingerprint(caps, resource))
	if terms != nil {
		key += "|" + termsFingerprint(terms)
	}
	if fingerprint := sealFingerprint(seal); fingerprint != "" {
		key += "|" + fingerprint
	}
	if fingerprint := logoFingerprint(logo); fingerprint != "" {
		key += "|" + fingerprint
	}
	if fingerprint := companyAssetFingerprint(assets); fingerprint != "" {
		key += "|" + fingerprint
	}
	result, err := s.renderer.Render(ctx, key, htmlDoc)
	if err != nil {
		return nil, mapRendererError(err)
	}
	result.Data, err = sealPDFIfNeeded(t.Model.Seal, seal, result.Data, t.Model.Page)
	if err != nil {
		return nil, err
	}
	result.Data, err = stampLayers(ctx, tenantID, &t.Model, data, seal, result.Data)
	if err != nil {
		return nil, err
	}
	if len(result.Data) > MaxPDFBytes {
		return nil, apperr.Internal("rendered PDF exceeds the response size limit")
	}
	sum := sha256.Sum256(result.Data)
	b64 := base64.StdEncoding.EncodeToString(result.Data)
	out.ContentType = "application/pdf"
	out.HTML = nil
	out.PDFBase64 = &b64
	out.SHA256 = hex.EncodeToString(sum[:])
	out.SizeBytes = int64(len(result.Data))
	out.FileName = previewFileName(t, docID) + ".pdf"
	return out, nil
}

// Render renders a document to PDF, reusing the cache when possible and always
// writing a doc_print_log row (success or failure).
func (s *Service) Render(ctx context.Context, tenantID int64, caps *authx.Capabilities, actor audit.Actor, in RenderInput) (*RenderDTO, error) {
	docType := strings.ToUpper(strings.TrimSpace(in.DocType))
	if !supportedDocType(docType) {
		return nil, apperr.Validation("unsupported doc_type: " + in.DocType)
	}
	docID, err := parseID(in.DocID, "doc_id")
	if err != nil {
		return nil, err
	}
	copies := in.Copies
	if copies == 0 {
		copies = 1
	}
	if copies < 1 || copies > 99 {
		return nil, apperr.Validation("copies must be between 1 and 99")
	}
	if IsLabelDocType(docType) {
		return s.renderLabelTemplates(ctx, tenantID, caps, actor, docType, docID, copies, in)
	}
	var (
		doc         *purchasing.DocumentDTO
		payment     *finance.PaymentDTO
		statement   *StatementPrintData
		partner     *masterdata.PartnerDTO
		partnerType string
	)
	if docType == DocTypePartnerStatement {
		if s.statementLoader == nil {
			return nil, apperr.Internal("statement loader is not configured")
		}
		statement, err = s.statementLoader(ctx, tenantID, caps, docID)
		if err != nil {
			return nil, err
		}
		if statement == nil {
			return nil, apperr.NotFound("partner statement not found")
		}
		partnerType = statement.PartnerType
	} else if isPaymentDocType(docType) {
		payment, doc, err = s.loadPayment(ctx, tenantID, caps, docType, docID)
		if err != nil {
			return nil, err
		}
		partner = s.paymentPartner(ctx, tenantID, caps, payment)
		partnerType = masterdata.PartnerCustomer
		if docType == DocTypePayment {
			partnerType = masterdata.PartnerSupplier
		}
	} else {
		doc, err = s.loadDocument(ctx, tenantID, caps, docType, docID)
		if err != nil {
			return nil, err
		}
		partner, partnerType, _ = s.loadPartner(ctx, tenantID, caps, doc)
	}

	var t *Template
	if strings.TrimSpace(in.TemplateID) != "" {
		templateID, err := parseID(in.TemplateID, "template_id")
		if err != nil {
			return nil, err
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
		var partnerID int64
		if statement != nil {
			partnerID = statement.PartnerID
		}
		t, err = s.resolveTemplateFor(ctx, tenantID, docType, partnerID, partnerType)
		if err != nil {
			return nil, err
		}
	}

	// Resolve the print-log identity once so both documents and statements
	// share the same failure logging path.
	logDocType, logDocID, logDocNo := docType, int64(0), ""
	if doc != nil {
		logDocType = doc.DocType
		logDocID = documentNumericID(doc)
		logDocNo = doc.DocNo
	} else if statement != nil {
		logDocID = statement.ID
		logDocNo = statementDocNo(statement)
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
	var data map[string]any
	switch {
	case statement != nil:
		data = buildStatementData(company, terms, statement, displayName(caps), PageInfo{Current: 1, Total: 1}, s.now.Now())
	case payment != nil:
		data = buildPaymentPrintData(company, terms, partner, doc, payment, displayName(caps), PageInfo{Current: 1, Total: 1}, s.now.Now())
	default:
		data = buildPrintData(company, terms, partner, doc, displayName(caps), PageInfo{Current: 1, Total: 1}, s.now.Now())
	}
	resource := policyResourceFor(docType)
	ApplyMasking(data, caps, resource)
	attachSealImage(data, seal)
	attachLogoImage(data, logo)
	attachCompanyAssets(data, assets)
	htmlDoc, err := RenderHTML(&t.Model, data)
	if err != nil {
		fail(err.Error())
		return nil, apperr.Validation(err.Error())
	}
	if !s.rendererAvailable() {
		fail(ErrRendererUnavailable.Error())
		return nil, rendererUnavailable()
	}
	docKeyID, docKeyVersion := idString(docID), ""
	if doc != nil {
		docKeyID = doc.ID
		docKeyVersion = doc.UpdatedAt
	} else if statement != nil {
		docKeyID = idString(statement.ID)
		docKeyVersion = statement.GeneratedAt
	}
	key := cacheKey(tenantID, t, docKeyID, docKeyVersion, MaskingFingerprint(caps, resource))
	if terms != nil {
		key += "|" + termsFingerprint(terms)
	}
	if fingerprint := sealFingerprint(seal); fingerprint != "" {
		key += "|" + fingerprint
	}
	if fingerprint := logoFingerprint(logo); fingerprint != "" {
		key += "|" + fingerprint
	}
	if fingerprint := companyAssetFingerprint(assets); fingerprint != "" {
		key += "|" + fingerprint
	}
	if in.Force {
		// A fresh key misses the cache even when every input hash is unchanged.
		key += "|force-" + forceNonce()
	}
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
	result.Data, err = stampLayers(ctx, tenantID, &t.Model, data, seal, result.Data)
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
	var fileName string
	if statement != nil {
		fileName = statementPDFFileName(statement)
	} else {
		fileName = pdfFileName(doc)
	}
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

// ListLogs returns the print audit trail.
func (s *Service) ListLogs(ctx context.Context, tenantID, userID int64, docType, docIDRaw, pageRaw, sizeRaw string) ([]LogDTO, int64, error) {
	page, err := httpxPagination(pageRaw, sizeRaw)
	if err != nil {
		return nil, 0, err
	}
	var docID int64
	if strings.TrimSpace(docIDRaw) != "" {
		docID, err = parseID(docIDRaw, "doc_id")
		if err != nil {
			return nil, 0, err
		}
	}
	list, total, err := s.store.ListPrintLogs(ctx, tenantID, userID, docType, docID, page.PageSize, page.Offset())
	if err != nil {
		return nil, 0, internal(err)
	}
	out := make([]LogDTO, 0, len(list))
	for _, l := range list {
		out = append(out, toLogDTO(l))
	}
	return out, total, nil
}

func (s *Service) loadDocument(ctx context.Context, tenantID int64, caps *authx.Capabilities, docType string, docID int64) (*purchasing.DocumentDTO, error) {
	switch strings.ToUpper(strings.TrimSpace(docType)) {
	case DocTypeProductionIssue, DocTypeProductionReturn, DocTypeProductionReceipt:
		if s.prodDocs == nil {
			return nil, apperr.Internal("production document service is not configured")
		}
		doc, err := s.prodDocs.GetProductionDocument(ctx, tenantID, caps, docType, docID)
		if err != nil {
			return nil, err
		}
		if doc.DocType != docType {
			return nil, apperr.Validation("doc_id does not belong to doc_type " + docType)
		}
		return doc, nil
	}
	if s.docs == nil {
		return nil, apperr.Internal("document service is not configured")
	}
	code, ok := purchasing.PermissionFor(docType, "view")
	if !ok {
		return nil, apperr.Validation("unsupported doc_type: " + docType)
	}
	if caps == nil || !caps.Has(code) {
		return nil, apperr.Forbidden("missing permission: " + code)
	}
	doc, err := s.docs.Get(ctx, tenantID, caps, docID)
	if err != nil {
		return nil, err
	}
	if doc.DocType != docType {
		return nil, apperr.Validation("doc_id does not belong to doc_type " + docType)
	}
	return doc, nil
}

func (s *Service) loadPartner(ctx context.Context, tenantID int64, caps *authx.Capabilities, doc *purchasing.DocumentDTO) (*masterdata.PartnerDTO, string, error) {
	if doc == nil || doc.Partner == nil || s.catalog == nil {
		return nil, "", nil
	}
	id, err := strconv.ParseInt(doc.Partner.ID, 10, 64)
	if err != nil || id <= 0 {
		return nil, "", nil
	}
	partner, err := s.catalog.GetPartner(ctx, tenantID, caps, id)
	if err != nil {
		// The document passed its own data scope; a partner hidden by a
		// narrower partner scope still lets the document print with the name
		// embedded in the document DTO.
		if s.logger != nil {
			s.logger.Debug("print partner not visible", slog.Int64("partner_id", id), slog.Any("error", err))
		}
		return nil, "", err
	}
	return partner, partner.PartnerType, nil
}

// resolveTemplate is the document wrapper around resolveTemplateFor. It keeps
// the existing call shape for purchasing documents while statements resolve
// their partner without a DocumentDTO.
func (s *Service) resolveTemplate(ctx context.Context, tenantID int64, docType string, doc *purchasing.DocumentDTO, partnerType string) (*Template, error) {
	var partnerID int64
	if doc != nil && doc.Partner != nil {
		if id, err := strconv.ParseInt(doc.Partner.ID, 10, 64); err == nil && id > 0 {
			partnerID = id
		}
	}
	return s.resolveTemplateFor(ctx, tenantID, docType, partnerID, partnerType)
}

// resolveTemplateFor applies partner, partner-type, default-binding, default
// template and first-active-template precedence for any print source.
func (s *Service) resolveTemplateFor(ctx context.Context, tenantID int64, docType string, partnerID int64, partnerType string) (*Template, error) {
	if partnerID > 0 {
		if t, err := s.store.ResolvePartnerBinding(ctx, tenantID, docType, partnerID); err == nil {
			return t, nil
		} else if !errors.Is(err, ErrNotFound) {
			return nil, internal(err)
		}
	}
	if partnerType != "" {
		if t, err := s.store.ResolvePartnerTypeBinding(ctx, tenantID, docType, partnerType); err == nil {
			return t, nil
		} else if !errors.Is(err, ErrNotFound) {
			return nil, internal(err)
		}
	}
	if t, err := s.store.ResolveDefaultBinding(ctx, tenantID, docType); err == nil {
		return t, nil
	} else if !errors.Is(err, ErrNotFound) {
		return nil, internal(err)
	}
	if t, err := s.store.DefaultTemplate(ctx, tenantID, docType); err == nil {
		return t, nil
	} else if !errors.Is(err, ErrNotFound) {
		return nil, internal(err)
	}
	if t, err := s.store.FirstActiveTemplate(ctx, tenantID, docType); err == nil {
		return t, nil
	} else if !errors.Is(err, ErrNotFound) {
		return nil, internal(err)
	}
	return nil, apperr.NotFound("no active print template for doc_type " + docType)
}

func (s *Service) rendererAvailable() bool {
	return s.renderer != nil && s.renderer.Available()
}

func (s *Service) logFailure(ctx context.Context, tenantID int64, actor audit.Actor, t *Template, doc *purchasing.DocumentDTO, copies int, in RenderInput, result, message string) {
	if doc == nil {
		return
	}
	s.logFailureRef(ctx, tenantID, actor, t, doc.DocType, documentNumericID(doc), doc.DocNo, copies, in, result, message)
}

// logFailureRef writes a failure row for either a purchasing document or a
// partner statement. The caller resolves the identity fields in advance.
func (s *Service) logFailureRef(ctx context.Context, tenantID int64, actor audit.Actor, t *Template, docType string, docID int64, docNo string, copies int, in RenderInput, result, message string) {
	if t == nil {
		return
	}
	entry := PrintLog{
		TenantID: tenantID, UserID: actor.UserID, TemplateID: t.ID,
		TemplateVersion: t.CurrentVersion, DocType: docType, DocID: docID,
		DocNo: docNo, Copies: copies, Result: result,
		ErrorMessage: truncate(message, 500), IP: in.IP, Device: in.Device,
		TriggerSource: normalizeTriggerSource(in.TriggerSource),
	}
	if err := s.store.InsertPrintLog(ctx, entry); err != nil && s.logger != nil {
		s.logger.Error("could not write failed print log", slog.Any("error", err))
	}
}

func cacheKey(tenantID int64, t *Template, docID, updatedAt, maskingFingerprint string) string {
	raw := fmt.Sprintf("%d|%d|%d|%s|%s|%s", tenantID, t.ID, t.CurrentVersion, docID, updatedAt, maskingFingerprint)
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func previewFileName(t *Template, docID int64) string {
	if docID > 0 {
		return "preview_" + t.Code + "_" + idString(docID)
	}
	return "preview_" + t.Code + "_sample"
}

func pdfFileName(doc *purchasing.DocumentDTO) string {
	partner := "无往来单位"
	if doc.Partner != nil && strings.TrimSpace(doc.Partner.Name) != "" {
		partner = doc.Partner.Name
	}
	date := strings.ReplaceAll(doc.DocDate, "-", "")
	name := fmt.Sprintf("%s_%s_%s_%s.pdf", docTypeName(doc.DocType), doc.DocNo, partner, date)
	return sanitizeFileName(name)
}

func sanitizeFileName(name string) string {
	name = strings.Map(func(r rune) rune {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|', '\n', '\r', '\t':
			return '-'
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" {
		return "document.pdf"
	}
	runes := []rune(name)
	if len(runes) > 160 {
		name = string(runes[:160])
	}
	return name
}

func toTemplateDTO(t Template) TemplateDTO {
	out := TemplateDTO{
		ID: idString(t.ID), Code: t.Code, Name: t.Name, DocType: t.DocType,
		Engine: t.Engine, Status: t.Status, CurrentVersion: t.CurrentVersion,
		IsDefault: t.IsDefault, PageSize: t.PageSize, Orientation: t.Orientation,
		DefaultPrinter: t.DefaultPrinter,
		Model:          t.Model, TermsName: t.TermsName, CreatedBy: idString(t.CreatedBy),
		CreatedAt: t.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: t.UpdatedAt.UTC().Format(time.RFC3339),
	}
	if t.TermsID != nil {
		id := idString(*t.TermsID)
		out.TermsID = &id
	}
	return out
}

// maxPrinterNameLength matches doc_template.default_printer / doc_print_job
// printer_name (VARCHAR(128)).
const maxPrinterNameLength = 128

// normalizeDefaultPrinter trims the configured printer name and rejects values
// that could not be passed safely to a native print command.
func normalizeDefaultPrinter(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if len(value) > maxPrinterNameLength {
		return "", apperr.Validation("default_printer must be <= 128 characters")
	}
	for _, r := range value {
		if unicode.IsControl(r) {
			return "", apperr.Validation("default_printer contains invalid control characters")
		}
	}
	return value, nil
}

func toBindingDTO(b Binding) BindingDTO {
	out := BindingDTO{
		ID: idString(b.ID), TemplateID: idString(b.TemplateID),
		TemplateCode: b.TemplateCode, TemplateName: b.TemplateName,
		DocType: b.DocType, Priority: b.Priority, IsDefault: b.IsDefault,
	}
	if b.PartnerID != nil {
		s := idString(*b.PartnerID)
		out.PartnerID = &s
	}
	if b.PartnerType != nil {
		s := *b.PartnerType
		out.PartnerType = &s
	}
	return out
}

func toLogDTO(l PrintLog) LogDTO {
	return LogDTO{
		ID: idString(l.ID), UserID: idString(l.UserID), UserName: l.UserName,
		TemplateID: idString(l.TemplateID), TemplateName: l.TemplateName,
		TemplateVersion: l.TemplateVersion, DocType: l.DocType,
		DocID: idString(l.DocID), DocNo: l.DocNo, Copies: l.Copies,
		PageCount: l.PageCount, Result: l.Result, ErrorMessage: l.ErrorMessage,
		IP: l.IP, Device: l.Device, FileName: l.FileName, FilePath: l.FilePath,
		TriggerSource: l.TriggerSource, SHA256: l.SHA256, SizeBytes: l.SizeBytes,
		CreatedAt: l.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func normalizeStatus(raw string) string {
	return strings.ToUpper(strings.TrimSpace(raw))
}

func validStatus(status string) bool {
	switch status {
	case StatusDraft, StatusActive, StatusInactive:
		return true
	default:
		return false
	}
}

func parseID(raw, field string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, apperr.Validation(field + " must be a positive integer string")
	}
	return id, nil
}

func idString(id int64) string { return strconv.FormatInt(id, 10) }

func documentNumericID(doc *purchasing.DocumentDTO) int64 {
	if doc == nil {
		return 0
	}
	id, err := strconv.ParseInt(strings.TrimSpace(doc.ID), 10, 64)
	if err != nil {
		return 0
	}
	return id
}

func displayName(caps *authx.Capabilities) string {
	if caps == nil || strings.TrimSpace(caps.DisplayName) == "" {
		return "系统"
	}
	return caps.DisplayName
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

func mapStoreError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrNotFound):
		return apperr.NotFound("print template or binding not found")
	case errors.Is(err, ErrDuplicateCode):
		return apperr.Conflict("template code already exists")
	default:
		return internal(err)
	}
}

func mapRendererError(err error) error {
	if errors.Is(err, ErrRendererUnavailable) {
		return rendererUnavailable()
	}
	return apperr.Internal("PDF rendering failed").WithCause(err)
}

func rendererUnavailable() *apperr.Error {
	return apperr.RendererUnavailable("PDF renderer is unavailable; configure STOCKFORGE_PRINT_BROWSER_PATH with a Chrome/Edge executable")
}

func internal(err error) *apperr.Error {
	return apperr.Internal("internal server error").WithCause(err)
}

// httpxPagination is a tiny indirection so printing does not depend on the
// concrete HTTP helpers beyond the shared validation rules.
type pagination struct {
	Page     int
	PageSize int
}

func (p pagination) Offset() int { return (p.Page - 1) * p.PageSize }

func httpxPagination(pageRaw, sizeRaw string) (pagination, error) {
	p := pagination{Page: 1, PageSize: 20}
	if strings.TrimSpace(pageRaw) != "" {
		n, err := strconv.Atoi(strings.TrimSpace(pageRaw))
		if err != nil || n < 1 {
			return p, apperr.Validation("page must be a positive integer")
		}
		p.Page = n
	}
	if strings.TrimSpace(sizeRaw) != "" {
		n, err := strconv.Atoi(strings.TrimSpace(sizeRaw))
		if err != nil || n < 1 {
			return p, apperr.Validation("page_size must be a positive integer")
		}
		if n > 200 {
			return p, apperr.Validation("page_size must be <= 200")
		}
		p.PageSize = n
	}
	return p, nil
}
