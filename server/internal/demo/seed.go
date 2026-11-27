// Package demo seeds an idempotent demonstration data set for local smoke
// tests. It only creates missing rows and never overwrites user changes.
package demo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"

	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/idgen"
	"stockforge/server/internal/modules/finance"
	"stockforge/server/internal/modules/identity"
	"stockforge/server/internal/modules/masterdata"
)

// Demo credentials documented in server/README.md.
const (
	WarehouseLogin    = "wh"
	WarehousePassword = "Warehouse@12345"
)

// Run creates the demo master data and warehouse user.
func Run(ctx context.Context, db *sql.DB, ids *idgen.Generator, logger *slog.Logger) error {
	if db == nil || ids == nil {
		return fmt.Errorf("demo seed: database or id generator is nil")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("demo seed: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	unitIDs := map[string]int64{}
	for _, name := range []string{"个", "张", "片", "箱"} {
		id, err := ensureUnit(ctx, tx, ids, name, 0)
		if err != nil {
			return err
		}
		unitIDs[name] = id
	}

	categoryID, err := ensureCategory(ctx, tx, ids, "金属制品")
	if err != nil {
		return err
	}
	if _, err := ensureWarehouse(ctx, tx, ids, "MAIN", "主仓", "演示主仓", true); err != nil {
		return err
	}
	if _, err := ensurePartner(ctx, tx, ids, "SUP-001", "示例供应商"); err != nil {
		return err
	}
	if _, err := ensureAccount(ctx, tx, ids, "现金", finance.AccountCash, "0"); err != nil {
		return err
	}
	if _, err := ensureAccount(ctx, tx, ids, "银行账户", finance.AccountBank, "0"); err != nil {
		return err
	}

	products := []struct {
		code, name, productType, unit, spec string
		purchase, retail                    string
	}{
		{"FIN-BM-001", "金属书签", masterdata.ProductFinished, "片", "标准书签", "3.500000", "12.000000"},
		{"RAW-METAL-001", "金属片", masterdata.ProductRaw, "张", "金属原材料", "2.000000", "0"},
		{"RAW-BOX-001", "包装盒", masterdata.ProductRaw, "个", "包装材料", "0.800000", "0"},
		{"RAW-MANUAL-001", "说明书", masterdata.ProductRaw, "张", "印刷品", "0.100000", "0"},
	}
	for _, p := range products {
		if _, err := ensureProduct(ctx, tx, ids, p.code, p.name, p.productType, p.spec,
			unitIDs[p.unit], categoryID, p.purchase, p.retail); err != nil {
			return err
		}
	}

	if err := ensureWarehouseUser(ctx, tx, ids); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("demo seed: commit: %w", err)
	}
	if logger != nil {
		logger.Info("seeded demo master data",
			slog.String("warehouse_login", WarehouseLogin),
			slog.Int("products", len(products)))
	}
	return nil
}

func ensureUnit(ctx context.Context, tx *sql.Tx, ids *idgen.Generator, name string, decimals int) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `
		SELECT id FROM md_unit WHERE tenant_id = ? AND name = ? AND deleted_at IS NULL`,
		identity.TenantID, name).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("demo seed: find unit %s: %w", name, err)
	}
	id = ids.Next()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO md_unit (id, tenant_id, name, decimals) VALUES (?, ?, ?, ?)`,
		id, identity.TenantID, name, decimals); err != nil {
		return 0, fmt.Errorf("demo seed: unit %s: %w", name, err)
	}
	return id, nil
}

func ensureCategory(ctx context.Context, tx *sql.Tx, ids *idgen.Generator, name string) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `
		SELECT id FROM md_category WHERE tenant_id = ? AND name = ? AND parent_id IS NULL AND deleted_at IS NULL`,
		identity.TenantID, name).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("demo seed: find category %s: %w", name, err)
	}
	id = ids.Next()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO md_category (id, tenant_id, name, sort_no) VALUES (?, ?, ?, 10)`,
		id, identity.TenantID, name); err != nil {
		return 0, fmt.Errorf("demo seed: category %s: %w", name, err)
	}
	return id, nil
}

func ensureWarehouse(ctx context.Context, tx *sql.Tx, ids *idgen.Generator, code, name, address string, isDefault bool) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `
		SELECT id FROM md_warehouse WHERE tenant_id = ? AND code = ? AND deleted_at IS NULL`,
		identity.TenantID, code).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("demo seed: find warehouse %s: %w", code, err)
	}
	id = ids.Next()
	def := 0
	if isDefault {
		def = 1
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO md_warehouse (id, tenant_id, code, name, address, is_default, enabled)
		VALUES (?, ?, ?, ?, ?, ?, 1)`,
		id, identity.TenantID, code, name, address, def); err != nil {
		return 0, fmt.Errorf("demo seed: warehouse %s: %w", code, err)
	}
	return id, nil
}

func ensurePartner(ctx context.Context, tx *sql.Tx, ids *idgen.Generator, code, name string) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `
		SELECT id FROM md_partner WHERE tenant_id = ? AND code = ? AND deleted_at IS NULL`,
		identity.TenantID, code).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("demo seed: find partner %s: %w", code, err)
	}
	id = ids.Next()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO md_partner
		    (id, tenant_id, code, name, partner_type, enabled, contact, phone)
		VALUES (?, ?, ?, ?, 'SUPPLIER', 1, '张三', '13800000000')`,
		id, identity.TenantID, code, name); err != nil {
		return 0, fmt.Errorf("demo seed: partner %s: %w", code, err)
	}
	return id, nil
}

