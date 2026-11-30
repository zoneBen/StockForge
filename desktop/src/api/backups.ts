import { invoke } from '@tauri-apps/api/core';
import { refresh, requestData, toApiError, unwrapEnvelope } from './client';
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
 * while the Tauri shell either proxies the bytes through Rust (`api_download`)
 * or streams them straight to a local file (`save_backup_to_file`).
 */

const API_PREFIX = '/api/v1';
const BACKUP_PATH = `${API_PREFIX}/system/backups`;
const RESTORE_UPLOAD_PATH = `${BACKUP_PATH}/restore-upload`;
const BACKUP_NAME_PATTERN = /^stockforge-(db|files|backup)-\d{8}-\d{6}\.zip$/;
const SAVED_KEY_PATTERN =
  /^(DB|FILES|BOTH):stockforge-(db|files|backup)-\d{8}-\d{6}\.zip$/;

/** localStorage keys shared with BackupPanel.vue. */
export const BACKUP_AUTO_SAVE_KEY = 'stockforge.backup.autoSave';
export const BACKUP_DIR_KEY = 'stockforge.backup.dir';
export const BACKUP_SAVED_KEY = 'stockforge.backup.saved';
/** Default target shown in the panel; Rust resolves relative paths under home. */
export const DEFAULT_BACKUP_DIR = 'Downloads/StockForge Backups';

export type BackupKind = 'DB' | 'FILES' | 'BOTH';
export type BackupSchedule = 'HOURLY' | 'DAILY' | 'WEEKLY';
export type BackupRunStatus = 'RUNNING' | 'SUCCESS' | 'FAILED' | 'SKIPPED';
export type BackupTrigger = 'MANUAL' | 'SCHEDULE' | 'RESTORE';
export type BackupPolicyKind = 'DB' | 'FILES';

export interface BackupInfo {
  name: string;
  size_bytes: number;
  created_at: string;
  kind?: BackupKind;
}

export interface BackupArchive {
  id?: string;
  name: string;
  kind: BackupKind;
  size_bytes: number;
  file_count?: number;
  database_bytes?: number;
  fingerprint?: string;
  created_at: string;
  last_verified_at?: string | null;
  status?: string;
}

export interface LatestBackups {
  db: BackupArchive | null;
  files: BackupArchive | null;
}

export interface BackupStatus {
  maintenance: boolean;
  running: boolean;
}

export interface BackupPolicyFields {
  enabled: boolean;
  schedule: BackupSchedule;
  interval_hours: number;
  at_time: string;
  weekday: number;
  retention_days: number;
}

export interface BackupPolicy extends BackupPolicyFields {
  kind: BackupPolicyKind;
  updated_at?: string;
}

export interface BackupPolicyDraft extends BackupPolicyFields {
  kind: BackupPolicyKind;
  updated_at?: string;
}

/** Partial policy body accepted by PUT /system/backups/policies. */
export interface BackupPolicyInput {
  enabled?: boolean;
  schedule?: BackupSchedule;
  interval_hours?: number;
  at_time?: string;
  weekday?: number;
  retention_days?: number;
}

export interface BackupPoliciesUpdate {
  db?: BackupPolicyInput;
  files?: BackupPolicyInput;
}

export interface BackupRun {
  id: string;
  kind: BackupKind;
  trigger: BackupTrigger;
  status: BackupRunStatus;
  started_at: string;
  finished_at?: string;
  archive_name?: string;
  message?: string;
  error_message?: string;
  skipped_reason?: string;
}

export interface BackupRunBatch {
  runs: BackupRun[];
}

/** Legacy POST /run-now response; the panel uses the async /run endpoint. */
export interface BackupRunNowResult {
  name: string;
  size_bytes: number;
  created_at: string;
  runs: BackupRun[];
}

export interface RestoreResult {
  archive_name: string;
  restored: string[];
  safety_archives?: string[];
  restart_required: boolean;
  message?: string;
}

