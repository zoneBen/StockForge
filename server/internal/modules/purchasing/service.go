package purchasing

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/scope"
	"stockforge/server/internal/modules/inventory"
)

// Service implements the shared document use cases.
type Service struct {
	store              *Store
	catalog            Catalog
	posting            *inventory.PostingService
	now                clock.Clock
	audit              *audit.Writer
	users              UserDirectory
	highValueThreshold decimal.Decimal
	retailFinance      RetailSettlementRecorder
}

// SetRetailFinance injects the finance settlement port used by retail
// sale/return approval and reversal. A nil port skips settlement.
func (s *Service) SetRetailFinance(recorder RetailSettlementRecorder) {
	s.retailFinance = recorder
}

// SetUserDirectory injects the identity port used to validate salesperson and
// handler ids. A nil port disables validation (used by narrow tests).
func (s *Service) SetUserDirectory(users UserDirectory) {
	s.users = users
}

// highValueRequired is a pure helper for the amount gate.
func highValueRequired(threshold, amount decimal.Decimal) bool {
	return threshold.IsPositive() && amount.GreaterThanOrEqual(threshold)
}

// SetHighValueThreshold configures the amount-based approval gate. A zero
// threshold disables it.
func (s *Service) SetHighValueThreshold(threshold decimal.Decimal) {
	if threshold.IsPositive() {
		s.highValueThreshold = threshold
	} else {
		s.highValueThreshold = decimal.Zero
	}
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

// List returns a page of documents of one type within the data scope.
func (s *Service) List(ctx context.Context, tenantID int64, caps *authx.Capabilities, f ListFilter, page httpx.Pagination) ([]DocumentSummaryDTO, int64, error) {
	f.DocType = normalizeDocType(f.DocType)
	if f.DocType == "" {
		f.DocType = DocTypePurchaseReceipt
	}
	if !SupportedDocType(f.DocType) {
		return nil, 0, apperr.Validation("unsupported document type: " + f.DocType)
	}
	f.Status = strings.ToUpper(strings.TrimSpace(f.Status))
	if f.Status != "" && !validStatus(f.Status) {
		return nil, 0, apperr.Validation("status is invalid")
	}
	resource := PolicyResourceFor(f.DocType)
	warehouseIDs, wRestricted := scope.WarehouseIDs(caps, resource)
	partnerIDs, pRestricted := scope.PartnerIDs(caps, resource)
	docs, total, err := s.store.ListDocuments(ctx, tenantID, warehouseIDs, wRestricted, partnerIDs, pRestricted, f, page)
	if err != nil {
		return nil, 0, internal(err)
	}
	blockers, err := s.unapproveBlockers(ctx, tenantID, docs)
	if err != nil {
		return nil, 0, err
	}
	out := make([]DocumentSummaryDTO, 0, len(docs))
	for _, doc := range docs {
		summary := toSummary(doc)
		applyUnapproveFlags(&summary, doc.Status, blockers[doc.ID])
		out = append(out, summary)
	}
	return out, total, nil
}

// unapproveBlockers batches the unapprove blocker lookup for a document page,
// querying only approved documents. It returns an empty map when no document
// is approved (drafts/submitted/void rows can never be unapproved).
func (s *Service) unapproveBlockers(ctx context.Context, tenantID int64, docs []Document) (map[int64]string, error) {
	ids := make([]int64, 0, len(docs))
	for _, doc := range docs {
		if doc.Status == StatusApproved {
			ids = append(ids, doc.ID)
		}
	}
	if len(ids) == 0 {
		return map[int64]string{}, nil
	}
	blockers, err := s.store.DocumentUnapproveBlockers(ctx, tenantID, ids)
	if err != nil {
		return nil, internal(err)
	}
	return blockers, nil
}

// Get returns one document.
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
	blockers, err := s.unapproveBlockers(ctx, tenantID, []Document{*doc})
	if err != nil {
		return nil, err
	}
	applyUnapproveFlags(&dto.DocumentSummaryDTO, doc.Status, blockers[doc.ID])
	return &dto, nil
}

