// Package files implements the tenant-scoped file store, signed content URLs,
// and product media/attachment APIs. It reuses the existing
// masterdata.product.view/edit permissions.
package files

import "io"

// FileDTO is the client-facing file metadata. URL is a server-relative signed
// path; clients prefix their base URL.
type FileDTO struct {
	ID          string `json:"id"`
	FileName    string `json:"file_name"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
	SHA256      string `json:"sha256"`
	URL         string `json:"url"`
	ExpiresAt   string `json:"expires_at"`
}

// MediaDTO is one product image or video.
type MediaDTO struct {
	ID        string  `json:"id"`
	ProductID string  `json:"product_id"`
	MediaType string  `json:"media_type"`
	Title     *string `json:"title"`
	SortOrder int     `json:"sort_order"`
	IsPrimary bool    `json:"is_primary"`
	CreatedAt string  `json:"created_at"`
	File      FileDTO `json:"file"`
}

// DocumentMediaDTO is one image or video attached to a business document
// (for example proof-of-shipment media on a sales delivery).
type DocumentMediaDTO struct {
	ID         string  `json:"id"`
	DocumentID string  `json:"document_id"`
	MediaType  string  `json:"media_type"`
	Title      *string `json:"title"`
	SortOrder  int     `json:"sort_order"`
	CreatedAt  string  `json:"created_at"`
	File       FileDTO `json:"file"`
}

// DocumentMediaInput is a validated document media create request.
type DocumentMediaInput struct {
	FileID    int64
	MediaType string
	Title     string
	SortOrder int
}

// AttachmentDTO is one product manual or instruction file.
type AttachmentDTO struct {
	ID        string  `json:"id"`
	ProductID string  `json:"product_id"`
	Title     string  `json:"title"`
	Remark    *string `json:"remark"`
	CreatedAt string  `json:"created_at"`
	File      FileDTO `json:"file"`
}

// UploadInput is a validated upload about to be stored.
type UploadInput struct {
	OriginalName string
	DeclaredType string
	Kind         string
	Size         int64
	Reader       io.Reader
}

// FileUploadInput is passed to the store after MIME classification.
type FileUploadInput struct {
	OriginalName string
	ContentType  string
	Ext          string
	MaxBytes     int64
	Reader       io.Reader
}

// MediaInput is a validated media create request.
type MediaInput struct {
	FileID    int64
	MediaType string
	Title     string
	SortOrder int
	IsPrimary bool
}

// MediaUpdateInput carries optional media changes.
type MediaUpdateInput struct {
	Title     *string
	SortOrder *int
	IsPrimary *bool
}

// AttachmentInput is a validated attachment create request.
type AttachmentInput struct {
	FileID int64
	Title  string
	Remark string
}

// AttachmentUpdateInput carries optional attachment changes.
type AttachmentUpdateInput struct {
	FileID *int64
	Title  string
	Remark *string
}

// FileRef is the DB representation of a sys_file row.
type FileRef struct {
	ID           int64
	TenantID     int64
	OriginalName string
	ContentType  string
	SizeBytes    int64
	SHA256       string
	StorageKey   string
}

// Download is a resolved, authorized content stream.
type Download struct {
	File     FileRef
	OpenFile func() (io.ReadCloser, error)
}
