package license

import (
	"context"
	"crypto/ecdsa"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"stockforge/server/internal/licensekit"
)

// Verification is the result of checking one license file.
type Verification struct {
	Payload        *licensekit.Payload
	MachineScoreBP int
}

// Verifier checks a .sigil file against the current machine and clock.
//
// A verifier may return a non-nil Verification together with an error for
// time/machine rejections: the signature was valid, so the payload is safe to
// show to an administrator (for example "expired on 2026-12-31").
type Verifier interface {
	Verify(ctx context.Context, licenseBytes []byte, profile licensekit.Profile, now time.Time) (*Verification, error)
}

// GoVerifier implements the Sigil verification rules in Go. It is used when
// the Wasm core is not configured and by tests.
type GoVerifier struct {
	publicKey *ecdsa.PublicKey
	publicRaw []byte
}

// NewGoVerifier parses the trusted issuer public key.
func NewGoVerifier(publicKeyHex string) (*GoVerifier, error) {
	publicKey, err := licensekit.ParsePublicKeyHex(publicKeyHex)
	if err != nil {
		return nil, err
	}
	raw, err := hex.DecodeString(licensekit.PublicKeyHex(publicKey))
	if err != nil {
		return nil, err
	}
	return &GoVerifier{publicKey: publicKey, publicRaw: raw}, nil
}

// Verify implements Verifier.
func (v *GoVerifier) Verify(_ context.Context, licenseBytes []byte, profile licensekit.Profile, now time.Time) (*Verification, error) {
	file, err := licensekit.ParseFile(licenseBytes)
	if err != nil {
		return nil, err
	}
	if file.KeyID != licensekit.KeyID(v.publicRaw) {
		return nil, &licensekit.Error{Code: licensekit.CodeUntrustedKey, Message: "issuer key is not trusted"}
	}
	if !licensekit.VerifyPayload(v.publicKey, file.Payload, file.Signature[:]) {
		return nil, &licensekit.Error{Code: licensekit.CodeBadSignature, Message: "signature verification failed"}
	}
	payload, err := licensekit.DecodePayload(file.Payload)
	if err != nil {
		return nil, err
	}
	result := &Verification{Payload: payload, MachineScoreBP: 10000}
	if err := payload.CheckTime(now.UTC().Unix()); err != nil {
		return result, err
	}
	score, err := payload.CheckMachine(profile)
	result.MachineScoreBP = score
	if err != nil {
		return result, err
	}
	return result, nil
}

// WasmVerifier delegates signature/time/machine checks to the Sigil core.
type WasmVerifier struct {
	host *wasmHost
}

// NewWasmVerifier loads the core and pins its SM3.
func NewWasmVerifier(ctx context.Context, coreBytes []byte, expectedSM3 string) (*WasmVerifier, error) {
	host, err := newWasmHost(ctx, coreBytes, expectedSM3)
	if err != nil {
		return nil, err
	}
	return &WasmVerifier{host: host}, nil
}

// Close releases the Wasm runtime.
func (v *WasmVerifier) Close(ctx context.Context) {
	if v != nil {
		v.host.Close(ctx)
	}
}

// Verify implements Verifier.
func (v *WasmVerifier) Verify(ctx context.Context, licenseBytes []byte, profile licensekit.Profile, now time.Time) (*Verification, error) {
	file, err := licensekit.ParseFile(licenseBytes)
	if err != nil {
		return nil, err
	}
	requestBytes, err := json.Marshal(coreRequest{
		Op:         "verify",
		LicenseHex: hex.EncodeToString(licenseBytes),
		Profile:    profile,
		Now:        now.UTC().Unix(),
	})
	if err != nil {
		return nil, &licensekit.Error{Code: licensekit.CodeCoreInternal, Message: fmt.Sprintf("encode core request: %v", err)}
	}
	responseBytes, err := v.host.Invoke(ctx, requestBytes)
	if err != nil {
		return nil, &licensekit.Error{Code: licensekit.CodeCoreInternal, Message: fmt.Sprintf("sigil core: %v", err)}
	}
	var response coreResponse
	if err := json.Unmarshal(responseBytes, &response); err != nil {
		return nil, &licensekit.Error{Code: licensekit.CodeCoreInternal, Message: fmt.Sprintf("decode core response: %v", err)}
	}

	if !response.OK {
		code := licensekit.CodeFromInt(response.Code)
		result := &Verification{}
		// EXPIRED / NOT_YET_VALID / MACHINE_MISMATCH are returned only after
		// the signature was verified, so the payload can be shown for support.
		switch code {
		case licensekit.CodeExpired, licensekit.CodeNotYetValid, licensekit.CodeMachineMismatch:
			if payload, decodeErr := licensekit.DecodePayload(file.Payload); decodeErr == nil {
				result.Payload = payload
			}
			result.MachineScoreBP = detailScoreBP(response.Detail)
		}
		return result, &licensekit.Error{Code: code, Message: response.Message}
	}

	payload, err := licensekit.DecodePayload(file.Payload)
	if err != nil {
		return nil, err
	}
	score := 10000
	if response.License != nil {
		score = response.License.MachineScoreBP
	}
	return &Verification{Payload: payload, MachineScoreBP: score}, nil
}

func detailScoreBP(detail any) int {
	record, ok := detail.(map[string]any)
	if !ok {
		return 0
	}
	if raw, ok := record["score_bp"].(float64); ok {
		return int(raw)
	}
	return 0
}
