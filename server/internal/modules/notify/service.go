package notify

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/idgen"
)

const (
	// DefaultPollInterval is the audit poll cadence.
	DefaultPollInterval = 2 * time.Second
	// MaxAuditBatch caps one poll batch.
	MaxAuditBatch = 200
	// RuleCatalogVersion is exposed so clients can detect stale defaults.
	RuleCatalogVersion = 1
	// DefaultRetryAttempts is used by asynchronous channel delivery.
	DefaultRetryAttempts = 2
)

// Delivery status values stored in recipient.channels.
const (
	StatusPending   = "PENDING"
	StatusDelivered = "DELIVERED"
	StatusFailed    = "FAILED"
	StatusSkipped   = "SKIPPED"
)

var channelCodeRE = regexp.MustCompile(`^[a-z0-9_]+$`)

// IngestStore is the subset of Store used by the audit poller. Keeping it small
// lets pure tests exercise polling, cursors and rule toggles with a fake.
type IngestStore interface {
	TenantsWithAudit(ctx context.Context) ([]int64, error)
	AuditCursor(ctx context.Context, tenantID int64) (int64, error)
	SetAuditCursor(ctx context.Context, tenantID, auditID int64) error
	NextAuditBatch(ctx context.Context, tenantID, afterID int64, limit int) ([]AuditRow, error)
	ListRules(ctx context.Context, tenantID int64) (map[string]Rule, error)
	EnsureEvent(ctx context.Context, ev *EventRecord) (*EventRecord, error)
	ActiveUserIDs(ctx context.Context, tenantID int64, ids []int64) ([]int64, error)
	ListActiveUserIDs(ctx context.Context, tenantID int64) ([]int64, error)
	CommitBroadcast(ctx context.Context, n *Notification, userIDs []int64, eventID int64) error
	MarkEventProcessed(ctx context.Context, tenantID, eventID int64) error
	ListChannels(ctx context.Context, tenantID int64) ([]ChannelConfig, error)
	UpdateRecipientChannels(ctx context.Context, notificationID, userID int64, statuses map[string]DeliveryStatus) error
}

var _ IngestStore = (*Store)(nil)

// Repository is the full persistence surface used by the service. The
// handwritten Store implements it; tests provide a fake.
type Repository interface {
	IngestStore
	GetRule(ctx context.Context, tenantID int64, key string) (*Rule, error)
	UpsertRule(ctx context.Context, rule Rule) error
	EnsureRules(ctx context.Context, rules []Rule) error
	ListNotifications(ctx context.Context, tenantID, userID int64, unreadOnly bool, page httpx.Pagination) ([]NotificationDTO, int64, error)
	UnreadCount(ctx context.Context, tenantID, userID int64) (int64, error)
	MarkRead(ctx context.Context, tenantID, userID, notificationID int64) (bool, error)
	MarkAllRead(ctx context.Context, tenantID, userID int64) (int64, error)
	ListEvents(ctx context.Context, tenantID int64, f EventFilter, page httpx.Pagination) ([]EventDTO, int64, error)
	GetChannel(ctx context.Context, tenantID int64, code string) (*ChannelConfig, error)
	UpsertChannel(ctx context.Context, cfg ChannelConfig) error
	SeedDefaultChannels(ctx context.Context, tenantID int64) error
}

var _ Repository = (*Store)(nil)

// Options configures the notification service.
type Options struct {
	DB             *sql.DB
	IDs            *idgen.Generator
	Now            clock.Clock
	Logger         *slog.Logger
	JWTSecret      string
	AllowedOrigins []string
	PollInterval   time.Duration
	TicketTTL      time.Duration
	RetryAttempts  int
	// Disabled turns off the background audit poller. Routes stay available.
	Disabled bool
}

// Service owns the audit poller, rules, channels and WebSocket hub.
type Service struct {
	store         Repository
	ingest        IngestStore
	ids           *idgen.Generator
	now           clock.Clock
	logger        *slog.Logger
	hub           *Hub
	channels      *ChannelRegistry
	tickets       *TicketSigner
	poll          time.Duration
	enabled       bool
	origins       []string
	retryAttempts int
}

