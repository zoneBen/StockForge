// Package notify implements the notification/event centre: it consumes the
// immutable audit stream, records events according to per-event rules and
// broadcasts in-app notifications (database inbox + WebSocket push). SMS and
// WeCom delivery sit behind the Channel abstraction but are not wired to real
// providers in this phase.
package notify

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Permissions for the notification centre.
const (
	PermView   = "system.notification.view"
	PermManage = "system.notification.manage"
)

// Notification kinds.
const (
	KindEvent  = "EVENT"
	KindSystem = "SYSTEM"
)

// Severity values stored in rules/events/notifications.
const (
	SeverityInfo     = "INFO"
	SeveritySuccess  = "SUCCESS"
	SeverityWarning  = "WARNING"
	SeverityError    = "ERROR"
	SeverityCritical = "CRITICAL"
)

// Channel types understood by the registry.
const (
	ChannelTypeInApp      = "INAPP"
	ChannelTypeSMSAliyun  = "SMS_ALIYUN"
	ChannelTypeSMSTencent = "SMS_TENCENT"
	ChannelTypeWeCom      = "WECOM"
	ChannelTypeWebhook    = "WEBHOOK"
)

// Default channel code seeded in 00022_notifications.sql.
const DefaultChannelCode = "inapp"

// ErrAlreadyProcessed means another worker already broadcast the event.
var ErrAlreadyProcessed = fmt.Errorf("event already processed")

// Recipients is the rule recipient selector stored as JSON:
// {"all":true} or {"user_ids":["1","2"]}.
type Recipients struct {
	All     bool     `json:"all,omitempty"`
	UserIDs []string `json:"user_ids,omitempty"`
}

