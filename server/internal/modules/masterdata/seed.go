package masterdata

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"

	"stockforge/server/internal/core/idgen"
)

type defaultUnit struct {
	Name     string
	Decimals int
}

// defaultUnits covers the common count, weight, length, area and volume units
// used by small manufacturers and retailers. Names are unique per tenant; the
// seed is idempotent and never overwrites a unit the tenant already edited.
var defaultUnits = []defaultUnit{
	{Name: "个", Decimals: 0},
	{Name: "件", Decimals: 0},
	{Name: "片", Decimals: 0},
	{Name: "台", Decimals: 0},
	{Name: "套", Decimals: 0},
	{Name: "盒", Decimals: 0},
	{Name: "袋", Decimals: 0},
	{Name: "包", Decimals: 0},
	{Name: "箱", Decimals: 0},
	{Name: "卷", Decimals: 0},
	{Name: "张", Decimals: 0},
	{Name: "千克", Decimals: 3},
	{Name: "克", Decimals: 3},
	{Name: "吨", Decimals: 3},
	{Name: "米", Decimals: 3},
	{Name: "厘米", Decimals: 2},
	{Name: "毫米", Decimals: 2},
	{Name: "平方米", Decimals: 3},
	{Name: "立方米", Decimals: 3},
	{Name: "升", Decimals: 3},
	{Name: "毫升", Decimals: 3},
}

// SeedUnits inserts the built-in units for a tenant. Existing names are left
// untouched so tenant-specific decimals survive upgrades.
func SeedUnits(ctx context.Context, db *sql.DB, ids *idgen.Generator, tenantID int64, logger *slog.Logger) error {
	if db == nil || ids == nil {
		return nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("seed units: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	inserted := 0
	for _, unit := range defaultUnits {
		res, err := tx.ExecContext(ctx, `
			INSERT IGNORE INTO md_unit (id, tenant_id, name, decimals)
			VALUES (?, ?, ?, ?)`,
			ids.Next(), tenantID, unit.Name, unit.Decimals)
		if err != nil {
			return fmt.Errorf("seed unit %s: %w", unit.Name, err)
		}
		if n, _ := res.RowsAffected(); n > 0 {
			inserted++
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("seed units: commit: %w", err)
	}
	if logger != nil {
		logger.Info("seeded default units", slog.Int("inserted", inserted), slog.Int("total", len(defaultUnits)))
	}
	return nil
}
