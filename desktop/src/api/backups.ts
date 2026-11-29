import { invoke } from '@tauri-apps/api/core';
import { refresh, requestData, toApiError } from './client';
import type { ApiError } from './client';
import {
  TransportError,
  getAccessToken,
  getServerUrl,
  isTauriRuntime,
} from './transport';

/**
 * Server-side database and uploaded-document backups.
 *
 * Listing and manual runs use the normal JSON transport. Downloads cannot use
 * the shared JSON envelope: the browser fetches the zip with the bearer header,
 * while the Tauri shell proxies the bytes through Rust because the access token
 * never enters the WebView.
 */

const API_PREFIX = '/api/v1';
const BACKUP_PATH = `${API_PREFIX}/system/backups`;
const BACKUP_NAME_PATTERN = /^stockforge-backup-\d{8}-\d{6}\.zip$/;

export interface BackupInfo {
  name: string;
  size_bytes: number;
  created_at: string;
}

/** True only for names the server generates; also blocks path traversal. */
export function isBackupName(name: string): boolean {
  return BACKUP_NAME_PATTERN.test(name.trim());
}

/** Builds the relative download path, rejecting anything but a backup name. */
export function backupDownloadPath(name: string): string {
  const trimmed = name.trim();
  if (!isBackupName(trimmed)) {
    throw new Error('备份文件名无效');
  }
  return `${BACKUP_PATH}/${encodeURIComponent(trimmed)}/download`;
}

export async function listBackups(): Promise<BackupInfo[]> {
  return requestData<BackupInfo[]>({
    method: 'GET',
    path: BACKUP_PATH,
  });
}

export async function runBackupNow(): Promise<BackupInfo> {
  return requestData<BackupInfo>({
    method: 'POST',
    path: `${BACKUP_PATH}/run-now`,
  });
}

/**
 * Downloads one archive to the user's machine. The archive includes both the
 * database dump and the uploaded files snapshot.
 */
export async function downloadBackup(name: string): Promise<void> {
  const safeName = name.trim();
  const path = backupDownloadPath(safeName);

  if (isTauriRuntime()) {
    let base64: string;
    try {
      base64 = await invoke<string>('api_download', { path });
    } catch (error: unknown) {
      throw toApiError(error);
    }
    downloadBlob(base64ToBlob(base64, 'application/zip'), safeName);
    return;
  }

  const serverUrl = getServerUrl().replace(/\/+$/, '');
  if (!serverUrl) {
    throw new Error('尚未配置服务器地址');
  }
  const url = `${serverUrl}${path}`;
  let response = await fetch(url, {
    method: 'GET',
    headers: authHeaders(),
  });
  if (response.status === 401) {
    await refresh();
    response = await fetch(url, {
      method: 'GET',
      headers: authHeaders(),
    });
  }
  if (!response.ok) {
    throw await responseError(response);
  }
  downloadBlob(await response.blob(), safeName);
}

function authHeaders(): Record<string, string> {
  const token = getAccessToken();
  return token ? { Authorization: `Bearer ${token}` } : {};
}

async function responseError(response: Response): Promise<ApiError> {
  let payload: unknown = null;
  try {
    payload = await response.json();
  } catch {
    payload = null;
  }
  return toApiError(
    new TransportError(`服务器返回 HTTP ${response.status}`, response.status, payload),
  );
}

/** Decodes Rust/JSON base64 into a browser Blob without logging the payload. */
export function base64ToBlob(base64: string, type: string): Blob {
  const compact = base64.replace(/\s+/g, '');
  const binary = atob(compact);
  const bytes = new Uint8Array(binary.length);
  for (let index = 0; index < binary.length; index += 1) {
    bytes[index] = binary.charCodeAt(index);
  }
  return new Blob([bytes], { type });
}

function downloadBlob(blob: Blob, fileName: string): void {
  if (typeof document === 'undefined') {
    return;
  }
  const objectUrl = URL.createObjectURL(blob);
  const anchor = document.createElement('a');
  anchor.href = objectUrl;
  anchor.download = fileName;
  anchor.rel = 'noopener';
  document.body.appendChild(anchor);
  anchor.click();
  anchor.remove();
  setTimeout(() => URL.revokeObjectURL(objectUrl), 30_000);
}
