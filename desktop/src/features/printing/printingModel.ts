import { SUPPORTED_DOC_TYPES, documentTypeLabel } from '@/features/documents/documentModel';
import type {
  PrintBinding,
  PrintRenderResult,
  PrintTemplateModel,
  ServerPaperForm,
} from '@/api/types';

/**
 * Pure presentation/pre-flight rules for the printing workspace. The server
 * owns model validation, template resolution and masking; this module only
 * shapes labels and catches malformed JSON before a round-trip.
 */

export interface PrintOption {
  value: string;
  label: string;
}

const PRODUCTION_DOC_LABELS: Record<string, string> = {
  PRODUCTION_ISSUE: '生产领料',
  PRODUCTION_RETURN: '生产退料',
  PRODUCTION_RECEIPT: '完工入库',
};

const LABEL_DOC_LABELS: Record<string, string> = {
  LABEL_SALES_ORDER: '销售订单标签',
  LABEL_SALES_DELIVERY: '销售出库标签',
  LABEL_PURCHASE_RECEIPT: '采购入库标签',
  LABEL_PRODUCT: '商品标签',
};

export const PRINT_DOC_TYPE_OPTIONS: readonly PrintOption[] = [
  ...SUPPORTED_DOC_TYPES.map((docType) => ({
    value: docType,
    label: documentTypeLabel(docType),
  })),
  ...Object.entries(PRODUCTION_DOC_LABELS).map(([value, label]) => ({
    value,
    label,
  })),
  ...Object.entries(LABEL_DOC_LABELS).map(([value, label]) => ({
    value,
    label,
  })),
];

export function printDocTypeLabel(docType: string | null | undefined): string {
  if (!docType) {
    return '全部单据';
  }
  const upper = docType.toUpperCase();
  return (
    PRODUCTION_DOC_LABELS[upper] ?? LABEL_DOC_LABELS[upper] ?? documentTypeLabel(docType)
  );
}

/* ------------------------------------------------------------------ */
/* Template status                                                    */
/* ------------------------------------------------------------------ */

export const TEMPLATE_STATUS_OPTIONS: readonly PrintOption[] = [
  { value: 'DRAFT', label: '草稿' },
  { value: 'ACTIVE', label: '启用' },
  { value: 'INACTIVE', label: '停用' },
];

const TEMPLATE_STATUS_LABELS: Record<string, string> = Object.fromEntries(
  TEMPLATE_STATUS_OPTIONS.map((option) => [option.value, option.label]),
);

const TEMPLATE_STATUS_TONES: Record<string, string> = {
  DRAFT: 'warn',
  ACTIVE: 'ok',
  INACTIVE: '',
};

export function templateStatusLabel(status: string | null | undefined): string {
  if (!status) {
    return '—';
  }
  return TEMPLATE_STATUS_LABELS[status.toUpperCase()] ?? status;
}

export function templateStatusTone(status: string | null | undefined): string {
  return (status && TEMPLATE_STATUS_TONES[status.toUpperCase()]) || '';
}

/* ------------------------------------------------------------------ */
/* Template model JSON                                                */
/* ------------------------------------------------------------------ */

export interface TemplateModelParseResult {
  ok: boolean;
  model: PrintTemplateModel | null;
  error: string | null;
}

/**
 * Light structural check before sending the model to the server. Full
 * validation (block registry, variable registry, colour/margin bounds) stays
 * in `printing.TemplateModel.Validate`.
 */
export function parseTemplateModelJson(text: string): TemplateModelParseResult {
  const trimmed = text.trim();
  if (!trimmed) {
    return { ok: false, model: null, error: '模板模型 JSON 不能为空' };
  }

  let parsed: unknown;
  try {
    parsed = JSON.parse(trimmed);
  } catch (error: unknown) {
    const detail = error instanceof Error ? `：${error.message}` : '';
    return { ok: false, model: null, error: `JSON 语法错误${detail}` };
  }

  if (!isRecord(parsed) || Array.isArray(parsed)) {
    return { ok: false, model: null, error: '模板模型必须是 JSON 对象' };
  }
  if (parsed.schema_version !== 1) {
    return {
      ok: false,
      model: null,
      error: 'schema_version 必须为 1（当前模板模型版本）',
    };
  }
  if (!isRecord(parsed.page)) {
    return { ok: false, model: null, error: '缺少 page 配置' };
  }
  if (!isRecord(parsed.theme)) {
    return { ok: false, model: null, error: '缺少 theme 配置' };
  }
  if (!Array.isArray(parsed.blocks)) {
    return { ok: false, model: null, error: 'blocks 必须是数组' };
  }

  return { ok: true, model: parsed, error: null };
}

/**
 * Friendly printer label. Windows network connections are reported to
 * GDI/winspool as `\\host\queue`; show the queue name plus the host while
 * keeping the original value for printing.
 */
export function printerDisplayName(name: string | null | undefined): string {
  const raw = (name ?? '').trim();
  if (!raw.startsWith('\\\\')) {
    return raw;
  }
  const withoutPrefix = raw.slice(2);
  const slash = withoutPrefix.indexOf('\\');
  if (slash <= 0 || slash === withoutPrefix.length - 1) {
    return raw;
  }
  const host = withoutPrefix.slice(0, slash);
  const queue = withoutPrefix.slice(slash + 1);
  return `${queue}（${host}）`;
}

