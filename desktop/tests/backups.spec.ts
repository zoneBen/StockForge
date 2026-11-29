import { describe, expect, it } from 'vitest';
import {
  backupDownloadPath,
  base64ToBlob,
  isBackupName,
} from '../src/api/backups';

describe('backup helpers', () => {
  it('accepts only generated archive names', () => {
    expect(isBackupName('stockforge-backup-20260110-120000.zip')).toBe(true);
    expect(isBackupName('  stockforge-backup-20260110-120000.zip  ')).toBe(true);
    expect(isBackupName('stockforge-backup-2026-01-10.zip')).toBe(false);
    expect(isBackupName('notes.txt')).toBe(false);
    expect(isBackupName('../stockforge-backup-20260110-120000.zip')).toBe(false);
    expect(isBackupName('stockforge-backup-20260110-120000.zip.exe')).toBe(false);
  });

  it('builds an encoded download path and rejects traversal', () => {
    expect(backupDownloadPath('stockforge-backup-20260110-120000.zip')).toBe(
      '/api/v1/system/backups/stockforge-backup-20260110-120000.zip/download',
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
});
