package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/maintenance"
)

func writeTestZip(t *testing.T, path string, entries map[string][]byte) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(file)
	for name, data := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func manifestBytes(t *testing.T, m manifest) []byte {
	t.Helper()
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestInspectArchiveRejectsUnsafeEntriesAndChecksums(t *testing.T) {
	dir := t.TempDir()
	store := newFakeStore(1)
	clock := newTestClock(time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC))
	svc := newEngineService(t, dir, t.TempDir(), store, clock)

	payload := []byte("select 1;\n")
	goodManifest := manifest{Kind: string(KindDB), DatabaseBytes: int64(len(payload)), DatabaseSHA256: shaOf(string(payload))}

	cases := []struct {
		name    string
		entries map[string][]byte
		want    error
	}{
		{
			name: "traversal",
			entries: map[string][]byte{
				"manifest.json": manifestBytes(t, goodManifest),
				"database.sql":  payload,
				"../evil.txt":   []byte("x"),
			},
			want: ErrArchiveInvalid,
		},
		{
			name: "absolute",
			entries: map[string][]byte{
				"manifest.json": manifestBytes(t, goodManifest),
				"database.sql":  payload,
				"C:/evil.txt":   []byte("x"),
			},
			want: ErrArchiveInvalid,
		},
		{
			name: "noncanonical",
			entries: map[string][]byte{
				"manifest.json":     manifestBytes(t, goodManifest),
				"database.sql":      payload,
				"files/../evil.txt": []byte("x"),
			},
			want: ErrArchiveInvalid,
		},
		{
			name: "unexpected entry",
			entries: map[string][]byte{
				"manifest.json": manifestBytes(t, goodManifest),
				"database.sql":  payload,
				"other.txt":     []byte("x"),
			},
			want: ErrArchiveInvalid,
		},
		{
			name: "missing manifest",
			entries: map[string][]byte{
				"database.sql": payload,
			},
			want: ErrArchiveInvalid,
		},
		{
			name: "database checksum",
			entries: map[string][]byte{
				"manifest.json": manifestBytes(t, manifest{
					Kind: string(KindDB), DatabaseBytes: int64(len(payload)),
					DatabaseSHA256: strings.Repeat("0", 64),
				}),
				"database.sql": payload,
			},
			want: ErrChecksum,
		},
		{
			name: "file checksum",
			entries: map[string][]byte{
				"manifest.json": manifestBytes(t, manifest{
					Kind: string(KindFiles), Fingerprint: "x",
					Files: []manifestFile{{Path: "a.txt", Size: 1, SHA256: strings.Repeat("0", 64)}},
				}),
				"files/a.txt": []byte("x"),
			},
			want: ErrChecksum,
		},
		{
			name: "missing manifest file entry",
			entries: map[string][]byte{
				"manifest.json": manifestBytes(t, manifest{
					Kind: string(KindFiles), Fingerprint: "x",
					Files: []manifestFile{{Path: "a.txt", Size: 1, SHA256: shaOf("x")}},
				}),
				"files/b.txt": []byte("x"),
			},
			want: ErrArchiveInvalid,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			archive := filepath.Join(dir, "case.zip")
			writeTestZip(t, archive, tc.entries)
			_, err := svc.inspectArchive(archive)
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestRestoreRequiresConfirmAndRestoresDatabase(t *testing.T) {
	maintenance.Exit()
	t.Cleanup(maintenance.Exit)

	dir := t.TempDir()
	storage := t.TempDir()
	store := newFakeStore(1)
	clock := newTestClock(time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC))
	payload := "-- dump v1\n"
	svc, err := New(Options{
		Dir: dir, StorageDir: storage,
		DSN:   "user:pass@tcp(127.0.0.1:3306)/stockforge?parseTime=true",
		Dump:  fakeDump(payload),
		Store: store, Now: clock.Now, Version: "1.13.3",
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	var restored bytes.Buffer
	svc.restore = func(_ context.Context, src io.Reader) error {
		_, err := io.Copy(&restored, src)
		return err
	}
	restarted := make(chan struct{})
	svc.SetRestarter(func() { close(restarted) })

	runs, err := svc.RunNow(context.Background(), 1, KindDB, TriggerManual, audit.Actor{TenantID: 1})
	if err != nil || runs[0].Status != string(RunSuccess) {
		t.Fatalf("backup: %+v %v", runs, err)
	}
	name := runs[0].ArchiveName

	if _, err := svc.Restore(context.Background(), RestoreInput{
		TenantID: 1, ArchiveName: name, Confirm: "nope",
	}); !errors.Is(err, ErrRestoreConfirm) {
		t.Fatalf("confirm error = %v", err)
	}

	result, err := svc.Restore(context.Background(), RestoreInput{
		TenantID: 1, ArchiveName: name, Confirm: "RESTORE",
	})
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if restored.String() != payload {
		t.Fatalf("restored payload = %q", restored.String())
	}
	if len(result.Restored) != 1 || result.Restored[0] != string(KindDB) {
		t.Fatalf("restored = %v", result.Restored)
	}
	if len(result.SafetyArchives) == 0 {
		t.Fatal("pre-restore safety archives were not created")
	}
	if result.RestartRequired {
		t.Fatal("restart should be scheduled when a restarter is wired")
	}
	if !maintenance.Active() {
		t.Fatal("maintenance must stay active after a successful restore")
	}
	select {
	case <-restarted:
	case <-time.After(4 * time.Second):
		t.Fatal("restart hook was not invoked")
	}

	// A second restore is blocked while maintenance is active.
	if _, err := svc.Restore(context.Background(), RestoreInput{
		TenantID: 1, ArchiveName: name, Confirm: "RESTORE",
	}); !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("second restore error = %v", err)
	}

	latestRuns, err := store.RecentRuns(context.Background(), 1, 10)
	if err != nil {
		t.Fatalf("RecentRuns: %v", err)
	}
	var restoreRun *Run
	for i := range latestRuns {
		if latestRuns[i].Trigger == TriggerRestore {
			restoreRun = &latestRuns[i]
		}
	}
	if restoreRun == nil || restoreRun.Status != RunSuccess {
		t.Fatalf("restore run not recorded: %+v", latestRuns)
	}
}

func TestRestoreFilesSwapsStorage(t *testing.T) {
	maintenance.Exit()
	t.Cleanup(maintenance.Exit)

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
	clock := newTestClock(time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC))
	svc := newEngineService(t, dir, storage, store, clock)
	var dbRestored bytes.Buffer
	svc.restore = func(_ context.Context, src io.Reader) error {
		_, err := io.Copy(&dbRestored, src)
		return err
	}

	runs, err := svc.RunNow(context.Background(), 1, KindFiles, TriggerManual, audit.Actor{TenantID: 1})
	if err != nil || runs[0].Status != string(RunSuccess) {
		t.Fatalf("files backup: %+v %v", runs, err)
	}
	name := runs[0].ArchiveName

	if err := os.WriteFile(target, []byte("v2"), 0o644); err != nil {
		t.Fatal(err)
	}
	extra := filepath.Join(storage, "extra.txt")
	if err := os.WriteFile(extra, []byte("extra"), 0o644); err != nil {
		t.Fatal(err)
	}

	result, err := svc.Restore(context.Background(), RestoreInput{
		TenantID: 1, ArchiveName: name, Confirm: "RESTORE",
	})
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if len(result.Restored) != 1 || result.Restored[0] != string(KindFiles) {
		t.Fatalf("restored = %v", result.Restored)
	}
	if !result.RestartRequired {
		t.Fatal("without a restarter the result must say a restart is required")
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != "v1" {
		t.Fatalf("restored file = %q, err=%v", got, err)
	}
	if _, err := os.Stat(extra); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("post-backup file should disappear after restore: %v", err)
	}
	matches, err := filepath.Glob(storage + ".restore-old-*")
	if err != nil || len(matches) == 0 {
		t.Fatalf("old storage was not moved aside: %v %v", matches, err)
	}
	old, err := os.ReadFile(filepath.Join(matches[0], "1", "a.txt"))
	if err != nil || string(old) != "v2" {
		t.Fatalf("old storage content = %q, err=%v", old, err)
	}
}

func TestRestoreUploadLimitAndStream(t *testing.T) {
	maintenance.Exit()
	t.Cleanup(maintenance.Exit)

	dir := t.TempDir()
	store := newFakeStore(1)
	clock := newTestClock(time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC))
	payload := "-- upload dump\n"
	svc, err := New(Options{
		Dir: dir, StorageDir: t.TempDir(),
		DSN:             "user:pass@tcp(127.0.0.1:3306)/stockforge?parseTime=true",
		Dump:            fakeDump(payload),
		Store:           store,
		Now:             clock.Now,
		Version:         "1.13.3",
		RestoreMaxBytes: 64,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	var restored bytes.Buffer
	svc.restore = func(_ context.Context, src io.Reader) error {
		_, err := io.Copy(&restored, src)
		return err
	}

	if _, err := svc.RestoreUpload(context.Background(), 1, audit.Actor{TenantID: 1},
		"big.zip", "RESTORE", 1024, strings.NewReader("x")); !errors.Is(err, ErrRestoreTooLarge) {
		t.Fatalf("size error = %v", err)
	}

	archive := filepath.Join(dir, "upload-source.zip")
	dbPayload := []byte("-- upload dump\n")
	writeTestZip(t, archive, map[string][]byte{
		"manifest.json": manifestBytes(t, manifest{
			Kind: string(KindDB), DatabaseBytes: int64(len(dbPayload)), DatabaseSHA256: shaOf(string(dbPayload)),
		}),
		"database.sql": dbPayload,
	})
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	svc.restoreMax = int64(len(data)) + 1
	result, err := svc.RestoreUpload(context.Background(), 1, audit.Actor{TenantID: 1},
		"uploaded.zip", "RESTORE", int64(len(data)), bytes.NewReader(data))
	if err != nil {
		t.Fatalf("RestoreUpload: %v", err)
	}
	if restored.String() != string(dbPayload) {
		t.Fatalf("restored = %q", restored.String())
	}
	if result.ArchiveName != "uploaded.zip" {
		t.Fatalf("archive name = %q", result.ArchiveName)
	}
}

func TestRestoreLegacyCombinedArchive(t *testing.T) {
	maintenance.Exit()
	t.Cleanup(maintenance.Exit)

	dir := t.TempDir()
	storage := t.TempDir()
	target := filepath.Join(storage, "1", "a.txt")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("current"), 0o644); err != nil {
		t.Fatal(err)
	}
	store := newFakeStore(1)
	clock := newTestClock(time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC))
	svc := newEngineService(t, dir, storage, store, clock)
	var restored bytes.Buffer
	svc.restore = func(_ context.Context, src io.Reader) error {
		_, err := io.Copy(&restored, src)
		return err
	}

	legacy := filepath.Join(dir, "stockforge-backup-20251201-000000.zip")
	dbPayload := []byte("-- legacy db\n")
	oldManifest, _ := json.Marshal(map[string]any{
		"created_at":     "2025-12-01T00:00:00Z",
		"database":       "stockforge",
		"app_version":    "1.0.0",
		"file_count":     1,
		"file_bytes":     3,
		"database_bytes": len(dbPayload),
	})
	writeTestZip(t, legacy, map[string][]byte{
		"manifest.json": oldManifest,
		"database.sql":  dbPayload,
		"files/1/a.txt": []byte("old"),
	})

	result, err := svc.Restore(context.Background(), RestoreInput{
		TenantID: 1, ArchiveName: filepath.Base(legacy), Confirm: "RESTORE",
	})
	if err != nil {
		t.Fatalf("Restore legacy: %v", err)
	}
	if restored.String() != string(dbPayload) {
		t.Fatalf("db restored = %q", restored.String())
	}
	if len(result.Restored) != 2 {
		t.Fatalf("restored = %v", result.Restored)
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != "old" {
		t.Fatalf("legacy files restore = %q, err=%v", got, err)
	}
}