export const DEFAULT_BACKUP_POLICIES: Record<BackupPolicyKind, BackupPolicyDraft> = {
  DB: {
    kind: 'DB',
    enabled: true,
    schedule: 'DAILY',
    interval_hours: 24,
    at_time: '02:00',
    weekday: 1,
    retention_days: 30,
  },
  FILES: {
    kind: 'FILES',
    enabled: true,
    schedule: 'DAILY',
    interval_hours: 24,
    at_time: '03:00',
    weekday: 1,
    retention_days: 30,
  },
};

const KIND_LABELS: Record<BackupKind, string> = {
  DB: '数据库',
  FILES: '文件',
  BOTH: '历史整包',
};

const SCHEDULE_LABELS: Record<BackupSchedule, string> = {
  HOURLY: '每小时',
  DAILY: '每天',
  WEEKLY: '每周',
};

const WEEKDAY_LABELS = ['周日', '周一', '周二', '周三', '周四', '周五', '周六'];

/** True only for names the server generates; also blocks path traversal. */
export function isBackupName(name: string): boolean {
  return BACKUP_NAME_PATTERN.test(name.trim());
}

/** Infers the archive kind from a generated name. */
export function backupKindFromName(name: string): BackupKind | null {
  const match = BACKUP_NAME_PATTERN.exec(name.trim());
  if (!match) {
    return null;
  }
  if (match[1] === 'db') {
    return 'DB';
  }
  if (match[1] === 'files') {
    return 'FILES';
  }
  return 'BOTH';
}

export function backupKindLabel(kind: BackupKind | string): string {
  return KIND_LABELS[normalizeKind(kind)] ?? '历史整包';
}

export function backupScheduleLabel(schedule: BackupSchedule | string): string {
  return SCHEDULE_LABELS[schedule as BackupSchedule] ?? String(schedule);
}

export function weekdayLabel(weekday: number): string {
  const index = Number.isInteger(weekday) ? weekday : 0;
  return WEEKDAY_LABELS[Math.min(Math.max(index, 0), 6)];
}

/** Namespaced storage key so DB and FILES archives with equal stamps differ. */
export function savedArchiveKey(kind: BackupKind | string, name: string): string {
  return `${normalizeKind(kind)}:${name.trim()}`;
}

/** Parses the persisted auto-save array defensively. */
export function parseSavedBackups(raw: string | null | undefined): string[] {
  if (!raw) {
    return [];
  }
  try {
    const parsed: unknown = JSON.parse(raw);
    if (!Array.isArray(parsed)) {
      return [];
    }
    const keys = parsed
      .filter((entry): entry is string => typeof entry === 'string')
      .map((entry) => entry.trim())
      .filter((entry) => SAVED_KEY_PATTERN.test(entry));
    return Array.from(new Set(keys));
  } catch {
    return [];
  }
}

/** Returns a new saved list with the archive recorded exactly once. */
export function mergeSavedBackup(
  saved: readonly string[],
  kind: BackupKind | string,
  name: string,
): string[] {
  const key = savedArchiveKey(kind, name);
  return saved.includes(key) ? [...saved] : [...saved, key];
}

/**
 * Auto-pull candidates: newest DB/FILES archives that were never saved to this
 * PC. A legacy combined archive appears in both `latest.db` and `latest.files`,
 * so candidates are de-duplicated by name.
 */
export function findNewArchives(
  latest: LatestBackups | null | undefined,
  saved: readonly string[],
): BackupArchive[] {
  if (!latest) {
    return [];
  }
  const seen = new Set<string>();
  const output: BackupArchive[] = [];
  for (const archive of [latest.db, latest.files]) {
    if (!archive || !isBackupName(archive.name)) {
      continue;
    }
    const name = archive.name.trim();
    if (seen.has(name)) {
      continue;
    }
    seen.add(name);
    const kind = normalizeKind(archive.kind ?? backupKindFromName(name));
    if (saved.includes(savedArchiveKey(kind, name))) {
      continue;
    }
    output.push({ ...archive, name, kind });
  }
  return output;
}

