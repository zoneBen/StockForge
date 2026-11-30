package notify

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/httpx"
)

func buildTestAPI(t *testing.T, svc *Service) http.Handler {
	t.Helper()
	httpx.InstallHumaErrorHook()
	router := chi.NewRouter()
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ac := &authx.AuthContext{
				UserID: 7, TenantID: 1,
				Capabilities: &authx.Capabilities{
					UserID: 7, TenantID: 1,
					Permissions: []string{PermView, PermManage},
				},
			}
			next.ServeHTTP(w, r.WithContext(authx.WithAuth(r.Context(), ac)))
		})
	})
	hcfg := huma.DefaultConfig("StockForge test API", "test")
	hcfg.CreateHooks = nil
	hcfg.Transformers = nil
	hcfg.OpenAPIPath = ""
	hcfg.DocsPath = ""
	hcfg.SchemasPath = ""
	api := humachi.New(router, hcfg)
	Register(api, svc)
	return router
}

func doJSON(t *testing.T, h http.Handler, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode %s %s: %v body=%s", method, path, err, rec.Body.String())
		}
	}
	return rec.Code, out
}

func newAPITestService() (*Service, *fakeRepo) {
	repo := newFakeRepo()
	repo.notifications = []*Notification{
		{ID: 1, TenantID: 1, Kind: KindEvent, Title: "采购入库已审核", Body: "单号 CG-1", Severity: SeveritySuccess, CreatedAt: testNow},
		{ID: 2, TenantID: 1, Kind: KindEvent, Title: "商品已创建", Body: "商品 A", Severity: SeverityInfo, CreatedAt: testNow},
	}
	repo.recipients[1] = []int64{7}
	repo.recipients[2] = []int64{7}
	repo.read[1] = map[int64]bool{}
	repo.read[2] = map[int64]bool{}
	repo.events = []*EventRecord{{
		ID: 11, TenantID: 1, EventKey: "biz_document.APPROVE", EntityType: "biz_document",
		Action: ActionApprove, ActorName: "张三", Summary: "采购入库已审核",
		Payload: []byte(`{"doc_no":"CG-1"}`), CreatedAt: testNow,
	}}
	return newTestService(repo), repo
}

func TestNotificationAPI(t *testing.T) {
	svc, _ := newAPITestService()
	h := buildTestAPI(t, svc)

	status, body := doJSON(t, h, http.MethodGet, "/api/v1/notifications?page=1&page_size=10", nil)
	if status != http.StatusOK {
		t.Fatalf("list status = %d body=%v", status, body)
	}
	meta := body["meta"].(map[string]any)
	if meta["total"].(float64) != 2 {
		t.Fatalf("meta = %v", meta)
	}
	data := body["data"].([]any)
	if len(data) != 2 {
		t.Fatalf("data = %v", data)
	}

	status, body = doJSON(t, h, http.MethodGet, "/api/v1/notifications?unread=true", nil)
	if status != http.StatusOK {
		t.Fatalf("unread list status = %d", status)
	}
	if len(body["data"].([]any)) != 2 {
		t.Fatalf("unread list = %v", body["data"])
	}

	status, body = doJSON(t, h, http.MethodGet, "/api/v1/notifications/unread-count", nil)
	if status != http.StatusOK {
		t.Fatalf("unread count status = %d", status)
	}
	if body["data"].(map[string]any)["count"].(float64) != 2 {
		t.Fatalf("unread count = %v", body["data"])
	}

	status, _ = doJSON(t, h, http.MethodPost, "/api/v1/notifications/1/read", nil)
	if status != http.StatusOK {
		t.Fatalf("read status = %d", status)
	}
	status, body = doJSON(t, h, http.MethodGet, "/api/v1/notifications/unread-count", nil)
	if status != http.StatusOK || body["data"].(map[string]any)["count"].(float64) != 1 {
		t.Fatalf("unread after read = %v", body)
	}

	status, body = doJSON(t, h, http.MethodPost, "/api/v1/notifications/read-all", nil)
	if status != http.StatusOK {
		t.Fatalf("read all status = %d", status)
	}
	if body["data"].(map[string]any)["updated"].(float64) != 1 {
		t.Fatalf("read all = %v", body["data"])
	}

	status, body = doJSON(t, h, http.MethodPost, "/api/v1/ws-ticket", nil)
	if status != http.StatusOK {
		t.Fatalf("ws-ticket status = %d body=%v", status, body)
	}
	if body["data"].(map[string]any)["ticket"] == "" {
		t.Fatalf("ticket = %v", body["data"])
	}
}

