package licensekit

import (
	"encoding/json"
	"fmt"
	"strings"
)

// MachineMode is the hardware binding mode.
type MachineMode string

// Machine binding modes.
const (
	MachineModeNone     MachineMode = "none"
	MachineModeStrict   MachineMode = "strict"
	MachineModeFlexible MachineMode = "flexible"
)

// MachineComponent is one weighted hardware component in a flexible binding.
type MachineComponent struct {
	Kind   string `json:"kind"`
	Value  string `json:"value"`
	Weight uint32 `json:"weight"`
}

// MachineBinding binds a license to a machine.
type MachineBinding struct {
	Mode        MachineMode        `json:"mode"`
	ThresholdBP *uint32            `json:"threshold_bp,omitempty"`
	MachineID   *string            `json:"machine_id,omitempty"`
	Components  []MachineComponent `json:"components,omitempty"`
}

// Threshold returns the effective flexible threshold (default 70%).
func (b *MachineBinding) Threshold() uint32 {
	if b == nil || b.ThresholdBP == nil {
		return 7000
	}
	if *b.ThresholdBP > 10000 {
		return 10000
	}
	return *b.ThresholdBP
}

// Limits are the optional Sigil safety parameters. StockForge only uses
// `verify`, so these are carried for compatibility.
type Limits struct {
	MaxResets        *uint32 `json:"max_resets,omitempty"`
	MaxClockSkewSecs *int64  `json:"max_clock_skew_secs,omitempty"`
}

// Quota is one Sigil quota window.
type Quota struct {
	Total   *uint64 `json:"total,omitempty"`
	Daily   *uint64 `json:"daily,omitempty"`
	Weekly  *uint64 `json:"weekly,omitempty"`
	Monthly *uint64 `json:"monthly,omitempty"`
}

// QuotaRules groups global and per-module quotas.
type QuotaRules struct {
	Global  *Quota           `json:"global,omitempty"`
	Modules map[string]Quota `json:"modules,omitempty"`
}

// Payload is the signed JSON body of a .sigil license.
type Payload struct {
	Fmt       int             `json:"fmt"`
	LicenseID string          `json:"license_id"`
	Product   string          `json:"product"`
	IssuedAt  int64           `json:"issued_at"`
	NotBefore int64           `json:"not_before"`
	ExpiresAt *int64          `json:"expires_at,omitempty"`
	Modules   []string        `json:"modules"`
	Quotas    *QuotaRules     `json:"quotas,omitempty"`
	Machine   *MachineBinding `json:"machine,omitempty"`
	Limits    *Limits         `json:"limits,omitempty"`
	Metadata  json.RawMessage `json:"metadata,omitempty"`
}

// Metadata is the StockForge-specific signed metadata block.
type Metadata struct {
	Customer string          `json:"customer,omitempty"`
	Edition  string          `json:"edition,omitempty"`
	Limits   *MetadataLimits `json:"limits,omitempty"`
	Note     string          `json:"note,omitempty"`
}

// MetadataLimits carries the client-count entitlements.
type MetadataLimits struct {
	DesktopClients *int `json:"desktop_clients,omitempty"`
	MobileClients  *int `json:"mobile_clients,omitempty"`
}

// ParseMetadata decodes the optional metadata block. Unknown fields are kept
// by the raw payload but ignored here.
func (p *Payload) ParseMetadata() (Metadata, error) {
	var out Metadata
	if len(p.Metadata) == 0 || string(p.Metadata) == "null" {
		return out, nil
	}
	if err := json.Unmarshal(p.Metadata, &out); err != nil {
		return out, fmt.Errorf("metadata: %w", err)
	}
	return out, nil
}

// Module reports whether a signed module is present.
func (p *Payload) Module(name string) bool {
	for _, module := range p.Modules {
		if module == name {
			return true
		}
	}
	return false
}

// MultiMachine reports whether the license enables LAN/internet multi-machine
// operation. The signed `multi_machine` module is authoritative.
func (p *Payload) MultiMachine() bool {
	if p.Module("multi_machine") {
		return true
	}
	meta, err := p.ParseMetadata()
	return err == nil && strings.EqualFold(meta.Edition, "multi")
}

// MobileAllowed reports whether the mobile app is licensed.
func (p *Payload) MobileAllowed() bool {
	return p.Module("mobile_app")
}

// Edition returns "multi" or "single".
func (p *Payload) Edition() string {
	if p.MultiMachine() {
		return "multi"
	}
	return "single"
}

