import { invoke } from '@tauri-apps/api/core';
import { requestData, toApiError, unwrapEnvelope } from './client';
import {
  TransportError,
  getServerUrl,
  isTauriRuntime,
} from './transport';
import type { Envelope } from './types';

/**
 * Product media (images/videos) and attachments.
 *
 * JSON CRUD goes through the shared request helpers. File bytes cannot be sent
 * as JSON, so uploads are handed to the Rust `api_upload_file` command and
 * opened through `open_external_url`, because Tauri's WebView does not reliably
 * follow `window.open` to the configured server.
 */

const API_PREFIX = '/api/v1';

export type ProductMediaType = 'IMAGE' | 'VIDEO';
export type UploadKind = 'image' | 'video' | 'attachment';

/** Server file DTO. `url` is server-relative and signed for 24 hours. */
export interface ProductFile {
  id: string;
  file_name: string;
  content_type: string;
  size_bytes: number;
  sha256: string;
  url: string;
  expires_at: string;
}

export interface ProductMedia {
  id: string;
  product_id: string;
  media_type: ProductMediaType;
  title: string | null;
  sort_order: number;
  is_primary: boolean;
  created_at: string;
  file: ProductFile;
}

/** One proof-of-shipment image or video attached to a sales delivery. */
export interface DocumentMedia {
  id: string;
  document_id: string;
  media_type: ProductMediaType;
  title: string | null;
  sort_order: number;
  created_at: string;
  file: ProductFile;
}

export interface DocumentMediaCreateInput {
  file_id: string;
  media_type: ProductMediaType;
  title?: string;
  sort_order?: number;
}

export interface ProductAttachment {
  id: string;
  product_id: string;
  title: string;
  remark: string | null;
  created_at: string;
  file: ProductFile;
}

export interface ProductMediaCreateInput {
  file_id: string;
  media_type: ProductMediaType;
  title?: string;
  sort_order?: number;
  is_primary?: boolean;
}

export interface ProductMediaUpdateInput {
  title?: string;
  sort_order?: number;
  is_primary?: boolean;
}

export interface ProductAttachmentCreateInput {
  file_id: string;
  title: string;
  remark?: string;
}

export interface ProductAttachmentUpdateInput {
  title: string;
  file_id?: string;
  remark?: string;
}

/** Size ceilings enforced client-side before a file is read into memory. */
export const UPLOAD_LIMITS: Record<UploadKind, number> = {
  image: 15 * 1024 * 1024,
  video: 300 * 1024 * 1024,
  attachment: 50 * 1024 * 1024,
};

function productPath(productId: string, suffix: string): string {
  return `${API_PREFIX}/products/${encodeURIComponent(productId)}${suffix}`;
}

export async function listProductMedia(
  productId: string,
): Promise<ProductMedia[]> {
  return requestData<ProductMedia[]>({
    method: 'GET',
    path: productPath(productId, '/media'),
  });
}

export async function createProductMedia(
  productId: string,
  input: ProductMediaCreateInput,
): Promise<ProductMedia> {
  return requestData<ProductMedia>({
    method: 'POST',
    path: productPath(productId, '/media'),
    body: input,
  });
}

export async function updateProductMedia(
  productId: string,
  mediaId: string,
  input: ProductMediaUpdateInput,
): Promise<ProductMedia> {
  return requestData<ProductMedia>({
    method: 'PUT',
    path: productPath(productId, `/media/${encodeURIComponent(mediaId)}`),
    body: input,
  });
}

export async function deleteProductMedia(
  productId: string,
  mediaId: string,
): Promise<void> {
  await requestData<unknown>({
    method: 'DELETE',
    path: productPath(productId, `/media/${encodeURIComponent(mediaId)}`),
  });
}

function documentPath(documentId: string, suffix: string): string {
  return `${API_PREFIX}/documents/${encodeURIComponent(documentId)}${suffix}`;
}

export async function listDocumentMedia(
  documentId: string,
): Promise<DocumentMedia[]> {
  return requestData<DocumentMedia[]>({
    method: 'GET',
    path: documentPath(documentId, '/media'),
  });
}

export async function createDocumentMedia(
  documentId: string,
  input: DocumentMediaCreateInput,
): Promise<DocumentMedia> {
  return requestData<DocumentMedia>({
    method: 'POST',
    path: documentPath(documentId, '/media'),
    body: input,
  });
}

export async function deleteDocumentMedia(
  documentId: string,
  mediaId: string,
): Promise<void> {
  await requestData<unknown>({
    method: 'DELETE',
    path: documentPath(documentId, `/media/${encodeURIComponent(mediaId)}`),
  });
}

