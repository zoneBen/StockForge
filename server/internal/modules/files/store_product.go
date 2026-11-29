package files

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"stockforge/server/internal/core/audit"
)

const mediaSelect = `
	SELECT m.id, m.tenant_id, m.product_id, m.media_type, m.title, m.sort_order,
	       m.is_primary, m.created_at,
	       f.id, f.original_name, f.content_type, f.size_bytes, f.sha256
	FROM md_product_media m
	JOIN sys_file f ON f.id = m.file_id AND f.tenant_id = m.tenant_id AND f.deleted_at IS NULL
	WHERE m.tenant_id = ? AND m.product_id = ? AND m.deleted_at IS NULL`

const attachmentSelect = `
	SELECT a.id, a.tenant_id, a.product_id, a.title, a.remark, a.created_at,
	       f.id, f.original_name, f.content_type, f.size_bytes, f.sha256
	FROM md_product_attachment a
	JOIN sys_file f ON f.id = a.file_id AND f.tenant_id = a.tenant_id AND f.deleted_at IS NULL
	WHERE a.tenant_id = ? AND a.product_id = ? AND a.deleted_at IS NULL`

type scanner interface {
	Scan(dest ...any) error
}

type mediaRow struct {
	ID        int64
	TenantID  int64
	ProductID int64
	MediaType string
	Title     sql.NullString
	SortOrder int
	IsPrimary bool
	CreatedAt time.Time
	File      FileRef
}

type attachmentRow struct {
	ID        int64
	TenantID  int64
	ProductID int64
	Title     string
	Remark    sql.NullString
	CreatedAt time.Time
	File      FileRef
}

func scanMedia(sc scanner) (mediaRow, error) {
	var (
		row       mediaRow
		isPrimary int
	)
	err := sc.Scan(
		&row.ID, &row.TenantID, &row.ProductID, &row.MediaType, &row.Title,
		&row.SortOrder, &isPrimary, &row.CreatedAt,
		&row.File.ID, &row.File.OriginalName, &row.File.ContentType,
		&row.File.SizeBytes, &row.File.SHA256,
	)
	if err != nil {
		return mediaRow{}, err
	}
	row.IsPrimary = isPrimary == 1
	row.File.TenantID = row.TenantID
	return row, nil
}

func scanAttachment(sc scanner) (attachmentRow, error) {
	var row attachmentRow
	err := sc.Scan(
		&row.ID, &row.TenantID, &row.ProductID, &row.Title, &row.Remark, &row.CreatedAt,
		&row.File.ID, &row.File.OriginalName, &row.File.ContentType,
		&row.File.SizeBytes, &row.File.SHA256,
	)
	if err != nil {
		return attachmentRow{}, err
	}
	row.File.TenantID = row.TenantID
	return row, nil
}

func (s *Store) mediaDTO(row mediaRow) MediaDTO {
	return MediaDTO{
		ID:        idString(row.ID),
		ProductID: idString(row.ProductID),
		MediaType: row.MediaType,
		Title:     strPtr(row.Title),
		SortOrder: row.SortOrder,
		IsPrimary: row.IsPrimary,
		CreatedAt: row.CreatedAt.UTC().Format(time.RFC3339),
		File:      s.fileDTO(row.TenantID, row.File),
	}
}

func (s *Store) attachmentDTO(row attachmentRow) AttachmentDTO {
	return AttachmentDTO{
		ID:        idString(row.ID),
		ProductID: idString(row.ProductID),
		Title:     row.Title,
		Remark:    strPtr(row.Remark),
		CreatedAt: row.CreatedAt.UTC().Format(time.RFC3339),
		File:      s.fileDTO(row.TenantID, row.File),
	}
}

