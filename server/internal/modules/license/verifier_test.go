package license

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/emmansun/gmsm/sm3"

	"stockforge/server/internal/licensekit"
	"stockforge/server/internal/modules/license/assets"
)

func TestEmbeddedCoreMatchesPinnedHash(t *testing.T) {
	sum := sm3.Sum(assets.CoreWasm)
	if got := hexString(sum[:]); got != assets.CoreSM3 {
		t.Fatalf("core SM3 = %s, want %s", got, assets.CoreSM3)
	}
}

func TestWasmVerifierTrustedFixture(t *testing.T) {
	data, err := os.ReadFile("testdata/trusted.sigil")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	verifier, err := NewWasmVerifier(context.Background(), assets.CoreWasm, assets.CoreSM3)
	if err != nil {
		t.Fatalf("load core: %v", err)
	}
	defer verifier.Close(context.Background())

	profile, err := licensekit.CollectProfile()
	if err != nil {
		t.Fatalf("profile: %v", err)
	}
	result, err := verifier.Verify(context.Background(), data, profile, time.Unix(1765000000, 0))
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if result.Payload == nil || result.Payload.LicenseID != "SF-FIXTURE-0001" {
		t.Fatalf("unexpected payload: %+v", result.Payload)
	}
	if !result.Payload.MultiMachine() || !result.Payload.MobileAllowed() {
		t.Fatalf("unexpected modules: %v", result.Payload.Modules)
	}
	desktop, mobile := result.Payload.ClientLimits()
	if desktop != 5 || mobile != 3 {
		t.Fatalf("limits = %d/%d", desktop, mobile)
	}
	if result.MachineScoreBP != 10000 {
		t.Fatalf("score = %d", result.MachineScoreBP)
	}
}

func TestWasmVerifierRejectsTamperedPayload(t *testing.T) {
	data, err := os.ReadFile("testdata/trusted.sigil")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	data[13] ^= 0x01
	verifier, err := NewWasmVerifier(context.Background(), assets.CoreWasm, assets.CoreSM3)
	if err != nil {
		t.Fatalf("load core: %v", err)
	}
	defer verifier.Close(context.Background())

	profile, _ := licensekit.CollectProfile()
	_, err = verifier.Verify(context.Background(), data, profile, time.Unix(1765000000, 0))
	if err == nil {
		t.Fatal("tampered license must be rejected")
	}
	if typed, ok := err.(*licensekit.Error); !ok || typed.Code != licensekit.CodeBadSignature {
		t.Fatalf("error = %v, want BAD_SIGNATURE", err)
	}
}

func TestGoVerifierMatchesFixture(t *testing.T) {
	data, err := os.ReadFile("testdata/trusted.sigil")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	verifier, err := NewGoVerifier(assets.DefaultIssuerPublicKey)
	if err != nil {
		t.Fatalf("go verifier: %v", err)
	}
	profile, _ := licensekit.CollectProfile()
	result, err := verifier.Verify(context.Background(), data, profile, time.Unix(1765000000, 0))
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if result.Payload.LicenseID != "SF-FIXTURE-0001" {
		t.Fatalf("license id = %s", result.Payload.LicenseID)
	}
}

func TestGoVerifierRejectsWrongKey(t *testing.T) {
	key, err := licensekit.GenerateKeyPair()
	if err != nil {
		t.Fatalf("key: %v", err)
	}
	verifier, err := NewGoVerifier(key.PublicHex)
	if err != nil {
		t.Fatalf("verifier: %v", err)
	}
	data, _ := os.ReadFile("testdata/trusted.sigil")
	profile, _ := licensekit.CollectProfile()
	_, err = verifier.Verify(context.Background(), data, profile, time.Unix(1765000000, 0))
	if typed, ok := err.(*licensekit.Error); !ok || typed.Code != licensekit.CodeUntrustedKey {
		t.Fatalf("error = %v, want UNTRUSTED_KEY", err)
	}
}

func hexString(data []byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, len(data)*2)
	for index, value := range data {
		out[index*2] = digits[value>>4]
		out[index*2+1] = digits[value&0x0f]
	}
	return string(out)
}
