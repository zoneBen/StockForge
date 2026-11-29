package files

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/filestore"
	"stockforge/server/internal/core/idgen"
)

// Domain errors mapped to HTTP errors by the service.
var (
	ErrNotFound     = errors.New("files: not found")
	ErrTooLarge     = errors.New("files: too large")
	ErrLimitReached = errors.New("files: limit reached")
	ErrInvalidMedia = errors.New("files: invalid media")
)

// Store is the DB and disk repository for files and product media.
type Store struct {
	db     *sql.DB
	ids    *idgen.Generator
	now    clock.Clock
	disk   *filestore.Store
	tokens *TokenSigner
}

// NewStore builds a store.
func NewStore(db *sql.DB, ids *idgen.Generator, now clock.Clock, disk *filestore.Store, tokens *TokenSigner) *Store {
	if now == nil {
		now = clock.System{}
	}
	return &Store{db: db, ids: ids, now: now, disk: disk, tokens: tokens}
}

func (s *Store) fileDTO(tenantID int64, f FileRef) FileDTO {
	dto := FileDTO{
		ID:          idString(f.ID),
		FileName:    f.OriginalName,
		ContentType: f.ContentType,
		SizeBytes:   f.SizeBytes,
		SHA256:      f.SHA256,
	}
	dto.URL, dto.ExpiresAt = s.signURL(tenantID, f.ID)
	return dto
}

// signURL builds a signed, server-relative content URL for a file id without
// loading the file row.
func (s *Store) signURL(tenantID, fileID int64) (string, string) {
	if s.tokens == nil || tenantID <= 0 || fileID <= 0 {
		return "", ""
	}
	token, expires := s.tokens.Sign(fileID, tenantID)
	return "/api/v1/files/" + idString(fileID) + "/content?token=" + url.QueryEscape(token),
		expires.UTC().Format(time.RFC3339)
}

func idString(id int64) string { return strconv.FormatInt(id, 10) }

func nullInt(v int64) any {
	if v <= 0 {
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

func strPtr(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	s := v.String
	return &s
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func productExists(ctx context.Context, q queryer, tenantID, productID int64) (bool, error) {
	var one int
	err := q.QueryRowContext(ctx, `
		SELECT 1 FROM md_product
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, tenantID, productID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check product: %w", err)
	}
	return true, nil
}

func fileExists(ctx context.Context, q queryer, tenantID, fileID int64) (bool, error) {
	var one int
	err := q.QueryRowContext(ctx, `
		SELECT 1 FROM sys_file
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, tenantID, fileID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check file: %w", err)
	}
	return true, nil
}
