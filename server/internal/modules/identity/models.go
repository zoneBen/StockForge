// Package identity implements login, token rotation and capabilities
// (docs/03 §3, docs/08 §6.3). M0 uses handwritten database/sql queries; the
// sqlc config and query sources are kept in db/queries/identity for future
// generation.
package identity

import (
	"time"

	"stockforge/server/internal/core/authx"
)

// TenantID is the fixed single-tenant id (docs/03 §1).
const TenantID int64 = 1

// User is the persisted user row.
type User struct {
	ID                 int64
	TenantID           int64
	LoginName          string
	PasswordHash       string
	DisplayName        string
	Status             int
	MustChangePassword bool
	LastLoginAt        *time.Time
}

// RefreshTokenRecord is one hashed refresh token row.
type RefreshTokenRecord struct {
	ID         int64
	TenantID   int64
	UserID     int64
	TokenHash  string
	DeviceID   string
	DeviceName string
	IP         string
	ExpiresAt  time.Time
	RevokedAt  *time.Time
}

// Revoked reports whether the token is no longer usable.
func (r RefreshTokenRecord) Revoked() bool { return r.RevokedAt != nil }

// TokenPair is issued on login and refresh.
type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
}

// UserOptionDTO is the minimal user reference exposed by the user-options
// endpoint. It intentionally omits login name, roles and status.
type UserOptionDTO struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
}

// UserSummary is the client-facing user object.
type UserSummary struct {
	ID                 string   `json:"id"`
	DisplayName        string   `json:"display_name"`
	LoginName          string   `json:"login_name"`
	Roles              []string `json:"roles"`
	MustChangePassword bool     `json:"must_change_password"`
}

// LoginResult is returned by login and refresh.
type LoginResult struct {
	TokenPair
	User UserSummary `json:"user"`
}

// LoginInput is the use-case input for login.
type LoginInput struct {
	LoginName  string
	Password   string
	DeviceID   string
	DeviceName string
	IP         string
}

// RefreshInput is the use-case input for refresh/logout.
type RefreshInput struct {
	RefreshToken string
	DeviceID     string
	DeviceName   string
	IP           string
}

// CapabilitiesDTO is the GET /api/v1/me/capabilities payload (docs/08 §6.3).
type CapabilitiesDTO struct {
	User              CapabilityUser               `json:"user"`
	Permissions       []string                     `json:"permissions"`
	DataScopes        map[string]authx.DataScope   `json:"data_scopes"`
	FieldPolicies     map[string]map[string]string `json:"field_policies"`
	PermissionVersion int                          `json:"permission_version"`
	ServerVersion     string                       `json:"server_version"`
	MinClientVersions map[string]string            `json:"min_client_version"`
}

// CapabilityUser is the user block inside capabilities.
type CapabilityUser struct {
	ID          string   `json:"id"`
	DisplayName string   `json:"display_name"`
	Roles       []string `json:"roles"`
}

// Settings configures version metadata and the permission version.
type Settings struct {
	ServerVersion     string
	MinClientVersions map[string]string
	PermissionVersion int
}
