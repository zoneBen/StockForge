package backup

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Store persists backup policies, archives and run history. It is an interface
// so the backup engine can be unit tested without a real MySQL connection.
type Store interface {
	SeedPolicies(ctx context.Context, defaults []Policy) error
	TenantIDs(ctx context.Context) ([]int64, error)
	ListPolicies(ctx context.Context, tenantID int64) ([]Policy, error)
	GetPolicy(ctx context.Context, tenantID int64, kind Kind) (*Policy, error)
	UpdatePolicy(ctx context.Context, p Policy) error

	InsertArchive(ctx context.Context, a *Archive) error
	UpdateArchiveVerified(ctx context.Context, id int64, at time.Time) error
	LatestCompleteArchive(ctx context.Context, tenantID int64, kind Kind) (*Archive, error)
	ListArchives(ctx context.Context, tenantID int64, kind Kind) ([]Archive, error)
	DeleteArchive(ctx context.Context, id int64) error

	InsertRun(ctx context.Context, r *Run) error
	FinishRun(ctx context.Context, r *Run) error
	RecentRuns(ctx context.Context, tenantID int64, limit int) ([]Run, error)
	LastRun(ctx context.Context, tenantID int64, kind Kind) (*Run, error)

	// AcquireLock takes a DB-level named lock without waiting. The returned
	// release function must be called exactly once.
	AcquireLock(ctx context.Context, key string) (release func(), acquired bool, err error)
}

// NewSQLStore builds the MySQL-backed store.
func NewSQLStore(db *sql.DB) Store {
	if db == nil {
		return nil
	}
	return &sqlStore{db: db}
}

type sqlStore struct {
	db *sql.DB
}

const policyColumns = `tenant_id, kind, enabled, schedule, interval_hours, at_time, weekday, retention_days, updated_at`

