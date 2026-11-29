<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { RouterLink } from 'vue-router';
import { errorMessage, getDocumentTrace } from '@/api/client';
import { documentTypeLabel } from './documentModel';
import { formatDate } from '@/utils/date';
import { formatMoney, formatQuantity } from '@/utils/money';
import type {
  DocumentTrace,
  TraceConsumedBy,
  TraceDocRef,
  TraceLine,
  TraceSource,
} from '@/api/types';

interface Props {
  docType: string;
  docId: string;
  /** Inventory effect of the host document (IN / OUT / BOTH / NONE). */
  effect?: string;
}

const props = withDefaults(defineProps<Props>(), {
  effect: '',
});

interface FlatSource {
  key: string;
  source: TraceSource;
  depth: number;
}

interface LineView {
  line: TraceLine;
  sources: FlatSource[];
}

const expanded = ref(false);
const loading = ref(false);
const error = ref<string | null>(null);
const trace = ref<DocumentTrace | null>(null);
const hasLoaded = ref(false);

const lineViews = computed<LineView[]>(() =>
  (trace.value?.lines ?? []).map((line) => ({
    line,
    sources: flattenSources(line.sources ?? []),
  })),
);

const nodeLabel = computed(() => {
  const count = trace.value?.node_count;
  return typeof count === 'number' ? `${count} 个节点` : '';
});

watch(
  () => props.docId,
  () => {
    expanded.value = false;
    trace.value = null;
    error.value = null;
    hasLoaded.value = false;
  },
);

async function load(): Promise<void> {
  if (!props.docId || loading.value) {
    return;
  }
  loading.value = true;
  error.value = null;
  try {
    trace.value = await getDocumentTrace(props.docId);
    hasLoaded.value = true;
  } catch (err: unknown) {
    error.value = errorMessage(err);
    trace.value = null;
  } finally {
    loading.value = false;
  }
}

function toggle(): void {
  expanded.value = !expanded.value;
  if (expanded.value && !hasLoaded.value) {
    void load();
  }
}

function flattenSources(
  sources: readonly TraceSource[],
  depth = 0,
  prefix = '',
): FlatSource[] {
  const rows: FlatSource[] = [];
  sources.forEach((source, index) => {
    const key = `${prefix}${index}`;
    rows.push({ key, source, depth });
    if (source.upstream?.length) {
      rows.push(...flattenSources(source.upstream, depth + 1, `${key}-`));
    }
  });
  return rows;
}

function docRoute(ref: TraceDocRef):
  | { name: string; params: Record<string, string> }
  | { name: string; params: Record<string, string>; query: Record<string, string> } {
  if (ref.doc_type.startsWith('PRODUCTION_')) {
    return {
      name: 'production-document',
      params: { documentId: ref.id },
      query: { doc_type: ref.doc_type },
    };
  }
  return {
    name: 'document-edit',
    params: { docType: ref.doc_type, documentId: ref.id },
  };
}

function isInboundDirection(value: string | null | undefined): boolean {
  const normalized = (value ?? '').toUpperCase();
  return normalized === 'IN' || normalized === '1';
}

function directionLabel(value: string | null | undefined): string {
  const normalized = (value ?? '').toUpperCase();
  if (isInboundDirection(normalized)) {
    return '入库';
  }
  if (normalized === 'OUT' || normalized === '-1') {
    return '出库';
  }
  return value || '—';
}

function directionTone(value: string | null | undefined): string {
  return isInboundDirection(value) ? 'status-pill--ok' : 'status-pill--warn';
}

function isInbound(line: TraceLine): boolean {
  return isInboundDirection(line.direction);
}

function originTypeLabel(value: string): string {
  return value ? documentTypeLabel(value) : '—';
}

function costText(value: string | null | undefined): string {
  if (value === null || value === undefined || value === '') {
    return '脱敏';
  }
  return formatMoney(value);
}

