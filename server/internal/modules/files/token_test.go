package files

import (
	"strings"
	"testing"
	"time"
)

const testSecret = "0123456789abcdef0123456789abcdef"

func TestTokenRoundTrip(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	signer, err := NewTokenSigner(testSecret, 24*time.Hour)
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}
	signer.now = func() time.Time { return now }

	token, expires := signer.Sign(9001, 7)
	if token == "" {
		t.Fatal("expected a token")
	}
	if want := now.Add(24 * time.Hour); !expires.Equal(want) {
		t.Fatalf("expires = %s, want %s", expires, want)
	}
	fileID, tenantID, err := signer.Verify(token)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if fileID != 9001 || tenantID != 7 {
		t.Fatalf("verified ids = %d/%d", fileID, tenantID)
	}
}

func TestTokenExpiry(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	signer, err := NewTokenSigner(testSecret, time.Hour)
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}
	signer.now = func() time.Time { return now }
	token, _ := signer.Sign(1, 1)

	signer.now = func() time.Time { return now.Add(2 * time.Hour) }
	if _, _, err := signer.Verify(token); err != ErrExpiredToken {
		t.Fatalf("expected ErrExpiredToken, got %v", err)
	}
}

func TestTokenTampering(t *testing.T) {
	signer, err := NewTokenSigner(testSecret, time.Hour)
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}
	token, _ := signer.Sign(1, 1)

	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		t.Fatalf("unexpected token shape: %q", token)
	}

	cases := []string{
		parts[0] + "." + strings.Repeat("A", len(parts[1])),
		strings.Repeat("A", len(parts[0])) + "." + parts[1],
		parts[0],
		"garbage",
	}
	for _, tampered := range cases {
		if _, _, err := signer.Verify(tampered); err != ErrInvalidToken {
			t.Errorf("Verify(%q) = %v, want ErrInvalidToken", tampered, err)
		}
	}
}

func TestTokenDomainSeparation(t *testing.T) {
	a, err := NewTokenSigner(testSecret, time.Hour)
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}
	b, err := NewTokenSigner("another-secret-that-is-long-enough-000", time.Hour)
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}
	token, _ := a.Sign(1, 1)
	if _, _, err := b.Verify(token); err != ErrInvalidToken {
		t.Fatalf("token must not verify under another key, got %v", err)
	}
	if _, err := NewTokenSigner("short", time.Hour); err == nil {
		t.Fatal("short secret should be rejected")
	}
}
