package identity

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/idgen"
)

// ErrNotFound is returned when a user or token row does not exist.
var ErrNotFound = errors.New("identity: not found")

// Store is the identity repository (handwritten SQL for M0).
type Store struct {
	db  *sql.DB
	ids *idgen.Generator
	now clock.Clock
}

// NewStore builds a store.
func NewStore(db *sql.DB, ids *idgen.Generator, now clock.Clock) *Store {
	if now == nil {
		now = clock.System{}
	}
	return &Store{db: db, ids: ids, now: now}
}

func (s *Store) userRow(ctx context.Context, query string, args ...any) (*User, error) {
	var (
		u          User
		lastLogin  sql.NullTime
		mustChange int
	)
	err := s.db.QueryRowContext(ctx, query, args...).Scan(
		&u.ID, &u.TenantID, &u.LoginName, &u.PasswordHash, &u.DisplayName,
		&u.Status, &mustChange, &lastLogin,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("query user: %w", err)
	}
	u.MustChangePassword = mustChange == 1
	if lastLogin.Valid {
		t := lastLogin.Time.UTC()
		u.LastLoginAt = &t
	}
	return &u, nil
}

// FindUserByLogin loads a user by tenant + login name (including disabled
// users so the service can return the right message).
func (s *Store) FindUserByLogin(ctx context.Context, tenantID int64, loginName string) (*User, error) {
	return s.userRow(ctx, `
		SELECT id, tenant_id, login_name, password_hash, display_name,
		       status, must_change_password, last_login_at
		FROM sys_user
		WHERE tenant_id = ? AND login_name = ? AND deleted_at IS NULL
		LIMIT 1`, tenantID, loginName)
}

// FindUserByID loads a user by id.
func (s *Store) FindUserByID(ctx context.Context, tenantID, userID int64) (*User, error) {
	return s.userRow(ctx, `
		SELECT id, tenant_id, login_name, password_hash, display_name,
		       status, must_change_password, last_login_at
		FROM sys_user
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL
		LIMIT 1`, tenantID, userID)
}

// ActiveUser reports whether userID is an enabled, non-deleted user in the
// tenant. It is the validation port used by document people fields.
func (s *Store) ActiveUser(ctx context.Context, tenantID, userID int64) (bool, error) {
	var count int
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM sys_user
		WHERE tenant_id = ? AND id = ? AND status = 1 AND deleted_at IS NULL`,
		tenantID, userID).Scan(&count); err != nil {
		return false, fmt.Errorf("check active user: %w", err)
	}
	return count > 0, nil
}

// ListUserOptions returns enabled users ordered by display name. q filters on
// display_name. Only the display reference is selected.
func (s *Store) ListUserOptions(ctx context.Context, tenantID int64, q string, limit, offset int) ([]UserOptionDTO, int64, error) {
	where := []string{"tenant_id = ?", "deleted_at IS NULL", "status = 1"}
	args := []any{tenantID}
	if strings.TrimSpace(q) != "" {
		where = append(where, "display_name LIKE ?")
		args = append(args, "%"+strings.TrimSpace(q)+"%")
	}
	whereSQL := " WHERE " + strings.Join(where, " AND ")

	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sys_user`+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count user options: %w", err)
	}
	queryArgs := append(append([]any{}, args...), limit, offset)
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, display_name FROM sys_user`+whereSQL+`
		ORDER BY display_name, id
		LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list user options: %w", err)
	}
	defer rows.Close()
	out := make([]UserOptionDTO, 0, limit)
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, 0, fmt.Errorf("scan user option: %w", err)
		}
		out = append(out, UserOptionDTO{ID: strconv.FormatInt(id, 10), DisplayName: name})
	}
	return out, total, rows.Err()
}

