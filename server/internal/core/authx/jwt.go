package authx

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// TokenType distinguishes access and refresh tokens.
type TokenType string

const (
	TokenTypeAccess  TokenType = "access"
	TokenTypeRefresh TokenType = "refresh"
)

// Claims are the JWT claims. Permissions are intentionally not embedded; only
// user/tenant/permission_version are carried (docs/08 §6.3).
type Claims struct {
	UserID            int64     `json:"uid"`
	TenantID          int64     `json:"tid"`
	PermissionVersion int       `json:"pv"`
	TokenType         TokenType `json:"typ"`
	jwt.RegisteredClaims
}

// JWTConfig configures the token manager.
type JWTConfig struct {
	Secret     string
	Issuer     string
	AccessTTL  time.Duration
	RefreshTTL time.Duration
}

// JWTOption customizes the manager (mainly for tests).
type JWTOption func(*JWTManager)

// WithNowFunc injects a clock for token issuance/parsing.
func WithNowFunc(now func() time.Time) JWTOption {
	return func(m *JWTManager) { m.now = now }
}

// JWTManager issues and parses HS256 access and refresh tokens.
type JWTManager struct {
	secret     []byte
	issuer     string
	accessTTL  time.Duration
	refreshTTL time.Duration
	now        func() time.Time
}

// NewJWTManager builds a manager. A non-empty secret is required.
func NewJWTManager(cfg JWTConfig, opts ...JWTOption) (*JWTManager, error) {
	if cfg.Secret == "" {
		return nil, errors.New("jwt secret must not be empty")
	}
	if cfg.Issuer == "" {
		cfg.Issuer = "stockforge"
	}
	if cfg.AccessTTL <= 0 {
		cfg.AccessTTL = 30 * time.Minute
	}
	if cfg.RefreshTTL <= 0 {
		cfg.RefreshTTL = 14 * 24 * time.Hour
	}
	m := &JWTManager{
		secret:     []byte(cfg.Secret),
		issuer:     cfg.Issuer,
		accessTTL:  cfg.AccessTTL,
		refreshTTL: cfg.RefreshTTL,
		now:        func() time.Time { return time.Now().UTC() },
	}
	for _, opt := range opts {
		opt(m)
	}
	return m, nil
}

// AccessTTL returns the access-token lifetime.
func (m *JWTManager) AccessTTL() time.Duration { return m.accessTTL }

// RefreshTTL returns the refresh-token lifetime.
func (m *JWTManager) RefreshTTL() time.Duration { return m.refreshTTL }

// IssueAccess returns a signed access token and its expiry.
func (m *JWTManager) IssueAccess(userID, tenantID int64, permissionVersion int) (string, time.Time, error) {
	return m.issue(userID, tenantID, permissionVersion, TokenTypeAccess, m.accessTTL)
}

// IssueRefresh returns a signed refresh token, its JTI and expiry.
func (m *JWTManager) IssueRefresh(userID, tenantID int64, permissionVersion int) (string, string, time.Time, error) {
	token, exp, err := m.issue(userID, tenantID, permissionVersion, TokenTypeRefresh, m.refreshTTL)
	if err != nil {
		return "", "", time.Time{}, err
	}
	claims, err := m.ParseRefresh(token)
	if err != nil {
		return "", "", time.Time{}, err
	}
	return token, claims.ID, exp, nil
}

func (m *JWTManager) issue(userID, tenantID int64, permissionVersion int, typ TokenType, ttl time.Duration) (string, time.Time, error) {
	now := m.now()
	exp := now.Add(ttl)
	claims := Claims{
		UserID:            userID,
		TenantID:          tenantID,
		PermissionVersion: permissionVersion,
		TokenType:         typ,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    m.issuer,
			Subject:   fmt.Sprintf("%d", userID),
			Audience:  jwt.ClaimStrings{"stockforge-client"},
			ID:        newJTI(),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(m.secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign jwt: %w", err)
	}
	return signed, exp, nil
}

// ParseAccess parses and validates an access token.
func (m *JWTManager) ParseAccess(token string) (*Claims, error) {
	return m.parse(token, TokenTypeAccess)
}

// ParseRefresh parses and validates a refresh token.
func (m *JWTManager) ParseRefresh(token string) (*Claims, error) {
	return m.parse(token, TokenTypeRefresh)
}

func (m *JWTManager) parse(token string, want TokenType) (*Claims, error) {
	claims := &Claims{}
	parsed, err := jwt.ParseWithClaims(token, claims, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, fmt.Errorf("unexpected signing method %q", t.Method.Alg())
		}
		return m.secret, nil
	}, jwt.WithIssuer(m.issuer), jwt.WithExpirationRequired(), jwt.WithTimeFunc(m.now))
	if err != nil {
		return nil, fmt.Errorf("parse %s token: %w", want, err)
	}
	if !parsed.Valid {
		return nil, errors.New("invalid token")
	}
	if claims.TokenType != want {
		return nil, fmt.Errorf("unexpected token type %q", claims.TokenType)
	}
	if claims.UserID <= 0 || claims.TenantID <= 0 {
		return nil, errors.New("token is missing user or tenant")
	}
	return claims, nil
}

// HashToken returns the SHA-256 hex digest stored for refresh tokens.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func newJTI() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}
