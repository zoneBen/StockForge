package finance

import (
	"errors"
	"strconv"
	"time"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/dec"
)

func toAccountDTO(acc Account) AccountDTO {
	return AccountDTO{
		ID:            idString(acc.ID),
		Name:          acc.Name,
		AccountType:   acc.AccountType,
		InitialAmount: dec.FormatAmount(acc.InitialAmount),
		Balance:       dec.FormatAmount(acc.Balance),
		Enabled:       acc.Enabled,
	}
}

func toPaymentSummary(p Payment) PaymentSummaryDTO {
	out := PaymentSummaryDTO{
		ID:          idString(p.ID),
		DocNo:       p.DocNo,
		PaymentType: p.PaymentType,
		Account:     &FinanceAccountRef{ID: idString(p.AccountID), Name: p.AccountName},
		Amount:      dec.FormatAmount(p.Amount),
		DocDate:     p.DocDate.UTC().Format("2006-01-02"),
		Status:      p.Status,
		Remark:      p.Remark,
		SerialNo:    p.SerialNo,
		CreatedBy:   idString(p.CreatedBy),
		CreatedAt:   p.CreatedAt.UTC().Format(time.RFC3339),
		Version:     p.Version,
	}
	if p.PartnerID != 0 {
		out.Partner = &FinancePartnerRef{ID: idString(p.PartnerID), Name: p.PartnerName}
	}
	if p.TargetAccountID != 0 {
		out.TargetAccount = &FinanceAccountRef{ID: idString(p.TargetAccountID), Name: p.TargetName}
	}
	if p.ApprovedBy != nil {
		s := idString(*p.ApprovedBy)
		out.ApprovedBy = &s
	}
	if p.ApprovedAt != nil {
		s := p.ApprovedAt.UTC().Format(time.RFC3339)
		out.ApprovedAt = &s
	}
	if p.SourceDocID != 0 {
		s := idString(p.SourceDocID)
		out.SourceDocID = &s
	}
	out.SourceDocType = p.SourceDocType
	return out
}

func toPaymentDTO(p Payment, allocations []Allocation, credits []PaymentCredit, attachments []PaymentAttachment) PaymentDTO {
	out := PaymentDTO{
		PaymentSummaryDTO: toPaymentSummary(p),
		Allocations:       make([]AllocationDTO, 0, len(allocations)),
		Credits:           make([]CreditDTO, 0, len(credits)),
		Attachments:       make([]PaymentAttachmentDTO, 0, len(attachments)),
	}
	for _, a := range attachments {
		out.Attachments = append(out.Attachments, PaymentAttachmentDTO{
			ID:          idString(a.ID),
			FileID:      idString(a.FileID),
			FileName:    a.FileName,
			ContentType: a.ContentType,
			SizeBytes:   a.SizeBytes,
			SortOrder:   a.SortOrder,
		})
	}
	for _, c := range credits {
		out.Credits = append(out.Credits, CreditDTO{
			ID:           idString(c.ID),
			ReturnBillID: idString(c.ReturnBillID),
			ReturnDocNo:  c.ReturnDocNo,
			TargetBillID: idString(c.TargetBillID),
			TargetDocNo:  c.TargetDocNo,
			Amount:       dec.FormatAmount(c.Amount),
		})
	}
	for _, a := range allocations {
		dto := AllocationDTO{
			ID:           idString(a.ID),
			BillID:       idString(a.BillID),
			BillDocNo:    a.BillDocNo,
			BillDocType:  a.BillDocType,
			BillTotal:    dec.FormatAmount(a.BillTotal),
			BillPaid:     dec.FormatAmount(a.BillPaid),
			BillOpenDebt: dec.FormatAmount(a.BillDebt),
			Amount:       dec.FormatAmount(a.Amount),
		}
		if !a.BillDate.IsZero() {
			dto.BillDate = a.BillDate.UTC().Format("2006-01-02")
		}
		out.Allocations = append(out.Allocations, dto)
	}
	return out
}

func toBillDTO(b Bill) BillDTO {
	out := BillDTO{
		ID:           idString(b.ID),
		DocNo:        b.DocNo,
		DocType:      b.DocType,
		DocDate:      b.DocDate.UTC().Format("2006-01-02"),
		TotalAmount:  dec.FormatAmount(b.TotalAmount),
		PaidAmount:   dec.FormatAmount(b.PaidAmount),
		OpenDebt:     dec.FormatAmount(b.OpenDebt),
		DueDate:      b.DocDate.UTC().AddDate(0, 0, b.PaymentDays).Format("2006-01-02"),
		Status:       b.Status,
		SerialNo:     b.SerialNo,
		VoucherCount: b.VoucherCount,
	}
	if b.PartnerID != 0 {
		out.Partner = &FinancePartnerRef{ID: idString(b.PartnerID), Name: b.PartnerName}
	}
	if b.SourceDocID != 0 {
		out.SourceDoc = &BillSourceRef{
			ID:      idString(b.SourceDocID),
			DocNo:   b.SourceDocNo,
			DocType: b.SourceDocType,
		}
	}
	return out
}

func toLedgerDTO(row LedgerRow) LedgerRowDTO {
	signed := row.Amount
	if row.Direction == "OUT" {
		signed = signed.Neg()
	}
	sourceKind := row.SourceKind
	if sourceKind == "" {
		sourceKind = "PAYMENT"
	}
	out := LedgerRowDTO{
		ID:            idString(row.ID),
		DocNo:         row.DocNo,
		PaymentType:   row.PaymentType,
		SourceKind:    sourceKind,
		DocDate:       row.DocDate.UTC().Format("2006-01-02"),
		Direction:     row.Direction,
		Amount:        dec.FormatAmount(row.Amount),
		SignedAmount:  dec.FormatAmount(signed),
		BalanceBefore: dec.FormatAmount(row.BalanceBefore),
		BalanceAfter:  dec.FormatAmount(row.BalanceAfter),
		Remark:        row.Remark,
	}
	if row.PartnerID != 0 {
		out.Partner = &FinancePartnerRef{ID: idString(row.PartnerID), Name: row.PartnerName}
	}
	return out
}

func mapStoreError(err error) error {
	switch {
	case errors.Is(err, ErrNotFound):
		return apperr.NotFound("record not found")
	case errors.Is(err, ErrVersionConflict):
		return apperr.VersionConflict("record was modified by another user")
	case errors.Is(err, ErrInsufficient):
		return apperr.Validation("insufficient account balance")
	default:
		return internal(err)
	}
}

func internal(err error) *apperr.Error {
	return apperr.Internal("internal server error").WithCause(err)
}

func idString(id int64) string { return strconv.FormatInt(id, 10) }
