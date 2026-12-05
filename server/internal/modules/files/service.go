package files

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/filestore"
	"stockforge/server/internal/core/scope"
)

// Service implements file and product-media use cases.
type Service struct {
	store *Store
}

// NewService builds the service.
func NewService(store *Store) *Service { return &Service{store: store} }

// SignFileURL returns a fresh signed content URL for a file id. It is used
// when another module embeds a signed reference (for example a product image)
// without loading the file metadata.
func (s *Service) SignFileURL(tenantID, fileID int64) (url string, expiresAt string) {
	if s.store == nil {
		return "", ""
	}
	return s.store.signURL(tenantID, fileID)
}

// GetFile returns file metadata and a fresh signed URL.
func (s *Service) GetFile(ctx context.Context, tenantID, fileID int64) (*FileDTO, error) {
	f, err := s.store.GetFile(ctx, tenantID, fileID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("file not found")
		}
		return nil, internal(err)
	}
	dto := s.store.fileDTO(tenantID, f)
	return &dto, nil
}

// ReadFile returns the stored bytes for a file inside the tenant.
func (s *Service) ReadFile(ctx context.Context, tenantID, fileID int64) ([]byte, string, error) {
	f, err := s.store.GetFile(ctx, tenantID, fileID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, "", apperr.NotFound("file not found")
		}
		return nil, "", internal(err)
	}
	rc, err := s.store.OpenFile(f)
	if err != nil {
		return nil, "", internal(err)
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(io.LimitReader(rc, f.SizeBytes+1))
	if err != nil {
		return nil, "", internal(err)
	}
	if int64(len(data)) > f.SizeBytes {
		return nil, "", internal(errors.New("file size changed on disk"))
	}
	return data, f.ContentType, nil
}

// Upload classifies, stores and records an uploaded file.
func (s *Service) Upload(ctx context.Context, actor audit.Actor, in UploadInput) (*FileDTO, error) {
	kind, err := NormalizeKind(in.Kind)
	if err != nil {
		return nil, apperr.Validation(err.Error())
	}
	limit := LimitForKind(kind)
	if in.Size > 0 && in.Size > limit {
		return nil, errTooLarge(kind, limit)
	}
	name := filestore.SanitizeFilename(in.OriginalName)

	head := make([]byte, 512)
	n, err := io.ReadFull(in.Reader, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return nil, internal(err)
	}
	head = head[:n]
	contentType, err := Classify(kind, in.DeclaredType, name, head)
	if err != nil {
		if errors.Is(err, ErrUnsupportedType) {
			return nil, apperr.Validation(err.Error())
		}
		return nil, internal(err)
	}

	reader := io.MultiReader(bytes.NewReader(head), in.Reader)
	dto, err := s.store.UploadFile(ctx, actor, FileUploadInput{
		OriginalName: name,
		ContentType:  contentType,
		Ext:          filestore.Extension(name),
		MaxBytes:     limit,
		Reader:       reader,
	})
	if errors.Is(err, ErrTooLarge) {
		return nil, errTooLarge(kind, limit)
	}
	if err != nil {
		return nil, internal(err)
	}
	return dto, nil
}

// ResolveDownload verifies a signed token and loads the bound file.
func (s *Service) ResolveDownload(ctx context.Context, fileID int64, token string) (*Download, error) {
	if s.store == nil || s.store.tokens == nil {
		return nil, apperr.Internal("file downloads are not configured")
	}
	boundFile, tenantID, err := s.store.tokens.Verify(token)
	if err != nil || boundFile != fileID {
		return nil, apperr.Unauthorized("invalid or expired download token")
	}
	f, err := s.store.GetFile(ctx, tenantID, fileID)
	if errors.Is(err, ErrNotFound) {
		return nil, apperr.NotFound("file not found")
	}
	if err != nil {
		return nil, internal(err)
	}
	return &Download{
		File:     f,
		OpenFile: func() (io.ReadCloser, error) { return s.store.OpenFile(f) },
	}, nil
}

