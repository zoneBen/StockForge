// Package backup creates scheduled archives of the database and uploaded
// documents. Archives are plain zip files containing database.sql, files/...,
// and a small manifest.json, which makes a backup restorable without the
// StockForge server itself.
package backup

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/go-sql-driver/mysql"
)

const (
	backupNamePrefix = "stockforge-backup-"
	backupNameSuffix = ".zip"
	backupTimeLayout = "20060102-150405"
)

var (
	backupNamePattern = regexp.MustCompile(`^stockforge-backup-\d{8}-\d{6}\.zip$`)

	// ErrAlreadyRunning means another backup is still in progress.
	ErrAlreadyRunning = errors.New("backup: a backup is already running")
	// ErrInvalidName means the requested archive name is not a backup name.
	ErrInvalidName = errors.New("backup: invalid backup name")
	// ErrNotFound means the requested archive does not exist.
	ErrNotFound = errors.New("backup: backup not found")
)

// Options configures a Service.
type Options struct {
	Dir           string
	StorageDir    string
	DSN           string
	DatabaseName  string
	Interval      time.Duration
	Retention     time.Duration
	MysqldumpPath string
	Version       string
	Logger        *slog.Logger
	Enabled       bool
	// Dump overrides mysqldump; tests inject a fake.
	Dump DumpFunc
	// Now overrides the clock; tests pin it for deterministic names.
	Now func() time.Time
}

// Service creates, lists and prunes backup archives.
type Service struct {
	dir        string
	storageDir string
	dbName     string
	interval   time.Duration
	retention  time.Duration
	version    string
	enabled    bool
	logger     *slog.Logger
	dump       DumpFunc
	now        func() time.Time
	runMu      sync.Mutex
}

// New validates options and builds the service. Directories are created
// lazily so a disabled or misconfigured backup section does not block startup.
func New(opts Options) (*Service, error) {
	dir := strings.TrimSpace(opts.Dir)
	if dir == "" {
		return nil, errors.New("backup: dir is required")
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve backup dir: %w", err)
	}

	storageDir := strings.TrimSpace(opts.StorageDir)
	if storageDir != "" {
		absStorage, absErr := filepath.Abs(storageDir)
		if absErr != nil {
			return nil, fmt.Errorf("resolve storage dir: %w", absErr)
		}
		storageDir = absStorage
	}

	interval := opts.Interval
	if interval <= 0 {
		interval = 24 * time.Hour
	}
	retention := opts.Retention
	if retention <= 0 {
		retention = 30 * 24 * time.Hour
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}

	dbName := strings.TrimSpace(opts.DatabaseName)
	if dbName == "" && strings.TrimSpace(opts.DSN) != "" {
		if cfg, parseErr := mysql.ParseDSN(opts.DSN); parseErr == nil {
			dbName = strings.TrimSpace(cfg.DBName)
		}
	}

	dump := opts.Dump
	if dump == nil {
		dump = NewMySQLDumper(opts.DSN, opts.MysqldumpPath).Dump
	}

	return &Service{
		dir:        absDir,
		storageDir: storageDir,
		dbName:     dbName,
		interval:   interval,
		retention:  retention,
		version:    opts.Version,
		enabled:    opts.Enabled,
		logger:     logger,
		dump:       dump,
		now:        now,
	}, nil
}

// LogError records a failed run with the configured logger. Callers use it to
// keep the client-facing message generic.
func (s *Service) LogError(err error) {
	if err != nil {
		s.logger.Warn("backup run failed", "error", err)
	}
}

// Start runs one backup immediately when enabled, then repeats every interval
// until ctx is cancelled. Calls never overlap.
func (s *Service) Start(ctx context.Context) {
	if !s.enabled {
		return
	}
	go s.runLoop(ctx)
}

func (s *Service) runLoop(ctx context.Context) {
	s.runScheduled(ctx)
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.runScheduled(ctx)
		}
	}
}

