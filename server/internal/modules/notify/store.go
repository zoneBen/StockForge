package notify

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"

	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/idgen"
)

const auditCursorKey = "notify.audit_cursor"

var errStoreNotConfigured = errors.New("notify: store is not configured")

// Store is the handwritten-SQL repository for rules, events, notifications and
// channels.
type Store struct {
	db  *sql.DB
	ids *idgen.Generator
	now clock.Clock
}

// NewStore builds a store.
func NewStore(db *sql.DB, ids *idgen.Generator, now clock.Clock) *Store {
	if now == nil {
		now = clock.System{}
	}
	return &Store{db: db, ids: ids, now: now}
}

func (s *Store) ready() error {
	if s == nil || s.db == nil || s.ids == nil {
		return errStoreNotConfigured
	}
	return nil
}

// TenantsWithAudit returns the tenants that currently have audit rows.
func (s *Store) TenantsWithAudit(ctx context.Context) ([]int64, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT tenant_id FROM sys_audit_log ORDER BY tenant_id`)
	if err != nil {
		return nil, fmt.Errorf("list audit tenants: %w", err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan audit tenant: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// AuditCursor loads notify.audit_cursor for a tenant (0 when absent).
func (s *Store) AuditCursor(ctx context.Context, tenantID int64) (int64, error) {
	if err := s.ready(); err != nil {
		return 0, err
	}
	var raw []byte
	err := s.db.QueryRowContext(ctx, `
		SELECT config_value FROM sys_config
		WHERE tenant_id = ? AND config_key = ?`, tenantID, auditCursorKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("load audit cursor: %w", err)
	}
	if len(raw) == 0 {
		return 0, nil
	}
	var obj struct {
		ID json.Number `json:"id"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil && obj.ID.String() != "" {
		if id, parseErr := obj.ID.Int64(); parseErr == nil {
			return id, nil
		}
	}
	var number json.Number
	if err := json.Unmarshal(raw, &number); err == nil {
		if id, parseErr := number.Int64(); parseErr == nil {
			return id, nil
		}
	}
	return 0, nil
}

