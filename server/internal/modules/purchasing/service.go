package purchasing

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/scope"
	"stockforge/server/internal/modules/inventory"
	"stockforge/server/internal/modules/masterdata"
)

// Service implements purchase receipt use cases.
type Service struct {
	store   *Store
	catalog Catalog
	posting *inventory.PostingService
	now     clock.Clock
	audit   *audit.Writer
}

// NewService builds the service.
func NewService(store *Store, catalog Catalog, posting *inventory.PostingService, now clock.Clock) *Service {
	if now == nil {
		now = clock.System{}
	}
	return &Service{
		store:   store,
		catalog: catalog,
		posting: posting,
		now:     now,
		audit:   audit.New(store.ids, now),
	}
}

// List returns a page of purchase receipts within the data scope.
func (s *Service) List(ctx context.Context, tenantID int64, caps *authx.Capabilities, f ListFilter, page httpx.Pagination) ([]DocumentSummaryDTO, int64, error) {
	f.DocType = strings.ToUpper(strings.TrimSpace(f.DocType))
	if f.DocType == "" {
		f.DocType = DocTypePurchaseReceipt
	}
	if f.DocType != DocTypePurchaseReceipt {
		return nil, 0, apperr.Validation("only PURCHASE_RECEIPT documents are supported")
	}
	f.Status = strings.ToUpper(strings.TrimSpace(f.Status))
	if f.Status != "" && !validStatus(f.Status) {
		return nil, 0, apperr.Validation("status is invalid")
	}
	warehouseIDs, wRestricted := scope.WarehouseIDs(caps, PolicyResource)
	partnerIDs, pRestricted := scope.PartnerIDs(caps, PolicyResource)
	docs, total, err := s.store.ListDocuments(ctx, tenantID, warehouseIDs, wRestricted, partnerIDs, pRestricted, f, page)
	if err != nil {
		return nil, 0, internal(err)
	}
	out := make([]DocumentSummaryDTO, 0, len(docs))
	for _, doc := range docs {
		out = append(out, toSummary(doc))
	}
	return out, total, nil
}

// Get returns one purchase receipt.
func (s *Service) Get(ctx context.Context, tenantID int64, caps *authx.Capabilities, id int64) (*DocumentDTO, error) {
	doc, err := s.store.GetDocument(ctx, s.store.db, tenantID, id, false)
	if err != nil {
		return nil, mapStoreError(err)
	}
	if err := ensureDocScope(caps, doc); err != nil {
		return nil, err
	}
	lines, err := s.store.LoadLines(ctx, s.store.db, tenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	dto := toDocumentDTO(doc, lines)
	return &dto, nil
}

// Create inserts a draft purchase receipt.
func (s *Service) Create(ctx context.Context, tenantID int64, caps *authx.Capabilities, actor audit.Actor, in DocumentInput) (*DocumentDTO, error) {
	doc, lines, err := s.prepare(ctx, tenantID, caps, in)
	if err != nil {
		return nil, err
	}
	doc.ID = s.store.NextID()
	doc.TenantID = tenantID
	doc.Status = StatusDraft
	doc.Version = 0
	doc.CreatedBy = actor.UserID
	actor.TenantID = tenantID

	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, internal(err)
	}
	defer func() { _ = tx.Rollback() }()

	docNo, err := s.store.NextDocNo(ctx, tx, tenantID, doc.DocType, doc.DocDate.Format("200601"), "CG")
	if err != nil {
		return nil, internal(err)
	}
	doc.DocNo = docNo
	if err := s.store.InsertDocument(ctx, tx, doc); err != nil {
		return nil, internal(err)
	}
	if err := s.store.InsertLines(ctx, tx, tenantID, doc.ID, doc.WarehouseID, lines); err != nil {
		return nil, internal(err)
	}
	persisted, err := s.store.GetDocument(ctx, tx, tenantID, doc.ID, false)
	if err != nil {
		return nil, internal(err)
	}
	dto := toDocumentDTO(persisted, lines)
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: audit.ActionCreate, EntityType: "biz_document", EntityID: doc.ID, After: dto,
	}); err != nil {
		return nil, internal(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, internal(err)
	}
	return &dto, nil
}

