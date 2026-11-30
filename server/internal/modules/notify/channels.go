package notify

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// MaskValue is returned instead of secret config values.
const MaskValue = "******"

var (
	// ErrChannelDisabled means the tenant disabled the channel.
	ErrChannelDisabled = errors.New("通知渠道未启用")
	// ErrChannelNotConfigured means required provider settings are missing.
	ErrChannelNotConfigured = errors.New("通知渠道未配置")
	// ErrChannelNotWired means the provider adapter exists but is not connected
	// to a real HTTP provider in this phase.
	ErrChannelNotWired = errors.New("通知渠道尚未接入")
)

// Channel delivers one notification to one recipient over one transport.
type Channel interface {
	Send(ctx context.Context, n Notification, r Recipient, cfg ChannelConfig) error
}

// ChannelRegistry resolves a channel implementation by type.
type ChannelRegistry struct {
	mu       sync.RWMutex
	channels map[string]Channel
}

// NewChannelRegistry builds an empty registry.
func NewChannelRegistry() *ChannelRegistry {
	return &ChannelRegistry{channels: map[string]Channel{}}
}

// Register adds/replaces one implementation.
func (r *ChannelRegistry) Register(typ string, ch Channel) {
	if r == nil || ch == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.channels[strings.ToUpper(strings.TrimSpace(typ))] = ch
}

// Get returns the implementation for a type.
func (r *ChannelRegistry) Get(typ string) (Channel, bool) {
	if r == nil {
		return nil, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	ch, ok := r.channels[strings.ToUpper(strings.TrimSpace(typ))]
	return ch, ok
}

// Types returns registered types in stable order.
func (r *ChannelRegistry) Types() []string {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.channels))
	for typ := range r.channels {
		out = append(out, typ)
	}
	sort.Strings(out)
	return out
}

// NewDefaultRegistry wires the in-app channel and the not-yet-connected
// provider adapters.
func NewDefaultRegistry(hub *Hub) *ChannelRegistry {
	r := NewChannelRegistry()
	r.Register(ChannelTypeInApp, InAppChannel{Hub: hub})
	r.Register(ChannelTypeSMSAliyun, providerStub{typ: ChannelTypeSMSAliyun, required: []string{
		"access_key_id", "access_key_secret", "sign_name", "template_code",
	}})
	r.Register(ChannelTypeSMSTencent, providerStub{typ: ChannelTypeSMSTencent, required: []string{
		"secret_id", "secret_key", "sdk_app_id", "sign_name", "template_id",
	}})
	r.Register(ChannelTypeWeCom, providerStub{typ: ChannelTypeWeCom, required: []string{
		"corp_id", "agent_id", "secret",
	}})
	r.Register(ChannelTypeWebhook, providerStub{typ: ChannelTypeWebhook, required: []string{"url"}})
	return r
}

// InAppChannel writes notifications to live WebSocket connections. The
// database inbox row is created by the service before delivery, so a user with
// no live socket still sees the notification on next load.
type InAppChannel struct {
	Hub *Hub
}

// Send pushes one notification over the user's WebSocket connections.
func (c InAppChannel) Send(_ context.Context, n Notification, r Recipient, cfg ChannelConfig) error {
	if !cfg.Enabled {
		return ErrChannelDisabled
	}
	if c.Hub == nil {
		return fmt.Errorf("%w：站内通知推送未初始化", ErrChannelNotWired)
	}
	c.Hub.PublishNotification(n.TenantID, r.UserID, toNotificationDTO(NotificationDTO{
		ID:        idString(n.ID),
		EventID:   idStringPtr(n.EventID),
		Title:     n.Title,
		Body:      n.Body,
		Link:      n.Link,
		Severity:  n.Severity,
		CreatedAt: timeString(n.CreatedAt),
		Kind:      n.Kind,
		Unread:    true,
	}))
	return nil
}

// providerStub validates configuration and reports that the provider is not
// wired. This keeps the abstraction complete without making network calls.
type providerStub struct {
	typ      string
	required []string
}

func (p providerStub) Send(_ context.Context, _ Notification, _ Recipient, cfg ChannelConfig) error {
	if !cfg.Enabled {
		return ErrChannelDisabled
	}
	if err := ValidateChannelConfig(p.typ, cfg.Config, true); err != nil {
		return fmt.Errorf("%w：%v", ErrChannelNotConfigured, err)
	}
	return fmt.Errorf("%w：%s 首期仅支持站内通知", ErrChannelNotWired, p.typ)
}

