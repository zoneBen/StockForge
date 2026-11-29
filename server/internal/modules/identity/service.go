package identity

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/clock"
)

// Service implements identity use cases.
type Service struct {
	store    *Store
	jwt      *authx.JWTManager
	now      clock.Clock
	settings Settings
}

// NewService builds the identity service.
func NewService(store *Store, jwt *authx.JWTManager, now clock.Clock, settings Settings) *Service {
	if now == nil {
		now = clock.System{}
	}
	if settings.PermissionVersion <= 0 {
		settings.PermissionVersion = 1
	}
	if settings.ServerVersion == "" {
		settings.ServerVersion = "0.0.0"
	}
	return &Service{store: store, jwt: jwt, now: now, settings: settings}
}

// Login verifies credentials and issues an access/refresh pair.
func (s *Service) Login(ctx context.Context, in LoginInput) (*LoginResult, error) {
	login := strings.TrimSpace(in.LoginName)
	if login == "" || in.Password == "" {
		return nil, apperr.Validation("login_name and password are required")
	}

	user, err := s.store.FindUserByLogin(ctx, TenantID, login)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.Unauthorized("invalid login name or password")
		}
		return nil, internal(err)
	}
	if user.Status != 1 {
		return nil, apperr.Unauthorized("account is disabled")
	}

	ok, err := authx.VerifyPassword(in.Password, user.PasswordHash)
	if err != nil {
		return nil, apperr.Internal("password verification failed").WithCause(err)
	}
	if !ok {
		return nil, apperr.Unauthorized("invalid login name or password")
	}

	pair, rec, err := s.newTokenPair(user, in.DeviceID, in.DeviceName, in.IP)
	if err != nil {
		return nil, err
	}
	if err := s.store.InsertRefreshToken(ctx, rec); err != nil {
		return nil, internal(err)
	}
	// Best effort: failing to update last_login_at must not block login.
	_ = s.store.UpdateLastLogin(ctx, user.TenantID, user.ID)

	roles, err := s.store.ListRoles(ctx, user.TenantID, user.ID)
	if err != nil {
		return nil, internal(err)
	}
	return &LoginResult{TokenPair: pair, User: summary(user, roles)}, nil
}

// Refresh rotates a refresh token and issues a new pair.
func (s *Service) Refresh(ctx context.Context, in RefreshInput) (*LoginResult, error) {
	if strings.TrimSpace(in.RefreshToken) == "" {
		return nil, apperr.Validation("refresh_token is required")
	}
	claims, err := s.jwt.ParseRefresh(in.RefreshToken)
	if err != nil {
		return nil, apperr.Unauthorized("invalid or expired refresh token")
	}

	rec, err := s.store.FindRefreshToken(ctx, authx.HashToken(in.RefreshToken))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.Unauthorized("refresh token is not recognized")
		}
		return nil, internal(err)
	}
	if rec.Revoked() {
		return nil, apperr.Unauthorized("refresh token has been revoked")
	}
	if !rec.ExpiresAt.After(s.now.Now()) {
		return nil, apperr.Unauthorized("refresh token has expired")
	}
	if rec.UserID != claims.UserID || rec.TenantID != claims.TenantID {
		return nil, apperr.Unauthorized("refresh token does not match the session")
	}

	user, err := s.store.FindUserByID(ctx, rec.TenantID, rec.UserID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.Unauthorized("user no longer exists")
		}
		return nil, internal(err)
	}
	if user.Status != 1 {
		return nil, apperr.Unauthorized("account is disabled")
	}

	pair, newRec, err := s.newTokenPair(user, in.DeviceID, in.DeviceName, in.IP)
	if err != nil {
		return nil, err
	}
	if err := s.store.RotateRefresh(ctx, rec.ID, newRec); err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.Unauthorized("refresh token was already used")
		}
		return nil, internal(err)
	}

	roles, err := s.store.ListRoles(ctx, user.TenantID, user.ID)
	if err != nil {
		return nil, internal(err)
	}
	return &LoginResult{TokenPair: pair, User: summary(user, roles)}, nil
}

// Logout revokes the presented refresh token. It is idempotent.
func (s *Service) Logout(ctx context.Context, in RefreshInput) error {
	token := strings.TrimSpace(in.RefreshToken)
	if token == "" {
		return apperr.Validation("refresh_token is required")
	}
	rec, err := s.store.FindRefreshToken(ctx, authx.HashToken(token))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		return internal(err)
	}
	if rec.Revoked() {
		return nil
	}
	if err := s.store.RevokeRefreshToken(ctx, rec.ID); err != nil {
		return internal(err)
	}
	return nil
}

// MaxUserOptionPageSize caps the user-options page size.
const MaxUserOptionPageSize = 500

// UserOptions returns the enabled users of the tenant for pickers. page and
// pageSize are clamped to safe bounds.
func (s *Service) UserOptions(ctx context.Context, tenantID int64, q string, page, pageSize int) ([]UserOptionDTO, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 50
	}
	if pageSize > MaxUserOptionPageSize {
		pageSize = MaxUserOptionPageSize
	}
	out, total, err := s.store.ListUserOptions(ctx, tenantID, q, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, internal(err)
	}
	if out == nil {
		out = []UserOptionDTO{}
	}
	return out, total, nil
}

