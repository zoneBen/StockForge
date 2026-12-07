package printing

import (
	"context"
	"strconv"
	"strings"
	"time"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/modules/finance"
	"stockforge/server/internal/modules/masterdata"
	"stockforge/server/internal/modules/purchasing"
)

// Receipt/payment print document types. They are finance documents rather
// than purchasing documents, so the printing service adapts them into the
// shared template context.
const (
	DocTypeReceipt = "RECEIPT"
	DocTypePayment = "PAYMENT"
)

// PaymentDocuments loads a receipt/payment for printing.
type PaymentDocuments interface {
	GetPayment(ctx context.Context, tenantID int64, caps *authx.Capabilities, id int64) (*finance.PaymentDTO, error)
}

// SetPaymentDocuments wires the finance port used by receipt/payment printing.
func (s *Service) SetPaymentDocuments(pd PaymentDocuments) {
	if s != nil {
		s.payments = pd
	}
}

func isPaymentDocType(docType string) bool {
	upper := strings.ToUpper(strings.TrimSpace(docType))
	return upper == DocTypeReceipt || upper == DocTypePayment
}

// loadPayment loads and validates a receipt/payment against docType.
func (s *Service) loadPayment(ctx context.Context, tenantID int64, caps *authx.Capabilities, docType string, docID int64) (*finance.PaymentDTO, *purchasing.DocumentDTO, error) {
	if s.payments == nil {
		return nil, nil, apperr.Internal("payment print loader is not configured")
	}
	if caps == nil || !caps.Has(finance.PermPaymentView) {
		return nil, nil, apperr.Forbidden("missing permission: " + finance.PermPaymentView)
	}
	payment, err := s.payments.GetPayment(ctx, tenantID, caps, docID)
	if err != nil {
		return nil, nil, err
	}
	if payment.PaymentType != docType {
		return nil, nil, apperr.Validation("doc_id does not belong to doc_type " + docType)
	}
	return payment, paymentAsDocument(payment), nil
}

// paymentAsDocument adapts the payment header to the document fields the
// shared print context (header, partner, totals, status) already understands.
func paymentAsDocument(p *finance.PaymentDTO) *purchasing.DocumentDTO {
	doc := &purchasing.DocumentDTO{}
	doc.ID = p.ID
	doc.DocNo = p.DocNo
	doc.DocType = p.PaymentType
	doc.DocDate = p.DocDate
	doc.Status = p.Status
	doc.Remark = p.Remark
	doc.TotalAmount = p.Amount
	doc.PaidAmount = p.Amount
	doc.UpdatedAt = p.CreatedAt
	if p.Partner != nil {
		doc.Partner = &purchasing.PartnerRef{ID: p.Partner.ID, Name: p.Partner.Name}
	}
	if p.Account != nil {
		doc.AccountName = p.Account.Name
	}
	return doc
}

// paymentPartner resolves the full partner profile for the template; a
// partner hidden by data scope still prints with the name embedded in the DTO.
func (s *Service) paymentPartner(ctx context.Context, tenantID int64, caps *authx.Capabilities, payment *finance.PaymentDTO) *masterdata.PartnerDTO {
	if s.catalog == nil || payment.Partner == nil {
		return nil
	}
	id, err := strconv.ParseInt(payment.Partner.ID, 10, 64)
	if err != nil || id <= 0 {
		return nil
	}
	partner, err := s.catalog.GetPartner(ctx, tenantID, caps, id)
	if err != nil {
		return nil
	}
	return partner
}

// buildPaymentPrintData extends the shared context with settlement fields:
// serial number, account, bill allocations, return credits and vouchers.
func buildPaymentPrintData(company CompanyProfile, terms *Terms, partner *masterdata.PartnerDTO, doc *purchasing.DocumentDTO, payment *finance.PaymentDTO, userDisplay string, page PageInfo, now time.Time) map[string]any {
	data := buildPrintData(company, terms, partner, doc, userDisplay, page, now)
	docMap, _ := data["document"].(map[string]any)
	if docMap == nil {
		docMap = map[string]any{}
		data["document"] = docMap
	}
	docMap["serial_no"] = payment.SerialNo
	if payment.Account != nil {
		docMap["account_name"] = payment.Account.Name
	}
	docMap["payment_type_name"] = docTypeName(payment.PaymentType)

	allocations := make([]map[string]any, 0, len(payment.Allocations))
	for i, a := range payment.Allocations {
		allocations = append(allocations, map[string]any{
			"line_no":       i + 1,
			"bill_doc_no":   a.BillDocNo,
			"bill_doc_type": a.BillDocType,
			"bill_date":     a.BillDate,
			"bill_total":    a.BillTotal,
			"bill_paid":     a.BillPaid,
			"amount":        a.Amount,
		})
	}
	docMap["allocations"] = allocations

	credits := make([]map[string]any, 0, len(payment.Credits))
	for i, c := range payment.Credits {
		credits = append(credits, map[string]any{
			"line_no":       i + 1,
			"return_doc_no": c.ReturnDocNo,
			"target_doc_no": c.TargetDocNo,
			"amount":        c.Amount,
		})
	}
	docMap["credits"] = credits

	attachments := make([]map[string]any, 0, len(payment.Attachments))
	for _, a := range payment.Attachments {
		attachments = append(attachments, map[string]any{
			"file_name":    a.FileName,
			"content_type": a.ContentType,
		})
	}
	docMap["attachments"] = attachments
	return data
}