func (s *Service) runScheduled(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	info, err := s.Run(ctx)
	if err != nil {
		if errors.Is(err, ErrAlreadyRunning) {
			s.logger.Warn("scheduled backup skipped: previous run still active")
			return
		}
		if ctx.Err() == nil {
			s.logger.Warn("scheduled backup failed", "error", err)
		}
		return
	}
	s.logger.Info("scheduled backup complete",
		"name", info.Name, "size_bytes", info.SizeBytes)
}

// Run creates one archive. A failed dump or file copy removes the temp file,
// so a partial archive is never visible under the final name.
func (s *Service) Run(ctx context.Context) (*BackupInfo, error) {
	if !s.runMu.TryLock() {
		return nil, ErrAlreadyRunning
	}
	defer s.runMu.Unlock()

	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return nil, fmt.Errorf("create backup dir: %w", err)
	}

	now := s.now().UTC()
	name := backupNamePrefix + now.Format(backupTimeLayout) + backupNameSuffix
	finalPath := filepath.Join(s.dir, name)
	if _, err := os.Stat(finalPath); err == nil {
		return nil, fmt.Errorf("backup: %s already exists", name)
	}

	tmp, err := os.CreateTemp(s.dir, ".backup-*.tmp")
	if err != nil {
		return nil, fmt.Errorf("create backup temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}

	zw := zip.NewWriter(tmp)
	dbBytes, err := s.writeDatabase(ctx, zw, now)
	if err != nil {
		_ = zw.Close()
		cleanup()
		return nil, err
	}
	fileCount, fileBytes, err := s.writeFiles(ctx, zw)
	if err != nil {
		_ = zw.Close()
		cleanup()
		return nil, err
	}

	manifestData := manifest{
		CreatedAt:     now.Format(time.RFC3339),
		Database:      s.dbName,
		AppVersion:    s.version,
		FileCount:     fileCount,
		FileBytes:     fileBytes,
		DatabaseBytes: dbBytes,
	}
	if err := writeManifest(zw, manifestData); err != nil {
		_ = zw.Close()
		cleanup()
		return nil, err
	}
	if err := zw.Close(); err != nil {
		cleanup()
		return nil, fmt.Errorf("finalize backup zip: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return nil, fmt.Errorf("sync backup zip: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return nil, fmt.Errorf("close backup zip: %w", err)
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		return nil, fmt.Errorf("commit backup zip: %w", err)
	}
	_ = os.Chmod(finalPath, 0o644)

	s.prune(now)

	stat, err := os.Stat(finalPath)
	if err != nil {
		return nil, fmt.Errorf("stat backup zip: %w", err)
	}
	return &BackupInfo{
		Name:      name,
		SizeBytes: stat.Size(),
		CreatedAt: now.Format(time.RFC3339),
	}, nil
}

func (s *Service) writeDatabase(ctx context.Context, zw *zip.Writer, now time.Time) (int64, error) {
	header := &zip.FileHeader{Name: "database.sql", Method: zip.Deflate, Modified: now}
	w, err := zw.CreateHeader(header)
	if err != nil {
		return 0, fmt.Errorf("create database.sql entry: %w", err)
	}
	counter := &countingWriter{w: w}
	if err := s.dump(ctx, counter); err != nil {
		return counter.n, err
	}
	return counter.n, nil
}

func (s *Service) writeFiles(ctx context.Context, zw *zip.Writer) (int, int64, error) {
	if s.storageDir == "" {
		return 0, 0, nil
	}
	info, err := os.Stat(s.storageDir)
	if errors.Is(err, os.ErrNotExist) {
		return 0, 0, nil
	}
	if err != nil {
		return 0, 0, fmt.Errorf("stat storage dir: %w", err)
	}
	if !info.IsDir() {
		return 0, 0, fmt.Errorf("storage dir %s is not a directory", s.storageDir)
	}

	count := 0
	var total int64
	err = filepath.WalkDir(s.storageDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if d.IsDir() {
			// Never archive the backup directory itself (it may be nested under
			// the storage root), and never follow into a nested backup output.
			if samePath(path, s.dir) {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(s.storageDir, path)
		if err != nil {
			return err
		}
		if rel == "." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
			return nil
		}
		n, err := appendFile(zw, path, "files/"+filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		count++
		total += n
		return nil
	})
	if err != nil {
		return count, total, fmt.Errorf("archive storage files: %w", err)
	}
	return count, total, nil
}

func appendFile(zw *zip.Writer, path, name string) (int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, fmt.Errorf("open %s: %w", name, err)
	}
	defer func() { _ = file.Close() }()

	info, err := file.Stat()
	if err != nil {
		return 0, fmt.Errorf("stat %s: %w", name, err)
	}
	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return 0, fmt.Errorf("zip header %s: %w", name, err)
	}
	header.Name = name
	header.Method = zip.Deflate

	w, err := zw.CreateHeader(header)
	if err != nil {
		return 0, fmt.Errorf("create %s entry: %w", name, err)
	}
	n, err := io.Copy(w, file)
	if err != nil {
		return n, fmt.Errorf("write %s entry: %w", name, err)
	}
	return n, nil
}

func writeManifest(zw *zip.Writer, m manifest) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal backup manifest: %w", err)
	}
	w, err := zw.Create("manifest.json")
	if err != nil {
		return fmt.Errorf("create manifest entry: %w", err)
	}
	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("write manifest entry: %w", err)
	}
	return nil
}

