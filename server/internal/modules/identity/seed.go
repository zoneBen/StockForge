package identity

import (
	"context"
	"database/sql"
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
)

// Seed creates tenant 1, the permission catalog and an admin user when the
// user table is empty.
func Seed(ctx context.Context, db *sql.DB, ids *idgen.Generator, logger *slog.Logger) error {
	if db == nil {
		return fmt.Errorf("seed: database is nil")
	}
	if ids == nil {
		return fmt.Errorf("seed: id generator is nil")
	}

	var count int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sys_user`).Scan(&count); err != nil {
		return fmt.Errorf("seed: count users: %w", err)
	}
	if count > 0 {
		return nil
	}

	hash, err := authx.HashPassword(SeedAdminPassword)
	if err != nil {
		return fmt.Errorf("seed: hash admin password: %w", err)
	}

	roleID := ids.Next()
	userID := ids.Next()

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
		INSERT INTO sys_role (id, tenant_id, code, name, description, is_system)
		VALUES (?, ?, 'admin', '系统管理员', '内置管理员，拥有全部权限', 1)`,
		roleID, TenantID); err != nil {
		return fmt.Errorf("seed: admin role: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sys_user
		    (id, tenant_id, login_name, password_hash, display_name, status, must_change_password)
		VALUES (?, ?, ?, ?, '系统管理员', 1, 1)`,
		userID, TenantID, SeedAdminLogin, hash); err != nil {
		return fmt.Errorf("seed: admin user: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sys_user_role (user_id, role_id) VALUES (?, ?)`,
		userID, roleID); err != nil {
		return fmt.Errorf("seed: admin user role: %w", err)
	}

	for _, p := range catalog {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO sys_role_permission (role_id, permission) VALUES (?, ?)`,
			roleID, p.Code); err != nil {
			return fmt.Errorf("seed: role permission %s: %w", p.Code, err)
		}
	}

	scopeResources := []string{"inventory.stock", "inventory.ledger"}
	for _, dt := range meta.List() {
		scopeResources = append(scopeResources, meta.PolicyResource(dt))
	}
	for _, resource := range scopeResources {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO sys_role_data_scope (role_id, resource, scope_type, custom_ids)
			VALUES (?, ?, 'ALL', NULL)
			ON DUPLICATE KEY UPDATE scope_type = VALUES(scope_type)`,
			roleID, resource); err != nil {
			return fmt.Errorf("seed: data scope %s: %w", resource, err)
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

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("seed: commit: %w", err)
	}

	if logger != nil {
		logger.Info("seeded initial data",
			slog.Int64("tenant_id", TenantID),
			slog.String("admin_login", SeedAdminLogin),
			slog.Bool("must_change_password", true))
	}
	return nil
}
