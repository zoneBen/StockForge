package identity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"

	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/idgen"
	"stockforge/server/internal/meta"
)

// SeedAdminLogin and SeedAdminPassword are the documented development seed
// credentials. The seeded user must change the password on first login.
const (
	SeedAdminLogin    = "admin"
	SeedAdminPassword = "Admin@12345"

	// WarehouseRoleCode is the built-in read-mostly role for warehouse staff.
	WarehouseRoleCode = "warehouse"
)

// Seed idempotently ensures tenant 1, the permission catalog, the admin user,
// the built-in warehouse role, data scopes, field policies and version
// metadata. It is safe to run against an already-seeded database.
func Seed(ctx context.Context, db *sql.DB, ids *idgen.Generator, logger *slog.Logger) error {
	if db == nil {
		return fmt.Errorf("seed: database is nil")
	}
	if ids == nil {
		return fmt.Errorf("seed: id generator is nil")
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("seed: begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sys_tenant (id, name, status)
		VALUES (?, ?, 1)
		ON DUPLICATE KEY UPDATE name = VALUES(name)`,
		TenantID, "默认公司"); err != nil {
		return fmt.Errorf("seed: tenant: %w", err)
	}

	catalog := meta.Catalog()
	for _, p := range catalog {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO sys_permission (code, name, type, parent_code, route, sort_no, is_system)
			VALUES (?, ?, ?, ?, ?, ?, 1)
			ON DUPLICATE KEY UPDATE
			    name = VALUES(name), type = VALUES(type), parent_code = VALUES(parent_code),
			    route = VALUES(route), sort_no = VALUES(sort_no)`,
			p.Code, p.Name, p.Type, nullString(p.ParentCode), nullString(p.Route), p.SortNo,
		); err != nil {
			return fmt.Errorf("seed: permission %s: %w", p.Code, err)
		}
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sys_company_profile (tenant_id, name, short_name)
		VALUES (?, '默认公司', '默认公司')
		ON DUPLICATE KEY UPDATE name = VALUES(name)`,
		TenantID); err != nil {
		return fmt.Errorf("seed: company profile: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sys_config (tenant_id, config_key, config_value, description)
		VALUES (?, 'permission.version', JSON_OBJECT('version', ?), '权限版本')
		ON DUPLICATE KEY UPDATE config_value = VALUES(config_value)`,
		TenantID, meta.CatalogVersion); err != nil {
		return fmt.Errorf("seed: permission version: %w", err)
	}

	adminRoleID, err := ensureRole(ctx, tx, ids, "admin", "系统管理员", "内置管理员，拥有全部权限")
	if err != nil {
		return err
	}
	for _, p := range catalog {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO sys_role_permission (role_id, permission) VALUES (?, ?)
			ON DUPLICATE KEY UPDATE permission = VALUES(permission)`,
			adminRoleID, p.Code); err != nil {
			return fmt.Errorf("seed: admin role permission %s: %w", p.Code, err)
		}
	}

	adminUserID, err := ensureAdminUser(ctx, tx, ids)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sys_user_role (user_id, role_id) VALUES (?, ?)
		ON DUPLICATE KEY UPDATE role_id = VALUES(role_id)`,
		adminUserID, adminRoleID); err != nil {
		return fmt.Errorf("seed: admin user role: %w", err)
	}

	warehouseRoleID, err := ensureRole(ctx, tx, ids, WarehouseRoleCode, "仓库角色", "内置仓库角色，价格与成本字段屏蔽")
	if err != nil {
		return err
	}
	warehousePermissions := []string{
		"meta.document_type.view",
		"meta.enums.view",
		"masterdata.product.view",
		"masterdata.partner.view",
		"masterdata.warehouse.view",
		"masterdata.unit.view",
		"masterdata.category.view",
		"purchasing.purchase_receipt.view",
		"purchasing.purchase_receipt.create",
		"purchasing.purchase_receipt.edit",
		"purchasing.purchase_return.view",
		"sales.sales_order.view",
		"sales.sales_delivery.view",
		"sales.sales_delivery.create",
		"sales.sales_delivery.edit",
		"sales.sales_return.view",
		"sales.sales_return.create",
		"sales.sales_return.edit",
		// M4-A: no retail-clerk role is seeded yet, so the warehouse role is
		// the store-staff fallback. It may ring up and return retail sales but
		// cannot void them (void stays with a supervisor/admin).
		"sales.retail_sale.view",
		"sales.retail_sale.create",
		"sales.retail_sale.edit",
		"sales.retail_sale.approve",
		"sales.retail_return.view",
		"sales.retail_return.create",
		"sales.retail_return.edit",
		"sales.retail_return.approve",
		"inventory.stock.view",
		"inventory.ledger.view",
		"inventory.transfer.view",
		"inventory.transfer.create",
		"inventory.transfer.edit",
		"inventory.stocktake.view",
		"inventory.stocktake.create",
		"inventory.stocktake.edit",
		// M2-C: the warehouse role may print delivery/receipt documents with
		// prices masked, but cannot edit templates (docs/05 §6, docs/08 §8).
		"printing.template.view",
		"printing.print.execute",
		// M3: warehouse issues components and posts finished goods, but does
		// not edit BOMs or work-order plans (docs/06 §11).
		"manufacturing.bom.view",
		"manufacturing.work_order.view",
		"manufacturing.work_order.issue",
		"manufacturing.work_order.complete",
		// M4-B: the workbench shows stock alerts, work-order deadlines and
		// document queues. Money sections stay null without reporting.sales/
		// purchase/finance permissions.
		"reporting.dashboard.view",
		"reporting.stock.view",
	}
	for _, code := range warehousePermissions {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO sys_role_permission (role_id, permission) VALUES (?, ?)
			ON DUPLICATE KEY UPDATE permission = VALUES(permission)`,
			warehouseRoleID, code); err != nil {
			return fmt.Errorf("seed: warehouse role permission %s: %w", code, err)
		}
	}

	scopeResources := []string{
		"masterdata.product",
		"masterdata.partner",
		"masterdata.warehouse",
		"inventory.stock",
		"inventory.ledger",
		"manufacturing.bom",
		"manufacturing.work_order",
		"manufacturing.bom",
	}
	for _, dt := range meta.List() {
		scopeResources = append(scopeResources, meta.PolicyResource(dt))
	}
	for _, roleID := range []int64{adminRoleID, warehouseRoleID} {
		for _, resource := range scopeResources {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO sys_role_data_scope (role_id, resource, scope_type, custom_ids)
				VALUES (?, ?, 'ALL', NULL)
				ON DUPLICATE KEY UPDATE scope_type = VALUES(scope_type), custom_ids = NULL`,
				roleID, resource); err != nil {
				return fmt.Errorf("seed: data scope %s: %w", resource, err)
			}
		}
	}

	// Finance resources are admin-only: the built-in warehouse role must not
	// gain any finance read/write capability (docs/08 §7.6).
	for _, resource := range []string{"finance.payment", "finance.account", "finance.ar_ap"} {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO sys_role_data_scope (role_id, resource, scope_type, custom_ids)
			VALUES (?, ?, 'ALL', NULL)
			ON DUPLICATE KEY UPDATE scope_type = VALUES(scope_type), custom_ids = NULL`,
			adminRoleID, resource); err != nil {
			return fmt.Errorf("seed: finance data scope %s: %w", resource, err)
		}
	}

	if err := seedWarehouseFieldPolicies(ctx, tx, warehouseRoleID); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("seed: commit: %w", err)
	}

	if logger != nil {
		logger.Info("seeded identity, permissions and built-in roles",
			slog.Int64("tenant_id", TenantID),
			slog.String("admin_login", SeedAdminLogin),
			slog.String("warehouse_role", WarehouseRoleCode),
			slog.Bool("must_change_password", true))
	}
	return nil
}

func ensureRole(ctx context.Context, tx *sql.Tx, ids *idgen.Generator, code, name, description string) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `
		SELECT id FROM sys_role WHERE tenant_id = ? AND code = ?`,
		TenantID, code).Scan(&id)
	if err == nil {
		if _, err := tx.ExecContext(ctx, `
			UPDATE sys_role SET name = ?, description = ?, deleted_at = NULL WHERE id = ?`,
			name, description, id); err != nil {
			return 0, fmt.Errorf("seed: update role %s: %w", code, err)
		}
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("seed: find role %s: %w", code, err)
	}
	id = ids.Next()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sys_role (id, tenant_id, code, name, description, is_system)
		VALUES (?, ?, ?, ?, ?, 1)`, id, TenantID, code, name, description); err != nil {
		return 0, fmt.Errorf("seed: create role %s: %w", code, err)
	}
	return id, nil
}

