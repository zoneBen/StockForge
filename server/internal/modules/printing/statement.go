package printing

import (
	"context"
	"strconv"
	"strings"
	"time"

	"stockforge/server/internal/core/authx"
)

// StatementPrintLine is one line of a monthly partner statement as exposed to a
// print template. It mirrors finance.PartnerStatementLine without importing the
// finance module (wiring happens in cmd/stockforge-server).
type StatementPrintLine struct {
	Date     string
	DocNo    string
	Type     string
	Summary  string
	Increase string
	Decrease string
	Balance  string
}

// StatementPrintData is the immutable statement snapshot a template renders.
type StatementPrintData struct {
	ID             int64
	Period         string
	PeriodStart    string
	PeriodEnd      string
	PartnerID      int64
	PartnerCode    string
	PartnerName    string
	PartnerType    string
	OpeningBalance string
	IncreaseTotal  string
	DecreaseTotal  string
	ClosingBalance string
	LineCount      int
	Status         string
	GeneratedAt    string
	Lines          []StatementPrintLine
}

// StatementLoader loads one statement through the finance module while keeping
// the printing package free of a finance import cycle.
type StatementLoader func(ctx context.Context, tenantID int64, caps *authx.Capabilities, id int64) (*StatementPrintData, error)

// SetStatementLoader wires the monthly statement loader after the finance
// service is constructed.
func (s *Service) SetStatementLoader(loader StatementLoader) {
	if s != nil {
		s.statementLoader = loader
	}
}

// buildStatementData starts from the normal print context and overlays the
// statement header and line collection. Terms keep working because the shared
// builder already expanded them with the partner/document values available.
func buildStatementData(company CompanyProfile, terms *Terms, st *StatementPrintData, userDisplay string, page PageInfo, now time.Time) map[string]any {
	data := buildPrintData(company, terms, nil, nil, userDisplay, page, now)
	if st == nil {
		return data
	}
	statusName := statementStatusName(st.Status)
	if partnerMap, ok := data["partner"].(map[string]any); ok {
		partnerMap["name"] = st.PartnerName
		partnerMap["code"] = st.PartnerCode
		partnerMap["partner_type"] = st.PartnerType
	}
	if docMap, ok := data["document"].(map[string]any); ok {
		docMap["no"] = st.Period
		docMap["doc_no"] = st.Period
		docMap["doc_type"] = DocTypePartnerStatement
		docMap["doc_type_name"] = docTypeName(DocTypePartnerStatement)
		docMap["doc_date"] = st.PeriodEnd
		docMap["status"] = st.Status
		docMap["status_name"] = statusName
		docMap["total_amount"] = st.ClosingBalance
		docMap["partner_name"] = st.PartnerName
	}
	lines := make([]map[string]any, 0, len(st.Lines))
	for _, line := range st.Lines {
		lines = append(lines, map[string]any{
			"date":      line.Date,
			"doc_no":    line.DocNo,
			"type":      line.Type,
			"type_name": statementLineTypeName(line.Type),
			"summary":   line.Summary,
			"increase":  line.Increase,
			"decrease":  line.Decrease,
			"balance":   line.Balance,
		})
	}
	data["statement"] = map[string]any{
		"period":          st.Period,
		"period_start":    st.PeriodStart,
		"period_end":      st.PeriodEnd,
		"opening_balance": st.OpeningBalance,
		"increase_total":  st.IncreaseTotal,
		"decrease_total":  st.DecreaseTotal,
		"closing_balance": st.ClosingBalance,
		"line_count":      strconv.Itoa(st.LineCount),
		"status":          st.Status,
		"status_name":     statusName,
		"lines":           lines,
	}
	return data
}

// statementStatusName renders the two statement workflow states in Chinese.
// Unknown values pass through unchanged so a future state is never hidden.
func statementStatusName(status string) string {
	switch strings.ToUpper(strings.TrimSpace(status)) {
	case "PENDING":
		return "待审核"
	case "APPROVED":
		return "已审核"
	default:
		return status
	}
}

// statementLineTypeName maps payment movement types to friendly names and
// falls back to the document-type registry for business documents.
func statementLineTypeName(code string) string {
	switch strings.ToUpper(strings.TrimSpace(code)) {
	case "RECEIPT":
		return "收款"
	case "PAYMENT":
		return "付款"
	case "TRANSFER_FUND":
		return "资金转账"
	default:
		return docTypeName(strings.ToUpper(strings.TrimSpace(code)))
	}
}

// statementDocNo is the print-log document number for a statement.
func statementDocNo(st *StatementPrintData) string {
	if st == nil {
		return ""
	}
	period := strings.TrimSpace(st.Period)
	code := strings.TrimSpace(st.PartnerCode)
	if code == "" {
		return period
	}
	return code + "-" + period
}

// statementPDFFileName mirrors pdfFileName for the statement archive name.
func statementPDFFileName(st *StatementPrintData) string {
	partner := "无往来单位"
	if st != nil && strings.TrimSpace(st.PartnerName) != "" {
		partner = st.PartnerName
	}
	period := ""
	if st != nil {
		period = st.Period
	}
	return sanitizeFileName("往来对账单_" + partner + "_" + period + ".pdf")
}

// sampleStatementData is the preview context used when no statement id is
// supplied. It keeps the same keys and types as a real statement so the
// built-in statement template renders without special casing.
func sampleStatementData(now time.Time) map[string]any {
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	periodStart := monthStart.AddDate(0, -1, 0)
	periodEnd := monthStart.AddDate(0, 0, -1)
	start := periodStart.Format("2006-01-02")
	end := periodEnd.Format("2006-01-02")
	middle := periodStart.AddDate(0, 0, 14).Format("2006-01-02")
	lines := []map[string]any{
		{
			"date": start, "doc_no": "SAMPLE-XSCK-001", "type": "SALES_DELIVERY",
			"type_name": "销售出库单", "summary": "销售出库：金属书签",
			"increase": "125.00", "decrease": "0.00", "balance": "225.00",
		},
		{
			"date": middle, "doc_no": "SAMPLE-SK-001", "type": "RECEIPT",
			"type_name": "收款", "summary": "收到货款",
			"increase": "0.00", "decrease": "125.00", "balance": "100.00",
		},
	}
	return map[string]any{
		"period":          periodStart.Format("2006-01"),
		"period_start":    start,
		"period_end":      end,
		"opening_balance": "100.00",
		"increase_total":  "125.00",
		"decrease_total":  "125.00",
		"closing_balance": "100.00",
		"line_count":      strconv.Itoa(len(lines)),
		"status":          "APPROVED",
		"status_name":     "已审核",
		"lines":           lines,
	}
}
