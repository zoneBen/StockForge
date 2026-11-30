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
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/maintenance"
)

var (
	// ErrRestoreConfirm means the caller did not send confirm: "RESTORE".
	ErrRestoreConfirm = errors.New("backup: restore confirmation required")
	// ErrArchiveInvalid means the zip structure, manifest or entries are unsafe.
	ErrArchiveInvalid = errors.New("backup: invalid backup archive")
	// ErrChecksum means a manifest checksum does not match the archive bytes.
	ErrChecksum = errors.New("backup: backup checksum mismatch")
	// ErrRestoreTooLarge means an uploaded archive exceeds the configured cap.
	ErrRestoreTooLarge = errors.New("backup: restore upload is too large")
)

// RestoreInput describes an in-place restore from an existing server archive.
type RestoreInput struct {
	TenantID    int64
	Actor       audit.Actor
	ArchiveName string
	Confirm     string
}

// Restore restores an archive that already exists in the backup directory.
func (s *Service) Restore(ctx context.Context, in RestoreInput) (*RestoreResult, error) {
	if err := requireConfirm(in.Confirm); err != nil {
		return nil, err
	}
	file, err := s.Open(in.ArchiveName)
	if err != nil {
		return nil, err
	}
	return s.restoreArchive(ctx, in.TenantID, in.Actor, file, in.ArchiveName)
}