// ListMedia returns a product's images and videos ordered by sort_order, id.
func (s *Store) ListMedia(ctx context.Context, tenantID, productID int64) ([]MediaDTO, error) {
	ok, err := productExists(ctx, s.db, tenantID, productID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotFound
	}
	rows, err := s.db.QueryContext(ctx, mediaSelect+` ORDER BY m.sort_order, m.id`, tenantID, productID)
	if err != nil {
		return nil, fmt.Errorf("list product media: %w", err)
	}
	defer rows.Close()
	out := make([]MediaDTO, 0)
	for rows.Next() {
		row, err := scanMedia(rows)
		if err != nil {
			return nil, fmt.Errorf("scan product media: %w", err)
		}
		out = append(out, s.mediaDTO(row))
	}
	return out, rows.Err()
}

// CreateMedia validates limits/primacy and inserts a media row.
func (s *Store) CreateMedia(ctx context.Context, actor audit.Actor, productID int64, in MediaInput) (*MediaDTO, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin create media: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if ok, err := productExists(ctx, tx, actor.TenantID, productID); err != nil {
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
		SELECT COUNT(*) FROM md_product_media
		WHERE tenant_id = ? AND product_id = ? AND media_type = ? AND deleted_at IS NULL`,
		actor.TenantID, productID, in.MediaType).Scan(&existing); err != nil {
		return nil, fmt.Errorf("count product media: %w", err)
	}
	limit := MaxProductImages
	if in.MediaType == MediaVideo {
		limit = MaxProductVideos
	}
	if existing >= limit {
		return nil, ErrLimitReached
	}
	primary, err := resolveCreatePrimary(in.MediaType, in.IsPrimary, existing)
	if err != nil {
		return nil, ErrInvalidMedia
	}
	if primary {
		if _, err := tx.ExecContext(ctx, `
			UPDATE md_product_media SET is_primary = 0
			WHERE tenant_id = ? AND product_id = ? AND media_type = ? AND deleted_at IS NULL`,
			actor.TenantID, productID, MediaImage); err != nil {
			return nil, fmt.Errorf("clear primary media: %w", err)
		}
	}

	id := s.ids.Next()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO md_product_media
		    (id, tenant_id, product_id, file_id, media_type, title, sort_order, is_primary)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, actor.TenantID, productID, in.FileID, in.MediaType,
		nullString(in.Title), in.SortOrder, boolInt(primary),
	); err != nil {
		return nil, fmt.Errorf("insert product media: %w", err)
	}
	dto, err := s.getMedia(ctx, tx, actor.TenantID, productID, id)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit create media: %w", err)
	}
	return dto, nil
}

// UpdateMedia updates title/sort_order/is_primary of one media row.
func (s *Store) UpdateMedia(ctx context.Context, actor audit.Actor, productID, mediaID int64, in MediaUpdateInput) (*MediaDTO, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin update media: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var (
		mediaType string
		title     sql.NullString
		sortOrder int
		isPrimary int
	)
	err = tx.QueryRowContext(ctx, `
		SELECT media_type, title, sort_order, is_primary
		FROM md_product_media
		WHERE tenant_id = ? AND product_id = ? AND id = ? AND deleted_at IS NULL
		FOR UPDATE`, actor.TenantID, productID, mediaID).
		Scan(&mediaType, &title, &sortOrder, &isPrimary)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("load media: %w", err)
	}

	newTitle := title
	if in.Title != nil {
		newTitle = sql.NullString{String: strings.TrimSpace(*in.Title), Valid: strings.TrimSpace(*in.Title) != ""}
	}
	newSort := sortOrder
	if in.SortOrder != nil {
		newSort = *in.SortOrder
	}
	newPrimary := isPrimary == 1
	if in.IsPrimary != nil {
		if *in.IsPrimary && mediaType != MediaImage {
			return nil, ErrInvalidMedia
		}
		newPrimary = *in.IsPrimary
	}
	if newPrimary && mediaType == MediaImage {
		if _, err := tx.ExecContext(ctx, `
			UPDATE md_product_media SET is_primary = 0
			WHERE tenant_id = ? AND product_id = ? AND media_type = ?
			  AND id <> ? AND deleted_at IS NULL`,
			actor.TenantID, productID, MediaImage, mediaID); err != nil {
			return nil, fmt.Errorf("clear primary media: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE md_product_media SET title = ?, sort_order = ?, is_primary = ?
		WHERE tenant_id = ? AND product_id = ? AND id = ?`,
		newTitle, newSort, boolInt(newPrimary), actor.TenantID, productID, mediaID); err != nil {
		return nil, fmt.Errorf("update media: %w", err)
	}
	dto, err := s.getMedia(ctx, tx, actor.TenantID, productID, mediaID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit update media: %w", err)
	}
	return dto, nil
}

