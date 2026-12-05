package files

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"stockforge/server/internal/core/audit"
)

// documentMediaSelect joins document media to their backing file. Media is
// tenant-scoped and soft-deleted.
const documentMediaSelect = `
	SELECT m.id, m.tenant_id, m.document_id, m.media_type, m.title, m.sort_order,
	       m.created_at,
	       f.id, f.original_name, f.content_type, f.size_bytes, f.sha256
	FROM biz_document_media m
	JOIN sys_file f ON f.id = m.file_id AND f.tenant_id = m.tenant_id AND f.deleted_at IS NULL
	WHERE m.tenant_id = ? AND m.document_id = ? AND m.deleted_at IS NULL`

type documentMediaRow struct {
	ID         int64
	TenantID   int64
	DocumentID int64
	MediaType  string
	Title      sql.NullString
	SortOrder  int
	CreatedAt  time.Time
	File       FileRef
}

func scanDocumentMedia(sc scanner) (documentMediaRow, error) {
	var row documentMediaRow
	err := sc.Scan(
		&row.ID, &row.TenantID, &row.DocumentID, &row.MediaType, &row.Title,
		&row.SortOrder, &row.CreatedAt,
		&row.File.ID, &row.File.OriginalName, &row.File.ContentType,
		&row.File.SizeBytes, &row.File.SHA256,
	)
	if err != nil {
		return documentMediaRow{}, err
	}
	row.File.TenantID = row.TenantID
	return row, nil
}

func (s *Store) documentMediaDTO(row documentMediaRow) DocumentMediaDTO {
	return DocumentMediaDTO{
		ID:         idString(row.ID),
		DocumentID: idString(row.DocumentID),
		MediaType:  row.MediaType,
		Title:      strPtr(row.Title),
		SortOrder:  row.SortOrder,
		CreatedAt:  row.CreatedAt.UTC().Format(time.RFC3339),
		File:       s.fileDTO(row.TenantID, row.File),
	}
}

// documentExists checks that a live document exists for the tenant and that
// its type is one that accepts proof-of-shipment media.
func documentExists(ctx context.Context, q queryer, tenantID, documentID int64) (bool, error) {
	var one int
	err := q.QueryRowContext(ctx, `
		SELECT 1 FROM biz_document
		WHERE tenant_id = ? AND id = ? AND doc_type = 'SALES_DELIVERY' AND deleted_at IS NULL`,
		tenantID, documentID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check document: %w", err)
	}
	return true, nil
}

// DocumentScope returns the warehouse and partner of a sales delivery, used
// for data-scope checks before exposing its media.
func (s *Store) DocumentScope(ctx context.Context, tenantID, documentID int64) (int64, int64, bool, error) {
	var (
		warehouseID int64
		partnerID   sql.NullInt64
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT warehouse_id, partner_id FROM biz_document
		WHERE tenant_id = ? AND id = ? AND doc_type = 'SALES_DELIVERY' AND deleted_at IS NULL`,
		tenantID, documentID).Scan(&warehouseID, &partnerID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, false, nil
	}
	if err != nil {
		return 0, 0, false, fmt.Errorf("load document scope: %w", err)
	}
	return warehouseID, partnerID.Int64, true, nil
}

// ListDocumentMedia returns a sales delivery's images and videos.
func (s *Store) ListDocumentMedia(ctx context.Context, tenantID, documentID int64) ([]DocumentMediaDTO, error) {
	ok, err := documentExists(ctx, s.db, tenantID, documentID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotFound
	}
	rows, err := s.db.QueryContext(ctx,
		documentMediaSelect+` ORDER BY m.sort_order, m.id`, tenantID, documentID)
	if err != nil {
		return nil, fmt.Errorf("list document media: %w", err)
	}
	defer rows.Close()
	out := make([]DocumentMediaDTO, 0)
	for rows.Next() {
		row, err := scanDocumentMedia(rows)
		if err != nil {
			return nil, fmt.Errorf("scan document media: %w", err)
		}
		out = append(out, s.documentMediaDTO(row))
	}
	return out, rows.Err()
}

// CreateDocumentMedia validates the file type and inserts a media row.
func (s *Store) CreateDocumentMedia(ctx context.Context, actor audit.Actor, documentID int64, in DocumentMediaInput) (*DocumentMediaDTO, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin create document media: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if ok, err := documentExists(ctx, tx, actor.TenantID, documentID); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrNotFound
	}
	contentType, err := fileContentType(ctx, tx, actor.TenantID, in.FileID)
	if err != nil {
		return nil, err
	}
	if !mediaMatchesContent(in.MediaType, contentType) {
		return nil, ErrInvalidMedia
	}

	var existing int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM biz_document_media
		WHERE tenant_id = ? AND document_id = ? AND deleted_at IS NULL`,
		actor.TenantID, documentID).Scan(&existing); err != nil {
		return nil, fmt.Errorf("count document media: %w", err)
	}
	if existing >= MaxDocumentMedia {
		return nil, ErrLimitReached
	}

	id := s.ids.Next()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO biz_document_media
		    (id, tenant_id, document_id, file_id, media_type, title, sort_order, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, actor.TenantID, documentID, in.FileID, in.MediaType,
		nullString(in.Title), in.SortOrder, s.now.Now(),
	); err != nil {
		return nil, fmt.Errorf("insert document media: %w", err)
	}
	dto, err := s.getDocumentMedia(ctx, tx, actor.TenantID, documentID, id)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit create document media: %w", err)
	}
	return dto, nil
}

// DeleteDocumentMedia soft-deletes one media row.
func (s *Store) DeleteDocumentMedia(ctx context.Context, actor audit.Actor, documentID, mediaID int64) error {
	result, err := s.db.ExecContext(ctx, `
		UPDATE biz_document_media SET deleted_at = ?
		WHERE tenant_id = ? AND document_id = ? AND id = ? AND deleted_at IS NULL`,
		s.now.Now(), actor.TenantID, documentID, mediaID)
	if err != nil {
		return fmt.Errorf("delete document media: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete document media rows: %w", err)
	}
	if affected == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) getDocumentMedia(ctx context.Context, q queryer, tenantID, documentID, mediaID int64) (*DocumentMediaDTO, error) {
	row := q.QueryRowContext(ctx, documentMediaSelect+` AND m.id = ?`, tenantID, documentID, mediaID)
	media, err := scanDocumentMedia(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get document media: %w", err)
	}
	dto := s.documentMediaDTO(media)
	return &dto, nil
}