// RestoreUpload streams a multipart upload to a temp file and restores it.
func (s *Service) RestoreUpload(ctx context.Context, tenantID int64, actor audit.Actor, originalName, confirm string, size int64, src io.Reader) (*RestoreResult, error) {
	if err := requireConfirm(confirm); err != nil {
		return nil, err
	}
	if size > s.restoreMax {
		return nil, ErrRestoreTooLarge
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return nil, fmt.Errorf("create backup dir: %w", err)
	}
	tmp, err := os.CreateTemp(s.dir, ".restore-upload-*.zip")
	if err != nil {
		return nil, fmt.Errorf("create restore temp file: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }()

	n, copyErr := io.Copy(tmp, io.LimitReader(src, s.restoreMax+1))
	closeErr := tmp.Close()
	if copyErr != nil {
		return nil, fmt.Errorf("store restore upload: %w", copyErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("close restore upload: %w", closeErr)
	}
	if n > s.restoreMax {
		return nil, ErrRestoreTooLarge
	}
	display := strings.TrimSpace(originalName)
	if display == "" {
		display = filepath.Base(tmpPath)
	} else {
		display = filepath.Base(display)
	}
	return s.restoreArchive(ctx, tenantID, actor, tmpPath, display)
}

func requireConfirm(confirm string) error {
	if !strings.EqualFold(strings.TrimSpace(confirm), "RESTORE") {
		return ErrRestoreConfirm
	}
	return nil
}

type archiveInspection struct {
	Kind     Kind
	Manifest manifest
	HasDB    bool
	HasFiles bool
	DBFile   string
	cleanup  func()
}

// inspectArchive validates entry paths, the manifest and the database
// checksum, and extracts database.sql to a temp file for the restore step.
func (s *Service) inspectArchive(archivePath string) (*archiveInspection, error) {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return nil, fmt.Errorf("%w: open zip: %v", ErrArchiveInvalid, err)
	}
	defer func() { _ = reader.Close() }()

	var (
		manifestEntry *zip.File
		dbEntry       *zip.File
		fileEntries   []*zip.File
		hasFiles      bool
		seen          = make(map[string]bool, len(reader.File))
	)
	for _, file := range reader.File {
		name := file.Name
		if name == "" {
			return nil, fmt.Errorf("%w: empty entry name", ErrArchiveInvalid)
		}
		if err := validateEntryName(name); err != nil {
			return nil, err
		}
		if file.FileInfo().IsDir() {
			continue
		}
		if file.Mode()&os.ModeSymlink != 0 || !file.Mode().IsRegular() {
			return nil, fmt.Errorf("%w: non-regular entry %q", ErrArchiveInvalid, name)
		}
		if seen[name] {
			return nil, fmt.Errorf("%w: duplicate entry %q", ErrArchiveInvalid, name)
		}
		seen[name] = true
		switch {
		case name == "manifest.json":
			manifestEntry = file
		case name == "database.sql":
			dbEntry = file
		case strings.HasPrefix(name, "files/"):
			hasFiles = true
			fileEntries = append(fileEntries, file)
		default:
			return nil, fmt.Errorf("%w: unexpected entry %q", ErrArchiveInvalid, name)
		}
	}
	if manifestEntry == nil {
		return nil, fmt.Errorf("%w: manifest.json is missing", ErrArchiveInvalid)
	}

	data, err := readZipFile(manifestEntry, 8<<20)
	if err != nil {
		return nil, fmt.Errorf("%w: read manifest: %v", ErrArchiveInvalid, err)
	}
	var m manifest
	if err := decodeManifest(data, &m); err != nil {
		return nil, fmt.Errorf("%w: decode manifest: %v", ErrArchiveInvalid, err)
	}

	kind := Kind(strings.TrimSpace(m.Kind))
	explicitKind := kind != "" && kind.valid()
	if !explicitKind {
		if dbEntry == nil && !hasFiles {
			return nil, fmt.Errorf("%w: no database.sql or files/ entries", ErrArchiveInvalid)
		}
		switch {
		case dbEntry != nil && hasFiles:
			kind = KindBoth
		case dbEntry != nil:
			kind = KindDB
		default:
			kind = KindFiles
		}
	}
	switch kind {
	case KindDB:
		if dbEntry == nil {
			return nil, fmt.Errorf("%w: manifest says DB but database.sql is missing", ErrArchiveInvalid)
		}
	case KindFiles:
		if !hasFiles && len(m.Files) > 0 {
			return nil, fmt.Errorf("%w: manifest lists files but the archive has none", ErrArchiveInvalid)
		}
	case KindBoth:
		if dbEntry == nil && !hasFiles {
			return nil, fmt.Errorf("%w: combined archive is empty", ErrArchiveInvalid)
		}
	}
	// Legacy archives have no per-file list but do record a file count.
	if len(m.Files) == 0 && m.FileCount > 0 && m.FileCount != len(fileEntries) {
		return nil, fmt.Errorf("%w: manifest lists %d files but the archive has %d",
			ErrArchiveInvalid, m.FileCount, len(fileEntries))
	}

	inspection := &archiveInspection{
		Kind:     kind,
		Manifest: m,
		HasDB:    dbEntry != nil,
		HasFiles: hasFiles,
		cleanup:  func() {},
	}

	if dbEntry != nil {
		dir, err := os.MkdirTemp(s.dir, ".restore-inspect-*")
		if err != nil {
			return nil, fmt.Errorf("create restore temp dir: %w", err)
		}
		inspection.cleanup = func() { _ = os.RemoveAll(dir) }
		dbPath := filepath.Join(dir, "database.sql")
		sum, size, err := extractZipFile(dbEntry, dbPath)
		if err != nil {
			inspection.cleanup()
			return nil, fmt.Errorf("%w: extract database.sql: %v", ErrArchiveInvalid, err)
		}
		if m.DatabaseSHA256 != "" && !strings.EqualFold(sum, m.DatabaseSHA256) {
			inspection.cleanup()
			return nil, fmt.Errorf("%w: database.sql", ErrChecksum)
		}
		if m.DatabaseBytes > 0 && size != m.DatabaseBytes {
			inspection.cleanup()
			return nil, fmt.Errorf("%w: database.sql size", ErrChecksum)
		}
		inspection.DBFile = dbPath
	}

	if len(m.Files) > 0 {
		expected := make(map[string]manifestFile, len(m.Files))
		for _, entry := range m.Files {
			if entry.Path == "" {
				inspection.cleanup()
				return nil, fmt.Errorf("%w: manifest has an empty file path", ErrArchiveInvalid)
			}
			if err := validateEntryName("files/" + entry.Path); err != nil {
				inspection.cleanup()
				return nil, err
			}
			expected[entry.Path] = entry
		}
		for _, file := range fileEntries {
			rel := strings.TrimPrefix(file.Name, "files/")
			entry, ok := expected[rel]
			if !ok {
				inspection.cleanup()
				return nil, fmt.Errorf("%w: file %q is not in the manifest", ErrArchiveInvalid, rel)
			}
			sum, size, err := hashZipFile(file)
			if err != nil {
				inspection.cleanup()
				return nil, fmt.Errorf("%w: read %q: %v", ErrArchiveInvalid, rel, err)
			}
			if entry.SHA256 != "" && !strings.EqualFold(sum, entry.SHA256) {
				inspection.cleanup()
				return nil, fmt.Errorf("%w: file %q", ErrChecksum, rel)
			}
			if entry.Size > 0 && size != entry.Size {
				inspection.cleanup()
				return nil, fmt.Errorf("%w: file %q size", ErrChecksum, rel)
			}
			delete(expected, rel)
		}
		if len(expected) > 0 {
			inspection.cleanup()
			for rel := range expected {
				return nil, fmt.Errorf("%w: manifest file %q is missing", ErrArchiveInvalid, rel)
			}
		}
	}
	return inspection, nil
}

// validateEntryName rejects traversal, absolute names, backslashes and odd
// path forms. Directory entries may end in "/".
func validateEntryName(name string) error {
	check := name
	if strings.HasSuffix(check, "/") {
		check = strings.TrimSuffix(check, "/")
	}
	if check == "" {
		return fmt.Errorf("%w: empty entry name", ErrArchiveInvalid)
	}
	if strings.ContainsAny(name, "\\\x00") {
		return fmt.Errorf("%w: unsafe entry name %q", ErrArchiveInvalid, name)
	}
	if strings.HasPrefix(check, "/") || path.IsAbs(check) || filepath.IsAbs(check) {
		return fmt.Errorf("%w: absolute entry name %q", ErrArchiveInvalid, name)
	}
	if filepath.VolumeName(check) != "" {
		return fmt.Errorf("%w: entry name has a volume %q", ErrArchiveInvalid, name)
	}
	cleaned := path.Clean(check)
	if cleaned != check {
		return fmt.Errorf("%w: non-canonical entry name %q", ErrArchiveInvalid, name)
	}
	for _, part := range strings.Split(cleaned, "/") {
		if part == ".." || part == "." {
			return fmt.Errorf("%w: traversal entry name %q", ErrArchiveInvalid, name)
		}
	}
	return nil
}

func (s *Service) restoreArchive(ctx context.Context, tenantID int64, actor audit.Actor, archivePath, displayName string) (*RestoreResult, error) {
	if maintenance.Active() {
		return nil, ErrAlreadyRunning
	}
	inspection, err := s.inspectArchive(archivePath)
	if err != nil {
		return nil, err
	}
	defer inspection.cleanup()

	restoreDB := inspection.HasDB && (inspection.Kind == KindDB || inspection.Kind == KindBoth)
	restoreFiles := inspection.HasFiles && (inspection.Kind == KindFiles || inspection.Kind == KindBoth)
	if !restoreDB && !restoreFiles {
		return nil, fmt.Errorf("%w: archive has no restorable parts", ErrArchiveInvalid)
	}

	// A restore excludes every backup and restore, not only the parts in the
	// archive, so a DB restore cannot race a files backup and vice versa.
	kinds := []Kind{KindDB, KindFiles}
	release, err := s.tryLockKinds(kinds)
	if err != nil {
		return nil, err
	}
	defer release()

	var dbReleases []func()
	if s.store != nil {
		for _, kind := range kinds {
			rel, acquired, err := s.store.AcquireLock(ctx, lockName(tenantID, kind))
			if err != nil {
				for _, prev := range dbReleases {
					prev()
				}
				return nil, fmt.Errorf("acquire restore lock: %w", err)
			}
			if !acquired {
				if rel != nil {
					rel()
				}
				for _, prev := range dbReleases {
					prev()
				}
				return nil, ErrAlreadyRunning
			}
			dbReleases = append(dbReleases, rel)
		}
	}
	defer func() {
		for _, rel := range dbReleases {
			rel()
		}
	}()

	result := &RestoreResult{ArchiveName: displayName}
	switch inspection.Kind {
	case KindDB:
		result.Restored = []string{string(KindDB)}
	case KindFiles:
		result.Restored = []string{string(KindFiles)}
	default:
		if restoreDB {
			result.Restored = append(result.Restored, string(KindDB))
		}
		if restoreFiles {
			result.Restored = append(result.Restored, string(KindFiles))
		}
	}

	run := &Run{
		ID:        s.nextID(),
		TenantID:  tenantID,
		Kind:      inspection.Kind,
		Trigger:   TriggerRestore,
		Status:    RunRunning,
		StartedAt: s.now().UTC(),
	}
	if s.store != nil {
		if err := s.store.InsertRun(ctx, run); err != nil {
			return nil, err
		}
	}

	fail := func(cause error, message string) (*RestoreResult, error) {
		s.finishRun(run, RunFailed, "", message, cause.Error(), "")
		s.auditRestore(ctx, actor, tenantID, result, cause)
		return nil, cause
	}

	// Safety archives are created before maintenance starts so the dump can
	// still read the live database.
	safety, err := s.createSafetyArchives(ctx, tenantID)
	result.SafetyArchives = safety
	if err != nil {
		return fail(fmt.Errorf("create pre-restore safety backup: %w", err), "恢复前安全备份失败")
	}

	maintenance.Enter()
	succeeded := false
	defer func() {
		if !succeeded {
			maintenance.Exit()
		}
	}()

	if restoreDB {
		if err := s.restoreDatabase(ctx, inspection.DBFile); err != nil {
			return fail(err, "数据库恢复失败")
		}
	}
	if restoreFiles {
		if err := s.restoreFiles(ctx, archivePath, inspection); err != nil {
			return fail(err, "文件恢复失败")
		}
	}

	succeeded = true
	s.finishRun(run, RunSuccess, displayName, "恢复完成", "", "")
	s.auditRestore(ctx, actor, tenantID, result, nil)

	restartScheduled := s.scheduleRestart()
	result.RestartRequired = !restartScheduled
	if restartScheduled {
		result.Message = "数据恢复完成，服务器即将自动重启"
	} else {
		result.Message = "数据恢复完成，请手动重启服务器"
	}
	s.logger.Info("restore complete",
		"archive", displayName, "restored", result.Restored,
		"safety_archives", result.SafetyArchives, "restart_scheduled", restartScheduled)
	return result, nil
}

func (s *Service) createSafetyArchives(ctx context.Context, tenantID int64) ([]string, error) {
	var names []string
	if s.dbName != "" {
		archive, err := s.createDBArchive(ctx, tenantID, TriggerRestore)
		if err != nil {
			return names, err
		}
		if archive != nil {
			names = append(names, archive.Name)
		}
	}
	archive, _, err := s.createFilesArchive(ctx, tenantID, TriggerRestore, true)
	if err != nil {
		return names, err
	}
	if archive != nil {
		names = append(names, archive.Name)
	}
	return names, nil
}

func (s *Service) restoreDatabase(ctx context.Context, databaseSQL string) error {
	if databaseSQL == "" {
		return fmt.Errorf("%w: database.sql is missing", ErrArchiveInvalid)
	}
	file, err := os.Open(databaseSQL)
	if err != nil {
		return fmt.Errorf("open extracted database.sql: %w", err)
	}
	defer func() { _ = file.Close() }()
	hash := sha256.New()
	if err := s.restore(ctx, io.TeeReader(file, hash)); err != nil {
		return fmt.Errorf("restore database: %w", err)
	}
	s.logger.Info("database restored", "sha256", hex.EncodeToString(hash.Sum(nil)))
	return nil
}

func (s *Service) restoreFiles(ctx context.Context, archivePath string, inspection *archiveInspection) error {
	if strings.TrimSpace(s.storageDir) == "" {
		return errors.New("backup: storage dir is not configured")
	}
	parent := filepath.Dir(s.storageDir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return fmt.Errorf("create storage parent: %w", err)
	}
	tempDir, err := os.MkdirTemp(parent, ".restore-files-*")
	if err != nil {
		return fmt.Errorf("create files restore temp dir: %w", err)
	}
	keepTemp := false
	defer func() {
		if !keepTemp {
			_ = os.RemoveAll(tempDir)
		}
	}()

	if err := s.extractFiles(ctx, archivePath, inspection, tempDir); err != nil {
		return err
	}
	oldPath, err := s.swapStorage(tempDir)
	if err != nil {
		return err
	}
	keepTemp = true
	s.logger.Info("storage swapped", "old", oldPath, "new", s.storageDir)
	return nil
}

func (s *Service) extractFiles(ctx context.Context, archivePath string, inspection *archiveInspection, root string) error {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("%w: open zip: %v", ErrArchiveInvalid, err)
	}
	defer func() { _ = reader.Close() }()

	expected := make(map[string]manifestFile, len(inspection.Manifest.Files))
	for _, entry := range inspection.Manifest.Files {
		expected[entry.Path] = entry
	}
	seen := make(map[string]bool, len(inspection.Manifest.Files))
	for _, file := range reader.File {
		if !strings.HasPrefix(file.Name, "files/") {
			continue
		}
		rel := strings.TrimPrefix(file.Name, "files/")
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(safeJoin(root, rel), 0o755); err != nil {
				return fmt.Errorf("create restore dir: %w", err)
			}
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := validateEntryName(file.Name); err != nil {
			return err
		}
		dest := safeJoin(root, rel)
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return fmt.Errorf("create restore dir: %w", err)
		}
		sum, size, err := extractZipFile(file, dest)
		if err != nil {
			return fmt.Errorf("%w: extract %q: %v", ErrArchiveInvalid, rel, err)
		}
		if entry, ok := expected[rel]; ok {
			if entry.SHA256 != "" && !strings.EqualFold(sum, entry.SHA256) {
				return fmt.Errorf("%w: file %q", ErrChecksum, rel)
			}
			if entry.Size > 0 && size != entry.Size {
				return fmt.Errorf("%w: file %q size", ErrChecksum, rel)
			}
		}
		seen[rel] = true
	}
	for rel := range expected {
		if !seen[rel] {
			return fmt.Errorf("%w: manifest file %q is missing", ErrArchiveInvalid, rel)
		}
	}
	return nil
}

