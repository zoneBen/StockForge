package printing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"stockforge/server/internal/core/audit"
)

const termsSelect = `
	SELECT id, tenant_id, code, name, content, enabled, created_at, updated_at, deleted_at
	FROM doc_terms`

// ListTerms returns non-deleted terms, optionally including disabled entries.
func (s *Store) ListTerms(ctx context.Context, tenantID int64, includeDisabled bool) ([]Terms, error) {
	query := termsSelect + ` WHERE tenant_id = ? AND deleted_at IS NULL`
	if !includeDisabled {
		query += ` AND enabled = 1`
	}
	query += ` ORDER BY code, id`
	rows, err := s.db.QueryContext(ctx, query, tenantID)
	if err != nil {
		return nil, fmt.Errorf("list terms: %w", err)
	}
	defer rows.Close()
	var out []Terms
	for rows.Next() {
		t, err := scanTerms(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// GetTerms loads one terms entry by id.
func (s *Store) GetTerms(ctx context.Context, tenantID, id int64) (*Terms, error) {
	row := s.db.QueryRowContext(ctx, termsSelect+`
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, tenantID, id)
	t, err := scanTerms(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// GetTermsByCode loads one non-deleted terms entry by code.
func (s *Store) GetTermsByCode(ctx context.Context, tenantID int64, code string) (*Terms, error) {
	row := s.db.QueryRowContext(ctx, termsSelect+`
		WHERE tenant_id = ? AND code = ? AND deleted_at IS NULL`,
		tenantID, strings.ToUpper(strings.TrimSpace(code)))
	t, err := scanTerms(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// InsertTerms creates a terms entry and its audit row.
func (s *Store) InsertTerms(ctx context.Context, actor audit.Actor, t *Terms) error {
	now := s.now.Now()
	t.ID = s.ids.Next()
	t.CreatedAt, t.UpdatedAt = now, now
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin terms insert: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO doc_terms
		    (id, tenant_id, code, name, content, enabled, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.TenantID, t.Code, t.Name, t.Content, boolInt(t.Enabled), now, now); err != nil {
		if isDuplicate(err) {
			return ErrDuplicateCode
		}
		return fmt.Errorf("insert terms: %w", err)
	}
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: audit.ActionCreate, EntityType: "doc_terms", EntityID: t.ID,
		After: toTermsDTO(*t),
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit terms insert: %w", err)
	}
	return nil
}

// UpdateTerms updates a terms entry and appends an audit row.
func (s *Store) UpdateTerms(ctx context.Context, actor audit.Actor, t *Terms, before Terms) error {
	now := s.now.Now()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin terms update: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `
		UPDATE doc_terms
		SET code = ?, name = ?, content = ?, enabled = ?, updated_at = ?
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`,
		t.Code, t.Name, t.Content, boolInt(t.Enabled), now, t.TenantID, t.ID)
	if err != nil {
		if isDuplicate(err) {
			return ErrDuplicateCode
		}
		return fmt.Errorf("update terms: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	t.UpdatedAt = now
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: audit.ActionUpdate, EntityType: "doc_terms", EntityID: t.ID,
		Before: toTermsDTO(before), After: toTermsDTO(*t),
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit terms update: %w", err)
	}
	return nil
}

// DeleteTerms soft-deletes a terms entry. The code stays reserved by the unique
// (tenant_id, code) key; archived/template history keeps resolving the name.
func (s *Store) DeleteTerms(ctx context.Context, actor audit.Actor, tenantID, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin terms delete: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	row := tx.QueryRowContext(ctx, termsSelect+`
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, tenantID, id)
	before, err := scanTerms(row)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	now := s.now.Now()
	res, err := tx.ExecContext(ctx, `
		UPDATE doc_terms SET deleted_at = ?, updated_at = ?
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, now, now, tenantID, id)
	if err != nil {
		return fmt.Errorf("delete terms: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if err := s.audit.Write(ctx, tx, actor, audit.Entry{
		Action: auditActionDelete, EntityType: "doc_terms", EntityID: id,
		Before: toTermsDTO(before),
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit terms delete: %w", err)
	}
	return nil
}

func scanTerms(row rowScanner) (Terms, error) {
	var t Terms
	var enabled int
	var deletedAt sql.NullTime
	if err := row.Scan(&t.ID, &t.TenantID, &t.Code, &t.Name, &t.Content,
		&enabled, &t.CreatedAt, &t.UpdatedAt, &deletedAt); err != nil {
		return Terms{}, err
	}
	t.Enabled = enabled == 1
	if deletedAt.Valid {
		v := deletedAt.Time
		t.DeletedAt = &v
	}
	return t, nil
}
