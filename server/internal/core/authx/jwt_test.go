package authx

import (
	"testing"
	"time"
)

func newTestManager(t *testing.T) (*JWTManager, *time.Time) {
	t.Helper()
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	m, err := NewJWTManager(JWTConfig{
		Secret:     "0123456789abcdef0123456789abcdef",
		Issuer:     "stockforge-test",
		AccessTTL:  30 * time.Minute,
		RefreshTTL: 14 * 24 * time.Hour,
	}, WithNowFunc(func() time.Time { return now }))
	if err != nil {
		t.Fatalf("new jwt manager: %v", err)
	}
	return m, &now
}

func TestIssueAndParseAccess(t *testing.T) {
	m, _ := newTestManager(t)
	token, exp, err := m.IssueAccess(1001, 1, 7)
	if err != nil {
		t.Fatalf("issue access: %v", err)
	}
	if token == "" || exp.IsZero() {
		t.Fatal("expected token and expiry")
	}
	claims, err := m.ParseAccess(token)
	if err != nil {
		t.Fatalf("parse access: %v", err)
	}
	if claims.UserID != 1001 || claims.TenantID != 1 || claims.PermissionVersion != 7 {
		t.Fatalf("unexpected claims: %+v", claims)
	}
	if claims.TokenType != TokenTypeAccess {
		t.Fatalf("unexpected token type: %s", claims.TokenType)
	}
}

func TestAccessAndRefreshAreNotInterchangeable(t *testing.T) {
	m, _ := newTestManager(t)
	access, _, err := m.IssueAccess(1001, 1, 1)
	if err != nil {
		t.Fatalf("issue access: %v", err)
	}
	refresh, _, _, err := m.IssueRefresh(1001, 1, 1)
	if err != nil {
		t.Fatalf("issue refresh: %v", err)
	}

	if _, err := m.ParseRefresh(access); err == nil {
		t.Fatal("access token must not parse as refresh")
	}
	if _, err := m.ParseAccess(refresh); err == nil {
		t.Fatal("refresh token must not parse as access")
	}
}

func TestExpiredTokenIsRejected(t *testing.T) {
	m, now := newTestManager(t)
	token, _, err := m.IssueAccess(1001, 1, 1)
	if err != nil {
		t.Fatalf("issue access: %v", err)
	}
	*now = now.Add(31 * time.Minute)
	if _, err := m.ParseAccess(token); err == nil {
		t.Fatal("expected expired token to be rejected")
	}
}

func TestHashToken(t *testing.T) {
	a := HashToken("token-a")
	b := HashToken("token-a")
	c := HashToken("token-b")
	if len(a) != 64 {
		t.Fatalf("sha256 hex length = %d", len(a))
	}
	if a != b {
		t.Fatal("hash must be deterministic")
	}
	if a == c {
		t.Fatal("different tokens must hash differently")
	}
}