func safeJoin(root, rel string) string {
	dest := filepath.Join(root, filepath.FromSlash(rel))
	relCheck, err := filepath.Rel(root, dest)
	if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(os.PathSeparator)) {
		return filepath.Join(root, "__invalid__")
	}
	return dest
}

// swapStorage moves the current storage directory aside and renames the
// extracted tree into place, rolling back on failure.
func (s *Service) swapStorage(source string) (string, error) {
	oldPath := s.storageDir + ".restore-old-" + s.now().UTC().Format(backupTimeLayout)
	if _, err := os.Stat(oldPath); err == nil {
		oldPath += "-" + fmt.Sprintf("%d", time.Now().UnixNano())
	}
	if _, err := os.Stat(s.storageDir); err == nil {
		if err := os.Rename(s.storageDir, oldPath); err != nil {
			return "", fmt.Errorf("move current storage aside: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("stat storage dir: %w", err)
	} else {
		oldPath = ""
	}
	if err := os.Rename(source, s.storageDir); err != nil {
		if oldPath != "" {
			_ = os.Rename(oldPath, s.storageDir)
		}
		return "", fmt.Errorf("activate restored storage: %w", err)
	}
	return oldPath, nil
}

func (s *Service) scheduleRestart() bool {
	s.restarterMu.RLock()
	fn := s.restarter
	s.restarterMu.RUnlock()
	if fn == nil {
		return false
	}
	time.AfterFunc(1200*time.Millisecond, func() {
		defer func() {
			if r := recover(); r != nil {
				s.logger.Error("restart hook panicked", "panic", r)
			}
		}()
		fn()
	})
	return true
}

// --- zip helpers ------------------------------------------------------------

func readZipFile(file *zip.File, limit int64) ([]byte, error) {
	rc, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(io.LimitReader(rc, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("entry is too large")
	}
	return data, nil
}

func hashZipFile(file *zip.File) (string, int64, error) {
	rc, err := file.Open()
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = rc.Close() }()
	h := sha256.New()
	n, err := io.Copy(h, rc)
	if err != nil {
		return "", n, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func extractZipFile(file *zip.File, dest string) (string, int64, error) {
	rc, err := file.Open()
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = rc.Close() }()
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return "", 0, err
	}
	h := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(out, h), rc)
	closeErr := out.Close()
	if copyErr != nil {
		return "", n, copyErr
	}
	if closeErr != nil {
		return "", n, closeErr
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func decodeManifest(data []byte, m *manifest) error {
	return json.Unmarshal(data, m)
}
