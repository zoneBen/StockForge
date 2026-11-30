import { describe, expect, it } from 'vitest';
import {
  BACKUP_AUTO_SAVE_KEY,
  BACKUP_DIR_KEY,
  BACKUP_SAVED_KEY,
  DEFAULT_BACKUP_DIR,
  backupDownloadPath,
  backupKindFromName,
  backupKindLabel,
  base64ToBlob,
  describeNextBackupRun,
  findNewArchives,
  isBackupName,
  mergeSavedBackup,
  parseSavedBackups,
  savedArchiveKey,
  validateBackupPolicy,
} from '../src/api/backups';
import type {
  BackupArchive,
  BackupPolicyFields,
  BackupSchedule,
  LatestBackups,
} from '../src/api/backups';

function archive(name: string, kind: BackupArchive['kind']): BackupArchive {
  return {
    name,
    kind,
    size_bytes: 1024,
    created_at: '2026-01-10T12:00:00Z',
  };
}

const validPolicy: BackupPolicyFields = {
  enabled: true,
  schedule: 'DAILY',
  interval_hours: 24,
  at_time: '02:00',
  weekday: 1,
  retention_days: 30,
};

describe('backup helpers', () => {
  it('accepts only generated archive names', () => {
    expect(isBackupName('stockforge-db-20260110-120000.zip')).toBe(true);
    expect(isBackupName('stockforge-files-20260110-120000.zip')).toBe(true);
    expect(isBackupName('stockforge-backup-20260110-120000.zip')).toBe(true);
    expect(isBackupName('  stockforge-db-20260110-120000.zip  ')).toBe(true);
    expect(isBackupName('stockforge-backup-2026-01-10.zip')).toBe(false);
    expect(isBackupName('notes.txt')).toBe(false);
    expect(isBackupName('../stockforge-backup-20260110-120000.zip')).toBe(false);
    expect(isBackupName('stockforge-backup-20260110-120000.zip.exe')).toBe(false);
    expect(isBackupName('stockforge-other-20260110-120000.zip')).toBe(false);
    expect(isBackupName('stockforge-db-2026011-0120000.zip')).toBe(false);
  });

  it('infers and labels archive kinds', () => {
    expect(backupKindFromName('stockforge-db-20260110-120000.zip')).toBe('DB');
    expect(backupKindFromName('stockforge-files-20260110-120000.zip')).toBe('FILES');
    expect(backupKindFromName('stockforge-backup-20260110-120000.zip')).toBe('BOTH');
    expect(backupKindFromName('notes.txt')).toBeNull();
    expect(backupKindLabel('DB')).toBe('数据库');
    expect(backupKindLabel('FILES')).toBe('文件');
    expect(backupKindLabel('BOTH')).toBe('历史整包');
  });

  it('builds an encoded download path and rejects traversal', () => {
    expect(backupDownloadPath('stockforge-backup-20260110-120000.zip')).toBe(
      '/api/v1/system/backups/stockforge-backup-20260110-120000.zip/download',
    );
    expect(backupDownloadPath('stockforge-db-20260110-120000.zip')).toBe(
      '/api/v1/system/backups/stockforge-db-20260110-120000.zip/download',
    );
    expect(() => backupDownloadPath('../config.yaml')).toThrow('备份文件名无效');
    expect(() => backupDownloadPath('notes.txt')).toThrow('备份文件名无效');
  });

  it('decodes base64 into a zip blob', async () => {
    const blob = base64ToBlob('UEsDBAoAAAAA', 'application/zip');
    expect(blob.type).toBe('application/zip');
    const bytes = new Uint8Array(await blob.arrayBuffer());
    expect(Array.from(bytes)).toEqual([80, 75, 3, 4, 10, 0, 0, 0, 0]);
  });

  it('exposes the documented localStorage keys', () => {
    expect(BACKUP_AUTO_SAVE_KEY).toBe('stockforge.backup.autoSave');
    expect(BACKUP_DIR_KEY).toBe('stockforge.backup.dir');
    expect(BACKUP_SAVED_KEY).toBe('stockforge.backup.saved');
    expect(DEFAULT_BACKUP_DIR).toBe('Downloads/StockForge Backups');
  });
});

