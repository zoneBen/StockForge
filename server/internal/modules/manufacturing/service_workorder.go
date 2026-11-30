package manufacturing

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/scope"
	"stockforge/server/internal/modules/purchasing"
)

/* ------------------------------------------------------------------ */
/* Work order queries                                                 */
/* ------------------------------------------------------------------ */

// ListWorkOrders returns work-order summaries.
func (s *Service) ListWorkOrders(ctx context.Context, tenantID int64, caps *authx.Capabilities, f WorkOrderListFilter) ([]WorkOrderSummaryDTO, error) {
	warehouseIDs, restricted := scope.WarehouseIDs(caps, "manufacturing.work_order")
	list, err := s.store.ListWorkOrders(ctx, tenantID, f, warehouseIDs, restricted)
	if err != nil {
		return nil, internal(err)
	}
	out := make([]WorkOrderSummaryDTO, 0, len(list))
	for _, item := range list {
		out = append(out, toWorkOrderSummaryDTO(item))
	}
	return out, nil
}

// GetWorkOrder returns a work order with materials, operations and documents.
func (s *Service) GetWorkOrder(ctx context.Context, tenantID int64, caps *authx.Capabilities, id int64) (*WorkOrderDTO, error) {
	w, err := s.store.GetWorkOrder(ctx, tenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	if w == nil || !workOrderVisible(caps, w) {
		return nil, apperr.NotFound("work order not found")
	}
	out := toWorkOrderDTO(*w)
	docs, err := s.store.ListProductionDocuments(ctx, tenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	out.ProductionDocs = make([]ProductionDocDTO, 0, len(docs))
	for _, doc := range docs {
		out.ProductionDocs = append(out.ProductionDocs, ProductionDocDTO{
			ID: idString(doc.ID), DocType: doc.DocType, DocTypeName: productionDocTypeName(doc.DocType),
			DocNo: doc.DocNo, DocDate: doc.DocDate, TotalQty: dec.FormatQty(doc.TotalQty),
		})
	}
	maskWorkOrderCost(caps, &out)
	return &out, nil
}

/* ------------------------------------------------------------------ */
/* Create / update / state                                            */
/* ------------------------------------------------------------------ */

// CreateWorkOrder creates a DRAFT work order and snapshots BOM requirements.
func (s *Service) CreateWorkOrder(ctx context.Context, actor audit.Actor, caps *authx.Capabilities, in WorkOrderInput) (*WorkOrderDTO, error) {
	w, err := s.prepareWorkOrder(ctx, actor, caps, in)
	if err != nil {
		return nil, err
	}
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, internal(err)
	}
	defer func() { _ = tx.Rollback() }()
	docNo, err := s.productionDocNo(ctx, tx, actor.TenantID, "WORK_ORDER", s.now.Now(), prefixWO)
	if err != nil {
		return nil, internal(err)
	}
	w.DocNo = docNo
	w.TenantID = actor.TenantID
	w.Status = WOStatusDraft
	w.CreatedBy = actor.UserID
	if err := s.store.InsertWorkOrder(ctx, tx, w); err != nil {
		return nil, mapStoreError(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, internal(err)
	}
	out, err := s.getWorkOrder(ctx, actor.TenantID, caps, w.ID)
	if err == nil {
		s.RecordAudit(ctx, actor, audit.ActionCreate, "mfg_work_order", w.ID, out)
	}
	return out, err
}

func (s *Service) prepareWorkOrder(ctx context.Context, actor audit.Actor, caps *authx.Capabilities, in WorkOrderInput) (*WorkOrder, error) {
	productID := in.ProductID
	partnerID := in.PartnerID
	warehouseID := in.WarehouseID
	sourceID := in.SourceDocID
	sourceNo := ""
	if sourceID > 0 {
		if s.docs == nil {
			return nil, apperr.Internal("sales order service is not configured")
		}
		order, err := s.docs.Get(ctx, actor.TenantID, caps, sourceID)
		if err != nil {
			return nil, err
		}
		if order.DocType != purchasing.DocTypeSalesOrder {
			return nil, apperr.Validation("source document must be a sales order")
		}
		if order.Status != purchasing.StatusApproved {
			return nil, apperr.Conflict("sales order must be approved before creating a work order")
		}
		sourceNo = order.DocNo
		if productID == 0 && len(order.Lines) > 0 {
			productID, _ = strconv.ParseInt(order.Lines[0].ProductID, 10, 64)
		}
		if partnerID == 0 && order.Partner != nil {
			partnerID, _ = strconv.ParseInt(order.Partner.ID, 10, 64)
		}
		if warehouseID == 0 && order.Warehouse != nil {
			warehouseID, _ = strconv.ParseInt(order.Warehouse.ID, 10, 64)
		}
	}
	if productID <= 0 {
		return nil, apperr.Validation("product_id is required").WithField("product_id", "required")
	}
	product, err := s.catalog.GetProduct(ctx, actor.TenantID, productID)
	if err != nil {
		return nil, err
	}
	if product.ProductType != "SEMI" && product.ProductType != "FINISHED" {
		return nil, apperr.Validation("work order product must be SEMI or FINISHED").WithField("product_id", "must be SEMI or FINISHED")
	}
	if !in.PlannedQty.IsPositive() {
		return nil, apperr.Validation("planned_qty must be > 0").WithField("planned_qty", "must be > 0")
	}
	if warehouseID <= 0 {
		return nil, apperr.Validation("warehouse_id is required for material snapshot").WithField("warehouse_id", "required")
	}
	exists, err := s.store.WarehouseExists(ctx, actor.TenantID, warehouseID)
	if err != nil {
		return nil, internal(err)
	}
	if !exists {
		return nil, apperr.Validation("warehouse not found").WithField("warehouse_id", "not found")
	}
	if in.PlannedStart != nil && in.PlannedEnd != nil && in.PlannedEnd.Before(*in.PlannedStart) {
		return nil, apperr.Validation("planned_end must be after planned_start")
	}
	if err := validateCustomFields(in.CustomFields); err != nil {
		return nil, err
	}

	bomID := in.BOMID
	var bom *BOM
	if bomID > 0 {
		bom, err = s.store.GetBOM(ctx, actor.TenantID, bomID)
		if err != nil {
			return nil, internal(err)
		}
		if bom == nil {
			return nil, apperr.Validation("BOM not found").WithField("bom_id", "not found")
		}
		if bom.ProductID != productID {
			return nil, apperr.Validation("BOM does not belong to the product")
		}
		if bom.Status != BOMStatusActive {
			return nil, apperr.Validation("only an ACTIVE BOM can be used").WithField("bom_id", "must be ACTIVE")
		}
	} else {
		bom, err = s.store.ActiveBOM(ctx, actor.TenantID, productID)
		if err != nil {
			return nil, internal(err)
		}
		if bom != nil {
			bomID = bom.ID
		}
	}

	w := &WorkOrder{
		TenantID: actor.TenantID, ProductID: productID, ProductCode: product.Code,
		ProductName: product.Name, Spec: derefString(product.Spec),
		BOMID: bomID, SourceDocID: sourceID, SourceDocNo: sourceNo,
		PartnerID: partnerID, PlannedQty: in.PlannedQty,
		PlannedStart: in.PlannedStart, PlannedEnd: in.PlannedEnd,
		CustomFields: in.CustomFields, Remark: strings.TrimSpace(in.Remark),
	}
	if baseUnit, err := strconv.ParseInt(product.BaseUnitID, 10, 64); err == nil {
		w.UnitID = baseUnit
	}
	if sku, err := strconv.ParseInt(product.DefaultSKUID, 10, 64); err == nil {
		w.SKUID = sku
	}
	w.UnitName = product.BaseUnitName
	if bom != nil {
		w.BOMVersion = bom.Version
		materials, operations, err := s.snapshotBOM(*bom, in.PlannedQty, warehouseID)
		if err != nil {
			return nil, err
		}
		w.Materials = materials
		w.Operations = operations
	}
	return w, nil
}

func (s *Service) snapshotBOM(bom BOM, plannedQty decimal.Decimal, warehouseID int64) ([]WorkOrderMaterial, []WorkOrderOperation, error) {
	if !bom.BaseQty.IsPositive() {
		return nil, nil, apperr.Validation("BOM base_qty must be > 0")
	}
	materials := make([]WorkOrderMaterial, 0, len(bom.Lines))
	for index, line := range bom.Lines {
		required := RequiredQuantity(line.QtyPer, plannedQty, bom.BaseQty, line.ScrapRate)
		materials = append(materials, WorkOrderMaterial{
			TenantID: bom.TenantID, BOMLineID: line.ID, LineNo: index + 1,
			ProductID: line.ProductID, ProductCode: line.ProductCode,
			ProductName: line.ProductName, Spec: line.Spec, SKUID: line.SKUID,
			UnitID: line.UnitID, UnitName: line.UnitName,
			RequiredQty: required, WarehouseID: warehouseID, Remark: line.Remark,
		})
	}
	operations := make([]WorkOrderOperation, 0, len(bom.Operations))
	for _, op := range bom.Operations {
		operations = append(operations, WorkOrderOperation{
			TenantID: bom.TenantID, SeqNo: op.SeqNo, OperationType: op.OperationType,
			Name: op.Name, WorkCenter: op.WorkCenter, Status: OpStatusPending,
			SetupMinutes: op.SetupMinutes, RunMinutes: op.RunMinutes,
			CostMode: op.CostMode, CostRate: op.CostRate, Remark: op.Remark,
		})
	}
	return materials, operations, nil
}

// UpdateWorkOrder updates a DRAFT work order and re-snapshots requirements.
func (s *Service) UpdateWorkOrder(ctx context.Context, actor audit.Actor, caps *authx.Capabilities, id int64, in WorkOrderUpdate) (*WorkOrderDTO, error) {
	if _, err := s.GetWorkOrder(ctx, actor.TenantID, caps, id); err != nil {
		return nil, err
	}
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, internal(err)
	}
	defer func() { _ = tx.Rollback() }()
	w, err := s.store.LockWorkOrder(ctx, tx, actor.TenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	if w == nil {
		return nil, apperr.NotFound("work order not found")
	}
	if w.Status != WOStatusDraft {
		return nil, apperr.Conflict("only DRAFT work orders can be edited")
	}
	if in.Version != 0 && in.Version != w.Version {
		return nil, apperr.Conflict("work order was modified; reload and retry")
	}
	if in.PlannedQty != nil {
		if !in.PlannedQty.IsPositive() {
			return nil, apperr.Validation("planned_qty must be > 0")
		}
		w.PlannedQty = *in.PlannedQty
	}
	if in.PlannedStart != nil {
		w.PlannedStart = in.PlannedStart
	}
	if in.PlannedEnd != nil {
		w.PlannedEnd = in.PlannedEnd
	}
	if w.PlannedStart != nil && w.PlannedEnd != nil && w.PlannedEnd.Before(*w.PlannedStart) {
		return nil, apperr.Validation("planned_end must be after planned_start")
	}
	if in.CustomFields != nil {
		if err := validateCustomFields(in.CustomFields); err != nil {
			return nil, err
		}
		w.CustomFields = in.CustomFields
	}
	if in.Remark != nil {
		w.Remark = strings.TrimSpace(*in.Remark)
	}

	warehouseID := int64(0)
	if len(w.Materials) > 0 {
		warehouseID = w.Materials[0].WarehouseID
	}
	if w.BOMID > 0 {
		bom, err := s.store.GetBOM(ctx, actor.TenantID, w.BOMID)
		if err != nil {
			return nil, internal(err)
		}
		if bom == nil {
			return nil, apperr.Validation("BOM not found")
		}
		materials, operations, err := s.snapshotBOM(*bom, w.PlannedQty, warehouseID)
		if err != nil {
			return nil, err
		}
		w.Materials = materials
		w.Operations = operations
		w.BOMVersion = bom.Version
	}
	if err := s.store.UpdateWorkOrderDraft(ctx, tx, w); err != nil {
		return nil, mapStoreError(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, internal(err)
	}
	return s.getWorkOrder(ctx, actor.TenantID, caps, id)
}

// DeleteWorkOrder removes a DRAFT work order.
func (s *Service) DeleteWorkOrder(ctx context.Context, tenantID int64, caps *authx.Capabilities, id int64) error {
	if _, err := s.GetWorkOrder(ctx, tenantID, caps, id); err != nil {
		return err
	}
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return internal(err)
	}
	defer func() { _ = tx.Rollback() }()
	w, err := s.store.LockWorkOrder(ctx, tx, tenantID, id)
	if err != nil {
		return internal(err)
	}
	if w == nil {
		return apperr.NotFound("work order not found")
	}
	if w.Status != WOStatusDraft {
		return apperr.Conflict("only DRAFT work orders can be deleted")
	}
	if err := s.store.DeleteDraftWorkOrder(ctx, tx, tenantID, id, w.Version); err != nil {
		return mapStoreError(err)
	}
	return tx.Commit()
}

// ReleaseWorkOrder moves DRAFT → RELEASED.
func (s *Service) ReleaseWorkOrder(ctx context.Context, tenantID int64, caps *authx.Capabilities, id int64) (*WorkOrderDTO, error) {
	if _, err := s.GetWorkOrder(ctx, tenantID, caps, id); err != nil {
		return nil, err
	}
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, internal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := s.store.TransitionWorkOrder(ctx, tx, tenantID, id, []string{WOStatusDraft}, WOStatusReleased, false, false); err != nil {
		return nil, mapStoreError(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, internal(err)
	}
	return s.getWorkOrder(ctx, tenantID, caps, id)
}

// StartWorkOrder moves RELEASED → IN_PROGRESS.
func (s *Service) StartWorkOrder(ctx context.Context, tenantID int64, caps *authx.Capabilities, id int64) (*WorkOrderDTO, error) {
	if _, err := s.GetWorkOrder(ctx, tenantID, caps, id); err != nil {
		return nil, err
	}
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, internal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := s.store.TransitionWorkOrder(ctx, tx, tenantID, id, []string{WOStatusReleased}, WOStatusInProgress, true, false); err != nil {
		return nil, mapStoreError(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, internal(err)
	}
	return s.getWorkOrder(ctx, tenantID, caps, id)
}

// CloseWorkOrder moves COMPLETED → CLOSED.
func (s *Service) CloseWorkOrder(ctx context.Context, tenantID int64, caps *authx.Capabilities, id int64) (*WorkOrderDTO, error) {
	if _, err := s.GetWorkOrder(ctx, tenantID, caps, id); err != nil {
		return nil, err
	}
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, internal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := s.store.TransitionWorkOrder(ctx, tx, tenantID, id, []string{WOStatusCompleted}, WOStatusClosed, false, false); err != nil {
		return nil, mapStoreError(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, internal(err)
	}
	return s.getWorkOrder(ctx, tenantID, caps, id)
}

/* ------------------------------------------------------------------ */
/* Material issue / return                                            */
/* ------------------------------------------------------------------ */

// IssueMaterials posts components out of stock and records the actual cost.
func (s *Service) IssueMaterials(ctx context.Context, actor audit.Actor, caps *authx.Capabilities, id int64, in MaterialMovementInput) (*WorkOrderDTO, error) {
	return s.moveMaterials(ctx, actor, caps, id, in, true)
}

// ReturnMaterials returns components to stock at their issue cost.
func (s *Service) ReturnMaterials(ctx context.Context, actor audit.Actor, caps *authx.Capabilities, id int64, in MaterialMovementInput) (*WorkOrderDTO, error) {
	return s.moveMaterials(ctx, actor, caps, id, in, false)
}

func (s *Service) moveMaterials(ctx context.Context, actor audit.Actor, caps *authx.Capabilities, id int64, in MaterialMovementInput, issue bool) (*WorkOrderDTO, error) {
	if _, err := s.GetWorkOrder(ctx, actor.TenantID, caps, id); err != nil {
		return nil, err
	}
	if len(in.Lines) == 0 {
		return nil, apperr.Validation("at least one material line is required")
	}
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, internal(err)
	}
	defer func() { _ = tx.Rollback() }()

	w, err := s.store.LockWorkOrder(ctx, tx, actor.TenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	if w == nil {
		return nil, apperr.NotFound("work order not found")
	}
	if w.Status != WOStatusReleased && w.Status != WOStatusInProgress {
		return nil, apperr.Conflict("materials can only be issued/returned on RELEASED or IN_PROGRESS work orders")
	}
	materials, err := s.store.LockWorkOrderMaterials(ctx, tx, actor.TenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	byID := make(map[int64]WorkOrderMaterial, len(materials))
	for _, material := range materials {
		byID[material.ID] = material
	}
	seen := make(map[int64]struct{})
	doc := &ProductionDocument{
		TenantID: actor.TenantID, DocDate: in.OccurredAt, WorkOrderID: w.ID,
		WorkOrderNo: w.DocNo, WarehouseID: in.WarehouseID,
		PartnerID: w.PartnerID, CreatedBy: actor.UserID, Remark: in.Remark,
	}
	if doc.WarehouseID <= 0 && len(materials) > 0 {
		doc.WarehouseID = materials[0].WarehouseID
	}
	if doc.DocDate.IsZero() {
		doc.DocDate = s.now.Now()
	}
	if doc.WarehouseID <= 0 {
		return nil, apperr.Validation("warehouse_id is required")
	}
	if !warehouseAllowed(caps, doc.WarehouseID) {
		return nil, apperr.Forbidden("warehouse is outside the data scope")
	}
	exists, err := s.store.WarehouseExists(ctx, actor.TenantID, doc.WarehouseID)
	if err != nil {
		return nil, internal(err)
	}
	if !exists {
		return nil, apperr.Validation("warehouse not found")
	}
	if issue {
		doc.DocType = DocTypeProductionIssue
	} else {
		doc.DocType = DocTypeProductionReturn
	}
	prefix := prefixIssue
	if !issue {
		prefix = prefixReturn
	}
	docNo, err := s.productionDocNo(ctx, tx, actor.TenantID, doc.DocType, doc.DocDate, prefix)
	if err != nil {
		return nil, internal(err)
	}
	doc.DocNo = docNo

	trackBatch := make(map[int64]bool)
	for index, raw := range in.Lines {
		if raw.Quantity.IsNegative() || raw.Quantity.IsZero() {
			return nil, apperr.Validation("quantity must be > 0").WithField(fmt.Sprintf("lines[%d].quantity", index), "must be > 0")
		}
		material, ok := byID[raw.MaterialID]
		if !ok {
			return nil, apperr.Validation("material line does not belong to this work order").WithField(fmt.Sprintf("lines[%d].material_id", index), "not found")
		}
		if _, dup := seen[raw.MaterialID]; dup {
			return nil, apperr.Validation("duplicate material line").WithField(fmt.Sprintf("lines[%d].material_id", index), "duplicate")
		}
		seen[raw.MaterialID] = struct{}{}

		var unitCost decimal.Decimal
		if issue {
			if raw.Quantity.GreaterThan(material.RemainingQty()) {
				return nil, apperr.Validation("issue quantity exceeds the remaining requirement").WithField(fmt.Sprintf("lines[%d].quantity", index), "exceeds remaining requirement")
			}
		} else {
			if raw.Quantity.GreaterThan(material.IssuedQty) {
				return nil, apperr.Validation("return quantity exceeds issued quantity").WithField(fmt.Sprintf("lines[%d].quantity", index), "exceeds issued quantity")
			}
			if material.IssuedQty.IsPositive() {
				unitCost = material.IssuedAmount.DivRound(material.IssuedQty, dec.ScaleCost)
			}
		}

		if _, checked := trackBatch[material.ProductID]; !checked && issue {
			product, err := s.catalog.GetProduct(ctx, actor.TenantID, material.ProductID)
			if err != nil {
				return nil, err
			}
			trackBatch[material.ProductID] = product.TrackBatch
		}
		if issue && trackBatch[material.ProductID] && strings.TrimSpace(raw.BatchNo) == "" {
			return nil, apperr.Validation("batch number is required for this component").WithField(fmt.Sprintf("lines[%d].batch_no", index), "required")
		}

		doc.Lines = append(doc.Lines, ProductionLine{
			ProductID: material.ProductID, SKUID: material.SKUID, UnitID: material.UnitID,
			Quantity: raw.Quantity, UnitCost: unitCost, WarehouseID: doc.WarehouseID,
			BatchNo: strings.TrimSpace(raw.BatchNo), Remark: material.Remark,
		})
		doc.TotalQty = doc.TotalQty.Add(raw.Quantity)
		if !issue {
			doc.TotalAmount = doc.TotalAmount.Add(raw.Quantity.Mul(unitCost))
		}
	}

	direction := -1
	if !issue {
		direction = 1
	}
	postingID, err := s.postProductionTx(ctx, tx, actor.TenantID, doc, direction, actor.UserID)
	if err != nil {
		return nil, mapPostingError(err)
	}
	costs, err := s.store.LedgerCostsByLine(ctx, tx, actor.TenantID, postingID)
	if err != nil {
		return nil, internal(err)
	}

	for index, raw := range in.Lines {
		line := doc.Lines[index]
		if issue {
			amount := decimal.Zero
			if cost, ok := costs[line.DocLineID]; ok {
				amount = cost.Amount.Abs()
			}
			if err := s.store.UpdateMaterialIssue(ctx, tx, actor.TenantID, raw.MaterialID, raw.Quantity, amount); err != nil {
				return nil, internal(err)
			}
		} else {
			amount := line.Quantity.Mul(line.UnitCost)
			if err := s.store.UpdateMaterialIssue(ctx, tx, actor.TenantID, raw.MaterialID, raw.Quantity.Neg(), amount.Neg()); err != nil {
				return nil, internal(err)
			}
		}
	}
	column := "issue_doc_id"
	if !issue {
		column = "return_doc_id"
	}
	if err := s.store.SetWorkOrderDoc(ctx, tx, actor.TenantID, id, column, doc.ID); err != nil {
		return nil, internal(err)
	}
	if w.Status == WOStatusReleased {
		if err := s.store.TransitionWorkOrder(ctx, tx, actor.TenantID, id, []string{WOStatusReleased}, WOStatusInProgress, true, false); err != nil {
			return nil, mapStoreError(err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, internal(err)
	}
	out, err := s.getWorkOrder(ctx, actor.TenantID, caps, id)
	if err == nil {
		action := "RETURN"
		if issue {
			action = "ISSUE"
		}
		s.RecordAudit(ctx, actor, action, "mfg_work_order", id, out)
	}
	return out, err
}

/* ------------------------------------------------------------------ */
/* Reporting                                                          */
/* ------------------------------------------------------------------ */

// ReportOperation records good/scrap quantities and incremental operation cost.
func (s *Service) ReportOperation(ctx context.Context, actor audit.Actor, caps *authx.Capabilities, id int64, in ReportInput) (*WorkOrderDTO, error) {
	if _, err := s.GetWorkOrder(ctx, actor.TenantID, caps, id); err != nil {
		return nil, err
	}
	if in.OperationID <= 0 {
		return nil, apperr.Validation("operation_id is required")
	}
	if !in.GoodQty.IsPositive() && !in.ScrapQty.IsPositive() {
		return nil, apperr.Validation("good_qty or scrap_qty must be > 0")
	}
	if in.GoodQty.IsNegative() || in.ScrapQty.IsNegative() {
		return nil, apperr.Validation("quantities must be >= 0")
	}
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, internal(err)
	}
	defer func() { _ = tx.Rollback() }()
	w, err := s.store.LockWorkOrder(ctx, tx, actor.TenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	if w == nil {
		return nil, apperr.NotFound("work order not found")
	}
	if w.Status != WOStatusReleased && w.Status != WOStatusInProgress {
		return nil, apperr.Conflict("reporting requires a RELEASED or IN_PROGRESS work order")
	}
	operations, err := s.store.loadWorkOrderOperationsQuery(ctx, tx, actor.TenantID, id, true)
	if err != nil {
		return nil, internal(err)
	}
	var op *WorkOrderOperation
	for i := range operations {
		if operations[i].ID == in.OperationID {
			op = &operations[i]
			break
		}
	}
	if op == nil {
		return nil, apperr.Validation("operation not found").WithField("operation_id", "not found")
	}
	if err := ensurePriorOperationsDone(operations, op); err != nil {
		return nil, err
	}
	newGood := op.GoodQty.Add(in.GoodQty)
	if newGood.GreaterThan(w.PlannedQty) {
		return nil, apperr.Validation("cumulative good quantity exceeds planned quantity")
	}
	operatorID := actor.UserID
	if in.OperatorID > 0 {
		operatorID = in.OperatorID
	}
	started := in.StartedAt
	if started == nil {
		started = op.StartedAt
	}
	if started == nil {
		now := s.now.Now()
		started = &now
	}
	finished := in.FinishedAt
	if finished == nil {
		now := s.now.Now()
		finished = &now
	}

	costDelta := OperationCost(op.CostMode, op.SetupMinutes, op.RunMinutes, op.CostRate, in.GoodQty, op.SetupCharged)
	op.GoodQty = newGood
	op.ScrapQty = op.ScrapQty.Add(in.ScrapQty)
	op.Cost = op.Cost.Add(costDelta)
	if !op.SetupCharged && (op.SetupMinutes.IsPositive() || op.CostMode == CostModeFixed) {
		op.SetupCharged = true
	}
	op.Status = OpStatusRunning
	if op.GoodQty.GreaterThanOrEqual(w.PlannedQty) {
		op.Status = OpStatusDone
	}
	op.OperatorID = operatorID
	op.StartedAt = started
	op.FinishedAt = finished
	if err := validateCustomFields(in.CustomFields); err != nil {
		return nil, err
	}
	if len(in.CustomFields) > 0 {
		if op.CustomFields == nil {
			op.CustomFields = make(map[string]any)
		}
		for key, value := range in.CustomFields {
			op.CustomFields[key] = value
		}
	}
	if strings.TrimSpace(in.Remark) != "" {
		op.Remark = strings.TrimSpace(in.Remark)
	}
	if err := s.store.UpdateOperationReport(ctx, tx, op); err != nil {
		return nil, internal(err)
	}
	if w.Status == WOStatusReleased {
		if err := s.store.TransitionWorkOrder(ctx, tx, actor.TenantID, id, []string{WOStatusReleased}, WOStatusInProgress, true, false); err != nil {
			return nil, mapStoreError(err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, internal(err)
	}
	return s.getWorkOrder(ctx, actor.TenantID, caps, id)
}

/* ------------------------------------------------------------------ */
/* Completion                                                         */
/* ------------------------------------------------------------------ */

// CompleteWorkOrder posts finished goods at (material + operation) / planned.
func (s *Service) CompleteWorkOrder(ctx context.Context, actor audit.Actor, caps *authx.Capabilities, id int64, in CompletionInput) (*WorkOrderDTO, error) {
	if _, err := s.GetWorkOrder(ctx, actor.TenantID, caps, id); err != nil {
		return nil, err
	}
	if !in.Quantity.IsPositive() {
		return nil, apperr.Validation("quantity must be > 0")
	}
	if in.WarehouseID <= 0 {
		return nil, apperr.Validation("warehouse_id is required")
	}
	if !warehouseAllowed(caps, in.WarehouseID) {
		return nil, apperr.Forbidden("warehouse is outside the data scope")
	}
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, internal(err)
	}
	defer func() { _ = tx.Rollback() }()
	w, err := s.store.LockWorkOrder(ctx, tx, actor.TenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	if w == nil {
		return nil, apperr.NotFound("work order not found")
	}
	if w.Status != WOStatusReleased && w.Status != WOStatusInProgress {
		return nil, apperr.Conflict("completion requires a RELEASED or IN_PROGRESS work order")
	}
	if w.CompletedQty.Add(in.Quantity).GreaterThan(w.PlannedQty) {
		return nil, apperr.Validation("completion quantity exceeds the planned quantity")
	}
	exists, err := s.store.WarehouseExists(ctx, actor.TenantID, in.WarehouseID)
	if err != nil {
		return nil, internal(err)
	}
	if !exists {
		return nil, apperr.Validation("warehouse not found")
	}
	materials, err := s.store.LockWorkOrderMaterials(ctx, tx, actor.TenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	operations, err := s.store.loadWorkOrderOperationsQuery(ctx, tx, actor.TenantID, id, true)
	if err != nil {
		return nil, internal(err)
	}
	if len(operations) > 0 {
		minGood := operations[0].GoodQty
		for _, op := range operations {
			if op.GoodQty.LessThan(minGood) {
				minGood = op.GoodQty
			}
		}
		if w.CompletedQty.Add(in.Quantity).GreaterThan(minGood) {
			return nil, apperr.Validation("completion quantity exceeds the reported good quantity of an operation; report all operations first")
		}
	}
	hasLaser := false
	for _, op := range operations {
		if op.OperationType == OpTypeLaser {
			hasLaser = true
			break
		}
	}
	if hasLaser {
		text, _ := w.CustomFields["laser_text"].(string)
		logo, _ := w.CustomFields["logo_file"].(string)
		if strings.TrimSpace(text) == "" && !validLogoDataURI(logo) {
			return nil, apperr.Validation("LASER work order requires laser_text or a valid logo_file image")
		}
	}
	materialCost := decimal.Zero
	for _, material := range materials {
		materialCost = materialCost.Add(material.IssuedAmount)
	}
	operationCost := decimal.Zero
	for _, op := range operations {
		operationCost = operationCost.Add(op.Cost)
	}
	totalCost := materialCost.Add(operationCost)
	unitCost, postedCost := completionAllocation(totalCost, w.CostPosted, w.PlannedQty, w.CompletedQty, in.Quantity)

	doc := &ProductionDocument{
		TenantID: actor.TenantID, DocType: DocTypeProductionReceipt, DocDate: in.OccurredAt,
		WorkOrderID: w.ID, WorkOrderNo: w.DocNo, WarehouseID: in.WarehouseID,
		PartnerID: w.PartnerID, CreatedBy: actor.UserID, Remark: in.Remark,
		TotalQty: in.Quantity, TotalAmount: postedCost,
		Lines: []ProductionLine{{
			ProductID: w.ProductID, SKUID: w.SKUID, UnitID: w.UnitID, Quantity: in.Quantity,
			UnitCost: unitCost, WarehouseID: in.WarehouseID, BatchNo: strings.TrimSpace(in.BatchNo),
		}},
	}
	if doc.DocDate.IsZero() {
		doc.DocDate = s.now.Now()
	}
	docNo, err := s.productionDocNo(ctx, tx, actor.TenantID, doc.DocType, doc.DocDate, prefixReceipt)
	if err != nil {
		return nil, internal(err)
	}
	doc.DocNo = docNo
	if _, err := s.postProductionTx(ctx, tx, actor.TenantID, doc, 1, actor.UserID); err != nil {
		return nil, mapPostingError(err)
	}
	completed := w.CompletedQty.Add(in.Quantity)
	status := WOStatusInProgress
	ended := false
	if completed.GreaterThanOrEqual(w.PlannedQty) {
		status = WOStatusCompleted
		ended = true
	}
	if err := s.store.IncrementCompleted(ctx, tx, actor.TenantID, id, in.Quantity, postedCost, status, ended); err != nil {
		return nil, internal(err)
	}
	if err := s.store.SetWorkOrderDoc(ctx, tx, actor.TenantID, id, "receipt_doc_id", doc.ID); err != nil {
		return nil, internal(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, internal(err)
	}
	out, err := s.getWorkOrder(ctx, actor.TenantID, caps, id)
	if err == nil {
		s.RecordAudit(ctx, actor, "COMPLETE", "mfg_work_order", id, out)
	}
	return out, err
}

/* ------------------------------------------------------------------ */
/* Shortage                                                           */
/* ------------------------------------------------------------------ */

// ShortageReport aggregates remaining demand and available stock.
func (s *Service) ShortageReport(ctx context.Context, tenantID int64, caps *authx.Capabilities) ([]ShortageRowDTO, error) {
	demand, err := s.store.ListOpenDemand(ctx, tenantID)
	if err != nil {
		return nil, internal(err)
	}
	if len(demand) == 0 {
		return []ShortageRowDTO{}, nil
	}
	availability, err := s.store.StockAvailability(ctx, tenantID)
	if err != nil {
		return nil, internal(err)
	}
	productIDSet := make(map[int64]struct{})
	warehouseIDSet := make(map[int64]struct{})
	for _, row := range demand {
		productIDSet[row.ProductID] = struct{}{}
		warehouseIDSet[row.WarehouseID] = struct{}{}
	}
	productIDs := make([]int64, 0, len(productIDSet))
	for id := range productIDSet {
		productIDs = append(productIDs, id)
	}
	warehouseIDs := make([]int64, 0, len(warehouseIDSet))
	for id := range warehouseIDSet {
		warehouseIDs = append(warehouseIDs, id)
	}
	sort.Slice(productIDs, func(i, j int) bool { return productIDs[i] < productIDs[j] })
	sort.Slice(warehouseIDs, func(i, j int) bool { return warehouseIDs[i] < warehouseIDs[j] })
	refs, err := s.store.ProductRefs(ctx, tenantID, productIDs)
	if err != nil {
		return nil, internal(err)
	}
	warehouses, err := s.store.WarehouseNames(ctx, tenantID, warehouseIDs)
	if err != nil {
		return nil, internal(err)
	}
	allowedWarehouses, restricted := scope.WarehouseIDs(caps, "manufacturing.work_order")
	out := make([]ShortageRowDTO, 0, len(demand))
	for _, row := range demand {
		if restricted && !scope.Contains(allowedWarehouses, true, row.WarehouseID) {
			continue
		}
		remaining := row.RequiredQty.Sub(row.IssuedQty)
		if remaining.IsNegative() {
			remaining = decimal.Zero
		}
		available := availability[stockKey{productID: row.ProductID, skuID: row.SKUID, warehouseID: row.WarehouseID}]
		shortage := remaining.Sub(available)
		if shortage.IsNegative() {
			shortage = decimal.Zero
		}
		if shortage.IsZero() {
			continue
		}
		ref := refs[row.ProductID]
		out = append(out, ShortageRowDTO{
			ProductID: idString(row.ProductID), ProductCode: ref.Code, ProductName: ref.Name,
			Spec: specPtr(ref.Spec), SKUID: idString(row.SKUID),
			WarehouseID: idString(row.WarehouseID), WarehouseName: warehouses[row.WarehouseID],
			RequiredQty: dec.FormatQty(remaining), IssuedQty: dec.FormatQty(row.IssuedQty),
			AvailableQty: dec.FormatQty(available), ShortageQty: dec.FormatQty(shortage),
			WorkOrderCount: row.WorkOrders,
		})
	}
	return out, nil
}

/* ------------------------------------------------------------------ */
/* Helpers                                                            */
/* ------------------------------------------------------------------ */

// ensurePriorOperationsDone enforces the routing order: an operation may only
// be reported once every operation with a lower seq_no is DONE.
func ensurePriorOperationsDone(operations []WorkOrderOperation, target *WorkOrderOperation) error {
	for i := range operations {
		prior := &operations[i]
		if prior.ID == target.ID || prior.SeqNo >= target.SeqNo {
			continue
		}
		if prior.Status != OpStatusDone {
			return apperr.Conflict(fmt.Sprintf(
				"operation %q (seq %d) must be DONE before reporting operation %q (seq %d)",
				prior.Name, prior.SeqNo, target.Name, target.SeqNo))
		}
	}
	return nil
}

// completionAllocation splits the current work-order cost across completion
// receipts. Until the last receipt it keeps the planned-quantity unit cost so
// early receipts stay stable; the receipt that reaches the plan absorbs the
// remainder (current total cost minus everything already posted). This keeps
// the sum of receipt amounts equal to the final total even when material or
// operation cost changes between receipts.
func completionAllocation(totalCost, costPosted, plannedQty, completedBefore, quantity decimal.Decimal) (unitCost, postedCost decimal.Decimal) {
	remainingQty := plannedQty.Sub(completedBefore)
	if remainingQty.IsPositive() && quantity.GreaterThanOrEqual(remainingQty) {
		remainingCost := totalCost.Sub(costPosted)
		if remainingCost.IsNegative() {
			remainingCost = decimal.Zero
		}
		unitCost = remainingCost.Div(quantity)
		return unitCost, remainingCost
	}
	if plannedQty.IsPositive() {
		unitCost = totalCost.DivRound(plannedQty, dec.ScaleCost)
	}
	return unitCost, quantity.Mul(unitCost).Round(dec.ScaleAmount)
}

func productionDocTypeName(docType string) string {
	switch docType {
	case DocTypeProductionIssue:
		return "生产领料"
	case DocTypeProductionReturn:
		return "生产退料"
	case DocTypeProductionReceipt:
		return "完工入库"
	default:
		return docType
	}
}

func mapPostingError(err error) error {
	if err == nil {
		return nil
	}
	if appErr, ok := err.(*apperr.Error); ok {
		return appErr
	}
	return apperr.Conflict(err.Error())
}

// getWorkOrder loads a work order after a state change. Scope is checked by
// the public read path and by issue/complete warehouse checks.
func (s *Service) getWorkOrder(ctx context.Context, tenantID int64, caps *authx.Capabilities, id int64) (*WorkOrderDTO, error) {
	w, err := s.store.GetWorkOrder(ctx, tenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	if w == nil {
		return nil, apperr.NotFound("work order not found")
	}
	out := toWorkOrderDTO(*w)
	docs, err := s.store.ListProductionDocuments(ctx, tenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	out.ProductionDocs = make([]ProductionDocDTO, 0, len(docs))
	for _, doc := range docs {
		out.ProductionDocs = append(out.ProductionDocs, ProductionDocDTO{
			ID: idString(doc.ID), DocType: doc.DocType, DocTypeName: productionDocTypeName(doc.DocType),
			DocNo: doc.DocNo, DocDate: doc.DocDate, TotalQty: dec.FormatQty(doc.TotalQty),
		})
	}
	maskWorkOrderCost(caps, &out)
	return &out, nil
}

// maskWorkOrderCost hides cost fields from roles without bom.view_cost. The
// desktop/mobile UI already hides the cost card, but the API must not send it.
func maskWorkOrderCost(caps *authx.Capabilities, dto *WorkOrderDTO) {
	if dto == nil || (caps != nil && caps.Has(PermBOMViewCost)) {
		return
	}
	dto.Cost = WorkOrderCostDTO{
		MaterialCost: "***", OperationCost: "***", TotalCost: "***",
		CompletedQty: dto.Cost.CompletedQty, PlannedQty: dto.Cost.PlannedQty,
		UnitCost: "***",
	}
	for index := range dto.Materials {
		dto.Materials[index].IssuedAmount = "***"
	}
	for index := range dto.Operations {
		dto.Operations[index].CostRate = "***"
		dto.Operations[index].Cost = "***"
	}
}

// workOrderVisible applies warehouse data scope; a restricted user sees a work
// order when at least one of its material lines belongs to an allowed warehouse.
func workOrderVisible(caps *authx.Capabilities, w *WorkOrder) bool {
	ids, restricted := scope.WarehouseIDs(caps, "manufacturing.work_order")
	if !restricted {
		return true
	}
	for _, material := range w.Materials {
		if scope.Contains(ids, true, material.WarehouseID) {
			return true
		}
	}
	return false
}

// warehouseAllowed reports whether an action may touch a warehouse.
func warehouseAllowed(caps *authx.Capabilities, warehouseID int64) bool {
	ids, restricted := scope.WarehouseIDs(caps, "manufacturing.work_order")
	return !restricted || scope.Contains(ids, true, warehouseID)
}

const maxLogoBytes = 1 << 20 // 1 MiB

// validateCustomFields bounds the free-form work-order custom fields. Logo
// images are carried as data URIs (no file service in M3) and must stay small.
func validateCustomFields(fields map[string]any) error {
	if fields == nil {
		return nil
	}
	if len(fields) > 20 {
		return apperr.Validation("custom_fields supports at most 20 keys")
	}
	for key, value := range fields {
		if len(key) > 64 {
			return apperr.Validation("custom_fields keys must be <= 64 characters")
		}
		if text, ok := value.(string); ok && key != "logo_file" && len([]rune(text)) > 2000 {
			return apperr.Validation("custom_fields string values must be <= 2000 characters").
				WithField("custom_fields."+key, "too long")
		}
	}
	raw, err := json.Marshal(fields)
	if err != nil {
		return apperr.Validation("custom_fields must be valid JSON")
	}
	if len(raw) > 2<<20 {
		return apperr.Validation("custom_fields exceeds 2 MiB")
	}
	if raw, ok := fields["laser_text"]; ok {
		text, isString := raw.(string)
		if !isString {
			return apperr.Validation("laser_text must be a string").WithField("custom_fields.laser_text", "string required")
		}
		if len([]rune(text)) > 200 {
			return apperr.Validation("laser_text must be <= 200 characters").WithField("custom_fields.laser_text", "too long")
		}
	}
	if raw, ok := fields["logo_file"]; ok {
		logo, isString := raw.(string)
		if !isString || !validLogoDataURI(logo) {
			return apperr.Validation("logo_file must be a PNG/JPEG/WebP/GIF data URI up to 1 MiB").
				WithField("custom_fields.logo_file", "invalid image data URI")
		}
	}
	return nil
}

func validLogoDataURI(value string) bool {
	const prefix = "data:image/"
	if !strings.HasPrefix(value, prefix) {
		return false
	}
	comma := strings.IndexByte(value, ',')
	if comma <= len(prefix) {
		return false
	}
	meta := value[len(prefix):comma]
	parts := strings.Split(meta, ";")
	if len(parts) != 2 || !strings.EqualFold(parts[1], "base64") {
		return false
	}
	switch strings.ToLower(parts[0]) {
	case "png", "jpeg", "jpg", "webp", "gif":
	default:
		return false
	}
	payload := value[comma+1:]
	if len(payload) == 0 || len(payload) > maxLogoBytes*4/3+8 {
		return false
	}
	data, err := base64.StdEncoding.DecodeString(payload)
	if err != nil || len(data) == 0 || len(data) > maxLogoBytes {
		return false
	}
	return true
}
