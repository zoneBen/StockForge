package manufacturing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/modules/inventory"
	"stockforge/server/internal/modules/masterdata"
	"stockforge/server/internal/modules/purchasing"
)

// Catalog is the master-data port.
type Catalog interface {
	GetProduct(ctx context.Context, tenantID, id int64) (*masterdata.ProductDTO, error)
}

// SalesOrders is the read port used by "sales order → work order".
type SalesOrders interface {
	Get(ctx context.Context, tenantID int64, caps *authx.Capabilities, id int64) (*purchasing.DocumentDTO, error)
}

// Service implements BOM and work-order use cases.
type Service struct {
	store   *Store
	catalog Catalog
	docs    SalesOrders
	posting *inventory.PostingService
	now     clock.Clock
	audit   *audit.Writer
}

// NewService builds the manufacturing service.
func NewService(store *Store, catalog Catalog, docs SalesOrders, posting *inventory.PostingService, now clock.Clock) *Service {
	if now == nil {
		now = clock.System{}
	}
	return &Service{store: store, catalog: catalog, docs: docs, posting: posting, now: now}
}

// SetAudit wires the audit writer used to publish BOM/work-order events to the
// notification centre. Audit failures never fail the business operation.
func (s *Service) SetAudit(writer *audit.Writer) { s.audit = writer }

// RecordAudit appends one event row. Callers invoke it after a successful
// business operation; failures are intentionally best-effort.
func (s *Service) RecordAudit(ctx context.Context, actor audit.Actor, action, entityType string, entityID int64, after any) {
	if s == nil || s.audit == nil {
		return
	}
	_ = s.audit.Write(ctx, s.store.db, actor, audit.Entry{
		Action: action, EntityType: entityType, EntityID: entityID, After: after,
	})
}

/* ------------------------------------------------------------------ */
/* BOM                                                                */
/* ------------------------------------------------------------------ */

// ListBOM returns BOM summaries.
func (s *Service) ListBOM(ctx context.Context, tenantID int64, f BOMListFilter) ([]BOMSummaryDTO, error) {
	list, err := s.store.ListBOM(ctx, tenantID, f)
	if err != nil {
		return nil, internal(err)
	}
	out := make([]BOMSummaryDTO, 0, len(list))
	for _, item := range list {
		out = append(out, toBOMSummaryDTO(item))
	}
	return out, nil
}