// ListMedia returns images and videos for a product.
func (s *Service) ListMedia(ctx context.Context, tenantID, productID int64) ([]MediaDTO, error) {
	out, err := s.store.ListMedia(ctx, tenantID, productID)
	if err != nil {
		return nil, mapStoreError(err, "product not found")
	}
	return out, nil
}

// CreateMedia adds an image or video to a product.
func (s *Service) CreateMedia(ctx context.Context, actor audit.Actor, productID int64, in MediaInput) (*MediaDTO, error) {
	mediaType, err := normalizeMediaType(in.MediaType)
	if err != nil {
		return nil, err
	}
	in.MediaType = mediaType
	in.Title = strings.TrimSpace(in.Title)
	if len([]rune(in.Title)) > 128 {
		return nil, apperr.Validation("title must be at most 128 characters")
	}
	if mediaType == MediaVideo && in.IsPrimary {
		return nil, apperr.Validation("only images can be primary")
	}
	out, err := s.store.CreateMedia(ctx, actor, productID, in)
	if err != nil {
		return nil, mapStoreError(err, "product not found")
	}
	return out, nil
}

// UpdateMedia updates an image or video.
func (s *Service) UpdateMedia(ctx context.Context, actor audit.Actor, productID, mediaID int64, in MediaUpdateInput) (*MediaDTO, error) {
	if in.Title != nil {
		title := strings.TrimSpace(*in.Title)
		if len([]rune(title)) > 128 {
			return nil, apperr.Validation("title must be at most 128 characters")
		}
		in.Title = &title
	}
	out, err := s.store.UpdateMedia(ctx, actor, productID, mediaID, in)
	if err != nil {
		return nil, mapStoreError(err, "media not found")
	}
	return out, nil
}

// DeleteMedia removes an image or video from a product.
func (s *Service) DeleteMedia(ctx context.Context, actor audit.Actor, productID, mediaID int64) error {
	if err := s.store.DeleteMedia(ctx, actor, productID, mediaID); err != nil {
		return mapStoreError(err, "media not found")
	}
	return nil
}

// CheckDocumentAccess enforces the sales-delivery data scope before media is
// listed or changed.
func (s *Service) CheckDocumentAccess(ctx context.Context, tenantID int64, caps *authx.Capabilities, documentID int64) error {
	warehouseID, partnerID, ok, err := s.store.DocumentScope(ctx, tenantID, documentID)
	if err != nil {
		return internal(err)
	}
	if !ok {
		return apperr.NotFound("document not found")
	}
	resource := "sales.sales_delivery"
	warehouseIDs, restricted := scope.WarehouseIDs(caps, resource)
	if !scope.Contains(warehouseIDs, restricted, warehouseID) {
		return apperr.NotFound("document not found")
	}
	if partnerID != 0 {
		partnerIDs, partnerRestricted := scope.PartnerIDs(caps, resource)
		if !scope.Contains(partnerIDs, partnerRestricted, partnerID) {
			return apperr.NotFound("document not found")
		}
	}
	return nil
}

// ListDocumentMedia returns proof-of-shipment media for a sales delivery.
func (s *Service) ListDocumentMedia(ctx context.Context, tenantID, documentID int64) ([]DocumentMediaDTO, error) {
	out, err := s.store.ListDocumentMedia(ctx, tenantID, documentID)
	if err != nil {
		return nil, mapStoreError(err, "document not found")
	}
	return out, nil
}

// CreateDocumentMedia attaches an image or video to a sales delivery.
func (s *Service) CreateDocumentMedia(ctx context.Context, actor audit.Actor, documentID int64, in DocumentMediaInput) (*DocumentMediaDTO, error) {
	mediaType, err := normalizeMediaType(in.MediaType)
	if err != nil {
		return nil, err
	}
	in.MediaType = mediaType
	in.Title = strings.TrimSpace(in.Title)
	if len([]rune(in.Title)) > 128 {
		return nil, apperr.Validation("title must be at most 128 characters")
	}
	out, err := s.store.CreateDocumentMedia(ctx, actor, documentID, in)
	if err != nil {
		return nil, mapStoreError(err, "document not found")
	}
	return out, nil
}

