<script setup lang="ts">
/**
 * Table preview for the canvas. It uses the real column titles, widths, align
 * and format metadata, but never fabricates business rows: two placeholder
 * rows of em dashes stand in for the server-rendered line collection.
 */

import { computed } from 'vue';
import type { BlockRecord } from '../templateBlocks';
import { FORMAT_OPTIONS, tableSources } from '../templateCatalog';

const props = defineProps<{
  block: BlockRecord;
}>();

interface PreviewColumn {
  title: string;
  width: string;
  align: string;
  field: string;
  format: string;
  formatLabel: string;
}

function asRecord(value: unknown): Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {};
}

function textOr(value: unknown, fallback: string): string {
  return typeof value === 'string' && value.trim() ? value : fallback;
}

const columns = computed<PreviewColumn[]>(() => {
  const raw = Array.isArray(props.block.columns) ? props.block.columns : [];
  return raw.map((entry, index) => {
    const column = asRecord(entry);
    const format = typeof column.format === 'string' ? column.format : '';
    return {
      title: textOr(column.title, `列 ${index + 1}`),
      width: typeof column.width === 'string' ? column.width : '',
      align: typeof column.align === 'string' ? column.align : '',
      field: typeof column.field === 'string' ? column.field : '',
      format,
      formatLabel:
        FORMAT_OPTIONS.find((option) => option.value === format)?.label ?? format,
    };
  });
});

const sourceLabel = computed(() => {
  const source = typeof props.block.source === 'string' ? props.block.source : '';
  return tableSources().find((entry) => entry.value === source)?.label ?? (source || '未指定');
});

const repeatHeader = computed(() => props.block.header_repeat !== false);
const placeholderRows = [0, 1];

type AlignCss = 'left' | 'center' | 'right' | 'justify';

function alignStyle(align: string): { textAlign: AlignCss } | undefined {
  if (align === 'left' || align === 'center' || align === 'right' || align === 'justify') {
    return { textAlign: align };
  }
  return undefined;
}
</script>

<template>
  <div class="canvas-table">
    <div class="table-meta">
      <span class="table-badge">数据源 · {{ sourceLabel }}</span>
      <span class="table-badge table-badge--muted">占位 2 行</span>
      <span v-if="repeatHeader" class="table-badge table-badge--muted">跨页重复表头</span>
    </div>
    <table v-if="columns.length > 0" class="table-preview">
      <colgroup>
        <col
          v-for="(column, index) in columns"
          :key="index"
          :style="column.width ? { width: column.width } : undefined"
        />
      </colgroup>
      <thead>
        <tr>
          <th
            v-for="(column, index) in columns"
            :key="index"
            :style="alignStyle(column.align)"
          >
            <span class="th-title">{{ column.title }}</span>
            <small v-if="column.format" class="th-format">{{ column.formatLabel }}</small>
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="row in placeholderRows" :key="row">
          <td
            v-for="(column, index) in columns"
            :key="index"
            :style="alignStyle(column.align)"
          >
            <span class="cell-placeholder">—</span>
          </td>
        </tr>
      </tbody>
    </table>
    <p v-else class="table-empty">尚未配置明细列</p>
    <p class="table-hint">画布仅预览列结构；实际数据由服务端按模板版本渲染。</p>
  </div>
</template>

<style scoped>
.canvas-table {
  display: flex;
  flex-direction: column;
  gap: 5px;
  padding: 4px 0;
}

.table-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 5px;
}

.table-badge {
  display: inline-flex;
  padding: 1px 6px;
  border-radius: 999px;
  background: var(--forge-orange-wash);
  color: var(--forge-orange-deep);
  font-family: var(--font-mono);
  font-size: 0.55rem;
  letter-spacing: 0.03em;
}

.table-badge--muted {
  background: var(--surface-muted);
  color: var(--ink-faint);
}

.table-preview {
  width: 100%;
  border-collapse: collapse;
  table-layout: fixed;
  font-size: 0.72rem;
}

.table-preview th,
.table-preview td {
  padding: 4px 6px;
  border: 1px solid var(--line-strong);
  vertical-align: middle;
  overflow-wrap: anywhere;
}

.table-preview th {
  background: var(--surface-muted);
  color: var(--ink-strong);
  font-weight: 650;
}

.th-title {
  display: block;
}

.th-format {
  display: block;
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.52rem;
  font-weight: 400;
}

.cell-placeholder {
  color: var(--line-strong);
}

.table-empty {
  margin: 0;
  padding: 12px;
  border: 1px dashed var(--line-strong);
  border-radius: 6px;
  color: var(--ink-faint);
  font-size: 0.68rem;
  text-align: center;
}

.table-hint {
  margin: 0;
  color: var(--ink-faint);
  font-size: 0.56rem;
}
</style>