// New builds the notification service.
func New(opts Options) *Service {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	now := opts.Now
	if now == nil {
		now = clock.System{}
	}
	poll := opts.PollInterval
	if poll <= 0 {
		poll = DefaultPollInterval
	}
	retries := opts.RetryAttempts
	if retries <= 0 {
		retries = DefaultRetryAttempts
	}
	hub := NewHub(logger)
	var store Repository
	if opts.DB != nil && opts.IDs != nil {
		store = NewStore(opts.DB, opts.IDs, now)
	}
	var tickets *TicketSigner
	if strings.TrimSpace(opts.JWTSecret) != "" {
		if signer, err := NewTicketSigner(opts.JWTSecret, opts.TicketTTL); err == nil {
			tickets = signer
		} else {
			logger.Warn("notification ws ticket signer disabled", "error", err)
		}
	}
	s := &Service{
		store:         store,
		ids:           opts.IDs,
		now:           now,
		logger:        logger,
		hub:           hub,
		channels:      NewDefaultRegistry(hub),
		tickets:       tickets,
		poll:          poll,
		enabled:       !opts.Disabled,
		origins:       append([]string(nil), opts.AllowedOrigins...),
		retryAttempts: retries,
	}
	if store != nil {
		s.ingest = store
	}
	return s
}

// Hub exposes the WebSocket hub for tests and advanced wiring.
func (s *Service) Hub() *Hub {
	if s == nil {
		return nil
	}
	return s.hub
}

// ChannelsRegistry exposes the channel registry for tests and extensions.
func (s *Service) ChannelsRegistry() *ChannelRegistry {
	if s == nil {
		return nil
	}
	return s.channels
}

// Start launches the audit poller and WebSocket heartbeat. It is safe to call
// once with the server's root context.
func (s *Service) Start(ctx context.Context) {
	if s == nil {
		return
	}
	s.hub.StartPinger(ctx, 30*time.Second)
	if !s.enabled {
		s.logger.Info("notification poller disabled")
		return
	}
	if s.ingest == nil {
		s.logger.Warn("notification poller not started: database not configured")
		return
	}
	go func() {
		s.runOnce(ctx)
		ticker := time.NewTicker(s.poll)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				s.hub.CloseAll()
				return
			case <-ticker.C:
				s.runOnce(ctx)
			}
		}
	}()
}

func (s *Service) runOnce(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	count, err := s.DispatchOnce(ctx)
	if err != nil && ctx.Err() == nil {
		s.logger.Warn("notification dispatch failed", "error", err, "processed", count)
		return
	}
	if count > 0 {
		s.logger.Debug("notification dispatch complete", "processed", count)
	}
}

// DispatchOnce consumes new audit rows for every tenant. It is exported for
// tests and for a future manual "catch up now" action.
func (s *Service) DispatchOnce(ctx context.Context) (int, error) {
	if s == nil || s.ingest == nil {
		return 0, nil
	}
	tenants, err := s.ingest.TenantsWithAudit(ctx)
	if err != nil {
		return 0, err
	}
	total := 0
	var errs []error
	for _, tenantID := range tenants {
		if ctx.Err() != nil {
			break
		}
		n, err := s.dispatchTenant(ctx, tenantID)
		total += n
		if err != nil {
			errs = append(errs, fmt.Errorf("tenant %d: %w", tenantID, err))
		}
	}
	return total, errors.Join(errs...)
}

func (s *Service) dispatchTenant(ctx context.Context, tenantID int64) (int, error) {
	rules, err := s.ingest.ListRules(ctx, tenantID)
	if err != nil {
		return 0, err
	}
	cursor, err := s.ingest.AuditCursor(ctx, tenantID)
	if err != nil {
		return 0, err
	}
	processed := 0
	for {
		rows, err := s.ingest.NextAuditBatch(ctx, tenantID, cursor, MaxAuditBatch)
		if err != nil {
			return processed, err
		}
		if len(rows) == 0 {
			return processed, nil
		}
		last := cursor
		for _, row := range rows {
			if err := s.processAuditRow(ctx, row, rules); err != nil {
				if last != cursor {
					if saveErr := s.ingest.SetAuditCursor(ctx, tenantID, last); saveErr != nil {
						return processed, errors.Join(err, saveErr)
					}
				}
				return processed, fmt.Errorf("audit %d: %w", row.ID, err)
			}
			last = row.ID
			processed++
		}
		if err := s.ingest.SetAuditCursor(ctx, tenantID, last); err != nil {
			return processed, err
		}
		cursor = last
		if len(rows) < MaxAuditBatch {
			return processed, nil
		}
	}
}