/** Client-side mirror of the server's ValidatePolicy. */
export function validateBackupPolicy(policy: BackupPolicyFields): string[] {
  const errors: string[] = [];
  if (!['HOURLY', 'DAILY', 'WEEKLY'].includes(policy.schedule)) {
    errors.push('备份周期必须为 HOURLY、DAILY 或 WEEKLY');
  }
  if (!isIntegerInRange(policy.interval_hours, 1, 8760)) {
    errors.push('间隔小时必须在 1 到 8760 之间');
  }
  if (!isValidAtTime(policy.at_time)) {
    errors.push('执行时间必须为 HH:MM');
  }
  if (!isIntegerInRange(policy.weekday, 0, 6)) {
    errors.push('星期必须在 0 到 6 之间');
  }
  if (!isIntegerInRange(policy.retention_days, 1, 3650)) {
    errors.push('保留天数必须在 1 到 3650 之间');
  }
  return errors;
}

/** Human-readable schedule hint shown under each policy form. */
export function describeNextBackupRun(
  policy: Pick<
    BackupPolicyFields,
    'enabled' | 'schedule' | 'interval_hours' | 'at_time' | 'weekday'
  >,
): string {
  if (!policy.enabled) {
    return '已停用，不会自动备份';
  }
  switch (policy.schedule) {
    case 'HOURLY':
      return `每 ${Number(policy.interval_hours) || 1} 小时运行一次（服务器本地时间）`;
    case 'DAILY':
      return `每天 ${policy.at_time || '02:00'} 运行（服务器本地时间）`;
    case 'WEEKLY':
      return `每${weekdayLabel(policy.weekday)} ${policy.at_time || '02:00'} 运行（服务器本地时间）`;
    default:
      return '计划未知';
  }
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

export async function getLatestBackups(): Promise<LatestBackups> {
  return requestData<LatestBackups>({
    method: 'GET',
    path: `${BACKUP_PATH}/latest`,
  });
}

export async function getBackupStatus(): Promise<BackupStatus> {
  return requestData<BackupStatus>({
    method: 'GET',
    path: `${BACKUP_PATH}/status`,
  });
}

export async function listBackupPolicies(): Promise<BackupPolicy[]> {
  return requestData<BackupPolicy[]>({
    method: 'GET',
    path: `${BACKUP_PATH}/policies`,
  });
}

export async function updateBackupPolicies(
  update: BackupPoliciesUpdate,
): Promise<BackupPolicy[]> {
  return requestData<BackupPolicy[]>({
    method: 'PUT',
    path: `${BACKUP_PATH}/policies`,
    body: update,
  });
}

export async function listBackupRuns(limit = 50): Promise<BackupRun[]> {
  const safeLimit = Math.min(Math.max(Math.trunc(limit) || 50, 1), 500);
  return requestData<BackupRun[]>({
    method: 'GET',
    path: `${BACKUP_PATH}/runs`,
    query: { limit: String(safeLimit) },
  });
}

/** Starts an async run (HTTP 202) and returns the RUNNING rows. */
export async function startBackupRun(
  kinds: BackupKind = 'BOTH',
): Promise<BackupRun[]> {
  const batch = await requestData<BackupRunBatch>({
    method: 'POST',
    path: `${BACKUP_PATH}/run`,
    body: { kinds },
  });
  return Array.isArray(batch?.runs) ? batch.runs : [];
}

/** Legacy synchronous endpoint kept for callers built before the run engine. */
export async function runBackupNow(
  kinds: BackupKind = 'BOTH',
): Promise<BackupRunNowResult> {
  return requestData<BackupRunNowResult>({
    method: 'POST',
    path: `${BACKUP_PATH}/run-now`,
    body: { kinds },
  });
}

export async function restoreBackup(
  name: string,
  confirm = 'RESTORE',
): Promise<RestoreResult> {
  const safeName = name.trim();
  if (!isBackupName(safeName)) {
    throw new Error('备份文件名无效');
  }
  if (confirm !== 'RESTORE') {
    throw new Error('请输入 RESTORE 以确认还原');
  }
  return requestData<RestoreResult>({
    method: 'POST',
    path: `${BACKUP_PATH}/${encodeURIComponent(safeName)}/restore`,
    body: { confirm },
  });
}

/**
 * Restores an uploaded zip. Tauri decodes the file in the WebView and hands the
 * bytes to Rust so the multipart request keeps working under the app CSP; the
 * browser fallback posts the multipart form directly.
 */
export async function restoreBackupUpload(
  file: File,
  confirm = 'RESTORE',
): Promise<RestoreResult> {
  if (confirm !== 'RESTORE') {
    throw new Error('请输入 RESTORE 以确认还原');
  }

  if (isTauriRuntime()) {
    const fileBase64 = await readFileAsBase64(file);
    try {
      return await invoke<RestoreResult>('restore_backup_upload', {
        fileBase64,
        fileName: file.name,
        confirm,
      });
    } catch (error: unknown) {
      throw toApiError(error);
    }
  }

  const serverUrl = getServerUrl().replace(/\/+$/, '');
  if (!serverUrl) {
    throw new Error('尚未配置服务器地址');
  }
  const url = `${serverUrl}${RESTORE_UPLOAD_PATH}`;
  const body = new FormData();
  body.append('file', file, file.name);
  body.append('confirm', confirm);

  let response = await fetch(url, {
    method: 'POST',
    headers: authHeaders(),
    body,
  });
  if (response.status === 401) {
    await refresh();
    response = await fetch(url, {
      method: 'POST',
      headers: authHeaders(),
      body,
    });
  }
  if (!response.ok) {
    throw await responseError(response);
  }
  return unwrapEnvelope<RestoreResult>(await response.json());
}

/**
 * Downloads one archive to the user's machine. The archive includes the
 * database dump and/or the uploaded files snapshot.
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

/**
 * Streams an archive from the server straight into a local folder through the
 * Tauri `save_backup_to_file` command. Returns the absolute destination path,
 * or `null` in browser mode (the browser download fallback runs instead).
 */
export async function saveBackupToFile(
  name: string,
  directory?: string,
): Promise<string | null> {
  const safeName = name.trim();
  const path = backupDownloadPath(safeName);

  if (!isTauriRuntime()) {
    await downloadBackup(safeName);
    return null;
  }

  const target = directory?.trim();
  try {
    return await invoke<string | null>('save_backup_to_file', {
      path,
      file_name: safeName,
      directory: target ? target : null,
    });
  } catch (error: unknown) {
    throw toApiError(error);
  }
}

function normalizeKind(kind: string | null | undefined): BackupKind {
  const upper = (kind ?? '').trim().toUpperCase();
  if (upper === 'DB' || upper === 'FILES' || upper === 'BOTH') {
    return upper;
  }
  return 'BOTH';
}

function isIntegerInRange(value: number, min: number, max: number): boolean {
  const numeric = Number(value);
  return Number.isInteger(numeric) && numeric >= min && numeric <= max;
}

function isValidAtTime(value: string): boolean {
  const match = /^(\d{2}):(\d{2})$/.exec((value ?? '').trim());
  if (!match) {
    return false;
  }
  const hour = Number(match[1]);
  const minute = Number(match[2]);
  return hour >= 0 && hour <= 23 && minute >= 0 && minute <= 59;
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

function readFileAsBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => {
      const result = typeof reader.result === 'string' ? reader.result : '';
      const comma = result.indexOf(',');
      resolve(comma >= 0 ? result.slice(comma + 1) : '');
    };
    reader.onerror = () => {
      reject(reader.error ?? new Error('读取备份文件失败'));
    };
    reader.readAsDataURL(file);
  });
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
