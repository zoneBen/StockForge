package files

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/httpx"
)

var secured = []map[string][]string{{"bearerAuth": {}}}

// Upload request: huma decodes the multipart file and optional kind field.
type uploadFileInput struct {
	RawBody huma.MultipartFormFiles[struct {
		File huma.FormFile `form:"file" required:"true" contentType:"application/octet-stream" doc:"File to upload"`
		Kind string        `form:"kind" required:"false" doc:"image, video or attachment (default attachment)"`
	}]
}

type fileContentInput struct {
	ID       string `path:"id" required:"true"`
	Token    string `query:"token" required:"true" doc:"Signed download token from the file DTO"`
	Download string `query:"download" doc:"Set to 1 to force attachment disposition"`
}

type productIDInput struct {
	ID string `path:"id" required:"true"`
}

type mediaIDInput struct {
	ID      string `path:"id" required:"true"`
	MediaID string `path:"mediaId" required:"true"`
}

type attachmentIDInput struct {
	ID           string `path:"id" required:"true"`
	AttachmentID string `path:"attachmentId" required:"true"`
}

type fileMetaInput struct {
	ID string `path:"id" required:"true"`
}

type createMediaRequest struct {
	ID   string `path:"id" required:"true"`
	Body struct {
		FileID    string `json:"file_id" required:"true"`
		MediaType string `json:"media_type" required:"true" doc:"IMAGE / VIDEO"`
		Title     string `json:"title,omitempty"`
		SortOrder *int   `json:"sort_order,omitempty"`
		IsPrimary *bool  `json:"is_primary,omitempty"`
	}
}

type updateMediaRequest struct {
	ID      string `path:"id" required:"true"`
	MediaID string `path:"mediaId" required:"true"`
	Body    struct {
		Title     *string `json:"title,omitempty"`
		SortOrder *int    `json:"sort_order,omitempty"`
		IsPrimary *bool   `json:"is_primary,omitempty"`
	}
}

type createDocumentMediaRequest struct {
	ID   string `path:"id" required:"true"`
	Body struct {
		FileID    string `json:"file_id" required:"true"`
		MediaType string `json:"media_type" required:"true" doc:"IMAGE / VIDEO"`
		Title     string `json:"title,omitempty"`
		SortOrder *int   `json:"sort_order,omitempty"`
	}
}

type createAttachmentRequest struct {
	ID   string `path:"id" required:"true"`
	Body struct {
		FileID string `json:"file_id" required:"true"`
		Title  string `json:"title" required:"true"`
		Remark string `json:"remark,omitempty"`
	}
}

type updateAttachmentRequest struct {
	ID           string `path:"id" required:"true"`
	AttachmentID string `path:"attachmentId" required:"true"`
	Body         struct {
		FileID *string `json:"file_id,omitempty"`
		Title  string  `json:"title" required:"true"`
		Remark *string `json:"remark,omitempty"`
	}
}

