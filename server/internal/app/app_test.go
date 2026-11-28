package app_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"stockforge/server/internal/app"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/config"
)

type staticLoader struct {
	caps *authx.Capabilities
}

func (s staticLoader) LoadCapabilities(context.Context, int64, int64) (*authx.Capabilities, error) {
	return s.caps, nil
}

func testCaps() *authx.Capabilities {
	return &authx.Capabilities{
		UserID:      1001,
		TenantID:    1,
		DisplayName: "测试管理员",
		Roles:       []string{"admin"},
		Permissions: []string{
			"meta.document_type.view",
			"purchasing.purchase_receipt.view",
			"purchasing.purchase_receipt.create",
			"purchasing.purchase_receipt.edit",
			"purchasing.purchase_receipt.approve",
			"purchasing.purchase_receipt.void",
			"sales.sales_delivery.view",
			"sales.sales_delivery.create",
			"inventory.other_in.view",
			"inventory.other_out.view",
		},
		FieldPolicies: map[string]map[string]string{
			"purchasing.purchase_receipt": {
				"purchase_price": "HIDDEN",
			},
		},
		PermissionVersion: 1,
	}
}

func newTestApp(t *testing.T) (http.Handler, *authx.JWTManager) {
	t.Helper()
	cfg := config.Default()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	jwt, err := authx.NewJWTManager(authx.JWTConfig{
		Secret:     "0123456789abcdef0123456789abcdef",
		Issuer:     "stockforge-test",
		AccessTTL:  30 * 60 * 1e9,
		RefreshTTL: 14 * 24 * 60 * 60 * 1e9,
	})
	if err != nil {
		t.Fatalf("jwt manager: %v", err)
	}
	a := app.Build(app.Options{
		Config:            cfg,
		Logger:            logger,
		JWT:               jwt,
		CapabilityLoader:  staticLoader{caps: testCaps()},
		ServerVersion:     "9.9.9-test",
		MinClientVersions: map[string]string{"desktop": "0.1.0", "mobile": "0.1.0"},
	})
	return a.Handler(), jwt
}

func request(t *testing.T, h http.Handler, method, path, token string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	return requestJSON(t, h, method, path, "", token)
}

func requestJSON(t *testing.T, h http.Handler, method, path, payload, token string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	var reader io.Reader
	if payload != "" {
		reader = strings.NewReader(payload)
	}
	req := httptest.NewRequest(method, path, reader)
	if payload != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	var body map[string]any
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode %s %s: %v (body=%s)", method, path, err, rec.Body.String())
		}
	}
	return rec, body
}

