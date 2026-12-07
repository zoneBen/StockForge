package licensekit

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
)

// The license and machine-profile files are wrapped in a small AES-256-GCM
// envelope so they are not human-readable. This is obfuscation with a fixed
// application key, not a secret-management boundary: the key is compiled into
// both the server and the issuer tool.
//
// Layout:
//
//	"SFENC1" | version(1) | nonce(12) | AES-256-GCM ciphertext+tag
const (
	EnvelopeMagic      = "SFENC1"
	envelopeVersion    = 1
	envelopeNonceSize  = 12
	envelopeHeaderSize = 7
	// MaxEnvelopeSize leaves room for the header, nonce and GCM tag.
	MaxEnvelopeSize = MaxLicenseSize + envelopeHeaderSize + envelopeNonceSize + 16
)

var envelopeKey = []byte("StockForge-Sigil-Envelope-2026-v")

// IsSealed reports whether data starts with the StockForge envelope header.
func IsSealed(data []byte) bool {
	return len(data) >= envelopeHeaderSize &&
		string(data[:6]) == EnvelopeMagic &&
		data[6] == envelopeVersion
}

// Seal wraps plaintext in the StockForge AES-256-GCM envelope.
func Seal(plaintext []byte) ([]byte, error) {
	gcm, err := newGCM()
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("envelope nonce: %w", err)
	}
	out := make([]byte, 0, envelopeHeaderSize+len(nonce)+len(plaintext)+gcm.Overhead())
	out = append(out, EnvelopeMagic...)
	out = append(out, envelopeVersion)
	out = append(out, nonce...)
	out = gcm.Seal(out, nonce, plaintext, nil)
	return out, nil
}

// Open unwraps a StockForge envelope.
func Open(data []byte) ([]byte, error) {
	if !IsSealed(data) {
		return nil, errors.New("not a StockForge envelope")
	}
	gcm, err := newGCM()
	if err != nil {
		return nil, err
	}
	minimum := envelopeHeaderSize + gcm.NonceSize() + gcm.Overhead()
	if len(data) < minimum {
		return nil, errors.New("envelope is too short")
	}
	nonce := data[envelopeHeaderSize : envelopeHeaderSize+gcm.NonceSize()]
	ciphertext := data[envelopeHeaderSize+gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, fmt.Errorf("envelope decrypt: %w", err)
	}
	return plain, nil
}

// Unwrap opens a sealed file and returns legacy raw files unchanged.
func Unwrap(data []byte) ([]byte, error) {
	if !IsSealed(data) {
		return data, nil
	}
	return Open(data)
}

func newGCM() (cipher.AEAD, error) {
	block, err := aes.NewCipher(envelopeKey)
	if err != nil {
		return nil, fmt.Errorf("envelope cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("envelope gcm: %w", err)
	}
	return gcm, nil
}
