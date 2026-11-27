<script setup lang="ts">
import { computed, onMounted, ref } from 'vue';
import { RouterLink, useRoute, useRouter } from 'vue-router';
import PageHeader from '@/components/PageHeader.vue';
import MoneyText from '@/components/MoneyText.vue';
import {
  errorMessage,
  listDocumentTypes,
  listDocuments,
} from '@/api/client';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { formatDate, formatDateTime } from '@/utils/date';
import type { DocumentSummary, DocumentTypeSummary } from '@/api/types';

const STATUS_OPTIONS = [
  { value: 'DRAFT', label: '草稿' },
  { value: 'SUBMITTED', label: '待审核' },
  { value: 'APPROVED', label: '已审核' },
  { value: 'COMPLETED', label: '已完成' },
  { value: 'VOID', label: '已作废' },
] as const;

const STATUS_LABELS: Record<string, string> = Object.fromEntries(
  STATUS_OPTIONS.map((option) => [option.value, option.label]),
);

const route = useRoute();
const router = useRouter();
const capabilities = useCapabilitiesStore();

const documentTypes = ref<DocumentTypeSummary[]>([]);
const typesLoading = ref(false);
const typesError = ref<string | null>(null);

const selectedDocType = ref(queryString(route.query.doc_type));
const selectedStatus = ref(queryString(route.query.status));
const searchText = ref(queryString(route.query.q));
const page = ref(initialPage(route.query.page));
const pageSize = 20;

const documents = ref<DocumentSummary[]>([]);
const total = ref(0);
const loading = ref(false);
const listError = ref<string | null>(null);

const totalPages = computed(() => Math.max(1, Math.ceil(total.value / pageSize)));
const selectedTypeName = computed(
  () =>
    documentTypes.value.find((item) => item.doc_type === selectedDocType.value)?.name ??
    '全部单据',
);
const canCreate = computed(() => {
  const summary = documentTypes.value.find(
    (item) => item.doc_type === selectedDocType.value,
  );
  const permission = summary?.permissions?.create;
  return Boolean(selectedDocType.value) && (!permission || capabilities.can(permission));
});
const hasFilters = computed(
  () => Boolean(selectedDocType.value || selectedStatus.value || searchText.value.trim()),
);

onMounted(async () => {
  await Promise.all([loadTypes(), loadDocuments()]);
});

async function loadTypes(): Promise<void> {
  typesLoading.value = true;
  typesError.value = null;
  try {
    documentTypes.value = await listDocumentTypes();
  } catch (failure: unknown) {
    typesError.value = errorMessage(failure);
  } finally {
    typesLoading.value = false;
  }
}

async function loadDocuments(): Promise<void> {
  loading.value = true;
  listError.value = null;
  try {
    const result = await listDocuments({
      docType: selectedDocType.value || undefined,
      status: selectedStatus.value || undefined,
      q: searchText.value || undefined,
      page: page.value,
      pageSize,
    });
    documents.value = result.items;
    total.value = result.total;
    page.value = result.page;
  } catch (failure: unknown) {
    listError.value = errorMessage(failure);
    documents.value = [];
    total.value = 0;
  } finally {
    loading.value = false;
  }
}

async function applyFilters(): Promise<void> {
  page.value = 1;
  await syncQuery();
  await loadDocuments();
}

async function resetFilters(): Promise<void> {
  selectedDocType.value = '';
  selectedStatus.value = '';
  searchText.value = '';
  page.value = 1;
  await syncQuery();
  await loadDocuments();
}

async function goToPage(nextPage: number): Promise<void> {
  if (nextPage < 1 || nextPage > totalPages.value || nextPage === page.value) {
    return;
  }
  page.value = nextPage;
  await syncQuery();
  await loadDocuments();
}

async function selectDocType(event: Event): Promise<void> {
  const target = event.target as HTMLSelectElement;
  selectedDocType.value = target.value;
  await applyFilters();
}

async function selectStatus(event: Event): Promise<void> {
  const target = event.target as HTMLSelectElement;
  selectedStatus.value = target.value;
  await applyFilters();
}