// Create inserts a draft document.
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
	applyPeopleDefaults(doc, actor.UserID)
	actor.TenantID = tenantID

	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, internal(err)
	}
	defer func() { _ = tx.Rollback() }()

	docNo, err := s.store.NextDocNo(ctx, tx, tenantID, doc.DocType, doc.DocDate.Format("200601"), DocPrefix(doc.DocType))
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
	effectiveType := normalizeDocType(in.DocType)
	if effectiveType == "" {
		effectiveType = existing.DocType
	}
	if effectiveType != existing.DocType {
		return nil, apperr.Validation("doc_type cannot be changed")
	}
	in.DocType = effectiveType
	if existing.Status != StatusDraft {
		return nil, invalidState("only a draft can be edited")
	}
	if existing.Version != in.Version {
		return nil, apperr.VersionConflict("document was modified by another user")
	}

	prepared, lines, err := s.prepare(ctx, tenantID, caps, in)
	if err != nil {
		return nil, err
	}
	prepared.ID = existing.ID
	prepared.TenantID = tenantID
	prepared.DocNo = existing.DocNo
	prepared.DocType = existing.DocType
	prepared.Status = StatusDraft
	prepared.CreatedBy = existing.CreatedBy
	// A nil people field on update preserves the stored value.
	if prepared.SalespersonID == nil {
		prepared.SalespersonID = existing.SalespersonID
	}
	if prepared.HandlerID == nil {
		prepared.HandlerID = existing.HandlerID
	}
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

// Approve posts inventory (when applicable) and moves submitted to approved.
func (s *Service) Approve(ctx context.Context, tenantID int64, caps *authx.Capabilities, actor audit.Actor, id int64) (*DocumentDTO, error) {
	return s.transition(ctx, tenantID, caps, actor, id, ActionApprove)
}

// Unapprove reverses inventory/source links and moves approved to draft.
func (s *Service) Unapprove(ctx context.Context, tenantID int64, caps *authx.Capabilities, actor audit.Actor, id int64) (*DocumentDTO, error) {
	return s.transition(ctx, tenantID, caps, actor, id, ActionUnapprove)
}

// Void voids a document, reversing an approved document.
func (s *Service) Void(ctx context.Context, tenantID int64, caps *authx.Capabilities, actor audit.Actor, id int64) (*DocumentDTO, error) {
	return s.transition(ctx, tenantID, caps, actor, id, ActionVoid)
}

