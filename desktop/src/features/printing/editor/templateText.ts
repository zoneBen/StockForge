/**
 * Splits template text into literal and `{{path | filter("arg")}}` segments.
 *
 * This mirrors the server's simple expression grammar in
 * `server/internal/modules/printing/variables.go` (`splitText`,
 * `parseExpression`, `parseFilter`). It never evaluates anything; it only
 * reports structure so the editor can highlight chips and preview errors
 * without a round-trip.
 */

import { variableLabel } from './templateCatalog';

export interface TextLiteralSegment {
  kind: 'literal';
  text: string;
}

export interface TextFilter {
  name: string;
  /** Parsed argument, or an empty string when the filter takes none. */
  arg: string;
}

export interface TextExpressionSegment {
  kind: 'expression';
  /** Raw expression text inside the braces, trimmed. */
  raw: string;
  /** Dotted registry path without a leading dot. */
  path: string;
  filters: readonly TextFilter[];
}

export type TemplateTextSegment = TextLiteralSegment | TextExpressionSegment;

export interface SplitTemplateTextResult {
  segments: TemplateTextSegment[];
  /** Human-readable parse error, or `null` when the text is well formed. */
  error: string | null;
}

const VARIABLE_PATH_RE = /^[a-z_]+(\.[a-z_]+)*$/;
const FILTER_NAME_RE = /^[a-z_]+$/;
const MAX_FILTERS = 20;

/**
 * Parses content into segments. Unbalanced `{{`/`}}`, empty expressions and
 * invalid paths/filters produce an `error` string instead of throwing.
 */
export function splitTemplateText(content: string): SplitTemplateTextResult {
  const segments: TemplateTextSegment[] = [];
  let rest = content;

  for (;;) {
    const start = rest.indexOf('{{');
    if (start < 0) {
      if (rest.includes('}}')) {
        return { segments, error: '文本中存在多余的 }}' };
      }
      if (rest !== '') {
        segments.push({ kind: 'literal', text: rest });
      }
      return { segments, error: null };
    }

    if (start > 0) {
      segments.push({ kind: 'literal', text: rest.slice(0, start) });
    }
    rest = rest.slice(start + 2);

    const end = rest.indexOf('}}');
    if (end < 0) {
      return { segments, error: '存在未闭合的 {{ 表达式' };
    }

    const raw = rest.slice(0, end);
    const parsed = parseExpression(raw);
    if (!parsed.ok) {
      return { segments, error: parsed.error };
    }
    segments.push(parsed.segment);
    rest = rest.slice(end + 2);
  }
}

type ParseExpressionResult =
  | { ok: true; segment: TextExpressionSegment }
  | { ok: false; error: string };

function parseExpression(raw: string): ParseExpressionResult {
  const trimmed = raw.trim();
  if (trimmed === '') {
    return { ok: false, error: '存在空的 {{}} 表达式' };
  }

  const parts = trimmed.split('|');
  const path = parts[0].trim().replace(/^\./, '');
  if (!path || !VARIABLE_PATH_RE.test(path)) {
    return { ok: false, error: `无效的模板变量表达式 “${trimmed}”` };
  }

  const filters: TextFilter[] = [];
  for (const part of parts.slice(1)) {
    const parsed = parseFilter(part);
    if (!parsed.ok) {
      return { ok: false, error: parsed.error };
    }
    filters.push(parsed.filter);
  }

  if (filters.length > MAX_FILTERS) {
    return { ok: false, error: `表达式 “${trimmed}” 的过滤器过多` };
  }

  return {
    ok: true,
    segment: { kind: 'expression', raw: trimmed, path, filters },
  };
}

type ParseFilterResult =
  | { ok: true; filter: TextFilter }
  | { ok: false; error: string };

function parseFilter(raw: string): ParseFilterResult {
  const trimmed = raw.trim();
  if (trimmed === '') {
    return { ok: false, error: '模板表达式中存在空过滤器' };
  }

  let name = trimmed;
  let rest = '';
  const separator = trimmed.search(/[\s(]/);
  if (separator >= 0) {
    name = trimmed.slice(0, separator).trim();
    rest = trimmed.slice(separator).trim();
  }
  if (!FILTER_NAME_RE.test(name)) {
    return { ok: false, error: `无效的过滤器名称 “${name}”` };
  }

  if (rest.startsWith('(') && rest.endsWith(')')) {
    rest = rest.slice(1, -1).trim();
  }
  rest = rest.trim().replace(/^["']+|["']+$/g, '').trim();

  return { ok: true, filter: { name, arg: rest } };
}

/** Display label for an expression path, falling back to the path itself. */
export function expressionLabel(path: string): string {
  const normalized = path.trim().replace(/^\./, '');
  return variableLabel(normalized) ?? normalized;
}
