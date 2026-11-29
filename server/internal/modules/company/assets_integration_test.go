package company

import (
	"context"
	"database/sql"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/database"
	"stockforge/server/internal/core/idgen"
)

// TestCompanyAssetIntegration exercises the named image CRUD against MySQL.
func TestCompanyAssetIntegration(t *testing.T) {
	dsn := os.Getenv("STOCKFORGE_TEST_DSN")
	if dsn == "" {
		dsn = os.Getenv("STOCKFORGE_TEST_DATABASE_DSN")
	}
	if dsn == "" {
		t.Skip("STOCKFORGE_TEST_DSN / STOCKFORGE_TEST_DATABASE_DSN is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	tenantID := time.Now().UnixNano()/1000 + 71
	if tenantID < 0 {
		tenantID = -tenantID
	}
	ids := idgen.MustNew(987)
	fileID := ids.Next()
	replacementFileID := ids.Next()
	insertFile := func(id int64, name string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, `
			INSERT INTO sys_file
			    (id, tenant_id, original_name, content_type, size_bytes, sha256, storage_key, created_at)
			VALUES (?, ?, ?, 'image/png', 4, ?, ?, CURRENT_TIMESTAMP(3))`,
			id, tenantID, name, strings.Repeat("0", 64), "test/"+name); err != nil {
			t.Fatalf("insert file: %v", err)
		}
	}
	cleanup := func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM sys_company_asset WHERE tenant_id = ?`, tenantID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM sys_file WHERE tenant_id = ?`, tenantID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM sys_audit_log WHERE tenant_id = ?`, tenantID)
	}
	cleanup()
	defer cleanup()
	insertFile(fileID, "logo.png")
	insertFile(replacementFileID, "logo2.png")

	svc := NewService(NewStore(db, ids, clock.System{}))
	actor := audit.Actor{TenantID: tenantID, UserID: 5151, TraceID: "asset-test"}

	created, err := svc.CreateAsset(ctx, actor, CompanyAssetInput{
		Code: " Logo_Main ", Name: " 公司 Logo ", FileID: assetTestID(fileID), SortOrder: 10,
	})
	if err != nil {
		t.Fatalf("create asset: %v", err)
	}
	if created.Code != "logo_main" {
		t.Fatalf("code = %q, want normalized logo_main", created.Code)
	}
	if created.Name != "公司 Logo" {
		t.Fatalf("name = %q, want trimmed", created.Name)
	}
	if created.FileID != assetTestID(fileID) {
		t.Fatalf("file_id = %q, want %s", created.FileID, assetTestID(fileID))
	}

	if _, err := svc.CreateAsset(ctx, actor, CompanyAssetInput{
		Code: "LOGO_MAIN", Name: "重复", FileID: assetTestID(fileID),
	}); err == nil {
		t.Fatal("duplicate normalized code was accepted")
	}
	if _, err := svc.CreateAsset(ctx, actor, CompanyAssetInput{
		Code: "bad-code", Name: "非法", FileID: assetTestID(fileID),
	}); err == nil {
		t.Fatal("invalid code was accepted")
	}
	if _, err := svc.CreateAsset(ctx, actor, CompanyAssetInput{
		Code: "logo2", Name: "缺文件", FileID: "999999999",
	}); err == nil {
		t.Fatal("missing file was accepted")
	}

	list, err := svc.ListAssets(ctx, tenantID)
	if err != nil {
		t.Fatalf("list assets: %v", err)
	}
	if len(list) != 1 || list[0].Code != "logo_main" {
		t.Fatalf("list = %+v, want one logo_main", list)
	}

	sortOrder := 30
	updated, err := svc.UpdateAsset(ctx, actor, parseTestID(t, created.ID), CompanyAssetUpdate{
		Name: "公司 Logo 新", FileID: assetTestID(replacementFileID), SortOrder: &sortOrder,
	})
	if err != nil {
		t.Fatalf("update asset: %v", err)
	}
	if updated.Name != "公司 Logo 新" || updated.FileID != assetTestID(replacementFileID) || updated.SortOrder != 30 {
		t.Fatalf("updated asset mismatch: %+v", updated)
	}

	if err := svc.DeleteAsset(ctx, actor, parseTestID(t, created.ID)); err != nil {
		t.Fatalf("delete asset: %v", err)
	}
	list, err = svc.ListAssets(ctx, tenantID)
	if err != nil {
		t.Fatalf("list after delete: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("assets after delete = %d, want 0", len(list))
	}
	// The unique key spans soft-deleted rows, so a reused code is rejected.
	if _, err := svc.CreateAsset(ctx, actor, CompanyAssetInput{
		Code: "logo_main", Name: "复用", FileID: assetTestID(fileID),
	}); err == nil {
		t.Fatal("soft-deleted code was reused")
	}

	var audits int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM sys_audit_log
		WHERE tenant_id = ? AND entity_type = 'sys_company_asset'`, tenantID).Scan(&audits); err != nil {
		t.Fatalf("count audit: %v", err)
	}
	if audits != 3 {
		t.Fatalf("asset audit rows = %d, want 3", audits)
	}
}

func assetTestID(id int64) string {
	return strconv.FormatInt(id, 10)
}

func parseTestID(t *testing.T, raw string) int64 {
	t.Helper()
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		t.Fatalf("parse id %q: %v", raw, err)
	}
	return id
}
