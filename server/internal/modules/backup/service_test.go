package backup

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fixedNow(t *testing.T, value time.Time) func() time.Time {
	t.Helper()
	return func() time.Time { return value }
}

func fakeDump(payload string) DumpFunc {
	return func(_ context.Context, dest io.Writer) error {
		_, err := io.WriteString(dest, payload)
		return err
	}
}

func newService(t *testing.T, opts Options) *Service {
	t.Helper()
	if opts.DSN == "" && opts.Dump == nil {
		opts.DSN = "user:pass@tcp(127.0.0.1:3306)/stockforge?parseTime=true"
	}
	if opts.Version == "" {
		opts.Version = "1.8.0"
	}
	svc, err := New(opts)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return svc
}

func readZip(t *testing.T, path string) map[string][]byte {
	t.Helper()
	reader, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	defer func() { _ = reader.Close() }()
	out := make(map[string][]byte, len(reader.File))
	for _, file := range reader.File {
		rc, err := file.Open()
		if err != nil {
			t.Fatalf("open %s: %v", file.Name, err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatalf("read %s: %v", file.Name, err)
		}
		out[file.Name] = data
	}
	return out
}

func TestRunCreatesArchiveWithDatabaseFilesAndManifest(t *testing.T) {
	root := t.TempDir()
	// Nest the backup dir under the storage root to prove it is excluded.
	storage := root
	backups := filepath.Join(root, "backups")
	if err := os.MkdirAll(filepath.Join(storage, "1", "2026"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(storage, "1", "2026", "a.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(storage, "2", "2026"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(storage, "2", "2026", "b.bin"), []byte{1, 2, 3, 4}, 0o644); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	svc := newService(t, Options{
		Dir:        backups,
		StorageDir: storage,
		DSN:        "user:pass@tcp(127.0.0.1:3306)/stockforge?parseTime=true",
		Dump:       fakeDump("CREATE TABLE t (id int);\n"),
		Now:        fixedNow(t, now),
	})

	info, err := svc.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if info.Name != "stockforge-backup-20260110-120000.zip" {
		t.Fatalf("name = %q", info.Name)
	}
	if info.CreatedAt != now.Format(time.RFC3339) {
		t.Fatalf("created_at = %q", info.CreatedAt)
	}
	if info.SizeBytes <= 0 {
		t.Fatalf("size = %d", info.SizeBytes)
	}

	entries := readZip(t, filepath.Join(backups, info.Name))
	if got := string(entries["database.sql"]); got != "CREATE TABLE t (id int);\n" {
		t.Fatalf("database.sql = %q", got)
	}
	if got := string(entries["files/1/2026/a.txt"]); got != "hello" {
		t.Fatalf("files/1/2026/a.txt = %q", got)
	}
	if got := entries["files/2/2026/b.bin"]; len(got) != 4 {
		t.Fatalf("files/2/2026/b.bin = %v", got)
	}
	for name := range entries {
		if strings.HasPrefix(name, "files/backups/") {
			t.Fatalf("backup dir must be excluded, found %q", name)
		}
	}

	var m manifest
	if err := json.Unmarshal(entries["manifest.json"], &m); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	if m.Database != "stockforge" || m.AppVersion != "1.8.0" {
		t.Fatalf("manifest = %+v", m)
	}
	if m.FileCount != 2 || m.FileBytes != int64(len("hello")+4) {
		t.Fatalf("manifest counts = %+v", m)
	}
	if m.DatabaseBytes != int64(len("CREATE TABLE t (id int);\n")) {
		t.Fatalf("manifest database bytes = %d", m.DatabaseBytes)
	}
	if m.CreatedAt != now.Format(time.RFC3339) {
		t.Fatalf("manifest created_at = %q", m.CreatedAt)
	}
}

func TestRunLeavesNoPartialArchiveWhenDumpFails(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	svc := newService(t, Options{
		Dir:        dir,
		StorageDir: t.TempDir(),
		DSN:        "user:pass@tcp(127.0.0.1:3306)/stockforge?parseTime=true",
		Dump: func(_ context.Context, dest io.Writer) error {
			_, _ = io.WriteString(dest, "partial data")
			return errors.New("mysqldump exploded")
		},
		Now: fixedNow(t, now),
	})

	info, err := svc.Run(context.Background())
	if err == nil {
		t.Fatal("expected Run to fail")
	}
	if info != nil {
		t.Fatalf("info = %+v", info)
	}
	entries, readErr := os.ReadDir(dir)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if len(entries) != 0 {
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		t.Fatalf("failed run left files behind: %v", names)
	}
}

func TestRunPrunesOldArchivesOnly(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "stockforge-backup-20260101-000000.zip")
	recent := filepath.Join(dir, "stockforge-backup-20260109-000000.zip")
	unrelated := filepath.Join(dir, "notes.txt")
	for _, path := range []string{old, recent, unrelated} {
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	svc := newService(t, Options{
		Dir:        dir,
		StorageDir: "",
		DSN:        "user:pass@tcp(127.0.0.1:3306)/stockforge?parseTime=true",
		Dump:       fakeDump("-- sql\n"),
		Retention:  48 * time.Hour,
		Now:        fixedNow(t, now),
	})
	if _, err := svc.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}

	if _, err := os.Stat(old); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old archive should be pruned: %v", err)
	}
	if _, err := os.Stat(recent); err != nil {
		t.Fatalf("recent archive should be kept: %v", err)
	}
	if _, err := os.Stat(unrelated); err != nil {
		t.Fatalf("unrelated file must never be deleted: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "stockforge-backup-20260110-120000.zip")); err != nil {
		t.Fatalf("new archive missing: %v", err)
	}
}

func TestListOpenAndPathSafety(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	svc := newService(t, Options{
		Dir:        dir,
		StorageDir: "",
		DSN:        "user:pass@tcp(127.0.0.1:3306)/stockforge?parseTime=true",
		Dump:       fakeDump("-- sql\n"),
		Now:        fixedNow(t, now),
	})
	info, err := svc.Run(context.Background())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	// Unrelated files and temp artifacts must be ignored by List.
	for _, name := range []string{"notes.txt", ".backup-123.tmp"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	list, err := svc.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 || list[0].Name != info.Name || list[0].SizeBytes != info.SizeBytes {
		t.Fatalf("list = %+v", list)
	}

	path, err := svc.Open(info.Name)
	if err != nil {
		t.Fatalf("Open(valid): %v", err)
	}
	if filepath.Dir(path) != dir {
		t.Fatalf("Open path = %q, dir = %q", path, dir)
	}

	for _, name := range []string{
		"../" + info.Name,
		"sub/" + info.Name,
		"notes.txt",
		"",
		"stockforge-backup-2026-01-10.zip",
	} {
		if _, err := svc.Open(name); !errors.Is(err, ErrInvalidName) {
			t.Errorf("Open(%q) error = %v, want ErrInvalidName", name, err)
		}
	}
	if _, err := svc.Open("stockforge-backup-20200101-000000.zip"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing archive error = %v, want ErrNotFound", err)
	}
}

func TestRunSkipsWhenAlreadyRunning(t *testing.T) {
	svc := newService(t, Options{
		Dir:        t.TempDir(),
		StorageDir: "",
		DSN:        "user:pass@tcp(127.0.0.1:3306)/stockforge?parseTime=true",
		Dump:       fakeDump("-- sql\n"),
	})
	svc.runMu.Lock()
	defer svc.runMu.Unlock()

	if _, err := svc.Run(context.Background()); !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("error = %v, want ErrAlreadyRunning", err)
	}
}

func TestStartRunsOnceImmediately(t *testing.T) {
	dir := t.TempDir()
	dumped := make(chan struct{}, 1)
	svc := newService(t, Options{
		Dir:        dir,
		StorageDir: "",
		DSN:        "user:pass@tcp(127.0.0.1:3306)/stockforge?parseTime=true",
		Dump: func(_ context.Context, dest io.Writer) error {
			select {
			case dumped <- struct{}{}:
			default:
			}
			_, err := io.WriteString(dest, "-- sql\n")
			return err
		},
		Enabled:  true,
		Interval: time.Hour,
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	svc.Start(ctx)

	select {
	case <-dumped:
	case <-time.After(2 * time.Second):
		t.Fatal("scheduled backup did not run immediately")
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		list, err := svc.List()
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		if len(list) == 1 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("archive was not committed, list = %+v", list)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestDisabledServiceDoesNotSchedule(t *testing.T) {
	svc := newService(t, Options{
		Dir:        t.TempDir(),
		StorageDir: "",
		DSN:        "user:pass@tcp(127.0.0.1:3306)/stockforge?parseTime=true",
		Dump:       fakeDump("-- sql\n"),
		Enabled:    false,
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	svc.Start(ctx)
	time.Sleep(20 * time.Millisecond)
	if list, err := svc.List(); err != nil || len(list) != 0 {
		t.Fatalf("disabled service created archives: %v %+v", err, list)
	}
}