func TestRuleChannelEventAPI(t *testing.T) {
	svc, _ := newAPITestService()
	h := buildTestAPI(t, svc)

	status, body := doJSON(t, h, http.MethodGet, "/api/v1/notification-rules", nil)
	if status != http.StatusOK {
		t.Fatalf("rules status = %d body=%v", status, body)
	}
	rules := body["data"].(map[string]any)
	if len(rules["items"].([]any)) == 0 {
		t.Fatalf("rules = %v", rules)
	}

	status, body = doJSON(t, h, http.MethodPut, "/api/v1/notification-rules/biz_document.APPROVE", map[string]any{
		"record_enabled": true, "broadcast_enabled": true,
		"recipients": map[string]any{"user_ids": []string{"7"}},
		"channels":   []string{"inapp"},
	})
	if status != http.StatusOK {
		t.Fatalf("update rule status = %d body=%v", status, body)
	}

	status, body = doJSON(t, h, http.MethodGet, "/api/v1/notification-channels", nil)
	if status != http.StatusOK {
		t.Fatalf("channels status = %d body=%v", status, body)
	}
	if len(body["data"].([]any)) == 0 {
		t.Fatalf("channels = %v", body["data"])
	}

	status, body = doJSON(t, h, http.MethodPut, "/api/v1/notification-channels/wecom", map[string]any{
		"name": "企业微信", "enabled": true,
		"config": map[string]any{"corp_id": "corp", "agent_id": "7", "secret": "top"},
	})
	if status != http.StatusOK {
		t.Fatalf("update channel status = %d body=%v", status, body)
	}
	dto := body["data"].(map[string]any)
	config := dto["config"].(map[string]any)
	if config["secret"] != MaskValue {
		t.Fatalf("secret = %v", config["secret"])
	}

	status, body = doJSON(t, h, http.MethodGet, "/api/v1/notification-events?entity_type=biz_document", nil)
	if status != http.StatusOK {
		t.Fatalf("events status = %d body=%v", status, body)
	}
	if len(body["data"].([]any)) != 1 {
		t.Fatalf("events = %v", body["data"])
	}
}

func TestNotificationRoutesRejectOtherUsers(t *testing.T) {
	svc, repo := newAPITestService()
	h := buildTestAPI(t, svc)
	// Notification 2 is addressed to user 7; remove it and ensure another user
	// cannot mark it read.
	repo.recipients[2] = []int64{99}
	status, _ := doJSON(t, h, http.MethodPost, "/api/v1/notifications/2/read", nil)
	if status != http.StatusNotFound {
		t.Fatalf("foreign notification status = %d", status)
	}
}

func TestRoutesUseManagePermission(t *testing.T) {
	httpx.InstallHumaErrorHook()
	svc, _ := newAPITestService()
	router := chi.NewRouter()
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ac := &authx.AuthContext{
				UserID: 7, TenantID: 1,
				Capabilities: &authx.Capabilities{UserID: 7, TenantID: 1, Permissions: []string{PermView}},
			}
			next.ServeHTTP(w, r.WithContext(authx.WithAuth(r.Context(), ac)))
		})
	})
	hcfg := huma.DefaultConfig("test", "test")
	hcfg.CreateHooks = nil
	hcfg.Transformers = nil
	hcfg.OpenAPIPath = ""
	hcfg.DocsPath = ""
	hcfg.SchemasPath = ""
	api := humachi.New(router, hcfg)
	Register(api, svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/notification-rules", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "FORBIDDEN") {
		t.Fatalf("body = %s", rec.Body.String())
	}
}