func TestMetaIsPublicAndUsesEnvelope(t *testing.T) {
	h, _ := newTestApp(t)
	rec, body := request(t, h, http.MethodGet, "/api/v1/meta", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	data, ok := body["data"].(map[string]any)
	if !ok {
		t.Fatalf("missing data object: %#v", body)
	}
	if data["server_version"] != "9.9.9-test" {
		t.Errorf("server_version = %v", data["server_version"])
	}
	meta, ok := body["meta"].(map[string]any)
	if !ok || meta["trace_id"] == "" {
		t.Errorf("expected meta.trace_id: %#v", body["meta"])
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Error("expected X-Request-ID response header")
	}
}

func TestDocumentTypesRequireAuth(t *testing.T) {
	h, _ := newTestApp(t)
	rec, body := request(t, h, http.MethodGet, "/api/v1/meta/document-types", "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	errBody, ok := body["error"].(map[string]any)
	if !ok || errBody["code"] != "UNAUTHORIZED" {
		t.Fatalf("unexpected error envelope: %#v", body)
	}
}

func TestDocumentTypesListAndFieldPolicy(t *testing.T) {
	h, jwt := newTestApp(t)
	token, _, err := jwt.IssueAccess(1001, 1, 1)
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}

	rec, body := request(t, h, http.MethodGet, "/api/v1/meta/document-types", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	items, ok := body["data"].([]any)
	if !ok || len(items) != 12 {
		t.Fatalf("expected 12 document types, got %#v", body["data"])
	}

	var receipt, transfer, retailSale map[string]any
	for _, item := range items {
		dt := item.(map[string]any)
		switch dt["doc_type"] {
		case "PURCHASE_RECEIPT":
			receipt = dt
		case "TRANSFER":
			transfer = dt
		case "RETAIL_SALE":
			retailSale = dt
		}
	}
	if retailSale == nil || retailSale["inventory_effect"] != "OUT" {
		t.Fatalf("RETAIL_SALE metadata missing or wrong effect: %#v", retailSale)
	}
	retailHeaders, _ := retailSale["header_fields"].([]any)
	foundPayment := false
	for _, raw := range retailHeaders {
		field := raw.(map[string]any)
		if field["key"] == "payment_method" {
			foundPayment = true
			if field["type"] != "select" || field["required"] != true {
				t.Fatalf("payment_method field = %#v", field)
			}
			options, _ := field["options"].([]any)
			if len(options) != 4 {
				t.Fatalf("payment_method options = %#v", field["options"])
			}
		}
	}
	if !foundPayment {
		t.Fatal("RETAIL_SALE header metadata lacks payment_method")
	}
	if transfer == nil || transfer["inventory_effect"] != "BOTH" {
		t.Fatalf("TRANSFER metadata missing or wrong effect: %#v", transfer)
	}
	if receipt == nil {
		t.Fatal("PURCHASE_RECEIPT missing from list")
	}

	lines, ok := receipt["line_fields"].([]any)
	if !ok {
		t.Fatalf("line_fields should be an array: %#v", receipt["line_fields"])
	}
	for _, raw := range lines {
		field := raw.(map[string]any)
		if field["key"] == "unit_price" {
			t.Fatal("unit_price should be removed by the HIDDEN purchase_price field policy")
		}
	}

	// Permissions the user lacks are removed from the metadata.
	perms, ok := receipt["permissions"].(map[string]any)
	if !ok {
		t.Fatalf("permissions should be an object: %#v", receipt["permissions"])
	}
	for _, action := range []string{"view", "create", "edit", "approve", "void"} {
		if _, exists := perms[action]; !exists {
			t.Errorf("permission %q should be present", action)
		}
	}
}

func TestDocumentTypeGetAndNotFound(t *testing.T) {
	h, jwt := newTestApp(t)
	token, _, _ := jwt.IssueAccess(1001, 1, 1)

	rec, body := request(t, h, http.MethodGet, "/api/v1/meta/document-types/purchase_receipt", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	data := body["data"].(map[string]any)
	if data["doc_type"] != "PURCHASE_RECEIPT" {
		t.Fatalf("doc_type = %v", data["doc_type"])
	}
	if data["inventory_effect"] != "IN" {
		t.Fatalf("inventory_effect = %v", data["inventory_effect"])
	}

	rec, body = request(t, h, http.MethodGet, "/api/v1/meta/document-types/NOPE", token)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	e, ok := body["error"].(map[string]any)
	if !ok {
		t.Fatalf("missing error envelope: status=%d body=%s", rec.Code, rec.Body.String())
	}
	if e["code"] != "NOT_FOUND" {
		t.Fatalf("code = %v", e["code"])
	}
}

func TestLoginRequestBodyBinding(t *testing.T) {
	h, _ := newTestApp(t)

	// A flat JSON body must decode into the nested huma Body field and reach
	// the handler (which runs with a nil identity service in this test app).
	rec, body := requestJSON(t, h, http.MethodPost, "/api/v1/auth/login",
		`{"login_name":"admin","password":"Admin@12345"}`, "")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	e := body["error"].(map[string]any)
	if e["code"] != "INTERNAL" || !strings.Contains(e["message"].(string), "identity service") {
		t.Fatalf("unexpected error: %#v", e)
	}

	// Missing required fields are rejected by huma validation.
	rec, body = requestJSON(t, h, http.MethodPost, "/api/v1/auth/login", `{}`, "")
	if rec.Code != http.StatusUnprocessableEntity && rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	e = body["error"].(map[string]any)
	if e["code"] != "VALIDATION_FAILED" {
		t.Fatalf("code = %v", e["code"])
	}
}

func TestFinanceEndpointsRequirePermission(t *testing.T) {
	h, jwt := newTestApp(t)
	token, _, err := jwt.IssueAccess(1001, 1, 1)
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}
	for _, path := range []string{
		"/api/v1/accounts",
		"/api/v1/payments",
		"/api/v1/ar-ap?type=AR",
		"/api/v1/ar-ap/aging?type=AP",
	} {
		rec, body := request(t, h, http.MethodGet, path, token)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s status = %d body=%s, want 403", path, rec.Code, rec.Body.String())
		}
		e, ok := body["error"].(map[string]any)
		if !ok || e["code"] != "FORBIDDEN" {
			t.Fatalf("%s error = %#v", path, body)
		}
	}
}

func TestUnknownRouteUsesEnvelope(t *testing.T) {
	h, _ := newTestApp(t)
	rec, body := request(t, h, http.MethodGet, "/api/v1/does-not-exist", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	e, ok := body["error"].(map[string]any)
	if !ok || e["code"] != "NOT_FOUND" {
		t.Fatalf("unexpected error envelope: %#v", body)
	}
}

func TestCORSPreflight(t *testing.T) {
	cfg := config.Default()
	cfg.Server.AllowedOrigins = []string{"http://localhost:1420"}
	a := app.Build(app.Options{
		Config: cfg,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})

	req := httptest.NewRequest(http.MethodOptions, "/api/v1/auth/login", nil)
	req.Header.Set("Origin", "http://localhost:1420")
	req.Header.Set("Access-Control-Request-Method", http.MethodPost)
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:1420" {
		t.Fatalf("allow-origin = %q", got)
	}
	if got := rec.Header().Get("Access-Control-Allow-Headers"); !strings.Contains(got, "Idempotency-Key") {
		t.Fatalf("allow-headers = %q", got)
	}
}

func TestHealthEndpoints(t *testing.T) {
	h, _ := newTestApp(t)
	rec, body := request(t, h, http.MethodGet, "/healthz", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("healthz status = %d", rec.Code)
	}
	data := body["data"].(map[string]any)
	if data["status"] != "ok" {
		t.Fatalf("healthz data = %#v", data)
	}

	rec, body = request(t, h, http.MethodGet, "/readyz", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("readyz status = %d body=%s", rec.Code, rec.Body.String())
	}
	data = body["data"].(map[string]any)
	if data["database"] != "not_configured" {
		t.Fatalf("readyz database = %v", data["database"])
	}
}
