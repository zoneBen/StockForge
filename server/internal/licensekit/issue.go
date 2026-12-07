package licensekit

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/emmansun/gmsm/sm2"
)

// IssueOptions describes one license to issue.
type IssueOptions struct {
	// PrivateKey is the issuer key. PrivateKeyHex is used when this is nil.
	PrivateKey     *sm2.PrivateKey
	PrivateKeyHex  string
	LicenseID      string
	Product        string
	Customer       string
	Edition        string // single | multi
	Mobile         bool
	DesktopClients int
	MobileClients  int
	NotBefore      *int64
	ExpiresAt      *int64
	Machine        *MachineBinding
	Note           string
	// Now overrides the clock (tests).
	Now func() time.Time
}

// Issue builds, signs and serialises a .sigil license.
func Issue(opts IssueOptions) (*File, *Payload, error) {
	key := opts.PrivateKey
	if key == nil {
		parsed, err := ParsePrivateKeyHex(opts.PrivateKeyHex)
		if err != nil {
			return nil, nil, err
		}
		key = parsed
	}

	payload, err := BuildPayload(opts)
	if err != nil {
		return nil, nil, err
	}
	raw, err := MarshalPayload(payload)
	if err != nil {
		return nil, nil, err
	}
	signature, err := SignPayload(key, raw)
	if err != nil {
		return nil, nil, err
	}
	publicBytes, err := hex.DecodeString(PublicKeyHex(&key.PublicKey))
	if err != nil {
		return nil, nil, &Error{Code: CodeCoreInternal, Message: "encode issuer public key"}
	}
	keyID := KeyID(publicBytes)

	return &File{Payload: raw, Signature: signature, KeyID: keyID}, payload, nil
}

// BuildPayload validates and assembles the signed payload without signing it.
func BuildPayload(opts IssueOptions) (*Payload, error) {
	now := time.Now().UTC()
	if opts.Now != nil {
		now = opts.Now().UTC()
	}
	edition := strings.ToLower(strings.TrimSpace(opts.Edition))
	if edition == "" {
		edition = "single"
	}
	if edition != "single" && edition != "multi" {
		return nil, &Error{Code: CodeInvalidFormat, Message: "edition must be single or multi"}
	}
	desktop := opts.DesktopClients
	mobile := opts.MobileClients
	if desktop < 1 {
		return nil, &Error{Code: CodeInvalidFormat, Message: "desktop client limit must be >= 1"}
	}
	if mobile < 0 {
		return nil, &Error{Code: CodeInvalidFormat, Message: "client counts must be >= 0"}
	}
	if !opts.Mobile {
		mobile = 0
	}

	product := strings.TrimSpace(opts.Product)
	if product == "" {
		product = "stockforge"
	}
	licenseID := strings.TrimSpace(opts.LicenseID)
	if licenseID == "" {
		licenseID = generatedLicenseID(now)
	}

	modules := []string{"core"}
	if edition == "multi" {
		modules = append(modules, "multi_machine")
	}
	if opts.Mobile {
		modules = append(modules, "mobile_app")
	}

	issuedAt := now.Unix()
	notBefore := issuedAt
	if opts.NotBefore != nil {
		notBefore = *opts.NotBefore
	}
	if opts.ExpiresAt != nil && *opts.ExpiresAt <= notBefore {
		return nil, &Error{Code: CodeInvalidFormat, Message: "expires_at must be greater than not_before"}
	}

	machine := opts.Machine
	if machine == nil || machine.Mode == "" {
		machine = &MachineBinding{Mode: MachineModeNone}
	}

	maxResets := uint32(3)
	maxSkew := int64(300)
	metadata, err := marshalMetadata(Metadata{
		Customer: strings.TrimSpace(opts.Customer),
		Edition:  edition,
		Limits: &MetadataLimits{
			DesktopClients: &desktop,
			MobileClients:  &mobile,
		},
		Note: strings.TrimSpace(opts.Note),
	})
	if err != nil {
		return nil, err
	}

	payload := &Payload{
		Fmt:       FormatVersion,
		LicenseID: licenseID,
		Product:   product,
		IssuedAt:  issuedAt,
		NotBefore: notBefore,
		ExpiresAt: opts.ExpiresAt,
		Modules:   modules,
		Machine:   machine,
		Limits: &Limits{
			MaxResets:        &maxResets,
			MaxClockSkewSecs: &maxSkew,
		},
		Metadata: metadata,
	}
	if err := payload.Validate(); err != nil {
		return nil, err
	}
	return payload, nil
}

func marshalMetadata(metadata Metadata) ([]byte, error) {
	b, err := json.Marshal(metadata)
	if err != nil {
		return nil, &Error{Code: CodeCoreInternal, Message: fmt.Sprintf("encode metadata: %v", err)}
	}
	return b, nil
}

// StrictBinding builds a binding from a machine profile.
func StrictBinding(profile Profile) *MachineBinding {
	if strings.TrimSpace(profile.MachineID) == "" {
		return nil
	}
	id := strings.ToLower(strings.TrimSpace(profile.MachineID))
	return &MachineBinding{Mode: MachineModeStrict, MachineID: &id}
}

// FlexibleBinding builds a weighted binding from a machine profile.
func FlexibleBinding(profile Profile, thresholdBP uint32) *MachineBinding {
	components := make([]MachineComponent, 0, len(profile.Components))
	for _, component := range profile.Components {
		weight := componentWeight(component.Kind)
		if weight == 0 {
			continue
		}
		components = append(components, MachineComponent{
			Kind:   component.Kind,
			Value:  component.Value,
			Weight: weight,
		})
	}
	if len(components) == 0 {
		return nil
	}
	return &MachineBinding{
		Mode:        MachineModeFlexible,
		ThresholdBP: &thresholdBP,
		Components:  components,
	}
}

func componentWeight(kind string) uint32 {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "machine_id", "cpu":
		return 100
	case "mac", "disk":
		return 30
	default:
		return 0
	}
}

func generatedLicenseID(now time.Time) string {
	var random [4]byte
	_, _ = rand.Read(random[:])
	return fmt.Sprintf("SF-%s-%s", now.Format("20060102"), strings.ToUpper(hex.EncodeToString(random[:])))
}