// UnmarshalJSON accepts user_ids as strings or JSON numbers so hand-written
// config and API clients both work.
func (r *Recipients) UnmarshalJSON(data []byte) error {
	var raw struct {
		All     bool  `json:"all"`
		UserIDs []any `json:"user_ids"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	r.All = raw.All
	r.UserIDs = r.UserIDs[:0]
	for _, v := range raw.UserIDs {
		if s := anyIDString(v); s != "" {
			r.UserIDs = append(r.UserIDs, s)
		}
	}
	return nil
}

// IntIDs parses, de-duplicates and drops invalid/negative user ids.
func (r Recipients) IntIDs() []int64 {
	if len(r.UserIDs) == 0 {
		return nil
	}
	seen := make(map[int64]struct{}, len(r.UserIDs))
	out := make([]int64, 0, len(r.UserIDs))
	for _, raw := range r.UserIDs {
		id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
		if err != nil || id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// Normalize trims user ids and clears both selectors when neither is usable.
func (r Recipients) Normalize() Recipients {
	if r.All {
		return Recipients{All: true}
	}
	ids := r.IntIDs()
	out := Recipients{UserIDs: make([]string, 0, len(ids))}
	for _, id := range ids {
		out.UserIDs = append(out.UserIDs, strconv.FormatInt(id, 10))
	}
	return out
}

func anyIDString(v any) string {
	switch n := v.(type) {
	case string:
		return strings.TrimSpace(n)
	case float64:
		if n <= 0 || n != float64(int64(n)) {
			return ""
		}
		return strconv.FormatInt(int64(n), 10)
	case json.Number:
		return n.String()
	case int64:
		if n <= 0 {
			return ""
		}
		return strconv.FormatInt(n, 10)
	case int:
		if n <= 0 {
			return ""
		}
		return strconv.Itoa(n)
	default:
		return ""
	}
}

// Rule controls one event key. An absent row behaves like DefaultRuleFor.
type Rule struct {
	TenantID         int64
	EventKey         string
	RecordEnabled    bool
	BroadcastEnabled bool
	Recipients       Recipients
	Channels         []string
	TitleTemplate    string
	BodyTemplate     string
	Severity         string
	UpdatedAt        *time.Time
}

// RuleDefaults is the immutable catalogue default shown to admins.
type RuleDefaults struct {
	RecordEnabled    bool       `json:"record_enabled"`
	BroadcastEnabled bool       `json:"broadcast_enabled"`
	Recipients       Recipients `json:"recipients"`
	Channels         []string   `json:"channels"`
	TitleTemplate    string     `json:"title_template"`
	BodyTemplate     string     `json:"body_template"`
	Severity         string     `json:"severity"`
}

// RuleDTO is one catalogue entry merged with the tenant override.
type RuleDTO struct {
	EventKey         string       `json:"event_key"`
	EntityType       string       `json:"entity_type"`
	Action           string       `json:"action"`
	Label            string       `json:"label"`
	Description      string       `json:"description,omitempty"`
	RecordEnabled    bool         `json:"record_enabled"`
	BroadcastEnabled bool         `json:"broadcast_enabled"`
	Recipients       Recipients   `json:"recipients"`
	Channels         []string     `json:"channels"`
	TitleTemplate    string       `json:"title_template"`
	BodyTemplate     string       `json:"body_template"`
	Severity         string       `json:"severity"`
	Defaults         RuleDefaults `json:"defaults"`
	UpdatedAt        *string      `json:"updated_at,omitempty"`
}

// RuleListDTO is GET /notification-rules.
type RuleListDTO struct {
	CatalogVersion int       `json:"catalog_version"`
	Items          []RuleDTO `json:"items"`
}

// RuleUpdate is PUT /notification-rules/{eventKey}. Empty templates keep the
// catalogue defaults.
type RuleUpdate struct {
	RecordEnabled    bool       `json:"record_enabled"`
	BroadcastEnabled bool       `json:"broadcast_enabled"`
	Recipients       Recipients `json:"recipients"`
	Channels         []string   `json:"channels"`
	TitleTemplate    string     `json:"title_template,omitempty"`
	BodyTemplate     string     `json:"body_template,omitempty"`
	Severity         string     `json:"severity,omitempty"`
}

// ChannelConfig is one sys_notification_channel row.
type ChannelConfig struct {
	TenantID  int64
	Code      string
	Type      string
	Name      string
	Enabled   bool
	Config    map[string]any
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ChannelDTO masks secret values before returning the channel to clients.
type ChannelDTO struct {
	Code       string         `json:"code"`
	Type       string         `json:"type"`
	Name       string         `json:"name"`
	Enabled    bool           `json:"enabled"`
	Configured bool           `json:"configured"`
	Config     map[string]any `json:"config"`
	CreatedAt  string         `json:"created_at"`
	UpdatedAt  string         `json:"updated_at"`
}

// ChannelUpdate is PUT /notification-channels/{code}.
type ChannelUpdate struct {
	Name    string         `json:"name,omitempty"`
	Enabled bool           `json:"enabled"`
	Config  map[string]any `json:"config,omitempty"`
}

// DeliveryStatus is stored per recipient/channel in recipient.channels.
type DeliveryStatus struct {
	Status   string `json:"status"` // DELIVERED / FAILED / SKIPPED / PENDING
	Error    string `json:"error,omitempty"`
	Attempts int    `json:"attempts,omitempty"`
	At       string `json:"at,omitempty"`
}

// Notification is one sys_notification row.
type Notification struct {
	ID        int64
	TenantID  int64
	EventID   int64
	Kind      string
	Title     string
	Body      string
	Link      string
	Severity  string
	CreatedAt time.Time
}

// Recipient identifies one notification recipient.
type Recipient struct {
	UserID      int64
	DisplayName string
}

// NotificationDTO is the client-facing notification.
type NotificationDTO struct {
	ID          string  `json:"id"`
	EventID     *string `json:"event_id,omitempty"`
	Kind        string  `json:"kind"`
	Title       string  `json:"title"`
	Body        string  `json:"body"`
	Link        string  `json:"link,omitempty"`
	Severity    string  `json:"severity"`
	CreatedAt   string  `json:"created_at"`
	DeliveredAt *string `json:"delivered_at,omitempty"`
	ReadAt      *string `json:"read_at,omitempty"`
	Unread      bool    `json:"unread"`
}

// UnreadCountDTO is GET /notifications/unread-count.
type UnreadCountDTO struct {
	Count int64 `json:"count"`
}

// ReadAllDTO is POST /notifications/read-all.
type ReadAllDTO struct {
	Updated int64 `json:"updated"`
}

// TicketDTO is POST /ws-ticket.
type TicketDTO struct {
	Ticket    string `json:"ticket"`
	ExpiresAt string `json:"expires_at"`
	ExpiresIn int    `json:"expires_in"`
}

// AuditRow is one joined sys_audit_log row.
type AuditRow struct {
	ID         int64
	TenantID   int64
	UserID     int64
	ActorName  string
	Action     string
	EntityType string
	EntityID   int64
	BeforeJSON []byte
	AfterJSON  []byte
	CreatedAt  time.Time
}

// Payload returns after_json when present, otherwise before_json (updates and
// deletes are still useful for notification text).
func (a AuditRow) Payload() []byte {
	if len(a.AfterJSON) > 0 {
		return a.AfterJSON
	}
	return a.BeforeJSON
}

// EventRecord is one sys_event row.
type EventRecord struct {
	ID            int64
	TenantID      int64
	EventKey      string
	EntityType    string
	EntityID      int64
	Action        string
	ActorID       int64
	ActorName     string
	Summary       string
	Payload       []byte
	SourceAuditID int64
	CreatedAt     time.Time
	ProcessedAt   *time.Time
}

// EventDTO is the admin event list payload.
type EventDTO struct {
	ID            string         `json:"id"`
	EventKey      string         `json:"event_key"`
	EntityType    string         `json:"entity_type"`
	EntityID      *string        `json:"entity_id,omitempty"`
	Action        string         `json:"action"`
	ActorID       *string        `json:"actor_id,omitempty"`
	ActorName     string         `json:"actor_name,omitempty"`
	Summary       string         `json:"summary,omitempty"`
	Payload       map[string]any `json:"payload,omitempty"`
	SourceAuditID *string        `json:"source_audit_id,omitempty"`
	CreatedAt     string         `json:"created_at"`
	ProcessedAt   *string        `json:"processed_at,omitempty"`
}

// EventFilter filters GET /notification-events.
type EventFilter struct {
	EventKey   string
	EntityType string
	Action     string
	ActorID    int64
}

func idString(v int64) string { return strconv.FormatInt(v, 10) }

func idStringPtr(v int64) *string {
	if v <= 0 {
		return nil
	}
	s := idString(v)
	return &s
}

func timeString(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func timeStringPtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := timeString(*t)
	return &s
}

func nullableTimeString(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	s := timeString(t)
	return &s
}

func validSeverity(v string) bool {
	switch v {
	case SeverityInfo, SeveritySuccess, SeverityWarning, SeverityError, SeverityCritical:
		return true
	}
	return false
}

func normalizeSeverity(v string) string {
	s := strings.ToUpper(strings.TrimSpace(v))
	if !validSeverity(s) {
		return SeverityInfo
	}
	return s
}