func ensureAccount(ctx context.Context, tx *sql.Tx, ids *idgen.Generator, name, accountType, initial string) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `
		SELECT id FROM fin_account
		WHERE tenant_id = ? AND name = ? AND deleted_at IS NULL`,
		identity.TenantID, name).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("demo seed: find account %s: %w", name, err)
	}
	amount, err := dec.Parse(initial)
	if err != nil {
		return 0, err
	}
	id = ids.Next()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO fin_account
		    (id, tenant_id, name, account_type, initial_amount, balance, enabled)
		VALUES (?, ?, ?, ?, ?, ?, 1)`,
		id, identity.TenantID, name, accountType,
		dec.FormatAmount(amount), dec.FormatAmount(amount)); err != nil {
		return 0, fmt.Errorf("demo seed: account %s: %w", name, err)
	}
	return id, nil
}

func ensureProduct(ctx context.Context, tx *sql.Tx, ids *idgen.Generator, code, name, productType, spec string, baseUnitID, categoryID int64, purchase, retail string) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `
		SELECT id FROM md_product WHERE tenant_id = ? AND code = ? AND deleted_at IS NULL`,
		identity.TenantID, code).Scan(&id)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("demo seed: find product %s: %w", code, err)
	}
	if errors.Is(err, sql.ErrNoRows) {
		id = ids.Next()
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO md_product
			    (id, tenant_id, code, name, category_id, product_type, base_unit_id,
			     spec, enabled)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1)`,
			id, identity.TenantID, code, name, categoryID, productType, baseUnitID, spec); err != nil {
			return 0, fmt.Errorf("demo seed: product %s: %w", code, err)
		}
	}

	var skuID int64
	err = tx.QueryRowContext(ctx, `
		SELECT id FROM md_product_sku
		WHERE tenant_id = ? AND product_id = ? AND is_default = 1 AND deleted_at IS NULL
		ORDER BY id LIMIT 1`, identity.TenantID, id).Scan(&skuID)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("demo seed: find default sku %s: %w", code, err)
	}
	price, err := dec.Parse(purchase)
	if err != nil {
		return 0, err
	}
	retailPrice, err := dec.ParseOrZero(retail)
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO md_product_sku
		    (id, tenant_id, product_id, unit_id, purchase_price, retail_price,
		     wholesale_price, min_price, is_default)
		VALUES (?, ?, ?, ?, ?, ?, 0, 0, 1)`,
		ids.Next(), identity.TenantID, id, baseUnitID,
		dec.FormatCost(price), dec.FormatCost(retailPrice)); err != nil {
		return 0, fmt.Errorf("demo seed: default sku %s: %w", code, err)
	}
	return id, nil
}

func ensureWarehouseUser(ctx context.Context, tx *sql.Tx, ids *idgen.Generator) error {
	var roleID int64
	if err := tx.QueryRowContext(ctx, `
		SELECT id FROM sys_role WHERE tenant_id = ? AND code = ? AND deleted_at IS NULL`,
		identity.TenantID, identity.WarehouseRoleCode).Scan(&roleID); err != nil {
		return fmt.Errorf("demo seed: warehouse role: %w", err)
	}

	var userID int64
	err := tx.QueryRowContext(ctx, `
		SELECT id FROM sys_user WHERE tenant_id = ? AND login_name = ? AND deleted_at IS NULL`,
		identity.TenantID, WarehouseLogin).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		hash, hashErr := authx.HashPassword(WarehousePassword)
		if hashErr != nil {
			return fmt.Errorf("demo seed: hash warehouse password: %w", hashErr)
		}
		userID = ids.Next()
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO sys_user
			    (id, tenant_id, login_name, password_hash, display_name, status, must_change_password)
			VALUES (?, ?, ?, ?, '仓库管理员', 1, 1)`,
			userID, identity.TenantID, WarehouseLogin, hash); err != nil {
			return fmt.Errorf("demo seed: warehouse user: %w", err)
		}
	} else if err != nil {
		return fmt.Errorf("demo seed: find warehouse user: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sys_user_role (user_id, role_id) VALUES (?, ?)
		ON DUPLICATE KEY UPDATE role_id = VALUES(role_id)`,
		userID, roleID); err != nil {
		return fmt.Errorf("demo seed: warehouse user role: %w", err)
	}
	return nil
}