// DeleteMedia soft-deletes a media row and promotes the next image if needed.
func (s *Store) DeleteMedia(ctx context.Context, actor audit.Actor, productID, mediaID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete media: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var (
		mediaType string
		isPrimary int
	)
	err = tx.QueryRowContext(ctx, `
		SELECT media_type, is_primary FROM md_product_media
		WHERE tenant_id = ? AND product_id = ? AND id = ? AND deleted_at IS NULL
		FOR UPDATE`, actor.TenantID, productID, mediaID).Scan(&mediaType, &isPrimary)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("load media: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE md_product_media SET deleted_at = ?
		WHERE tenant_id = ? AND product_id = ? AND id = ?`,
		s.now.Now(), actor.TenantID, productID, mediaID); err != nil {
		return fmt.Errorf("delete media: %w", err)
	}
	if mediaType == MediaImage && isPrimary == 1 {
		candidates, err := remainingImageCandidates(ctx, tx, actor.TenantID, productID)
		if err != nil {
			return err
		}
		if promoteID := nextPrimaryID(candidates); promoteID != 0 {
			if _, err := tx.ExecContext(ctx, `
				UPDATE md_product_media SET is_primary = 1
				WHERE tenant_id = ? AND product_id = ? AND id = ?`,
				actor.TenantID, productID, promoteID); err != nil {
				return fmt.Errorf("promote primary media: %w", err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit delete media: %w", err)
	}
	return nil
}

// ListAttachments returns a product's attachments ordered by id.
func (s *Store) ListAttachments(ctx context.Context, tenantID, productID int64) ([]AttachmentDTO, error) {
	ok, err := productExists(ctx, s.db, tenantID, productID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotFound
	}
	rows, err := s.db.QueryContext(ctx, attachmentSelect+` ORDER BY a.id`, tenantID, productID)
	if err != nil {
		return nil, fmt.Errorf("list product attachments: %w", err)
	}
	defer rows.Close()
	out := make([]AttachmentDTO, 0)
	for rows.Next() {
		row, err := scanAttachment(rows)
		if err != nil {
			return nil, fmt.Errorf("scan product attachment: %w", err)
		}
		out = append(out, s.attachmentDTO(row))
	}
	return out, rows.Err()
}

// CreateAttachment inserts a product attachment.
func (s *Store) CreateAttachment(ctx context.Context, actor audit.Actor, productID int64, in AttachmentInput) (*AttachmentDTO, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin create attachment: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if ok, err := productExists(ctx, tx, actor.TenantID, productID); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrNotFound
	}
	if ok, err := fileExists(ctx, tx, actor.TenantID, in.FileID); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrNotFound
	}
	var existing int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM md_product_attachment
		WHERE tenant_id = ? AND product_id = ? AND deleted_at IS NULL`,
		actor.TenantID, productID).Scan(&existing); err != nil {
		return nil, fmt.Errorf("count product attachments: %w", err)
	}
	if existing >= MaxProductAttachments {
		return nil, ErrLimitReached
	}

	id := s.ids.Next()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO md_product_attachment
		    (id, tenant_id, product_id, file_id, title, remark)
		VALUES (?, ?, ?, ?, ?, ?)`,
		id, actor.TenantID, productID, in.FileID, in.Title, nullString(in.Remark),
	); err != nil {
		return nil, fmt.Errorf("insert product attachment: %w", err)
	}
	dto, err := s.getAttachment(ctx, tx, actor.TenantID, productID, id)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit create attachment: %w", err)
	}
	return dto, nil
}

// UpdateAttachment updates an attachment's title, remark or file.
func (s *Store) UpdateAttachment(ctx context.Context, actor audit.Actor, productID, attachmentID int64, in AttachmentUpdateInput) (*AttachmentDTO, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin update attachment: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var (
		fileID int64
		remark sql.NullString
	)
	err = tx.QueryRowContext(ctx, `
		SELECT file_id, remark FROM md_product_attachment
		WHERE tenant_id = ? AND product_id = ? AND id = ? AND deleted_at IS NULL
		FOR UPDATE`, actor.TenantID, productID, attachmentID).Scan(&fileID, &remark)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("load attachment: %w", err)
	}
	if in.FileID != nil {
		if ok, err := fileExists(ctx, tx, actor.TenantID, *in.FileID); err != nil {
			return nil, err
		} else if !ok {
			return nil, ErrNotFound
		}
		fileID = *in.FileID
	}
	newRemark := remark
	if in.Remark != nil {
		newRemark = sql.NullString{String: strings.TrimSpace(*in.Remark), Valid: strings.TrimSpace(*in.Remark) != ""}
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE md_product_attachment SET file_id = ?, title = ?, remark = ?
		WHERE tenant_id = ? AND product_id = ? AND id = ?`,
		fileID, in.Title, newRemark, actor.TenantID, productID, attachmentID); err != nil {
		return nil, fmt.Errorf("update attachment: %w", err)
	}
	dto, err := s.getAttachment(ctx, tx, actor.TenantID, productID, attachmentID)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit update attachment: %w", err)
	}
	return dto, nil
}