/** Human label for a Windows printer form. */
export function paperFormLabel(paper: ServerPaperForm): string {
  const width = Math.round(paper.width_mm * 10) / 10;
  const height = Math.round(paper.height_mm * 10) / 10;
  if (width > 0 && height > 0) {
    return `${paper.name}（${width} × ${height} mm）`;
  }
  return paper.name;
}

export function templatePageLabel(model: PrintTemplateModel | null): string {
  if (!model) {
    return '—';
  }
  const page = model.page;
  if (!isRecord(page)) {
    return '—';
  }
  const size = typeof page.size === 'string' ? page.size.toUpperCase() : 'A4';
  const orientation =
    typeof page.orientation === 'string' ? page.orientation.toUpperCase() : 'PORTRAIT';
  const printerType =
    typeof page.printer_type === 'string' ? page.printer_type.toUpperCase() : 'STANDARD';
  const printerLabel = printerType === 'DOT_MATRIX' ? ' · 针式' : '';
  return `${size} · ${orientation === 'LANDSCAPE' ? '横向' : '纵向'}${printerLabel}`;
}

export function templateBlockCount(model: PrintTemplateModel | null): number {
  if (!model || !Array.isArray(model.blocks)) {
    return 0;
  }
  return model.blocks.length;
}

/** Minimal valid model offered when creating a template from scratch. */
export function blankTemplateModel(): PrintTemplateModel {
  return {
    schema_version: 1,
    page: {
      size: 'A4',
      orientation: 'PORTRAIT',
      printer_type: 'STANDARD',
      margin: { top: 18, right: 15, bottom: 18, left: 15 },
    },
    theme: {
      font_family:
        '"Noto Sans CJK SC", "Microsoft YaHei", "Source Han Sans SC", sans-serif',
      font_size: 10.5,
      line_height: 1.5,
      color: '#1f2328',
      accent_color: '#1a5fb4',
    },
    blocks: [
      {
        type: 'text',
        content: '{{company.name}}',
        style: { font_size: 16, bold: true },
      },
      {
        type: 'text',
        content: '{{document.doc_type_name}} {{document.doc_no}}',
      },
    ],
  };
}

/* ------------------------------------------------------------------ */
/* Bindings                                                           */
/* ------------------------------------------------------------------ */

export function bindingTargetLabel(binding: PrintBinding): string {
  if (binding.partner_id) {
    return '指定往来单位';
  }
  if (binding.partner_type) {
    return binding.partner_type === 'CUSTOMER' ? '客户类' : '供应商类';
  }
  if (binding.is_default) {
    return '默认绑定';
  }
  return '通用绑定';
}

/* ------------------------------------------------------------------ */
/* Logs                                                               */
/* ------------------------------------------------------------------ */

export const PRINT_RESULT_OPTIONS: readonly PrintOption[] = [
  { value: 'SUCCESS', label: '成功' },
  { value: 'FAILED', label: '失败' },
];

export function printResultLabel(result: string | null | undefined): string {
  if (!result) {
    return '—';
  }
  return result.toUpperCase() === 'SUCCESS' ? '成功' : '失败';
}

export function printResultTone(result: string | null | undefined): string {
  return result?.toUpperCase() === 'SUCCESS' ? 'ok' : 'danger';
}

/* ------------------------------------------------------------------ */
/* PDF helpers                                                        */
/* ------------------------------------------------------------------ */

/** Decodes standard base64 into bytes. Throws on malformed input. */
export function base64ToBytes(base64: string): Uint8Array {
  const binary = atob(base64.trim());
  const bytes = new Uint8Array(binary.length);
  for (let index = 0; index < binary.length; index += 1) {
    bytes[index] = binary.charCodeAt(index);
  }
  return bytes;
}

export function pdfBlobFromBase64(base64: string): Blob {
  const bytes = base64ToBytes(base64);
  const buffer = bytes.buffer.slice(
    bytes.byteOffset,
    bytes.byteOffset + bytes.byteLength,
  ) as ArrayBuffer;
  return new Blob([buffer], { type: 'application/pdf' });
}

export function sanitizeFileName(
  raw: string | null | undefined,
  fallback = 'print.pdf',
): string {
  const trimmed = (raw ?? '').trim();
  const base = trimmed || fallback;
  const cleaned = base
    .replace(/[\\/:*?"<>|]/g, '_')
    .replace(/[\u0000-\u001f]/g, '')
    .trim();
  const name = cleaned || fallback;
  return name.toLowerCase().endsWith('.pdf') ? name : `${name}.pdf`;
}

export function renderFileName(result: PrintRenderResult): string {
  return sanitizeFileName(result.file_name, 'print.pdf');
}

export function formatBytes(value: number | null | undefined): string {
  if (value === null || value === undefined || !Number.isFinite(value)) {
    return '—';
  }
  if (value < 1024) {
    return `${value} B`;
  }
  if (value < 1024 * 1024) {
    return `${(value / 1024).toFixed(1)} KB`;
  }
  return `${(value / (1024 * 1024)).toFixed(2)} MB`;
}

/** Browser/Tauri-WebView download through an object URL. */
export function downloadBlob(blob: Blob, fileName: string): void {
  if (typeof document === 'undefined') {
    return;
  }
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement('a');
  anchor.href = url;
  anchor.download = fileName;
  anchor.rel = 'noopener';
  document.body.appendChild(anchor);
  anchor.click();
  anchor.remove();
  setTimeout(() => URL.revokeObjectURL(url), 30_000);
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}