func ensureAdminUser(ctx context.Context, tx *sql.Tx, ids *idgen.Generator) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `
		SELECT id FROM sys_user WHERE tenant_id = ? AND login_name = ? AND deleted_at IS NULL`,
		TenantID, SeedAdminLogin).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("seed: find admin user: %w", err)
	}
	hash, err := authx.HashPassword(SeedAdminPassword)
	if err != nil {
		return 0, fmt.Errorf("seed: hash admin password: %w", err)
	}
	id = ids.Next()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sys_user
		    (id, tenant_id, login_name, password_hash, display_name, status, must_change_password)
		VALUES (?, ?, ?, ?, '系统管理员', 1, 1)`,
		id, TenantID, SeedAdminLogin, hash); err != nil {
		return 0, fmt.Errorf("seed: admin user: %w", err)
	}
	return id, nil
}

func seedWarehouseFieldPolicies(ctx context.Context, tx *sql.Tx, roleID int64) error {
	fields := []string{
		"purchase_price", "retail_price", "wholesale_price", "min_price",
		"avg_cost", "stock_amount", "unit_cost", "unit_price", "amount",
		"total_amount", "discount_amount", "tax_amount", "debt_amount", "paid_amount",
		"material_cost", "operation_cost", "total_cost", "issued_amount", "cost", "cost_rate",
	}
	resources := []string{
		"masterdata.product",
		"inventory.stock",
		"inventory.ledger",
		"purchasing.purchase_receipt",
		"purchasing.purchase_return",
		"sales.sales_order",
		"sales.sales_delivery",
		"sales.sales_return",
		"inventory.transfer",
		"inventory.stocktake",
		"inventory.other_in",
		"inventory.other_out",
		"manufacturing.work_order",
		"manufacturing.bom",
		// Retail resources are intentionally absent: the warehouse role is the
		// store-staff fallback and must see retail prices to operate the
		// counter. Sale price masking can be configured per role later.
	}
	for _, resource := range resources {
		for _, field := range fields {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO sys_role_field_policy (role_id, resource, field_key, access)
				VALUES (?, ?, ?, 'MASKED')
				ON DUPLICATE KEY UPDATE access = VALUES(access)`,
				roleID, resource, field); err != nil {
				return fmt.Errorf("seed: field policy %s.%s: %w", resource, field, err)
			}
		}
	}
	for _, resource := range resources {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO sys_role_field_policy (role_id, resource, field_key, access)
			VALUES (?, ?, 'gross_profit', 'HIDDEN')
			ON DUPLICATE KEY UPDATE access = VALUES(access)`,
			roleID, resource); err != nil {
			return fmt.Errorf("seed: field policy %s.gross_profit: %w", resource, err)
		}
	}
	return nil
}
