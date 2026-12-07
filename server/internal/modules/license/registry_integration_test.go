package license

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/database"
	"stockforge/server/internal/core/idgen"
)

func TestRegistryLifecycleIntegration(t *testing.T) {
	dsn := os.Getenv("STOCKFORGE_TEST_DSN")
	if dsn == "" {
		dsn = os.Getenv("STOCKFORGE_TEST_DATABASE_DSN")
	}
	if dsn == "" {
		t.Skip("STOCKFORGE_TEST_DSN / STOCKFORGE_TEST_DATABASE_DSN is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	tenantID := time.Now().UnixNano()%1_000_000_000 + 1000
	if _, err := db.ExecContext(ctx, `
		INSERT INTO sys_tenant (id, name, status) VALUES (?, ?, 1)
		ON DUPLICATE KEY UPDATE name = VALUES(name)`, tenantID, "license-test"); err != nil {
		t.Fatalf("tenant: %v", err)
	}
	defer func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM sys_client WHERE tenant_id = ?`, tenantID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM sys_tenant WHERE id = ?`, tenantID)
	}()

	ids := idgen.MustNew(991)
	registry := NewRegistry(db, ids, clock.System{}, nil)

	first, err := registry.RegisterOrTouch(ctx, RegisterInput{
		TenantID: tenantID, ClientID: "first-client", Type: ClientTypeDesktop,
		Name: "First", IP: "10.0.0.1",
	})
	if err != nil {
		t.Fatalf("first client: %v", err)
	}
	if first.Status != ClientStatusApproved {
		t.Fatalf("first client status = %s, want APPROVED", first.Status)
	}

	second, err := registry.RegisterOrTouch(ctx, RegisterInput{
		TenantID: tenantID, ClientID: "second-client", Type: ClientTypeDesktop,
		Name: "Second", IP: "10.0.0.2",
	})
	if err != nil {
		t.Fatalf("second client: %v", err)
	}
	if second.Status != ClientStatusPending {
		t.Fatalf("second client status = %s, want PENDING", second.Status)
	}

	mobile, err := registry.RegisterOrTouch(ctx, RegisterInput{
		TenantID: tenantID, ClientID: "mobile-client", Type: ClientTypeMobile,
		Name: "Phone", IP: "10.0.0.3",
	})
	if err != nil {
		t.Fatalf("mobile client: %v", err)
	}
	if mobile.Status != ClientStatusPending {
		t.Fatalf("mobile client status = %s, want PENDING", mobile.Status)
	}

	if _, err := registry.Approve(ctx, tenantID, second.ID, 1); err != nil {
		t.Fatalf("approve second: %v", err)
	}
	counts, err := registry.Counts(ctx, tenantID)
	if err != nil {
		t.Fatalf("counts: %v", err)
	}
	if counts.DesktopApproved != 2 || counts.MobilePending != 1 {
		t.Fatalf("counts = %+v", counts)
	}

	// Downgrading to a single desktop seat revokes the newer approval.
	if err := registry.EnforceLimits(ctx, tenantID, Limits{DesktopClients: 1, MobileClients: 0}, false); err != nil {
		t.Fatalf("enforce limits: %v", err)
	}
	reloaded, err := registry.GetByID(ctx, tenantID, second.ID)
	if err != nil {
		t.Fatalf("reload second: %v", err)
	}
	if reloaded.Status != ClientStatusBlocked {
		t.Fatalf("second status = %s, want BLOCKED", reloaded.Status)
	}

	// A blocked client id stays blocked on the next heartbeat.
	again, err := registry.RegisterOrTouch(ctx, RegisterInput{
		TenantID: tenantID, ClientID: "second-client", Type: ClientTypeDesktop,
		Name: "Second", IP: "10.0.0.2",
	})
	if err != nil {
		t.Fatalf("re-register blocked: %v", err)
	}
	if again.Status != ClientStatusBlocked {
		t.Fatalf("re-registered status = %s, want BLOCKED", again.Status)
	}

	if _, err := registry.Restore(ctx, tenantID, second.ID); err != nil {
		t.Fatalf("restore: %v", err)
	}
	restored, _ := registry.GetByID(ctx, tenantID, second.ID)
	if restored.Status != ClientStatusPending {
		t.Fatalf("restored status = %s, want PENDING", restored.Status)
	}
}