// GetBOM returns one BOM with children.
func (s *Service) GetBOM(ctx context.Context, tenantID, id int64) (*BOMDTO, error) {
	bom, err := s.store.GetBOM(ctx, tenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	if bom == nil {
		return nil, apperr.NotFound("BOM not found")
	}
	out := toBOMDTO(*bom)
	return &out, nil
}

// CreateBOM validates and inserts a BOM.
func (s *Service) CreateBOM(ctx context.Context, actor audit.Actor, in BOMInput) (*BOMDTO, error) {
	bom, err := s.prepareBOM(ctx, actor.TenantID, in, 0)
	if err != nil {
		return nil, err
	}
	bom.CreatedBy = actor.UserID
	if bom.Status == "" {
		bom.Status = BOMStatusDraft
	}
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, internal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if bom.Status == BOMStatusActive {
		// Deactivate existing ACTIVE versions before inserting, otherwise the
		// unique uk_bom_active key rejects the new row.
		if err := s.store.DeactivateOtherActive(ctx, tx, bom.TenantID, bom.ProductID, 0); err != nil {
			return nil, internal(err)
		}
	}
	if err := s.store.InsertBOM(ctx, tx, bom); err != nil {
		return nil, mapStoreError(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, internal(err)
	}
	created, err := s.store.GetBOM(ctx, actor.TenantID, bom.ID)
	if err != nil {
		return nil, internal(err)
	}
	out := toBOMDTO(*created)
	s.RecordAudit(ctx, actor, audit.ActionCreate, "mfg_bom", bom.ID, out)
	return &out, nil
}

// UpdateBOM replaces a DRAFT BOM with optimistic locking.
func (s *Service) UpdateBOM(ctx context.Context, actor audit.Actor, id int64, in BOMInput) (*BOMDTO, error) {
	existing, err := s.store.GetBOM(ctx, actor.TenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	if existing == nil {
		return nil, apperr.NotFound("BOM not found")
	}
	if existing.Status != BOMStatusDraft {
		return nil, apperr.Conflict("only DRAFT BOMs can be edited; activate a new version instead")
	}
	if in.VersionNo != 0 && in.VersionNo != existing.VersionNo {
		return nil, apperr.Conflict("BOM was modified; reload and retry")
	}
	bom, err := s.prepareBOM(ctx, actor.TenantID, in, existing.ProductID)
	if err != nil {
		return nil, err
	}
	bom.ID = existing.ID
	bom.Version = existing.Version
	bom.VersionNo = existing.VersionNo
	bom.Status = existing.Status
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, internal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := s.store.UpdateBOM(ctx, tx, bom); err != nil {
		return nil, mapStoreError(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, internal(err)
	}
	updated, err := s.store.GetBOM(ctx, actor.TenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	out := toBOMDTO(*updated)
	s.RecordAudit(ctx, actor, audit.ActionUpdate, "mfg_bom", id, out)
	return &out, nil
}

// ActivateBOM makes a version the only ACTIVE version of its product.
func (s *Service) ActivateBOM(ctx context.Context, actor audit.Actor, id int64, versionNo int) (*BOMDTO, error) {
	existing, err := s.store.GetBOM(ctx, actor.TenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	if existing == nil {
		return nil, apperr.NotFound("BOM not found")
	}
	if versionNo != 0 && versionNo != existing.VersionNo {
		return nil, apperr.Conflict("BOM was modified; reload and retry")
	}
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, internal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := s.store.DeactivateOtherActive(ctx, tx, actor.TenantID, existing.ProductID, id); err != nil {
		return nil, internal(err)
	}
	if err := s.store.SetBOMStatus(ctx, tx, actor.TenantID, id, BOMStatusActive, existing.VersionNo); err != nil {
		return nil, mapStoreError(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, internal(err)
	}
	updated, err := s.store.GetBOM(ctx, actor.TenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	out := toBOMDTO(*updated)
	return &out, nil
}

// DeactivateBOM stops a BOM version.
func (s *Service) DeactivateBOM(ctx context.Context, actor audit.Actor, id int64, versionNo int) (*BOMDTO, error) {
	existing, err := s.store.GetBOM(ctx, actor.TenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	if existing == nil {
		return nil, apperr.NotFound("BOM not found")
	}
	if versionNo != 0 && versionNo != existing.VersionNo {
		return nil, apperr.Conflict("BOM was modified; reload and retry")
	}
	tx, err := s.store.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, internal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := s.store.SetBOMStatus(ctx, tx, actor.TenantID, id, BOMStatusInactive, existing.VersionNo); err != nil {
		return nil, mapStoreError(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, internal(err)
	}
	updated, err := s.store.GetBOM(ctx, actor.TenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	out := toBOMDTO(*updated)
	return &out, nil
}

// ReverseUsage lists active BOMs consuming a component.
func (s *Service) ReverseUsage(ctx context.Context, tenantID, componentID int64) ([]ReverseUsageDTO, error) {
	out, err := s.store.ReverseUsage(ctx, tenantID, componentID)
	if err != nil {
		return nil, internal(err)
	}
	return out, nil
}

// SimulateCost computes material + operation cost without posting stock.
func (s *Service) SimulateCost(ctx context.Context, tenantID, id int64, in CostSimulationInput) (*CostSimulationDTO, error) {
	bom, err := s.store.GetBOM(ctx, tenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	if bom == nil {
		return nil, apperr.NotFound("BOM not found")
	}
	return s.costSimulation(ctx, tenantID, *bom, in)
}

func (s *Service) costSimulation(ctx context.Context, tenantID int64, bom BOM, in CostSimulationInput) (*CostSimulationDTO, error) {
	quantity := in.Quantity
	if quantity <= 0 {
		quantity = 1
	}
	basis := strings.ToUpper(strings.TrimSpace(in.Basis))
	if basis == "" {
		basis = CostBasisAverage
	}
	if basis != CostBasisAverage && basis != CostBasisPurchase {
		return nil, apperr.Validation("basis must be AVERAGE or PURCHASE")
	}
	qty := decimal.NewFromInt(quantity)
	if !bom.BaseQty.IsPositive() {
		return nil, apperr.Validation("BOM base_qty must be > 0")
	}

	productIDs := make([]int64, 0, len(bom.Lines))
	for _, line := range bom.Lines {
		productIDs = append(productIDs, line.ProductID)
	}
	avgCosts, err := s.store.AverageCosts(ctx, tenantID, productIDs)
	if err != nil {
		return nil, internal(err)
	}

	lines := make([]CostLineDTO, 0, len(bom.Lines)+len(bom.Operations))
	warnings := make([]string, 0)
	materialCost := decimal.Zero
	for _, line := range bom.Lines {
		required := RequiredQuantity(line.QtyPer, qty, bom.BaseQty, line.ScrapRate)
		unitCost := line.PurchasePrice
		if basis == CostBasisAverage {
			if avg := avgCosts[line.ProductID]; avg.IsPositive() {
				unitCost = avg
			} else if line.PurchasePrice.IsPositive() {
				warnings = append(warnings, fmt.Sprintf("%s 无库存均价，按采购价估算", line.ProductName))
			} else {
				warnings = append(warnings, fmt.Sprintf("%s 无均价且无采购价，按 0 计算", line.ProductName))
				unitCost = decimal.Zero
			}
		}
		amount := required.Mul(unitCost).Round(dec.ScaleAmount)
		materialCost = materialCost.Add(amount)
		lines = append(lines, CostLineDTO{
			Kind: "MATERIAL", Name: line.ProductName, Code: line.ProductCode,
			Quantity: dec.FormatQty(required), UnitCost: dec.FormatCost(unitCost),
			ScrapRate: dec.Format(line.ScrapRate, 4), Amount: dec.FormatAmount(amount),
		})
	}

	operationCost := decimal.Zero
	for _, op := range bom.Operations {
		cost := OperationCost(op.CostMode, op.SetupMinutes, op.RunMinutes, op.CostRate, qty, false)
		operationCost = operationCost.Add(cost)
		lines = append(lines, CostLineDTO{
			Kind: "OPERATION", Name: op.Name, Quantity: dec.FormatQty(qty),
			UnitCost: dec.FormatCost(op.CostRate), Amount: dec.FormatAmount(cost),
			CostMode: op.CostMode, SetupMinutes: dec.FormatQty(op.SetupMinutes),
			RunMinutes: dec.FormatQty(op.RunMinutes),
		})
	}

	total := materialCost.Add(operationCost)
	out := &CostSimulationDTO{
		BOMID: idString(bom.ID), ProductID: idString(bom.ProductID), Version: bom.Version,
		Quantity: dec.FormatQty(qty), BaseQty: dec.FormatQty(bom.BaseQty), Basis: basis,
		MaterialCost:  dec.FormatAmount(materialCost),
		OperationCost: dec.FormatAmount(operationCost),
		TotalCost:     dec.FormatAmount(total),
		UnitCost:      dec.FormatCost(total.DivRound(qty, dec.ScaleCost)),
		Lines:         lines, Warnings: warnings,
	}
	return out, nil
}

// RequiredQuantity = qty_per × planned / base_qty × (1 + scrap).
func RequiredQuantity(qtyPer, plannedQty, baseQty, scrapRate decimal.Decimal) decimal.Decimal {
	if !baseQty.IsPositive() {
		return decimal.Zero
	}
	ratio := plannedQty.DivRound(baseQty, dec.ScaleQty)
	qty := qtyPer.Mul(ratio)
	if scrapRate.IsPositive() {
		qty = qty.Mul(decimal.NewFromInt(1).Add(scrapRate))
	}
	return qty.Round(dec.ScaleQty)
}

// OperationCost computes the incremental operation cost.
func OperationCost(mode string, setupMinutes, runMinutes, rate, qty decimal.Decimal, setupCharged bool) decimal.Decimal {
	switch strings.ToUpper(strings.TrimSpace(mode)) {
	case CostModePiece:
		return qty.Mul(rate).Round(dec.ScaleAmount)
	case CostModeFixed:
		if setupCharged {
			return decimal.Zero
		}
		return rate.Round(dec.ScaleAmount)
	default: // TIME
		cost := runMinutes.Mul(qty).Mul(rate)
		if !setupCharged {
			cost = cost.Add(setupMinutes.Mul(rate))
		}
		return cost.Round(dec.ScaleAmount)
	}
}

/* ------------------------------------------------------------------ */
/* BOM validation                                                     */
/* ------------------------------------------------------------------ */

func (s *Service) prepareBOM(ctx context.Context, tenantID int64, in BOMInput, fixedProductID int64) (*BOM, error) {
	productID := in.ProductID
	if fixedProductID > 0 {
		productID = fixedProductID
	}
	if productID <= 0 {
		return nil, apperr.Validation("product_id is required").WithField("product_id", "required")
	}
	product, err := s.catalog.GetProduct(ctx, tenantID, productID)
	if err != nil {
		return nil, err
	}
	if product.ProductType != "SEMI" && product.ProductType != "FINISHED" {
		return nil, apperr.Validation("BOM product must be SEMI or FINISHED").WithField("product_id", "must be SEMI or FINISHED")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 128 {
		return nil, apperr.Validation("BOM name is required and must be <= 128 characters").WithField("name", "required")
	}
	version := strings.ToUpper(strings.TrimSpace(in.Version))
	if version == "" {
		version = "V1"
	}
	if len(version) > 16 {
		return nil, apperr.Validation("version must be <= 16 characters").WithField("version", "too long")
	}
	baseQty := in.BaseQty
	if baseQty.IsZero() {
		baseQty = decimal.NewFromInt(1)
	}
	if !baseQty.IsPositive() {
		return nil, apperr.Validation("base_qty must be > 0").WithField("base_qty", "must be > 0")
	}
	if baseQty.GreaterThan(decimal.NewFromInt(1_000_000_000)) {
		return nil, apperr.Validation("base_qty is out of range").WithField("base_qty", "too large")
	}
	if in.EffectiveFrom != nil && in.EffectiveTo != nil && in.EffectiveTo.Before(*in.EffectiveFrom) {
		return nil, apperr.Validation("effective_to must be after effective_from")
	}
	if len(in.Lines) == 0 {
		return nil, apperr.Validation("BOM requires at least one component")
	}
	if len(in.Lines) > 200 || len(in.Operations) > 50 {
		return nil, apperr.Validation("a BOM supports at most 200 components and 50 operations")
	}

	seen := make(map[string]struct{})
	lines := make([]BOMLine, 0, len(in.Lines))
	for index, raw := range in.Lines {
		if raw.ProductID <= 0 {
			return nil, apperr.Validation("component product is required").WithField(fmt.Sprintf("lines[%d].product_id", index), "required")
		}
		if raw.ProductID == productID {
			return nil, apperr.Validation("a BOM cannot contain itself").WithField(fmt.Sprintf("lines[%d].product_id", index), "must differ from the finished product")
		}
		component, err := s.catalog.GetProduct(ctx, tenantID, raw.ProductID)
		if err != nil {
			return nil, err
		}
		componentSKU, _ := strconv.ParseInt(component.DefaultSKUID, 10, 64)
		skuID := raw.SKUID
		if skuID <= 0 {
			skuID = componentSKU
		} else if componentSKU > 0 && skuID != componentSKU {
			return nil, apperr.Validation("only the default SKU is supported").WithField(fmt.Sprintf("lines[%d].sku_id", index), "must be the default SKU")
		}
		unitID := raw.UnitID
		componentUnit, _ := strconv.ParseInt(component.BaseUnitID, 10, 64)
		if unitID <= 0 {
			unitID = componentUnit
		} else if componentUnit > 0 && unitID != componentUnit {
			return nil, apperr.Validation("BOM component unit must be the base unit").WithField(fmt.Sprintf("lines[%d].unit_id", index), "must be the base unit")
		}
		if !raw.QtyPer.IsPositive() {
			return nil, apperr.Validation("qty_per must be > 0").WithField(fmt.Sprintf("lines[%d].qty_per", index), "must be > 0")
		}
		if raw.QtyPer.GreaterThan(decimal.NewFromInt(1_000_000_000)) {
			return nil, apperr.Validation("qty_per is out of range").WithField(fmt.Sprintf("lines[%d].qty_per", index), "too large")
		}
		if raw.ScrapRate.IsNegative() || raw.ScrapRate.GreaterThan(decimal.NewFromInt(1)) {
			return nil, apperr.Validation("scrap_rate must be between 0 and 1").WithField(fmt.Sprintf("lines[%d].scrap_rate", index), "must be 0..1")
		}
		key := fmt.Sprintf("%d:%d", raw.ProductID, skuID)
		if _, exists := seen[key]; exists {
			return nil, apperr.Validation("duplicate component in BOM").WithField(fmt.Sprintf("lines[%d]", index), "duplicate product/SKU")
		}
		seen[key] = struct{}{}
		lines = append(lines, BOMLine{
			LineNo: index + 1, ProductID: raw.ProductID, ProductCode: component.Code,
			ProductName: component.Name, Spec: derefString(component.Spec),
			SKUID: skuID, UnitID: unitID, UnitName: component.BaseUnitName,
			QtyPer: raw.QtyPer, ScrapRate: raw.ScrapRate, IsOptional: raw.IsOptional,
			SubstituteGrp: strings.TrimSpace(raw.SubstituteGrp), Remark: strings.TrimSpace(raw.Remark),
		})
		// Use the component's own purchase price for simulation, not the
		// finished product's.
		if componentPrice, err := dec.ParseOrZero(component.PurchasePrice); err == nil {
			lines[len(lines)-1].PurchasePrice = componentPrice
		}
	}
	if err := s.checkBOMCycle(ctx, tenantID, productID, in.Lines); err != nil {
		return nil, err
	}

	operations := make([]BOMOperation, 0, len(in.Operations))
	seqSeen := make(map[int]struct{})
	for index, raw := range in.Operations {
		opType := strings.ToUpper(strings.TrimSpace(raw.OperationType))
		switch opType {
		case OpTypeAssembly, OpTypeLaser, OpTypePacking, OpTypeQC, OpTypeOther:
		default:
			return nil, apperr.Validation("unsupported operation_type").WithField(fmt.Sprintf("operations[%d].operation_type", index), "must be ASSEMBLY/LASER/PACKING/QC/OTHER")
		}
		opName := strings.TrimSpace(raw.Name)
		if opName == "" {
			return nil, apperr.Validation("operation name is required").WithField(fmt.Sprintf("operations[%d].name", index), "required")
		}
		seq := raw.SeqNo
		if seq <= 0 {
			seq = (index + 1) * 10
		}
		if _, exists := seqSeen[seq]; exists {
			return nil, apperr.Validation("duplicate operation sequence").WithField(fmt.Sprintf("operations[%d].seq_no", index), "duplicate seq_no")
		}
		seqSeen[seq] = struct{}{}
		mode := strings.ToUpper(strings.TrimSpace(raw.CostMode))
		if mode == "" {
			mode = CostModeTime
		}
		switch mode {
		case CostModeTime, CostModePiece, CostModeFixed:
		default:
			return nil, apperr.Validation("unsupported cost_mode").WithField(fmt.Sprintf("operations[%d].cost_mode", index), "must be TIME/PIECE/FIXED")
		}
		if raw.SetupMinutes.IsNegative() || raw.RunMinutes.IsNegative() || raw.CostRate.IsNegative() {
			return nil, apperr.Validation("operation minutes and rate must be >= 0")
		}
		operations = append(operations, BOMOperation{
			SeqNo: seq, OperationType: opType, Name: opName,
			WorkCenter:   strings.TrimSpace(raw.WorkCenter),
			SetupMinutes: raw.SetupMinutes, RunMinutes: raw.RunMinutes,
			CostMode: mode, CostRate: raw.CostRate, Remark: strings.TrimSpace(raw.Remark),
		})
	}

	status := strings.ToUpper(strings.TrimSpace(in.Status))
	if status == "" {
		status = BOMStatusDraft
	}
	if status != BOMStatusDraft && status != BOMStatusActive && status != BOMStatusInactive {
		return nil, apperr.Validation("status must be DRAFT, ACTIVE or INACTIVE")
	}
	return &BOM{
		TenantID: tenantID, ProductID: productID, ProductCode: product.Code,
		ProductName: product.Name, ProductType: product.ProductType,
		Version: version, Name: name, BaseQty: baseQty, Status: status,
		EffectiveFrom: in.EffectiveFrom, EffectiveTo: in.EffectiveTo,
		Remark: strings.TrimSpace(in.Remark), Lines: lines, Operations: operations,
	}, nil
}

// checkBOMCycle rejects a component that (directly or transitively) uses the
// finished product. Depth is capped at 5 like the docs.
func (s *Service) checkBOMCycle(ctx context.Context, tenantID, productID int64, lines []BOMLineInput) error {
	visited := make(map[int64]bool)
	var reaches func(componentID int64, depth int) (bool, error)
	reaches = func(componentID int64, depth int) (bool, error) {
		if depth > 5 {
			return true, nil
		}
		if componentID == productID {
			return true, nil
		}
		if visited[componentID] {
			return false, nil
		}
		visited[componentID] = true
		children, err := s.store.ComponentIDsForProduct(ctx, tenantID, componentID)
		if err != nil {
			return false, err
		}
		for _, child := range children {
			ok, err := reaches(child, depth+1)
			if err != nil || ok {
				return ok, err
			}
		}
		return false, nil
	}
	for _, line := range lines {
		ok, err := reaches(line.ProductID, 0)
		if err != nil {
			return internal(err)
		}
		if ok {
			return apperr.Validation("BOM cycle detected: component already uses this product")
		}
	}
	return nil
}

/* ------------------------------------------------------------------ */
/* Shared helpers                                                     */
/* ------------------------------------------------------------------ */

func (s *Service) productionDocNo(ctx context.Context, tx *sql.Tx, tenantID int64, docType string, at time.Time, prefix string) (string, error) {
	return s.store.NextDocNo(ctx, tx, tenantID, docType, at.Format("200601"), prefix)
}

func (s *Service) postProductionTx(ctx context.Context, tx *sql.Tx, tenantID int64, doc *ProductionDocument, direction int, actorID int64) (int64, error) {
	doc.TenantID = tenantID
	if err := s.store.InsertProductionDocument(ctx, tx, doc); err != nil {
		return 0, err
	}
	postingID, err := s.posting.CreatePostingTx(ctx, tx, tenantID, doc.ID, doc.DocDate)
	if err != nil {
		return 0, err
	}
	lines := make([]inventory.PostingLine, 0, len(doc.Lines))
	for _, line := range doc.Lines {
		lines = append(lines, inventory.PostingLine{
			DocumentLineID: line.DocLineID, ProductID: line.ProductID, SKUID: line.SKUID,
			WarehouseID: line.WarehouseID, BaseQuantity: line.Quantity,
			UnitCost: line.UnitCost, ExplicitCost: direction > 0, BatchNo: line.BatchNo,
		})
	}
	input := inventory.PostingInput{
		TenantID: tenantID, PostingID: postingID,
		Document: inventory.PostingDocument{ID: doc.ID, DocNo: doc.DocNo, DocType: doc.DocType, OccurredAt: doc.DocDate},
		Lines:    lines, Direction: direction, BizType: doc.DocType, ActorID: actorID,
	}
	if err := s.posting.PostTx(ctx, tx, input); err != nil {
		return 0, err
	}
	return postingID, nil
}

func mapStoreError(err error) error {
	var mysqlErr *mysql.MySQLError
	if errors.As(err, &mysqlErr) && mysqlErr.Number == 1062 {
		return apperr.Conflict("record already exists; check the BOM version or document number")
	}
	switch {
	case errors.Is(err, errBOMStale):
		return apperr.Conflict("BOM was modified or is no longer a draft")
	case errors.Is(err, errWorkOrderStale):
		return apperr.Conflict("work order was modified; reload and retry")
	case errors.Is(err, errWorkOrderState):
		return apperr.Conflict("work order status does not allow this action")
	default:
		return internal(err)
	}
}

func internal(err error) error {
	if err == nil {
		return nil
	}
	return apperr.Internal("manufacturing operation failed").WithCause(err)
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
