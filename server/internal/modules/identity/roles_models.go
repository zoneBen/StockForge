package identity

import "time"

// RoleSummary is the list row of the role administration screen.
type RoleSummary struct {
	ID               string `json:"id"`
	Code             string `json:"code"`
	Name             string `json:"name"`
	Description      string `json:"description"`
	IsSystem         bool   `json:"is_system"`
	PermissionCount  int64  `json:"permission_count"`
	DataScopeCount   int64  `json:"data_scope_count"`
	FieldPolicyCount int64  `json:"field_policy_count"`
	UserCount        int64  `json:"user_count"`
}

// RoleDataScope is one resource's data-scope setting.
type RoleDataScope struct {
	Resource     string   `json:"resource"`
	ScopeType    string   `json:"scope_type"`
	WarehouseIDs []string `json:"warehouse_ids"`
	PartnerIDs   []string `json:"partner_ids"`
	AccountIDs   []string `json:"account_ids"`
}

// RoleFieldPolicy is one resource.field access rule.
type RoleFieldPolicy struct {
	Resource string `json:"resource"`
	FieldKey string `json:"field_key"`
	Access   string `json:"access"`
}

// RoleDetail is the full role editor payload.
type RoleDetail struct {
	RoleSummary
	Permissions   []string          `json:"permissions"`
	DataScopes    []RoleDataScope   `json:"data_scopes"`
	FieldPolicies []RoleFieldPolicy `json:"field_policies"`
}

// RoleInput creates a role.
type RoleInput struct {
	Code        string
	Name        string
	Description string
}

// RoleUpdateInput edits the non-code fields of a mutable role.
type RoleUpdateInput struct {
	Name        string
	Description string
}

// RolePermissionsInput replaces a role's permission set.
type RolePermissionsInput struct {
	Permissions []string
}

// RoleScopesInput replaces a role's data scopes.
type RoleScopesInput struct {
	Scopes []RoleDataScope
}

// RolePoliciesInput replaces a role's field policies.
type RolePoliciesInput struct {
	Policies []RoleFieldPolicy
}

// RoleRef is a compact role reference used by user rows.
type RoleRef struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

// UserAdmin is the user administration row.
type UserAdmin struct {
	ID                 string    `json:"id"`
	LoginName          string    `json:"login_name"`
	DisplayName        string    `json:"display_name"`
	Status             int       `json:"status"`
	MustChangePassword bool      `json:"must_change_password"`
	Roles              []RoleRef `json:"roles"`
	LastLoginAt        *string   `json:"last_login_at"`
	CreatedAt          string    `json:"created_at"`
}

// UserCreateInput creates a local account.
type UserCreateInput struct {
	LoginName   string
	Password    string
	DisplayName string
	RoleIDs     []string
	Status      int
}

// UserUpdateInput edits display name and status.
type UserUpdateInput struct {
	DisplayName string
	Status      int
}

// UserRolesInput replaces a user's roles.
type UserRolesInput struct {
	RoleIDs []string
}

// UserPasswordInput is an administrator password reset.
type UserPasswordInput struct {
	Password string
}

// DB-facing structs used by the store.

type roleRecord struct {
	RoleSummary
}

type roleRefRecord struct {
	ID   int64
	Code string
	Name string
}

type userRecord struct {
	ID                 int64
	LoginName          string
	DisplayName        string
	Status             int
	MustChangePassword bool
	LastLoginAt        *time.Time
	CreatedAt          time.Time
}
