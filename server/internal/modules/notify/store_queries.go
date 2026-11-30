package notify

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"stockforge/server/internal/core/httpx"
)

func (s *Store) ListNotifications(ctx context.Context, tenantID, userID int64, unreadOnly bool, page httpx.Pagination) ([]NotificationDTO, int64, error) {
	if err := s.ready(); err != nil {
		return nil, 0, err
	}
	page = normalizePage(page)
	where := ` WHERE n.tenant_id = ? AND r.user_id = ?`
	args := []any{tenantID, userID}
	if unreadOnly {
		where += ` AND r.read_at IS NULL`
	}
	var total int64
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM sys_notification_recipient r
		JOIN sys_notification n ON n.id = r.notification_id`+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count notifications: %w", err)
	}
	queryArgs := append(append([]any{}, args...), page.PageSize, page.Offset())
	rows, err := s.db.QueryContext(ctx, `
		SELECT n.id, n.event_id, n.kind, n.title, n.body, n.link, n.severity, n.created_at,
		       r.delivered_at, r.read_at
		FROM sys_notification_recipient r
		JOIN sys_notification n ON n.id = r.notification_id`+where+`
		ORDER BY n.created_at DESC, n.id DESC
		LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list notifications: %w", err)
	}
	defer rows.Close()
	out := make([]NotificationDTO, 0, page.PageSize)
	for rows.Next() {
		var (
			n           NotificationDTO
			id          int64
			eventID     sql.NullInt64
			kind        string
			title, body string
			link        sql.NullString
			severity    string
			createdAt   time.Time
			delivered   sql.NullTime
			read        sql.NullTime
		)
		if err := rows.Scan(&id, &eventID, &kind, &title, &body, &link, &severity,
			&createdAt, &delivered, &read); err != nil {
			return nil, 0, fmt.Errorf("scan notification: %w", err)
		}
		n.ID = idString(id)
		n.EventID = nullIDString(eventID)
		n.Kind = kind
		n.Title = title
		n.Body = body
		n.Link = link.String
		n.Severity = severity
		n.CreatedAt = timeString(createdAt)
		if delivered.Valid {
			n.DeliveredAt = nullableTimeString(delivered.Time)
		}
		if read.Valid {
			n.ReadAt = nullableTimeString(read.Time)
		}
		n.Unread = !read.Valid
		out = append(out, n)
	}
	return out, total, rows.Err()
}

// UnreadCount counts unread recipient rows for a user.
func (s *Store) UnreadCount(ctx context.Context, tenantID, userID int64) (int64, error) {
	if err := s.ready(); err != nil {
		return 0, err
	}
	var count int64
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM sys_notification_recipient r
		JOIN sys_notification n ON n.id = r.notification_id
		WHERE n.tenant_id = ? AND r.user_id = ? AND r.read_at IS NULL`,
		tenantID, userID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count unread notifications: %w", err)
	}
	return count, nil
}

// MarkRead marks one notification read for the user. It returns false when the
// notification is not addressed to the user.
func (s *Store) MarkRead(ctx context.Context, tenantID, userID, notificationID int64) (bool, error) {
	if err := s.ready(); err != nil {
		return false, err
	}
	var exists int
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM sys_notification_recipient r
		JOIN sys_notification n ON n.id = r.notification_id
		WHERE n.tenant_id = ? AND r.user_id = ? AND r.notification_id = ?`,
		tenantID, userID, notificationID).Scan(&exists); err != nil {
		return false, fmt.Errorf("check notification recipient: %w", err)
	}
	if exists == 0 {
		return false, nil
	}
	if _, err := s.db.ExecContext(ctx, `
		UPDATE sys_notification_recipient SET read_at = ?
		WHERE notification_id = ? AND user_id = ? AND read_at IS NULL`,
		s.now.Now(), notificationID, userID); err != nil {
		return false, fmt.Errorf("mark notification read: %w", err)
	}
	return true, nil
}

