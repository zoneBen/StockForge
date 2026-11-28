package printing

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
)

// Batch limits keep one response bounded for the base64 transport.
const (
	MaxBatchDocuments = 50
	MaxBatchPDFBytes  = 50 << 20
)

// BatchRenderInput is one merged print request.
type BatchRenderInput struct {
	DocType    string
	DocIDs     []string
	TemplateID string
	Device     string
}

// BatchRenderDTO is the merged PDF response.
type BatchRenderDTO struct {
	FileName    string `json:"file_name"`
	ContentType string `json:"content_type"`
	SHA256      string `json:"sha256"`
	SizeBytes   int64  `json:"size_bytes"`
	PDFBase64   string `json:"pdf_base64"`
	DocCount    int    `json:"doc_count"`
}

// RenderBatch renders each document with the normal per-document pipeline
// (permissions, masking, cache and print log), then merges the PDFs in request
// order into one file.
func (s *Service) RenderBatch(ctx context.Context, tenantID int64, caps *authx.Capabilities, actor audit.Actor, in BatchRenderInput) (*BatchRenderDTO, error) {
	docType := strings.ToUpper(strings.TrimSpace(in.DocType))
	if !supportedDocType(docType) {
		return nil, apperr.Validation("unsupported doc_type: " + in.DocType)
	}
	if len(in.DocIDs) == 0 {
		return nil, apperr.Validation("doc_ids is required")
	}
	if len(in.DocIDs) > MaxBatchDocuments {
		return nil, apperr.Validation(fmt.Sprintf("at most %d documents can be merged at once", MaxBatchDocuments))
	}
	seen := make(map[string]struct{}, len(in.DocIDs))
	readers := make([]io.ReadSeeker, 0, len(in.DocIDs))
	for index, raw := range in.DocIDs {
		docID := strings.TrimSpace(raw)
		if docID == "" {
			return nil, apperr.Validation("doc_ids contains an empty id")
		}
		if _, duplicate := seen[docID]; duplicate {
			return nil, apperr.Validation("doc_ids contains duplicates").WithField(fmt.Sprintf("doc_ids[%d]", index), "duplicate")
		}
		seen[docID] = struct{}{}

		rendered, err := s.Render(ctx, tenantID, caps, actor, RenderInput{
			DocType: docType, DocID: docID, TemplateID: in.TemplateID,
			Copies: 1, Device: in.Device,
		})
		if err != nil {
			return nil, err
		}
		data, err := base64.StdEncoding.DecodeString(rendered.PDFBase64)
		if err != nil {
			return nil, apperr.Internal("rendered PDF is not valid base64")
		}
		readers = append(readers, bytes.NewReader(data))
	}

	conf := model.NewDefaultConfiguration()
	var merged bytes.Buffer
	if err := api.MergeRaw(readers, &merged, false, conf); err != nil {
		return nil, apperr.Internal("merge PDF failed: " + err.Error())
	}
	data := merged.Bytes()
	if len(data) == 0 {
		return nil, apperr.Internal("merged PDF is empty")
	}
	if len(data) > MaxBatchPDFBytes {
		return nil, apperr.Validation(fmt.Sprintf("merged PDF exceeds %d MiB", MaxBatchPDFBytes>>20))
	}
	sum := sha256.Sum256(data)
	fileName := fmt.Sprintf("%s_%d份_%s.pdf", docTypeName(docType), len(in.DocIDs), time.Now().Format("20060102"))
	return &BatchRenderDTO{
		FileName: fileName, ContentType: "application/pdf",
		SHA256: hex.EncodeToString(sum[:]), SizeBytes: int64(len(data)),
		PDFBase64: base64.StdEncoding.EncodeToString(data), DocCount: len(in.DocIDs),
	}, nil
}
