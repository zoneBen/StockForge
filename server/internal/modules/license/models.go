package license

import (
	"strconv"
	"time"
)

// Client types and statuses stored in sys_client.
const (
	ClientTypeDesktop = "desktop"
	ClientTypeMobile  = "mobile"

	ClientStatusPending  = "PENDING"
	ClientStatusApproved = "APPROVED"
	ClientStatusBlocked  = "BLOCKED"

	// ServerLocalClientID is the synthetic client used by requests from the
	// server host. It is always approved and is not counted against licensed
	// seats so an administrator can never be locked out of license management.
	ServerLocalClientID = "server-local"
)

// Signed license states exposed to clients.
const (
	StateValid           = "VALID"
	StateMissing         = "MISSING"
	StateExpired         = "EXPIRED"
	StateNotYetValid     = "NOT_YET_VALID"
	StateMachineMismatch = "MACHINE_MISMATCH"
	StateInvalid         = "INVALID"
	StateUntrustedKey    = "UNTRUSTED_KEY"
	StateBadSignature    = "BAD_SIGNATURE"
	StateCoreError       = "CORE_ERROR"
)

// Limits are the signed client-count entitlements.
type Limits struct {
	DesktopClients int `json:"desktop_clients"`
	MobileClients  int `json:"mobile_clients"`
}

// Counts summarise the client registry for the current tenant.
type Counts struct {
	DesktopApproved int `json:"desktop_approved"`
	MobileApproved  int `json:"mobile_approved"`
	DesktopPending  int `json:"desktop_pending"`
	MobilePending   int `json:"mobile_pending"`
}

// Status is the license state shown in the authorization management UI.
type LicenseStatus struct {
	State          string    `json:"state"`
	Valid          bool      `json:"valid"`
	EditionKnown   bool      `json:"edition_known"`
	Code           string    `json:"code,omitempty"`
	Message        string    `json:"message,omitempty"`
	LicenseID      string    `json:"license_id,omitempty"`
	Product        string    `json:"product,omitempty"`
	Customer       string    `json:"customer,omitempty"`
	Edition        string    `json:"edition"`
	Modules        []string  `json:"modules"`
	MobileAllowed  bool      `json:"mobile_allowed"`
	NotBefore      int64     `json:"not_before,omitempty"`
	ExpiresAt      *int64    `json:"expires_at,omitempty"`
	MachineMode    string    `json:"machine_mode"`
	MachineScoreBP int       `json:"machine_score_bp"`
	MachineCode    string    `json:"machine_code"`
	MachineOS      string    `json:"machine_os"`
	MachineArch    string    `json:"machine_arch"`
	Limits         Limits    `json:"limits"`
	Counts         Counts    `json:"counts"`
	VerifiedAt     time.Time `json:"verified_at"`
	CorePinned     bool      `json:"core_pinned"`
	IssuerKeyID    string    `json:"issuer_key_id,omitempty"`
}

// Client is one registered desktop or mobile installation.
type Client struct {
	ID          int64      `json:"id"`
	TenantID    int64      `json:"-"`
	ClientID    string     `json:"client_id"`
	Type        string     `json:"type"`
	Name        string     `json:"name"`
	Status      string     `json:"status"`
	AppVersion  string     `json:"app_version"`
	OS          string     `json:"os"`
	FirstIP     string     `json:"first_ip"`
	LastIP      string     `json:"last_ip"`
	FirstSeenAt time.Time  `json:"first_seen_at"`
	LastSeenAt  time.Time  `json:"last_seen_at"`
	ApprovedAt  *time.Time `json:"approved_at,omitempty"`
	ApprovedBy  *int64     `json:"approved_by,omitempty"`
	BlockedAt   *time.Time `json:"blocked_at,omitempty"`
	BlockedBy   *int64     `json:"blocked_by,omitempty"`
	// Loopback is derived from the current request and never persisted.
	Loopback bool `json:"-"`
}

// ClientDTO is the wire representation. Snowflake ids are strings so
// JavaScript clients never lose precision above Number.MAX_SAFE_INTEGER.
type ClientDTO struct {
	ID          string     `json:"id"`
	ClientID    string     `json:"client_id"`
	Type        string     `json:"type"`
	Name        string     `json:"name"`
	Status      string     `json:"status"`
	AppVersion  string     `json:"app_version"`
	OS          string     `json:"os"`
	FirstIP     string     `json:"first_ip"`
	LastIP      string     `json:"last_ip"`
	FirstSeenAt time.Time  `json:"first_seen_at"`
	LastSeenAt  time.Time  `json:"last_seen_at"`
	ApprovedAt  *time.Time `json:"approved_at,omitempty"`
	BlockedAt   *time.Time `json:"blocked_at,omitempty"`
}

// DTO converts an internal client row to the wire shape.
func (c *Client) DTO() ClientDTO {
	if c == nil {
		return ClientDTO{}
	}
	return ClientDTO{
		ID:          strconv.FormatInt(c.ID, 10),
		ClientID:    c.ClientID,
		Type:        c.Type,
		Name:        c.Name,
		Status:      c.Status,
		AppVersion:  c.AppVersion,
		OS:          c.OS,
		FirstIP:     c.FirstIP,
		LastIP:      c.LastIP,
		FirstSeenAt: c.FirstSeenAt,
		LastSeenAt:  c.LastSeenAt,
		ApprovedAt:  c.ApprovedAt,
		BlockedAt:   c.BlockedAt,
	}
}

// ClientList is the registry list response.
type ClientList struct {
	Items  []ClientDTO `json:"items"`
	Counts Counts      `json:"counts"`
}

// RegisterInput is one client heartbeat from the HTTP middleware.
type RegisterInput struct {
	TenantID   int64
	ClientID   string
	Type       string
	Name       string
	AppVersion string
	OS         string
	IP         string
	Loopback   bool
}

// MachineInfo is the machine-code export.
type MachineInfo struct {
	MachineCode string `json:"machine_code"`
	OS          string `json:"os"`
	Arch        string `json:"arch"`
	Profile     any    `json:"profile"`
}

// LicenseExport is the base64-encoded current license file.
type LicenseExport struct {
	FileName      string `json:"file_name"`
	LicenseBase64 string `json:"license_base64"`
}

// MachineFile is the encrypted machine profile exported to the issuer.
type MachineFile struct {
	FileName      string `json:"file_name"`
	ContentBase64 string `json:"content_base64"`
}

// ImportRequest carries a new license file.
type ImportRequest struct {
	Body struct {
		LicenseBase64 string `json:"license_base64" required:"true" doc:"Base64 .sigil file"`
	}
}

// ClientActionRequest identifies one registered client.
type ClientActionRequest struct {
	ID string `path:"id" doc:"Registered client id"`
}

// ListClientsRequest filters the registry.
type ListClientsRequest struct {
	Status string `query:"status" doc:"PENDING, APPROVED or BLOCKED"`
	Type   string `query:"type" doc:"desktop or mobile"`
}
