package notify

import (
	"context"
	"sort"
	"strings"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/httpx"
)

func (s *Service) Rules(ctx context.Context, tenantID int64) (*RuleListDTO, error) {
	if s == nil || s.store == nil {
		return nil, apperr.Internal("通知服务未配置")
	}
	if err := s.ensureDefaultRules(ctx, tenantID); err != nil {
		return nil, apperr.Internal("通知规则初始化失败").WithCause(err)
	}
	overrides, err := s.store.ListRules(ctx, tenantID)
	if err != nil {
		return nil, apperr.Internal("通知规则加载失败").WithCause(err)
	}
	items := make([]RuleDTO, 0, len(catalogOrder)+len(overrides))
	seen := map[string]struct{}{}
	for _, def := range Catalog() {
		seen[def.Key] = struct{}{}
		rule := DefaultRuleFor(def.Key)
		if override, ok := overrides[def.Key]; ok {
			rule = mergeRule(rule, override)
		}
		items = append(items, toRuleDTO(def, rule))
	}
	var extras []string
	for key := range overrides {
		if _, ok := seen[key]; !ok {
			extras = append(extras, key)
		}
	}
	sort.Strings(extras)
	for _, key := range extras {
		rule := mergeRule(DefaultRuleFor(key), overrides[key])
		items = append(items, toRuleDTO(LookupEventKey(key), rule))
	}
	return &RuleListDTO{CatalogVersion: RuleCatalogVersion, Items: items}, nil
}

func (s *Service) ensureDefaultRules(ctx context.Context, tenantID int64) error {
	rules := make([]Rule, 0, len(catalogOrder))
	for _, def := range catalogOrder {
		rule := DefaultRuleFor(def.Key)
		rule.TenantID = tenantID
		rules = append(rules, rule)
	}
	return s.store.EnsureRules(ctx, rules)
}

// UpdateRule upserts one event rule.
func (s *Service) UpdateRule(ctx context.Context, tenantID int64, key string, in RuleUpdate) (*RuleDTO, error) {
	if s == nil || s.store == nil {
		return nil, apperr.Internal("通知服务未配置")
	}
	key = strings.TrimSpace(key)
	if len(key) > 96 {
		return nil, apperr.Validation("event_key 长度不能超过 96")
	}
	entityType, action, ok := splitEventKey(key)
	if !ok {
		return nil, apperr.Validation("event_key 必须以 entity.ACTION 结尾")
	}
	key = EventKey(entityType, action)
	if len(key) > 96 {
		return nil, apperr.Validation("event_key 长度不能超过 96")
	}
	if title := strings.TrimSpace(in.TitleTemplate); len([]rune(title)) > 255 {
		return nil, apperr.Validation("title_template 不能超过 255 个字符")
	}
	if len([]rune(strings.TrimSpace(in.BodyTemplate))) > 10000 {
		return nil, apperr.Validation("body_template 不能超过 10000 个字符")
	}
	if severity := strings.TrimSpace(in.Severity); severity != "" && !validSeverity(strings.ToUpper(severity)) {
		return nil, apperr.Validation("severity 只能是 INFO / SUCCESS / WARNING / ERROR / CRITICAL")
	}
	def := LookupEventKey(key)
	rule := DefaultRuleFor(key)
	rule.TenantID = tenantID
	if existing, err := s.store.GetRule(ctx, tenantID, key); err != nil {
		return nil, apperr.Internal("通知规则加载失败").WithCause(err)
	} else if existing != nil {
		rule = mergeRule(rule, *existing)
	}
	rule.TenantID = tenantID
	rule.EventKey = key
	rule.RecordEnabled = in.RecordEnabled
	rule.BroadcastEnabled = in.BroadcastEnabled
	rule.Recipients = in.Recipients.Normalize()
	if in.Channels != nil {
		channels := normalizeChannelCodes(in.Channels)
		if len(channels) > 0 {
			known := s.channelMap(ctx, tenantID)
			for _, code := range channels {
				if _, ok := known[code]; !ok {
					return nil, apperr.Validation("未知通知渠道：" + code)
				}
			}
		}
		rule.Channels = channels
	}
	if strings.TrimSpace(in.TitleTemplate) != "" {
		rule.TitleTemplate = strings.TrimSpace(in.TitleTemplate)
	}
	if strings.TrimSpace(in.BodyTemplate) != "" {
		rule.BodyTemplate = strings.TrimSpace(in.BodyTemplate)
	}
	if strings.TrimSpace(in.Severity) != "" {
		rule.Severity = normalizeSeverity(in.Severity)
	}
	if rule.Channels == nil {
		rule.Channels = append([]string(nil), def.DefaultChannels...)
	}
	if rule.TitleTemplate == "" {
		rule.TitleTemplate = def.TitleTemplate
	}
	if rule.BodyTemplate == "" {
		rule.BodyTemplate = def.BodyTemplate
	}
	if err := s.store.UpsertRule(ctx, rule); err != nil {
		return nil, apperr.Internal("通知规则保存失败").WithCause(err)
	}
	saved, err := s.store.GetRule(ctx, tenantID, key)
	if err != nil {
		return nil, apperr.Internal("通知规则加载失败").WithCause(err)
	}
	if saved != nil {
		rule = mergeRule(rule, *saved)
	}
	dto := toRuleDTO(def, rule)
	return &dto, nil
}