// Update replaces a draft's contents with optimistic locking.
func (s *Service) Update(ctx context.Context, tenantID int64, caps *authx.Capabilities, actor audit.Actor, id int64, in DocumentInput) (*DocumentDTO, error) {
	prepared, lines, err := s.prepare(ctx, tenantID, caps, in)
	if err != nil {
		return nil, err
	}
	actor.TenantID = tenantID

	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, internal(err)
	}
	defer func() { _ = tx.Rollback() }()

	existing, err := s.store.GetDocument(ctx, tx, tenantID, id, true)
	if err != nil {
		return nil, mapStoreError(err)
	}
	if err := ensureDocScope(caps, existing); err != nil {
		return nil, err
	}
	if existing.DocType != DocTypePurchaseReceipt {
		return nil, apperr.NotFound("document not found")
	}
	if existing.Status != StatusDraft {
		return nil, invalidState("only a draft can be edited")
	}
	if existing.Version != in.Version {
		return nil, apperr.VersionConflict("document was modified by another user")
	}

	prepared.ID = existing.ID
	prepared.TenantID = tenantID
	prepared.DocNo = existing.DocNo
	prepared.DocType = existing.DocType
	prepared.Status = StatusDraft
	prepared.CreatedBy = existing.CreatedBy
	if err := s.store.DeleteLines(ctx, tx, tenantID, id); err != nil {
		return nil, internal(err)
	}
	if err := s.store.InsertLines(ctx, tx, tenantID, id, prepared.WarehouseID, lines); err != nil {
		return nil, internal(err)
	}
	if err := s.store.UpdateContent(ctx, tx, prepared, in.Version); err != nil {
		if errors.Is(err, ErrVersionConflict) {
			return nil, apperr.VersionConflict("document was modified by another user")
		}
		return nil, internal(err)
	}
	persisted, err := s.store.GetDocument(ctx, tx, tenantID, id, false)
	if err != nil {
		return nil, internal(err)
	}
	after := toDocumentDTO(persisted, lines)
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: audit.ActionUpdate, EntityType: "biz_document", EntityID: id,
		Before: toSummary(*existing), After: after,
	}); err != nil {
		return nil, internal(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, internal(err)
	}
	return &after, nil
}

// Submit moves a draft to submitted.
func (s *Service) Submit(ctx context.Context, tenantID int64, caps *authx.Capabilities, actor audit.Actor, id int64) (*DocumentDTO, error) {
	return s.transition(ctx, tenantID, caps, actor, id, ActionSubmit)
}

// Approve posts inventory and moves submitted to approved.
func (s *Service) Approve(ctx context.Context, tenantID int64, caps *authx.Capabilities, actor audit.Actor, id int64) (*DocumentDTO, error) {
	return s.transition(ctx, tenantID, caps, actor, id, ActionApprove)
}

// Unapprove reverses inventory and moves approved to draft.
func (s *Service) Unapprove(ctx context.Context, tenantID int64, caps *authx.Capabilities, actor audit.Actor, id int64) (*DocumentDTO, error) {
	return s.transition(ctx, tenantID, caps, actor, id, ActionUnapprove)
}

// Void voids a document, reversing inventory when it was approved.
func (s *Service) Void(ctx context.Context, tenantID int64, caps *authx.Capabilities, actor audit.Actor, id int64) (*DocumentDTO, error) {
	return s.transition(ctx, tenantID, caps, actor, id, ActionVoid)
}