describe('auto-save comparison', () => {
  it('parses the persisted saved array defensively', () => {
    expect(parseSavedBackups(null)).toEqual([]);
    expect(parseSavedBackups('not json')).toEqual([]);
    expect(parseSavedBackups('{"a":1}')).toEqual([]);
    expect(
      parseSavedBackups(
        JSON.stringify(['DB:stockforge-db-20260110-120000.zip', 'bad', 3, 'DB:stockforge-db-20260110-120000.zip']),
      ),
    ).toEqual(['DB:stockforge-db-20260110-120000.zip']);
  });

  it('records a saved archive exactly once per kind', () => {
    const key = savedArchiveKey('DB', 'stockforge-db-20260110-120000.zip');
    expect(key).toBe('DB:stockforge-db-20260110-120000.zip');
    const once = mergeSavedBackup([], 'DB', 'stockforge-db-20260110-120000.zip');
    expect(once).toEqual([key]);
    expect(mergeSavedBackup(once, 'DB', 'stockforge-db-20260110-120000.zip')).toEqual(once);
  });

  it('returns only new DB/FILES archives', () => {
    const latest: LatestBackups = {
      db: archive('stockforge-db-20260110-120000.zip', 'DB'),
      files: archive('stockforge-files-20260110-120000.zip', 'FILES'),
    };
    expect(findNewArchives(latest, [])).toHaveLength(2);
    expect(
      findNewArchives(latest, ['DB:stockforge-db-20260110-120000.zip']),
    ).toEqual([latest.files]);
    expect(
      findNewArchives(latest, [
        'DB:stockforge-db-20260110-120000.zip',
        'FILES:stockforge-files-20260110-120000.zip',
      ]),
    ).toEqual([]);
  });

  it('de-duplicates a legacy combined archive and ignores bad names', () => {
    const legacy = archive('stockforge-backup-20260101-000000.zip', 'BOTH');
    const latest: LatestBackups = { db: legacy, files: legacy };
    expect(findNewArchives(latest, [])).toEqual([legacy]);
    expect(
      findNewArchives(
        {
          db: archive('../escape.zip', 'DB'),
          files: archive('stockforge-files-20260110-120000.zip', 'FILES'),
        },
        [],
      ),
    ).toHaveLength(1);
  });
});

describe('policy validation helpers', () => {
  it('accepts a complete valid policy', () => {
    expect(validateBackupPolicy(validPolicy)).toEqual([]);
  });

  it('reports each invalid field with a Chinese message', () => {
    const invalid: BackupPolicyFields = {
      enabled: true,
      schedule: 'MONTHLY' as unknown as BackupSchedule,
      interval_hours: 8761,
      at_time: '25:00',
      weekday: 7,
      retention_days: 0,
    };
    const errors = validateBackupPolicy(invalid);
    expect(errors).toHaveLength(5);
    expect(errors.join('|')).toContain('HOURLY');
    expect(errors.join('|')).toContain('间隔小时');
    expect(errors.join('|')).toContain('HH:MM');
    expect(errors.join('|')).toContain('星期');
    expect(errors.join('|')).toContain('保留天数');
  });

  it('rejects non-integer numeric fields', () => {
    expect(
      validateBackupPolicy({ ...validPolicy, interval_hours: 1.5, retention_days: 30.5 }),
    ).toHaveLength(2);
  });

  it('describes the next run schedule', () => {
    expect(describeNextBackupRun({ ...validPolicy, enabled: false })).toContain('已停用');
    expect(
      describeNextBackupRun({
        enabled: true,
        schedule: 'HOURLY',
        interval_hours: 2,
        at_time: '02:00',
        weekday: 1,
      }),
    ).toContain('每 2 小时');
    expect(describeNextBackupRun(validPolicy)).toContain('每天 02:00');
    expect(
      describeNextBackupRun({ ...validPolicy, schedule: 'WEEKLY', weekday: 6 }),
    ).toContain('每周六');
  });
});