// MarkAllRead marks every unread notification for the user read.
func (s *Store) MarkAllRead(ctx context.Context, tenantID, userID int64) (int64, error) {
	if err := s.ready(); err != nil {
		return 0, err
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE sys_notification_recipient r
		JOIN sys_notification n ON n.id = r.notification_id
		SET r.read_at = ?
		WHERE n.tenant_id = ? AND r.user_id = ? AND r.read_at IS NULL`,
		s.now.Now(), tenantID, userID)
	if err != nil {
		return 0, fmt.Errorf("mark all notifications read: %w", err)
	}
	affected, _ := res.RowsAffected()
	return affected, nil
}

// ListEvents returns recorded events for administrators.
func (s *Store) ListEvents(ctx context.Context, tenantID int64, f EventFilter, page httpx.Pagination) ([]EventDTO, int64, error) {
	if err := s.ready(); err != nil {
		return nil, 0, err
	}
	page = normalizePage(page)
	where := []string{"tenant_id = ?"}
	args := []any{tenantID}
	if f.EventKey != "" {
		where = append(where, "event_key = ?")
		args = append(args, strings.TrimSpace(f.EventKey))
	}
	if f.EntityType != "" {
		where = append(where, "entity_type = ?")
		args = append(args, strings.TrimSpace(f.EntityType))
	}
	if f.Action != "" {
		where = append(where, "action = ?")
		args = append(args, strings.ToUpper(strings.TrimSpace(f.Action)))
	}
	if f.ActorID > 0 {
		where = append(where, "actor_id = ?")
		args = append(args, f.ActorID)
	}
	whereSQL := " WHERE " + strings.Join(where, " AND ")
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sys_event`+whereSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count events: %w", err)
	}
	queryArgs := append(append([]any{}, args...), page.PageSize, page.Offset())
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, event_key, entity_type, entity_id, action, actor_id, actor_name,
		       summary, payload, source_audit_id, created_at, processed_at
		FROM sys_event`+whereSQL+`
		ORDER BY created_at DESC, id DESC
		LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list events: %w", err)
	}
	defer rows.Close()
	out := make([]EventDTO, 0, page.PageSize)
	for rows.Next() {
		var (
			id, entityID, actorID, sourceAuditID sql.NullInt64
			eventKey, entityType, action         string
			actorName, summary                   sql.NullString
			payload                              []byte
			createdAt                            time.Time
			processedAt                          sql.NullTime
		)
		if err := rows.Scan(&id, &eventKey, &entityType, &entityID, &action, &actorID,
			&actorName, &summary, &payload, &sourceAuditID, &createdAt, &processedAt); err != nil {
			return nil, 0, fmt.Errorf("scan event: %w", err)
		}
		dto := EventDTO{
			ID:            idString(id.Int64),
			EventKey:      eventKey,
			EntityType:    entityType,
			EntityID:      nullIDString(entityID),
			Action:        action,
			ActorID:       nullIDString(actorID),
			ActorName:     actorName.String,
			Summary:       summary.String,
			Payload:       PayloadMap(payload),
			SourceAuditID: nullIDString(sourceAuditID),
			CreatedAt:     timeString(createdAt),
		}
		if processedAt.Valid {
			dto.ProcessedAt = nullableTimeString(processedAt.Time)
		}
		out = append(out, dto)
	}
	return out, total, rows.Err()
}

// ListChannels returns stored tenant channel rows.
func (s *Store) ListChannels(ctx context.Context, tenantID int64) ([]ChannelConfig, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT code, type, name, enabled, config, created_at, updated_at
		FROM sys_notification_channel WHERE tenant_id = ? ORDER BY code`, tenantID)
	if err != nil {
		return nil, fmt.Errorf("list notification channels: %w", err)
	}
	defer rows.Close()
	var out []ChannelConfig
	for rows.Next() {
		var (
			cfg       ChannelConfig
			enabled   int
			rawConfig []byte
			created   time.Time
			updated   time.Time
		)
		if err := rows.Scan(&cfg.Code, &cfg.Type, &cfg.Name, &enabled, &rawConfig, &created, &updated); err != nil {
			return nil, fmt.Errorf("scan notification channel: %w", err)
		}
		cfg.Enabled = enabled == 1
		cfg.Config = PayloadMap(rawConfig)
		cfg.CreatedAt = created
		cfg.UpdatedAt = updated
		out = append(out, cfg)
	}
	return out, rows.Err()
}

// GetChannel loads one tenant channel or nil.
func (s *Store) GetChannel(ctx context.Context, tenantID int64, code string) (*ChannelConfig, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	var (
		cfg       ChannelConfig
		enabled   int
		rawConfig []byte
		created   time.Time
		updated   time.Time
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT code, type, name, enabled, config, created_at, updated_at
		FROM sys_notification_channel WHERE tenant_id = ? AND code = ?`,
		tenantID, code).Scan(&cfg.Code, &cfg.Type, &cfg.Name, &enabled, &rawConfig, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get notification channel: %w", err)
	}
	cfg.Enabled = enabled == 1
	cfg.Config = PayloadMap(rawConfig)
	cfg.CreatedAt = created
	cfg.UpdatedAt = updated
	return &cfg, nil
}

