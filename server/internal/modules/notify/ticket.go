package notify

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// DefaultTicketTTL keeps WebSocket tickets short-lived so the long-lived access
// token never appears in a query string.
const DefaultTicketTTL = 60 * time.Second

// ErrInvalidTicket is returned for a malformed, tampered or expired ticket.
var ErrInvalidTicket = errors.New("invalid or expired ws ticket")

// TicketClaims are the signed contents of a WebSocket ticket.
type TicketClaims struct {
	TenantID  int64     `json:"tid"`
	UserID    int64     `json:"uid"`
	IssuedAt  time.Time `json:"iat"`
	ExpiresAt time.Time `json:"exp"`
	TokenID   string    `json:"jti"`
}

// TicketSigner issues and verifies HMAC-SHA256 tickets bound to tenant/user.
type TicketSigner struct {
	secret []byte
	ttl    time.Duration
	now    func() time.Time
}

// TicketOption customizes a TicketSigner (tests pin the clock).
type TicketOption func(*TicketSigner)

// WithTicketNow injects the clock used for issue/verify.
func WithTicketNow(now func() time.Time) TicketOption {
	return func(s *TicketSigner) {
		if now != nil {
			s.now = now
		}
	}
}

// NewTicketSigner builds a signer. The secret is normally auth.jwt_secret.
func NewTicketSigner(secret string, ttl time.Duration, opts ...TicketOption) (*TicketSigner, error) {
	if strings.TrimSpace(secret) == "" {
		return nil, errors.New("ws ticket secret must not be empty")
	}
	if ttl <= 0 {
		ttl = DefaultTicketTTL
	}
	s := &TicketSigner{
		secret: []byte(secret),
		ttl:    ttl,
		now:    func() time.Time { return time.Now().UTC() },
	}
	for _, opt := range opts {
		opt(s)
	}
	return s, nil
}

// TTL returns the ticket lifetime.
func (s *TicketSigner) TTL() time.Duration { return s.ttl }

// Issue signs a short-lived ticket for one tenant/user pair.
func (s *TicketSigner) Issue(tenantID, userID int64) (string, time.Time, error) {
	if s == nil {
		return "", time.Time{}, ErrInvalidTicket
	}
	if tenantID <= 0 || userID <= 0 {
		return "", time.Time{}, fmt.Errorf("ws ticket: tenant and user are required")
	}
	now := s.now().UTC()
	claims := TicketClaims{
		TenantID:  tenantID,
		UserID:    userID,
		IssuedAt:  now,
		ExpiresAt: now.Add(s.ttl),
		TokenID:   randomTokenID(),
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("marshal ws ticket: %w", err)
	}
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	mac := s.sign(encoded)
	return encoded + "." + base64.RawURLEncoding.EncodeToString(mac), claims.ExpiresAt, nil
}

// Parse verifies a ticket and returns its claims.
func (s *TicketSigner) Parse(token string) (*TicketClaims, error) {
	if s == nil {
		return nil, ErrInvalidTicket
	}
	token = strings.TrimSpace(token)
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return nil, ErrInvalidTicket
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, ErrInvalidTicket
	}
	expected := s.sign(parts[0])
	if !hmac.Equal(signature, expected) {
		return nil, ErrInvalidTicket
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, ErrInvalidTicket
	}
	var claims TicketClaims
	if err := json.Unmarshal(raw, &claims); err != nil {
		return nil, ErrInvalidTicket
	}
	if claims.TenantID <= 0 || claims.UserID <= 0 {
		return nil, ErrInvalidTicket
	}
	if !claims.ExpiresAt.After(s.now().UTC()) {
		return nil, ErrInvalidTicket
	}
	return &claims, nil
}

func (s *TicketSigner) sign(encodedPayload string) []byte {
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(encodedPayload))
	return mac.Sum(nil)
}

func randomTokenID() string {
	// A short random suffix is enough because the signature covers the payload;
	// the id only makes tickets unique for logging/debugging.
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return base64.RawURLEncoding.EncodeToString(b[:])
}
