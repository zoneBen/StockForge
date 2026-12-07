// Package assets embeds the Sigil core and its pinned trust configuration.
package assets

import _ "embed"

// CoreWasm is the Sigil core used for license verification. It trusts the
// issuer public key below and has no Wasm imports (pure computation).
//
//go:embed sigil_core.wasm
var CoreWasm []byte

const (
	// CoreSM3 pins the embedded core binary. A mismatch is fatal so a replaced
	// or corrupted core can never be used.
	CoreSM3 = "5096a569159a3a3e9052409463771e7ba44f3761d2059965cc292d6ac7b0dc8d"

	// DefaultIssuerPublicKey is the SEC1 uncompressed SM2 public key compiled
	// into CoreWasm. The private key is held offline by the vendor; the
	// standalone issuer GUI signs licenses with it.
	DefaultIssuerPublicKey = "04039d0bd7f4de1d80042a14e4f77a358ad7123230263bc3422ddb57e31feda112a0fd9e61dfe044c20b36b497ebc084394631315bc46ef9871cc50647ec6c0472"

	// DefaultIssuerKeyID is SM3(DefaultIssuerPublicKey)[0..8].
	DefaultIssuerKeyID = "429ad1bcd6cfa1c3"
)
