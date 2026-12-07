package license

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/idgen"
)

// ErrClientNotFound is returned when a registered client id is unknown.
var ErrClientNotFound = errors.New("client not found")

// Registry persists the approved/pending/blocked client installations.
type Registry struct {
	db     *sql.DB
	ids    *idgen.Generator
	now    clock.Clock
	logger *slog.Logger
}

// NewRegistry builds the client registry.
func NewRegistry(db *sql.DB, ids *idgen.Generator, now clock.Clock, logger *slog.Logger) *Registry {
	if now == nil {
		now = clock.System{}
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Registry{db: db, ids: ids, now: now, logger: logger}
}

const clientColumns = `id, tenant_id, client_id, client_type, name, status,
	app_version, os, first_ip, last_ip, first_seen_at, last_seen_at,
	approved_at, approved_by, blocked_at, blocked_by`

// RegisterOrTouch records a client on first sight and refreshes its last-seen
// metadata afterwards. The first client of a tenant and loopback clients are
// auto-approved so a fresh installation can be administered.
func (r *Registry) RegisterOrTouch(ctx context.Context, input RegisterInput) (*Client, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("client registry is not configured")
	}
	if input.TenantID <= 0 {
		return nil, fmt.Errorf("tenant id is required")
	}
	clientID := strings.TrimSpace(input.ClientID)
	if clientID == "" {
		return nil, fmt.Errorf("client id is required")
	}
	now := r.now.Now()
	clientType := NormalizeClientType(input.Type)
	name := truncate(strings.TrimSpace(input.Name), 128)
	if name == "" {
		name = "未命名客户端"
	}
	appVersion := truncate(strings.TrimSpace(input.AppVersion), 32)
	osName := truncate(strings.TrimSpace(input.OS), 64)
	ip := truncate(strings.TrimSpace(input.IP), 64)

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin client transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Serialise first-seen decisions per tenant. A missing tenant row (unit
	// tests) is tolerated; the insert below still works.
	var locked int64
	_ = tx.QueryRowContext(ctx, `SELECT id FROM sys_tenant WHERE id = ? FOR UPDATE`, input.TenantID).Scan(&locked)

	var existingScan clientScan
	err = tx.QueryRowContext(ctx, `SELECT `+clientColumns+`
		FROM sys_client WHERE tenant_id = ? AND client_id = ? FOR UPDATE`,
		input.TenantID, clientID).Scan(existingScan.targets()...)
	existing := existingScan.client()
	if err == nil {
		existing.Loopback = input.Loopback
		_, updateErr := tx.ExecContext(ctx, `
			UPDATE sys_client
			SET name = COALESCE(NULLIF(?, ''), name),
			    app_version = COALESCE(NULLIF(?, ''), app_version),
			    os = COALESCE(NULLIF(?, ''), os),
			    last_ip = ?, last_seen_at = ?
			WHERE id = ?`,
			name, appVersion, osName, ip, now, existing.ID)
		if updateErr != nil {
			return nil, fmt.Errorf("touch client: %w", updateErr)
		}
		existing.Name = firstNonEmpty(name, existing.Name)
		existing.AppVersion = firstNonEmpty(appVersion, existing.AppVersion)
		existing.OS = firstNonEmpty(osName, existing.OS)
		existing.LastIP = ip
		existing.LastSeenAt = now
		if err := tx.Commit(); err != nil {
			return nil, fmt.Errorf("commit client touch: %w", err)
		}
		return existing, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("find client: %w", err)
	}

	var total int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM sys_client WHERE tenant_id = ?`, input.TenantID).Scan(&total); err != nil {
		return nil, fmt.Errorf("count clients: %w", err)
	}
	var desktops int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM sys_client WHERE tenant_id = ? AND client_type = ?`,
		input.TenantID, ClientTypeDesktop).Scan(&desktops); err != nil {
		return nil, fmt.Errorf("count desktop clients: %w", err)
	}
	status := ClientStatusPending
	// Loopback/local clients and the very first client are trusted. The first
	// desktop is also trusted even if a mobile app connected first, so an
	// administrator can always reach the license management page.
	if input.Loopback || total == 0 || (clientType == ClientTypeDesktop && desktops == 0) {
		status = ClientStatusApproved
	}
	id := r.ids.Next()
	_, err = tx.ExecContext(ctx, `
		INSERT INTO sys_client
		    (id, tenant_id, client_id, client_type, name, status,
		     app_version, os, first_ip, last_ip, first_seen_at, last_seen_at,
		     approved_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, input.TenantID, clientID, clientType, name, status,
		appVersion, osName, ip, ip, now, now, nullableTime(status == ClientStatusApproved, now))
	if err != nil {
		return nil, fmt.Errorf("insert client: %w", err)
	}
	client := Client{
		ID: id, TenantID: input.TenantID, ClientID: clientID, Type: clientType,
		Name: name, Status: status, AppVersion: appVersion, OS: osName,
		FirstIP: ip, LastIP: ip, FirstSeenAt: now, LastSeenAt: now,
		Loopback: input.Loopback,
	}
	if status == ClientStatusApproved {
		approved := now
		client.ApprovedAt = &approved
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit client registration: %w", err)
	}
	if r.logger != nil {
		r.logger.Info("registered client",
			slog.String("client_id", clientID),
			slog.String("type", clientType),
			slog.String("status", status),
			slog.Bool("loopback", input.Loopback))
	}
	return &client, nil
}

// GetByClientID returns one client by its stable client id.
func (r *Registry) GetByClientID(ctx context.Context, tenantID int64, clientID string) (*Client, error) {
	if r == nil || r.db == nil {
		return nil, ErrClientNotFound
	}
	var scan clientScan
	err := r.db.QueryRowContext(ctx, `SELECT `+clientColumns+`
		FROM sys_client WHERE tenant_id = ? AND client_id = ?`, tenantID, clientID).
		Scan(scan.targets()...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrClientNotFound
	}
	if err != nil {
		return nil, err
	}
	return scan.client(), nil
}

// GetByID returns one client by database id.
func (r *Registry) GetByID(ctx context.Context, tenantID, id int64) (*Client, error) {
	if r == nil || r.db == nil {
		return nil, ErrClientNotFound
	}
	var scan clientScan
	err := r.db.QueryRowContext(ctx, `SELECT `+clientColumns+`
		FROM sys_client WHERE tenant_id = ? AND id = ?`, tenantID, id).
		Scan(scan.targets()...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrClientNotFound
	}
	if err != nil {
		return nil, err
	}
	return scan.client(), nil
}

// List returns clients filtered by status/type, newest first.
func (r *Registry) List(ctx context.Context, tenantID int64, status, clientType string) ([]Client, error) {
	if r == nil || r.db == nil {
		return []Client{}, nil
	}
	query := `SELECT ` + clientColumns + ` FROM sys_client WHERE tenant_id = ?`
	args := []any{tenantID}
	if value := strings.ToUpper(strings.TrimSpace(status)); value != "" {
		query += ` AND status = ?`
		args = append(args, value)
	}
	if value := NormalizeClientType(clientType); strings.TrimSpace(clientType) != "" {
		query += ` AND client_type = ?`
		args = append(args, value)
	}
	query += ` ORDER BY created_at DESC, id DESC LIMIT 500`

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Client, 0)
	for rows.Next() {
		var scan clientScan
		if err := rows.Scan(scan.targets()...); err != nil {
			return nil, err
		}
		out = append(out, *scan.client())
	}
	return out, rows.Err()
}

// Counts summarises approved/pending clients by type.
func (r *Registry) Counts(ctx context.Context, tenantID int64) (Counts, error) {
	var counts Counts
	if r == nil || r.db == nil {
		return counts, nil
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT client_type, status, COUNT(*)
		FROM sys_client WHERE tenant_id = ? AND client_id <> ?
		GROUP BY client_type, status`, tenantID, ServerLocalClientID)
	if err != nil {
		return counts, err
	}
	defer rows.Close()
	for rows.Next() {
		var clientType, status string
		var count int
		if err := rows.Scan(&clientType, &status, &count); err != nil {
			return counts, err
		}
		switch clientType + "/" + status {
		case ClientTypeDesktop + "/" + ClientStatusApproved:
			counts.DesktopApproved = count
		case ClientTypeMobile + "/" + ClientStatusApproved:
			counts.MobileApproved = count
		case ClientTypeDesktop + "/" + ClientStatusPending:
			counts.DesktopPending = count
		case ClientTypeMobile + "/" + ClientStatusPending:
			counts.MobilePending = count
		}
	}
	return counts, rows.Err()
}

