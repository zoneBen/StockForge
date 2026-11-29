package files

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"

	"stockforge/server/internal/core/audit"
)

// UploadFile writes the bytes to disk and inserts the sys_file row. The file
// id is allocated here so the storage key and DB row agree.
func (s *Store) UploadFile(ctx context.Context, actor audit.Actor, in FileUploadInput) (*FileDTO, error) {
	if s.disk == nil {
		return nil, errors.New("files: storage is not configured")
	}
	id := s.ids.Next()
	saved, err := s.disk.Save(actor.TenantID, id, in.Ext, io.LimitReader(in.Reader, in.MaxBytes+1))
	if err != nil {
		return nil, err
	}
	if saved.SizeBytes > in.MaxBytes {
		_ = s.disk.Remove(saved.StorageKey)
		return nil, ErrTooLarge
	}
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO sys_file
		    (id, tenant_id, original_name, content_type, size_bytes, sha256,
		     storage_key, created_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, actor.TenantID, in.OriginalName, in.ContentType, saved.SizeBytes,
		saved.SHA256, saved.StorageKey, nullInt(actor.UserID), s.now.Now(),
	); err != nil {
		_ = s.disk.Remove(saved.StorageKey)
		return nil, fmt.Errorf("insert file: %w", err)
	}
	ref := FileRef{
		ID:           id,
		TenantID:     actor.TenantID,
		OriginalName: in.OriginalName,
		ContentType:  in.ContentType,
		SizeBytes:    saved.SizeBytes,
		SHA256:       saved.SHA256,
		StorageKey:   saved.StorageKey,
	}
	dto := s.fileDTO(actor.TenantID, ref)
	return &dto, nil
}

// GetFile loads a live file for its tenant.
func (s *Store) GetFile(ctx context.Context, tenantID, id int64) (FileRef, error) {
	var f FileRef
	err := s.db.QueryRowContext(ctx, `
		SELECT id, tenant_id, original_name, content_type, size_bytes, sha256, storage_key
		FROM sys_file
		WHERE tenant_id = ? AND id = ? AND deleted_at IS NULL`, tenantID, id).
		Scan(&f.ID, &f.TenantID, &f.OriginalName, &f.ContentType, &f.SizeBytes, &f.SHA256, &f.StorageKey)
	if errors.Is(err, sql.ErrNoRows) {
		return FileRef{}, ErrNotFound
	}
	if err != nil {
		return FileRef{}, fmt.Errorf("get file: %w", err)
	}
	return f, nil
}

// OpenFile opens the stored bytes for a file row.
func (s *Store) OpenFile(f FileRef) (io.ReadCloser, error) {
	if s.disk == nil {
		return nil, errors.New("files: storage is not configured")
	}
	return s.disk.Open(f.StorageKey)
}
