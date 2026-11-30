package notify

import (
	"strings"
	"testing"
	"time"
)

func TestTicketIssueAndParse(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	signer, err := NewTicketSigner("0123456789abcdef0123456789abcdef", time.Minute,
		WithTicketNow(func() time.Time { return now }))
	if err != nil {
		t.Fatalf("signer: %v", err)
	}
	ticket, expiry, err := signer.Issue(1, 42)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if strings.Count(ticket, ".") != 1 {
		t.Fatalf("ticket format = %q", ticket)
	}
	if !expiry.Equal(now.Add(time.Minute)) {
		t.Fatalf("expiry = %v", expiry)
	}
	claims, err := signer.Parse(ticket)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if claims.TenantID != 1 || claims.UserID != 42 {
		t.Fatalf("claims = %+v", claims)
	}
}

func TestTicketExpires(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	signer, _ := NewTicketSigner("0123456789abcdef0123456789abcdef", time.Minute,
		WithTicketNow(func() time.Time { return now }))
	ticket, _, err := signer.Issue(1, 42)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	now = now.Add(61 * time.Second)
	if _, err := signer.Parse(ticket); err == nil {
		t.Fatal("expired ticket accepted")
	}
}

func TestTicketRejectsTamperAndWrongSecret(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	signer, _ := NewTicketSigner("0123456789abcdef0123456789abcdef", time.Minute,
		WithTicketNow(func() time.Time { return now }))
	ticket, _, err := signer.Issue(1, 42)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	tampered := ticket[:len(ticket)-1] + "A"
	if tampered == ticket {
		tampered = ticket[:len(ticket)-1] + "B"
	}
	if _, err := signer.Parse(tampered); err == nil {
		t.Fatal("tampered ticket accepted")
	}

	other, _ := NewTicketSigner("ffffffffffffffffffffffffffffffff", time.Minute,
		WithTicketNow(func() time.Time { return now }))
	if _, err := other.Parse(ticket); err == nil {
		t.Fatal("wrong-secret ticket accepted")
	}

	if _, err := signer.Parse("not-a-ticket"); err == nil {
		t.Fatal("malformed ticket accepted")
	}
	if _, _, err := signer.Issue(0, 1); err == nil {
		t.Fatal("missing tenant accepted")
	}
}

func TestTicketDefaultTTL(t *testing.T) {
	signer, err := NewTicketSigner("0123456789abcdef0123456789abcdef", 0)
	if err != nil {
		t.Fatalf("signer: %v", err)
	}
	if signer.TTL() != DefaultTicketTTL {
		t.Fatalf("ttl = %v", signer.TTL())
	}
}