async function syncQuery(): Promise<void> {
  const query: Record<string, string> = {};
  if (selectedDocType.value) {
    query.doc_type = selectedDocType.value;
  }
  if (selectedStatus.value) {
    query.status = selectedStatus.value;
  }
  if (searchText.value.trim()) {
    query.q = searchText.value.trim();
  }
  if (page.value > 1) {
    query.page = String(page.value);
  }
  await router.replace({ query });
}

function statusLabel(status: string | undefined): string {
  if (!status) {
    return '—';
  }
  return STATUS_LABELS[status] ?? status;
}

function statusTone(status: string | undefined): string {
  switch (status) {
    case 'APPROVED':
    case 'COMPLETED':
      return 'status-pill--ok';
    case 'SUBMITTED':
      return 'status-pill--info';
    case 'VOID':
      return 'status-pill--danger';
    case 'DRAFT':
      return 'status-pill--warn';
    default:
      return '';
  }
}

function typeName(docType: string | undefined): string {
  if (!docType) {
    return '—';
  }
  return (
    documentTypes.value.find((item) => item.doc_type === docType)?.name ?? docType
  );
}

function detailRoute(document: DocumentSummary): { name: string; params: Record<string, string> } {
  return {
    name: 'document-edit',
    params: {
      docType: document.doc_type ?? selectedDocType.value ?? 'UNKNOWN',
      documentId: document.id,
    },
  };
}

function queryString(value: unknown): string {
  return typeof value === 'string' ? value : '';
}

function initialPage(value: unknown): number {
  const parsed = Number(queryString(value));
  return Number.isInteger(parsed) && parsed > 0 ? parsed : 1;
}
</script>

<template>
  <section class="documents-page">
    <PageHeader
      eyebrow="DOCUMENTS / UNIFIED LEDGER"
      title="单据中心"
      description="一个列表骨架承载所有单据类型。筛选项同步到 URL，明细字段由服务端元数据决定。"
    >
      <template #actions>
        <RouterLink
          v-if="canCreate"
          :to="{ name: 'document-create', params: { docType: selectedDocType } }"
          class="primary-link"
        >
          新建{{ selectedTypeName }}
          <span aria-hidden="true">→</span>
        </RouterLink>
        <span v-else class="create-hint">
          {{ selectedDocType ? '当前类型无创建权限' : '选择单据类型后可创建' }}
        </span>
      </template>
    </PageHeader>

    <div v-if="typesError" class="inline-warning" role="status">
      <span>单据类型目录未加载：{{ typesError }}</span>
      <button type="button" :disabled="typesLoading" @click="loadTypes">
        {{ typesLoading ? '重试中…' : '重试' }}
      </button>
    </div>

    <section class="filter-bar">
      <label class="filter-field">
        <span>单据类型</span>
        <select :value="selectedDocType" :disabled="typesLoading" @change="selectDocType">
          <option value="">全部类型</option>
          <option
            v-for="docType in documentTypes"
            :key="docType.doc_type"
            :value="docType.doc_type"
          >
            {{ docType.name }}
          </option>
        </select>
      </label>

      <label class="filter-field">
        <span>状态</span>
        <select :value="selectedStatus" @change="selectStatus">
          <option value="">全部状态</option>
          <option
            v-for="option in STATUS_OPTIONS"
            :key="option.value"
            :value="option.value"
          >
            {{ option.label }}
          </option>
        </select>
      </label>

      <form class="filter-search" @submit.prevent="applyFilters">
        <label class="filter-field">
          <span>搜索</span>
          <input
            v-model="searchText"
            type="search"
            placeholder="单据号 / 往来单位"
            autocomplete="off"
          />
        </label>
        <button type="submit" class="filter-submit">查询</button>
      </form>

      <button
        v-if="hasFilters"
        type="button"
        class="filter-reset"
        @click="resetFilters"
      >
        清除筛选
      </button>

      <button
        type="button"
        class="filter-reload"
        :disabled="loading"
        @click="loadDocuments"
      >
        {{ loading ? '刷新中' : '刷新' }}
      </button>
    </section>

    <div v-if="listError" class="state-block state-block--error">
      <strong>单据列表加载失败</strong>
      <p>{{ listError }}</p>
      <button type="button" class="retry-button" @click="loadDocuments">重新加载</button>
    </div>

    <section v-else class="table-panel panel">
      <div class="table-head">
        <div>
          <p class="eyebrow">RESULT SET</p>
          <h2>{{ selectedTypeName }}</h2>
        </div>
        <span class="table-count mono">{{ total }} records</span>
      </div>

      <div class="table-scroll">
        <table>
          <thead>
            <tr>
              <th>单据号</th>
              <th>类型</th>
              <th>业务日期</th>
              <th>往来单位</th>
              <th class="align-right">金额</th>
              <th>状态</th>
              <th>更新时间</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="loading" class="loading-row">
              <td colspan="7">
                <span class="table-loading">
                  <span class="spinner" />
                  正在读取单据…
                </span>
              </td>
            </tr>
            <template v-else>
              <tr v-for="document in documents" :key="document.id">
                <td>
                  <RouterLink :to="detailRoute(document)" class="doc-link">
                    {{ document.doc_no || document.id }}
                  </RouterLink>
                </td>
                <td class="muted-cell">{{ typeName(document.doc_type) }}</td>
                <td class="mono">{{ formatDate(document.doc_date) }}</td>
                <td>{{ document.partner_name || '—' }}</td>
                <td class="align-right">
                  <MoneyText
                    :value="document.total_amount"
                    :resource="document.doc_type || selectedDocType"
                    field="total_amount"
                  />
                </td>
                <td>
                  <span class="status-pill" :class="statusTone(document.status)">
                    {{ statusLabel(document.status) }}
                  </span>
                </td>
                <td class="muted-cell">{{ formatDateTime(document.updated_at) }}</td>
              </tr>
            </template>
            <tr v-if="!loading && documents.length === 0" class="empty-row">
              <td colspan="7">
                <div class="empty-copy">
                  <span class="empty-copy__mark">∅</span>
                  <strong>{{ hasFilters ? '没有符合条件的单据' : '单据流还是空的' }}</strong>
                  <p>
                    {{
                      hasFilters
                        ? '调整筛选条件，或清除筛选查看全部。'
                        : '创建第一张单据后，这里会按业务日期排序展示。'
                    }}
                  </p>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <footer class="table-foot">
        <span>
          第 {{ page }} / {{ totalPages }} 页 · 每页 {{ pageSize }} 条
        </span>
        <div class="pager">
          <button
            type="button"
            :disabled="page <= 1 || loading"
            @click="goToPage(page - 1)"
          >
            上一页
          </button>
          <button
            type="button"
            :disabled="page >= totalPages || loading"
            @click="goToPage(page + 1)"
          >
            下一页
          </button>
        </div>
      </footer>
    </section>
  </section>