// PaymentSampleData renders a preview of a receipt/payment template before a
// real document is selected.
func PaymentSampleData(company CompanyProfile, terms *Terms, userDisplay, docType string, now time.Time) map[string]any {
	partnerType := masterdata.PartnerCustomer
	partnerName := "示例客户"
	if strings.EqualFold(docType, DocTypePayment) {
		partnerType = masterdata.PartnerSupplier
		partnerName = "示例供应商"
	}
	partner := &masterdata.PartnerDTO{
		Name:        partnerName,
		Code:        "DEMO-001",
		PartnerType: partnerType,
		Contact:     strPtr("张三"),
		Phone:       strPtr("138-0000-0000"),
		Address:     strPtr("示例市示例路 88 号"),
	}
	docDate := now.Format("2006-01-02")
	payment := &finance.PaymentDTO{
		PaymentSummaryDTO: finance.PaymentSummaryDTO{
			ID:          "1",
			DocNo:       "SAMPLE-" + docType,
			PaymentType: docType,
			Partner:     &finance.FinancePartnerRef{ID: "1", Name: partnerName},
			Account:     &finance.FinanceAccountRef{ID: "1", Name: "基本账户"},
			Amount:      "1560.0000",
			DocDate:     docDate,
			Status:      finance.StatusApproved,
			Remark:      "本预览使用样例数据，不对应真实业务单据。",
			SerialNo:    "2026120700001234",
			CreatedAt:   now.Format(time.RFC3339),
		},
		Allocations: []finance.AllocationDTO{
			{ID: "1", BillDocNo: "SAMPLE-BILL-1", BillDocType: "SALES_DELIVERY", BillDate: docDate,
				BillTotal: "2000.0000", BillPaid: "0.0000", BillOpenDebt: "2000.0000", Amount: "1560.0000"},
		},
		Credits: []finance.CreditDTO{
			{ID: "1", ReturnDocNo: "SAMPLE-RET-1", TargetDocNo: "SAMPLE-BILL-1", Amount: "440.0000"},
		},
	}
	doc := paymentAsDocument(payment)
	return buildPaymentPrintData(company, terms, partner, doc, payment, userDisplay, PageInfo{Current: 1, Total: 1}, now)
}

// paymentModel is the built-in A4 receipt/payment layout: company header,
// settlement header fields and the allocated-bill table.
func paymentModel(title string) TemplateModel {
	model := businessModel(title)
	body := model.Blocks[1].Blocks
	// Replace the generic partner/warehouse/source rows with settlement rows.
	headerRows := []Block{
		textBlock("往来单位：{{partner.name}}　　联系人：{{partner.contact | default(\"-\")}}　　电话：{{partner.phone | default(\"-\")}}", nil),
		textBlock("结算账户：{{document.account_name | default(\"-\")}}　　流水号：{{document.serial_no | default(\"-\")}}", nil),
		textBlock("状态：{{document.status_name}}　　制单：{{user.display_name}}", nil),
		{Type: BlockSpacer, Height: 4},
	}
	table := Block{
		Type:         BlockTable,
		Source:       "document.allocations",
		HeaderRepeat: true,
		Columns: []Column{
			{Field: "line_no", Title: "序号", Width: "6%", Align: "center"},
			{Field: "bill_doc_no", Title: "单据编号", Width: "28%"},
			{Field: "bill_doc_type", Title: "单据类型", Width: "18%"},
			{Field: "bill_date", Title: "业务日期", Width: "14%", Align: "center"},
			{Field: "bill_total", Title: "单据金额", Width: "16%", Align: "right", Format: "money"},
			{Field: "amount", Title: "本次金额", Width: "18%", Align: "right", Format: "money"},
		},
	}
	// body layout: title, spacer, doc-no/date row, 4 partner rows, spacer, table,
	// spacer, total row, spacer, remark, spacer, terms title, terms, spacer,
	// signature. Replace rows 2..7 by the settlement rows, keeping the rest.
	rebuilt := make([]Block, 0, len(body)-3)
	rebuilt = append(rebuilt, body[0], body[1], body[2]) // title, spacer, no/date
	rebuilt = append(rebuilt, headerRows...)
	rebuilt = append(rebuilt, table)
	rebuilt = append(rebuilt, body[8:]...) // spacer after table onward
	model.Blocks[1].Blocks = rebuilt
	return model
}
