package identity

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// ErrConflict marks unique-key or in-use conflicts.
var ErrConflict = errors.New("identity: conflict")

const roleBaseSelect = `
	SELECT r.id, r.code, r.name, COALESCE(r.description, ''), r.is_system,
	       (SELECT COUNT(*) FROM sys_role_permission p WHERE p.role_id = r.id),
	       (SELECT COUNT(*) FROM sys_role_data_scope d WHERE d.role_id = r.id),
	       (SELECT COUNT(*) FROM sys_role_field_policy f WHERE f.role_id = r.id),
	       (SELECT COUNT(*) FROM sys_user_role u WHERE u.role_id = r.id)
	FROM sys_role r`

// ListRolesAdmin returns roles with usage counters.
func (s *Store) ListRolesAdmin(ctx context.Context, tenantID int64, q string) ([]RoleSummary, error) {
	where := []string{"r.tenant_id = ?", "r.deleted_at IS NULL"}
	args := []any{tenantID}
	if q = strings.TrimSpace(q); q != "" {
		like := "%" + q + "%"
		where = append(where, "(r.code LIKE ? OR r.name LIKE ?)")
		args = append(args, like, like)
	}
	rows, err := s.db.QueryContext(ctx, roleBaseSelect+` WHERE `+strings.Join(where, " AND ")+`
		ORDER BY r.is_system DESC, r.code`, args...)
	if err != nil {
		return nil, fmt.Errorf("list roles: %w", err)
	}
	defer rows.Close()
	out := make([]RoleSummary, 0, 8)
	for rows.Next() {
		item, err := scanRole(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// GetRole loads one role with permissions, scopes and field policies.
func (s *Store) GetRole(ctx context.Context, tenantID, roleID int64) (*RoleDetail, error) {
	row := s.db.QueryRowContext(ctx, roleBaseSelect+`
		WHERE r.tenant_id = ? AND r.id = ? AND r.deleted_at IS NULL`, tenantID, roleID)
	summary, err := scanRole(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	detail := &RoleDetail{RoleSummary: summary, Permissions: []string{}, DataScopes: []RoleDataScope{}, FieldPolicies: []RoleFieldPolicy{}}

	rows, err := s.db.QueryContext(ctx, `SELECT permission FROM sys_role_permission WHERE role_id = ? ORDER BY permission`, roleID)
	if err != nil {
		return nil, fmt.Errorf("role permissions: %w", err)
	}
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			rows.Close()
			return nil, err
		}
		detail.Permissions = append(detail.Permissions, code)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = s.db.QueryContext(ctx, `SELECT resource, scope_type, custom_ids FROM sys_role_data_scope WHERE role_id = ? ORDER BY resource`, roleID)
	if err != nil {
		return nil, fmt.Errorf("role scopes: %w", err)
	}
	for rows.Next() {
		var (
			resource, scopeType string
			raw                 []byte
		)
		if err := rows.Scan(&resource, &scopeType, &raw); err != nil {
			rows.Close()
			return nil, err
		}
		scope := authScopeRecord(resource, scopeType, raw)
		detail.DataScopes = append(detail.DataScopes, scope)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = s.db.QueryContext(ctx, `SELECT resource, field_key, access FROM sys_role_field_policy WHERE role_id = ? ORDER BY resource, field_key`, roleID)
	if err != nil {
		return nil, fmt.Errorf("role field policies: %w", err)
	}
	for rows.Next() {
		var item RoleFieldPolicy
		if err := rows.Scan(&item.Resource, &item.FieldKey, &item.Access); err != nil {
			rows.Close()
			return nil, err
		}
		detail.FieldPolicies = append(detail.FieldPolicies, item)
	}
	rows.Close()
	return detail, rows.Err()
}

func authScopeRecord(resource, scopeType string, raw []byte) RoleDataScope {
	out := RoleDataScope{Resource: resource, ScopeType: scopeType, WarehouseIDs: []string{}, PartnerIDs: []string{}, AccountIDs: []string{}}
	var obj struct {
		WarehouseIDs []any `json:"warehouse_ids"`
		PartnerIDs   []any `json:"partner_ids"`
		AccountIDs   []any `json:"account_ids"`
	}
	if len(raw) > 0 && json.Unmarshal(raw, &obj) == nil {
		out.WarehouseIDs = idsToStrings(obj.WarehouseIDs)
		out.PartnerIDs = idsToStrings(obj.PartnerIDs)
		out.AccountIDs = idsToStrings(obj.AccountIDs)
	}
	return out
}

// CreateRole inserts a mutable, non-system role.
func (s *Store) CreateRole(ctx context.Context, tenantID int64, in RoleInput) (int64, error) {
	id := s.ids.Next()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sys_role (id, tenant_id, code, name, description, is_system)
		VALUES (?, ?, ?, ?, ?, 0)`, id, tenantID, in.Code, in.Name, nullString(in.Description))
	if err != nil {
		if isDuplicate(err) {
			return 0, ErrConflict
		}
		return 0, fmt.Errorf("create role: %w", err)
	}
	return id, nil
}

// RoleCodeTaken reports whether a non-deleted role uses code.
func (s *Store) RoleCodeTaken(ctx context.Context, tenantID int64, code string) (bool, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sys_role WHERE tenant_id = ? AND code = ? AND deleted_at IS NULL`, tenantID, code).Scan(&n); err != nil {
		return false, err
	}
	return n > 0, nil
}

// UpdateRole edits name/description of a mutable role.
func (s *Store) UpdateRole(ctx context.Context, tenantID, roleID int64, in RoleUpdateInput) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE sys_role SET name = ?, description = ? WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`,
		in.Name, nullString(in.Description), tenantID, roleID)
	if err != nil {
		return fmt.Errorf("update role: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// SoftDeleteRole hides a role; system roles are rejected by the service.
func (s *Store) SoftDeleteRole(ctx context.Context, tenantID, roleID int64) error {
	res, err := s.db.ExecContext(ctx, `UPDATE sys_role SET deleted_at = ? WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, s.now.Now(), tenantID, roleID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ReplaceRolePermissions rewrites the role's permission set atomically.
func (s *Store) ReplaceRolePermissions(ctx context.Context, tenantID, roleID int64, codes []string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM sys_role_permission WHERE role_id = ?`, roleID); err != nil {
		return err
	}
	for _, code := range codes {
		if _, err := tx.ExecContext(ctx, `INSERT INTO sys_role_permission (role_id, permission) VALUES (?, ?)`, roleID, code); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ReplaceRoleScopes rewrites the role's data scopes atomically.
func (s *Store) ReplaceRoleScopes(ctx context.Context, tenantID, roleID int64, scopes []RoleDataScope) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM sys_role_data_scope WHERE role_id = ?`, roleID); err != nil {
		return err
	}
	for _, scope := range scopes {
		var raw []byte
		if scope.ScopeType == "CUSTOM" {
			raw, err = json.Marshal(map[string]any{
				"warehouse_ids": scope.WarehouseIDs,
				"partner_ids":   scope.PartnerIDs,
				"account_ids":   scope.AccountIDs,
			})
			if err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO sys_role_data_scope (role_id, resource, scope_type, custom_ids)
			VALUES (?, ?, ?, ?)`, roleID, scope.Resource, scope.ScopeType, nullableBytes(raw)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ReplaceRoleFieldPolicies rewrites the role's field policies atomically.
func (s *Store) ReplaceRoleFieldPolicies(ctx context.Context, tenantID, roleID int64, policies []RoleFieldPolicy) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM sys_role_field_policy WHERE role_id = ?`, roleID); err != nil {
		return err
	}
	for _, policy := range policies {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO sys_role_field_policy (role_id, resource, field_key, access)
			VALUES (?, ?, ?, ?)`, roleID, policy.Resource, policy.FieldKey, policy.Access); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// RoleUserCount counts users currently assigned to a role.
func (s *Store) RoleUserCount(ctx context.Context, roleID int64) (int64, error) {
	var n int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sys_user_role WHERE role_id = ?`, roleID).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

// RoleIsSystem reports whether a role is built-in and therefore read-only.
func (s *Store) RoleIsSystem(ctx context.Context, tenantID, roleID int64) (bool, error) {
	var system int
	err := s.db.QueryRowContext(ctx, `SELECT is_system FROM sys_role WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, tenantID, roleID).Scan(&system)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	return system == 1, err
}

// ListUsers returns a page of users with their roles.
func (s *Store) ListUsers(ctx context.Context, tenantID int64, q string, limit, offset int) ([]UserAdmin, int64, error) {
	where := []string{"tenant_id = ?", "deleted_at IS NULL"}
	args := []any{tenantID}
	if q = strings.TrimSpace(q); q != "" {
		like := "%" + q + "%"
		where = append(where, "(login_name LIKE ? OR display_name LIKE ?)")
		args = append(args, like, like)
	}
	whereSQL := " WHERE " + strings.Join(where, " AND ")
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sys_user`+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	queryArgs := append(append([]any{}, args...), limit, offset)
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, login_name, display_name, status, must_change_password, last_login_at, created_at
		FROM sys_user`+whereSQL+` ORDER BY login_name LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	users := make([]UserAdmin, 0, limit)
	ids := make([]int64, 0, limit)
	for rows.Next() {
		var (
			u         userRecord
			must      int
			lastLogin sql.NullTime
		)
		if err := rows.Scan(&u.ID, &u.LoginName, &u.DisplayName, &u.Status, &must, &lastLogin, &u.CreatedAt); err != nil {
			return nil, 0, err
		}
		u.MustChangePassword = must == 1
		if lastLogin.Valid {
			t := lastLogin.Time.UTC()
			u.LastLoginAt = &t
		}
		users = append(users, userToAdmin(u))
		ids = append(ids, u.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	roles, err := s.rolesForUsers(ctx, tenantID, ids)
	if err != nil {
		return nil, 0, err
	}
	for i := range users {
		if list, ok := roles[users[i].ID]; ok {
			users[i].Roles = list
		}
	}
	return users, total, nil
}

func userToAdmin(u userRecord) UserAdmin {
	out := UserAdmin{
		ID:                 formatID(u.ID),
		LoginName:          u.LoginName,
		DisplayName:        u.DisplayName,
		Status:             u.Status,
		MustChangePassword: u.MustChangePassword,
		Roles:              []RoleRef{},
		CreatedAt:          u.CreatedAt.UTC().Format(time.RFC3339),
	}
	if u.LastLoginAt != nil {
		s := u.LastLoginAt.UTC().Format(time.RFC3339)
		out.LastLoginAt = &s
	}
	return out
}

func (s *Store) rolesForUsers(ctx context.Context, tenantID int64, userIDs []int64) (map[string][]RoleRef, error) {
	out := make(map[string][]RoleRef, len(userIDs))
	if len(userIDs) == 0 {
		return out, nil
	}
	placeholders := strings.TrimRight(strings.Repeat("?,", len(userIDs)), ",")
	args := []any{tenantID}
	for _, id := range userIDs {
		args = append(args, id)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT ur.user_id, r.id, r.code, r.name
		FROM sys_user_role ur
		JOIN sys_role r ON r.id = ur.role_id AND r.tenant_id = ? AND r.deleted_at IS NULL
		WHERE ur.user_id IN (`+placeholders+`)
		ORDER BY r.code`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			userID int64
			ref    RoleRef
			id     int64
		)
		if err := rows.Scan(&userID, &id, &ref.Code, &ref.Name); err != nil {
			return nil, err
		}
		ref.ID = formatID(id)
		key := formatID(userID)
		out[key] = append(out[key], ref)
	}
	return out, rows.Err()
}

// FindUserByLoginName returns ErrNotFound for a missing user.
func (s *Store) FindUserByLoginName(ctx context.Context, tenantID int64, login string) (int64, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, `SELECT id FROM sys_user WHERE tenant_id = ? AND login_name = ? AND deleted_at IS NULL`, tenantID, login).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	return id, err
}

// CreateUser inserts a user with hashed password and roles.
func (s *Store) CreateUser(ctx context.Context, tenantID int64, in UserCreateInput, hash string, roleIDs []int64) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	id := s.ids.Next()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sys_user (id, tenant_id, login_name, password_hash, display_name, status, must_change_password)
		VALUES (?, ?, ?, ?, ?, ?, 1)`, id, tenantID, in.LoginName, hash, in.DisplayName, in.Status); err != nil {
		if isDuplicate(err) {
			return 0, ErrConflict
		}
		return 0, err
	}
	for _, roleID := range roleIDs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO sys_user_role (user_id, role_id) VALUES (?, ?)`, id, roleID); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}

// UpdateUserProfile edits display name and status.
func (s *Store) UpdateUserProfile(ctx context.Context, tenantID, userID int64, in UserUpdateInput) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE sys_user SET display_name = ?, status = ? WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`,
		in.DisplayName, in.Status, tenantID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ReplaceUserRoles rewrites a user's role assignments.
func (s *Store) ReplaceUserRoles(ctx context.Context, tenantID, userID int64, roleIDs []int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM sys_user_role WHERE user_id = ?`, userID); err != nil {
		return err
	}
	for _, roleID := range roleIDs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO sys_user_role (user_id, role_id) VALUES (?, ?)`, userID, roleID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SetUserPassword resets the password, forces a change and revokes sessions.
func (s *Store) SetUserPassword(ctx context.Context, tenantID, userID int64, hash string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `
		UPDATE sys_user SET password_hash = ?, must_change_password = 1
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, hash, tenantID, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE sys_refresh_token SET revoked_at = ? WHERE tenant_id = ? AND user_id = ? AND revoked_at IS NULL`,
		s.now.Now(), tenantID, userID); err != nil {
		return err
	}
	return tx.Commit()
}

// RoleIDsByCode returns the ids of non-deleted roles with the given codes.
func (s *Store) RoleIDsByCode(ctx context.Context, tenantID int64, codes []string) ([]int64, error) {
	if len(codes) == 0 {
		return nil, nil
	}
	out := make([]int64, 0, len(codes))
	for _, code := range codes {
		var id int64
		err := s.db.QueryRowContext(ctx, `SELECT id FROM sys_role WHERE tenant_id = ? AND code = ? AND deleted_at IS NULL`, tenantID, code).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, nil
}

// ValidateRoleIDs returns the subset that exists for the tenant.
func (s *Store) ValidateRoleIDs(ctx context.Context, tenantID int64, roleIDs []int64) ([]int64, error) {
	if len(roleIDs) == 0 {
		return nil, nil
	}
	placeholders := strings.TrimRight(strings.Repeat("?,", len(roleIDs)), ",")
	args := []any{tenantID}
	for _, id := range roleIDs {
		args = append(args, id)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM sys_role WHERE tenant_id = ? AND deleted_at IS NULL AND id IN (`+placeholders+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := make(map[int64]bool, len(roleIDs))
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		found[id] = true
	}
	out := make([]int64, 0, len(found))
	for _, id := range roleIDs {
		if found[id] {
			out = append(out, id)
		}
	}
	if len(out) != len(roleIDs) {
		return nil, ErrNotFound
	}
	return out, rows.Err()
}

// UserHasRoleCode reports whether the user currently has the role code.
func (s *Store) UserHasRoleCode(ctx context.Context, tenantID, userID int64, code string) (bool, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM sys_user_role ur
		JOIN sys_role r ON r.id = ur.role_id AND r.tenant_id = ? AND r.deleted_at IS NULL
		WHERE ur.user_id = ? AND r.code = ?`, tenantID, userID, code).Scan(&n)
	return n > 0, err
}

func scanRole(scanner interface{ Scan(dest ...any) error }) (RoleSummary, error) {
	var (
		item     RoleSummary
		id       int64
		isSystem int
	)
	if err := scanner.Scan(&id, &item.Code, &item.Name, &item.Description, &isSystem,
		&item.PermissionCount, &item.DataScopeCount, &item.FieldPolicyCount, &item.UserCount); err != nil {
		return RoleSummary{}, err
	}
	item.ID = formatID(id)
	item.IsSystem = isSystem == 1
	return item, nil
}

func nullableBytes(raw []byte) any {
	if len(raw) == 0 {
		return nil
	}
	return raw
}

func formatID(id int64) string { return strconv.FormatInt(id, 10) }

func isDuplicate(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "duplicate entry")
}