// UpsertChannel stores a tenant channel row.
func (s *Store) UpsertChannel(ctx context.Context, cfg ChannelConfig) error {
	if err := s.ready(); err != nil {
		return err
	}
	raw, err := json.Marshal(cfg.Config)
	if err != nil {
		return fmt.Errorf("marshal channel config: %w", err)
	}
	if raw == nil || string(raw) == "null" {
		raw = []byte("{}")
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO sys_notification_channel
		    (id, tenant_id, code, type, name, enabled, config, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
		    type = VALUES(type), name = VALUES(name), enabled = VALUES(enabled),
		    config = VALUES(config), updated_at = VALUES(updated_at)`,
		s.ids.Next(), cfg.TenantID, cfg.Code, cfg.Type, cfg.Name, boolInt(cfg.Enabled), raw, s.now.Now(), s.now.Now())
	if err != nil {
		return fmt.Errorf("upsert notification channel: %w", err)
	}
	return nil
}

// SeedDefaultChannels inserts built-in channels that are missing.
func (s *Store) SeedDefaultChannels(ctx context.Context, tenantID int64) error {
	if err := s.ready(); err != nil {
		return err
	}
	for _, cfg := range BuiltinChannels() {
		raw, _ := json.Marshal(cfg.Config)
		_, err := s.db.ExecContext(ctx, `
			INSERT INTO sys_notification_channel
			    (id, tenant_id, code, type, name, enabled, config)
			VALUES (?, ?, ?, ?, ?, ?, ?)
			ON DUPLICATE KEY UPDATE code = VALUES(code)`,
			s.ids.Next(), tenantID, cfg.Code, cfg.Type, cfg.Name, boolInt(cfg.Enabled), raw)
		if err != nil {
			return fmt.Errorf("seed notification channel %s: %w", cfg.Code, err)
		}
	}
	return nil
}

func scanRule(rows *sql.Rows) (Rule, error) {
	var (
		rule              Rule
		record, broadcast int
		recipients        []byte
		channels          []byte
		title, body       sql.NullString
		severity          string
		updated           time.Time
	)
	if err := rows.Scan(&rule.TenantID, &rule.EventKey, &record, &broadcast,
		&recipients, &channels, &title, &body, &severity, &updated); err != nil {
		return Rule{}, fmt.Errorf("scan event rule: %w", err)
	}
	rule.RecordEnabled = record == 1
	rule.BroadcastEnabled = broadcast == 1
	if len(recipients) > 0 {
		_ = json.Unmarshal(recipients, &rule.Recipients)
	}
	if len(channels) > 0 {
		_ = json.Unmarshal(channels, &rule.Channels)
	}
	rule.TitleTemplate = title.String
	rule.BodyTemplate = body.String
	rule.Severity = normalizeSeverity(severity)
	t := updated.UTC()
	rule.UpdatedAt = &t
	return rule, nil
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func nullInt(v int64) any {
	if v <= 0 {
		return nil
	}
	return v
}

func nullString(v string) any {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	return v
}

func nullIDString(v sql.NullInt64) *string {
	if !v.Valid || v.Int64 <= 0 {
		return nil
	}
	s := idString(v.Int64)
	return &s
}

func normalizePage(page httpx.Pagination) httpx.Pagination {
	if page.Page < 1 {
		page.Page = httpx.DefaultPage
	}
	if page.PageSize <= 0 {
		page.PageSize = httpx.DefaultPageSize
	}
	if page.PageSize > httpx.MaxPageSize {
		page.PageSize = httpx.MaxPageSize
	}
	return page
}

func uniquePositive(ids []int64) []int64 {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[int64]struct{}, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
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