func (s *Service) transition(ctx context.Context, tenantID int64, caps *authx.Capabilities, actor audit.Actor, id int64, action string) (*DocumentDTO, error) {
	actor.TenantID = tenantID
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, internal(err)
	}
	defer func() { _ = tx.Rollback() }()

	doc, err := s.store.GetDocument(ctx, tx, tenantID, id, true)
	if err != nil {
		return nil, mapStoreError(err)
	}
	if err := ensureDocScope(caps, doc); err != nil {
		return nil, err
	}
	if doc.DocType != DocTypePurchaseReceipt {
		return nil, apperr.NotFound("document not found")
	}
	next, err := EnsureAction(doc.Status, action)
	if err != nil {
		return nil, err
	}
	lines, err := s.store.LoadLines(ctx, tx, tenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	before := toSummary(*doc)

	var approvedBy *int64
	var approvedAt *time.Time
	now := s.now.Now()
	switch action {
	case ActionApprove:
		if err := s.postDocument(ctx, tx, doc, lines, actor.UserID); err != nil {
			return nil, err
		}
		actorID := actor.UserID
		approvedBy = &actorID
		approvedAt = &now
	case ActionUnapprove:
		if err := s.posting.ReverseDocumentTx(ctx, tx, tenantID, doc.ID, actor.UserID); err != nil {
			return nil, mapPostingError(err)
		}
	case ActionVoid:
		if doc.Status == StatusApproved {
			if err := s.posting.ReverseDocumentTx(ctx, tx, tenantID, doc.ID, actor.UserID); err != nil {
				return nil, mapPostingError(err)
			}
		}
	}

	if err := s.store.UpdateStatus(ctx, tx, tenantID, id, next, approvedBy, approvedAt); err != nil {
		return nil, mapStoreError(err)
	}
	persisted, err := s.store.GetDocument(ctx, tx, tenantID, id, false)
	if err != nil {
		return nil, internal(err)
	}
	after := toDocumentDTO(persisted, lines)
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: auditAction(action), EntityType: "biz_document", EntityID: id,
		Before: before, After: after,
	}); err != nil {
		return nil, internal(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, internal(err)
	}
	return &after, nil
}

func (s *Service) postDocument(ctx context.Context, tx *sql.Tx, doc *Document, lines []Line, actorID int64) error {
	postingID, err := s.posting.CreatePostingTx(ctx, tx, doc.TenantID, doc.ID, s.now.Now())
	if err != nil {
		return mapPostingError(err)
	}
	postingLines := make([]inventory.PostingLine, 0, len(lines))
	for _, line := range lines {
		cost, err := CostPerBaseUnit(line.Amount, line.BaseQuantity)
		if err != nil {
			return apperr.Validation("line has an invalid base quantity")
		}
		postingLines = append(postingLines, inventory.PostingLine{
			DocumentLineID: line.ID,
			ProductID:      line.ProductID,
			SKUID:          line.SKUID,
			WarehouseID:    doc.WarehouseID,
			BaseQuantity:   line.BaseQuantity,
			UnitCost:       cost,
			ExplicitCost:   true,
			BatchNo:        line.BatchNo,
		})
	}
	return s.posting.PostTx(ctx, tx, inventory.PostingInput{
		TenantID:  doc.TenantID,
		PostingID: postingID,
		Document: inventory.PostingDocument{
			ID: doc.ID, DocNo: doc.DocNo, DocType: doc.DocType, OccurredAt: doc.DocDate,
		},
		Lines:     postingLines,
		Direction: 1,
		BizType:   doc.DocType,
		ActorID:   actorID,
	})
}

