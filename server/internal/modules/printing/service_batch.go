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
	MaxBatchDocuments  = 50
	MaxBatchPDFBytes   = 50 << 20
	MaxBatchInputBytes = 100 << 20
	// MaxBatchPrintUnits caps the expanded document count (documents * copies).
	MaxBatchPrintUnits = 200
)

// BatchRenderInput is one merged print request.
type BatchRenderInput struct {
	DocType    string
	DocIDs     []string
	TemplateID string
	Copies     int
	Device     string
	Force      bool
	// TriggerSource is recorded on every render and the merged batch log.
	TriggerSource string
}

// BatchRenderDTO is the merged PDF response.
type BatchRenderDTO struct {
	FileName    string `json:"file_name"`
	ContentType string `json:"content_type"`
	SHA256      string `json:"sha256"`
	SizeBytes   int64  `json:"size_bytes"`
	PDFBase64   string `json:"pdf_base64"`
	DocCount    int    `json:"doc_count"`
	Copies      int    `json:"copies"`
	PageCount   *int   `json:"page_count"`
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
	copies := in.Copies
	if copies == 0 {
		copies = 1
	}
	if copies < 1 || copies > 99 {
		return nil, apperr.Validation("copies must be between 1 and 99")
	}
	totalCopies := len(in.DocIDs) * copies
	if totalCopies > MaxBatchPrintUnits {
		return nil, apperr.Validation(fmt.Sprintf("documents × copies must not exceed %d", MaxBatchPrintUnits))
	}

	trigger := normalizeTriggerSource(in.TriggerSource)
	if strings.TrimSpace(in.TriggerSource) == "" {
		trigger = "BATCH"
	}
	seen := make(map[string]struct{}, len(in.DocIDs))
	readers := make([]io.ReadSeeker, 0, totalCopies)
	totalInputBytes := 0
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
			Copies: copies, Device: in.Device, Force: in.Force,
			TriggerSource: trigger,
		})
		if err != nil {
			return nil, err
		}
		data, err := base64.StdEncoding.DecodeString(rendered.PDFBase64)
		if err != nil {
			return nil, apperr.Internal("rendered PDF is not valid base64")
		}
		if len(data) > MaxPDFBytes {
			return nil, apperr.Validation(fmt.Sprintf("document %s PDF exceeds %d MiB", docID, MaxPDFBytes>>20))
		}
		totalInputBytes += len(data)
		if totalInputBytes > MaxBatchInputBytes {
			return nil, apperr.Validation(fmt.Sprintf("batch input PDFs exceed %d MiB", MaxBatchInputBytes>>20))
		}
		// MergeRaw consumes each reader, so every copy needs its own cursor over
		// the shared decoded bytes.
		for i := 0; i < copies; i++ {
			readers = append(readers, bytes.NewReader(data))
		}
	}

	// Merged output is roughly unique input × copies; reject before pdfcpu
	// allocates the whole buffer.
	if int64(totalInputBytes)*int64(copies) > int64(MaxBatchPDFBytes) {
		return nil, apperr.Validation(fmt.Sprintf("merged PDF would exceed %d MiB; reduce documents or copies", MaxBatchPDFBytes>>20))
	}
	conf := model.NewDefaultConfiguration()
	merged := &limitedBuffer{limit: MaxBatchPDFBytes}
	if err := api.MergeRaw(readers, merged, false, conf); err != nil {
		return nil, apperr.Internal("merge PDF failed").WithCause(err)
	}
	data := merged.Bytes()
	if len(data) == 0 {
		return nil, apperr.Internal("merged PDF is empty")
	}
	if len(data) > MaxBatchPDFBytes {
		return nil, apperr.Validation(fmt.Sprintf("merged PDF exceeds %d MiB", MaxBatchPDFBytes>>20))
	}
	pageCount, err := pdfPageCount(data)
	if err != nil {
		return nil, apperr.Internal("cannot read the merged PDF").WithCause(err)
	}
	sum := sha256.Sum256(data)
	sha := hex.EncodeToString(sum[:])
	fileName := fmt.Sprintf("%s_%d份_%s.pdf", docTypeName(docType), totalCopies, time.Now().Format("20060102"))
	archivedPath, err := s.archivePDF(data, fileName)
	if err != nil {
		return nil, apperr.Internal("cannot archive the merged PDF").WithCause(err)
	}
	templateID := int64(0)
	if strings.TrimSpace(in.TemplateID) != "" {
		if parsed, parseErr := parseID(in.TemplateID, "template_id"); parseErr == nil {
			templateID = parsed
		}
	}
	if err := s.store.InsertPrintLog(ctx, PrintLog{
		TenantID: tenantID, UserID: actor.UserID, TemplateID: templateID,
		TemplateVersion: 0, DocType: docType, DocID: 0, DocNo: fileName,
		Copies: totalCopies, PageCount: &pageCount, Result: "SUCCESS",
		IP: actor.IP, Device: actor.UserAgent, FileName: fileName,
		FilePath: archivedPath, TriggerSource: trigger, SHA256: sha,
		SizeBytes: int64(len(data)),
	}); err != nil {
		return nil, internal(err)
	}
	return &BatchRenderDTO{
		FileName: fileName, ContentType: "application/pdf",
		SHA256: sha, SizeBytes: int64(len(data)),
		PDFBase64: base64.StdEncoding.EncodeToString(data), DocCount: len(in.DocIDs),
		Copies: copies, PageCount: &pageCount,
	}, nil
}

// limitedBuffer caps the merge output before the final size check.
type limitedBuffer struct {
	bytes.Buffer
	limit int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > b.limit {
		return 0, fmt.Errorf("merged PDF exceeds %d bytes", b.limit)
	}
	return b.Buffer.Write(p)
}
