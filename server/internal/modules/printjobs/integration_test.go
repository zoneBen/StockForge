package printjobs

import (
	"context"
	"database/sql"
	"encoding/base64"
	"os"
	"strconv"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/clock"
	"stockforge/server/internal/core/database"
	"stockforge/server/internal/core/idgen"
	"stockforge/server/internal/modules/printing"
)

type fakeRenderer struct {
	calls     int
	lastInput printing.RenderInput
}

func (r *fakeRenderer) Render(ctx context.Context, tenantID int64, caps *authx.Capabilities, actor audit.Actor, in printing.RenderInput) (*printing.RenderDTO, error) {
	r.calls++
	r.lastInput = in
	data := []byte("%PDF-1.7\n% fake print job\n")
	return &printing.RenderDTO{
		FileName: "fake.pdf", ContentType: "application/pdf",
		PDFBase64: base64.StdEncoding.EncodeToString(data),
		SizeBytes: int64(len(data)), TemplateVersion: 1, TemplateID: "0",
	}, nil
}

type recordingDispatcher struct {
	files   []string
	copies  int
	printer string
	paper   string
}

func (d *recordingDispatcher) Print(ctx context.Context, file string, copies int, printer, paperName string) error {
	d.files = append(d.files, file)
	d.copies = copies
	d.printer = printer
	d.paper = paperName
	return nil
}

func TestPrintJobIntegration(t *testing.T) {
	dsn := os.Getenv("STOCKFORGE_TEST_DSN")
	if dsn == "" {
		t.Skip("STOCKFORGE_TEST_DSN is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	ids := idgen.MustNew(989)
	store := NewStore(db, ids, clock.System{})
	renderer := &fakeRenderer{}
	dispatcher := &recordingDispatcher{}
	svc := NewService(store, renderer, dispatcher, t.TempDir(), time.Hour, 0, true, clock.System{}, nil)

	actor := audit.Actor{TenantID: 1, UserID: 1}
	caps := &authx.Capabilities{UserID: 1, TenantID: 1}
	job, err := svc.Enqueue(ctx, 1, caps, actor, CreateInput{
		DocType: "PRODUCTION_ISSUE", DocID: "1", Copies: 2,
	})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	defer func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM doc_print_job WHERE id = ?`, job.ID)
	}()
	if job.Status != StatusPending || job.Copies != 2 || job.SHA256 == "" {
		t.Fatalf("job = %+v", job)
	}
	stored, err := store.Get(ctx, 1, parseIDForTest(t, job.ID))
	if err != nil || stored == nil {
		t.Fatalf("get job: %v", err)
	}
	if _, err := os.Stat(stored.FilePath); err != nil {
		t.Fatalf("spool file missing: %v", err)
	}

	svc.DispatchOnce(ctx)
	finished, err := store.Get(ctx, 1, parseIDForTest(t, job.ID))
	if err != nil || finished == nil {
		t.Fatalf("get finished job: %v", err)
	}
	if finished.Status != StatusSuccess || finished.FinishedAt == nil {
		t.Fatalf("job not finished: %+v", finished)
	}
	if len(dispatcher.files) != 1 || dispatcher.copies != 2 {
		t.Fatalf("dispatcher calls = %+v", dispatcher)
	}
	if renderer.lastInput.Copies != 1 {
		t.Fatalf("renderer Copies = %d, want 1 (dispatcher owns copies)", renderer.lastInput.Copies)
	}

	// A queued job with no printer inherits the template's default printer.
	templateID := ids.Next()
	_, _ = db.ExecContext(ctx, `DELETE FROM doc_template WHERE tenant_id = ? AND code = ?`,
		int64(1), "PRINTJOB_TEST_DEFAULT")
	if _, err := db.ExecContext(ctx, `
		INSERT INTO doc_template
		    (id, tenant_id, code, name, doc_type, engine, model_json, page_size,
		     orientation, default_printer, status, current_version, is_default, created_by)
		VALUES (?, 1, ?, 'Print job test', 'PRODUCTION_ISSUE', 'HTML', '{}',
		        'A4', 'PORTRAIT', 'Office', 'ACTIVE', 1, 0, 1)`,
		templateID, "PRINTJOB_TEST_DEFAULT"); err != nil {
		t.Fatalf("insert template: %v", err)
	}
	defer func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM doc_template WHERE id = ?`, templateID)
	}()
	templatedJob, err := svc.Enqueue(ctx, 1, caps, actor, CreateInput{
		DocType: "PRODUCTION_ISSUE", DocID: "1", Copies: 2,
		TemplateID: strconv.FormatInt(templateID, 10),
	})
	if err != nil {
		t.Fatalf("enqueue with template: %v", err)
	}
	defer func() {
		_, _ = db.ExecContext(context.Background(), `DELETE FROM doc_print_job WHERE id = ?`,
			parseIDForTest(t, templatedJob.ID))
	}()
	if templatedJob.PrinterName != "Office" {
		t.Fatalf("printer = %q, want template default Office", templatedJob.PrinterName)
	}
	if templatedJob.Copies != 2 {
		t.Fatalf("job copies = %d, want display copies 2", templatedJob.Copies)
	}
	if renderer.lastInput.Copies != 1 {
		t.Fatalf("renderer Copies = %d, want 1", renderer.lastInput.Copies)
	}
}

func parseIDForTest(t *testing.T, raw string) int64 {
	t.Helper()
	id, err := parseID(raw, "id")
	if err != nil {
		t.Fatalf("parse id: %v", err)
	}
	return id
}
