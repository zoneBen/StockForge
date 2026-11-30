package backup

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/maintenance"
)

type apiHarness struct {
	handler http.Handler
	svc     *Service
	dir     string
	store   *fakeStore
}

func newAPIHarness(t *testing.T) *apiHarness {
	t.Helper()
	dir := t.TempDir()
	storage := t.TempDir()
	if err := os.MkdirAll(filepath.Join(storage, "1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(storage, "1", "a.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	store := newFakeStore(1)
	clock := newTestClock(time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC))
	svc := newEngineService(t, dir, storage, store, clock)

	httpx.InstallHumaErrorHook()
	router := chi.NewRouter()
	hcfg := huma.DefaultConfig("StockForge test", "1.0.0")
	hcfg.CreateHooks = nil
	hcfg.Transformers = nil
	hcfg.OpenAPIPath = ""
	hcfg.DocsPath = ""
	hcfg.SchemasPath = ""
	api := humachi.New(router, hcfg)
	Register(api, svc)

	caps := &authx.Capabilities{Permissions: []string{"system.backup.view", "system.backup.manage"}}
	ac := &authx.AuthContext{TenantID: 1, UserID: 7, Capabilities: caps}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		router.ServeHTTP(w, r.WithContext(authx.WithAuth(r.Context(), ac)))
	})
	return &apiHarness{handler: handler, svc: svc, dir: dir, store: store}
}

func (h *apiHarness) do(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.handler.ServeHTTP(rec, req)
	return rec
}

func decodeError(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct {
		Error struct {
			Code      string `json:"code"`
			MessageZh string `json:"message_zh"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error %s: %v", rec.Body.String(), err)
	}
	return body.Error.Code
}

func TestAPIPoliciesRunsStatusAndList(t *testing.T) {
	maintenance.Exit()
	t.Cleanup(maintenance.Exit)
	h := newAPIHarness(t)

	rec := h.do(t, http.MethodGet, "/api/v1/system/backups/policies", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get policies = %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"schedule":"DAILY"`) {
		t.Fatalf("policies body = %s", rec.Body.String())
	}

	rec = h.do(t, http.MethodPut, "/api/v1/system/backups/policies",
		`{"db":{"retention_days":5,"schedule":"HOURLY","interval_hours":2},"files":{"enabled":false}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("put policies = %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"retention_days":5`) {
		t.Fatalf("updated policies = %s", rec.Body.String())
	}

	rec = h.do(t, http.MethodPut, "/api/v1/system/backups/policies", `{"db":{"schedule":"YEARLY"}}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid policy status = %d %s", rec.Code, rec.Body.String())
	}

	rec = h.do(t, http.MethodGet, "/api/v1/system/backups/runs?limit=5", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("runs = %d %s", rec.Code, rec.Body.String())
	}
	rec = h.do(t, http.MethodGet, "/api/v1/system/backups/latest", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"db":null`) {
		t.Fatalf("latest = %d %s", rec.Code, rec.Body.String())
	}
	rec = h.do(t, http.MethodGet, "/api/v1/system/backups/status", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"maintenance":false`) {
		t.Fatalf("status = %d %s", rec.Code, rec.Body.String())
	}
	rec = h.do(t, http.MethodGet, "/api/v1/system/backups", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("list = %d %s", rec.Code, rec.Body.String())
	}
}

func TestAPIRunNowRunAsyncAndDownload(t *testing.T) {
	maintenance.Exit()
	t.Cleanup(maintenance.Exit)
	h := newAPIHarness(t)

	// The legacy run-now endpoint accepts an empty body.
	rec := h.do(t, http.MethodPost, "/api/v1/system/backups/run-now", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("run-now = %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"status":"SUCCESS"`) {
		t.Fatalf("run-now body = %s", rec.Body.String())
	}

	rec = h.do(t, http.MethodPost, "/api/v1/system/backups/run", `{"kinds":"DB"}`)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("async run = %d %s", rec.Code, rec.Body.String())
	}

	// Wait for the background run to finish.
	deadline := time.Now().Add(5 * time.Second)
	for {
		rec = h.do(t, http.MethodGet, "/api/v1/system/backups/runs?limit=20", "")
		if strings.Contains(rec.Body.String(), `"status":"SUCCESS"`) &&
			strings.Contains(rec.Body.String(), `"trigger":"MANUAL"`) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("async run did not finish: %s", rec.Body.String())
		}
		time.Sleep(20 * time.Millisecond)
	}

	rec = h.do(t, http.MethodPost, "/api/v1/system/backups/run", `{"kinds":"NOPE"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid kinds = %d %s", rec.Code, rec.Body.String())
	}

	listRec := h.do(t, http.MethodGet, "/api/v1/system/backups", "")
	var listBody struct {
		Data []BackupInfo `json:"data"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listBody); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(listBody.Data) == 0 {
		t.Fatalf("list = %s", listRec.Body.String())
	}
	name := ""
	for _, info := range listBody.Data {
		if info.Kind == string(KindDB) {
			name = info.Name
			break
		}
	}
	if name == "" {
		t.Fatalf("no DB archive in %+v", listBody.Data)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/system/backups/"+name+"/download", nil)
	rec = httptest.NewRecorder()
	h.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("download = %d %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Content-Type") != "application/zip" || rec.Body.Len() == 0 {
		t.Fatalf("download headers=%v size=%d", rec.Header(), rec.Body.Len())
	}
}

func TestAPIRestoreValidation(t *testing.T) {
	maintenance.Exit()
	t.Cleanup(maintenance.Exit)
	h := newAPIHarness(t)

	rec := h.do(t, http.MethodPost, "/api/v1/system/backups/stockforge-db-20260101-000000.zip/restore",
		`{"confirm":"NO"}`)
	if rec.Code != http.StatusBadRequest || decodeError(t, rec) != string(apperrCodeValidation) {
		t.Fatalf("restore confirm = %d %s", rec.Code, rec.Body.String())
	}

	// multipart with a wrong confirm string is rejected before touching the file
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("confirm", "NO")
	part, err := mw.CreateFormFile("file", "x.zip")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte("not a zip"))
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/system/backups/restore-upload", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec = httptest.NewRecorder()
	h.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("restore upload confirm = %d %s", rec.Code, rec.Body.String())
	}
}

// apperrCodeValidation avoids repeating the string literal in assertions.
const apperrCodeValidation = "VALIDATION_FAILED"