// ValidateChannelConfig checks required keys when a channel is enabled.
func ValidateChannelConfig(typ string, config map[string]any, enabled bool) error {
	if !enabled {
		return nil
	}
	for _, key := range requiredConfigKeys(strings.ToUpper(strings.TrimSpace(typ))) {
		value, ok := config[key]
		if !ok || stringValue(value) == "" {
			return fmt.Errorf("缺少字段 %s", key)
		}
	}
	return nil
}

func requiredConfigKeys(typ string) []string {
	switch typ {
	case ChannelTypeSMSAliyun:
		return []string{"access_key_id", "access_key_secret", "sign_name", "template_code"}
	case ChannelTypeSMSTencent:
		return []string{"secret_id", "secret_key", "sdk_app_id", "sign_name", "template_id"}
	case ChannelTypeWeCom:
		return []string{"corp_id", "agent_id", "secret"}
	case ChannelTypeWebhook:
		return []string{"url"}
	default:
		return nil
	}
}

// BuiltinChannels returns the channels the product knows about, including
// providers that are not configured yet.
func BuiltinChannels() []ChannelConfig {
	return []ChannelConfig{
		{Code: "inapp", Type: ChannelTypeInApp, Name: "站内通知", Enabled: true, Config: map[string]any{}},
		{Code: "sms_aliyun", Type: ChannelTypeSMSAliyun, Name: "阿里云短信", Config: map[string]any{}},
		{Code: "sms_tencent", Type: ChannelTypeSMSTencent, Name: "腾讯云短信", Config: map[string]any{}},
		{Code: "wecom", Type: ChannelTypeWeCom, Name: "企业微信", Config: map[string]any{}},
		{Code: "webhook", Type: ChannelTypeWebhook, Name: "Webhook", Config: map[string]any{}},
	}
}

// MergeChannelRows overlays stored rows on the builtin catalogue.
func MergeChannelRows(rows []ChannelConfig) []ChannelConfig {
	byCode := map[string]ChannelConfig{}
	for _, builtin := range BuiltinChannels() {
		byCode[builtin.Code] = builtin
	}
	for _, row := range rows {
		code := strings.TrimSpace(row.Code)
		if code == "" {
			continue
		}
		if row.Config == nil {
			row.Config = map[string]any{}
		}
		byCode[code] = row
	}
	codes := make([]string, 0, len(byCode))
	for code := range byCode {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	out := make([]ChannelConfig, 0, len(codes))
	for _, code := range codes {
		out = append(out, byCode[code])
	}
	return out
}

// ChannelConfigured reports whether the adapter has all required settings.
func ChannelConfigured(typ string, config map[string]any) bool {
	return ValidateChannelConfig(typ, config, true) == nil
}

// MaskChannelConfig returns a deep copy with secret values replaced.
func MaskChannelConfig(config map[string]any) map[string]any {
	return maskMap(config)
}

func maskMap(in map[string]any) map[string]any {
	if in == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		if isSecretKey(k) {
			if stringValue(v) != "" {
				out[k] = MaskValue
			} else {
				out[k] = ""
			}
			continue
		}
		if nested, ok := v.(map[string]any); ok {
			out[k] = maskMap(nested)
			continue
		}
		out[k] = v
	}
	return out
}

func isSecretKey(key string) bool {
	k := strings.ToLower(strings.TrimSpace(key))
	if k == "" {
		return false
	}
	for _, marker := range []string{
		"secret", "password", "passwd", "token", "private_key", "privatekey",
		"api_key", "apikey", "access_key",
	} {
		if strings.Contains(k, marker) {
			return true
		}
	}
	return false
}

// IsMaskValue reports whether a value is the placeholder returned by GET.
func IsMaskValue(v any) bool {
	s := stringValue(v)
	return s == MaskValue || s == "***"
}

// MergeChannelConfig applies an update while preserving secret values the
// client echoed back as ******.
func MergeChannelConfig(existing, incoming map[string]any) map[string]any {
	out := make(map[string]any, len(existing)+len(incoming))
	for k, v := range existing {
		out[k] = v
	}
	for k, v := range incoming {
		if IsMaskValue(v) {
			continue
		}
		if isSecretKey(k) && stringValue(v) == "" {
			continue
		}
		out[k] = v
	}
	return out
}

func toNotificationDTO(in NotificationDTO) NotificationDTO {
	if in.Kind == "" {
		in.Kind = KindEvent
	}
	if in.Severity == "" {
		in.Severity = SeverityInfo
	}
	return in
}
