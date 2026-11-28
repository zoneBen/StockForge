package masterdata

import (
	"context"
	"database/sql"
	"os"
	"strconv"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/database"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/idgen"
)

// TestPartnerPriceLifecycle exercises tier resolution, validity windows and
// listing against real MySQL.
func TestPartnerPriceLifecycle(t *testing.T) {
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
	tenantID := time.Now().UnixNano()/1000 + 7
	if tenantID < 0 {
		tenantID = -tenantID
	}
	ids := idgen.MustNew(988)
	partnerID := ids.Next()
	productID := ids.Next()
	unitID := ids.Next()
	suffix := strconv.FormatInt(time.Now().UnixNano()%1_000_000_000, 10)
	if _, err := db.ExecContext(ctx, `
		INSERT INTO md_partner (id, tenant_id, code, name, partner_type, credit_limit, payment_days)
		VALUES (?, ?, ?, ?, 'CUSTOMER', 0, 0)`, partnerID, tenantID, "PT"+suffix, "价格客户"+suffix); err != nil {
		t.Fatalf("insert partner: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO md_unit (id, tenant_id, name, decimals) VALUES (?, ?, ?, 2)`,
		unitID, tenantID, "价格单位"+suffix); err != nil {
		t.Fatalf("insert unit: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO md_product (id, tenant_id, code, name, product_type, base_unit_id)
		VALUES (?, ?, ?, ?, 'FINISHED', ?)`, productID, tenantID, "PP"+suffix, "价格商品"+suffix, unitID); err != nil {
		t.Fatalf("insert product: %v", err)
	}
	defer func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM md_partner_price WHERE tenant_id = ?`, tenantID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM md_product WHERE id = ?`, productID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM md_unit WHERE id = ?`, unitID)
		_, _ = db.ExecContext(context.Background(), `DELETE FROM md_partner WHERE id = ?`, partnerID)
	}()

	store := NewStore(db, ids, clock.System{})
	svc := NewService(store)
	actor := audit.Actor{TenantID: tenantID, UserID: 1}
	enabled := true
	base, err := svc.CreatePartnerPrice(ctx, actor, PartnerPriceInput{
		PartnerID: strconv.FormatInt(partnerID, 10),
		ProductID: strconv.FormatInt(productID, 10),
		MinQty:    "0", Price: "12.50", Enabled: &enabled,
	})
	if err != nil {
		t.Fatalf("create base tier: %v", err)
	}
	if _, err := svc.CreatePartnerPrice(ctx, actor, PartnerPriceInput{
		PartnerID: strconv.FormatInt(partnerID, 10),
		ProductID: strconv.FormatInt(productID, 10),
		MinQty:    "10", Price: "10.00", Enabled: &enabled,
	}); err != nil {
		t.Fatalf("create volume tier: %v", err)
	}

	date := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	res, err := svc.ResolvePartnerPrice(ctx, tenantID, nil, partnerID, productID, 0, decimal.RequireFromString("5"), date)
	if err != nil {
		t.Fatalf("resolve 5: %v", err)
	}
	if !res.Found || res.Price == nil || *res.Price != "12.500000" {
		t.Fatalf("unexpected 5-unit price: %+v", res)
	}
	res, err = svc.ResolvePartnerPrice(ctx, tenantID, nil, partnerID, productID, 0, decimal.RequireFromString("10"), date)
	if err != nil {
		t.Fatalf("resolve 10: %v", err)
	}
	if !res.Found || res.Price == nil || *res.Price != "10.000000" {
		t.Fatalf("unexpected 10-unit price: %+v", res)
	}

	rows, total, err := svc.ListPartnerPrices(ctx, tenantID, nil, PartnerPriceFilter{PartnerID: partnerID}, httpx.Pagination{Page: 1, PageSize: 20})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if total != 2 || len(rows) != 2 {
		t.Fatalf("unexpected list: total=%d rows=%d", total, len(rows))
	}
	if err := svc.DeletePartnerPrice(ctx, actor, parseIDForTest(t, base.ID)); err != nil {
		t.Fatalf("delete base tier: %v", err)
	}
	res, err = svc.ResolvePartnerPrice(ctx, tenantID, nil, partnerID, productID, 0, decimal.RequireFromString("5"), date)
	if err != nil {
		t.Fatalf("resolve after delete: %v", err)
	}
	if res.Found {
		t.Fatalf("deleted base tier should not resolve: %+v", res)
	}
}

func parseIDForTest(t *testing.T, raw string) int64 {
	t.Helper()
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		t.Fatalf("parse id %q: %v", raw, err)
	}
	return id
}
