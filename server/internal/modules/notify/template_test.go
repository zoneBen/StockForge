package notify

import (
	"strings"
	"testing"
)

func TestRenderTemplateDottedPaths(t *testing.T) {
	ctx := map[string]any{
		"doc_no":  "CG-1",
		"partner": map[string]any{"name": "供应商A"},
		"amount":  12.5,
	}
	out := RenderTemplate("单号：{{doc_no}}；往来：{{partner.name}}；金额：{{ amount }}", ctx)
	if out != "单号：CG-1；往来：供应商A；金额：12.5" {
		t.Fatalf("render = %q", out)
	}
}

func TestRenderTemplateMissingValue(t *testing.T) {
	out := RenderTemplate("单号：{{doc_no}}", map[string]any{})
	if out != "单号："+PlaceholderForMissing {
		t.Fatalf("render = %q", out)
	}
}

func TestBuildTemplateContextAliases(t *testing.T) {
	row := AuditRow{ID: 1, TenantID: 1, ActorName: "李四", Action: ActionCreate, EntityType: "biz_document", EntityID: 5}
	payload := PayloadMap([]byte(`{"doc_no":"XS-9","doc_type":"SALES_ORDER","partner":{"name":"客户B"},"total_amount":"88.00"}`))
	def := LookupEvent("biz_document", ActionCreate)
	ctx := BuildTemplateContext(row, payload, def)
	if ctx["doc_type_label"] != "销售订单" {
		t.Fatalf("doc_type_label = %v", ctx["doc_type_label"])
	}
	if ctx["partner_name"] != "客户B" {
		t.Fatalf("partner_name = %v", ctx["partner_name"])
	}
	if ctx["actor_name"] != "李四" {
		t.Fatalf("actor_name = %v", ctx["actor_name"])
	}
	if ctx["entity_label"] != "单据" {
		t.Fatalf("entity_label = %v", ctx["entity_label"])
	}
}

func TestPayloadMapHandlesNonObject(t *testing.T) {
	if got := PayloadMap([]byte(`[1,2,3]`)); len(got) != 0 {
		t.Fatalf("array payload = %#v", got)
	}
	if got := PayloadMap(nil); len(got) != 0 {
		t.Fatalf("nil payload = %#v", got)
	}
}

func TestTruncateRunes(t *testing.T) {
	if got := truncateRunes("一二三四五", 3); got != "一二…" {
		t.Fatalf("truncate = %q", got)
	}
	if got := truncateRunes("短", 10); got != "短" {
		t.Fatalf("truncate = %q", got)
	}
}

func TestGenericTemplateUsesReadableEntity(t *testing.T) {
	row := AuditRow{ID: 1, TenantID: 1, ActorName: "王五", Action: ActionUpdate, EntityType: "custom_entity", EntityID: 3}
	plan := planEvent(row, DefaultRuleFor("custom_entity.UPDATE"))
	if !strings.Contains(plan.Title, "custom_entity") {
		t.Fatalf("title = %q", plan.Title)
	}
	if !strings.Contains(plan.Body, "王五") {
		t.Fatalf("body = %q", plan.Body)
	}
}