// ClientLimits returns the signed client-count entitlements with conservative
// defaults when the metadata block omits them.
func (p *Payload) ClientLimits() (desktop, mobile int) {
	desktop, mobile = 1, 0
	if p.MultiMachine() {
		desktop, mobile = 10, 5
	}
	meta, err := p.ParseMetadata()
	if err != nil || meta.Limits == nil {
		if !p.MobileAllowed() {
			mobile = 0
		}
		return desktop, mobile
	}
	if meta.Limits.DesktopClients != nil {
		desktop = *meta.Limits.DesktopClients
	}
	if meta.Limits.MobileClients != nil {
		mobile = *meta.Limits.MobileClients
	}
	if !p.MobileAllowed() {
		mobile = 0
	}
	if desktop < 0 {
		desktop = 0
	}
	if mobile < 0 {
		mobile = 0
	}
	return desktop, mobile
}

// Customer returns the signed customer name, if any.
func (p *Payload) Customer() string {
	meta, err := p.ParseMetadata()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(meta.Customer)
}

func isValidName(value string) bool {
	if value == "" || len(value) > 128 {
		return false
	}
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '_', r == '-', r == '.':
		default:
			return false
		}
	}
	return true
}

func isHex64(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, r := range value {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'f', r >= 'A' && r <= 'F':
		default:
			return false
		}
	}
	return true
}

// Validate mirrors the Sigil payload validation rules.
func (p *Payload) Validate() error {
	if p.Fmt != FormatVersion {
		return &Error{Code: CodeUnsupportedVersion, Message: fmt.Sprintf("unsupported payload fmt %d", p.Fmt)}
	}
	if !isValidName(p.LicenseID) {
		return invalidFormat("license_id must be 1..=128 chars of [A-Za-z0-9._-]")
	}
	if p.Product == "" || len(p.Product) > 128 {
		return invalidFormat("product must be 1..=128 chars")
	}
	if p.IssuedAt < 0 || p.NotBefore < 0 {
		return invalidFormat("timestamps must be non-negative")
	}
	if p.ExpiresAt != nil && *p.ExpiresAt <= p.NotBefore {
		return invalidFormat("expires_at must be greater than not_before")
	}

	seen := make(map[string]struct{}, len(p.Modules))
	for _, module := range p.Modules {
		if !isValidName(module) {
			return invalidFormat("invalid module name: %q", module)
		}
		if _, ok := seen[module]; ok {
			return invalidFormat("duplicate module: %s", module)
		}
		seen[module] = struct{}{}
	}

	if p.Machine != nil {
		switch p.Machine.Mode {
		case MachineModeNone, "":
			// no binding
		case MachineModeStrict:
			if p.Machine.MachineID == nil || !isHex64(*p.Machine.MachineID) {
				return invalidFormat("strict binding requires a 64-hex machine_id")
			}
		case MachineModeFlexible:
			if p.Machine.ThresholdBP != nil && *p.Machine.ThresholdBP > 10000 {
				return invalidFormat("threshold_bp must be <= 10000")
			}
			if len(p.Machine.Components) == 0 {
				return invalidFormat("flexible binding requires components")
			}
			positive := false
			for _, component := range p.Machine.Components {
				if !isValidName(component.Kind) {
					return invalidFormat("invalid machine component kind")
				}
				if component.Value == "" || len(component.Value) > 256 {
					return invalidFormat("invalid machine component value")
				}
				if component.Weight > 0 {
					positive = true
				}
			}
			if !positive {
				return invalidFormat("flexible binding requires positive component weights")
			}
		default:
			return invalidFormat("unknown machine mode: %q", p.Machine.Mode)
		}
	}
	return nil
}

// MarshalPayload encodes the payload deterministically for signing.
func MarshalPayload(payload *Payload) ([]byte, error) {
	if payload.Fmt == 0 {
		payload.Fmt = FormatVersion
	}
	if payload.Modules == nil {
		payload.Modules = []string{}
	}
	if err := payload.Validate(); err != nil {
		return nil, err
	}
	return json.Marshal(payload)
}

// DecodePayload decodes a signed payload without verifying it. Callers must
// verify the signature first.
func DecodePayload(raw []byte) (*Payload, error) {
	var payload Payload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, invalidFormat("decode payload: %v", err)
	}
	if err := payload.Validate(); err != nil {
		return nil, err
	}
	return &payload, nil
}
