package notify

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/database"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/idgen"
)

// TestStoreIntegration exercises the SQL paths against MySQL. It is skipped
// unless STOCKFORGE_TEST_DSN is set (for example the local .runtime instance).
func TestStoreIntegration(t *testing.T) {
	dsn := os.Getenv("STOCKFORGE_TEST_DSN")
	if dsn == "" {
		t.Skip("STOCKFORGE_TEST_DSN is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		t.Fatalf("ping db: %v", err)
	}
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	ids := idgen.MustNew(991)
	tenantID := ids.Next()
	userID := ids.Next()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	cleanup := func() {
		_, _ = db.ExecContext(context.Background(),
			`DELETE r FROM sys_notification_recipient r
			 JOIN sys_notification n ON n.id = r.notification_id WHERE n.tenant_id = ?`, tenantID)
		for _, query := range []string{
			`DELETE FROM sys_notification WHERE tenant_id = ?`,
			`DELETE FROM sys_event WHERE tenant_id = ?`,
			`DELETE FROM sys_event_rule WHERE tenant_id = ?`,
			`DELETE FROM sys_notification_channel WHERE tenant_id = ?`,
			`DELETE FROM sys_config WHERE tenant_id = ?`,
			`DELETE FROM sys_audit_log WHERE tenant_id = ?`,
			`DELETE FROM sys_user WHERE tenant_id = ?`,
		} {
			_, _ = db.ExecContext(context.Background(), query, tenantID)
		}
	}
	defer cleanup()

	if _, err := db.ExecContext(ctx, `
		INSERT INTO sys_user (id, tenant_id, login_name, password_hash, display_name, status)
		VALUES (?, ?, ?, 'x', '通知测试用户', 1)`, userID, tenantID, fmt.Sprintf("notify-%d", userID)); err != nil {
		t.Fatalf("insert user: %v", err)
	}

	svc := New(Options{DB: db, IDs: ids, Now: clock.System{}, Logger: logger, RetryAttempts: 1})
	store := svc.store

	// Two audit rows for a default rule (record, no broadcast).
	for i, action := range []string{ActionCreate, ActionUpdate} {
		auditID := ids.Next()
		entityID := ids.Next()
		if _, err := db.ExecContext(ctx, `
			INSERT INTO sys_audit_log
			    (id, tenant_id, user_id, action, entity_type, entity_id, after_json, created_at)
			VALUES (?, ?, ?, ?, 'md_product', ?, ?, ?)`,
			auditID, tenantID, userID, action, entityID,
			[]byte(fmt.Sprintf(`{"name":"测试商品%d","code":"T%d"}`, i, i)),
			time.Now().UTC()); err != nil {
			t.Fatalf("insert audit: %v", err)
		}
	}

	processed, err := svc.dispatchTenant(ctx, tenantID)
	if err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	if processed != 2 {
		t.Fatalf("processed = %d", processed)
	}
	var eventCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sys_event WHERE tenant_id = ?`, tenantID).Scan(&eventCount); err != nil {
		t.Fatalf("count events: %v", err)
	}
	if eventCount != 2 {
		t.Fatalf("events = %d", eventCount)
	}
	cursor, err := store.AuditCursor(ctx, tenantID)
	if err != nil || cursor == 0 {
		t.Fatalf("cursor = %d, %v", cursor, err)
	}
	processed, err = svc.dispatchTenant(ctx, tenantID)
	if err != nil || processed != 0 {
		t.Fatalf("second dispatch = %d, %v", processed, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sys_event WHERE tenant_id = ?`, tenantID).Scan(&eventCount); err != nil || eventCount != 2 {
		t.Fatalf("events after second dispatch = %d, %v", eventCount, err)
	}

	// Record disabled, broadcast enabled: create the notification but no event.
	if err := store.UpsertRule(ctx, Rule{
		TenantID: tenantID, EventKey: "biz_document.APPROVE",
		RecordEnabled: false, BroadcastEnabled: true,
		Recipients: Recipients{All: true}, Channels: []string{"inapp"},
		Severity: SeveritySuccess,
	}); err != nil {
		t.Fatalf("upsert rule: %v", err)
	}
	auditID := ids.Next()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO sys_audit_log
		    (id, tenant_id, user_id, action, entity_type, entity_id, after_json, created_at)
		VALUES (?, ?, ?, 'APPROVE', 'biz_document', ?, ?, ?)`,
		auditID, tenantID, userID, ids.Next(),
		[]byte(`{"doc_no":"CG-INT-1","doc_type":"PURCHASE_RECEIPT","partner":{"name":"测试供应商"},"total_amount":"10.00"}`),
		time.Now().UTC()); err != nil {
		t.Fatalf("insert approve audit: %v", err)
	}
	if _, err := svc.dispatchTenant(ctx, tenantID); err != nil {
		t.Fatalf("approve dispatch: %v", err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sys_event WHERE tenant_id = ?`, tenantID).Scan(&eventCount); err != nil || eventCount != 2 {
		t.Fatalf("events after broadcast-only = %d, %v", eventCount, err)
	}
	var notificationID int64
	if err := db.QueryRowContext(ctx, `
		SELECT n.id FROM sys_notification n
		JOIN sys_notification_recipient r ON r.notification_id = n.id
		WHERE n.tenant_id = ? AND r.user_id = ?`, tenantID, userID).Scan(&notificationID); err != nil {
		t.Fatalf("notification not created: %v", err)
	}
	if count, err := svc.UnreadCount(ctx, tenantID, userID); err != nil || count != 1 {
		t.Fatalf("unread = %d, %v", count, err)
	}
	if err := svc.MarkRead(ctx, tenantID, userID, notificationID); err != nil {
		t.Fatalf("mark read: %v", err)
	}
	if count, err := svc.UnreadCount(ctx, tenantID, userID); err != nil || count != 0 {
		t.Fatalf("unread after read = %d, %v", count, err)
	}
	items, total, err := svc.Notifications(ctx, tenantID, userID, false, httpx.DefaultPagination())
	if err != nil || total != 1 || len(items) != 1 {
		t.Fatalf("notifications = %d/%d, %v", len(items), total, err)
	}
	if items[0].EventID != nil {
		t.Fatalf("broadcast-only notification event id = %v", *items[0].EventID)
	}
}
