// Package licensekit implements the Sigil (.sigil) license file format and
// its SM2/SM3 signing rules.
//
// The wire format is defined by the Sigil project; this package is a Go host
// implementation of the same format so StockForge can issue and verify
// licenses without a Rust toolchain. Signatures produced here are accepted by
// the stock Sigil issuer and core (verified against sigil-issuer/sigil-agent).
package licensekit

import (
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	// Magic is the six-byte file prefix.
	Magic = "SIGIL1"
	// FormatVersion is the current .sigil container version.
	FormatVersion = 1
	// HeaderSize is magic (6) + version (1) + flags (2) + payload length (4).
	HeaderSize = 13
	// SignatureSize is the raw SM2 r||s signature length.
	SignatureSize = 64
	// KeyIDSize is the SM3-prefix issuer key id length.
	KeyIDSize = 8
	// MaxPayloadSize caps the signed JSON payload at 1 MiB.
	MaxPayloadSize = 1 << 20
	// MaxLicenseSize caps the whole file.
	MaxLicenseSize = HeaderSize + MaxPayloadSize + SignatureSize + KeyIDSize
)

// Error is a Sigil-compatible error carrying one of the stable error codes.
type Error struct {
	Code    Code
	Message string
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// Code returns the Sigil error code.
func (e *Error) SigilCode() Code {
	if e == nil {
		return CodeOK
	}
	return e.Code
}

// Code is the stable Sigil error code.
type Code int

// Sigil core error codes. Keep these values in sync with Sigil's error.rs.
const (
	CodeOK                   Code = 0
	CodeInvalidFormat        Code = 1
	CodeBadSignature         Code = 2
	CodeUntrustedKey         Code = 3
	CodeExpired              Code = 4
	CodeNotYetValid          Code = 5
	CodeMachineMismatch      Code = 6
	CodeModuleNotLicensed    Code = 7
	CodeQuotaExceeded        Code = 8
	CodeClockRollback        Code = 9
	CodeStateInvalid         Code = 10
	CodeStateBindingMismatch Code = 11
	CodeResetLimitExceeded   Code = 12
	CodeCoreInternal         Code = 13
	CodeUnsupportedOp        Code = 14
	CodeInvalidRequest       Code = 15
	CodeUnsupportedVersion   Code = 16
)

// String returns the stable uppercase name used on the wire.
func (c Code) String() string {
	switch c {
	case CodeOK:
		return "OK"
	case CodeInvalidFormat:
		return "INVALID_FORMAT"
	case CodeBadSignature:
		return "BAD_SIGNATURE"
	case CodeUntrustedKey:
		return "UNTRUSTED_KEY"
	case CodeExpired:
		return "EXPIRED"
	case CodeNotYetValid:
		return "NOT_YET_VALID"
	case CodeMachineMismatch:
		return "MACHINE_MISMATCH"
	case CodeModuleNotLicensed:
		return "MODULE_NOT_LICENSED"
	case CodeQuotaExceeded:
		return "QUOTA_EXCEEDED"
	case CodeClockRollback:
		return "CLOCK_ROLLBACK"
	case CodeStateInvalid:
		return "STATE_INVALID"
	case CodeStateBindingMismatch:
		return "STATE_BINDING_MISMATCH"
	case CodeResetLimitExceeded:
		return "RESET_LIMIT_EXCEEDED"
	case CodeCoreInternal:
		return "CORE_INTERNAL"
	case CodeUnsupportedOp:
		return "UNSUPPORTED_OP"
	case CodeInvalidRequest:
		return "INVALID_REQUEST"
	case CodeUnsupportedVersion:
		return "UNSUPPORTED_VERSION"
	default:
		return "UNKNOWN"
	}
}

// CodeFromInt maps a numeric Sigil code to Code.
func CodeFromInt(value int) Code {
	if value >= 0 && value <= 16 {
		return Code(value)
	}
	return CodeCoreInternal
}

func invalidFormat(format string, args ...any) *Error {
	return &Error{Code: CodeInvalidFormat, Message: fmt.Sprintf(format, args...)}
}

// File is a parsed .sigil container. The signature covers Payload exactly as
// stored, so re-serialisation is never used for verification.
type File struct {
	Flags     uint16
	Payload   []byte
	Signature [SignatureSize]byte
	KeyID     [KeyIDSize]byte
}

// ParseFile parses a .sigil file. Every length and offset is validated.
func ParseFile(data []byte) (*File, error) {
	if len(data) < HeaderSize+SignatureSize+KeyIDSize {
		return nil, invalidFormat("license file too short")
	}
	if string(data[0:6]) != Magic {
		return nil, invalidFormat("bad license magic")
	}
	if data[6] != FormatVersion {
		return nil, &Error{
			Code:    CodeUnsupportedVersion,
			Message: fmt.Sprintf("unsupported license version %d", data[6]),
		}
	}
	flags := binary.LittleEndian.Uint16(data[7:9])
	payloadLen := int(binary.LittleEndian.Uint32(data[9:13]))
	if payloadLen <= 0 || payloadLen > MaxPayloadSize {
		return nil, invalidFormat("payload length out of range")
	}
	expected := HeaderSize + payloadLen + SignatureSize + KeyIDSize
	if len(data) != expected {
		return nil, invalidFormat("license length mismatch: expected %d, got %d", expected, len(data))
	}

	payload := make([]byte, payloadLen)
	copy(payload, data[HeaderSize:HeaderSize+payloadLen])

	file := &File{Flags: flags, Payload: payload}
	sigStart := HeaderSize + payloadLen
	copy(file.Signature[:], data[sigStart:sigStart+SignatureSize])
	copy(file.KeyID[:], data[sigStart+SignatureSize:sigStart+SignatureSize+KeyIDSize])
	return file, nil
}

// Bytes serialises the container. The payload bytes must already be the exact
// bytes that were signed.
func (f *File) Bytes() []byte {
	out := make([]byte, 0, HeaderSize+len(f.Payload)+SignatureSize+KeyIDSize)
	out = append(out, Magic...)
	out = append(out, FormatVersion)
	var flagBytes [2]byte
	binary.LittleEndian.PutUint16(flagBytes[:], f.Flags)
	out = append(out, flagBytes[:]...)
	var lenBytes [4]byte
	binary.LittleEndian.PutUint32(lenBytes[:], uint32(len(f.Payload)))
	out = append(out, lenBytes[:]...)
	out = append(out, f.Payload...)
	out = append(out, f.Signature[:]...)
	out = append(out, f.KeyID[:]...)
	return out
}

// ErrNotFound is returned by key lookups.
var ErrNotFound = errors.New("not found")
