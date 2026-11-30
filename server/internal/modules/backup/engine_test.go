package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"stockforge/server/internal/core/audit"
)

func newEngineService(t *testing.T, dir, storage string, store Store, clock *testClock) *Service {
	t.Helper()
	svc, err := New(Options{
		Dir:        dir,
		StorageDir: storage,
		DSN:        "user:pass@tcp(127.0.0.1:3306)/stockforge?parseTime=true",
		Dump:       fakeDump("CREATE TABLE t (id int);\n"),
		Store:      store,
		Now:        clock.Now,
		Version:    "1.13.3",
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return svc
}

func TestDBArchiveUsesSeparateNameAndChecksum(t *testing.T) {
	dir := t.TempDir()
	store := newFakeStore(1)
	clock := newTestClock(time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC))
	svc := newEngineService(t, dir, t.TempDir(), store, clock)

	runs, err := svc.RunNow(context.Background(), 1, KindDB, TriggerManual, audit.Actor{TenantID: 1})
	if err != nil {
		t.Fatalf("RunNow: %v", err)
	}
	if len(runs) != 1 || runs[0].Status != string(RunSuccess) {
		t.Fatalf("runs = %+v", runs)
	}
	if runs[0].ArchiveName != "stockforge-db-20260110-120000.zip" {
		t.Fatalf("archive name = %q", runs[0].ArchiveName)
	}
	path := filepath.Join(dir, runs[0].ArchiveName)
	entries := readZip(t, path)
	if _, ok := entries["database.sql"]; !ok {
		t.Fatalf("missing database.sql: %v", keys(entries))
	}
	if _, ok := entries["files/1/2026/a.txt"]; ok {
		t.Fatal("DB archive must not contain files/")
	}
	var m manifest
	if err := json.Unmarshal(entries["manifest.json"], &m); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	wantSHA := sha256.Sum256(entries["database.sql"])
	if m.Kind != string(KindDB) || m.DatabaseSHA256 != hex.EncodeToString(wantSHA[:]) {
		t.Fatalf("manifest = %+v", m)
	}
	if m.DatabaseBytes != int64(len(entries["database.sql"])) || m.Fingerprint != m.DatabaseSHA256 {
		t.Fatalf("manifest sizes/fingerprint = %+v", m)
	}

	inspection, err := svc.inspectArchive(path)
	if err != nil {
		t.Fatalf("inspectArchive: %v", err)
	}
	defer inspection.cleanup()
	if inspection.Kind != KindDB || !inspection.HasDB || inspection.HasFiles {
		t.Fatalf("inspection = %+v", inspection)
	}

	latest, err := store.LatestCompleteArchive(context.Background(), 1, KindDB)
	if err != nil || latest == nil {
		t.Fatalf("latest archive: %v %+v", err, latest)
	}
	if latest.Name != runs[0].ArchiveName || latest.Fingerprint != m.DatabaseSHA256 {
		t.Fatalf("archive row = %+v", latest)
	}
	if latest.DatabaseBytes != m.DatabaseBytes || latest.SizeBytes <= 0 {
		t.Fatalf("archive sizes = %+v", latest)
	}
	if got := store.runsFor(KindDB); len(got) != 1 || got[0].Status != RunSuccess {
		t.Fatalf("run rows = %+v", got)
	}
}

func TestManualBothCreatesTwoArchives(t *testing.T) {
	dir := t.TempDir()
	storage := t.TempDir()
	if err := os.MkdirAll(filepath.Join(storage, "1", "2026"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(storage, "1", "2026", "a.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	store := newFakeStore(1)
	clock := newTestClock(time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC))
	svc := newEngineService(t, dir, storage, store, clock)

	runs, err := svc.RunNow(context.Background(), 1, KindBoth, TriggerManual, audit.Actor{TenantID: 1})
	if err != nil {
		t.Fatalf("RunNow: %v", err)
	}
	if len(runs) != 2 {
		t.Fatalf("runs = %+v", runs)
	}
	for _, run := range runs {
		if run.Status != string(RunSuccess) {
			t.Fatalf("run %+v", run)
		}
	}
	if store.archiveCount(KindDB) != 1 || store.archiveCount(KindFiles) != 1 {
		t.Fatalf("archive rows db=%d files=%d", store.archiveCount(KindDB), store.archiveCount(KindFiles))
	}

	list, err := svc.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	var dbName, filesName string
	for _, info := range list {
		if strings.HasPrefix(info.Name, backupNamePrefix) {
			t.Fatalf("manual both must not create a combined archive: %+v", info)
		}
		switch info.Kind {
		case string(KindDB):
			dbName = info.Name
		case string(KindFiles):
			filesName = info.Name
		}
	}
	if dbName != "stockforge-db-20260110-120000.zip" || filesName != "stockforge-files-20260110-120000.zip" {
		t.Fatalf("names db=%q files=%q", dbName, filesName)
	}
	filesEntries := readZip(t, filepath.Join(dir, filesName))
	if got := string(filesEntries["files/1/2026/a.txt"]); got != "hello" {
		t.Fatalf("files entry = %q", got)
	}
	var fm manifest
	if err := json.Unmarshal(filesEntries["manifest.json"], &fm); err != nil {
		t.Fatalf("files manifest: %v", err)
	}
	if fm.Kind != string(KindFiles) || fm.FileCount != 1 || len(fm.Files) != 1 || fm.Fingerprint == "" {
		t.Fatalf("files manifest = %+v", fm)
	}
	if fm.Files[0].SHA256 != shaOf("hello") || fm.Files[0].Path != "1/2026/a.txt" {
		t.Fatalf("file manifest entry = %+v", fm.Files[0])
	}
}

func TestFilesSkipPromotesPreviousArchive(t *testing.T) {
	dir := t.TempDir()
	storage := t.TempDir()
	target := filepath.Join(storage, "1", "a.txt")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	store := newFakeStore(1)
	clock := newTestClock(time.Date(2026, 1, 1, 2, 0, 0, 0, time.UTC))
	svc := newEngineService(t, dir, storage, store, clock)
	svc.retention = 48 * time.Hour

	// Day 0: archive A.
	runs, err := svc.RunNow(context.Background(), 1, KindFiles, TriggerManual, audit.Actor{TenantID: 1})
	if err != nil || runs[0].Status != string(RunSuccess) {
		t.Fatalf("first run: %+v %v", runs, err)
	}
	aName := runs[0].ArchiveName

	// Day 1: unchanged -> SKIPPED, A promoted.
	clock.Advance(24 * time.Hour)
	runs, err = svc.RunNow(context.Background(), 1, KindFiles, TriggerManual, audit.Actor{TenantID: 1})
	if err != nil {
		t.Fatalf("skip run: %v", err)
	}
	if runs[0].Status != string(RunSkipped) || runs[0].SkippedReason == "" {
		t.Fatalf("expected skipped run, got %+v", runs[0])
	}
	if store.archiveCount(KindFiles) != 1 {
		t.Fatalf("skip must not create an archive, count=%d", store.archiveCount(KindFiles))
	}
	a, _ := store.LatestCompleteArchive(context.Background(), 1, KindFiles)
	if a == nil || a.LastVerifiedAt == nil || !a.LastVerifiedAt.Equal(clock.Now().Truncate(time.Second)) {
		t.Fatalf("promotion not recorded: %+v", a)
	}

	// Day 2: content changes -> archive B.
	clock.Advance(24 * time.Hour)
	if err := os.WriteFile(target, []byte("v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	runs, err = svc.RunNow(context.Background(), 1, KindFiles, TriggerManual, audit.Actor{TenantID: 1})
	if err != nil || runs[0].Status != string(RunSuccess) {
		t.Fatalf("changed run: %+v %v", runs, err)
	}
	bName := runs[0].ArchiveName
	if bName == aName {
		t.Fatalf("archive names must differ: %q", aName)
	}

	// Day 4: unchanged -> B promoted, then retention prunes A (last verified
	// day 1 < cutoff day 2) while keeping B.
	clock.Advance(48 * time.Hour)
	runs, err = svc.RunNow(context.Background(), 1, KindFiles, TriggerManual, audit.Actor{TenantID: 1})
	if err != nil || runs[0].Status != string(RunSkipped) {
		t.Fatalf("second skip: %+v %v", runs, err)
	}
	if store.archiveCount(KindFiles) != 1 {
		t.Fatalf("retention should leave one archive, count=%d", store.archiveCount(KindFiles))
	}
	latest, _ := store.LatestCompleteArchive(context.Background(), 1, KindFiles)
	if latest == nil || latest.Name != bName {
		t.Fatalf("wrong archive kept: %+v", latest)
	}
	if _, err := os.Stat(filepath.Join(dir, aName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("promoted-away archive A should be pruned: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, bName)); err != nil {
		t.Fatalf("archive B should be kept: %v", err)
	}
}

func TestRetentionAlwaysKeepsNewest(t *testing.T) {
	dir := t.TempDir()
	store := newFakeStore(1)
	clock := newTestClock(time.Date(2026, 4, 10, 0, 0, 0, 0, time.UTC))
	svc := newEngineService(t, dir, "", store, clock)
	svc.retention = 24 * time.Hour

	names := []string{
		"stockforge-db-20260409-000000.zip", // newest, but old relative to now
		"stockforge-db-20260401-000000.zip", // older
	}
	for i, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("zip"), 0o644); err != nil {
			t.Fatal(err)
		}
		created := clock.Now().Add(-time.Duration(24*(i+1)) * time.Hour)
		store.addArchive(Archive{ID: int64(i + 1), TenantID: 1, Name: name, Kind: KindDB, CreatedAt: created, Status: "COMPLETE"})
	}
	svc.pruneArchives(context.Background(), 1, KindDB)

	archives, _ := store.ListArchives(context.Background(), 1, KindDB)
	if len(archives) != 1 || archives[0].Name != names[0] {
		t.Fatalf("floor violated: %+v", archives)
	}
	if _, err := os.Stat(filepath.Join(dir, names[0])); err != nil {
		t.Fatalf("newest file must remain: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, names[1])); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("oldest file should be pruned: %v", err)
	}
}

func TestLegacyRetentionKeepsNewest(t *testing.T) {
	dir := t.TempDir()
	names := []string{
		"stockforge-backup-20260109-000000.zip",
		"stockforge-backup-20260101-000000.zip",
	}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("zip"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	store := newFakeStore(1)
	clock := newTestClock(time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC))
	svc := newEngineService(t, dir, "", store, clock)
	svc.pruneLegacyArchives(clock.Now(), time.Hour)

	if _, err := os.Stat(filepath.Join(dir, names[0])); err != nil {
		t.Fatalf("newest legacy archive must remain: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, names[1])); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("older legacy archive should be pruned: %v", err)
	}
}

func TestRunStateGuardRejectsOverlap(t *testing.T) {
	dir := t.TempDir()
	store := newFakeStore(1)
	clock := newTestClock(time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC))
	svc := newEngineService(t, dir, "", store, clock)

	svc.kindLock(KindDB).Lock()
	if _, err := svc.StartRunAsync(1, KindDB, TriggerManual, audit.Actor{TenantID: 1}); !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("async overlap error = %v", err)
	}
	if _, err := svc.RunNow(context.Background(), 1, KindDB, TriggerManual, audit.Actor{TenantID: 1}); !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("sync overlap error = %v", err)
	}
	svc.kindLock(KindDB).Unlock()

	if _, err := svc.RunNow(context.Background(), 1, KindDB, TriggerManual, audit.Actor{TenantID: 1}); err != nil {
		t.Fatalf("run after unlock: %v", err)
	}
}

func TestPoliciesSeedAndUpdate(t *testing.T) {
	dir := t.TempDir()
	store := newFakeStore(1)
	clock := newTestClock(time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC))
	svc := newEngineService(t, dir, "", store, clock)

	policies, err := svc.Policies(context.Background(), 1)
	if err != nil {
		t.Fatalf("Policies: %v", err)
	}
	if len(policies) != 2 {
		t.Fatalf("policies = %+v", policies)
	}
	enabled := false
	schedule := ScheduleWeekly
	at := "03:15"
	weekday := 5
	retention := 7
	updated, err := svc.UpdatePolicies(context.Background(), audit.Actor{TenantID: 1}, 1, []PolicyUpdate{{
		Kind: KindFiles, Enabled: &enabled, Schedule: &schedule, AtTime: &at,
		Weekday: &weekday, RetentionDays: &retention,
	}})
	if err != nil {
		t.Fatalf("UpdatePolicies: %v", err)
	}
	for _, p := range updated {
		if p.Kind == string(KindFiles) {
			if p.Enabled || p.Schedule != ScheduleWeekly || p.AtTime != at || p.Weekday != weekday || p.RetentionDays != retention {
				t.Fatalf("files policy = %+v", p)
			}
		}
	}
	badSchedule := "YEARLY"
	if _, err := svc.UpdatePolicies(context.Background(), audit.Actor{TenantID: 1}, 1, []PolicyUpdate{{
		Kind: KindDB, Schedule: &badSchedule,
	}}); err == nil {
		t.Fatal("expected validation error for malformed schedule")
	}
}

func shaOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func keys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