// SetAuditCursor persists the last consumed audit id.
func (s *Store) SetAuditCursor(ctx context.Context, tenantID, auditID int64) error {
	if err := s.ready(); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sys_config (tenant_id, config_key, config_value, description)
		VALUES (?, ?, JSON_OBJECT('id', ?), '通知审计游标')
		ON DUPLICATE KEY UPDATE config_value = VALUES(config_value)`,
		tenantID, auditCursorKey, auditID)
	if err != nil {
		return fmt.Errorf("save audit cursor: %w", err)
	}
	return nil
}

// NextAuditBatch reads audit rows after afterID with the actor display name.
func (s *Store) NextAuditBatch(ctx context.Context, tenantID, afterID int64, limit int) ([]AuditRow, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT a.id, a.tenant_id, COALESCE(a.user_id, 0), COALESCE(u.display_name, ''),
		       a.action, a.entity_type, COALESCE(a.entity_id, 0),
		       a.before_json, a.after_json, a.created_at
		FROM sys_audit_log a
		LEFT JOIN sys_user u ON u.id = a.user_id AND u.tenant_id = a.tenant_id
		WHERE a.tenant_id = ? AND a.id > ?
		ORDER BY a.id
		LIMIT ?`, tenantID, afterID, limit)
	if err != nil {
		return nil, fmt.Errorf("read audit batch: %w", err)
	}
	defer rows.Close()
	out := make([]AuditRow, 0, limit)
	for rows.Next() {
		var row AuditRow
		if err := rows.Scan(&row.ID, &row.TenantID, &row.UserID, &row.ActorName,
			&row.Action, &row.EntityType, &row.EntityID,
			&row.BeforeJSON, &row.AfterJSON, &row.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan audit row: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// ListRules returns tenant overrides keyed by event_key.
func (s *Store) ListRules(ctx context.Context, tenantID int64) (map[string]Rule, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT tenant_id, event_key, record_enabled, broadcast_enabled,
		       recipients, channels, title_template, body_template, severity, updated_at
		FROM sys_event_rule WHERE tenant_id = ?`, tenantID)
	if err != nil {
		return nil, fmt.Errorf("list event rules: %w", err)
	}
	defer rows.Close()
	out := map[string]Rule{}
	for rows.Next() {
		rule, err := scanRule(rows)
		if err != nil {
			return nil, err
		}
		out[rule.EventKey] = rule
	}
	return out, rows.Err()
}

// GetRule returns one override or nil.
func (s *Store) GetRule(ctx context.Context, tenantID int64, key string) (*Rule, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT tenant_id, event_key, record_enabled, broadcast_enabled,
		       recipients, channels, title_template, body_template, severity, updated_at
		FROM sys_event_rule WHERE tenant_id = ? AND event_key = ?`, tenantID, key)
	if err != nil {
		return nil, fmt.Errorf("get event rule: %w", err)
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, rows.Err()
	}
	rule, err := scanRule(rows)
	if err != nil {
		return nil, err
	}
	return &rule, nil
}

// UpsertRule stores one tenant override.
func (s *Store) UpsertRule(ctx context.Context, rule Rule) error {
	if err := s.ready(); err != nil {
		return err
	}
	recipients, err := json.Marshal(rule.Recipients)
	if err != nil {
		return fmt.Errorf("marshal rule recipients: %w", err)
	}
	channels, err := json.Marshal(rule.Channels)
	if err != nil {
		return fmt.Errorf("marshal rule channels: %w", err)
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO sys_event_rule
		    (tenant_id, event_key, record_enabled, broadcast_enabled, recipients, channels,
		     title_template, body_template, severity, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
		    record_enabled = VALUES(record_enabled),
		    broadcast_enabled = VALUES(broadcast_enabled),
		    recipients = VALUES(recipients),
		    channels = VALUES(channels),
		    title_template = VALUES(title_template),
		    body_template = VALUES(body_template),
		    severity = VALUES(severity),
		    updated_at = VALUES(updated_at)`,
		rule.TenantID, rule.EventKey, boolInt(rule.RecordEnabled), boolInt(rule.BroadcastEnabled),
		recipients, channels, nullString(rule.TitleTemplate), nullString(rule.BodyTemplate),
		normalizeSeverity(rule.Severity), s.now.Now())
	if err != nil {
		return fmt.Errorf("upsert event rule: %w", err)
	}
	return nil
}

// EnsureRules inserts defaults without touching existing overrides.
func (s *Store) EnsureRules(ctx context.Context, rules []Rule) error {
	if err := s.ready(); err != nil {
		return err
	}
	if len(rules) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin ensure rules: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, rule := range rules {
		recipients, _ := json.Marshal(rule.Recipients)
		channels, _ := json.Marshal(rule.Channels)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO sys_event_rule
			    (tenant_id, event_key, record_enabled, broadcast_enabled, recipients, channels,
			     title_template, body_template, severity)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON DUPLICATE KEY UPDATE event_key = VALUES(event_key)`,
			rule.TenantID, rule.EventKey, boolInt(rule.RecordEnabled), boolInt(rule.BroadcastEnabled),
			recipients, channels, nullString(rule.TitleTemplate), nullString(rule.BodyTemplate),
			normalizeSeverity(rule.Severity)); err != nil {
			return fmt.Errorf("ensure event rule %s: %w", rule.EventKey, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit ensure rules: %w", err)
	}
	return nil
}

// EnsureEvent inserts an event or returns the existing row for the same audit
// id. It is idempotent so a cursor retry cannot duplicate events.
func (s *Store) EnsureEvent(ctx context.Context, ev *EventRecord) (*EventRecord, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	if ev == nil {
		return nil, errors.New("event is nil")
	}
	if ev.ID == 0 {
		ev.ID = s.ids.Next()
	}
	if ev.CreatedAt.IsZero() {
		ev.CreatedAt = s.now.Now()
	}
	payload := ev.Payload
	if len(payload) == 0 {
		payload = nil
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO sys_event
		    (id, tenant_id, event_key, entity_type, entity_id, action, actor_id, actor_name,
		     summary, payload, source_audit_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE id = id`,
		ev.ID, ev.TenantID, ev.EventKey, ev.EntityType, nullInt(ev.EntityID), ev.Action,
		nullInt(ev.ActorID), nullString(ev.ActorName), nullString(ev.Summary), payload,
		nullInt(ev.SourceAuditID), ev.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("insert event: %w", err)
	}
	affected, _ := res.RowsAffected()
	if affected > 0 {
		ev.ProcessedAt = nil
		return ev, nil
	}
	if ev.SourceAuditID == 0 {
		return ev, nil
	}
	existing := *ev
	var processed sql.NullTime
	err = s.db.QueryRowContext(ctx, `
		SELECT id, processed_at FROM sys_event
		WHERE tenant_id = ? AND source_audit_id = ? LIMIT 1`,
		ev.TenantID, ev.SourceAuditID).Scan(&existing.ID, &processed)
	if err != nil {
		return nil, fmt.Errorf("load existing event: %w", err)
	}
	if processed.Valid {
		t := processed.Time.UTC()
		existing.ProcessedAt = &t
	} else {
		existing.ProcessedAt = nil
	}
	return &existing, nil
}

// MarkEventProcessed marks an event consumed when no broadcast was required.
func (s *Store) MarkEventProcessed(ctx context.Context, tenantID, eventID int64) error {
	if err := s.ready(); err != nil {
		return err
	}
	if eventID <= 0 {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `
		UPDATE sys_event SET processed_at = ?
		WHERE tenant_id = ? AND id = ? AND processed_at IS NULL`,
		s.now.Now(), tenantID, eventID)
	if err != nil {
		return fmt.Errorf("mark event processed: %w", err)
	}
	return nil
}

// ListActiveUserIDs returns enabled, non-deleted users.
func (s *Store) ListActiveUserIDs(ctx context.Context, tenantID int64) ([]int64, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id FROM sys_user
		WHERE tenant_id = ? AND status = 1 AND deleted_at IS NULL
		ORDER BY id`, tenantID)
	if err != nil {
		return nil, fmt.Errorf("list active users: %w", err)
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan active user: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ActiveUserIDs filters ids to enabled, non-deleted users of the tenant.
func (s *Store) ActiveUserIDs(ctx context.Context, tenantID int64, ids []int64) ([]int64, error) {
	if err := s.ready(); err != nil {
		return nil, err
	}
	ids = uniquePositive(ids)
	if len(ids) == 0 {
		return nil, nil
	}
	seen := map[int64]struct{}{}
	const chunk = 500
	for start := 0; start < len(ids); start += chunk {
		end := start + chunk
		if end > len(ids) {
			end = len(ids)
		}
		part := ids[start:end]
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(part)), ",")
		args := make([]any, 0, len(part)+1)
		args = append(args, tenantID)
		for _, id := range part {
			args = append(args, id)
		}
		rows, err := s.db.QueryContext(ctx, `
			SELECT id FROM sys_user
			WHERE tenant_id = ? AND status = 1 AND deleted_at IS NULL
			  AND id IN (`+placeholders+`)`, args...)
		if err != nil {
			return nil, fmt.Errorf("filter active users: %w", err)
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return nil, fmt.Errorf("scan active user: %w", err)
			}
			seen[id] = struct{}{}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	out := make([]int64, 0, len(seen))
	for id := range seen {
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out, nil
}

// CommitBroadcast creates the notification and recipient rows and marks the
// source event processed atomically.
func (s *Store) CommitBroadcast(ctx context.Context, n *Notification, userIDs []int64, eventID int64) error {
	if err := s.ready(); err != nil {
		return err
	}
	if n == nil {
		return errors.New("notification is nil")
	}
	userIDs = uniquePositive(userIDs)
	if len(userIDs) == 0 {
		// No recipients: still consume the event so it is not retried forever.
		return s.MarkEventProcessed(ctx, n.TenantID, eventID)
	}
	if n.ID == 0 {
		n.ID = s.ids.Next()
	}
	if n.CreatedAt.IsZero() {
		n.CreatedAt = s.now.Now()
	}
	if n.Kind == "" {
		n.Kind = KindEvent
	}
	if n.Severity == "" {
		n.Severity = SeverityInfo
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin broadcast: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	now := s.now.Now()
	if eventID > 0 {
		res, err := tx.ExecContext(ctx, `
			UPDATE sys_event SET processed_at = ?
			WHERE tenant_id = ? AND id = ? AND processed_at IS NULL`,
			now, n.TenantID, eventID)
		if err != nil {
			return fmt.Errorf("claim event: %w", err)
		}
		if affected, _ := res.RowsAffected(); affected == 0 {
			return ErrAlreadyProcessed
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO sys_notification (id, tenant_id, event_id, kind, title, body, link, severity, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		n.ID, n.TenantID, nullInt(eventID), n.Kind, n.Title, n.Body,
		nullString(n.Link), n.Severity, n.CreatedAt); err != nil {
		return fmt.Errorf("insert notification: %w", err)
	}
	for _, userID := range userIDs {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO sys_notification_recipient
			    (notification_id, user_id, delivered_at, channels)
			VALUES (?, ?, ?, NULL)
			ON DUPLICATE KEY UPDATE delivered_at = VALUES(delivered_at)`,
			n.ID, userID, now); err != nil {
			return fmt.Errorf("insert notification recipient: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit broadcast: %w", err)
	}
	return nil
}

// UpdateRecipientChannels stores delivery status for one recipient.
func (s *Store) UpdateRecipientChannels(ctx context.Context, notificationID, userID int64, statuses map[string]DeliveryStatus) error {
	if err := s.ready(); err != nil {
		return err
	}
	raw, err := json.Marshal(statuses)
	if err != nil {
		return fmt.Errorf("marshal delivery status: %w", err)
	}
	_, err = s.db.ExecContext(ctx, `
		UPDATE sys_notification_recipient SET channels = ?
		WHERE notification_id = ? AND user_id = ?`, raw, notificationID, userID)
	if err != nil {
		return fmt.Errorf("update recipient channels: %w", err)
	}
	return nil
}

// ListNotifications returns the current user's inbox newest first.
