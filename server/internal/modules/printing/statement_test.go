package printing

import (
	"strings"
	"testing"
	"time"
)

func statementTestData() *StatementPrintData {
	return &StatementPrintData{
		ID:             7,
		Period:         "2026-10",
		PeriodStart:    "2026-10-01",
		PeriodEnd:      "2026-10-31",
		PartnerID:      42,
		PartnerCode:    "CUS-1",
		PartnerName:    "示例客户",
		PartnerType:    "CUSTOMER",
		OpeningBalance: "100.00",
		IncreaseTotal:  "50.00",
		DecreaseTotal:  "30.00",
		ClosingBalance: "120.00",
		LineCount:      4,
		Status:         "PENDING",
		GeneratedAt:    "2026-11-01T00:00:00Z",
		Lines: []StatementPrintLine{
			{Date: "2026-10-05", DocNo: "XSCK-1", Type: "SALES_DELIVERY", Summary: "销售出库", Increase: "50.00", Decrease: "0.00", Balance: "150.00"},
			{Date: "2026-10-06", DocNo: "SK-1", Type: "RECEIPT", Summary: "收款", Increase: "0.00", Decrease: "30.00", Balance: "120.00"},
		},
	}
}

func TestBuildStatementData(t *testing.T) {
	now := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	data := buildStatementData(CompanyProfile{Name: "测试公司"}, nil, statementTestData(),
		"制单人", PageInfo{Current: 1, Total: 1}, now)

	partner, ok := data["partner"].(map[string]any)
	if !ok {
		t.Fatal("partner map missing")
	}
	if partner["name"] != "示例客户" || partner["code"] != "CUS-1" || partner["partner_type"] != "CUSTOMER" {
		t.Fatalf("partner fields = %+v", partner)
	}

	doc, ok := data["document"].(map[string]any)
	if !ok {
		t.Fatal("document map missing")
	}
	if doc["no"] != "2026-10" || doc["doc_no"] != "2026-10" {
		t.Fatalf("document number = %v / %v", doc["no"], doc["doc_no"])
	}
	if doc["doc_type"] != DocTypePartnerStatement || doc["doc_type_name"] != "往来对账单" {
		t.Fatalf("document type = %v / %v", doc["doc_type"], doc["doc_type_name"])
	}
	if doc["doc_date"] != "2026-10-31" || doc["status_name"] != "待审核" {
		t.Fatalf("document date/status = %v / %v", doc["doc_date"], doc["status_name"])
	}
	if doc["total_amount"] != "120.00" || doc["partner_name"] != "示例客户" {
		t.Fatalf("document amounts = %v / %v", doc["total_amount"], doc["partner_name"])
	}

	stmt, ok := data["statement"].(map[string]any)
	if !ok {
		t.Fatal("statement map missing")
	}
	wantValues := map[string]any{
		"period": "2026-10", "period_start": "2026-10-01", "period_end": "2026-10-31",
		"opening_balance": "100.00", "increase_total": "50.00", "decrease_total": "30.00",
		"closing_balance": "120.00", "line_count": "4", "status": "PENDING", "status_name": "待审核",
	}
	for key, want := range wantValues {
		if stmt[key] != want {
			t.Fatalf("statement.%s = %v, want %v", key, stmt[key], want)
		}
	}

	lines, ok := stmt["lines"].([]map[string]any)
	if !ok || len(lines) != 2 {
		t.Fatalf("statement lines = %#v", stmt["lines"])
	}
	if lines[0]["type_name"] != "销售出库" {
		t.Fatalf("document line type_name = %v", lines[0]["type_name"])
	}
	if lines[1]["type_name"] != "收款" {
		t.Fatalf("payment line type_name = %v", lines[1]["type_name"])
	}
	if lines[0]["doc_no"] != "XSCK-1" || lines[0]["increase"] != "50.00" || lines[0]["balance"] != "150.00" {
		t.Fatalf("statement line fields = %+v", lines[0])
	}
}