func (s *Service) processAuditRow(ctx context.Context, row AuditRow, rules map[string]Rule) error {
	key := EventKey(row.EntityType, row.Action)
	rule := DefaultRuleFor(key)
	if override, ok := rules[key]; ok {
		// Merge so a row that only stores some switches still inherits the
		// catalogue text/default channels.
		rule = mergeRule(rule, override)
	}
	if rule.EventKey == "" {
		rule.EventKey = key
	}
	plan := planEvent(row, rule)
	var event *EventRecord
	if plan.Record {
		ev := &EventRecord{
			TenantID:      row.TenantID,
			EventKey:      plan.Key,
			EntityType:    row.EntityType,
			EntityID:      row.EntityID,
			Action:        strings.ToUpper(row.Action),
			ActorID:       row.UserID,
			ActorName:     row.ActorName,
			Summary:       plan.Summary,
			Payload:       row.Payload(),
			SourceAuditID: row.ID,
			CreatedAt:     s.now.Now(),
		}
		inserted, err := s.ingest.EnsureEvent(ctx, ev)
		if err != nil {
			return err
		}
		event = inserted
	}
	if !plan.Broadcast {
		if event != nil && event.ProcessedAt == nil {
			return s.ingest.MarkEventProcessed(ctx, row.TenantID, event.ID)
		}
		return nil
	}
	eventID := int64(0)
	if event != nil {
		if event.ProcessedAt != nil {
			return nil
		}
		eventID = event.ID
	}
	userIDs, err := s.resolveRecipients(ctx, row.TenantID, rule.Recipients)
	if err != nil {
		return err
	}
	n := &Notification{
		TenantID:  row.TenantID,
		EventID:   eventID,
		Kind:      KindEvent,
		Title:     plan.Title,
		Body:      plan.Body,
		Link:      plan.Link,
		Severity:  plan.Severity,
		CreatedAt: s.now.Now(),
	}
	if s.ids != nil && n.ID == 0 {
		n.ID = s.ids.Next()
	}
	if err := s.ingest.CommitBroadcast(ctx, n, userIDs, eventID); err != nil {
		if errors.Is(err, ErrAlreadyProcessed) {
			return nil
		}
		return err
	}
	s.deliver(ctx, *n, userIDs, rule.Channels)
	return nil
}

func (s *Service) resolveRecipients(ctx context.Context, tenantID int64, rec Recipients) ([]int64, error) {
	if rec.All {
		return s.ingest.ListActiveUserIDs(ctx, tenantID)
	}
	ids := rec.IntIDs()
	if len(ids) == 0 {
		return nil, nil
	}
	return s.ingest.ActiveUserIDs(ctx, tenantID, ids)
}

// eventPlan is the pure result of applying a rule to one audit row.
type eventPlan struct {
	Key       string
	Def       EventDef
	Payload   map[string]any
	Title     string
	Body      string
	Summary   string
	Link      string
	Severity  string
	Record    bool
	Broadcast bool
}

func planEvent(row AuditRow, rule Rule) eventPlan {
	key := EventKey(row.EntityType, row.Action)
	def := LookupEventKey(key)
	payload := PayloadMap(row.Payload())
	ctx := BuildTemplateContext(row, payload, def)
	titleTemplate := firstNonEmpty(rule.TitleTemplate, def.TitleTemplate)
	bodyTemplate := firstNonEmpty(rule.BodyTemplate, def.BodyTemplate)
	title := RenderTemplate(titleTemplate, ctx)
	body := RenderTemplate(bodyTemplate, ctx)
	if title == "" {
		title = RenderTemplate(def.TitleTemplate, ctx)
	}
	if body == "" {
		body = RenderTemplate(def.BodyTemplate, ctx)
	}
	severity := rule.Severity
	if severity == "" {
		severity = def.Severity
	}
	link := LinkFor(row.EntityType, row.EntityID)
	if strings.EqualFold(row.EntityType, "biz_document") {
		link = DocumentLink(payload, row.EntityID)
	}
	return eventPlan{
		Key:       key,
		Def:       def,
		Payload:   payload,
		Title:     truncateRunes(title, 240),
		Body:      body,
		Summary:   truncateRunes(body, 200),
		Link:      link,
		Severity:  normalizeSeverity(severity),
		Record:    rule.RecordEnabled,
		Broadcast: rule.BroadcastEnabled,
	}
}

type channelJob struct {
	code    string
	cfg     ChannelConfig
	channel Channel
}

