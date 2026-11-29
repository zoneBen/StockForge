package printing

import (
	"strings"
	"testing"
	"time"

	"stockforge/server/internal/modules/purchasing"
)

func TestPrintDataPeopleNames(t *testing.T) {
	now := time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)
	doc := &purchasing.DocumentDTO{
		DocumentSummaryDTO: purchasing.DocumentSummaryDTO{
			DocNo: "XS-1", DocType: purchasing.DocTypeSalesOrder,
			CreatedByName: "张三", ApprovedByName: "李四",
			Salesperson: &purchasing.PersonRef{ID: "2", Name: "王五"},
			Handler:     &purchasing.PersonRef{ID: "3", Name: "赵六"},
		},
	}
	data := buildPrintData(CompanyProfile{}, nil, nil, doc, "当前用户", PageInfo{Current: 1, Total: 1}, now)
	docMap, ok := data["document"].(map[string]any)
	if !ok {
		t.Fatal("document map missing")
	}
	cases := map[string]string{
		"created_by_name":  "张三",
		"approved_by_name": "李四",
		"salesperson_name": "王五",
		"handler_name":     "赵六",
	}
	for key, want := range cases {
		if got, _ := docMap[key].(string); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

func TestPrintDataPeopleEmptyWhenNil(t *testing.T) {
	now := time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)
	data := buildPrintData(CompanyProfile{}, nil, nil, &purchasing.DocumentDTO{}, "", PageInfo{Current: 1, Total: 1}, now)
	docMap := data["document"].(map[string]any)
	for _, key := range []string{"created_by_name", "approved_by_name", "salesperson_name", "handler_name"} {
		if got, _ := docMap[key].(string); got != "" {
			t.Errorf("%s = %q, want empty", key, got)
		}
	}
}

func TestContractModelRendersSalespersonAndCreator(t *testing.T) {
	now := time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)
	model := contractModel("销售合同")
	data := SampleData(CompanyProfile{Name: "测试公司"}, nil, "当前用户",
		purchasing.DocTypeSalesOrder, now)
	html, err := RenderHTML(&model, data)
	if err != nil {
		t.Fatalf("render contract: %v", err)
	}
	for _, want := range []string{
		"销售员：销售员",
		"制单：制单人",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("rendered contract missing %q", want)
		}
	}
}
