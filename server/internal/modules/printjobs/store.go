package printjobs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/idgen"
)

// Store persists print jobs.
type Store struct {
	db  *sql.DB
	ids *idgen.Generator
	now clock.Clock
}

// NewStore builds a print-job store.
func NewStore(db *sql.DB, ids *idgen.Generator, now clock.Clock) *Store {
	if now == nil {
		now = clock.System{}
	}
	return &Store{db: db, ids: ids, now: now}
}

// Insert writes a PENDING job.
func (s *Store) Insert(ctx context.Context, job *Job) error {
	if job.ID == 0 {
		job.ID = s.ids.Next()
	}
	if job.Status == "" {
		job.Status = StatusPending
	}
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO doc_print_job
		    (id, tenant_id, user_id, doc_type, doc_id, doc_no, template_id, copies,
		     printer_name, paper_name, status, attempts, file_path, sha256, size_bytes, device)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?, ?)`,
		job.ID, job.TenantID, job.UserID, job.DocType, job.DocID, job.DocNo,
		nullableID(job.TemplateID), job.Copies, nullString(job.PrinterName),
		nullString(job.PaperName), job.Status, job.FilePath, job.SHA256, job.SizeBytes,
		nullString(job.Device)); err != nil {
		return fmt.Errorf("insert print job: %w", err)
	}
	return nil
}

// Get returns one job for a tenant.
func (s *Store) Get(ctx context.Context, tenantID, id int64) (*Job, error) {
	return s.scanJob(s.db.QueryRowContext(ctx, jobSelect+`
		WHERE tenant_id = ? AND id = ?`, tenantID, id))
}

// List returns jobs for a tenant, optionally only one user.
func (s *Store) List(ctx context.Context, tenantID int64, userID int64, status string, limit int) ([]Job, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	where := "WHERE tenant_id = ?"
	args := []any{tenantID}
	if userID > 0 {
		where += " AND user_id = ?"
		args = append(args, userID)
	}
	if status != "" {
		where += " AND status = ?"
		args = append(args, status)
	}
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, jobSelect+` `+where+`
		ORDER BY created_at DESC, id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, fmt.Errorf("list print jobs: %w", err)
	}
	defer rows.Close()
	out := make([]Job, 0)
	for rows.Next() {
		job, err := s.scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *job)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("print job rows: %w", err)
	}
	return out, nil
}

