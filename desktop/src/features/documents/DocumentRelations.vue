<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { RouterLink } from 'vue-router';
import { errorMessage, getDocumentRelations } from '@/api/client';
import {
  documentStatusLabel,
  documentStatusTone,
  documentTypeLabel,
  fulfillmentStatusLabel,
  fulfillmentStatusTone,
} from './documentModel';
import { formatDate } from '@/utils/date';
import { formatQuantity } from '@/utils/money';
import type {
  DocumentRelations,
  FulfillmentLine,
  RelationDocRef,
} from '@/api/types';

interface Props {
  docId: string;
}

const props = defineProps<Props>();

const loading = ref(false);
const error = ref<string | null>(null);
const relations = ref<DocumentRelations | null>(null);

const hasRelations = computed(() => {
  const data = relations.value;
  if (!data) {
    return false;
  }
  return Boolean(data.source) || data.related.length > 0;
});

const lines = computed<FulfillmentLine[]>(() => relations.value?.lines ?? []);

watch(
  () => props.docId,
  () => {
    relations.value = null;
    void load();
  },
  { immediate: true },
);

async function load(): Promise<void> {
  if (!props.docId || loading.value) {
    return;
  }
  loading.value = true;
  error.value = null;
  try {
    relations.value = await getDocumentRelations(props.docId);
  } catch (err: unknown) {
    error.value = errorMessage(err);
    relations.value = null;
  } finally {
    loading.value = false;
  }
}

function docRoute(ref: RelationDocRef) {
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

function progressPercent(line: FulfillmentLine): number {
  const base = Number(line.base_quantity);
  const fulfilled = Number(line.fulfilled_quantity);
  if (!Number.isFinite(base) || base <= 0 || !Number.isFinite(fulfilled)) {
    return 0;
  }
  return Math.min(100, Math.max(0, Math.round((fulfilled / base) * 100)));
}

function statusLabel(line: FulfillmentLine): string {
  return fulfillmentStatusLabel(line.fulfillment_status);
}

function statusTone(line: FulfillmentLine): string {
  return fulfillmentStatusTone(line.fulfillment_status);
}

function unitText(line: FulfillmentLine): string {
  return line.base_unit_name || line.unit_name || '';
}
</script>

<template>
  <section class="panel relations-panel">
    <div class="relations-head">
      <div>
        <p class="eyebrow">RELATIONS / 关联</p>
        <h2>履约与关联单据</h2>
      </div>
      <div class="relations-head__meta">
        <span
          v-if="relations?.fulfillment_status"
          class="status-pill"
          :class="fulfillmentStatusTone(relations.fulfillment_status)"
        >
          {{ fulfillmentStatusLabel(relations.fulfillment_status) }}
        </span>
        <button type="button" class="ghost-button small-button" :disabled="loading" @click="load">
          刷新
        </button>
      </div>
    </div>

    <div v-if="error" class="notice-banner notice-banner--error" role="alert">
      <span>{{ error }}</span>
      <button type="button" @click="load">重试</button>
    </div>

    <div v-if="loading && !relations" class="relations-state">
      <div class="spinner" />
      <span>正在加载关联与履约明细…</span>
    </div>

    <template v-else-if="relations">
      <div v-if="hasRelations" class="relations-links">
        <div v-if="relations.source" class="relations-link-group">
          <span class="relations-link-group__label">来源单据</span>
          <RouterLink :to="docRoute(relations.source)" class="doc-chip">
            <span class="doc-chip__type">
              {{ documentTypeLabel(relations.source.doc_type) }}
            </span>
            <span class="doc-chip__no">{{ relations.source.doc_no }}</span>
            <span class="status-pill" :class="documentStatusTone(relations.source.status)">
              {{ documentStatusLabel(relations.source.status) }}
            </span>
            <span class="doc-chip__date">{{ formatDate(relations.source.doc_date) }}</span>
          </RouterLink>
        </div>

        <div v-if="relations.related.length" class="relations-link-group">
          <span class="relations-link-group__label">下游单据</span>
          <div class="relations-link-list">
            <RouterLink
              v-for="ref in relations.related"
              :key="ref.id"
              :to="docRoute(ref)"
              class="doc-chip"
            >
              <span class="doc-chip__type">{{ documentTypeLabel(ref.doc_type) }}</span>
              <span class="doc-chip__no">{{ ref.doc_no }}</span>
              <span class="status-pill" :class="documentStatusTone(ref.status)">
                {{ documentStatusLabel(ref.status) }}
              </span>
              <span class="doc-chip__date">{{ formatDate(ref.doc_date) }}</span>
            </RouterLink>
          </div>
        </div>
      </div>

      <p v-else class="relations-state">暂无关联单据。</p>

      <div v-if="lines.length" class="relations-table-wrap">
        <table class="relations-table">
          <thead>
            <tr>
              <th>#</th>
              <th>商品</th>
              <th class="align-right">数量</th>
              <th class="align-right">已履约</th>
              <th class="align-right">已退回</th>
              <th class="align-right">未履约</th>
              <th>履约进度</th>
              <th>状态</th>
              <th>关联明细</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="line in lines" :key="line.line_id">
              <td class="mono-cell">{{ line.line_no }}</td>
              <td>
                <strong>{{ line.product_code }}</strong>
                <span class="relations-product">{{ line.product_name }}</span>
              </td>
              <td class="align-right mono-cell">
                {{ formatQuantity(line.base_quantity) }}
                <span class="unit-text">{{ unitText(line) }}</span>
              </td>
              <td class="align-right mono-cell">
                {{ formatQuantity(line.fulfilled_quantity) }}
              </td>
              <td class="align-right mono-cell">
                {{ formatQuantity(line.returned_quantity) }}
              </td>
              <td class="align-right mono-cell">
                {{ formatQuantity(line.remaining_quantity) }}
              </td>
              <td>
                <div class="progress">
                  <div
                    class="progress__bar"
                    :style="{ width: `${progressPercent(line)}%` }"
                  />
                </div>
                <span class="progress__label">{{ progressPercent(line) }}%</span>
              </td>
              <td>
                <span class="status-pill" :class="statusTone(line)">
                  {{ statusLabel(line) }}
                </span>
              </td>
              <td>
                <div v-if="line.deliveries.length" class="related-lines">
                  <span class="related-lines__label">出库</span>
                  <RouterLink
                    v-for="item in line.deliveries"
                    :key="item.line_id"
                    :to="docRoute(item.document)"
                    class="related-line"
                  >
                    {{ item.document.doc_no }}
                    <span class="mono-cell">
                      {{ formatQuantity(item.base_quantity) }}
                    </span>
                  </RouterLink>
                </div>
                <div v-if="line.returns.length" class="related-lines">
                  <span class="related-lines__label">退回</span>
                  <RouterLink
                    v-for="item in line.returns"
                    :key="item.line_id"
                    :to="docRoute(item.document)"
                    class="related-line"
                  >
                    {{ item.document.doc_no }}
                    <span class="mono-cell">
                      {{ formatQuantity(item.base_quantity) }}
                    </span>
                  </RouterLink>
                </div>
                <span v-if="!line.deliveries.length && !line.returns.length" class="muted-cell">
                  —
                </span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <p v-else class="relations-state">该单据没有明细行。</p>
    </template>
  </section>
</template>

<style scoped>
.relations-panel {
  padding: clamp(18px, 2.2vw, 26px);
}

.relations-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 18px;
  margin-bottom: 16px;
}