function emptyMessage(reason: string): string {
  switch (reason) {
    case 'HISTORICAL':
      return '历史数据暂无来源明细';
    case 'NOT_CONSUMED':
      return '尚未被出库耗用';
    case 'NO_INVENTORY_EFFECT':
      return '该单据不影响库存';
    default:
      return '暂无来源明细';
  }
}

function consumedLabel(rows: readonly TraceConsumedBy[]): string {
  return rows.length ? '' : '尚未被出库耗用';
}
</script>

<template>
  <section class="lineage">
    <div class="lineage-bar">
      <button type="button" class="ghost-button small-button" @click="toggle">
        {{ expanded ? '收起追溯' : '来源追溯' }}
      </button>
      <span v-if="expanded && loading" class="lineage-loading">
        <span class="spinner" />正在读取来源…
      </span>
      <span v-else-if="expanded && nodeLabel" class="lineage-count">{{ nodeLabel }}</span>
    </div>

    <div v-if="expanded" class="panel lineage-panel">
      <div class="lineage-head">
        <div>
          <p class="eyebrow">SOURCE TRACE</p>
          <h2>
            来源追溯
            <span v-if="effect" class="policy-badge">库存影响 {{ effect }}</span>
          </h2>
        </div>
        <div class="lineage-actions">
          <span v-if="trace?.truncated" class="lineage-truncated">
            结果已截断，仅展示前 {{ trace.node_count }} 个节点
          </span>
          <button
            type="button"
            class="ghost-button small-button"
            :disabled="loading"
            @click="load"
          >
            {{ loading ? '刷新中…' : '刷新' }}
          </button>
        </div>
      </div>

      <div v-if="error" class="inline-warning">
        <span>来源追溯加载失败：{{ error }}</span>
        <button type="button" @click="load">重试</button>
      </div>

      <div v-else-if="!trace && loading" class="lineage-empty">
        正在读取来源追溯…
      </div>

      <div v-else-if="trace && lineViews.length === 0" class="lineage-empty">
        {{ emptyMessage('') }}
      </div>

      <template v-else-if="trace">
        <article
          v-for="view in lineViews"
          :key="view.line.line_id"
          class="lineage-line"
        >
          <header class="lineage-line__head">
            <span class="lineage-line__no">#{{ view.line.line_no }}</span>
            <strong>{{ view.line.product_code }} · {{ view.line.product_name }}</strong>
            <span class="muted-cell">
              {{ formatQuantity(view.line.quantity) }} {{ view.line.unit_name }}
            </span>
            <span v-if="view.line.batch_no" class="tag">
              批次 {{ view.line.batch_no }}
            </span>
            <span class="status-pill" :class="directionTone(view.line.direction)">
              {{ directionLabel(view.line.direction) }}
            </span>
          </header>

          <div class="lineage-section">
            <p class="lineage-section__title">来源明细</p>
            <div v-if="view.sources.length === 0" class="lineage-empty">
              {{ emptyMessage(view.line.no_source_reason) }}
            </div>
            <div v-else class="table-scroll lineage-scroll">
              <table class="data-table lineage-table">
                <thead>
                  <tr>
                    <th>来源单据</th>
                    <th>类型</th>
                    <th>批次</th>
                    <th class="align-right">数量</th>
                    <th class="align-right">单价</th>
                    <th class="align-right">金额</th>
                    <th>日期</th>
                  </tr>
                </thead>
                <tbody>
                  <tr
                    v-for="row in view.sources"
                    :key="row.key"
                    :class="{ 'lineage-row--upstream': row.depth > 0 }"
                  >
                    <td>
                      <span
                        class="lineage-indent"
                        :style="{ paddingLeft: `${row.depth * 16}px` }"
                      >
                        <span v-if="row.depth > 0" class="trace-arrow">↳</span>
                        <RouterLink
                          v-if="row.source.document"
                          :to="docRoute(row.source.document)"
                          class="doc-link"
                        >
                          {{ row.source.document.doc_no }}
                        </RouterLink>
                        <span v-else class="muted-cell">—</span>
                      </span>
                    </td>
                    <td class="muted-cell">
                      {{ originTypeLabel(row.source.origin_type) }}
                    </td>
                    <td class="mono-cell">{{ row.source.batch_no || '—' }}</td>
                    <td class="align-right mono-cell">
                      {{ formatQuantity(row.source.quantity) }}
                    </td>
                    <td class="align-right mono-cell">
                      {{ costText(row.source.unit_cost) }}
                    </td>
                    <td class="align-right mono-cell">
                      {{ costText(row.source.amount) }}
                    </td>
                    <td class="mono-cell">
                      {{ formatDate(row.source.document?.doc_date) }}
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>

          <div v-if="isInbound(view.line)" class="lineage-section">
            <p class="lineage-section__title">出库耗用</p>
            <div
              v-if="(view.line.consumed_by ?? []).length === 0"
              class="lineage-empty"
            >
              {{ consumedLabel(view.line.consumed_by ?? []) }}
            </div>
            <div v-else class="table-scroll lineage-scroll">
              <table class="data-table lineage-table">
                <thead>
                  <tr>
                    <th>出库单</th>
                    <th>类型</th>
                    <th class="align-right">数量</th>
                    <th class="align-right">金额</th>
                    <th>日期</th>
                  </tr>
                </thead>
                <tbody>
                  <tr
                    v-for="(row, index) in view.line.consumed_by"
                    :key="`${view.line.line_id}-${index}`"
                  >
                    <td>
                      <RouterLink
                        v-if="row.document"
                        :to="docRoute(row.document)"
                        class="doc-link"
                      >
                        {{ row.document.doc_no }}
                      </RouterLink>
                      <span v-else class="muted-cell">—</span>
                    </td>
                    <td class="muted-cell">
                      {{ row.document ? originTypeLabel(row.document.doc_type) : '—' }}
                    </td>
                    <td class="align-right mono-cell">
                      {{ formatQuantity(row.quantity) }}
                    </td>
                    <td class="align-right mono-cell">
                      {{ costText(row.amount) }}
                    </td>
                    <td class="mono-cell">{{ formatDate(row.date) }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
        </article>
      </template>
    </div>
  </section>
</template>

<style scoped>
.lineage {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.lineage-bar {
  display: flex;
  align-items: center;
  gap: 12px;
}

.lineage-loading,
.lineage-count {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  color: var(--ink-faint);
  font-size: 0.68rem;
}

.lineage-panel {
  padding: 18px 20px 8px;
}

.lineage-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 12px;
}

.lineage-head h2 {
  display: flex;
  align-items: center;
  gap: 10px;
  margin: 5px 0 0;
  color: var(--ink-strong);
  font-size: 1.02rem;
  font-weight: 680;
}

.lineage-actions {
  display: flex;
  align-items: center;
  gap: 10px;
}

.lineage-truncated {
  color: var(--ink-faint);
  font-size: 0.64rem;
}

.lineage-line {
  padding: 14px 0;
  border-top: 1px solid var(--line);
}

.lineage-line__head {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
}

.lineage-line__head strong {
  color: var(--ink-strong);
  font-size: 0.82rem;
}

.lineage-line__no {
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.66rem;
}

.lineage-section {
  margin-top: 12px;
}

.lineage-section__title {
  margin: 0 0 6px;
  color: var(--ink-faint);
  font-size: 0.64rem;
  font-weight: 650;
  letter-spacing: 0.04em;
}

.lineage-scroll {
  border-top: 1px solid var(--line);
  border-radius: var(--radius-md);
  border: 1px solid var(--line);
}

.lineage-table {
  min-width: 720px;
}

.lineage-indent {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.trace-arrow {
  color: var(--ink-faint);
  font-family: var(--font-mono);
}

.lineage-row--upstream {
  background: var(--surface-muted);
}

.lineage-empty {
  padding: 12px 2px;
  color: var(--ink-faint);
  font-size: 0.72rem;
}

.doc-link {
  color: var(--flow-blue);
  font-family: var(--font-mono);
  font-size: 0.7rem;
  font-weight: 620;
}

.doc-link:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}
</style>
