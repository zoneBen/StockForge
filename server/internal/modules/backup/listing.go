package backup

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// --- listing and retention --------------------------------------------------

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
		kind, created, ok := parseArchiveName(entry.Name())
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
			Kind:      string(kind),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt > out[j].CreatedAt
	})
	return out, nil
}

// LatestArchives returns the newest COMPLETE archive per kind from the store,
// falling back to a disk scan when persistence is not wired.
func (s *Service) LatestArchives(ctx context.Context, tenantID int64) (*LatestArchives, error) {
	out := &LatestArchives{}
	if s.store != nil {
		dbArchive, err := s.store.LatestCompleteArchive(ctx, tenantID, KindDB)
		if err != nil {
			return nil, err
		}
		filesArchive, err := s.store.LatestCompleteArchive(ctx, tenantID, KindFiles)
		if err != nil {
			return nil, err
		}
		if dbArchive != nil {
			dto := archiveDTO(*dbArchive)
			out.DB = &dto
		}
		if filesArchive != nil {
			dto := archiveDTO(*filesArchive)
			out.Files = &dto
		}
		if out.DB != nil || out.Files != nil {
			return out, nil
		}
	}
	list, err := s.List()
	if err != nil {
		return nil, err
	}
	for i := range list {
		info := &list[i]
		dto := ArchiveDTO{
			Name:      info.Name,
			Kind:      info.Kind,
			SizeBytes: info.SizeBytes,
			CreatedAt: info.CreatedAt,
			Status:    "COMPLETE",
		}
		switch Kind(info.Kind) {
		case KindDB:
			if out.DB == nil {
				out.DB = &dto
			}
		case KindFiles:
			if out.Files == nil {
				out.Files = &dto
			}
		case KindBoth:
			// A legacy combined archive is the best available copy of both
			// parts until a dedicated archive is created.
			if out.DB == nil {
				dbCopy := dto
				out.DB = &dbCopy
			}
			if out.Files == nil {
				filesCopy := dto
				out.Files = &filesCopy
			}
		}
	}
	return out, nil
}

// Open resolves a backup file name to an absolute path, rejecting traversal
// and any name that is not a generated archive name.
func (s *Service) Open(name string) (string, error) {
	raw := strings.TrimSpace(name)
	if raw == "" || filepath.Base(raw) != raw {
		return "", ErrInvalidName
	}
	if _, _, ok := parseArchiveName(raw); !ok {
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

// prune deletes legacy archives older than the retention window. It preserves
// the original Run behaviour. Files that do not match the legacy name pattern
// are never touched.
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

// pruneArchives applies per-kind retention using last_verified_at (promoted
// unchanged file archives) as the freshness baseline and always keeps the
// newest archive of the kind.
func (s *Service) pruneArchives(ctx context.Context, tenantID int64, kind Kind) {
	if s.store == nil {
		s.pruneLegacyArchives(s.now().UTC(), s.retention)
		return
	}
	retention := s.retention
	if p, err := s.store.GetPolicy(ctx, tenantID, kind); err == nil && p != nil && p.RetentionDays > 0 {
		retention = time.Duration(p.RetentionDays) * 24 * time.Hour
	}
	if retention <= 0 {
		return
	}
	archives, err := s.store.ListArchives(ctx, tenantID, kind)
	if err != nil {
		s.logger.Warn("backup retention list failed", "kind", kind, "error", err)
		return
	}
	now := s.now().UTC()
	cutoff := now.Add(-retention)
	for i := 1; i < len(archives); i++ {
		archive := archives[i]
		baseline := archive.CreatedAt
		if archive.LastVerifiedAt != nil && archive.LastVerifiedAt.After(baseline) {
			baseline = *archive.LastVerifiedAt
		}
		if !baseline.Before(cutoff) {
			continue
		}
		if err := s.removeArchiveFile(archive.Name); err != nil {
			s.logger.Warn("backup retention delete failed", "name", archive.Name, "error", err)
			continue
		}
		if err := s.store.DeleteArchive(ctx, archive.ID); err != nil {
			s.logger.Warn("backup retention row delete failed", "name", archive.Name, "error", err)
		}
	}
	s.pruneLegacyWithPolicy(ctx, tenantID)
}

// pruneLegacyWithPolicy removes legacy combined archives using the DB (or
// FILES as fallback) policy retention.
func (s *Service) pruneLegacyWithPolicy(ctx context.Context, tenantID int64) {
	retention := s.retention
	if p, err := s.store.GetPolicy(ctx, tenantID, KindDB); err == nil && p != nil && p.RetentionDays > 0 {
		retention = time.Duration(p.RetentionDays) * 24 * time.Hour
	}
	s.pruneLegacyArchives(s.now().UTC(), retention)
}

func (s *Service) pruneLegacyArchives(now time.Time, retention time.Duration) {
	if retention <= 0 {
		return
	}
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return
	}
	type legacy struct {
		name    string
		created time.Time
	}
	var items []legacy
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), backupNamePrefix) {
			continue
		}
		kind, created, ok := parseArchiveName(entry.Name())
		if !ok || kind != KindBoth {
			continue
		}
		items = append(items, legacy{name: entry.Name(), created: created})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].created.After(items[j].created) })
	cutoff := now.Add(-retention)
	for i := 1; i < len(items); i++ {
		if !items[i].created.Before(cutoff) {
			continue
		}
		if err := s.removeArchiveFile(items[i].name); err != nil {
			s.logger.Warn("legacy backup retention delete failed", "name", items[i].name, "error", err)
		}
	}
}

func (s *Service) archiveFileExists(name string) bool {
	if _, _, ok := parseArchiveName(name); !ok {
		return false
	}
	info, err := os.Stat(filepath.Join(s.dir, name))
	return err == nil && info.Mode().IsRegular()
}

func (s *Service) removeArchiveFile(name string) error {
	if filepath.Base(name) != name {
		return ErrInvalidName
	}
	if _, _, ok := parseArchiveName(name); !ok {
		return ErrInvalidName
	}
	path := filepath.Join(s.dir, name)
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func parseArchiveName(name string) (Kind, time.Time, bool) {
	match := backupNamePattern.FindStringSubmatch(name)
	if match == nil {
		return "", time.Time{}, false
	}
	parsed, err := time.Parse(backupTimeLayout, match[2])
	if err != nil {
		return "", time.Time{}, false
	}
	var kind Kind
	switch match[1] {
	case "db":
		kind = KindDB
	case "files":
		kind = KindFiles
	default:
		kind = KindBoth
	}
	return kind, parsed.UTC(), true
}

func parseBackupTime(name string) (time.Time, bool) {
	_, parsed, ok := parseArchiveName(name)
	return parsed, ok
}
