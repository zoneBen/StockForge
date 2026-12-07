package licensekit

import (
	"fmt"
	"strings"
)

// CheckTime enforces not_before/expires_at.
func (p *Payload) CheckTime(now int64) error {
	if now < p.NotBefore {
		return &Error{
			Code:    CodeNotYetValid,
			Message: fmt.Sprintf("license is valid from %d, now is %d", p.NotBefore, now),
		}
	}
	if p.ExpiresAt != nil && now > *p.ExpiresAt {
		return &Error{
			Code:    CodeExpired,
			Message: fmt.Sprintf("license expired at %d, now is %d", *p.ExpiresAt, now),
		}
	}
	return nil
}

// CheckMachine enforces hardware binding and returns the match score in basis
// points (10000 = full match).
func (p *Payload) CheckMachine(profile Profile) (int, error) {
	if p.Machine == nil || p.Machine.Mode == "" || p.Machine.Mode == MachineModeNone {
		return 10000, nil
	}
	switch p.Machine.Mode {
	case MachineModeStrict:
		if p.Machine.MachineID == nil {
			return 0, &Error{Code: CodeMachineMismatch, Message: "license has no machine_id"}
		}
		if strings.EqualFold(strings.TrimSpace(*p.Machine.MachineID), strings.TrimSpace(profile.MachineID)) {
			return 10000, nil
		}
		return 0, &Error{
			Code:    CodeMachineMismatch,
			Message: "machine binding does not match",
		}
	case MachineModeFlexible:
		current := profile.NormalizedComponents()
		var total, matched uint64
		for _, component := range p.Machine.Components {
			total += uint64(component.Weight)
			key := [2]string{
				strings.ToLower(strings.TrimSpace(component.Kind)),
				strings.ToLower(strings.TrimSpace(component.Value)),
			}
			if _, ok := current[key]; ok {
				matched += uint64(component.Weight)
			}
		}
		if total == 0 {
			return 0, &Error{Code: CodeMachineMismatch, Message: "license has no weighted components"}
		}
		score := int(matched * 10000 / total)
		if score < int(p.Machine.Threshold()) {
			return score, &Error{
				Code:    CodeMachineMismatch,
				Message: fmt.Sprintf("machine score %d is below threshold %d", score, p.Machine.Threshold()),
			}
		}
		return score, nil
	default:
		return 0, &Error{Code: CodeInvalidFormat, Message: "unknown machine mode: " + string(p.Machine.Mode)}
	}
}

// Check verifies a parsed file's signature and then enforces time and machine
// binding. It is used by the Go verifier and by tests.
func Check(file *File, publicKeyBytes []byte, profile Profile, now int64) (*Payload, int, error) {
	expectedKeyID := KeyID(publicKeyBytes)
	if file.KeyID != expectedKeyID {
		return nil, 0, &Error{Code: CodeUntrustedKey, Message: "issuer key is not trusted"}
	}
	publicKey, err := ParsePublicKeyHex(fmt.Sprintf("%x", publicKeyBytes))
	if err != nil {
		return nil, 0, err
	}
	if !VerifyPayload(publicKey, file.Payload, file.Signature[:]) {
		return nil, 0, &Error{Code: CodeBadSignature, Message: "signature verification failed"}
	}
	payload, err := DecodePayload(file.Payload)
	if err != nil {
		return nil, 0, err
	}
	if err := payload.CheckTime(now); err != nil {
		return nil, 0, err
	}
	score, err := payload.CheckMachine(profile)
	if err != nil {
		return nil, score, err
	}
	return payload, score, nil
}