// UpdateLastLogin records a successful login (best effort).
func (s *Store) UpdateLastLogin(ctx context.Context, tenantID, userID int64) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE sys_user SET last_login_at = ? WHERE tenant_id = ? AND id = ?`,
		s.now.Now(), tenantID, userID)
	if err != nil {
		return fmt.Errorf("update last_login_at: %w", err)
	}
	return nil
}

// InsertRefreshToken stores a hashed refresh token.
func (s *Store) InsertRefreshToken(ctx context.Context, rec RefreshTokenRecord) error {
	if rec.ID == 0 {
		rec.ID = s.ids.Next()
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sys_refresh_token
		    (id, tenant_id, user_id, token_hash, device_id, device_name, ip, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		rec.ID, rec.TenantID, rec.UserID, rec.TokenHash,
		nullString(rec.DeviceID), nullString(rec.DeviceName), nullString(rec.IP), rec.ExpiresAt,
	)
	if err != nil {
		return fmt.Errorf("insert refresh token: %w", err)
	}
	return nil
}

// FindRefreshToken looks up a token by SHA-256 hash.
func (s *Store) FindRefreshToken(ctx context.Context, tokenHash string) (*RefreshTokenRecord, error) {
	var (
		rec     RefreshTokenRecord
		revoked sql.NullTime
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT id, tenant_id, user_id, token_hash,
		       COALESCE(device_id, ''), COALESCE(device_name, ''), COALESCE(ip, ''),
		       expires_at, revoked_at
		FROM sys_refresh_token
		WHERE token_hash = ?
		LIMIT 1`, tokenHash).Scan(
		&rec.ID, &rec.TenantID, &rec.UserID, &rec.TokenHash,
		&rec.DeviceID, &rec.DeviceName, &rec.IP, &rec.ExpiresAt, &revoked,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("find refresh token: %w", err)
	}
	if revoked.Valid {
		t := revoked.Time.UTC()
		rec.RevokedAt = &t
	}
	return &rec, nil
}

// RotateRefresh atomically revokes oldID and inserts the new token.
func (s *Store) RotateRefresh(ctx context.Context, oldID int64, newRec RefreshTokenRecord) error {
	if newRec.ID == 0 {
		newRec.ID = s.ids.Next()
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin refresh rotation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx,
		`UPDATE sys_refresh_token SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`,
		s.now.Now(), oldID)
	if err != nil {
		return fmt.Errorf("revoke old refresh token: %w", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sys_refresh_token
		    (id, tenant_id, user_id, token_hash, device_id, device_name, ip, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		newRec.ID, newRec.TenantID, newRec.UserID, newRec.TokenHash,
		nullString(newRec.DeviceID), nullString(newRec.DeviceName), nullString(newRec.IP), newRec.ExpiresAt,
	); err != nil {
		return fmt.Errorf("insert rotated refresh token: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit refresh rotation: %w", err)
	}
	return nil
}

// RevokeRefreshToken marks a token revoked (idempotent).
func (s *Store) RevokeRefreshToken(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE sys_refresh_token SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`,
		s.now.Now(), id)
	if err != nil {
		return fmt.Errorf("revoke refresh token: %w", err)
	}
	return nil
}

// ListRoles returns the role codes for a user.
func (s *Store) ListRoles(ctx context.Context, tenantID, userID int64) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT r.code
		FROM sys_user_role ur
		JOIN sys_role r ON r.id = ur.role_id AND r.tenant_id = ? AND r.deleted_at IS NULL
		WHERE ur.user_id = ?
		ORDER BY r.code`, tenantID, userID)
	if err != nil {
		return nil, fmt.Errorf("list roles: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return nil, fmt.Errorf("scan role: %w", err)
		}
		out = append(out, code)
	}
	return out, rows.Err()
}

// ListPermissions returns the effective permission codes (role union plus
// ALLOW overrides minus DENY overrides).
func (s *Store) ListPermissions(ctx context.Context, tenantID, userID int64) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT rp.permission
		FROM sys_user_role ur
		JOIN sys_role r ON r.id = ur.role_id AND r.tenant_id = ? AND r.deleted_at IS NULL
		JOIN sys_role_permission rp ON rp.role_id = ur.role_id
		WHERE ur.user_id = ?`, tenantID, userID)
	if err != nil {
		return nil, fmt.Errorf("list permissions: %w", err)
	}
	perms := map[string]struct{}{}
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan permission: %w", err)
		}
		perms[code] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	overrides, err := s.db.QueryContext(ctx, `
		SELECT permission, effect FROM sys_user_permission_override WHERE user_id = ?`, userID)
	if err != nil {
		return nil, fmt.Errorf("list permission overrides: %w", err)
	}
	defer overrides.Close()
	for overrides.Next() {
		var code, effect string
		if err := overrides.Scan(&code, &effect); err != nil {
			return nil, fmt.Errorf("scan permission override: %w", err)
		}
		switch effect {
		case "DENY":
			delete(perms, code)
		case "ALLOW":
			perms[code] = struct{}{}
		}
	}
	if err := overrides.Err(); err != nil {
		return nil, err
	}

	out := make([]string, 0, len(perms))
	for code := range perms {
		out = append(out, code)
	}
	sort.Strings(out)
	return out, nil
}

// ListFieldPolicies returns merged field policies per resource.
func (s *Store) ListFieldPolicies(ctx context.Context, tenantID, userID int64) (map[string]map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT rfp.resource, rfp.field_key, rfp.access
		FROM sys_user_role ur
		JOIN sys_role r ON r.id = ur.role_id AND r.tenant_id = ? AND r.deleted_at IS NULL
		JOIN sys_role_field_policy rfp ON rfp.role_id = ur.role_id
		WHERE ur.user_id = ?`, tenantID, userID)
	if err != nil {
		return nil, fmt.Errorf("list field policies: %w", err)
	}
	defer rows.Close()

	out := map[string]map[string]string{}
	for rows.Next() {
		var resource, field, access string
		if err := rows.Scan(&resource, &field, &access); err != nil {
			return nil, fmt.Errorf("scan field policy: %w", err)
		}
		if out[resource] == nil {
			out[resource] = map[string]string{}
		}
		if stronger(access, out[resource][field]) {
			out[resource][field] = access
		}
	}
	return out, rows.Err()
}