// ActiveUser reports whether userID is an enabled, non-deleted tenant user.
// It implements the UserDirectory validation port used by document people
// fields.
func (s *Service) ActiveUser(ctx context.Context, tenantID, userID int64) (bool, error) {
	active, err := s.store.ActiveUser(ctx, tenantID, userID)
	if err != nil {
		return false, internal(err)
	}
	return active, nil
}

// Me returns the current user summary.
func (s *Service) Me(ctx context.Context, tenantID, userID int64) (*UserSummary, error) {
	user, err := s.store.FindUserByID(ctx, tenantID, userID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("user not found")
		}
		return nil, internal(err)
	}
	roles, err := s.store.ListRoles(ctx, tenantID, userID)
	if err != nil {
		return nil, internal(err)
	}
	out := summary(user, roles)
	return &out, nil
}

// LoadCapabilities implements authx.CapabilityLoader.
func (s *Service) LoadCapabilities(ctx context.Context, tenantID, userID int64) (*authx.Capabilities, error) {
	user, err := s.store.FindUserByID(ctx, tenantID, userID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, fmt.Errorf("user %d not found: %w", userID, ErrNotFound)
		}
		return nil, fmt.Errorf("load user: %w", err)
	}

	roles, err := s.store.ListRoles(ctx, tenantID, userID)
	if err != nil {
		return nil, err
	}
	permissions, err := s.store.ListPermissions(ctx, tenantID, userID)
	if err != nil {
		return nil, err
	}
	scopes, err := s.store.ListDataScopes(ctx, tenantID, userID)
	if err != nil {
		return nil, err
	}
	policies, err := s.store.ListFieldPolicies(ctx, tenantID, userID)
	if err != nil {
		return nil, err
	}

	return &authx.Capabilities{
		UserID:            user.ID,
		TenantID:          user.TenantID,
		DisplayName:       user.DisplayName,
		Roles:             roles,
		Permissions:       permissions,
		DataScopes:        scopes,
		FieldPolicies:     policies,
		PermissionVersion: s.settings.PermissionVersion,
	}, nil
}

// Capabilities returns the full capabilities DTO for the current user.
func (s *Service) Capabilities(ctx context.Context, tenantID, userID int64) (*CapabilitiesDTO, error) {
	caps, err := s.LoadCapabilities(ctx, tenantID, userID)
	if err != nil {
		return nil, internal(err)
	}
	return &CapabilitiesDTO{
		User: CapabilityUser{
			ID:          strconv.FormatInt(caps.UserID, 10),
			DisplayName: caps.DisplayName,
			Roles:       caps.Roles,
		},
		Permissions:       caps.Permissions,
		DataScopes:        caps.DataScopes,
		FieldPolicies:     caps.FieldPolicies,
		PermissionVersion: caps.PermissionVersion,
		ServerVersion:     s.settings.ServerVersion,
		MinClientVersions: s.settings.MinClientVersions,
	}, nil
}

// PermissionVersion returns the version embedded in new access tokens.
func (s *Service) PermissionVersion() int { return s.settings.PermissionVersion }

func (s *Service) newTokenPair(user *User, deviceID, deviceName, ip string) (TokenPair, RefreshTokenRecord, error) {
	if s.jwt == nil {
		return TokenPair{}, RefreshTokenRecord{}, apperr.Internal("token manager is not configured")
	}
	access, _, err := s.jwt.IssueAccess(user.ID, user.TenantID, s.settings.PermissionVersion)
	if err != nil {
		return TokenPair{}, RefreshTokenRecord{}, internal(err)
	}
	refresh, _, refreshExp, err := s.jwt.IssueRefresh(user.ID, user.TenantID, s.settings.PermissionVersion)
	if err != nil {
		return TokenPair{}, RefreshTokenRecord{}, internal(err)
	}
	pair := TokenPair{
		AccessToken:  access,
		RefreshToken: refresh,
		TokenType:    "Bearer",
		ExpiresIn:    int(s.jwt.AccessTTL().Seconds()),
	}
	rec := RefreshTokenRecord{
		TenantID:   user.TenantID,
		UserID:     user.ID,
		TokenHash:  authx.HashToken(refresh),
		DeviceID:   deviceID,
		DeviceName: deviceName,
		IP:         ip,
		ExpiresAt:  refreshExp,
	}
	return pair, rec, nil
}

func summary(user *User, roles []string) UserSummary {
	if roles == nil {
		roles = []string{}
	}
	return UserSummary{
		ID:                 strconv.FormatInt(user.ID, 10),
		DisplayName:        user.DisplayName,
		LoginName:          user.LoginName,
		Roles:              roles,
		MustChangePassword: user.MustChangePassword,
	}
}

func internal(err error) *apperr.Error {
	return apperr.Internal("internal server error").WithCause(err)
}
