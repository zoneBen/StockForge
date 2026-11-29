package printing

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/authx"
)

var archiveSequence uint64

// normalizeTriggerSource stores a short, uppercase token describing where the
// render came from (DESKTOP, MOBILE, SERVER, API, BATCH...).
func normalizeTriggerSource(raw string) string {
	raw = strings.ToUpper(strings.TrimSpace(raw))
	if raw == "" {
		return "SERVER"
	}
	var b strings.Builder
	for _, r := range raw {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		}
		if b.Len() >= 32 {
			break
		}
	}
	if b.Len() == 0 {
		return "SERVER"
	}
	return b.String()
}

// forceNonce makes a cache key unique for an explicit re-render.
func forceNonce() string {
	return fmt.Sprintf("%d-%d", time.Now().UnixNano(), atomic.AddUint64(&archiveSequence, 1))
}

// archivePDF writes data to the permanent archive and returns the absolute
// path. An empty archive directory disables archiving (used by unit tests);
// archived files are never deleted by the server.
func (s *Service) archivePDF(data []byte, fileName string) (string, error) {
	if strings.TrimSpace(s.archiveDir) == "" {
		return "", nil
	}
	root, err := filepath.Abs(s.archiveDir)
	if err != nil {
		return "", fmt.Errorf("resolve archive dir: %w", err)
	}
	now := time.Now().UTC()
	directory := filepath.Join(root, now.Format("20060102"))
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return "", fmt.Errorf("create archive dir: %w", err)
	}
	sum := sha256.Sum256(data)
	sequence := atomic.AddUint64(&archiveSequence, 1)
	name := fmt.Sprintf("%s-%s-%d-%s",
		now.Format("20060102T150405.000000000"),
		hex.EncodeToString(sum[:4]), sequence,
		archiveBaseName(fileName))
	path := filepath.Join(directory, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", fmt.Errorf("write archive pdf: %w", err)
	}
	return path, nil
}

// archiveBaseName keeps the file name well under the 255-byte component limit
// even when the document name is Chinese (3 bytes per rune in UTF-8).
func archiveBaseName(fileName string) string {
	base := sanitizeFileName(fileName)
	runes := []rune(base)
	if len(runes) > 60 {
		base = string(runes[:60])
	}
	if !strings.HasSuffix(strings.ToLower(base), ".pdf") {
		base += ".pdf"
	}
	return base
}

// LogFile returns an archived PDF using the same RenderDTO shape as a normal
// render. Owners can always fetch their own print; printing.job.manage (or the
// system role manager) can fetch anyone's in the tenant.
func (s *Service) LogFile(ctx context.Context, tenantID int64, caps *authx.Capabilities, id int64) (*RenderDTO, error) {
	entry, err := s.store.GetPrintLog(ctx, tenantID, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, apperr.NotFound("print log not found")
		}
		return nil, internal(err)
	}
	isOwner := caps != nil && entry.UserID == caps.UserID
	canManage := caps != nil && (caps.Has(PermJobManage) || caps.Has("system.role.manage"))
	if !isOwner && !canManage {
		return nil, apperr.Forbidden("not allowed to view this print archive file")
	}
	if strings.TrimSpace(entry.FilePath) == "" {
		return nil, apperr.NotFound("print archive file not found")
	}
	if strings.TrimSpace(s.archiveDir) != "" && !pathWithin(s.archiveDir, entry.FilePath) {
		return nil, apperr.Forbidden("print archive path is outside the archive directory")
	}
	data, err := os.ReadFile(entry.FilePath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, apperr.NotFound("print archive file not found")
		}
		return nil, internal(err)
	}
	if len(data) > MaxBatchPDFBytes {
		return nil, apperr.Internal("archived PDF exceeds the response size limit")
	}
	sha := entry.SHA256
	if sha == "" {
		sum := sha256.Sum256(data)
		sha = hex.EncodeToString(sum[:])
	}
	return &RenderDTO{
		FileName:        entry.FileName,
		ContentType:     "application/pdf",
		SHA256:          sha,
		SizeBytes:       int64(len(data)),
		PDFBase64:       base64.StdEncoding.EncodeToString(data),
		PageCount:       entry.PageCount,
		TemplateID:      idString(entry.TemplateID),
		TemplateVersion: entry.TemplateVersion,
		Cached:          false,
	}, nil
}

// pathWithin reports whether target resolves inside root. Both paths are made
// absolute; a relative result starting with ".." is rejected.
func pathWithin(root, target string) bool {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(absRoot, absTarget)
	if err != nil || filepath.IsAbs(rel) {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}