func mergeRule(base, override Rule) Rule {
	out := base
	if override.EventKey != "" {
		out.EventKey = override.EventKey
	}
	out.RecordEnabled = override.RecordEnabled
	out.BroadcastEnabled = override.BroadcastEnabled
	out.Recipients = override.Recipients
	if override.Channels != nil {
		out.Channels = append([]string(nil), override.Channels...)
	}
	if strings.TrimSpace(override.TitleTemplate) != "" {
		out.TitleTemplate = override.TitleTemplate
	}
	if strings.TrimSpace(override.BodyTemplate) != "" {
		out.BodyTemplate = override.BodyTemplate
	}
	if strings.TrimSpace(override.Severity) != "" {
		out.Severity = normalizeSeverity(override.Severity)
	}
	out.UpdatedAt = override.UpdatedAt
	return out
}

func toRuleDTO(def EventDef, rule Rule) RuleDTO {
	return RuleDTO{
		EventKey:         def.Key,
		EntityType:       def.EntityType,
		Action:           def.Action,
		Label:            def.Label,
		Description:      def.Description,
		RecordEnabled:    rule.RecordEnabled,
		BroadcastEnabled: rule.BroadcastEnabled,
		Recipients:       rule.Recipients,
		Channels:         append([]string(nil), rule.Channels...),
		TitleTemplate:    firstNonEmpty(rule.TitleTemplate, def.TitleTemplate),
		BodyTemplate:     firstNonEmpty(rule.BodyTemplate, def.BodyTemplate),
		Severity:         normalizeSeverity(firstNonEmpty(rule.Severity, def.Severity)),
		Defaults: RuleDefaults{
			RecordEnabled:    def.DefaultRecordEnabled,
			BroadcastEnabled: def.DefaultBroadcastEnabled,
			Recipients:       def.DefaultRecipients,
			Channels:         append([]string(nil), def.DefaultChannels...),
			TitleTemplate:    def.TitleTemplate,
			BodyTemplate:     def.BodyTemplate,
			Severity:         def.Severity,
		},
		UpdatedAt: timeStringPtr(rule.UpdatedAt),
	}
}

// Channels returns the tenant channel catalogue with masked secrets.
func (s *Service) Channels(ctx context.Context, tenantID int64) ([]ChannelDTO, error) {
	if s == nil || s.store == nil {
		return nil, apperr.Internal("通知服务未配置")
	}
	rows, err := s.store.ListChannels(ctx, tenantID)
	if err != nil {
		return nil, apperr.Internal("通知渠道加载失败").WithCause(err)
	}
	if len(rows) == 0 {
		if err := s.store.SeedDefaultChannels(ctx, tenantID); err != nil {
			return nil, apperr.Internal("通知渠道初始化失败").WithCause(err)
		}
		rows, err = s.store.ListChannels(ctx, tenantID)
		if err != nil {
			return nil, apperr.Internal("通知渠道加载失败").WithCause(err)
		}
	}
	merged := MergeChannelRows(rows)
	out := make([]ChannelDTO, 0, len(merged))
	for _, cfg := range merged {
		cfg.TenantID = tenantID
		out = append(out, toChannelDTO(cfg))
	}
	return out, nil
}

// UpdateChannel upserts a channel and its non-secret config.
func (s *Service) UpdateChannel(ctx context.Context, tenantID int64, code string, in ChannelUpdate) (*ChannelDTO, error) {
	if s == nil || s.store == nil {
		return nil, apperr.Internal("通知服务未配置")
	}
	code = strings.ToLower(strings.TrimSpace(code))
	if code == "" || len(code) > 48 || !channelCodeRE.MatchString(code) {
		return nil, apperr.Validation("渠道编码只能包含小写字母、数字和下划线，且不超过 48 个字符")
	}
	existing, err := s.store.GetChannel(ctx, tenantID, code)
	if err != nil {
		return nil, apperr.Internal("通知渠道加载失败").WithCause(err)
	}
	if existing == nil {
		for _, builtin := range BuiltinChannels() {
			if builtin.Code == code {
				builtin.TenantID = tenantID
				existing = &builtin
				break
			}
		}
	}
	if existing == nil {
		return nil, apperr.Validation("未知通知渠道：" + code)
	}
	cfg := *existing
	cfg.TenantID = tenantID
	if strings.TrimSpace(in.Name) != "" {
		cfg.Name = strings.TrimSpace(in.Name)
	}
	if len(cfg.Name) > 64 {
		return nil, apperr.Validation("渠道名称不能超过 64 个字符")
	}
	cfg.Enabled = in.Enabled
	cfg.Config = MergeChannelConfig(cfg.Config, in.Config)
	if err := ValidateChannelConfig(cfg.Type, cfg.Config, cfg.Enabled); err != nil {
		return nil, apperr.Validation("通知渠道配置不完整：" + err.Error())
	}
	if err := s.store.UpsertChannel(ctx, cfg); err != nil {
		return nil, apperr.Internal("通知渠道保存失败").WithCause(err)
	}
	saved, err := s.store.GetChannel(ctx, tenantID, code)
	if err != nil {
		return nil, apperr.Internal("通知渠道加载失败").WithCause(err)
	}
	if saved == nil {
		return nil, apperr.Internal("通知渠道保存失败")
	}
	saved.TenantID = tenantID
	dto := toChannelDTO(*saved)
	return &dto, nil
}

