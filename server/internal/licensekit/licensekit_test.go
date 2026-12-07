package licensekit

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"github.com/emmansun/gmsm/sm2"
)

func newTestKey(t *testing.T) *sm2.PrivateKey {
	t.Helper()
	key, err := sm2.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	return key
}

func issueForTest(t *testing.T, key *sm2.PrivateKey, mutate func(*IssueOptions)) (*File, *Payload) {
	t.Helper()
	now := time.Unix(1765000000, 0).UTC()
	opts := IssueOptions{
		PrivateKey:     key,
		LicenseID:      "SF-2026-0001",
		Customer:       "测试客户",
		Edition:        "multi",
		Mobile:         true,
		DesktopClients: 5,
		MobileClients:  3,
		Now:            func() time.Time { return now },
	}
	if mutate != nil {
		mutate(&opts)
	}
	file, payload, err := Issue(opts)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	return file, payload
}

func TestIssueParseAndVerify(t *testing.T) {
	key := newTestKey(t)
	file, payload := issueForTest(t, key, nil)

	parsed, err := ParseFile(file.Bytes())
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if parsed.KeyID != KeyID(mustPubBytes(t, key)) {
		t.Fatalf("key id mismatch")
	}
	if !VerifyPayload(&key.PublicKey, parsed.Payload, parsed.Signature[:]) {
		t.Fatal("signature should verify")
	}
	got, err := DecodePayload(parsed.Payload)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.LicenseID != payload.LicenseID || got.Product != "stockforge" {
		t.Fatalf("unexpected payload: %+v", got)
	}
	if !got.Module("multi_machine") || !got.Module("mobile_app") {
		t.Fatalf("expected modules, got %v", got.Modules)
	}
	desktop, mobile := got.ClientLimits()
	if desktop != 5 || mobile != 3 {
		t.Fatalf("limits = %d/%d", desktop, mobile)
	}
	if got.Edition() != "multi" {
		t.Fatalf("edition = %s", got.Edition())
	}
}

func TestTamperedPayloadFails(t *testing.T) {
	key := newTestKey(t)
	file, _ := issueForTest(t, key, nil)
	parsed, err := ParseFile(file.Bytes())
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	parsed.Payload[len(parsed.Payload)-1] ^= 0x01
	if VerifyPayload(&key.PublicKey, parsed.Payload, parsed.Signature[:]) {
		t.Fatal("tampered payload must not verify")
	}
}

func TestWrongKeyIsUntrusted(t *testing.T) {
	key := newTestKey(t)
	other := newTestKey(t)
	file, _ := issueForTest(t, key, nil)
	parsed, err := ParseFile(file.Bytes())
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	_, _, err = Check(parsed, mustPubBytes(t, other), Profile{}, 1765000000)
	if err == nil || err.(*Error).Code != CodeUntrustedKey {
		t.Fatalf("expected UNTRUSTED_KEY, got %v", err)
	}
}

func TestStrictMachineBinding(t *testing.T) {
	key := newTestKey(t)
	profile := Profile{
		MachineID: strings.Repeat("a", 64),
		OS:        "windows",
		Arch:      "x86_64",
		Components: []ProfileComponent{
			{Kind: "machine_id", Value: strings.Repeat("a", 64)},
			{Kind: "cpu", Value: strings.Repeat("b", 64)},
		},
	}
	file, _ := issueForTest(t, key, func(opts *IssueOptions) {
		opts.Machine = StrictBinding(profile)
	})
	parsed, err := ParseFile(file.Bytes())
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if _, score, err := Check(parsed, mustPubBytes(t, key), profile, 1765000001); err != nil || score != 10000 {
		t.Fatalf("expected match, score=%d err=%v", score, err)
	}
	other := profile
	other.MachineID = strings.Repeat("c", 64)
	if _, _, err := Check(parsed, mustPubBytes(t, key), other, 1765000001); err == nil || err.(*Error).Code != CodeMachineMismatch {
		t.Fatalf("expected MACHINE_MISMATCH, got %v", err)
	}
}

func TestFlexibleMachineBinding(t *testing.T) {
	key := newTestKey(t)
	profile := Profile{
		MachineID: strings.Repeat("a", 64),
		Components: []ProfileComponent{
			{Kind: "machine_id", Value: strings.Repeat("a", 64)},
			{Kind: "cpu", Value: strings.Repeat("b", 64)},
			{Kind: "mac", Value: strings.Repeat("c", 64)},
		},
	}
	file, _ := issueForTest(t, key, func(opts *IssueOptions) {
		opts.Machine = FlexibleBinding(profile, 7000)
	})
	parsed, _ := ParseFile(file.Bytes())

	partial := Profile{MachineID: profile.MachineID, Components: []ProfileComponent{
		{Kind: "machine_id", Value: strings.Repeat("a", 64)},
		{Kind: "cpu", Value: strings.Repeat("b", 64)},
	}}
	// 200/230 = 8695 bp, above 70%.
	if _, score, err := Check(parsed, mustPubBytes(t, key), partial, 1765000001); err != nil || score < 7000 {
		t.Fatalf("expected flexible match, score=%d err=%v", score, err)
	}
	if _, _, err := Check(parsed, mustPubBytes(t, key), Profile{MachineID: strings.Repeat("z", 64)}, 1765000001); err == nil {
		t.Fatal("expected flexible mismatch")
	}
}