</template>

<style scoped>
.documents-page {
  width: min(1320px, 100%);
}

.primary-link {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  padding: 10px 16px;
  border-radius: var(--radius-md);
  background: var(--forge-orange);
  color: var(--paper);
  font-size: 0.8rem;
  font-weight: 650;
  box-shadow: 0 8px 20px rgba(228, 87, 46, 0.22);
}

.primary-link:hover {
  background: var(--forge-orange-deep);
}

.create-hint {
  color: var(--ink-faint);
  font-size: 0.72rem;
}

.inline-warning {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  margin-bottom: 14px;
  padding: 10px 14px;
  border: 1px solid rgba(168, 106, 23, 0.24);
  border-radius: var(--radius-md);
  background: var(--warning-wash);
  color: var(--warning);
  font-size: 0.75rem;
}

.inline-warning button {
  border: 0;
  background: transparent;
  color: inherit;
  font-size: 0.72rem;
  font-weight: 700;
  cursor: pointer;
}

.filter-bar {
  display: flex;
  align-items: flex-end;
  flex-wrap: wrap;
  gap: 12px;
  margin-bottom: 16px;
  padding: 16px;
  border: 1px solid var(--line);
  border-radius: var(--radius-lg);
  background: var(--surface);
}

.filter-field {
  display: flex;
  min-width: 160px;
  flex-direction: column;
  gap: 5px;
}

.filter-field > span {
  color: var(--ink-faint);
  font-size: 0.63rem;
  font-weight: 650;
  letter-spacing: 0.04em;
}

.filter-field select,
.filter-field input {
  height: 36px;
  padding: 0 10px;
  border: 1px solid var(--line-strong);
  border-radius: 6px;
  background: var(--surface-raised);
  color: var(--ink);
  font-size: 0.78rem;
}

