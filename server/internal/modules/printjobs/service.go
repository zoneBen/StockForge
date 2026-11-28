package printjobs

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/modules/printing"
)

// DocumentRenderer renders a document to a PDF (implemented by printing.Service).
type DocumentRenderer interface {
	Render(ctx context.Context, tenantID int64, caps *authx.Capabilities, actor audit.Actor, in printing.RenderInput) (*printing.RenderDTO, error)
}

// Service implements the print queue and background dispatcher.
type Service struct {
	store      *Store
	renderer   DocumentRenderer
	dispatcher Dispatcher
	spoolDir   string
	poll       time.Duration
	retention  time.Duration
	dispatch   bool
	now        clock.Clock
	logger     *slog.Logger
	lastPurge  time.Time
}

// NewService builds the print-job service. A nil dispatcher keeps jobs in the
// queue until an operator enables dispatch.
func NewService(store *Store, renderer DocumentRenderer, dispatcher Dispatcher, spoolDir string, poll, retention time.Duration, dispatch bool, now clock.Clock, logger *slog.Logger) *Service {
	if now == nil {
		now = clock.System{}
	}
	if poll <= 0 {
		poll = 5 * time.Second
	}
	if retention <= 0 {
		retention = 30 * 24 * time.Hour
	}
	if strings.TrimSpace(spoolDir) == "" {
		spoolDir = "./data/print-spool"
	}
	if abs, err := filepath.Abs(spoolDir); err == nil {
		spoolDir = abs
	}
	return &Service{
		store: store, renderer: renderer, dispatcher: dispatcher,
		spoolDir: spoolDir, poll: poll, retention: retention, dispatch: dispatch,
		now: now, logger: logger,
	}
}

// Enqueue renders one document and stores a PENDING job.
func (s *Service) Enqueue(ctx context.Context, tenantID int64, caps *authx.Capabilities, actor audit.Actor, in CreateInput) (*JobDTO, error) {
	if s.renderer == nil {
		return nil, apperr.Internal("printing service is not configured")
	}
	docType := strings.ToUpper(strings.TrimSpace(in.DocType))
	if docType == "" {
		return nil, apperr.Validation("doc_type is required")
	}
	docID, err := parseID(in.DocID, "doc_id")
	if err != nil {
		return nil, err
	}
	copies := in.Copies
	if copies == 0 {
		copies = 1
	}
	if copies < 1 || copies > 99 {
		return nil, apperr.Validation("copies must be between 1 and 99")
	}
	printer := strings.TrimSpace(in.Printer)
	if len(printer) > 128 || strings.ContainsAny(printer, "\r\n\x00") {
		return nil, apperr.Validation("printer_name is invalid")
	}
	templateID := strings.TrimSpace(in.TemplateID)
	device := truncate("server-queue:"+strings.TrimSpace(in.Device), 120)

	rendered, err := s.renderer.Render(ctx, tenantID, caps, actor, printing.RenderInput{
		DocType: docType, DocID: in.DocID, TemplateID: templateID,
		Copies: copies, Device: device,
	})
	if err != nil {
		return nil, err
	}
	data, err := base64.StdEncoding.DecodeString(rendered.PDFBase64)
	if err != nil || len(data) == 0 {
		return nil, apperr.Internal("rendered PDF is invalid")
	}
	if len(data) > printing.MaxPDFBytes {
		return nil, apperr.Validation("rendered PDF exceeds the server limit")
	}

	job := &Job{
		TenantID: tenantID, UserID: actor.UserID, DocType: docType, DocID: docID,
		DocNo:      s.store.DocNo(ctx, tenantID, docID),
		TemplateID: templateIDValue(rendered.TemplateID), Copies: copies,
		PrinterName: printer, Status: StatusPending, Device: device,
		SHA256: sha256Hex(data), SizeBytes: int64(len(data)),
	}
	dir := filepath.Join(s.spoolDir, strconv.FormatInt(tenantID, 10))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, apperr.Internal("cannot create print spool").WithCause(err)
	}
	if job.DocNo == "" {
		job.DocNo = truncate(rendered.FileName, 64)
	}
	job.ID = s.store.ids.Next()
	job.FilePath = filepath.Join(dir, fmt.Sprintf("%d.pdf", job.ID))
	if err := os.WriteFile(job.FilePath, data, 0o600); err != nil {
		return nil, apperr.Internal("cannot write print spool").WithCause(err)
	}
	if err := s.store.Insert(ctx, job); err != nil {
		_ = os.Remove(job.FilePath)
		return nil, apperr.Internal("print job operation failed").WithCause(err)
	}
	dto := toDTO(*job)
	return &dto, nil
}

