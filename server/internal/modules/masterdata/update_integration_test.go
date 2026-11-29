package masterdata

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strconv"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/database"
	"stockforge/server/internal/core/idgen"
)

// TestUpdateUnitAndCategoryIntegration exercises unit/category updates, duplicate
// detection and category cycle rejection against real MySQL.
func TestUpdateUnitAndCategoryIntegration(t *testing.T) {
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
	tenantID := time.Now().UnixNano()/1000 + 41
	if tenantID < 0 {
		tenantID = -tenantID
	}
	store := NewStore(db, idgen.MustNew(1002), clock.System{})
	actor := audit.Actor{TenantID: tenantID, UserID: 1}
	defer func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM md_category WHERE tenant_id = ?`, tenantID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM md_unit WHERE tenant_id = ?`, tenantID)
	}()

	unit, err := store.CreateUnit(ctx, actor, "件", 0)
	if err != nil {
		t.Fatalf("create unit: %v", err)
	}
	updated, err := store.UpdateUnit(ctx, actor, parseDTOID(t, unit.ID), "个", 3)
	if err != nil {
		t.Fatalf("update unit: %v", err)
	}
	if updated.Name != "个" || updated.Decimals != 3 {
		t.Fatalf("updated unit = %+v", updated)
	}
	other, err := store.CreateUnit(ctx, actor, "箱", 0)
	if err != nil {
		t.Fatalf("create second unit: %v", err)
	}
	if _, err := store.UpdateUnit(ctx, actor, parseDTOID(t, other.ID), "个", 0); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("duplicate unit update err = %v, want ErrDuplicate", err)
	}
	if _, err := store.UpdateUnit(ctx, actor, 1<<60, "个", 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing unit update err = %v, want ErrNotFound", err)
	}

	root, err := store.CreateCategory(ctx, actor, "根", 0, 0)
	if err != nil {
		t.Fatalf("create root category: %v", err)
	}
	rootID := parseDTOID(t, root.ID)
	child, err := store.CreateCategory(ctx, actor, "子", rootID, 0)
	if err != nil {
		t.Fatalf("create child category: %v", err)
	}
	childID := parseDTOID(t, child.ID)
	updatedCat, err := store.UpdateCategory(ctx, actor, childID, "子2", rootID, 5)
	if err != nil {
		t.Fatalf("update category: %v", err)
	}
	if updatedCat.Name != "子2" || updatedCat.SortNo != 5 {
		t.Fatalf("updated category = %+v", updatedCat)
	}
	if _, err := store.UpdateCategory(ctx, actor, rootID, "根", childID, 0); !errors.Is(err, ErrCycle) {
		t.Fatalf("cycle update err = %v, want ErrCycle", err)
	}
	if _, err := store.UpdateCategory(ctx, actor, rootID, "根", rootID, 0); !errors.Is(err, ErrCycle) {
		t.Fatalf("self-parent update err = %v, want ErrCycle", err)
	}
	if _, err := store.UpdateCategory(ctx, actor, childID, "子2", 1<<60, 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing parent update err = %v, want ErrNotFound", err)
	}
}

func parseDTOID(t *testing.T, raw string) int64 {
	t.Helper()
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		t.Fatalf("parse id %q: %v", raw, err)
	}
	return id
}