// CountApproved returns the number of approved clients of one type.
func (r *Registry) CountApproved(ctx context.Context, tenantID int64, clientType string) (int, error) {
	if r == nil || r.db == nil {
		return 0, nil
	}
	var count int
	err := r.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM sys_client
		WHERE tenant_id = ? AND client_type = ? AND status = ? AND client_id <> ?`,
		tenantID, NormalizeClientType(clientType), ClientStatusApproved, ServerLocalClientID).Scan(&count)
	return count, err
}

// Approve marks a pending client as approved. Blocked clients must be restored
// first; approving them directly would silently undo a revocation.
func (r *Registry) Approve(ctx context.Context, tenantID, id, byUserID int64) (*Client, error) {
	client, err := r.GetByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	switch client.Status {
	case ClientStatusApproved:
		return client, nil
	case ClientStatusBlocked:
		return nil, apperr.Conflict("client is blocked; restore it before approving")
	}
	now := r.now.Now()
	if _, err := r.db.ExecContext(ctx, `
		UPDATE sys_client SET status = ?, approved_at = ?, approved_by = ?
		WHERE tenant_id = ? AND id = ? AND status = ?`,
		ClientStatusApproved, now, byUserID, tenantID, id, ClientStatusPending); err != nil {
		return nil, err
	}
	return r.GetByID(ctx, tenantID, id)
}

// Block revokes a client. The row is kept so the client cannot re-register.
func (r *Registry) Block(ctx context.Context, tenantID, id, byUserID int64) (*Client, error) {
	now := r.now.Now()
	result, err := r.db.ExecContext(ctx, `
		UPDATE sys_client SET status = ?, blocked_at = ?, blocked_by = ?
		WHERE tenant_id = ? AND id = ?`,
		ClientStatusBlocked, now, byUserID, tenantID, id)
	if err != nil {
		return nil, err
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return nil, ErrClientNotFound
	}
	return r.GetByID(ctx, tenantID, id)
}

// Restore returns a blocked client to the pending queue.
func (r *Registry) Restore(ctx context.Context, tenantID, id int64) (*Client, error) {
	result, err := r.db.ExecContext(ctx, `
		UPDATE sys_client
		SET status = ?, approved_at = NULL, approved_by = NULL,
		    blocked_at = NULL, blocked_by = NULL
		WHERE tenant_id = ? AND id = ?`,
		ClientStatusPending, tenantID, id)
	if err != nil {
		return nil, err
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return nil, ErrClientNotFound
	}
	return r.GetByID(ctx, tenantID, id)
}

// EnforceLimits revokes approved clients that exceed a newly imported license.
// The oldest approvals are kept; this makes a downgrade deterministic.
func (r *Registry) EnforceLimits(ctx context.Context, tenantID int64, limits Limits, mobileAllowed bool) error {
	if r == nil || r.db == nil {
		return nil
	}
	if !mobileAllowed {
		if _, err := r.db.ExecContext(ctx, `
			UPDATE sys_client SET status = ?, blocked_at = ?, blocked_by = NULL
			WHERE tenant_id = ? AND client_type = ? AND status = ? AND client_id <> ?`,
			ClientStatusBlocked, r.now.Now(), tenantID, ClientTypeMobile, ClientStatusApproved, ServerLocalClientID); err != nil {
			return err
		}
	}
	if err := r.enforceTypeLimit(ctx, tenantID, ClientTypeDesktop, limits.DesktopClients); err != nil {
		return err
	}
	if mobileAllowed {
		if err := r.enforceTypeLimit(ctx, tenantID, ClientTypeMobile, limits.MobileClients); err != nil {
			return err
		}
	}
	return nil
}

func (r *Registry) enforceTypeLimit(ctx context.Context, tenantID int64, clientType string, limit int) error {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id FROM sys_client
		WHERE tenant_id = ? AND client_type = ? AND status = ? AND client_id <> ?
		ORDER BY approved_at ASC, id ASC`, tenantID, clientType, ClientStatusApproved, ServerLocalClientID)
	if err != nil {
		return err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if len(ids) <= limit {
		return nil
	}
	now := r.now.Now()
	for _, id := range ids[limit:] {
		if _, err := r.db.ExecContext(ctx, `
			UPDATE sys_client SET status = ?, blocked_at = ?, blocked_by = NULL
			WHERE tenant_id = ? AND id = ?`,
			ClientStatusBlocked, now, tenantID, id); err != nil {
			return err
		}
		if r.logger != nil {
			r.logger.Warn("client blocked by license limit",
				slog.Int64("client_row_id", id),
				slog.String("type", clientType),
				slog.Int("limit", limit))
		}
	}
	return nil
}

