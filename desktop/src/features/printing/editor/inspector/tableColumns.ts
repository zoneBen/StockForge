/**
 * Pure helpers for table-block column editing.
 *
 * Table fields are limited to the active source registry in
 * `server/internal/modules/printing/variables.go`. These helpers keep the
 * editor from silently dropping columns the new source cannot render.
 */

import { lineFieldsForSource } from '../templateCatalog';

export interface RemovedTableColumn {
  field: string;
  title: string;
}

export interface RemapTableColumnsResult {
  kept: Record<string, unknown>[];
  removed: RemovedTableColumn[];
}

/** Field names accepted by the given table source; empty for unknown sources. */
export function tableFieldNames(source: string): Set<string> {
  return new Set(lineFieldsForSource(source).map((field) => field.field));
}

export function isKnownTableField(source: string, field: unknown): boolean {
  return typeof field === 'string' && tableFieldNames(source).has(field);
}

/** Human label for a field in the active source, or `null` when unknown. */
export function tableFieldLabel(source: string, field: string): string | null {
  return lineFieldsForSource(source).find((entry) => entry.field === field)?.label ?? null;
}

/**
 * Splits columns into those the new source can render and those it cannot.
 * Callers must surface `removed` to the user instead of dropping it silently.
 */
export function remapTableColumns(
  columns: readonly Record<string, unknown>[],
  source: string,
): RemapTableColumnsResult {
  const names = tableFieldNames(source);
  const kept: Record<string, unknown>[] = [];
  const removed: RemovedTableColumn[] = [];
  for (const column of columns) {
    const field = typeof column.field === 'string' ? column.field.trim() : '';
    if (field && names.has(field)) {
      kept.push(column);
      continue;
    }
    const title =
      typeof column.title === 'string' && column.title.trim()
        ? column.title
        : field || '未命名字段';
    removed.push({ field, title });
  }
  return { kept, removed };
}

const DEFAULT_COLUMNS: Readonly<Record<string, readonly Record<string, unknown>[]>> = {
  'document.lines': [
    { field: 'line_no', title: '序号', width: '8%', align: 'center' },
    { field: 'product_name', title: '商品名称', width: '30%' },
    { field: 'spec', title: '规格型号', width: '18%' },
    { field: 'quantity', title: '数量', width: '10%', align: 'right' },
    { field: 'unit_name', title: '单位', width: '10%', align: 'center' },
    { field: 'unit_price', title: '单价', width: '12%', align: 'right' },
    { field: 'amount', title: '金额', width: '12%', align: 'right' },
  ],
  'statement.lines': [
    { field: 'date', title: '日期', width: '14%' },
    { field: 'doc_no', title: '单号', width: '18%' },
    { field: 'summary', title: '摘要', width: '30%' },
    { field: 'increase', title: '增加', width: '12%', align: 'right' },
    { field: 'decrease', title: '减少', width: '12%', align: 'right' },
    { field: 'balance', title: '余额', width: '14%', align: 'right' },
  ],
};

/** Fresh, valid default columns for a source (deep-copied). */
export function defaultTableColumns(source: string): Record<string, unknown>[] {
  const preset = DEFAULT_COLUMNS[source] ?? [];
  return preset.map((column) => ({ ...column }));
}

/** A new column bound to the first field of the source, or `null`. */
export function newTableColumn(source: string): Record<string, unknown> | null {
  const first = lineFieldsForSource(source)[0];
  if (!first) {
    return null;
  }
  return { field: first.field, title: first.label, width: '', align: '' };
}

/** Immutably moves an item; invalid indices return the original list. */
export function moveColumn<T>(
  columns: readonly T[],
  from: number,
  to: number,
): readonly T[] {
  if (from === to || from < 0 || to < 0 || from >= columns.length || to >= columns.length) {
    return columns;
  }
  const next = [...columns];
  const [item] = next.splice(from, 1);
  next.splice(to, 0, item);
  return next;
}
