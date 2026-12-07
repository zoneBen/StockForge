package licensekit

import (
	"crypto/ecdsa"
	"crypto/rand"
	"fmt"
	"math/big"

	"github.com/emmansun/gmsm/sm2"
	"github.com/emmansun/gmsm/sm3"
)

// DistID is the GM/T 0003 default distinguishing identifier used by Sigil.
const DistID = "1234567812345678"

// SignPayload signs payload bytes and returns the raw r||s signature.
func SignPayload(privateKey *sm2.PrivateKey, payload []byte) ([SignatureSize]byte, error) {
	var out [SignatureSize]byte
	if privateKey == nil {
		return out, &Error{Code: CodeCoreInternal, Message: "issuer private key is nil"}
	}
	digest, err := sm2.CalculateSM2Hash(&privateKey.PublicKey, payload, []byte(DistID))
	if err != nil {
		return out, &Error{Code: CodeCoreInternal, Message: fmt.Sprintf("sm2 hash: %v", err)}
	}
	r, s, err := sm2.Sign(rand.Reader, &privateKey.PrivateKey, digest)
	if err != nil {
		return out, &Error{Code: CodeCoreInternal, Message: fmt.Sprintf("sm2 sign: %v", err)}
	}
	r.FillBytes(out[:32])
	s.FillBytes(out[32:])
	return out, nil
}

// VerifyPayload verifies a raw r||s signature over the exact payload bytes.
func VerifyPayload(publicKey *ecdsa.PublicKey, payload, signature []byte) bool {
	if publicKey == nil || len(signature) != SignatureSize {
		return false
	}
	digest, err := sm2.CalculateSM2Hash(publicKey, payload, []byte(DistID))
	if err != nil {
		return false
	}
	r := new(big.Int).SetBytes(signature[:32])
	s := new(big.Int).SetBytes(signature[32:])
	return sm2.Verify(publicKey, digest, r, s)
}

// KeyID returns the first eight bytes of SM3(public SEC1 bytes).
func KeyID(publicSEC1 []byte) [KeyIDSize]byte {
	digest := sm3.Sum(publicSEC1)
	var out [KeyIDSize]byte
	copy(out[:], digest[:KeyIDSize])
	return out
}
