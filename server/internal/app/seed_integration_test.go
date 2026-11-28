package app_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"stockforge/server/internal/app"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/config"
	"stockforge/server/internal/core/database"
	"stockforge/server/internal/core/idgen"
	"stockforge/server/internal/demo"
	"stockforge/server/internal/meta"
	"stockforge/server/internal/modules/identity"
	"stockforge/server/internal/modules/inventory"
	"stockforge/server/internal/modules/masterdata"
	"stockforge/server/internal/modules/purchasing"
)

// TestWarehouseMetadataAndChineseSearchIntegration verifies the seeded
// warehouse role can read document metadata (but cannot approve) and that
// URL-encoded Chinese product search works. Skipped unless the DSN is set.
func TestWarehouseMetadataAndChineseSearchIntegration(t *testing.T) {
	dsn := os.Getenv("STOCKFORGE_TEST_DSN")
	if dsn == "" {
		t.Skip("STOCKFORGE_TEST_DSN is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("ping db: %v", err)
	}
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	ids := idgen.MustNew(986)
	now := clock.System{}
	if err := identity.Seed(ctx, db, ids, nil); err != nil {
		t.Fatalf("identity seed: %v", err)
	}
	if err := demo.Run(ctx, db, ids, nil); err != nil {
		t.Fatalf("demo seed: %v", err)
	}

	jwt, err := authx.NewJWTManager(authx.JWTConfig{
		Secret:     "0123456789abcdef0123456789abcdef",
		Issuer:     "stockforge-test",
		AccessTTL:  30 * time.Minute,
		RefreshTTL: 14 * 24 * time.Hour,
	})
	if err != nil {
		t.Fatalf("jwt: %v", err)
	}
	idStore := identity.NewStore(db, ids, now)
	idSvc := identity.NewService(idStore, jwt, now, identity.Settings{
		ServerVersion: "test", PermissionVersion: meta.CatalogVersion,
	})
	mdSvc := masterdata.NewService(masterdata.NewStore(db, ids, now))
	invSvc := inventory.NewService(inventory.NewStore(db))
	posting := inventory.NewPostingService(db, ids, now)
	purSvc := purchasing.NewService(purchasing.NewStore(db, ids, now), mdSvc, posting, now)

	h := app.Build(app.Options{
		Config:            config.Default(),
		Logger:            slog.New(slog.NewTextHandler(io.Discard, nil)),
		DB:                db,
		JWT:               jwt,
		CapabilityLoader:  idSvc,
		Identity:          idSvc,
		MasterData:        mdSvc,
		Inventory:         invSvc,
		Purchasing:        purSvc,
		ServerVersion:     "test",
		MinClientVersions: map[string]string{"desktop": "0.1.0", "mobile": "0.1.0"},
	}).Handler()

	whToken := tokenFor(t, ctx, idStore, jwt, "wh")
	adminToken := tokenFor(t, ctx, idStore, jwt, "admin")

	status, body := call(t, h, http.MethodGet, "/api/v1/meta/document-types", whToken)
	if status != http.StatusOK {
		t.Fatalf("wh document-types status = %d body = %v", status, body)
	}
	if data, ok := body["data"].([]any); !ok || len(data) == 0 {
		t.Fatalf("wh document-types data = %#v", body["data"])
	}

	status, _ = call(t, h, http.MethodPost, "/api/v1/documents/1/approve", whToken)
	if status != http.StatusForbidden {
		t.Fatalf("wh approve status = %d, want 403", status)
	}

	// The warehouse role doubles as the store-staff role for M4-A and may read
	// the retail daily close for a day without documents.
	status, body = call(t, h, http.MethodGet,
		"/api/v1/retail/daily-close?date="+time.Now().UTC().Format("2006-01-02"), whToken)
	if status != http.StatusOK {
		t.Fatalf("wh retail daily-close status = %d body = %v", status, body)
	}
	closeData, ok := body["data"].(map[string]any)
	if !ok || closeData["totals"] == nil {
		t.Fatalf("retail daily-close data = %#v", body["data"])
	}

	status, body = call(t, h, http.MethodGet,
		"/api/v1/products/search?q="+url.QueryEscape("金属片"), adminToken)
	if status != http.StatusOK {
		t.Fatalf("search status = %d body = %v", status, body)
	}
	found := false
	for _, raw := range body["data"].([]any) {
		item := raw.(map[string]any)
		if strings.Contains(item["code"].(string), "RAW-METAL-001") {
			found = true
		}
	}
	if !found {
		t.Fatalf("Chinese search did not return RAW-METAL-001: %#v", body["data"])
	}
}

func tokenFor(t *testing.T, ctx context.Context, store *identity.Store, jwt *authx.JWTManager, login string) string {
	t.Helper()
	user, err := store.FindUserByLogin(ctx, identity.TenantID, login)
	if err != nil {
		t.Fatalf("find user %s: %v", login, err)
	}
	token, _, err := jwt.IssueAccess(user.ID, user.TenantID, 1)
	if err != nil {
		t.Fatalf("issue token for %s: %v", login, err)
	}
	return token
}

func call(t *testing.T, h http.Handler, method, path, token string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var body map[string]any
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode %s %s: %v body=%s", method, path, err, rec.Body.String())
		}
	}
	return rec.Code, body
}
