package licensekit

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/emmansun/gmsm/sm2"
)

// KeyPair is a generated SM2 issuer key pair.
type KeyPair struct {
	PrivateHex string
	PublicHex  string
	KeyID      string
}

// ParsePrivateKeyHex parses a 32-byte SM2 scalar from hex.
func ParsePrivateKeyHex(raw string) (*sm2.PrivateKey, error) {
	normalized := strings.TrimSpace(raw)
	normalized = strings.TrimPrefix(strings.TrimPrefix(normalized, "0x"), "0X")
	secret, err := hex.DecodeString(normalized)
	if err != nil {
		return nil, &Error{Code: CodeInvalidFormat, Message: fmt.Sprintf("private key is not hex: %v", err)}
	}
	if len(secret) != 32 {
		return nil, &Error{Code: CodeInvalidFormat, Message: "private key must be 32 bytes (64 hex chars)"}
	}
	key, err := sm2.NewPrivateKey(secret)
	if err != nil {
		return nil, &Error{Code: CodeInvalidFormat, Message: fmt.Sprintf("invalid SM2 private key: %v", err)}
	}
	return key, nil
}

// ParsePublicKeyHex parses a 65-byte SEC1 uncompressed SM2 public key.
func ParsePublicKeyHex(raw string) (*ecdsa.PublicKey, error) {
	normalized := strings.TrimSpace(raw)
	normalized = strings.TrimPrefix(strings.TrimPrefix(normalized, "0x"), "0X")
	encoded, err := hex.DecodeString(normalized)
	if err != nil {
		return nil, &Error{Code: CodeInvalidFormat, Message: fmt.Sprintf("public key is not hex: %v", err)}
	}
	if len(encoded) != 65 || encoded[0] != 0x04 {
		return nil, &Error{Code: CodeInvalidFormat, Message: "public key must be a 65-byte SEC1 uncompressed key"}
	}
	key, err := sm2.ParseUncompressedPublicKey(encoded)
	if err != nil {
		return nil, &Error{Code: CodeInvalidFormat, Message: fmt.Sprintf("invalid SM2 public key: %v", err)}
	}
	return key, nil
}

// PublicKeyHex encodes an SM2 public key as SEC1 uncompressed hex.
func PublicKeyHex(key *ecdsa.PublicKey) string {
	if key == nil {
		return ""
	}
	return hex.EncodeToString(elliptic.Marshal(sm2.P256(), key.X, key.Y))
}

// PrivateKeyHex encodes the private scalar as 64 lowercase hex characters.
func PrivateKeyHex(key *sm2.PrivateKey) string {
	if key == nil {
		return ""
	}
	return hex.EncodeToString(key.D.FillBytes(make([]byte, 32)))
}

// GenerateKeyPair creates a new issuer key pair.
func GenerateKeyPair() (KeyPair, error) {
	key, err := sm2.GenerateKey(rand.Reader)
	if err != nil {
		return KeyPair{}, &Error{Code: CodeCoreInternal, Message: fmt.Sprintf("generate SM2 key: %v", err)}
	}
	publicHex := PublicKeyHex(&key.PublicKey)
	publicBytes, err := hex.DecodeString(publicHex)
	if err != nil {
		return KeyPair{}, &Error{Code: CodeCoreInternal, Message: "encode public key"}
	}
	keyID := KeyID(publicBytes)
	return KeyPair{
		PrivateHex: PrivateKeyHex(key),
		PublicHex:  publicHex,
		KeyID:      hex.EncodeToString(keyID[:]),
	}, nil
}

// PublicKeyInfo describes an issuer public key.
type PublicKeyInfo struct {
	PublicHex string `json:"public_key_hex"`
	KeyID     string `json:"key_id"`
}

// DescribePublicKey returns the normalized public key and its key id.
func DescribePublicKey(key *ecdsa.PublicKey) PublicKeyInfo {
	publicHex := PublicKeyHex(key)
	encoded, _ := hex.DecodeString(publicHex)
	keyID := KeyID(encoded)
	return PublicKeyInfo{PublicHex: publicHex, KeyID: hex.EncodeToString(keyID[:])}
}