// Claim atomically moves the oldest PENDING job to PRINTING.
func (s *Store) Claim(ctx context.Context) (*Job, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin claim print job: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var id int64
	err = tx.QueryRowContext(ctx, `
		SELECT id FROM doc_print_job
		WHERE status = 'PENDING'
		ORDER BY created_at, id
		LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("select print job: %w", err)
	}
	now := s.now.Now().UTC()
	if _, err := tx.ExecContext(ctx, `
		UPDATE doc_print_job
		SET status = 'PRINTING', started_at = ?, attempts = attempts + 1
		WHERE id = ? AND status = 'PENDING'`, now, id); err != nil {
		return nil, fmt.Errorf("claim print job: %w", err)
	}
	job, err := s.scanJob(tx.QueryRowContext(ctx, jobSelect+` WHERE id = ?`, id))
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit claim print job: %w", err)
	}
	return job, nil
}

// Finish marks a job SUCCESS or FAILED. Failed jobs with attempts left are
// returned to PENDING for an automatic retry.
func (s *Store) Finish(ctx context.Context, tenantID, id int64, success bool, message string) error {
	now := s.now.Now().UTC()
	if success {
		_, err := s.db.ExecContext(ctx, `
			UPDATE doc_print_job
			SET status = 'SUCCESS', error_message = NULL, finished_at = ?
			WHERE tenant_id = ? AND id = ?`, now, tenantID, id)
		if err != nil {
			return fmt.Errorf("finish print job: %w", err)
		}
		return nil
	}
	if _, err := s.db.ExecContext(ctx, `
		UPDATE doc_print_job
		SET status = CASE WHEN attempts < ? THEN 'PENDING' ELSE 'FAILED' END,
		    error_message = ?,
		    finished_at = CASE WHEN attempts < ? THEN NULL ELSE ? END
		WHERE tenant_id = ? AND id = ?`,
		MaxAttempts, truncate(message, 500), MaxAttempts, now, tenantID, id); err != nil {
		return fmt.Errorf("fail print job: %w", err)
	}
	return nil
}

// FailNow marks a job FAILED immediately without an automatic retry. It is
// used for terminal configuration errors such as a deleted paper form.
func (s *Store) FailNow(ctx context.Context, tenantID, id int64, message string) error {
	now := s.now.Now().UTC()
	if _, err := s.db.ExecContext(ctx, `
		UPDATE doc_print_job
		SET status = 'FAILED', error_message = ?, finished_at = ?
		WHERE tenant_id = ? AND id = ?`,
		truncate(message, 500), now, tenantID, id); err != nil {
		return fmt.Errorf("fail print job permanently: %w", err)
	}
	return nil
}

// TemplateDefaultPrinter returns the template's configured default printer, or
// an empty string when the template has none or no longer exists.
func (s *Store) TemplateDefaultPrinter(ctx context.Context, tenantID, templateID int64) (string, error) {
	var name string
	err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(default_printer, '') FROM doc_template
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, tenantID, templateID).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("load template default printer: %w", err)
	}
	return name, nil
}

// DocNo returns the biz_document number for display on the job.
func (s *Store) DocNo(ctx context.Context, tenantID, docID int64) string {
	var docNo string
	if err := s.db.QueryRowContext(ctx, `
		SELECT doc_no FROM biz_document
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, tenantID, docID).Scan(&docNo); err != nil {
		return ""
	}
	return docNo
}

// Purge deletes finished jobs older than the retention window and returns
// their spool file paths.
func (s *Store) Purge(ctx context.Context, before time.Time) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, file_path FROM doc_print_job
		WHERE status IN ('SUCCESS', 'FAILED', 'CANCELED') AND created_at < ?`, before)
	if err != nil {
		return nil, fmt.Errorf("select expired print jobs: %w", err)
	}
	defer rows.Close()
	paths := make([]string, 0)
	ids := make([]int64, 0)
	for rows.Next() {
		var (
			id   int64
			path string
		)
		if err := rows.Scan(&id, &path); err != nil {
			return nil, fmt.Errorf("scan expired print job: %w", err)
		}
		ids = append(ids, id)
		paths = append(paths, path)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("expired print job rows: %w", err)
	}
	if len(ids) == 0 {
		return nil, nil
	}
	for _, id := range ids {
		if _, err := s.db.ExecContext(ctx, `DELETE FROM doc_print_job WHERE id = ?`, id); err != nil {
			return nil, fmt.Errorf("delete expired print job: %w", err)
		}
	}
	return paths, nil
}

const jobSelect = `
	SELECT id, tenant_id, user_id, doc_type, doc_id, doc_no, COALESCE(template_id, 0),
	       copies, COALESCE(printer_name, ''), COALESCE(paper_name, ''), status, attempts,
	       COALESCE(error_message, ''), file_path, sha256, size_bytes, COALESCE(device, ''),
	       created_at, started_at, finished_at
	FROM doc_print_job`

type rowScanner interface {
	Scan(dest ...any) error
}

func (s *Store) scanJob(row rowScanner) (*Job, error) {
	var (
		job               Job
		started, finished sql.NullTime
	)
	err := row.Scan(&job.ID, &job.TenantID, &job.UserID, &job.DocType, &job.DocID,
		&job.DocNo, &job.TemplateID, &job.Copies, &job.PrinterName, &job.PaperName,
		&job.Status, &job.Attempts, &job.ErrorMessage, &job.FilePath, &job.SHA256,
		&job.SizeBytes, &job.Device, &job.CreatedAt, &started, &finished)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("scan print job: %w", err)
	}
	job.StartedAt = nullTimePtr(started)
	job.FinishedAt = nullTimePtr(finished)
	return &job, nil
}
