package backup

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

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
	dbBytes, dbSHA, err := s.writeDatabase(ctx, zw, now)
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
		Kind:           string(KindBoth),
		CreatedAt:      now.Format(time.RFC3339),
		Database:       s.dbName,
		AppVersion:     s.version,
		FileCount:      fileCount,
		FileBytes:      fileBytes,
		DatabaseBytes:  dbBytes,
		DatabaseSHA256: dbSHA,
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
		Kind:      string(KindBoth),
	}, nil
}

// StartRunAsync starts DB and/or FILES runs in the background. The request
// context is not used for the work so a client disconnect cannot abort a dump.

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
