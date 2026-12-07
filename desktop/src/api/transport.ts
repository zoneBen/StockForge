import { invoke } from '@tauri-apps/api/core';
import type {
  AuthStatus,
  Envelope,
  LoginResult,
  RefreshResult,
  SystemInfo,
} from './types';

/**
 * The only module that knows how bytes leave the client.
 *
 * Tauri: everything goes through Rust `api_request` / `auth_*` commands so the
 * refresh token never enters the WebView.
 * Browser: a development-only fallback uses `fetch` against the configured
 * base URL. It lets the Vue build be exercised without Rust installed. The
 * browser refresh token lives in module memory only (never localStorage).
 */

export type HttpMethod = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE';

export interface TransportRequest {
  method: HttpMethod;
  path: string;
  body?: unknown;
  query?: Record<string, string>;
  idempotencyKey?: string;
}

export class TransportError extends Error {
  readonly status: number;
  readonly payload: unknown;

  constructor(message: string, status: number, payload?: unknown) {
    super(message);
    this.name = 'TransportError';
    this.status = status;
    this.payload = payload;
  }
}

const FALLBACK_SERVER_URL = 'http://127.0.0.1:8080';

let accessToken: string | null = null;
let browserRefreshToken: string | null = null;
let serverUrl = normalizeServerUrl(
  import.meta.env.VITE_API_BASE_URL ?? FALLBACK_SERVER_URL,
);

export function isTauriRuntime(): boolean {
  return (
    typeof window !== 'undefined' &&
    ('__TAURI_INTERNALS__' in window || '__TAURI__' in window)
  );
}

const BROWSER_CLIENT_ID_KEY = 'sf.client_id';

/**
 * Browser-only installation id. The Tauri build uses the Rust-side client id;
 * this fallback exists so the Vue dev build can exercise the same server
 * registration flow. It is not a secret.
 */
export function getBrowserClientId(): string {
  if (typeof window === 'undefined') {
    return 'browser-fallback';
  }
  try {
    const existing = window.localStorage.getItem(BROWSER_CLIENT_ID_KEY);
    if (existing && /^[A-Za-z0-9._:-]{4,128}$/.test(existing)) {
      return existing;
    }
  } catch {
    // localStorage can be unavailable in private modes; use an in-memory id.
  }
  const random =
    typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function'
      ? crypto.randomUUID().replace(/-/g, '')
      : `${Date.now()}${Math.random().toString(16).slice(2)}`;
  try {
    window.localStorage.setItem(BROWSER_CLIENT_ID_KEY, random);
  } catch {
    // ignore
  }
  return random;
}

export function normalizeServerUrl(raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed) {
    return '';
  }
  const withScheme = /^https?:\/\//i.test(trimmed) ? trimmed : `http://${trimmed}`;
  const withoutTrailingSlash = withScheme.replace(/\/+$/, '');
  return withoutTrailingSlash.replace(/\/api\/v1$/i, '');
}

export function setServerUrl(raw: string): string {
  serverUrl = normalizeServerUrl(raw);
  return serverUrl;
}

export function getServerUrl(): string {
  return serverUrl;
}

export function setAccessToken(token: string | null): void {
  accessToken = token;
}

export function getAccessToken(): string | null {
  return accessToken;
}

/** Browser fallback only. Never called when running inside Tauri. */
export function setBrowserRefreshToken(token: string | null): void {
  browserRefreshToken = token;
}

export function getBrowserRefreshToken(): string | null {
  return browserRefreshToken;
}

export function clearTokens(): void {
  accessToken = null;
  browserRefreshToken = null;
}

export function invokeApiRequest<T>(request: TransportRequest): Promise<Envelope<T>> {
  return invoke<Envelope<T>>('api_request', {
    method: request.method,
    path: request.path,
    body: request.body ?? null,
    query: request.query ?? null,
    idempotencyKey: request.idempotencyKey ?? null,
  });
}

export function invokeAuthLogin(
  baseUrl: string,
  username: string,
  password: string,
): Promise<LoginResult> {
  return invoke<LoginResult>('auth_login', {
    serverUrl: baseUrl,
    username,
    password,
  });
}

export function invokeAuthLogout(): Promise<void> {
  return invoke<void>('auth_logout');
}

export function invokeAuthStatus(baseUrl: string): Promise<AuthStatus> {
  return invoke<AuthStatus>('auth_status', { serverUrl: baseUrl });
}

export function invokeAuthRefresh(): Promise<RefreshResult> {
  return invoke<RefreshResult>('auth_refresh');
}

export function invokeSystemInfo(): Promise<SystemInfo> {
  return invoke<SystemInfo>('system_info');
}

export function sendRequest<T>(request: TransportRequest): Promise<Envelope<T>> {
  return isTauriRuntime()
    ? invokeApiRequest<T>(request)
    : browserRequest<T>(request);
}

async function browserRequest<T>(
  request: TransportRequest,
): Promise<Envelope<T>> {
  if (!serverUrl) {
    throw new TransportError('尚未配置服务器地址', 0);
  }

  const url = buildUrl(serverUrl, request.path, request.query);
  const headers: Record<string, string> = {
    Accept: 'application/json',
    'X-Client': 'stockforge-web',
    'X-Client-ID': getBrowserClientId(),
    'X-Client-Type': 'desktop',
    'X-Client-Name': 'StockForge Web',
    'X-Client-Version':
      (import.meta.env.VITE_APP_VERSION as string | undefined) ?? 'web',
    'X-Client-OS':
      typeof navigator === 'undefined' ? 'web' : navigator.platform || 'web',
  };
  if (accessToken) {
    headers.Authorization = `Bearer ${accessToken}`;
  }
  if (request.body !== undefined) {
    headers['Content-Type'] = 'application/json';
  }
  if (request.idempotencyKey) {
    headers['Idempotency-Key'] = request.idempotencyKey;
  }

  let response: Response;
  try {
    response = await fetch(url, {
      method: request.method,
      headers,
      body: request.body === undefined ? undefined : JSON.stringify(request.body),
    });
  } catch (error: unknown) {
    const detail = error instanceof Error ? `：${error.message}` : '';
    throw new TransportError(`无法连接服务器${detail}`, 0);
  }

  const text = await response.text();
  let payload: unknown = null;
  if (text) {
    try {
      payload = JSON.parse(text) as unknown;
    } catch {
      payload = null;
    }
  }

  if (!response.ok) {
    throw new TransportError(
      `服务器返回 HTTP ${response.status}`,
      response.status,
      payload,
    );
  }

  if (payload === null) {
    return { data: undefined as T };
  }
  return payload as Envelope<T>;
}

function buildUrl(
  baseUrl: string,
  path: string,
  query?: Record<string, string>,
): string {
  if (!path.startsWith('/') || path.startsWith('//') || path.includes('://')) {
    throw new TransportError('非法 API 路径', 0);
  }
  let url: URL;
  try {
    url = new URL(`${baseUrl}${path}`);
  } catch {
    throw new TransportError('服务器地址格式不正确', 0);
  }
  if (query) {
    for (const [key, value] of Object.entries(query)) {
      if (value !== '') {
        url.searchParams.set(key, value);
      }
    }
  }
  return url.toString();
}