.relations-head h2 {
  margin: 5px 0 0;
  color: var(--ink-strong);
  font-size: 1.12rem;
  font-weight: 680;
}

.relations-head__meta {
  display: flex;
  align-items: center;
  gap: 10px;
}

.relations-state {
  display: flex;
  align-items: center;
  gap: 10px;
  margin: 10px 0;
  color: var(--ink-muted);
  font-size: 0.85rem;
}

.relations-links {
  display: flex;
  flex-direction: column;
  gap: 14px;
  margin-bottom: 18px;
}

.relations-link-group {
  display: flex;
  align-items: flex-start;
  gap: 12px;
}

.relations-link-group__label {
  flex: 0 0 64px;
  padding-top: 7px;
  color: var(--ink-faint);
  font-size: 0.72rem;
  font-weight: 620;
  letter-spacing: 0.04em;
  text-transform: uppercase;
}

.relations-link-list {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.doc-chip {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 5px 10px;
  border: 1px solid var(--line);
  border-radius: 999px;
  background: var(--surface-muted, #f8fafc);
  color: var(--ink-strong);
  font-size: 0.76rem;
  text-decoration: none;
}

.doc-chip:hover {
  border-color: var(--accent, #2563eb);
}

.doc-chip__type {
  color: var(--ink-faint);
}

.doc-chip__no {
  font-family: var(--font-mono, monospace);
  font-weight: 620;
}

.doc-chip__date {
  color: var(--ink-faint);
}

.relations-table-wrap {
  overflow-x: auto;
}

.relations-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 0.8rem;
}

.relations-table th {
  padding: 8px 10px;
  border-bottom: 1px solid var(--line);
  color: var(--ink-faint);
  font-size: 0.7rem;
  font-weight: 620;
  letter-spacing: 0.04em;
  text-align: left;
  text-transform: uppercase;
  white-space: nowrap;
}

.relations-table td {
  padding: 10px;
  border-bottom: 1px solid var(--line-soft, var(--line));
  vertical-align: top;
}

.relations-product {
  display: block;
  color: var(--ink-muted);
  font-size: 0.72rem;
}

.unit-text {
  margin-left: 3px;
  color: var(--ink-faint);
  font-size: 0.7rem;
}

.progress {
  width: 92px;
  height: 5px;
  overflow: hidden;
  border-radius: 999px;
  background: var(--line);
}

.progress__bar {
  height: 100%;
  border-radius: inherit;
  background: var(--accent, #2563eb);
  transition: width 0.2s ease;
}

.progress__label {
  color: var(--ink-faint);
  font-size: 0.68rem;
}

.related-lines {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  margin-bottom: 4px;
}

.related-lines__label {
  color: var(--ink-faint);
  font-size: 0.68rem;
}

.related-line {
  display: inline-flex;
  gap: 4px;
  padding: 2px 7px;
  border-radius: 6px;
  background: var(--surface-muted, #f1f5f9);
  color: var(--ink-strong);
  font-size: 0.72rem;
  text-decoration: none;
}

.related-line:hover {
  color: var(--accent, #2563eb);
}
</style>