// NormalizeClientType maps request values onto the two persisted types.
func NormalizeClientType(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case ClientTypeMobile, "app", "android", "ios":
		return ClientTypeMobile
	default:
		return ClientTypeDesktop
	}
}

// clientScan holds nullable columns so database/sql can represent SQL NULLs
// without relying on pointer-scanning quirks.
type clientScan struct {
	id          int64
	tenantID    int64
	clientID    string
	clientType  string
	name        string
	status      string
	appVersion  string
	os          string
	firstIP     string
	lastIP      string
	firstSeenAt time.Time
	lastSeenAt  time.Time
	approvedAt  sql.NullTime
	approvedBy  sql.NullInt64
	blockedAt   sql.NullTime
	blockedBy   sql.NullInt64
}

func (s *clientScan) targets() []any {
	return []any{
		&s.id, &s.tenantID, &s.clientID, &s.clientType, &s.name, &s.status,
		&s.appVersion, &s.os, &s.firstIP, &s.lastIP, &s.firstSeenAt, &s.lastSeenAt,
		&s.approvedAt, &s.approvedBy, &s.blockedAt, &s.blockedBy,
	}
}

func (s *clientScan) client() *Client {
	client := &Client{
		ID: s.id, TenantID: s.tenantID, ClientID: s.clientID, Type: s.clientType,
		Name: s.name, Status: s.status, AppVersion: s.appVersion, OS: s.os,
		FirstIP: s.firstIP, LastIP: s.lastIP,
		FirstSeenAt: s.firstSeenAt, LastSeenAt: s.lastSeenAt,
	}
	if s.approvedAt.Valid {
		value := s.approvedAt.Time
		client.ApprovedAt = &value
	}
	if s.approvedBy.Valid {
		value := s.approvedBy.Int64
		client.ApprovedBy = &value
	}
	if s.blockedAt.Valid {
		value := s.blockedAt.Time
		client.BlockedAt = &value
	}
	if s.blockedBy.Valid {
		value := s.blockedBy.Int64
		client.BlockedBy = &value
	}
	return client
}

func nullableTime(ok bool, value time.Time) any {
	if !ok {
		return nil
	}
	return value
}

func firstNonEmpty(value, fallback string) string {
	if strings.TrimSpace(value) != "" {
		return value
	}
	return fallback
}

func truncate(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return value[:max]
}
