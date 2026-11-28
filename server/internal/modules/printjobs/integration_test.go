package printjobs

import (
	"context"
	"database/sql"
	"encoding/base64"
	"os"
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

type fakeRenderer struct{}

func (fakeRenderer) Render(ctx context.Context, tenantID int64, caps *authx.Capabilities, actor audit.Actor, in printing.RenderInput) (*printing.RenderDTO, error) {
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
}

func (d *recordingDispatcher) Print(ctx context.Context, file string, copies int, printer string) error {
	d.files = append(d.files, file)
	d.copies = copies
	d.printer = printer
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
	dispatcher := &recordingDispatcher{}
	svc := NewService(store, fakeRenderer{}, dispatcher, t.TempDir(), time.Hour, 0, true, clock.System{}, nil)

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
}

func parseIDForTest(t *testing.T, raw string) int64 {
	t.Helper()
	id, err := parseID(raw, "id")
	if err != nil {
		t.Fatalf("parse id: %v", err)
	}
	return id
}