// ensureNoFinanceAllocations blocks unapprove/void of an approved bill while
// an approved receipt/payment still allocates against it. This keeps the
// finance paid/debt pair from being erased by a bill reversal.
func (s *Service) ensureNoFinanceAllocations(ctx context.Context, tx *sql.Tx, doc *Document) error {
	has, err := s.store.HasActiveFinanceAllocations(ctx, tx, doc.TenantID, doc.ID)
	if err != nil {
		return internal(err)
	}
	if has {
		return invalidState("document has finance allocations; unapprove or void the payment first")
	}
	return nil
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
	next, err := EnsureActionForType(doc.DocType, doc.Status, action)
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
	debt := decimal.Zero
	warnings := []string{}
	now := s.now.Now()
	switch action {
	case ActionApprove:
		if doc.DocType == DocTypeSalesDelivery {
			if err := s.checkCreditLimit(ctx, tx, doc, caps); err != nil {
				return nil, err
			}
		}
		if highValueRequired(s.highValueThreshold, doc.TotalAmount) {
			if caps == nil || !caps.Has(PermHighValueApprove) {
				return nil, apperr.Forbidden("document amount requires " + PermHighValueApprove)
			}
		}
		debt, warnings, err = s.approve(ctx, tx, doc, lines, actor.UserID)
		if err != nil {
			return nil, err
		}
		// Retail settlement is atomic with the stock posting: a failure here
		// rolls the whole approval back.
		if err := s.settleRetail(ctx, tx, tenantID, doc, actor); err != nil {
			return nil, err
		}
		actorID := actor.UserID
		approvedBy = &actorID
		approvedAt = &now
	case ActionUnapprove:
		if err := s.ensureNoDownstream(ctx, tx, doc); err != nil {
			return nil, err
		}
		if err := s.ensureNoFinanceAllocations(ctx, tx, doc); err != nil {
			return nil, err
		}
		if err := s.reverseRetailSettlement(ctx, tx, tenantID, doc, actor); err != nil {
			return nil, err
		}
		if err := s.reverse(ctx, tx, doc, lines, actor.UserID); err != nil {
			return nil, err
		}
	case ActionVoid:
		if doc.Status == StatusApproved {
			if err := s.ensureNoDownstream(ctx, tx, doc); err != nil {
				return nil, err
			}
			if err := s.ensureNoFinanceAllocations(ctx, tx, doc); err != nil {
				return nil, err
			}
			if err := s.reverseRetailSettlement(ctx, tx, tenantID, doc, actor); err != nil {
				return nil, err
			}
			if err := s.reverse(ctx, tx, doc, lines, actor.UserID); err != nil {
				return nil, err
			}
		}
	}

	fulfillment := doc.FulfillmentStatus
	if fulfillment == "" {
		fulfillment = FulfillmentNone
	}
	paid := retailPaidAmount(doc.DocType, action, doc.TotalAmount)
	if err := s.store.UpdateStatus(ctx, tx, tenantID, id, next, approvedBy, approvedAt, debt, paid, fulfillment); err != nil {
		return nil, mapStoreError(err)
	}
	persisted, err := s.store.GetDocument(ctx, tx, tenantID, id, false)
	if err != nil {
		return nil, internal(err)
	}
	after := toDocumentDTO(persisted, lines)
	after.Warnings = warnings
	blockers, err := s.unapproveBlockers(ctx, tenantID, []Document{*persisted})
	if err != nil {
		return nil, err
	}
	applyUnapproveFlags(&after.DocumentSummaryDTO, persisted.Status, blockers[persisted.ID])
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

// settleRetail posts a retail sale/return to finance in the approval
// transaction and persists the account the finance module resolved. A nil port
// (narrow tests) skips settlement.
func (s *Service) settleRetail(ctx context.Context, tx *sql.Tx, tenantID int64, doc *Document, actor audit.Actor) error {
	if !isRetailDocType(doc.DocType) || s.retailFinance == nil {
		return nil
	}
	accountID, _, err := s.retailFinance.RecordRetailSettlementTx(ctx, tx, tenantID, actor, RetailSettlementInput{
		DocumentID:    doc.ID,
		DocNo:         doc.DocNo,
		DocDate:       doc.DocDate,
		Amount:        doc.TotalAmount,
		Return:        doc.DocType == DocTypeRetailReturn,
		AccountID:     doc.AccountID,
		PaymentMethod: doc.PaymentMethod,
	})
	if err != nil {
		return mapPostingError(err)
	}
	if accountID != 0 && accountID != doc.AccountID {
		if err := s.store.UpdateRetailAccountTx(ctx, tx, tenantID, doc.ID, accountID); err != nil {
			return internal(err)
		}
		doc.AccountID = accountID
	}
	return nil
}

// reverseRetailSettlement voids the retail payment created at approval. It is
// idempotent and must run inside the unapprove/void transaction.
func (s *Service) reverseRetailSettlement(ctx context.Context, tx *sql.Tx, tenantID int64, doc *Document, actor audit.Actor) error {
	if !isRetailDocType(doc.DocType) || s.retailFinance == nil {
		return nil
	}
	if err := s.retailFinance.ReverseRetailSettlementTx(ctx, tx, tenantID, doc.ID, actor); err != nil {
		return mapPostingError(err)
	}
	return nil
}