func (s *Service) deliver(ctx context.Context, n Notification, userIDs []int64, channelCodes []string) {
	if len(userIDs) == 0 {
		return
	}
	deliveryCtx := context.WithoutCancel(ctx)
	configs := s.channelMap(deliveryCtx, n.TenantID)
	statuses := make(map[int64]map[string]DeliveryStatus, len(userIDs))
	for _, userID := range userIDs {
		statuses[userID] = map[string]DeliveryStatus{}
	}
	var async []channelJob
	for _, rawCode := range channelCodes {
		code := strings.ToLower(strings.TrimSpace(rawCode))
		if code == "" {
			continue
		}
		cfg, ok := configs[code]
		if !ok {
			setSkipped(statuses, userIDs, code, "通知渠道不存在")
			continue
		}
		cfg.TenantID = n.TenantID
		if !cfg.Enabled {
			setSkipped(statuses, userIDs, code, ErrChannelDisabled.Error())
			continue
		}
		impl, ok := s.channels.Get(cfg.Type)
		if !ok {
			setSkipped(statuses, userIDs, code, "通知渠道类型未注册")
			continue
		}
		if strings.EqualFold(cfg.Type, ChannelTypeInApp) {
			for _, userID := range userIDs {
				status := DeliveryStatus{Status: StatusDelivered, Attempts: 1, At: timeString(s.now.Now())}
				if err := impl.Send(deliveryCtx, n, Recipient{UserID: userID}, cfg); err != nil {
					status.Status = StatusFailed
					status.Error = err.Error()
				}
				statuses[userID][code] = status
			}
			continue
		}
		async = append(async, channelJob{code: code, cfg: cfg, channel: impl})
	}
	s.persistStatuses(deliveryCtx, n.ID, statuses)
	if len(async) == 0 {
		return
	}
	go s.deliverAsync(deliveryCtx, n, userIDs, async, statuses)
}

func (s *Service) deliverAsync(ctx context.Context, n Notification, userIDs []int64, jobs []channelJob, base map[int64]map[string]DeliveryStatus) {
	statuses := make(map[int64]map[string]DeliveryStatus, len(base))
	for userID, byChannel := range base {
		copied := make(map[string]DeliveryStatus, len(byChannel))
		for code, status := range byChannel {
			copied[code] = status
		}
		statuses[userID] = copied
	}
	for _, job := range jobs {
		for _, userID := range userIDs {
			status := DeliveryStatus{Status: StatusPending, At: timeString(s.now.Now())}
			attempts := s.retryAttempts
			if attempts < 1 {
				attempts = 1
			}
			var lastErr error
			for attempt := 1; attempt <= attempts; attempt++ {
				status.Attempts = attempt
				lastErr = job.channel.Send(ctx, n, Recipient{UserID: userID}, job.cfg)
				if lastErr == nil {
					break
				}
				if !retryableChannelError(lastErr) || attempt == attempts {
					break
				}
				select {
				case <-ctx.Done():
					return
				case <-time.After(time.Duration(attempt) * 200 * time.Millisecond):
				}
			}
			status.At = timeString(s.now.Now())
			if lastErr == nil {
				status.Status = StatusDelivered
			} else {
				status.Status = StatusFailed
				status.Error = lastErr.Error()
			}
			statuses[userID][job.code] = status
		}
		s.persistStatuses(ctx, n.ID, statuses)
	}
}

func (s *Service) persistStatuses(ctx context.Context, notificationID int64, statuses map[int64]map[string]DeliveryStatus) {
	if notificationID <= 0 {
		return
	}
	for userID, byChannel := range statuses {
		if err := s.ingest.UpdateRecipientChannels(ctx, notificationID, userID, byChannel); err != nil {
			s.logger.Debug("persist notification channel status failed",
				"notification_id", notificationID, "user_id", userID, "error", err)
		}
	}
}

func setSkipped(statuses map[int64]map[string]DeliveryStatus, userIDs []int64, code, reason string) {
	for _, userID := range userIDs {
		statuses[userID][code] = DeliveryStatus{Status: StatusSkipped, Error: reason, At: timeString(time.Now())}
	}
}

func retryableChannelError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrChannelDisabled) || errors.Is(err, ErrChannelNotConfigured) || errors.Is(err, ErrChannelNotWired) {
		return false
	}
	return true
}

func (s *Service) channelMap(ctx context.Context, tenantID int64) map[string]ChannelConfig {
	out := map[string]ChannelConfig{}
	for _, cfg := range BuiltinChannels() {
		cfg.TenantID = tenantID
		out[cfg.Code] = cfg
	}
	if s.ingest == nil {
		return out
	}
	rows, err := s.ingest.ListChannels(ctx, tenantID)
	if err != nil {
		s.logger.Warn("load notification channels failed", "error", err)
		return out
	}
	for _, row := range rows {
		row.TenantID = tenantID
		if row.Config == nil {
			row.Config = map[string]any{}
		}
		out[strings.ToLower(row.Code)] = row
	}
	return out
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

// Rules returns the catalogue merged with tenant overrides, seeding defaults
// on first use.
