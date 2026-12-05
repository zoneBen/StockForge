package notify

import (
	"strings"
	"testing"
)

func TestEventKey(t *testing.T) {
	if got := EventKey("biz_document", "approve"); got != "biz_document.APPROVE" {
		t.Fatalf("EventKey = %q", got)
	}
}

func TestLookupKnownEvent(t *testing.T) {
	def := LookupEvent("biz_document", ActionApprove)
	if def.Key != "biz_document.APPROVE" {
		t.Fatalf("key = %q", def.Key)
	}
	if !def.DefaultRecordEnabled || !def.DefaultBroadcastEnabled {
		t.Fatalf("document approve should record and broadcast by default: %+v", def)
	}
	if !strings.Contains(def.Label, "审核") {
		t.Fatalf("label = %q, want 审核", def.Label)
	}
	if def.DefaultRecipients.All != true {
		t.Fatalf("document approve default recipients = %+v, want all", def.DefaultRecipients)
	}
}

func TestLookupUnknownEventIsReadable(t *testing.T) {
	def := LookupEvent("custom_entity", "APPROVE")
	if def.Key != "custom_entity.APPROVE" {
		t.Fatalf("key = %q", def.Key)
	}
	if !strings.Contains(def.Label, "custom_entity") || !strings.Contains(def.Label, "审核") {
		t.Fatalf("generic label = %q", def.Label)
	}
	if def.DefaultBroadcastEnabled {
		t.Fatalf("unknown events must not broadcast by default")
	}
	if !def.DefaultRecordEnabled {
		t.Fatalf("unknown events must still record by default")
	}
}

func TestDefaultBroadcastOnlyDocumentApproveAndBackup(t *testing.T) {
	if !DefaultRuleFor("biz_document.APPROVE").BroadcastEnabled {
		t.Fatalf("document approve should broadcast")
	}
	for _, key := range []string{
		"biz_document.CREATE", "biz_document.UPDATE", "biz_document.SUBMIT",
		"biz_document.VOID", "md_product.CREATE", "fin_payment.CREATE",
	} {
		if DefaultRuleFor(key).BroadcastEnabled {
			t.Fatalf("%s must not broadcast by default", key)
		}
	}
	for _, key := range []string{"sys_backup_run.COMPLETE", "sys_backup_run.RESTORE", "sys_backup_archive.CREATE"} {
		if !DefaultRuleFor(key).BroadcastEnabled {
			t.Fatalf("%s should broadcast by default", key)
		}
	}
}

func TestPlanEventRecordAndBroadcastToggles(t *testing.T) {
	row := AuditRow{
		ID: 7, TenantID: 1, UserID: 9, ActorName: "张三",
		Action: ActionApprove, EntityType: "biz_document", EntityID: 42,
		AfterJSON: []byte(`{"doc_no":"CG-1","doc_type":"PURCHASE_RECEIPT","partner":{"name":"供应商A"},"total_amount":"123.45"}`),
	}
	rule := DefaultRuleFor("biz_document.APPROVE")
	plan := planEvent(row, rule)
	if !plan.Record || !plan.Broadcast {
		t.Fatalf("plan toggles = record:%v broadcast:%v", plan.Record, plan.Broadcast)
	}
	if !strings.Contains(plan.Title, "采购入库已审核") {
		t.Fatalf("title = %q", plan.Title)
	}
	for _, want := range []string{"CG-1", "供应商A", "123.45", "张三"} {
		if !strings.Contains(plan.Body, want) {
			t.Fatalf("body = %q, missing %q", plan.Body, want)
		}
	}
	if plan.Link != "/documents/PURCHASE_RECEIPT/42" {
		t.Fatalf("link = %q", plan.Link)
	}
	if plan.Severity != SeveritySuccess {
		t.Fatalf("severity = %q", plan.Severity)
	}

	rule.RecordEnabled = false
	plan = planEvent(row, rule)
	if plan.Record || !plan.Broadcast {
		t.Fatalf("record off plan = %+v", plan)
	}

	rule.BroadcastEnabled = false
	plan = planEvent(row, rule)
	if plan.Record || plan.Broadcast {
		t.Fatalf("both off plan = %+v", plan)
	}
}

func TestCatalogKeysAreStableAndUnique(t *testing.T) {
	keys := CatalogKeys()
	if len(keys) == 0 {
		t.Fatal("empty catalog")
	}
	seen := map[string]struct{}{}
	for _, key := range keys {
		if _, ok := seen[key]; ok {
			t.Fatalf("duplicate catalog key %s", key)
		}
		seen[key] = struct{}{}
	}
	if !IsKnownEvent("biz_document.APPROVE") {
		t.Fatal("document approve not in catalog")
	}
}
