package backup

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// --- archive creation -------------------------------------------------------

func (s *Service) createDBArchive(ctx context.Context, tenantID int64, trigger Trigger) (*Archive, error) {
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return nil, fmt.Errorf("create backup dir: %w", err)
	}
	now := s.now().UTC()
	name, finalPath, stamp, err := s.allocateArchiveName(KindDB, now)
	if err != nil {
		return nil, err
	}

	tmp, err := os.CreateTemp(s.dir, ".backup-db-*.tmp")
	if err != nil {
		return nil, fmt.Errorf("create backup temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}

	zw := zip.NewWriter(tmp)
	dbBytes, dbSHA, err := s.writeDatabase(ctx, zw, stamp)
	if err != nil {
		_ = zw.Close()
		cleanup()
		return nil, err
	}
	m := manifest{
		Kind:           string(KindDB),
		CreatedAt:      stamp.Format(time.RFC3339),
		Database:       s.dbName,
		AppVersion:     s.version,
		DatabaseBytes:  dbBytes,
		DatabaseSHA256: dbSHA,
		Fingerprint:    dbSHA,
	}
	manifestJSON, err := marshalManifest(zw, m)
	if err != nil {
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

	stat, err := os.Stat(finalPath)
	if err != nil {
		return nil, fmt.Errorf("stat backup zip: %w", err)
	}
	archive := &Archive{
		ID:            s.nextID(),
		TenantID:      tenantID,
		Name:          name,
		Kind:          KindDB,
		SizeBytes:     stat.Size(),
		DatabaseBytes: dbBytes,
		Fingerprint:   dbSHA,
		CreatedAt:     stamp,
		Status:        "COMPLETE",
		Manifest:      manifestJSON,
	}
	if s.store != nil {
		if err := s.store.InsertArchive(context.Background(), archive); err != nil {
			_ = os.Remove(finalPath)
			return nil, err
		}
	}
	s.logger.Info("database backup complete", "name", name, "bytes", stat.Size(), "trigger", trigger)
	return archive, nil
}

// fileMeta is one regular file under the storage root.
type fileMeta struct {
	Rel     string
	Full    string
	Size    int64
	ModTime time.Time
}

func (s *Service) createFilesArchive(ctx context.Context, tenantID int64, trigger Trigger, force bool) (*Archive, string, error) {
	entries, fingerprint, err := s.scanFiles(ctx)
	if err != nil {
		return nil, "", err
	}
	if !force && s.store != nil {
		latest, err := s.store.LatestCompleteArchive(ctx, tenantID, KindFiles)
		if err != nil {
			s.logger.Warn("load latest files archive failed", "error", err)
		} else if latest != nil && latest.Fingerprint != "" && latest.Fingerprint == fingerprint &&
			s.archiveFileExists(latest.Name) {
			now := s.now().UTC()
			if err := s.store.UpdateArchiveVerified(context.Background(), latest.ID, now); err != nil {
				s.logger.Warn("promote files archive failed", "name", latest.Name, "error", err)
			}
			return nil, "文件未变化，已复用上次备份", nil
		}
	}

	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return nil, "", fmt.Errorf("create backup dir: %w", err)
	}
	now := s.now().UTC()
	name, finalPath, stamp, err := s.allocateArchiveName(KindFiles, now)
	if err != nil {
		return nil, "", err
	}

	tmp, err := os.CreateTemp(s.dir, ".backup-files-*.tmp")
	if err != nil {
		return nil, "", fmt.Errorf("create backup temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}
	zw := zip.NewWriter(tmp)

	manifestFiles := make([]manifestFile, 0, len(entries))
	var fileBytes int64
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			_ = zw.Close()
			cleanup()
			return nil, "", err
		}
		sha, size, err := appendFileHashed(zw, entry.Full, "files/"+entry.Rel)
		if err != nil {
			_ = zw.Close()
			cleanup()
			return nil, "", err
		}
		manifestFiles = append(manifestFiles, manifestFile{
			Path:    entry.Rel,
			Size:    size,
			ModTime: entry.ModTime.UTC().Format(time.RFC3339Nano),
			SHA256:  sha,
		})
		fileBytes += size
	}

	m := manifest{
		Kind:        string(KindFiles),
		CreatedAt:   stamp.Format(time.RFC3339),
		Database:    s.dbName,
		AppVersion:  s.version,
		FileCount:   len(manifestFiles),
		FileBytes:   fileBytes,
		Fingerprint: fingerprint,
		Files:       manifestFiles,
	}
	manifestJSON, err := marshalManifest(zw, m)
	if err != nil {
		_ = zw.Close()
		cleanup()
		return nil, "", err
	}
	if err := zw.Close(); err != nil {
		cleanup()
		return nil, "", fmt.Errorf("finalize backup zip: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return nil, "", fmt.Errorf("sync backup zip: %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return nil, "", fmt.Errorf("close backup zip: %w", err)
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		return nil, "", fmt.Errorf("commit backup zip: %w", err)
	}
	_ = os.Chmod(finalPath, 0o644)

	stat, err := os.Stat(finalPath)
	if err != nil {
		return nil, "", fmt.Errorf("stat backup zip: %w", err)
	}
	archive := &Archive{
		ID:          s.nextID(),
		TenantID:    tenantID,
		Name:        name,
		Kind:        KindFiles,
		SizeBytes:   stat.Size(),
		FileCount:   len(manifestFiles),
		Fingerprint: fingerprint,
		CreatedAt:   stamp,
		Status:      "COMPLETE",
		Manifest:    manifestJSON,
	}
	if s.store != nil {
		if err := s.store.InsertArchive(context.Background(), archive); err != nil {
			_ = os.Remove(finalPath)
			return nil, "", err
		}
	}
	s.logger.Info("files backup complete", "name", name, "files", len(manifestFiles),
		"bytes", stat.Size(), "trigger", trigger)
	return archive, "", nil
}

func (s *Service) allocateArchiveName(kind Kind, now time.Time) (name, finalPath string, stamp time.Time, err error) {
	for i := 0; i < 300; i++ {
		stamp = now.Add(time.Duration(i) * time.Second)
		name = archiveName(kind, stamp)
		finalPath = filepath.Join(s.dir, name)
		_, statErr := os.Stat(finalPath)
		if errors.Is(statErr, os.ErrNotExist) {
			return name, finalPath, stamp, nil
		}
		if statErr != nil {
			return "", "", time.Time{}, fmt.Errorf("stat backup target: %w", statErr)
		}
	}
	return "", "", time.Time{}, errors.New("backup: could not allocate a unique archive name")
}

func archiveName(kind Kind, t time.Time) string {
	switch kind {
	case KindDB:
		return dbNamePrefix + t.Format(backupTimeLayout) + backupNameSuffix
	case KindFiles:
		return filesNamePrefix + t.Format(backupTimeLayout) + backupNameSuffix
	default:
		return backupNamePrefix + t.Format(backupTimeLayout) + backupNameSuffix
	}
}

// scanFiles walks the storage root, skipping the backup directory, and returns
// sorted metadata plus a tree fingerprint (path + size + mtime).
func (s *Service) scanFiles(ctx context.Context) ([]fileMeta, string, error) {
	if s.storageDir == "" {
		return nil, fingerprintOf(nil), nil
	}
	info, err := os.Stat(s.storageDir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fingerprintOf(nil), nil
	}
	if err != nil {
		return nil, "", fmt.Errorf("stat storage dir: %w", err)
	}
	if !info.IsDir() {
		return nil, "", fmt.Errorf("storage dir %s is not a directory", s.storageDir)
	}

	var entries []fileMeta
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
		fileInfo, err := d.Info()
		if err != nil {
			return err
		}
		entries = append(entries, fileMeta{
			Rel:     filepath.ToSlash(rel),
			Full:    path,
			Size:    fileInfo.Size(),
			ModTime: fileInfo.ModTime(),
		})
		return nil
	})
	if err != nil {
		return nil, "", fmt.Errorf("archive storage files: %w", err)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Rel < entries[j].Rel })
	return entries, fingerprintOf(entries), nil
}

