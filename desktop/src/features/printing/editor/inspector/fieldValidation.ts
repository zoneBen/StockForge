/**
 * Pure field validators and small formatters shared by the template inspector.
 *
 * Every rule mirrors a constraint in `server/internal/modules/printing/models.go`
 * so the editor can flag a field before save. The server stays authoritative.
 */

/** Mirrors server `cssColorRE`. */
export const HEX_COLOR_RE = /^#[0-9a-fA-F]{3}([0-9a-fA-F]{3})?([0-9a-fA-F]{2})?$/;

/** Mirrors server `cssLengthRE`. */
export const CSS_LENGTH_RE = /^\d+(\.\d+)?(%|mm|cm|in|px)?$/;

/** Mirrors server `cssFontRE`. */
export const FONT_FAMILY_RE = /^[\p{L}\p{N} ,"'-]+$/u;

export interface ColorRule {
  label?: string;
  required?: boolean;
}

/** Validates an optional hex colour (`""` is accepted unless required). */
export function colorError(value: unknown, rule: ColorRule = {}): string | null {
  const label = rule.label ?? '颜色';
  const text = typeof value === 'string' ? value.trim() : '';
  if (text === '') {
    return rule.required ? `${label}不能为空` : null;
  }
  return HEX_COLOR_RE.test(text) ? null : `${label}必须是十六进制颜色，如 #1a5fb4`;
}

/** Validates an optional CSS length (`""` is accepted). */
export function cssLengthError(value: unknown, label = '宽度'): string | null {
  const text = typeof value === 'string' ? value.trim() : '';
  if (text === '') {
    return null;
  }
  return CSS_LENGTH_RE.test(text) ? null : `${label}必须是 CSS 长度，如 20%、50mm、120px`;
}

/** Validates a font-family string against the server character whitelist. */
export function fontFamilyError(value: unknown): string | null {
  const text = typeof value === 'string' ? value.trim() : '';
  if (text === '') {
    return '字体不能为空';
  }
  return FONT_FAMILY_RE.test(text) ? null : '字体名称包含不支持的字符';
}

export interface NumberRule {
  label?: string;
  min?: number;
  max?: number;
  integer?: boolean;
  unit?: string;
}

/** Parses a form value; returns `null` for blank or non-finite input. */
export function parseNumber(value: unknown): number | null {
  if (typeof value === 'number') {
    return Number.isFinite(value) ? value : null;
  }
  if (typeof value === 'string') {
    const text = value.trim();
    if (text === '') {
      return null;
    }
    const parsed = Number(text);
    return Number.isFinite(parsed) ? parsed : null;
  }
  return null;
}

/** Parses a form value, falling back when blank or invalid. */
export function readNumber(value: unknown, fallback = 0): number {
  return parseNumber(value) ?? fallback;
}

export function clampNumber(value: number, min: number, max: number): number {
  if (!Number.isFinite(value)) {
    return min;
  }
  return Math.min(max, Math.max(min, value));
}

/** Returns a Chinese message when the value is outside the server range. */
export function numberError(value: unknown, rule: NumberRule = {}): string | null {
  const label = rule.label ?? '数值';
  const parsed = parseNumber(value);
  if (parsed === null) {
    return `${label}必须是数字`;
  }
  if (rule.integer && !Number.isInteger(parsed)) {
    return `${label}必须是整数`;
  }
  if (rule.min !== undefined && parsed < rule.min) {
    return `${label}不能小于 ${rule.min}${rule.unit ?? ''}`;
  }
  if (rule.max !== undefined && parsed > rule.max) {
    return `${label}不能大于 ${rule.max}${rule.unit ?? ''}`;
  }
  return null;
}

/**
 * Splits 100% evenly across `count` columns. The last width absorbs rounding so
 * the percentages always sum to exactly 100.
 */
export function equalWidths(count: number): string[] {
  if (!Number.isInteger(count) || count <= 0) {
    return [];
  }
  const base = Math.floor((100 / count) * 100) / 100;
  const widths: string[] = [];
  let used = 0;
  for (let index = 0; index < count; index += 1) {
    const isLast = index === count - 1;
    const value = isLast ? Math.round((100 - used) * 100) / 100 : base;
    used += value;
    widths.push(`${value}%`);
  }
  return widths;
}

export interface InsertFilter {
  name: string;
  arg?: string;
}

/**
 * Builds a `{{path | filter}}` token. The filter argument is emitted unquoted;
 * the server's filter parser accepts both quoted and bare arguments.
 */
export function buildExpressionToken(path: string, filter?: InsertFilter | null): string {
  const normalized = path.trim().replace(/^\./, '');
  if (!filter || !filter.name.trim()) {
    return `{{${normalized}}}`;
  }
  const name = filter.name.trim();
  const arg = (filter.arg ?? '').trim();
  return arg ? `{{${normalized} | ${name}(${arg})}}` : `{{${normalized} | ${name}}}`;
}
