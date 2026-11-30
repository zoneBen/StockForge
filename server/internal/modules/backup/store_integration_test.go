package backup

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"testing"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"stockforge/server/internal/core/database"
)

// TestStoreIntegration exercises the SQL store against real MySQL. It is
// skipped unless STOCKFORGE_TEST_DSN / STOCKFORGE_TEST_DATABASE_DSN is set,
// matching the other integration tests in this repository.
func TestStoreIntegration(t *testing.T) {
	dsn := os.Getenv("STOCKFORGE_TEST_DSN")
	if dsn == "" {
		dsn = os.Getenv("STOCKFORGE_TEST_DATABASE_DSN")
	}
	if dsn == "" {
		t.Skip("STOCKFORGE_TEST_DSN / STOCKFORGE_TEST_DATABASE_DSN is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	tenantID := time.Now().UnixNano()/1000 + 77
	if tenantID < 0 {
		tenantID = -tenantID
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO sys_tenant (id, name) VALUES (?, ?)`, tenantID, "backup-test"); err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
	t.Cleanup(func() {
		bg := context.Background()
		_, _ = db.ExecContext(bg, `DELETE FROM sys_backup_policy WHERE tenant_id = ?`, tenantID)
		_, _ = db.ExecContext(bg, `DELETE FROM sys_backup_archive WHERE tenant_id = ?`, tenantID)
		_, _ = db.ExecContext(bg, `DELETE FROM sys_backup_run WHERE tenant_id = ?`, tenantID)
		_, _ = db.ExecContext(bg, `DELETE FROM sys_tenant WHERE id = ?`, tenantID)
	})

	store := NewSQLStore(db)
	defaults := []Policy{
		{Kind: KindDB, Enabled: true, Schedule: ScheduleDaily, IntervalHours: 24, AtTime: "02:00", Weekday: 1, RetentionDays: 30},
		{Kind: KindFiles, Enabled: false, Schedule: ScheduleWeekly, IntervalHours: 24, AtTime: "03:00", Weekday: 5, RetentionDays: 7},
	}
	if err := store.SeedPolicies(ctx, defaults); err != nil {
		t.Fatalf("SeedPolicies: %v", err)
	}
	// Seeding twice must not overwrite existing rows.
	changed := defaults
	changed[0].RetentionDays = 1
	if err := store.SeedPolicies(ctx, changed); err != nil {
		t.Fatalf("SeedPolicies twice: %v", err)
	}
	policies, err := store.ListPolicies(ctx, tenantID)
	if err != nil || len(policies) != 2 {
		t.Fatalf("ListPolicies: %v %+v", err, policies)
	}
	dbPolicy, err := store.GetPolicy(ctx, tenantID, KindDB)
	if err != nil || dbPolicy == nil {
		t.Fatalf("GetPolicy: %v %+v", err, dbPolicy)
	}
	if !dbPolicy.Enabled || dbPolicy.RetentionDays != 30 || dbPolicy.AtTime != "02:00" {
		t.Fatalf("seed overwrote existing policy: %+v", dbPolicy)
	}
	dbPolicy.RetentionDays = 14
	dbPolicy.AtTime = "04:30"
	if err := store.UpdatePolicy(ctx, *dbPolicy); err != nil {
		t.Fatalf("UpdatePolicy: %v", err)
	}
	reloaded, _ := store.GetPolicy(ctx, tenantID, KindDB)
	if reloaded == nil || reloaded.RetentionDays != 14 || reloaded.AtTime != "04:30" {
		t.Fatalf("policy update not persisted: %+v", reloaded)
	}

	started := time.Now().UTC().Truncate(time.Millisecond)
	run := &Run{ID: tenantID + 1, TenantID: tenantID, Kind: KindDB, Trigger: TriggerManual, Status: RunRunning, StartedAt: started}
	if err := store.InsertRun(ctx, run); err != nil {
		t.Fatalf("InsertRun: %v", err)
	}
	if last, err := store.LastRun(ctx, tenantID, KindDB); err != nil || last != nil {
		t.Fatalf("running run must be ignored by LastRun: %v %+v", err, last)
	}
	finished := started.Add(2 * time.Second)
	run.Status = RunSuccess
	run.FinishedAt = &finished
	run.ArchiveName = "stockforge-db-20260110-120000.zip"
	if err := store.FinishRun(ctx, run); err != nil {
		t.Fatalf("FinishRun: %v", err)
	}
	last, err := store.LastRun(ctx, tenantID, KindDB)
	if err != nil || last == nil || last.Status != RunSuccess || last.ArchiveName != run.ArchiveName {
		t.Fatalf("LastRun: %v %+v", err, last)
	}
	runs, err := store.RecentRuns(ctx, tenantID, 10)
	if err != nil || len(runs) != 1 {
		t.Fatalf("RecentRuns: %v %+v", err, runs)
	}

	archive := &Archive{
		ID: tenantID + 2, TenantID: tenantID, Name: run.ArchiveName, Kind: KindDB,
		SizeBytes: 1234, DatabaseBytes: 1000, Fingerprint: "abc",
		CreatedAt: started, Status: "COMPLETE",
		Manifest: json.RawMessage(`{"kind":"DB"}`),
	}
	if err := store.InsertArchive(ctx, archive); err != nil {
		t.Fatalf("InsertArchive: %v", err)
	}
	latest, err := store.LatestCompleteArchive(ctx, tenantID, KindDB)
	if err != nil || latest == nil || latest.Name != archive.Name || latest.SizeBytes != 1234 {
		t.Fatalf("LatestCompleteArchive: %v %+v", err, latest)
	}
	verified := started.Add(time.Hour)
	if err := store.UpdateArchiveVerified(ctx, archive.ID, verified); err != nil {
		t.Fatalf("UpdateArchiveVerified: %v", err)
	}
	latest, _ = store.LatestCompleteArchive(ctx, tenantID, KindDB)
	if latest.LastVerifiedAt == nil {
		t.Fatal("last_verified_at not persisted")
	}
	archives, err := store.ListArchives(ctx, tenantID, KindDB)
	if err != nil || len(archives) != 1 {
		t.Fatalf("ListArchives: %v %+v", err, archives)
	}
	if err := store.DeleteArchive(ctx, archive.ID); err != nil {
		t.Fatalf("DeleteArchive: %v", err)
	}
	if archives, _ := store.ListArchives(ctx, tenantID, KindDB); len(archives) != 0 {
		t.Fatalf("archive row not deleted: %+v", archives)
	}

	key := lockName(tenantID, KindDB)
	release, acquired, err := store.AcquireLock(ctx, key)
	if err != nil || !acquired {
		t.Fatalf("AcquireLock: %v acquired=%v", err, acquired)
	}
	if _, second, err := store.AcquireLock(ctx, key); err != nil || second {
		t.Fatalf("second AcquireLock must fail: %v acquired=%v", err, second)
	}
	release()
	release2, acquired, err := store.AcquireLock(ctx, key)
	if err != nil || !acquired {
		t.Fatalf("AcquireLock after release: %v acquired=%v", err, acquired)
	}
	release2()
}