func fingerprintOf(entries []fileMeta) string {
	h := sha256.New()
	for _, entry := range entries {
		_, _ = io.WriteString(h, entry.Rel)
		_, _ = io.WriteString(h, "\x00")
		_, _ = io.WriteString(h, strconv.FormatInt(entry.Size, 10))
		_, _ = io.WriteString(h, "\x00")
		_, _ = io.WriteString(h, strconv.FormatInt(entry.ModTime.UTC().UnixNano(), 10))
		_, _ = io.WriteString(h, "\n")
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (s *Service) writeDatabase(ctx context.Context, zw *zip.Writer, now time.Time) (int64, string, error) {
	header := &zip.FileHeader{Name: "database.sql", Method: zip.Deflate, Modified: now}
	w, err := zw.CreateHeader(header)
	if err != nil {
		return 0, "", fmt.Errorf("create database.sql entry: %w", err)
	}
	hash := sha256.New()
	counter := &countingWriter{w: io.MultiWriter(w, hash)}
	if err := s.dump(ctx, counter); err != nil {
		return counter.n, "", err
	}
	return counter.n, hex.EncodeToString(hash.Sum(nil)), nil
}

func appendFileHashed(zw *zip.Writer, path, name string) (string, int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", 0, fmt.Errorf("open %s: %w", name, err)
	}
	defer func() { _ = file.Close() }()

	info, err := file.Stat()
	if err != nil {
		return "", 0, fmt.Errorf("stat %s: %w", name, err)
	}
	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return "", 0, fmt.Errorf("zip header %s: %w", name, err)
	}
	header.Name = name
	header.Method = zip.Deflate

	w, err := zw.CreateHeader(header)
	if err != nil {
		return "", 0, fmt.Errorf("create %s entry: %w", name, err)
	}
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(w, hash), file)
	if err != nil {
		return "", n, fmt.Errorf("write %s entry: %w", name, err)
	}
	return hex.EncodeToString(hash.Sum(nil)), n, nil
}

func writeManifest(zw *zip.Writer, m manifest) error {
	_, err := marshalManifest(zw, m)
	return err
}

func marshalManifest(zw *zip.Writer, m manifest) (json.RawMessage, error) {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal backup manifest: %w", err)
	}
	w, err := zw.Create("manifest.json")
	if err != nil {
		return nil, fmt.Errorf("create manifest entry: %w", err)
	}
	if _, err := w.Write(data); err != nil {
		return nil, fmt.Errorf("write manifest entry: %w", err)
	}
	return json.RawMessage(data), nil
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