// Get returns a job; non-managers can only read their own jobs.
func (s *Service) Get(ctx context.Context, tenantID int64, caps *authx.Capabilities, id int64) (*JobDTO, error) {
	job, err := s.store.Get(ctx, tenantID, id)
	if err != nil {
		return nil, apperr.Internal("print job operation failed").WithCause(err)
	}
	if job == nil || !canSeeJob(caps, job) {
		return nil, apperr.NotFound("print job not found")
	}
	dto := toDTO(*job)
	return &dto, nil
}

// List returns recent jobs; non-managers only see their own.
func (s *Service) List(ctx context.Context, tenantID int64, caps *authx.Capabilities, status string, limit int) ([]JobDTO, error) {
	userID := int64(0)
	if !canManage(caps) {
		userID = caps.UserID
	}
	jobs, err := s.store.List(ctx, tenantID, userID, strings.ToUpper(strings.TrimSpace(status)), limit)
	if err != nil {
		return nil, apperr.Internal("print job operation failed").WithCause(err)
	}
	out := make([]JobDTO, 0, len(jobs))
	for _, job := range jobs {
		out = append(out, toDTO(job))
	}
	return out, nil
}

// Start runs the dispatcher loop until ctx is canceled.
func (s *Service) Start(ctx context.Context) {
	if s == nil {
		return
	}
	if !s.dispatch || s.dispatcher == nil {
		if s.logger != nil {
			s.logger.Warn("print dispatch is disabled; jobs stay queued",
				slog.Bool("dispatch_enabled", s.dispatch))
		}
		return
	}
	go func() {
		ticker := time.NewTicker(s.poll)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.DispatchOnce(ctx)
				s.purgeOnce(ctx)
			}
		}
	}()
}

// DispatchOnce claims and dispatches at most one job. Exported for tests.
func (s *Service) DispatchOnce(ctx context.Context) {
	if s == nil || s.dispatcher == nil {
		return
	}
	job, err := s.store.Claim(ctx)
	if err != nil {
		s.logWarn("claim print job failed", err)
		return
	}
	if job == nil {
		return
	}
	dispatchCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	err = s.dispatcher.Print(dispatchCtx, job.FilePath, job.Copies, job.PrinterName)
	cancel()
	if err != nil {
		s.logWarn("dispatch print job failed", err)
		_ = s.store.Finish(ctx, job.TenantID, job.ID, false, err.Error())
		return
	}
	if err := s.store.Finish(ctx, job.TenantID, job.ID, true, ""); err != nil {
		s.logWarn("mark print job success failed", err)
	}
}

func (s *Service) purgeOnce(ctx context.Context) {
	if time.Since(s.lastPurge) < time.Hour {
		return
	}
	s.lastPurge = time.Now()
	paths, err := s.store.Purge(ctx, s.now.Now().Add(-s.retention))
	if err != nil {
		s.logWarn("purge print jobs failed", err)
		return
	}
	for _, path := range paths {
		_ = os.Remove(path)
	}
}

func (s *Service) logWarn(message string, err error) {
	if s.logger != nil {
		s.logger.Warn(message, slog.Any("error", err))
	}
}

func canManage(caps *authx.Capabilities) bool {
	return caps != nil && (caps.Has(PermJobManage) || caps.Has("system.role.manage"))
}

func canSeeJob(caps *authx.Capabilities, job *Job) bool {
	if canManage(caps) {
		return true
	}
	return caps != nil && job.UserID == caps.UserID
}

func templateIDValue(raw string) int64 {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0
	}
	return id
}

func parseID(raw, field string) (int64, error) {
	value, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || value <= 0 {
		return 0, apperr.Validation(field + " must be a positive integer")
	}
	return value, nil
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