func (s *sqlStore) SeedPolicies(ctx context.Context, defaults []Policy) error {
	if len(defaults) == 0 {
		return nil
	}
	tenants, err := s.TenantIDs(ctx)
	if err != nil {
		return err
	}
	if len(tenants) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin seed backup policies: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, tenantID := range tenants {
		for _, p := range defaults {
			if _, err := tx.ExecContext(ctx, `
				INSERT IGNORE INTO sys_backup_policy
				    (tenant_id, kind, enabled, schedule, interval_hours, at_time, weekday, retention_days)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
				tenantID, string(p.Kind), p.Enabled, p.Schedule,
				p.IntervalHours, p.AtTime, p.Weekday, p.RetentionDays,
			); err != nil {
				return fmt.Errorf("seed backup policy: %w", err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit seed backup policies: %w", err)
	}
	return nil
}

func (s *sqlStore) TenantIDs(ctx context.Context) ([]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM sys_tenant ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list tenants: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan tenant: %w", err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tenants: %w", err)
	}
	return out, nil
}

func (s *sqlStore) ListPolicies(ctx context.Context, tenantID int64) ([]Policy, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+policyColumns+`
		FROM sys_backup_policy
		WHERE tenant_id = ?
		ORDER BY kind`, tenantID)
	if err != nil {
		return nil, fmt.Errorf("list backup policies: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []Policy
	for rows.Next() {
		p, err := scanPolicy(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate backup policies: %w", err)
	}
	return out, nil
}

func (s *sqlStore) GetPolicy(ctx context.Context, tenantID int64, kind Kind) (*Policy, error) {
	p, err := scanPolicy(s.db.QueryRowContext(ctx, `
		SELECT `+policyColumns+`
		FROM sys_backup_policy
		WHERE tenant_id = ? AND kind = ?`, tenantID, string(kind)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load backup policy: %w", err)
	}
	return p, nil
}

func (s *sqlStore) UpdatePolicy(ctx context.Context, p Policy) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sys_backup_policy
		    (tenant_id, kind, enabled, schedule, interval_hours, at_time, weekday, retention_days)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
		    enabled = VALUES(enabled),
		    schedule = VALUES(schedule),
		    interval_hours = VALUES(interval_hours),
		    at_time = VALUES(at_time),
		    weekday = VALUES(weekday),
		    retention_days = VALUES(retention_days),
		    updated_at = CURRENT_TIMESTAMP(3)`,
		p.TenantID, string(p.Kind), p.Enabled, p.Schedule,
		p.IntervalHours, p.AtTime, p.Weekday, p.RetentionDays,
	)
	if err != nil {
		return fmt.Errorf("update backup policy: %w", err)
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanPolicy(row rowScanner) (*Policy, error) {
	var (
		p       Policy
		kind    string
		enabled bool
		atTime  string
		updated time.Time
	)
	if err := row.Scan(&p.TenantID, &kind, &enabled, &p.Schedule, &p.IntervalHours,
		&atTime, &p.Weekday, &p.RetentionDays, &updated); err != nil {
		return nil, err
	}
	p.Kind = Kind(kind)
	p.Enabled = enabled
	p.AtTime = strings.TrimSpace(atTime)
	p.UpdatedAt = updated
	return &p, nil
}

const archiveColumns = `id, tenant_id, name, kind, size_bytes, file_count, database_bytes,
	fingerprint, created_at, last_verified_at, status, manifest`

func (s *sqlStore) InsertArchive(ctx context.Context, a *Archive) error {
	if a == nil {
		return errors.New("backup: nil archive")
	}
	var manifestValue any
	if len(a.Manifest) > 0 {
		manifestValue = []byte(a.Manifest)
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sys_backup_archive
		    (id, tenant_id, name, kind, size_bytes, file_count, database_bytes,
		     fingerprint, created_at, last_verified_at, status, manifest)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, a.TenantID, a.Name, string(a.Kind), a.SizeBytes, a.FileCount,
		a.DatabaseBytes, nullString(a.Fingerprint), a.CreatedAt.UTC(),
		a.LastVerifiedAt, a.Status, manifestValue,
	)
	if err != nil {
		return fmt.Errorf("insert backup archive: %w", err)
	}
	return nil
}

func (s *sqlStore) UpdateArchiveVerified(ctx context.Context, id int64, at time.Time) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE sys_backup_archive SET last_verified_at = ? WHERE id = ?`, at.UTC(), id)
	if err != nil {
		return fmt.Errorf("update archive verification: %w", err)
	}
	return nil
}

func (s *sqlStore) LatestCompleteArchive(ctx context.Context, tenantID int64, kind Kind) (*Archive, error) {
	a, err := scanArchive(s.db.QueryRowContext(ctx, `
		SELECT `+archiveColumns+`
		FROM sys_backup_archive
		WHERE tenant_id = ? AND kind = ? AND status = 'COMPLETE'
		ORDER BY created_at DESC, id DESC
		LIMIT 1`, tenantID, string(kind)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load latest archive: %w", err)
	}
	return a, nil
}

func (s *sqlStore) ListArchives(ctx context.Context, tenantID int64, kind Kind) ([]Archive, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+archiveColumns+`
		FROM sys_backup_archive
		WHERE tenant_id = ? AND kind = ?
		ORDER BY created_at DESC, id DESC`, tenantID, string(kind))
	if err != nil {
		return nil, fmt.Errorf("list archives: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []Archive
	for rows.Next() {
		a, err := scanArchive(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate archives: %w", err)
	}
	return out, nil
}

func (s *sqlStore) DeleteArchive(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sys_backup_archive WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete archive row: %w", err)
	}
	return nil
}

func scanArchive(row rowScanner) (*Archive, error) {
	var (
		a        Archive
		kind     string
		fp       sql.NullString
		verified sql.NullTime
		manifest []byte
	)
	if err := row.Scan(&a.ID, &a.TenantID, &a.Name, &kind, &a.SizeBytes, &a.FileCount,
		&a.DatabaseBytes, &fp, &a.CreatedAt, &verified, &a.Status, &manifest); err != nil {
		return nil, err
	}
	a.Kind = Kind(kind)
	if fp.Valid {
		a.Fingerprint = fp.String
	}
	if verified.Valid {
		v := verified.Time
		a.LastVerifiedAt = &v
	}
	if len(manifest) > 0 {
		a.Manifest = json.RawMessage(manifest)
	}
	return &a, nil
}

const runColumns = `id, tenant_id, kind, trigger_type, status, started_at, finished_at,
	archive_name, message, error_message, skipped_reason`

func (s *sqlStore) InsertRun(ctx context.Context, r *Run) error {
	if r == nil {
		return errors.New("backup: nil run")
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sys_backup_run
		    (id, tenant_id, kind, trigger_type, status, started_at, finished_at,
		     archive_name, message, error_message, skipped_reason)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.ID, r.TenantID, string(r.Kind), string(r.Trigger), string(r.Status),
		r.StartedAt.UTC(), r.FinishedAt, nullString(r.ArchiveName),
		nullString(r.Message), nullString(r.ErrorMessage), nullString(r.SkippedReason),
	)
	if err != nil {
		return fmt.Errorf("insert backup run: %w", err)
	}
	return nil
}

func (s *sqlStore) FinishRun(ctx context.Context, r *Run) error {
	if r == nil {
		return errors.New("backup: nil run")
	}
	_, err := s.db.ExecContext(ctx, `
		UPDATE sys_backup_run SET
		    status = ?, finished_at = ?, archive_name = ?, message = ?,
		    error_message = ?, skipped_reason = ?
		WHERE id = ?`,
		string(r.Status), r.FinishedAt, nullString(r.ArchiveName),
		nullString(r.Message), nullString(r.ErrorMessage), nullString(r.SkippedReason),
		r.ID,
	)
	if err != nil {
		return fmt.Errorf("finish backup run: %w", err)
	}
	return nil
}

func (s *sqlStore) RecentRuns(ctx context.Context, tenantID int64, limit int) ([]Run, error) {
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+runColumns+`
		FROM sys_backup_run
		WHERE tenant_id = ?
		ORDER BY started_at DESC, id DESC
		LIMIT ?`, tenantID, limit)
	if err != nil {
		return nil, fmt.Errorf("list backup runs: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []Run
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate backup runs: %w", err)
	}
	return out, nil
}

func (s *sqlStore) LastRun(ctx context.Context, tenantID int64, kind Kind) (*Run, error) {
	r, err := scanRun(s.db.QueryRowContext(ctx, `
		SELECT `+runColumns+`
		FROM sys_backup_run
		WHERE tenant_id = ? AND kind = ? AND status IN ('SUCCESS', 'FAILED', 'SKIPPED')
		ORDER BY started_at DESC, id DESC
		LIMIT 1`, tenantID, string(kind)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load last backup run: %w", err)
	}
	return r, nil
}

func scanRun(row rowScanner) (*Run, error) {
	var (
		r            Run
		kind         string
		trigger      string
		status       string
		finished     sql.NullTime
		archiveName  sql.NullString
		message      sql.NullString
		errorMessage sql.NullString
		skipped      sql.NullString
	)
	if err := row.Scan(&r.ID, &r.TenantID, &kind, &trigger, &status, &r.StartedAt,
		&finished, &archiveName, &message, &errorMessage, &skipped); err != nil {
		return nil, err
	}
	r.Kind = Kind(kind)
	r.Trigger = Trigger(trigger)
	r.Status = RunStatus(status)
	if finished.Valid {
		v := finished.Time
		r.FinishedAt = &v
	}
	r.ArchiveName = archiveName.String
	r.Message = message.String
	r.ErrorMessage = errorMessage.String
	r.SkippedReason = skipped.String
	return &r, nil
}

func (s *sqlStore) AcquireLock(ctx context.Context, key string) (func(), bool, error) {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return nil, false, fmt.Errorf("acquire backup lock connection: %w", err)
	}
	var got sql.NullInt64
	if err := conn.QueryRowContext(ctx, `SELECT GET_LOCK(?, 0)`, key).Scan(&got); err != nil {
		_ = conn.Close()
		return nil, false, fmt.Errorf("acquire backup lock: %w", err)
	}
	if !got.Valid || got.Int64 != 1 {
		_ = conn.Close()
		return nil, false, nil
	}
	release := func() {
		releaseCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = conn.ExecContext(releaseCtx, `SELECT RELEASE_LOCK(?)`, key)
		_ = conn.Close()
	}
	return release, true, nil
}

func nullString(v string) any {
	if v == "" {
		return nil
	}
	return v
}