// DeleteAttachment soft-deletes an attachment.
func (s *Store) DeleteAttachment(ctx context.Context, actor audit.Actor, productID, attachmentID int64) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE md_product_attachment SET deleted_at = ?
		WHERE tenant_id = ? AND product_id = ? AND id = ? AND deleted_at IS NULL`,
		s.now.Now(), actor.TenantID, productID, attachmentID)
	if err != nil {
		return fmt.Errorf("delete attachment: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) getMedia(ctx context.Context, q queryer, tenantID, productID, mediaID int64) (*MediaDTO, error) {
	row := q.QueryRowContext(ctx, mediaSelect+`
		AND m.id = ?`, tenantID, productID, mediaID)
	parsed, err := scanMedia(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get media: %w", err)
	}
	dto := s.mediaDTO(parsed)
	return &dto, nil
}

func (s *Store) getAttachment(ctx context.Context, q queryer, tenantID, productID, attachmentID int64) (*AttachmentDTO, error) {
	row := q.QueryRowContext(ctx, attachmentSelect+`
		AND a.id = ?`, tenantID, productID, attachmentID)
	parsed, err := scanAttachment(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get attachment: %w", err)
	}
	dto := s.attachmentDTO(parsed)
	return &dto, nil
}

func fileContentType(ctx context.Context, q queryer, tenantID, fileID int64) (string, error) {
	var contentType string
	err := q.QueryRowContext(ctx, `
		SELECT content_type FROM sys_file
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, tenantID, fileID).Scan(&contentType)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("load file content type: %w", err)
	}
	return contentType, nil
}

func mediaMatchesContent(mediaType, contentType string) bool {
	switch mediaType {
	case MediaImage:
		return strings.HasPrefix(contentType, "image/")
	case MediaVideo:
		return strings.HasPrefix(contentType, "video/")
	default:
		return false
	}
}

func remainingImageCandidates(ctx context.Context, q queryer, tenantID, productID int64) ([]MediaCandidate, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, sort_order FROM md_product_media
		WHERE tenant_id = ? AND product_id = ? AND media_type = ? AND deleted_at IS NULL
		ORDER BY sort_order, id`, tenantID, productID, MediaImage)
	if err != nil {
		return nil, fmt.Errorf("list remaining images: %w", err)
	}
	defer rows.Close()
	out := make([]MediaCandidate, 0)
	for rows.Next() {
		var c MediaCandidate
		if err := rows.Scan(&c.ID, &c.SortOrder); err != nil {
			return nil, fmt.Errorf("scan remaining image: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
