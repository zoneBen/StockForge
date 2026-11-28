package identity

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/meta"
)

const (
	adminRoleCode = "admin"
	// minPasswordLength is applied to administrator-created/reset passwords.
	minPasswordLength = 8
)

var (
	roleCodePattern  = regexp.MustCompile(`^[a-z][a-z0-9_]{1,63}$`)
	loginNamePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{3,64}$`)
)

// ListRoleAdmin returns the role list.
func (s *Service) ListRoleAdmin(ctx context.Context, tenantID int64, q string) ([]RoleSummary, error) {
	out, err := s.store.ListRolesAdmin(ctx, tenantID, q)
	if err != nil {
		return nil, internal(err)
	}
	return out, nil
}

// GetRole returns the full role editor payload.
func (s *Service) GetRole(ctx context.Context, tenantID, roleID int64) (*RoleDetail, error) {
	out, err := s.store.GetRole(ctx, tenantID, roleID)
	if errors.Is(err, ErrNotFound) {
		return nil, apperr.NotFound("role not found")
	}
	if err != nil {
		return nil, internal(err)
	}
	return out, nil
}

// CreateRole creates a mutable role.
func (s *Service) CreateRole(ctx context.Context, tenantID int64, in RoleInput) (*RoleDetail, error) {
	in.Code = strings.TrimSpace(strings.ToLower(in.Code))
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	if !roleCodePattern.MatchString(in.Code) {
		return nil, apperr.Validation("role code must match [a-z][a-z0-9_]{1,63}")
	}
	if err := validateRoleName(in.Name, in.Description); err != nil {
		return nil, err
	}
	taken, err := s.store.RoleCodeTaken(ctx, tenantID, in.Code)
	if err != nil {
		return nil, internal(err)
	}
	if taken {
		return nil, apperr.Conflict("role code already exists")
	}
	id, err := s.store.CreateRole(ctx, tenantID, in)
	if errors.Is(err, ErrConflict) {
		return nil, apperr.Conflict("role code already exists")
	}
	if err != nil {
		return nil, internal(err)
	}
	return s.GetRole(ctx, tenantID, id)
}

// UpdateRole edits a mutable role's name/description.
func (s *Service) UpdateRole(ctx context.Context, tenantID, roleID int64, in RoleUpdateInput) (*RoleDetail, error) {
	if err := s.requireMutableRole(ctx, tenantID, roleID); err != nil {
		return nil, err
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	if err := validateRoleName(in.Name, in.Description); err != nil {
		return nil, err
	}
	if err := s.store.UpdateRole(ctx, tenantID, roleID, in); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("role not found")
		}
		return nil, internal(err)
	}
	return s.GetRole(ctx, tenantID, roleID)
}

// DeleteRole soft-deletes an unused, mutable role.
func (s *Service) DeleteRole(ctx context.Context, tenantID, roleID int64) error {
	if err := s.requireMutableRole(ctx, tenantID, roleID); err != nil {
		return err
	}
	users, err := s.store.RoleUserCount(ctx, roleID)
	if err != nil {
		return internal(err)
	}
	if users > 0 {
		return apperr.Conflict("role is assigned to users; unassign it first")
	}
	if err := s.store.SoftDeleteRole(ctx, tenantID, roleID); err != nil {
		return internal(err)
	}
	return nil
}

// SetRolePermissions replaces the role's permission codes.
func (s *Service) SetRolePermissions(ctx context.Context, tenantID, roleID int64, in RolePermissionsInput) (*RoleDetail, error) {
	if err := s.requireMutableRole(ctx, tenantID, roleID); err != nil {
		return nil, err
	}
	codes, err := validatePermissionCodes(in.Permissions)
	if err != nil {
		return nil, err
	}
	if err := s.store.ReplaceRolePermissions(ctx, tenantID, roleID, codes); err != nil {
		return nil, internal(err)
	}
	return s.GetRole(ctx, tenantID, roleID)
}

// SetRoleScopes replaces the role's data scopes.
func (s *Service) SetRoleScopes(ctx context.Context, tenantID, roleID int64, in RoleScopesInput) (*RoleDetail, error) {
	if err := s.requireMutableRole(ctx, tenantID, roleID); err != nil {
		return nil, err
	}
	scopes, err := validateRoleScopes(in.Scopes)
	if err != nil {
		return nil, err
	}
	if err := s.store.ReplaceRoleScopes(ctx, tenantID, roleID, scopes); err != nil {
		return nil, internal(err)
	}
	return s.GetRole(ctx, tenantID, roleID)
}

// SetRoleFieldPolicies replaces the role's field policies.
func (s *Service) SetRoleFieldPolicies(ctx context.Context, tenantID, roleID int64, in RolePoliciesInput) (*RoleDetail, error) {
	if err := s.requireMutableRole(ctx, tenantID, roleID); err != nil {
		return nil, err
	}
	policies, err := validateRolePolicies(in.Policies)
	if err != nil {
		return nil, err
	}
	if err := s.store.ReplaceRoleFieldPolicies(ctx, tenantID, roleID, policies); err != nil {
		return nil, internal(err)
	}
	return s.GetRole(ctx, tenantID, roleID)
}

// ListUsers returns a page of accounts with roles.
func (s *Service) ListUsers(ctx context.Context, tenantID int64, q string, limit, offset int) ([]UserAdmin, int64, error) {
	out, total, err := s.store.ListUsers(ctx, tenantID, q, limit, offset)
	if err != nil {
		return nil, 0, internal(err)
	}
	return out, total, nil
}

// CreateUser creates an account with roles and a forced password change.
func (s *Service) CreateUser(ctx context.Context, tenantID int64, in UserCreateInput) (*UserAdmin, error) {
	in.LoginName = strings.TrimSpace(in.LoginName)
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	if !loginNamePattern.MatchString(in.LoginName) {
		return nil, apperr.Validation("login name must be 3-64 letters, digits, dot, dash or underscore")
	}
	if in.DisplayName == "" || len(in.DisplayName) > 64 {
		return nil, apperr.Validation("display name is required (max 64)")
	}
	if len(in.Password) < minPasswordLength {
		return nil, apperr.Validation(fmt.Sprintf("password must be at least %d characters", minPasswordLength))
	}
	if in.Status == 0 {
		in.Status = 1
	}
	if in.Status != 1 && in.Status != 2 {
		return nil, apperr.Validation("status must be 1 (normal) or 2 (disabled)")
	}
	roleIDs, err := s.parseRoleIDs(ctx, tenantID, in.RoleIDs)
	if err != nil {
		return nil, err
	}
	hash, err := authx.HashPassword(in.Password)
	if err != nil {
		return nil, internal(err)
	}
	id, err := s.store.CreateUser(ctx, tenantID, in, hash, roleIDs)
	if errors.Is(err, ErrConflict) {
		return nil, apperr.Conflict("login name already exists")
	}
	if err != nil {
		return nil, internal(err)
	}
	users, _, err := s.store.ListUsers(ctx, tenantID, in.LoginName, 5, 0)
	if err == nil {
		for _, user := range users {
			if user.LoginName == in.LoginName {
				return &user, nil
			}
		}
	}
	return &UserAdmin{ID: formatID(id), LoginName: in.LoginName, DisplayName: in.DisplayName, Status: in.Status, MustChangePassword: true, Roles: []RoleRef{}}, nil
}

// UpdateUser edits display name/status.
func (s *Service) UpdateUser(ctx context.Context, tenantID, actorID, userID int64, in UserUpdateInput) error {
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	if in.DisplayName == "" || len(in.DisplayName) > 64 {
		return apperr.Validation("display name is required (max 64)")
	}
	if in.Status != 1 && in.Status != 2 {
		return apperr.Validation("status must be 1 (normal) or 2 (disabled)")
	}
	if userID == actorID && in.Status == 2 {
		return apperr.Validation("you cannot disable your own account")
	}
	if err := s.store.UpdateUserProfile(ctx, tenantID, userID, in); err != nil {
		if errors.Is(err, ErrNotFound) {
			return apperr.NotFound("user not found")
		}
		return internal(err)
	}
	return nil
}

// SetUserRoles replaces a user's role assignments.
func (s *Service) SetUserRoles(ctx context.Context, tenantID, actorID, userID int64, in UserRolesInput) error {
	roleIDs, err := s.parseRoleIDs(ctx, tenantID, in.RoleIDs)
	if err != nil {
		return err
	}
	if userID == actorID {
		adminIDs, err := s.store.RoleIDsByCode(ctx, tenantID, []string{adminRoleCode})
		if err != nil {
			return internal(err)
		}
		keepsAdmin := false
		for _, id := range roleIDs {
			if len(adminIDs) == 1 && id == adminIDs[0] {
				keepsAdmin = true
			}
		}
		if !keepsAdmin {
			hasAdmin, err := s.store.UserHasRoleCode(ctx, tenantID, userID, adminRoleCode)
			if err != nil {
				return internal(err)
			}
			if hasAdmin {
				return apperr.Validation("you cannot remove your own admin role")
			}
		}
	}
	if err := s.store.ReplaceUserRoles(ctx, tenantID, userID, roleIDs); err != nil {
		return internal(err)
	}
	return nil
}

// ResetUserPassword sets a temporary password and revokes active sessions.
func (s *Service) ResetUserPassword(ctx context.Context, tenantID, userID int64, in UserPasswordInput) error {
	if len(in.Password) < minPasswordLength {
		return apperr.Validation(fmt.Sprintf("password must be at least %d characters", minPasswordLength))
	}
	hash, err := authx.HashPassword(in.Password)
	if err != nil {
		return internal(err)
	}
	if err := s.store.SetUserPassword(ctx, tenantID, userID, hash); err != nil {
		if errors.Is(err, ErrNotFound) {
			return apperr.NotFound("user not found")
		}
		return internal(err)
	}
	return nil
}

func (s *Service) requireMutableRole(ctx context.Context, tenantID, roleID int64) error {
	system, err := s.store.RoleIsSystem(ctx, tenantID, roleID)
	if errors.Is(err, ErrNotFound) {
		return apperr.NotFound("role not found")
	}
	if err != nil {
		return internal(err)
	}
	if system {
		return apperr.Conflict("built-in roles are read-only; create a copy to adjust it")
	}
	return nil
}

func (s *Service) parseRoleIDs(ctx context.Context, tenantID int64, raw []string) ([]int64, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	ids := make([]int64, 0, len(raw))
	for _, value := range raw {
		id, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		if err != nil || id <= 0 {
			return nil, apperr.Validation("role id is invalid")
		}
		ids = append(ids, id)
	}
	ids = uniqueInt64(ids)
	if _, err := s.store.ValidateRoleIDs(ctx, tenantID, ids); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.Validation("one or more roles do not exist")
		}
		return nil, internal(err)
	}
	return ids, nil
}

func validateRoleName(name, description string) error {
	if name == "" || len(name) > 64 {
		return apperr.Validation("role name is required (max 64)")
	}
	if len(description) > 255 {
		return apperr.Validation("role description is too long (max 255)")
	}
	return nil
}

func validatePermissionCodes(raw []string) ([]string, error) {
	known := make(map[string]bool, len(meta.AllCodes()))
	for _, code := range meta.AllCodes() {
		known[code] = true
	}
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, value := range raw {
		code := strings.TrimSpace(value)
		if code == "" || seen[code] {
			continue
		}
		if !known[code] {
			return nil, apperr.Validation("unknown permission code: " + code)
		}
		seen[code] = true
		out = append(out, code)
	}
	sort.Strings(out)
	return out, nil
}

func validateRoleScopes(raw []RoleDataScope) ([]RoleDataScope, error) {
	seen := make(map[string]bool, len(raw))
	out := make([]RoleDataScope, 0, len(raw))
	for _, scope := range raw {
		scope.Resource = strings.TrimSpace(scope.Resource)
		scope.ScopeType = strings.ToUpper(strings.TrimSpace(scope.ScopeType))
		if scope.Resource == "" {
			return nil, apperr.Validation("data scope resource is required")
		}
		if _, ok := meta.AccessResourceByCode(scope.Resource); !ok {
			return nil, apperr.Validation("unknown data scope resource: " + scope.Resource)
		}
		if seen[scope.Resource] {
			return nil, apperr.Validation("duplicate data scope resource: " + scope.Resource)
		}
		seen[scope.Resource] = true
		switch scope.ScopeType {
		case "ALL":
			scope.WarehouseIDs, scope.PartnerIDs, scope.AccountIDs = nil, nil, nil
		case "CUSTOM":
			var err error
			if scope.WarehouseIDs, err = normalizeIDs(scope.WarehouseIDs); err != nil {
				return nil, apperr.Validation("warehouse_ids: " + err.Error())
			}
			if scope.PartnerIDs, err = normalizeIDs(scope.PartnerIDs); err != nil {
				return nil, apperr.Validation("partner_ids: " + err.Error())
			}
			if scope.AccountIDs, err = normalizeIDs(scope.AccountIDs); err != nil {
				return nil, apperr.Validation("account_ids: " + err.Error())
			}
			if len(scope.WarehouseIDs)+len(scope.PartnerIDs)+len(scope.AccountIDs) == 0 {
				return nil, apperr.Validation("custom scope requires at least one id")
			}
		default:
			return nil, apperr.Validation("scope_type must be ALL or CUSTOM")
		}
		out = append(out, scope)
	}
	return out, nil
}

func validateRolePolicies(raw []RoleFieldPolicy) ([]RoleFieldPolicy, error) {
	seen := make(map[string]bool, len(raw))
	out := make([]RoleFieldPolicy, 0, len(raw))
	for _, policy := range raw {
		policy.Resource = strings.TrimSpace(policy.Resource)
		policy.FieldKey = strings.TrimSpace(policy.FieldKey)
		policy.Access = strings.ToUpper(strings.TrimSpace(policy.Access))
		if _, ok := meta.AccessResourceByCode(policy.Resource); !ok {
			return nil, apperr.Validation("unknown field policy resource: " + policy.Resource)
		}
		if policy.FieldKey == "" || len(policy.FieldKey) > 64 {
			return nil, apperr.Validation("field_key is required (max 64)")
		}
		switch policy.Access {
		case "VISIBLE", "MASKED", "HIDDEN":
		default:
			return nil, apperr.Validation("access must be VISIBLE, MASKED or HIDDEN")
		}
		key := policy.Resource + "." + policy.FieldKey
		if seen[key] {
			return nil, apperr.Validation("duplicate field policy: " + key)
		}
		seen[key] = true
		out = append(out, policy)
	}
	return out, nil
}

func normalizeIDs(raw []string) ([]string, error) {
	out := make([]string, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, value := range raw {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		id, err := strconv.ParseInt(value, 10, 64)
		if err != nil || id <= 0 {
			return nil, fmt.Errorf("invalid id %q", value)
		}
		seen[value] = true
		out = append(out, value)
	}
	return out, nil
}

func uniqueInt64(in []int64) []int64 {
	seen := make(map[int64]bool, len(in))
	out := make([]int64, 0, len(in))
	for _, id := range in {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
