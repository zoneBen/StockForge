// Package audit appends immutable audit rows (docs/03 §13.1). It is used by
// write use-cases inside their transaction so the audit and the change commit
// atomically.
package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/database"
	"stockforge/server/internal/core/idgen"
)

// Action values stored in sys_audit_log.action.
const (
	ActionCreate    = "CREATE"
	ActionUpdate    = "UPDATE"
	ActionSubmit    = "SUBMIT"
	ActionApprove   = "APPROVE"
	ActionUnapprove = "UNAPPROVE"
	ActionVoid      = "VOID"
)

// Actor identifies who performed the write and from where.
type Actor struct {
	TenantID  int64
	UserID    int64
	IP        string
	UserAgent string
	TraceID   string
}

// Writer appends audit entries.
type Writer struct {
	ids *idgen.Generator
	now clock.Clock
}

// New builds an audit writer.
func New(ids *idgen.Generator, now clock.Clock) *Writer {
	if now == nil {
		now = clock.System{}
	}
	return &Writer{ids: ids, now: now}
}

// Entry is one audit row. Before/After are marshaled to JSON.
type Entry struct {
	Action     string
	EntityType string
	EntityID   int64
	Before     any
	After      any
}

// Write inserts the entry using db (a *sql.DB or *sql.Tx).
func (w *Writer) Write(ctx context.Context, db database.DBTX, actor Actor, e Entry) error {
	if w == nil || w.ids == nil {
		return fmt.Errorf("audit writer is not configured")
	}
	before, err := marshalNullable(e.Before)
	if err != nil {
		return err
	}
	after, err := marshalNullable(e.After)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `
		INSERT INTO sys_audit_log
		    (id, tenant_id, user_id, action, entity_type, entity_id,
		     before_json, after_json, ip, user_agent, trace_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		w.ids.Next(), actor.TenantID, nullInt(actor.UserID), e.Action, e.EntityType,
		nullInt(e.EntityID), before, after, nullString(actor.IP), nullString(actor.UserAgent),
		nullString(actor.TraceID), w.now.Now(),
	)
	if err != nil {
		return fmt.Errorf("insert audit log: %w", err)
	}
	return nil
}

func marshalNullable(v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("marshal audit payload: %w", err)
	}
	return b, nil
}

func nullInt(v int64) any {
	if v == 0 {
		return nil
	}
	return v
}

func nullString(v string) any {
	if v == "" {
		return nil
	}
	return v
}

// Ensure the package compiles against both DB and Tx.
var _ database.DBTX = (*sql.Tx)(nil)