// ListDataScopes returns merged data scopes per resource.
func (s *Store) ListDataScopes(ctx context.Context, tenantID, userID int64) (map[string]authx.DataScope, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT rds.resource, rds.scope_type, rds.custom_ids
		FROM sys_user_role ur
		JOIN sys_role r ON r.id = ur.role_id AND r.tenant_id = ? AND r.deleted_at IS NULL
		JOIN sys_role_data_scope rds ON rds.role_id = ur.role_id
		WHERE ur.user_id = ?`, tenantID, userID)
	if err != nil {
		return nil, fmt.Errorf("list data scopes: %w", err)
	}
	defer rows.Close()

	out := map[string]authx.DataScope{}
	for rows.Next() {
		var (
			resource, scopeType string
			custom              []byte
		)
		if err := rows.Scan(&resource, &scopeType, &custom); err != nil {
			return nil, fmt.Errorf("scan data scope: %w", err)
		}
		scope := authx.DataScope{Type: scopeType}
		applyCustomIDs(&scope, custom)
		if existing, ok := out[resource]; !ok || scopeType == "ALL" || existing.Type != "ALL" {
			out[resource] = scope
		}
	}
	return out, rows.Err()
}

func applyCustomIDs(scope *authx.DataScope, raw []byte) {
	if len(raw) == 0 {
		return
	}
	var obj struct {
		WarehouseIDs  []any `json:"warehouse_ids"`
		PartnerIDs    []any `json:"partner_ids"`
		AccountIDs    []any `json:"account_ids"`
		DepartmentIDs []any `json:"department_ids"`
		UserID        any   `json:"user_id"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil {
		scope.WarehouseIDs = idsToStrings(obj.WarehouseIDs)
		scope.PartnerIDs = idsToStrings(obj.PartnerIDs)
		scope.AccountIDs = idsToStrings(obj.AccountIDs)
		scope.DepartmentIDs = idsToStrings(obj.DepartmentIDs)
		if obj.UserID != nil {
			scope.UserID = anyToString(obj.UserID)
		}
		return
	}
	// Fall back to a bare array interpreted as warehouse ids.
	var arr []any
	if err := json.Unmarshal(raw, &arr); err == nil {
		scope.WarehouseIDs = idsToStrings(arr)
	}
}

func idsToStrings(in []any) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, v := range in {
		out = append(out, anyToString(v))
	}
	return out
}

func anyToString(v any) string {
	switch n := v.(type) {
	case string:
		return n
	case float64:
		return fmt.Sprintf("%.0f", n)
	case json.Number:
		return n.String()
	default:
		return fmt.Sprint(v)
	}
}

// stronger reports whether candidate should replace current.
func stronger(candidate, current string) bool {
	return policyRank(candidate) >= policyRank(current)
}

func policyRank(access string) int {
	switch access {
	case "HIDDEN":
		return 4
	case "MASKED":
		return 3
	case "READONLY":
		return 2
	case "VISIBLE":
		return 1
	default:
		return 0
	}
}

func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// NextID exposes id generation for seed and future modules.
func (s *Store) NextID() int64 { return s.ids.Next() }

// Now exposes the store clock.
func (s *Store) Now() time.Time { return s.now.Now() }
