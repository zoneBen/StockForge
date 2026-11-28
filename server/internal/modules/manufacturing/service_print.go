package manufacturing

import (
	"context"
	"strings"

	"github.com/shopspring/decimal"
	"stockforge/server/internal/core/apperr"

	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/modules/purchasing"
)

// ProductionDocTypes lists doc types that can be printed from a work order.
func ProductionDocTypes() []string {
	return []string{DocTypeProductionIssue, DocTypeProductionReturn, DocTypeProductionReceipt}
}

// IsProductionDocType reports whether docType is a production movement.
func IsProductionDocType(docType string) bool {
	switch strings.ToUpper(strings.TrimSpace(docType)) {
	case DocTypeProductionIssue, DocTypeProductionReturn, DocTypeProductionReceipt:
		return true
	default:
		return false
	}
}

// GetProductionDocument adapts a production biz_document to the shared
// purchasing.DocumentDTO so the existing print context/render/masking pipeline
// can be reused. Callers must hold manufacturing.work_order.view and the
// document warehouse must be inside the caller's data scope.
func (s *Service) GetProductionDocument(ctx context.Context, tenantID int64, caps *authx.Capabilities, docType string, id int64) (*purchasing.DocumentDTO, error) {
	normalized := strings.ToUpper(strings.TrimSpace(docType))
	if !IsProductionDocType(normalized) {
		return nil, apperr.Validation("unsupported production doc_type: " + docType)
	}
	if caps == nil || !caps.Has(PermWOView) {
		return nil, apperr.Forbidden("missing permission: " + PermWOView)
	}
	header, lines, err := s.store.GetProductionDocument(ctx, tenantID, id)
	if err != nil {
		return nil, internal(err)
	}
	if header == nil {
		return nil, apperr.NotFound("production document not found")
	}
	if header.DocType != normalized {
		return nil, apperr.Validation("doc_id does not belong to doc_type " + normalized)
	}
	if !warehouseAllowed(caps, header.WarehouseID) {
		return nil, apperr.NotFound("production document not found")
	}

	dto := &purchasing.DocumentDTO{
		DocumentSummaryDTO: purchasing.DocumentSummaryDTO{
			ID: idString(header.ID), DocNo: header.DocNo, DocType: header.DocType,
			DocDate: header.DocDate.Format("2006-01-02"), Status: header.Status,
			FulfillmentStatus: purchasing.FulfillmentNone,
			SourceDocNo:       header.SourceDocNo,
			TotalQty:          dec.FormatQty(header.TotalQty),
			TotalAmount:       dec.FormatAmount(header.TotalAmount),
			DiscountAmount:    dec.FormatAmount(decimal.Zero), TaxAmount: dec.FormatAmount(decimal.Zero),
			DebtAmount: dec.FormatAmount(decimal.Zero), Remark: header.Remark,
		},
		Lines: make([]purchasing.LineDTO, 0, len(lines)),
	}
	if header.WarehouseID > 0 {
		dto.Warehouse = &purchasing.WarehouseRef{ID: idString(header.WarehouseID), Name: header.WarehouseName}
	}
	if header.PartnerID > 0 {
		dto.Partner = &purchasing.PartnerRef{ID: idString(header.PartnerID), Name: header.PartnerName}
	}
	for _, line := range lines {
		dto.Lines = append(dto.Lines, purchasing.LineDTO{
			ID: idString(line.ID), LineNo: line.LineNo,
			ProductID: idString(line.ProductID), ProductCode: line.ProductCode,
			ProductName: line.ProductName, Spec: specPtr(line.Spec),
			SKUID: idString(line.SKUID), UnitID: idString(line.UnitID), UnitName: line.UnitName,
			Quantity: dec.FormatQty(line.Quantity), BaseQuantity: dec.FormatQty(line.Quantity),
			UnitPrice: dec.FormatCost(line.UnitPrice), Amount: dec.FormatAmount(line.Amount),
			WarehouseID: idString(line.WarehouseID), BatchNo: line.BatchNo, Remark: line.Remark,
			FulfilledQuantity: dec.FormatQty(decimal.Zero), ReturnedQuantity: dec.FormatQty(decimal.Zero),
		})
	}
	return dto, nil
}