func TestStatementHelpers(t *testing.T) {
	cases := map[string]string{
		"RECEIPT":          "收款",
		"payment":          "付款",
		"TRANSFER_FUND":    "资金转账",
		" SALES_DELIVERY ": "销售出库",
		"UNKNOWN_CODE":     "UNKNOWN_CODE",
	}
	for input, want := range cases {
		if got := statementLineTypeName(input); got != want {
			t.Fatalf("statementLineTypeName(%q) = %q, want %q", input, got, want)
		}
	}
	statuses := map[string]string{"PENDING": "待审核", "approved": "已审核", "OTHER": "OTHER"}
	for input, want := range statuses {
		if got := statementStatusName(input); got != want {
			t.Fatalf("statementStatusName(%q) = %q, want %q", input, got, want)
		}
	}
	st := statementTestData()
	if got := statementDocNo(st); got != "CUS-1-2026-10" {
		t.Fatalf("statementDocNo = %q", got)
	}
	st.PartnerCode = ""
	if got := statementDocNo(st); got != "2026-10" {
		t.Fatalf("statementDocNo without code = %q", got)
	}
	if got := statementPDFFileName(st); !strings.HasPrefix(got, "往来对账单_示例客户_2026-10") {
		t.Fatalf("statementPDFFileName = %q", got)
	}
}

func TestStatementModelValidateAndRender(t *testing.T) {
	model := statementModel("往来对账单")
	if err := model.Validate(); err != nil {
		t.Fatalf("statement model does not validate: %v", err)
	}
	now := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	data := buildStatementData(CompanyProfile{Name: "测试公司"}, nil, statementTestData(),
		"制单人", PageInfo{Current: 1, Total: 1}, now)
	out, err := RenderHTML(&model, data)
	if err != nil {
		t.Fatalf("render statement: %v", err)
	}
	for _, want := range []string{"往来对账单", "示例客户", "CUS-1", "2026-10-01", "期初余额", "XSCK-1", "收款", "120.00", "制单人"} {
		if !strings.Contains(out, want) {
			t.Fatalf("rendered statement missing %q", want)
		}
	}
}

func TestStatementModelInBuiltins(t *testing.T) {
	found := false
	for _, builtin := range builtinTemplates() {
		if builtin.code != BuiltinPartnerStatementCode {
			continue
		}
		found = true
		if builtin.docType != DocTypePartnerStatement {
			t.Fatalf("builtin doc type = %q", builtin.docType)
		}
		if builtin.termsCode != TermsStatementCode {
			t.Fatalf("builtin terms code = %q", builtin.termsCode)
		}
		if err := builtin.model.Validate(); err != nil {
			t.Fatalf("builtin statement model invalid: %v", err)
		}
	}
	if !found {
		t.Fatal("built-in partner statement template is missing")
	}
}

func TestStatementDocTypeWiring(t *testing.T) {
	if !supportedDocType(DocTypePartnerStatement) {
		t.Fatal("PARTNER_STATEMENT must be supported")
	}
	if got := policyResourceFor(DocTypePartnerStatement); got != "finance.ar_ap" {
		t.Fatalf("policy resource = %q", got)
	}
	if got := docTypeName(DocTypePartnerStatement); got != "往来对账单" {
		t.Fatalf("docTypeName = %q", got)
	}
}

func TestStatementTableSourceValidation(t *testing.T) {
	valid := baseModel(Block{
		Type: BlockTable, Source: TableSourceStatementLines,
		Columns: []Column{
			{Field: "date", Width: "20%"},
			{Field: "balance", Width: "20%", Format: "money"},
		},
	})
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid statement table rejected: %v", err)
	}
	if valid.Blocks[0].Columns[0].Title != "日期" {
		t.Fatalf("statement title default = %q, want 日期", valid.Blocks[0].Columns[0].Title)
	}
	invalid := baseModel(Block{
		Type: BlockTable, Source: TableSourceStatementLines,
		Columns: []Column{{Field: "product_name", Width: "20%"}},
	})
	if err := invalid.Validate(); err == nil || !strings.Contains(err.Error(), "unknown table field") {
		t.Fatalf("document-only field accepted on statement table: %v", err)
	}
}

func TestSampleDataIncludesStatement(t *testing.T) {
	now := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	data := SampleData(CompanyProfile{Name: "测试公司"}, nil, "制单人", DocTypePartnerStatement, now)
	stmt, ok := data["statement"].(map[string]any)
	if !ok {
		t.Fatal("sample statement map missing")
	}
	lines, ok := stmt["lines"].([]map[string]any)
	if !ok || len(lines) < 2 {
		t.Fatalf("sample statement lines = %#v", stmt["lines"])
	}
	if stmt["period_start"] == "" || stmt["period_end"] == "" {
		t.Fatalf("sample period = %v..%v", stmt["period_start"], stmt["period_end"])
	}
}