// List returns archives newest first and ignores unrelated files.
func (s *Service) List() ([]BackupInfo, error) {
	entries, err := os.ReadDir(s.dir)
	if errors.Is(err, os.ErrNotExist) {
		return []BackupInfo{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read backup dir: %w", err)
	}

	out := make([]BackupInfo, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		created, ok := parseBackupTime(entry.Name())
		if !ok {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		out = append(out, BackupInfo{
			Name:      entry.Name(),
			SizeBytes: info.Size(),
			CreatedAt: created.Format(time.RFC3339),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt > out[j].CreatedAt
	})
	return out, nil
}

// Open resolves a backup file name to an absolute path, rejecting traversal
// and any name that is not a generated archive name.
func (s *Service) Open(name string) (string, error) {
	raw := strings.TrimSpace(name)
	if raw == "" || filepath.Base(raw) != raw || !backupNamePattern.MatchString(raw) {
		return "", ErrInvalidName
	}
	path := filepath.Join(s.dir, raw)
	rel, err := filepath.Rel(s.dir, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", ErrInvalidName
	}
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("stat backup: %w", err)
	}
	if !info.Mode().IsRegular() {
		return "", ErrNotFound
	}
	return path, nil
}

// prune deletes matching archives older than the retention window. Files that
// do not match the generated name pattern are never touched.
func (s *Service) prune(now time.Time) {
	if s.retention <= 0 {
		return
	}
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		s.logger.Warn("backup retention scan failed", "error", err)
		return
	}
	cutoff := now.Add(-s.retention)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		created, ok := parseBackupTime(entry.Name())
		if !ok || !created.Before(cutoff) {
			continue
		}
		if err := os.Remove(filepath.Join(s.dir, entry.Name())); err != nil {
			s.logger.Warn("backup retention delete failed",
				"name", entry.Name(), "error", err)
		}
	}
}

func parseBackupTime(name string) (time.Time, bool) {
	match := backupNamePattern.FindStringSubmatch(name)
	if match == nil {
		return time.Time{}, false
	}
	stamp := strings.TrimPrefix(match[0], backupNamePrefix)
	stamp = strings.TrimSuffix(stamp, backupNameSuffix)
	parsed, err := time.Parse(backupTimeLayout, stamp)
	if err != nil {
		return time.Time{}, false
	}
	return parsed.UTC(), true
}

func samePath(left, right string) bool {
	if left == "" || right == "" {
		return false
	}
	return filepath.Clean(left) == filepath.Clean(right)
}

type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}
