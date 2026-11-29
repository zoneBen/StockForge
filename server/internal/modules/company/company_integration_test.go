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

// TestCompanyProfileIntegration updates and re-reads the profile for a private
// tenant against real MySQL.
func TestCompanyProfileIntegration(t *testing.T) {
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

	tenantID := time.Now().UnixNano()/1000 + 31
	if tenantID < 0 {
		tenantID = -tenantID
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM sys_company_profile WHERE tenant_id = ?`, tenantID); err != nil {
		t.Fatalf("clean profile: %v", err)
	}
	defer func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM sys_company_profile WHERE tenant_id = ?`, tenantID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM sys_file WHERE tenant_id = ?`, tenantID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM sys_audit_log WHERE tenant_id = ?`, tenantID)
	}()

	ids := idgen.MustNew(986)
	logoFileID := ids.Next()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO sys_file
		    (id, tenant_id, original_name, content_type, size_bytes, sha256, storage_key, created_at)
		VALUES (?, ?, 'logo.png', 'image/png', 4, ?, ?, CURRENT_TIMESTAMP(3))`,
		logoFileID, tenantID, strings.Repeat("0", 64), "test/logo.png"); err != nil {
		t.Fatalf("insert logo file: %v", err)
	}
	svc := NewService(NewStore(db, ids, clock.System{}))

	empty, err := svc.Get(ctx, tenantID)
	if err != nil {
		t.Fatalf("get empty profile: %v", err)
	}
	if empty.Name != "" || empty.Phone != nil {
		t.Fatalf("expected empty profile, got %+v", empty)
	}

	actor := audit.Actor{TenantID: tenantID, UserID: 4242, TraceID: "test-trace"}
	updated, err := svc.Update(ctx, actor, CompanyProfileInput{
		Name:        "  测试有限公司  ",
		ShortName:   "测试公司",
		LogoFileID:  strconv.FormatInt(logoFileID, 10),
		Address:     "上海市浦东新区世纪大道 1 号",
		Phone:       "021-12345678",
		Email:       "finance@example.com",
		TaxNo:       "91310000TEST0001",
		BankName:    "测试银行",
		BankAccount: "6222000000000001",
		Website:     "https://example.com",
	})
	if err != nil {
		t.Fatalf("update profile: %v", err)
	}
	if updated.Name != "测试有限公司" {
		t.Fatalf("name = %q, want trimmed value", updated.Name)
	}
	if updated.ShortName == nil || *updated.ShortName != "测试公司" {
		t.Fatalf("short_name = %v", updated.ShortName)
	}
	if updated.UpdatedAt == nil || *updated.UpdatedAt == "" {
		t.Fatal("updated_at should be populated")
	}
	if updated.LogoFileID == nil || *updated.LogoFileID != strconv.FormatInt(logoFileID, 10) {
		t.Fatalf("logo_file_id = %v, want %d", updated.LogoFileID, logoFileID)
	}

	loaded, err := svc.Get(ctx, tenantID)
	if err != nil {
		t.Fatalf("get profile: %v", err)
	}
	if loaded.Name != "测试有限公司" ||
		loaded.LogoFileID == nil || *loaded.LogoFileID != strconv.FormatInt(logoFileID, 10) ||
		loaded.Address == nil || *loaded.Address != "上海市浦东新区世纪大道 1 号" ||
		loaded.Phone == nil || *loaded.Phone != "021-12345678" ||
		loaded.Email == nil || *loaded.Email != "finance@example.com" ||
		loaded.TaxNo == nil || *loaded.TaxNo != "91310000TEST0001" ||
		loaded.BankName == nil || *loaded.BankName != "测试银行" ||
		loaded.BankAccount == nil || *loaded.BankAccount != "6222000000000001" ||
		loaded.Website == nil || *loaded.Website != "https://example.com" {
		t.Fatalf("loaded profile mismatch: %+v", loaded)
	}

	var audits int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM sys_audit_log
		WHERE tenant_id = ? AND entity_type = 'sys_company_profile'`,
		tenantID).Scan(&audits); err != nil {
		t.Fatalf("count audit: %v", err)
	}
	if audits != 1 {
		t.Fatalf("audit rows = %d, want 1", audits)
	}

	var actorID sql.NullInt64
	if err := db.QueryRowContext(ctx, `
		SELECT user_id FROM sys_audit_log
		WHERE tenant_id = ? AND entity_type = 'sys_company_profile'
		LIMIT 1`, tenantID).Scan(&actorID); err != nil {
		t.Fatalf("read audit actor: %v", err)
	}
	if !actorID.Valid || actorID.Int64 != 4242 {
		t.Fatalf("audit user_id = %v, want 4242", actorID)
	}
}