export async function listProductAttachments(
  productId: string,
): Promise<ProductAttachment[]> {
  return requestData<ProductAttachment[]>({
    method: 'GET',
    path: productPath(productId, '/attachments'),
  });
}

export async function createProductAttachment(
  productId: string,
  input: ProductAttachmentCreateInput,
): Promise<ProductAttachment> {
  return requestData<ProductAttachment>({
    method: 'POST',
    path: productPath(productId, '/attachments'),
    body: input,
  });
}

export async function updateProductAttachment(
  productId: string,
  attachmentId: string,
  input: ProductAttachmentUpdateInput,
): Promise<ProductAttachment> {
  return requestData<ProductAttachment>({
    method: 'PUT',
    path: productPath(
      productId,
      `/attachments/${encodeURIComponent(attachmentId)}`,
    ),
    body: input,
  });
}

export async function deleteProductAttachment(
  productId: string,
  attachmentId: string,
): Promise<void> {
  await requestData<unknown>({
    method: 'DELETE',
    path: productPath(
      productId,
      `/attachments/${encodeURIComponent(attachmentId)}`,
    ),
  });
}

/**
 * Reads a browser `File` as base64 and uploads it through Rust. The base64
 * round-trip is the current transport; keeping one decoded buffer in Rust is
 * what matters for the 300 MB video ceiling.
 */
export async function getFile(fileId: string): Promise<ProductFile> {
  return requestData<ProductFile>({
    method: 'GET',
    path: `${API_PREFIX}/files/${encodeURIComponent(fileId)}`,
  });
}

export async function uploadProductFile(
  file: File,
  kind: UploadKind,
): Promise<ProductFile> {
  if (!isTauriRuntime()) {
    throw new TransportError('文件上传仅在 StockForge 桌面客户端中可用', 0);
  }
  const base64 = await readFileAsBase64(file);
  try {
    const envelope = await invoke<Envelope<ProductFile>>('api_upload_file', {
      fileBase64: base64,
      fileName: file.name,
      contentType: file.type || 'application/octet-stream',
      kind,
    });
    return unwrapEnvelope<ProductFile>(envelope);
  } catch (error: unknown) {
    throw toApiError(error);
  }
}

/**
 * Hands a signed file URL to the OS (Tauri) or a browser tab. `download`
 * appends the server's `download=1` flag so the response is an attachment.
 */
export async function openFileUrl(
  signedUrl: string,
  download = false,
): Promise<void> {
  const absolute = absoluteFileUrl(signedUrl);
  if (!absolute) {
    throw new Error('文件地址无效');
  }
  const target = download ? signedDownloadUrl(absolute) : absolute;

  if (isTauriRuntime()) {
    try {
      await invoke('open_external_url', { url: target });
    } catch (error: unknown) {
      if (typeof error === 'string' && error.trim()) {
        throw new Error(error.trim());
      }
      throw toApiError(error);
    }
    return;
  }

  if (typeof window === 'undefined') {
    throw new Error('当前环境无法打开链接');
  }
  const opened = window.open(target, '_blank');
  if (!opened) {
    throw new Error('浏览器阻止了新窗口，请允许弹窗后重试');
  }
  opened.opener = null;
}

/** Prefixes a server-relative signed URL with the configured server base. */
export function absoluteFileUrl(url: string | null | undefined): string {
  const trimmed = (url ?? '').trim();
  if (!trimmed) {
    return '';
  }
  if (/^https?:\/\//i.test(trimmed)) {
    return trimmed;
  }
  const base = getServerUrl().replace(/\/+$/, '');
  if (!base) {
    return trimmed;
  }
  return `${base}${trimmed.startsWith('/') ? trimmed : `/${trimmed}`}`;
}

/** Adds `download=1` to an absolute signed URL without losing its token. */
export function signedDownloadUrl(absoluteUrl: string): string {
  try {
    const parsed = new URL(absoluteUrl);
    parsed.searchParams.set('download', '1');
    return parsed.toString();
  } catch {
    return absoluteUrl;
  }
}

/** Human-readable byte size; tabular but compact for list rows. */
export function formatFileSize(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) {
    return '0 B';
  }
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit += 1;
  }
  const digits = unit === 0 ? 0 : value >= 100 ? 0 : 1;
  return `${value.toFixed(digits)} ${units[unit]}`;
}

function readFileAsBase64(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onerror = () => reject(new Error('读取文件失败，请重试'));
    reader.onload = () => {
      const result = typeof reader.result === 'string' ? reader.result : '';
      const separator = result.indexOf(',');
      if (separator < 0 || separator === result.length - 1) {
        reject(new Error('读取文件失败，请重试'));
        return;
      }
      resolve(result.slice(separator + 1));
    };
    reader.readAsDataURL(file);
  });
}
