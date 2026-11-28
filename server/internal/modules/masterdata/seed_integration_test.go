package masterdata

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"stockforge/server/internal/core/database"
	"stockforge/server/internal/core/idgen"
)

func TestSeedUnitsIdempotent(t *testing.T) {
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
	tenantID := time.Now().UnixNano()/1000 + 11
	if tenantID < 0 {
		tenantID = -tenantID
	}
	ids := idgen.MustNew(989)
	defer func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM md_unit WHERE tenant_id = ?`, tenantID)
	}()

	if err := SeedUnits(ctx, db, ids, tenantID, nil); err != nil {
		t.Fatalf("seed once: %v", err)
	}
	var first int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM md_unit WHERE tenant_id = ?`, tenantID).Scan(&first); err != nil {
		t.Fatalf("count: %v", err)
	}
	if first != len(defaultUnits) {
		t.Fatalf("seeded %d units, want %d", first, len(defaultUnits))
	}
	// Preserve a tenant-specific decimals value across a second seed.
	if _, err := db.ExecContext(ctx, `UPDATE md_unit SET decimals = 1 WHERE tenant_id = ? AND name = '千克'`, tenantID); err != nil {
		t.Fatalf("update: %v", err)
	}
	if err := SeedUnits(ctx, db, ids, tenantID, nil); err != nil {
		t.Fatalf("seed twice: %v", err)
	}
	var second int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM md_unit WHERE tenant_id = ?`, tenantID).Scan(&second); err != nil {
		t.Fatalf("count after: %v", err)
	}
	if second != first {
		t.Fatalf("second seed changed count: %d -> %d", first, second)
	}
	var decimals int
	if err := db.QueryRowContext(ctx, `SELECT decimals FROM md_unit WHERE tenant_id = ? AND name = '千克'`, tenantID).Scan(&decimals); err != nil {
		t.Fatalf("read decimals: %v", err)
	}
	if decimals != 1 {
		t.Fatalf("tenant decimals overwritten: %d", decimals)
	}
}
