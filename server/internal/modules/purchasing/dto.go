package purchasing

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/dec"
)

func toSummary(doc Document) DocumentSummaryDTO {
	out := DocumentSummaryDTO{
		ID:                idString(doc.ID),
		DocNo:             doc.DocNo,
		DocType:           doc.DocType,
		DocDate:           doc.DocDate.UTC().Format("2006-01-02"),
		Status:            doc.Status,
		FulfillmentStatus: doc.FulfillmentStatus,
		SourceDocNo:       doc.SourceDocNo,
		Version:           doc.Version,
		TotalQty:          dec.FormatQty(doc.TotalQty),
		TotalAmount:       dec.FormatAmount(doc.TotalAmount),
		DiscountAmount:    dec.FormatAmount(doc.Discount),
		TaxAmount:         dec.FormatAmount(doc.Tax),
		PaidAmount:        dec.FormatAmount(doc.PaidAmount),
		DebtAmount:        dec.FormatAmount(doc.DebtAmount),
		PaymentMethod:     doc.PaymentMethod,
		Remark:            doc.Remark,
		LogisticsCompany:  doc.LogisticsCompany,
		LogisticsNo:       doc.LogisticsNo,
		RecipientName:     doc.RecipientName,
		RecipientPhone:    doc.RecipientPhone,
		RecipientCompany:  doc.RecipientCompany,
		RecipientAddress:  doc.RecipientAddress,
		ShippingFee:       dec.FormatAmount(doc.ShippingFee),
		CreatedBy:         idString(doc.CreatedBy),
		CreatedByName:     doc.CreatedByName,
		ApprovedByName:    doc.ApprovedByName,
		Salesperson:       personRef(doc.SalespersonID, doc.SalespersonName),
		Handler:           personRef(doc.HandlerID, doc.HandlerName),
		AccountName:       doc.AccountName,
		UpdatedAt:         doc.UpdatedAt.UTC().Format(time.RFC3339),
	}
	if doc.SourceDocID != 0 {
		id := idString(doc.SourceDocID)
		out.SourceDocID = &id
	}
	if doc.AccountID != 0 {
		id := idString(doc.AccountID)
		out.AccountID = &id
	}
	if doc.PartnerID != 0 {
		out.Partner = &PartnerRef{ID: idString(doc.PartnerID), Name: doc.PartnerName}
	}
	if doc.WarehouseID != 0 {
		out.Warehouse = &WarehouseRef{ID: idString(doc.WarehouseID), Name: doc.WarehouseName}
	}
	return out
}

// applyUnapproveFlags fills the server-computed unapprove availability. Only an
// APPROVED document can be unapproved; a non-empty blocker means it cannot.
func applyUnapproveFlags(summary *DocumentSummaryDTO, status, blocker string) {
	if status != StatusApproved {
		summary.CanUnapprove = false
		summary.UnapproveBlockedReason = ""
		return
	}
	summary.CanUnapprove = blocker == ""
	summary.UnapproveBlockedReason = blocker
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
			ID:                  idString(line.ID),
			LineNo:              line.LineNo,
			ProductID:           idString(line.ProductID),
			ProductCode:         line.ProductCode,
			ProductName:         line.ProductName,
			SKUID:               idString(line.SKUID),
			UnitID:              idString(line.UnitID),
			UnitName:            line.UnitName,
			UnitDecimals:        line.UnitDecimals,
			BaseUnitDecimals:    line.BaseUnitDecimals,
			Quantity:            dec.FormatQtyDecimals(line.Quantity, line.UnitDecimals),
			BaseQuantity:        dec.FormatQtyDecimals(line.BaseQuantity, line.BaseUnitDecimals),
			UnitPrice:           dec.FormatCost(line.UnitPrice),
			Amount:              dec.FormatAmount(line.Amount),
			WarehouseID:         idString(line.WarehouseID),
			TargetWarehouseName: line.TargetWarehouseName,
			BatchNo:             line.BatchNo,
			Remark:              line.Remark,
			FulfilledQuantity:   dec.FormatQtyDecimals(line.FulfilledQuantity, line.UnitDecimals),
			ReturnedQuantity:    dec.FormatQtyDecimals(line.ReturnedQuantity, line.UnitDecimals),
		}
		if strings.TrimSpace(line.Spec) != "" {
			spec := line.Spec
			dto.Spec = &spec
		}
		if line.TargetWarehouseID != 0 {
			id := idString(line.TargetWarehouseID)
			dto.TargetWarehouseID = &id
		}
		if line.SourceLineID != 0 {
			id := idString(line.SourceLineID)
			dto.SourceLineID = &id
		}
		if line.CountedQuantity != nil {
			v := dec.FormatQtyDecimals(*line.CountedQuantity, line.UnitDecimals)
			dto.CountedQuantity = &v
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
	case errors.Is(err, ErrQuantityConflict):
		return apperr.Conflict("source line quantity is inconsistent; refresh and retry")
	default:
		return internal(err)
	}
}

func mapPostingError(err error) error {
	if err == nil {
		return nil
	}
	if e, ok := apperr.As(err); ok {
		return e
	}
	return internal(err)
}

func internal(err error) *apperr.Error {
	return apperr.Internal("internal server error").WithCause(err)
}

func idString(id int64) string { return strconv.FormatInt(id, 10) }

// personRef returns a display reference, or nil when the id is unset.
func personRef(id *int64, name string) *PersonRef {
	if id == nil || *id == 0 {
		return nil
	}
	return &PersonRef{ID: idString(*id), Name: name}
}