// Register mounts the file, product-media and product-attachment endpoints.
// A nil service still registers routes so OpenAPI generation works without a
// database.
func Register(api huma.API, svc *Service) {
	huma.Register(api, huma.Operation{
		OperationID: "files.upload",
		Method:      http.MethodPost,
		Path:        "/api/v1/files",
		Summary:     "Upload a product media or attachment file",
		Tags:        []string{"files"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequireAnyPerm(
			"masterdata.product.edit",
			"system.company.manage",
			"sales.sales_delivery.edit",
			"sales.sales_delivery.create",
			"sales.sales_delivery.approve",
		)},
	}, func(ctx context.Context, in *uploadFileInput) (*httpx.Item[FileDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("file service is not configured")
		}
		if in.RawBody.Form != nil {
			defer func() { _ = in.RawBody.Form.RemoveAll() }()
		}
		data := in.RawBody.Data()
		if data == nil || !data.File.IsSet {
			return nil, apperr.Validation("file is required")
		}
		defer func() { _ = data.File.Close() }()

		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		dto, err := svc.Upload(ctx, actor, UploadInput{
			OriginalName: data.File.Filename,
			DeclaredType: data.File.ContentType,
			Kind:         data.Kind,
			Size:         data.File.Size,
			Reader:       data.File,
		})
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *dto), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "files.get",
		Method:      http.MethodGet,
		Path:        "/api/v1/files/{id}",
		Summary:     "Get file metadata and a fresh signed URL",
		Tags:        []string{"files"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequireAnyPerm("masterdata.product.view", "system.company.manage")},
	}, func(ctx context.Context, in *fileMetaInput) (*httpx.Item[FileDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("file service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		out, err := svc.GetFile(ctx, tenantID, id)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "files.content",
		Method:      http.MethodGet,
		Path:        "/api/v1/files/{id}/content",
		Summary:     "Stream file bytes using a signed token",
		Tags:        []string{"files"},
	}, func(ctx context.Context, in *fileContentInput) (*huma.StreamResponse, error) {
		if svc == nil {
			return nil, apperr.Internal("file service is not configured")
		}
		fileID, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		download, err := svc.ResolveDownload(ctx, fileID, in.Token)
		if err != nil {
			return nil, err
		}
		body, err := download.OpenFile()
		if err != nil {
			return nil, internal(err)
		}
		disposition := "inline"
		if truthy(in.Download) {
			disposition = "attachment"
		}
		file := download.File
		return &huma.StreamResponse{Body: func(hctx huma.Context) {
			defer func() { _ = body.Close() }()
			hctx.SetHeader("Content-Type", file.ContentType)
			hctx.SetHeader("Content-Length", strconv.FormatInt(file.SizeBytes, 10))
			hctx.SetHeader("Content-Disposition", contentDisposition(disposition, file.OriginalName))
			hctx.SetHeader("X-Content-Type-Options", "nosniff")
			hctx.SetHeader("Cache-Control", "private, max-age=3600")
			hctx.SetStatus(http.StatusOK)
			_, _ = io.Copy(hctx.BodyWriter(), body)
		}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.product.media.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/products/{id}/media",
		Summary:     "List product images and videos",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.product.view")},
	}, func(ctx context.Context, in *productIDInput) (*httpx.List[MediaDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("file service is not configured")
		}
		productID, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.ListMedia(ctx, tenantID, productID)
		if err != nil {
			return nil, err
		}
		return httpx.NewList(httpx.TraceFrom(ctx), out, listPage(len(out)), int64(len(out))), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.product.media.create",
		Method:      http.MethodPost,
		Path:        "/api/v1/products/{id}/media",
		Summary:     "Attach an image or video to a product",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.product.edit")},
	}, func(ctx context.Context, in *createMediaRequest) (*httpx.Item[MediaDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("file service is not configured")
		}
		productID, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		fileID, err := parseID(in.Body.FileID)
		if err != nil {
			return nil, apperr.Validation("file_id must be a positive integer string")
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		sortOrder := 0
		if in.Body.SortOrder != nil {
			sortOrder = *in.Body.SortOrder
		}
		primary := in.Body.IsPrimary != nil && *in.Body.IsPrimary
		out, err := svc.CreateMedia(ctx, actor, productID, MediaInput{
			FileID:    fileID,
			MediaType: in.Body.MediaType,
			Title:     in.Body.Title,
			SortOrder: sortOrder,
			IsPrimary: primary,
		})
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.product.media.update",
		Method:      http.MethodPut,
		Path:        "/api/v1/products/{id}/media/{mediaId}",
		Summary:     "Update a product image or video",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.product.edit")},
	}, func(ctx context.Context, in *updateMediaRequest) (*httpx.Item[MediaDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("file service is not configured")
		}
		productID, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		mediaID, err := parseID(in.MediaID)
		if err != nil {
			return nil, err
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.UpdateMedia(ctx, actor, productID, mediaID, MediaUpdateInput{
			Title:     in.Body.Title,
			SortOrder: in.Body.SortOrder,
			IsPrimary: in.Body.IsPrimary,
		})
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.product.media.delete",
		Method:      http.MethodDelete,
		Path:        "/api/v1/products/{id}/media/{mediaId}",
		Summary:     "Remove a product image or video",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.product.edit")},
	}, func(ctx context.Context, in *mediaIDInput) (*httpx.Item[httpx.Empty], error) {
		if svc == nil {
			return nil, apperr.Internal("file service is not configured")
		}
		productID, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		mediaID, err := parseID(in.MediaID)
		if err != nil {
			return nil, err
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		if err := svc.DeleteMedia(ctx, actor, productID, mediaID); err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), httpx.Empty{OK: true}), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "documents.media.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/documents/{id}/media",
		Summary:     "List proof-of-shipment images and videos of a sales delivery",
		Tags:        []string{"documents"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("sales.sales_delivery.view")},
	}, func(ctx context.Context, in *productIDInput) (*httpx.List[DocumentMediaDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("file service is not configured")
		}
		documentID, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		if err := svc.CheckDocumentAccess(ctx, tenantID, authx.CapabilitiesFrom(ctx), documentID); err != nil {
			return nil, err
		}
		out, err := svc.ListDocumentMedia(ctx, tenantID, documentID)
		if err != nil {
			return nil, err
		}
		return httpx.NewList(httpx.TraceFrom(ctx), out, listPage(len(out)), int64(len(out))), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "documents.media.create",
		Method:      http.MethodPost,
		Path:        "/api/v1/documents/{id}/media",
		Summary:     "Attach an image or video to a sales delivery",
		Tags:        []string{"documents"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequireAnyPerm("sales.sales_delivery.edit", "sales.sales_delivery.approve")},
	}, func(ctx context.Context, in *createDocumentMediaRequest) (*httpx.Item[DocumentMediaDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("file service is not configured")
		}
		documentID, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		fileID, err := parseID(in.Body.FileID)
		if err != nil {
			return nil, apperr.Validation("file_id must be a positive integer string")
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		if err := svc.CheckDocumentAccess(ctx, actor.TenantID, authx.CapabilitiesFrom(ctx), documentID); err != nil {
			return nil, err
		}
		sortOrder := 0
		if in.Body.SortOrder != nil {
			sortOrder = *in.Body.SortOrder
		}
		out, err := svc.CreateDocumentMedia(ctx, actor, documentID, DocumentMediaInput{
			FileID:    fileID,
			MediaType: in.Body.MediaType,
			Title:     in.Body.Title,
			SortOrder: sortOrder,
		})
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "documents.media.delete",
		Method:      http.MethodDelete,
		Path:        "/api/v1/documents/{id}/media/{mediaId}",
		Summary:     "Remove an image or video from a sales delivery",
		Tags:        []string{"documents"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequireAnyPerm("sales.sales_delivery.edit", "sales.sales_delivery.approve")},
	}, func(ctx context.Context, in *mediaIDInput) (*httpx.Item[httpx.Empty], error) {
		if svc == nil {
			return nil, apperr.Internal("file service is not configured")
		}
		documentID, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		mediaID, err := parseID(in.MediaID)
		if err != nil {
			return nil, err
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		if err := svc.CheckDocumentAccess(ctx, actor.TenantID, authx.CapabilitiesFrom(ctx), documentID); err != nil {
			return nil, err
		}
		if err := svc.DeleteDocumentMedia(ctx, actor, documentID, mediaID); err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), httpx.Empty{OK: true}), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.product.attachments.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/products/{id}/attachments",
		Summary:     "List product attachments (manuals/instructions)",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.product.view")},
	}, func(ctx context.Context, in *productIDInput) (*httpx.List[AttachmentDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("file service is not configured")
		}
		productID, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.ListAttachments(ctx, tenantID, productID)
		if err != nil {
			return nil, err
		}
		return httpx.NewList(httpx.TraceFrom(ctx), out, listPage(len(out)), int64(len(out))), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.product.attachments.create",
		Method:      http.MethodPost,
		Path:        "/api/v1/products/{id}/attachments",
		Summary:     "Attach a manual or instruction file to a product",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.product.edit")},
	}, func(ctx context.Context, in *createAttachmentRequest) (*httpx.Item[AttachmentDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("file service is not configured")
		}
		productID, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		fileID, err := parseID(in.Body.FileID)
		if err != nil {
			return nil, apperr.Validation("file_id must be a positive integer string")
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.CreateAttachment(ctx, actor, productID, AttachmentInput{
			FileID: fileID,
			Title:  in.Body.Title,
			Remark: in.Body.Remark,
		})
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.product.attachments.update",
		Method:      http.MethodPut,
		Path:        "/api/v1/products/{id}/attachments/{attachmentId}",
		Summary:     "Update a product attachment",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.product.edit")},
	}, func(ctx context.Context, in *updateAttachmentRequest) (*httpx.Item[AttachmentDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("file service is not configured")
		}
		productID, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		attachmentID, err := parseID(in.AttachmentID)
		if err != nil {
			return nil, err
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		input := AttachmentUpdateInput{Title: in.Body.Title, Remark: in.Body.Remark}
		if in.Body.FileID != nil {
			fileID, err := parseID(*in.Body.FileID)
			if err != nil {
				return nil, apperr.Validation("file_id must be a positive integer string")
			}
			input.FileID = &fileID
		}
		out, err := svc.UpdateAttachment(ctx, actor, productID, attachmentID, input)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "masterdata.product.attachments.delete",
		Method:      http.MethodDelete,
		Path:        "/api/v1/products/{id}/attachments/{attachmentId}",
		Summary:     "Remove a product attachment",
		Tags:        []string{"masterdata"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("masterdata.product.edit")},
	}, func(ctx context.Context, in *attachmentIDInput) (*httpx.Item[httpx.Empty], error) {
		if svc == nil {
			return nil, apperr.Internal("file service is not configured")
		}
		productID, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		attachmentID, err := parseID(in.AttachmentID)
		if err != nil {
			return nil, err
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		if err := svc.DeleteAttachment(ctx, actor, productID, attachmentID); err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), httpx.Empty{OK: true}), nil
	})
}

func listPage(n int) httpx.Pagination {
	page := httpx.Pagination{Page: 1, PageSize: n}
	if page.PageSize == 0 {
		page.PageSize = httpx.DefaultPageSize
	}
	return page
}

func parseID(raw string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, apperr.Validation("id must be a positive integer string")
	}
	return id, nil
}

func tenantFrom(ctx context.Context) (int64, error) {
	ac := authx.FromContext(ctx)
	if ac == nil {
		return 0, apperr.Unauthorized("authentication required")
	}
	return ac.TenantID, nil
}

func actorFrom(ctx context.Context) (audit.Actor, error) {
	ac := authx.FromContext(ctx)
	if ac == nil {
		return audit.Actor{}, apperr.Unauthorized("authentication required")
	}
	return audit.Actor{TenantID: ac.TenantID, UserID: ac.UserID, TraceID: httpx.TraceFrom(ctx)}, nil
}

func truthy(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

// contentDisposition builds a header with an ASCII fallback and an RFC 5987
// UTF-8 filename, so non-ASCII names survive.
func contentDisposition(disposition, filename string) string {
	if filename == "" {
		filename = "file"
	}
	return fmt.Sprintf("%s; filename=%q; filename*=UTF-8''%s",
		disposition, asciiFilename(filename), rfc5987Encode(filename))
}

func asciiFilename(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r >= 0x20 && r < 0x7f && r != '"' && r != '\\':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "file"
	}
	return b.String()
}

func rfc5987Encode(value string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(value); i++ {
		c := value[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') ||
			(c >= '0' && c <= '9') || c == '-' || c == '.' || c == '_' || c == '~' {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(hex[c>>4])
		b.WriteByte(hex[c&0x0f])
	}
	return b.String()
}