func (s *Service) prepare(ctx context.Context, tenantID int64, caps *authx.Capabilities, in DocumentInput) (*Document, []Line, error) {
	docType := strings.ToUpper(strings.TrimSpace(in.DocType))
	if docType == "" {
		docType = DocTypePurchaseReceipt
	}
	if docType != DocTypePurchaseReceipt {
		return nil, nil, apperr.Validation("only PURCHASE_RECEIPT documents are supported")
	}
	if in.DocDate.IsZero() {
		return nil, nil, apperr.Validation("doc_date is required")
	}
	if in.PartnerID <= 0 {
		return nil, nil, apperr.Validation("partner_id is required")
	}
	if in.WarehouseID <= 0 {
		return nil, nil, apperr.Validation("warehouse_id is required")
	}
	if len(in.Lines) == 0 {
		return nil, nil, apperr.Validation("at least one line is required")
	}
	if s.catalog == nil {
		return nil, nil, apperr.Internal("master data catalog is not configured")
	}
	partner, err := s.catalog.GetPartner(ctx, tenantID, caps, in.PartnerID)
	if err != nil {
		return nil, nil, err
	}
	if partner.PartnerType != masterdata.PartnerSupplier && partner.PartnerType != masterdata.PartnerBoth {
		return nil, nil, apperr.Validation("partner must be a SUPPLIER or BOTH")
	}
	if !partner.Enabled {
		return nil, nil, apperr.Validation("partner is disabled")
	}
	warehouse, err := s.catalog.GetWarehouse(ctx, tenantID, caps, in.WarehouseID)
	if err != nil {
		return nil, nil, err
	}
	if !warehouse.Enabled {
		return nil, nil, apperr.Validation("warehouse is disabled")
	}

	doc := &Document{
		DocType:       docType,
		DocDate:       dateOnly(in.DocDate),
		PartnerID:     in.PartnerID,
		PartnerName:   partner.Name,
		WarehouseID:   in.WarehouseID,
		WarehouseName: warehouse.Name,
		Remark:        strings.TrimSpace(in.Remark),
		Status:        StatusDraft,
		TotalQty:      decimal.Zero,
		TotalAmount:   decimal.Zero,
		Discount:      decimal.Zero,
		Tax:           decimal.Zero,
	}
	lines := make([]Line, 0, len(in.Lines))
	for i, raw := range in.Lines {
		product, err := s.catalog.GetProduct(ctx, tenantID, raw.ProductID)
		if err != nil {
			return nil, nil, err
		}
		productID, err := parseIDString(product.ID)
		if err != nil {
			return nil, nil, internal(err)
		}
		if !product.Enabled {
			return nil, nil, apperr.Validation("line " + strconv.Itoa(i+1) + ": product is disabled")
		}
		baseUnitID, err := parseIDString(product.BaseUnitID)
		if err != nil {
			return nil, nil, internal(err)
		}
		defaultSKU, err := parseIDString(product.DefaultSKUID)
		if err != nil || defaultSKU == 0 {
			return nil, nil, apperr.Validation("product has no default SKU")
		}
		skuID := defaultSKU
		if raw.SKUID != 0 && raw.SKUID != defaultSKU {
			return nil, nil, apperr.Validation("line " + strconv.Itoa(i+1) + ": only the default SKU is supported")
		}

		unitID := raw.UnitID
		ratio := decimal.NewFromInt(1)
		unitName := product.BaseUnitName
		if unitID == 0 {
			unitID = baseUnitID
		} else if unitID != baseUnitID {
			found := false
			for _, conv := range product.UnitConversions {
				convUnitID, convErr := parseIDString(conv.UnitID)
				if convErr != nil || convUnitID != unitID {
					continue
				}
				ratio, err = dec.FromDB(conv.RatioToBase)
				if err != nil {
					return nil, nil, internal(err)
				}
				unitName = conv.UnitName
				found = true
				break
			}
			if !found {
				return nil, nil, apperr.Validation("line " + strconv.Itoa(i+1) + ": unit is not configured for the product")
			}
		}

		baseQty, amount, err := ComputeLine(raw.Quantity, raw.UnitPrice, ratio)
		if err != nil {
			return nil, nil, err
		}
		lines = append(lines, Line{
			LineNo:       i + 1,
			ProductID:    productID,
			ProductCode:  product.Code,
			ProductName:  product.Name,
			Spec:         derefString(product.Spec),
			SKUID:        skuID,
			UnitID:       unitID,
			UnitName:     unitName,
			Quantity:     dec.Round(raw.Quantity, dec.ScaleQty),
			BaseQuantity: baseQty,
			UnitPrice:    dec.Round(raw.UnitPrice, dec.ScaleCost),
			Amount:       amount,
			BatchNo:      strings.TrimSpace(raw.BatchNo),
			Remark:       strings.TrimSpace(raw.Remark),
		})
		doc.TotalQty = doc.TotalQty.Add(baseQty)
		doc.TotalAmount = doc.TotalAmount.Add(amount)
	}
	doc.TotalQty = dec.Round(doc.TotalQty, dec.ScaleQty)
	doc.TotalAmount = dec.Round(doc.TotalAmount, dec.ScaleAmount)
	return doc, lines, nil
}