// DeleteDocumentMedia removes an image or video from a sales delivery.
func (s *Service) DeleteDocumentMedia(ctx context.Context, actor audit.Actor, documentID, mediaID int64) error {
	if err := s.store.DeleteDocumentMedia(ctx, actor, documentID, mediaID); err != nil {
		return mapStoreError(err, "media not found")
	}
	return nil
}

// ListAttachments returns manuals and instructions for a product.
func (s *Service) ListAttachments(ctx context.Context, tenantID, productID int64) ([]AttachmentDTO, error) {
	out, err := s.store.ListAttachments(ctx, tenantID, productID)
	if err != nil {
		return nil, mapStoreError(err, "product not found")
	}
	return out, nil
}

// CreateAttachment adds an attachment to a product.
func (s *Service) CreateAttachment(ctx context.Context, actor audit.Actor, productID int64, in AttachmentInput) (*AttachmentDTO, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.Remark = strings.TrimSpace(in.Remark)
	if in.Title == "" {
		return nil, apperr.Validation("title is required")
	}
	if len([]rune(in.Title)) > 128 {
		return nil, apperr.Validation("title must be at most 128 characters")
	}
	if len([]rune(in.Remark)) > 500 {
		return nil, apperr.Validation("remark must be at most 500 characters")
	}
	out, err := s.store.CreateAttachment(ctx, actor, productID, in)
	if err != nil {
		return nil, mapStoreError(err, "product or file not found")
	}
	return out, nil
}

// UpdateAttachment updates a product attachment.
func (s *Service) UpdateAttachment(ctx context.Context, actor audit.Actor, productID, attachmentID int64, in AttachmentUpdateInput) (*AttachmentDTO, error) {
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" {
		return nil, apperr.Validation("title is required")
	}
	if len([]rune(in.Title)) > 128 {
		return nil, apperr.Validation("title must be at most 128 characters")
	}
	if in.Remark != nil {
		remark := strings.TrimSpace(*in.Remark)
		if len([]rune(remark)) > 500 {
			return nil, apperr.Validation("remark must be at most 500 characters")
		}
		in.Remark = &remark
	}
	out, err := s.store.UpdateAttachment(ctx, actor, productID, attachmentID, in)
	if err != nil {
		return nil, mapStoreError(err, "attachment, product or file not found")
	}
	return out, nil
}

// DeleteAttachment removes an attachment from a product.
func (s *Service) DeleteAttachment(ctx context.Context, actor audit.Actor, productID, attachmentID int64) error {
	if err := s.store.DeleteAttachment(ctx, actor, productID, attachmentID); err != nil {
		return mapStoreError(err, "attachment not found")
	}
	return nil
}

func normalizeMediaType(raw string) (string, error) {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case MediaImage:
		return MediaImage, nil
	case MediaVideo:
		return MediaVideo, nil
	default:
		return "", apperr.Validation("media_type must be IMAGE or VIDEO")
	}
}

func errTooLarge(kind string, limit int64) *apperr.Error {
	return apperr.Validation(kind + " file exceeds the " + formatMB(limit) + " limit").
		WithStatus(http.StatusRequestEntityTooLarge)
}

func formatMB(limit int64) string {
	mb := limit / (1 << 20)
	if mb <= 0 {
		return "upload"
	}
	return strconv.FormatInt(mb, 10) + " MB"
}

func mapStoreError(err error, notFoundMessage string) *apperr.Error {
	switch {
	case errors.Is(err, ErrNotFound):
		return apperr.NotFound(notFoundMessage)
	case errors.Is(err, ErrLimitReached):
		return apperr.Conflict("media or attachment limit reached")
	case errors.Is(err, ErrInvalidMedia):
		return apperr.Validation("media_type does not match the uploaded file")
	default:
		return internal(err)
	}
}

func internal(err error) *apperr.Error {
	return apperr.Internal("internal server error").WithCause(err)
}