func TestTimeWindow(t *testing.T) {
	key := newTestKey(t)
	expires := int64(1765000100)
	file, _ := issueForTest(t, key, func(opts *IssueOptions) {
		opts.NotBefore = ptrInt64(1765000000)
		opts.ExpiresAt = &expires
	})
	parsed, _ := ParseFile(file.Bytes())
	pub := mustPubBytes(t, key)

	if _, _, err := Check(parsed, pub, Profile{}, 1764999999); err == nil || err.(*Error).Code != CodeNotYetValid {
		t.Fatalf("expected NOT_YET_VALID, got %v", err)
	}
	if _, _, err := Check(parsed, pub, Profile{}, 1765000101); err == nil || err.(*Error).Code != CodeExpired {
		t.Fatalf("expected EXPIRED, got %v", err)
	}
}

func TestRoundTripBytes(t *testing.T) {
	key := newTestKey(t)
	file, _ := issueForTest(t, key, nil)
	parsed, err := ParseFile(file.Bytes())
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if string(parsed.Bytes()) != string(file.Bytes()) {
		t.Fatal("round trip mismatch")
	}
}

func TestParseRejectsBadInput(t *testing.T) {
	key := newTestKey(t)
	file, _ := issueForTest(t, key, nil)
	raw := file.Bytes()

	cases := map[string][]byte{
		"short":     raw[:20],
		"magic":     append([]byte("XXXXXX"), raw[6:]...),
		"version":   append(append([]byte{}, raw[:6]...), append([]byte{2}, raw[7:]...)...),
		"truncated": raw[:len(raw)-1],
		"extended":  append(append([]byte{}, raw...), 0),
	}
	for name, data := range cases {
		if _, err := ParseFile(data); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestGenerateKeyPair(t *testing.T) {
	pair, err := GenerateKeyPair()
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(pair.PrivateHex) != 64 || len(pair.PublicHex) != 130 {
		t.Fatalf("unexpected key lengths: %d/%d", len(pair.PrivateHex), len(pair.PublicHex))
	}
	key, err := ParsePrivateKeyHex(pair.PrivateHex)
	if err != nil {
		t.Fatalf("parse private: %v", err)
	}
	if PublicKeyHex(&key.PublicKey) != pair.PublicHex {
		t.Fatal("public key mismatch")
	}
	publicBytes, _ := hex.DecodeString(pair.PublicHex)
	keyID := KeyID(publicBytes)
	if hex.EncodeToString(keyID[:]) != pair.KeyID {
		t.Fatal("key id mismatch")
	}
}

func mustPubBytes(t *testing.T, key *sm2.PrivateKey) []byte {
	t.Helper()
	raw, err := hex.DecodeString(PublicKeyHex(&key.PublicKey))
	if err != nil {
		t.Fatalf("decode public key: %v", err)
	}
	return raw
}

func ptrInt64(value int64) *int64 { return &value }

func TestEnvelopeRoundTrip(t *testing.T) {
	plain := []byte(`{"machine_id":"deadbeef","license_id":"SF-1"}`)
	sealed, err := Seal(plain)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if !IsSealed(sealed) {
		t.Fatal("sealed data must carry the envelope magic")
	}
	if string(sealed) == string(plain) || strings.Contains(string(sealed), "machine_id") {
		t.Fatal("sealed data must not expose the plaintext")
	}
	opened, err := Open(sealed)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if string(opened) != string(plain) {
		t.Fatalf("opened = %q", opened)
	}
	unwrapped, err := Unwrap(sealed)
	if err != nil || string(unwrapped) != string(plain) {
		t.Fatalf("unwrap = %q, %v", unwrapped, err)
	}
	raw, err := Unwrap(plain)
	if err != nil || string(raw) != string(plain) {
		t.Fatal("legacy raw files must pass through")
	}
}

func TestEnvelopeRejectsTamperAndBadInput(t *testing.T) {
	sealed, err := Seal([]byte("hello"))
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	tampered := append([]byte(nil), sealed...)
	tampered[len(tampered)-1] ^= 0x01
	if _, err := Open(tampered); err == nil {
		t.Fatal("tampered envelope must fail")
	}
	if _, err := Open([]byte("not sealed")); err == nil {
		t.Fatal("raw data must not open as an envelope")
	}
	if _, err := Open([]byte("SFENC1\x01short")); err == nil {
		t.Fatal("short envelope must fail")
	}
}