func toChannelDTO(cfg ChannelConfig) ChannelDTO {
	config := cfg.Config
	if config == nil {
		config = map[string]any{}
	}
	configured := strings.EqualFold(cfg.Type, ChannelTypeInApp) || ChannelConfigured(cfg.Type, config)
	return ChannelDTO{
		Code:       cfg.Code,
		Type:       cfg.Type,
		Name:       cfg.Name,
		Enabled:    cfg.Enabled,
		Configured: configured,
		Config:     MaskChannelConfig(config),
		CreatedAt:  timeString(cfg.CreatedAt),
		UpdatedAt:  timeString(cfg.UpdatedAt),
	}
}

// Notifications lists the current user's inbox.
func (s *Service) Notifications(ctx context.Context, tenantID, userID int64, unread bool, page httpx.Pagination) ([]NotificationDTO, int64, error) {
	if s == nil || s.store == nil {
		return nil, 0, apperr.Internal("通知服务未配置")
	}
	items, total, err := s.store.ListNotifications(ctx, tenantID, userID, unread, page)
	if err != nil {
		return nil, 0, apperr.Internal("通知列表加载失败").WithCause(err)
	}
	return items, total, nil
}

// UnreadCount returns the current user's unread count.
func (s *Service) UnreadCount(ctx context.Context, tenantID, userID int64) (int64, error) {
	if s == nil || s.store == nil {
		return 0, apperr.Internal("通知服务未配置")
	}
	count, err := s.store.UnreadCount(ctx, tenantID, userID)
	if err != nil {
		return 0, apperr.Internal("未读通知统计失败").WithCause(err)
	}
	return count, nil
}

// MarkRead marks one notification read (idempotent).
func (s *Service) MarkRead(ctx context.Context, tenantID, userID, notificationID int64) error {
	if s == nil || s.store == nil {
		return apperr.Internal("通知服务未配置")
	}
	if notificationID <= 0 {
		return apperr.Validation("通知 ID 不合法")
	}
	found, err := s.store.MarkRead(ctx, tenantID, userID, notificationID)
	if err != nil {
		return apperr.Internal("通知已读失败").WithCause(err)
	}
	if !found {
		return apperr.NotFound("通知不存在")
	}
	return nil
}

// MarkAllRead marks all unread notifications read.
func (s *Service) MarkAllRead(ctx context.Context, tenantID, userID int64) (int64, error) {
	if s == nil || s.store == nil {
		return 0, apperr.Internal("通知服务未配置")
	}
	updated, err := s.store.MarkAllRead(ctx, tenantID, userID)
	if err != nil {
		return 0, apperr.Internal("通知已读失败").WithCause(err)
	}
	return updated, nil
}

// Events lists recorded events for administrators.
func (s *Service) Events(ctx context.Context, tenantID int64, filter EventFilter, page httpx.Pagination) ([]EventDTO, int64, error) {
	if s == nil || s.store == nil {
		return nil, 0, apperr.Internal("通知服务未配置")
	}
	items, total, err := s.store.ListEvents(ctx, tenantID, filter, page)
	if err != nil {
		return nil, 0, apperr.Internal("事件列表加载失败").WithCause(err)
	}
	return items, total, nil
}

// IssueTicket signs a short-lived WebSocket ticket.
func (s *Service) IssueTicket(tenantID, userID int64) (*TicketDTO, error) {
	if s == nil || s.tickets == nil {
		return nil, apperr.Internal("WebSocket 票据服务未配置")
	}
	ticket, expiry, err := s.tickets.Issue(tenantID, userID)
	if err != nil {
		return nil, apperr.Internal("WebSocket 票据签发失败").WithCause(err)
	}
	return &TicketDTO{
		Ticket:    ticket,
		ExpiresAt: timeString(expiry),
		ExpiresIn: int(expiry.Sub(s.now.Now()).Seconds()),
	}, nil
}

func normalizeChannelCodes(codes []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(codes))
	for _, raw := range codes {
		code := strings.ToLower(strings.TrimSpace(raw))
		if code == "" {
			continue
		}
		if _, ok := seen[code]; ok {
			continue
		}
		seen[code] = struct{}{}
		out = append(out, code)
	}
	return out
}