.filter-field select:focus,
.filter-field input:focus {
  border-color: var(--forge-orange);
  outline: none;
  box-shadow: 0 0 0 3px rgba(228, 87, 46, 0.1);
}

.filter-search {
  display: flex;
  align-items: flex-end;
  gap: 0;
}

.filter-search .filter-field {
  min-width: 240px;
}

.filter-search input {
  border-radius: 6px 0 0 6px;
}

.filter-submit {
  height: 36px;
  padding: 0 16px;
  border: 1px solid var(--steel);
  border-radius: 0 6px 6px 0;
  background: var(--steel);
  color: var(--paper);
  font-size: 0.74rem;
  font-weight: 650;
  cursor: pointer;
}

.filter-reset,
.filter-reload {
  height: 36px;
  padding: 0 12px;
  border: 1px solid var(--line-strong);
  border-radius: 6px;
  background: transparent;
  color: var(--ink-muted);
  font-size: 0.72rem;
  cursor: pointer;
}

.filter-reload {
  margin-left: auto;
}

.filter-reset:hover,
.filter-reload:hover {
  border-color: var(--ink-faint);
  color: var(--ink-strong);
}

.filter-reload:disabled {
  opacity: 0.6;
  cursor: wait;
}

.table-panel {
  overflow: hidden;
}

.table-head {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 16px;
  padding: 20px 22px 16px;
}

.table-head h2 {
  margin: 5px 0 0;
  color: var(--ink-strong);
  font-size: 1.05rem;
  font-weight: 680;
}

.table-count {
  color: var(--ink-faint);
  font-size: 0.65rem;
}

.table-scroll {
  overflow-x: auto;
  border-top: 1px solid var(--line);
}

table {
  width: 100%;
  border-collapse: collapse;
  min-width: 900px;
}

th {
  padding: 10px 14px;
  border-bottom: 1px solid var(--line);
  background: var(--surface-muted);
  color: var(--ink-faint);
  font-family: var(--font-mono);
  font-size: 0.58rem;
  font-weight: 650;
  letter-spacing: 0.08em;
  text-align: left;
  text-transform: uppercase;
}

td {
  padding: 13px 14px;
  border-bottom: 1px solid var(--line);
  color: var(--ink);
  font-size: 0.77rem;
}

tbody tr:last-child td {
  border-bottom: 0;
}

tbody tr:not(.loading-row, .empty-row):hover {
  background: rgba(228, 87, 46, 0.025);
}

.align-right {
  text-align: right;
}

.muted-cell {
  color: var(--ink-muted);
}

.doc-link {
  color: var(--flow-blue);
  font-family: var(--font-mono);
  font-size: 0.73rem;
  font-weight: 620;
}

.doc-link:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}

.loading-row td,
.empty-row td {
  padding: 46px 20px;
}

.table-loading {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
  color: var(--ink-faint);
  font-size: 0.76rem;
}

.table-loading .spinner {
  margin: 0;
}

.empty-copy {
  display: flex;
  align-items: center;
  flex-direction: column;
  gap: 6px;
  text-align: center;
}

.empty-copy__mark {
  color: var(--line-strong);
  font-family: var(--font-mono);
  font-size: 2rem;
}

.empty-copy strong {
  color: var(--ink-strong);
  font-size: 0.86rem;
}

.empty-copy p {
  margin: 0;
  color: var(--ink-faint);
  font-size: 0.72rem;
}

.table-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 12px 18px;
  border-top: 1px solid var(--line);
  color: var(--ink-faint);
  font-size: 0.68rem;
}

.pager {
  display: flex;
  gap: 6px;
}

.pager button,
.retry-button {
  padding: 6px 11px;
  border: 1px solid var(--line-strong);
  border-radius: 5px;
  background: var(--surface);
  color: var(--ink-muted);
  font-size: 0.7rem;
  cursor: pointer;
}

.pager button:hover:not(:disabled),
.retry-button:hover {
  border-color: var(--ink-faint);
  color: var(--ink-strong);
}

.pager button:disabled {
  opacity: 0.45;
  cursor: default;
}

@media (max-width: 900px) {
  .filter-reload {
    margin-left: 0;
  }

  .filter-search,
  .filter-search .filter-field {
    width: 100%;
  }

  .filter-search .filter-field {
    min-width: 0;
  }
}
</style>
