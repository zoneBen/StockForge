package files

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// DefaultTokenTTL is how long a signed file URL remains valid.
const DefaultTokenTTL = 24 * time.Hour

// Token errors.
var (
	ErrInvalidToken = errors.New("files: invalid download token")
	ErrExpiredToken = errors.New("files: download token expired")
)

const (
	tokenDomain = "stockforge:file-content:v1"
	tokenPrefix = "v1"
)

// TokenSigner creates and verifies HMAC-SHA256 download tokens. The signing
// key is derived from the JWT secret with a domain-separation label, so a file
// token can never be used as an access token and the raw secret is never
// exposed to clients.
type TokenSigner struct {
	key []byte
	ttl time.Duration
	now func() time.Time
}

// NewTokenSigner derives a signing key from secret.
func NewTokenSigner(secret string, ttl time.Duration) (*TokenSigner, error) {
	if len(secret) < 32 {
		return nil, errors.New("files: token signing secret must be at least 32 characters")
	}
	if ttl <= 0 {
		ttl = DefaultTokenTTL
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(tokenDomain))
	return &TokenSigner{key: mac.Sum(nil), ttl: ttl, now: time.Now}, nil
}

// Sign returns a token binding fileID and tenantID plus its expiry.
func (s *TokenSigner) Sign(fileID, tenantID int64) (string, time.Time) {
	expires := s.now().UTC().Add(s.ttl).Truncate(time.Second)
	payload := fmt.Sprintf("%s:%d:%d:%d", tokenPrefix, fileID, tenantID, expires.Unix())
	encoded := base64.RawURLEncoding.EncodeToString([]byte(payload))
	return encoded + "." + s.signature(encoded), expires
}

// Verify checks the signature, expiry and payload shape. It returns the bound
// file and tenant ids so the caller can reject cross-tenant lookups.
func (s *TokenSigner) Verify(token string) (int64, int64, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return 0, 0, ErrInvalidToken
	}
	expected := s.signature(parts[0])
	if !hmac.Equal([]byte(expected), []byte(parts[1])) {
		return 0, 0, ErrInvalidToken
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return 0, 0, ErrInvalidToken
	}
	fields := strings.Split(string(raw), ":")
	if len(fields) != 4 || fields[0] != tokenPrefix {
		return 0, 0, ErrInvalidToken
	}
	fileID, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil || fileID <= 0 {
		return 0, 0, ErrInvalidToken
	}
	tenantID, err := strconv.ParseInt(fields[2], 10, 64)
	if err != nil || tenantID <= 0 {
		return 0, 0, ErrInvalidToken
	}
	expUnix, err := strconv.ParseInt(fields[3], 10, 64)
	if err != nil {
		return 0, 0, ErrInvalidToken
	}
	if !s.now().UTC().Before(time.Unix(expUnix, 0).UTC()) {
		return 0, 0, ErrExpiredToken
	}
	return fileID, tenantID, nil
}

func (s *TokenSigner) signature(encodedPayload string) string {
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte(encodedPayload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
