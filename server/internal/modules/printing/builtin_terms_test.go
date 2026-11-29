package printing

import (
	"strings"
	"testing"
	"time"

	"stockforge/server/internal/modules/purchasing"
)

func TestBuiltinTemplatesCoverEveryDocumentType(t *testing.T) {
	covered := make(map[string]bool)
	for _, builtin := range builtinTemplates() {
		covered[builtin.docType] = true
	}
	wanted := []string{
		purchasing.DocTypePurchaseReceipt,
		purchasing.DocTypePurchaseReturn,
		purchasing.DocTypeSalesOrder,
		purchasing.DocTypeSalesDelivery,
		purchasing.DocTypeSalesReturn,
		purchasing.DocTypeTransfer,
		purchasing.DocTypeStocktakeEntry,
		purchasing.DocTypeStocktakeAdjust,
		purchasing.DocTypeOtherIn,
		purchasing.DocTypeOtherOut,
		DocTypeProductionIssue,
		DocTypeProductionReturn,
		DocTypeProductionReceipt,
		DocTypeRetailSale,
		DocTypeRetailReturn,
	}
	for _, docType := range wanted {
		if !covered[docType] {
			t.Errorf("document type %s has no built-in template", docType)
		}
	}
}

func TestBuiltinTemplatesReferenceSeededTerms(t *testing.T) {
	terms := make(map[string]builtinTerms)
	for _, entry := range builtinTermsList() {
		terms[entry.Code] = entry
	}
	for _, builtin := range builtinTemplates() {
		if builtin.termsCode == "" {
			continue
		}
		entry, ok := terms[builtin.termsCode]
		if !ok {
			t.Errorf("%s binds unknown terms code %s", builtin.code, builtin.termsCode)
			continue
		}
		if strings.TrimSpace(entry.Content) == "" || strings.TrimSpace(entry.Name) == "" {
			t.Errorf("terms %s is empty", entry.Code)
		}
		if err := builtin.model.Validate(); err != nil {
			t.Errorf("%s does not validate: %v", builtin.code, err)
		}
	}
}

func TestBuiltinBusinessModelPrintsTerms(t *testing.T) {
	company := CompanyProfile{Name: "测试公司"}
	terms := &Terms{Code: TermsSalesCode, Name: "销售标准条款", Content: "一、验收条款 {{doc.date+7d}}"}
	now := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	model := businessModel("销售订单")
	data := SampleData(company, terms, "制单人", purchasing.DocTypeSalesOrder, now)
	html, err := RenderHTML(&model, data)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if !strings.Contains(html, "一、验收条款") || !strings.Contains(html, "2026-02-07") {
		t.Fatalf("terms section missing from rendered HTML")
	}
}

func TestBuiltinTermsPlaceholdersExpand(t *testing.T) {
	now := time.Date(2026, 1, 31, 9, 0, 0, 0, time.UTC)
	content := expandTermsContent(
		"日期 {{doc.date}}，有效期至 {{doc.date+1m}}，打印 {{today}}，单据 {{doc.no}}",
		"2026-01-31", "SO-1", "客户", "公司", now,
	)
	if !strings.Contains(content, "日期 2026-01-31") {
		t.Fatalf("doc.date not expanded: %q", content)
	}
	if !strings.Contains(content, "有效期至 2026-02-28") {
		t.Fatalf("month offset should clamp to month end: %q", content)
	}
	if !strings.Contains(content, "打印 2026-01-31") || !strings.Contains(content, "单据 SO-1") {
		t.Fatalf("other placeholders not expanded: %q", content)
	}
}