func ensureDocScope(caps *authx.Capabilities, doc *Document) error {
	warehouseIDs, wRestricted := scope.WarehouseIDs(caps, PolicyResource)
	if !scope.Contains(warehouseIDs, wRestricted, doc.WarehouseID) {
		return apperr.NotFound("document not found")
	}
	partnerIDs, pRestricted := scope.PartnerIDs(caps, PolicyResource)
	if !scope.Contains(partnerIDs, pRestricted, doc.PartnerID) {
		return apperr.NotFound("document not found")
	}
	return nil
}

func toSummary(doc Document) DocumentSummaryDTO {
	out := DocumentSummaryDTO{
		ID:             idString(doc.ID),
		DocNo:          doc.DocNo,
		DocType:        doc.DocType,
		DocDate:        doc.DocDate.UTC().Format("2006-01-02"),
		Status:         doc.Status,
		Version:        doc.Version,
		TotalQty:       dec.FormatQty(doc.TotalQty),
		TotalAmount:    dec.FormatAmount(doc.TotalAmount),
		DiscountAmount: dec.FormatAmount(doc.Discount),
		TaxAmount:      dec.FormatAmount(doc.Tax),
		Remark:         doc.Remark,
		CreatedBy:      idString(doc.CreatedBy),
		UpdatedAt:      doc.UpdatedAt.UTC().Format(time.RFC3339),
	}
	if doc.PartnerID != 0 {
		out.Partner = &PartnerRef{ID: idString(doc.PartnerID), Name: doc.PartnerName}
	}
	if doc.WarehouseID != 0 {
		out.Warehouse = &WarehouseRef{ID: idString(doc.WarehouseID), Name: doc.WarehouseName}
	}
	return out
}

func toDocumentDTO(doc *Document, lines []Line) DocumentDTO {
	out := DocumentDTO{DocumentSummaryDTO: toSummary(*doc), Lines: make([]LineDTO, 0, len(lines))}
	if doc.ApprovedBy != nil {
		s := idString(*doc.ApprovedBy)
		out.ApprovedBy = &s
	}
	if doc.ApprovedAt != nil {
		s := doc.ApprovedAt.UTC().Format(time.RFC3339)
		out.ApprovedAt = &s
	}
	for _, line := range lines {
		dto := LineDTO{
			ID:           idString(line.ID),
			LineNo:       line.LineNo,
			ProductID:    idString(line.ProductID),
			ProductCode:  line.ProductCode,
			ProductName:  line.ProductName,
			SKUID:        idString(line.SKUID),
			UnitID:       idString(line.UnitID),
			UnitName:     line.UnitName,
			Quantity:     dec.FormatQty(line.Quantity),
			BaseQuantity: dec.FormatQty(line.BaseQuantity),
			UnitPrice:    dec.FormatCost(line.UnitPrice),
			Amount:       dec.FormatAmount(line.Amount),
			BatchNo:      line.BatchNo,
			Remark:       line.Remark,
		}
		if strings.TrimSpace(line.Spec) != "" {
			spec := line.Spec
			dto.Spec = &spec
		}
		out.Lines = append(out.Lines, dto)
	}
	return out
}

func validStatus(status string) bool {
	switch status {
	case StatusDraft, StatusSubmitted, StatusApproved, StatusVoid:
		return true
	default:
		return false
	}
}

func dateOnly(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
}

func parseIDString(raw string) (int64, error) {
	return strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
}

func derefString(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func auditAction(action string) string {
	switch action {
	case ActionSubmit:
		return audit.ActionSubmit
	case ActionApprove:
		return audit.ActionApprove
	case ActionUnapprove:
		return audit.ActionUnapprove
	case ActionVoid:
		return audit.ActionVoid
	default:
		return action
	}
}

func mapStoreError(err error) error {
	switch {
	case errors.Is(err, ErrNotFound):
		return apperr.NotFound("document not found")
	case errors.Is(err, ErrVersionConflict):
		return apperr.VersionConflict("document was modified by another user")
	default:
		return internal(err)
	}
}

func mapPostingError(err error) error {
	if e, ok := apperr.As(err); ok {
		return e
	}
	return internal(err)
}

func internal(err error) *apperr.Error {
	return apperr.Internal("internal server error").WithCause(err)
}

func idString(id int64) string { return strconv.FormatInt(id, 10) }
