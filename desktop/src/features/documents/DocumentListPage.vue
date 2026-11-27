<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { RouterLink, useRoute, useRouter } from 'vue-router';
import PageHeader from '@/components/PageHeader.vue';
import MoneyText from '@/components/MoneyText.vue';
import {
  errorMessage,
  listDocumentTypes,
  listDocuments,
  listPartners,
} from '@/api/client';
import { useCapabilitiesStore } from '@/stores/capabilities';
import { formatDate, formatDateTime } from '@/utils/date';
import { formatQuantity } from '@/utils/money';
import {
  DOCUMENT_STATUS_OPTIONS,
  PURCHASE_RECEIPT,
  SUPPORTED_DOC_TYPES,
  documentStatusLabel,
  documentStatusTone,
  policyResourceForDocType,
} from './documentModel';
import type { DocumentSummary, DocumentTypeSummary, Partner } from '@/api/types';

const PAGE_SIZE = 20;

const route = useRoute();
const router = useRouter();
const capabilities = useCapabilitiesStore();

const documentTypes = ref<DocumentTypeSummary[]>([]);

const partners = ref<Partner[]>([]);
const partnersError = ref<string | null>(null);

const selectedStatus = ref(queryString(route.query.status));
const partnerId = ref(queryString(route.query.partner_id));
const fromDate = ref(queryString(route.query.from));
const toDate = ref(queryString(route.query.to));
const searchText = ref(queryString(route.query.q));
const page = ref(initialPage(route.query.page));

const documents = ref<DocumentSummary[]>([]);
const total = ref(0);
const loading = ref(false);
const listError = ref<string | null>(null);

const selectedDocType = computed(
  () => queryString(route.query.doc_type).toUpperCase() || PURCHASE_RECEIPT,
);
const supportedDocType = computed(() =>
  SUPPORTED_DOC_TYPES.includes(selectedDocType.value),
);
const selectedTypeName = computed(() => typeName(selectedDocType.value));
const totalPages = computed(() => Math.max(1, Math.ceil(total.value / PAGE_SIZE)));
const canCreate = computed(
  () =>
    supportedDocType.value &&
    capabilities.can('purchasing.purchase_receipt.create'),
);
const canEdit = computed(
  () => capabilities.can('purchasing.purchase_receipt.edit'),
);
const hasFilters = computed(
  () =>
    Boolean(
      selectedStatus.value ||
        partnerId.value ||
        fromDate.value ||
        toDate.value ||
        searchText.value.trim(),
    ),
);
const supplierOptions = computed(() =>
  partners.value.filter(
    (partner) => partner.partner_type === 'SUPPLIER' || partner.partner_type === 'BOTH',
  ),
);
const amountResource = computed(() =>
  policyResourceForDocType(selectedDocType.value),
);

onMounted(async () => {
  await Promise.all([loadTypes(), loadPartners()]);
  await loadDocuments();
});

watch(selectedDocType, async (docType) => {
  page.value = 1;
  if (SUPPORTED_DOC_TYPES.includes(docType)) {
    await loadDocuments();
  } else {
    documents.value = [];
    total.value = 0;
  }
});

async function loadTypes(): Promise<void> {
  try {
    documentTypes.value = await listDocumentTypes();
  } catch {
    // Warehouse users lack meta.document_type.view; fall back to local labels.
    documentTypes.value = [];
  }
}

async function loadPartners(): Promise<void> {
  partnersError.value = null;
  try {
    const result = await listPartners({ page: 1, pageSize: 200 });
    partners.value = result.items;
  } catch (error: unknown) {
    partnersError.value = errorMessage(error);
    partners.value = [];
  }
}

async function loadDocuments(): Promise<void> {
  if (!supportedDocType.value) {
    documents.value = [];
    total.value = 0;
    return;
  }
  loading.value = true;
  listError.value = null;
  try {
    const result = await listDocuments({
      docType: selectedDocType.value,
      status: selectedStatus.value || undefined,
      partnerId: partnerId.value || undefined,
      from: fromDate.value || undefined,
      to: toDate.value || undefined,
      q: searchText.value.trim() || undefined,
      page: page.value,
      pageSize: PAGE_SIZE,
    });
    documents.value = result.items;
    total.value = result.total;
  } catch (error: unknown) {
    listError.value = errorMessage(error);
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
  selectedStatus.value = '';
  partnerId.value = '';
  fromDate.value = '';
  toDate.value = '';
  searchText.value = '';
  page.value = 1;
  await syncQuery();
  await loadDocuments();
}

async function goToPage(next: number): Promise<void> {
  if (next < 1 || next > totalPages.value || next === page.value) {
    return;
  }
  page.value = next;
  await syncQuery();
  await loadDocuments();
}

async function syncQuery(): Promise<void> {
  const query: Record<string, string> = {};
  const docType = queryString(route.query.doc_type);
  if (docType) {
    query.doc_type = docType;
  }
  if (selectedStatus.value) {
    query.status = selectedStatus.value;
  }
  if (partnerId.value) {
    query.partner_id = partnerId.value;
  }
  if (fromDate.value) {
    query.from = fromDate.value;
  }
  if (toDate.value) {
    query.to = toDate.value;
  }
  if (searchText.value.trim()) {
    query.q = searchText.value.trim();
  }
  if (page.value > 1) {
    query.page = String(page.value);
  }
  await router.replace({ query });
}

function typeName(docType: string | undefined): string {
  if (!docType) {
    return '采购入库';
  }
  const found = documentTypes.value.find((item) => item.doc_type === docType);
  if (found) {
    return found.name;
  }
  return docType === PURCHASE_RECEIPT ? '采购入库' : docType;
}

function detailRoute(document: DocumentSummary): { name: string; params: Record<string, string> } {
  return {
    name: 'document-edit',
    params: {
      docType: document.doc_type || selectedDocType.value,
      documentId: document.id,
    },
  };
}

function createRoute(): { name: string; params: Record<string, string> } {
  return {
    name: 'document-create',
    params: { docType: selectedDocType.value },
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
  <section class="workspace-page">
    <PageHeader
      eyebrow="PURCHASING / PURCHASE RECEIPT"
      :title="selectedTypeName"
      description="采购入库单据列表。金额与成本按字段策略投影：无价格的账号看到的是屏蔽值，而不是明文。"
    >
      <template #actions>
        <RouterLink v-if="canCreate" :to="createRoute()" class="primary-button">
          新建采购入库 <span aria-hidden="true">→</span>
        </RouterLink>
        <span v-else class="create-hint">
          {{ capabilities.can('purchasing.purchase_receipt.view') ? '当前账号无创建权限' : '无单据查看权限' }}
        </span>
      </template>
    </PageHeader>

    <div v-if="!supportedDocType" class="notice-banner notice-banner--error">
      <span>
        M1 仅支持采购入库（PURCHASE_RECEIPT）。当前单据类型
        <code>{{ selectedDocType }}</code> 尚未开放。
      </span>
      <RouterLink :to="{ path: '/documents', query: { doc_type: PURCHASE_RECEIPT } }">
        返回采购入库
      </RouterLink>
    </div>

    <div v-if="partnersError" class="inline-warning">
      <span>供应商筛选选项未加载：{{ partnersError }}</span>
      <button type="button" @click="loadPartners">重试</button>
    </div>

    <form v-if="supportedDocType" class="filter-bar" @submit.prevent="applyFilters">
      <label class="filter-field">
        <span>状态</span>
        <select v-model="selectedStatus">
          <option value="">全部状态</option>
          <option
            v-for="option in DOCUMENT_STATUS_OPTIONS"
            :key="option.value"
            :value="option.value"
          >
            {{ option.label }}
          </option>
        </select>
      </label>
      <label class="filter-field filter-field--wide">
        <span>供应商</span>
        <select v-model="partnerId">
          <option value="">全部供应商</option>
          <option v-for="partner in supplierOptions" :key="partner.id" :value="partner.id">
            {{ partner.code }} · {{ partner.name }}
          </option>
        </select>
      </label>
      <label class="filter-field">
        <span>起始日期</span>
        <input v-model="fromDate" type="date" />
      </label>
      <label class="filter-field">
        <span>结束日期</span>
        <input v-model="toDate" type="date" />
      </label>
      <label class="filter-field filter-field--wide">
        <span>搜索</span>
        <input
          v-model="searchText"
          type="search"
          placeholder="单据号 / 备注"
          autocomplete="off"
        />
      </label>
      <div class="filter-actions">
        <button type="submit" class="primary-button">查询</button>
        <button type="button" class="ghost-button" @click="resetFilters">清除</button>
      </div>
    </form>

    <div v-if="listError" class="notice-banner notice-banner--error">
      <div>
        <strong>单据列表加载失败</strong>
        <span>{{ listError }}</span>
      </div>
      <button type="button" @click="loadDocuments">重新加载</button>
    </div>

    <section v-else-if="supportedDocType" class="data-panel">
      <div class="data-head">
        <div>
          <p class="eyebrow">PURCHASE RECEIPTS</p>
          <h2>{{ selectedTypeName }}</h2>
        </div>
        <span class="data-count">{{ total }} records</span>
      </div>

      <div class="table-scroll">
        <table class="data-table">
          <thead>
            <tr>
              <th>单据号</th>
              <th>业务日期</th>
              <th>供应商</th>
              <th>仓库</th>
              <th>状态</th>
              <th class="align-right">数量合计</th>
              <th class="align-right">金额</th>
              <th>更新时间</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-if="loading">
              <td colspan="9" class="table-empty">
                <span class="table-loading"><span class="spinner" />正在读取单据…</span>
              </td>
            </tr>
            <template v-else>
              <tr v-for="document in documents" :key="document.id">
                <td>
                  <RouterLink :to="detailRoute(document)" class="doc-link">
                    {{ document.doc_no || document.id }}
                  </RouterLink>
                </td>
                <td class="mono-cell">{{ formatDate(document.doc_date) }}</td>
                <td>{{ document.partner?.name || '—' }}</td>
                <td class="muted-cell">{{ document.warehouse?.name || '—' }}</td>
                <td>
                  <span class="status-pill" :class="documentStatusTone(document.status)">
                    {{ documentStatusLabel(document.status) }}
                  </span>
                </td>
                <td class="align-right mono-cell">{{ formatQuantity(document.total_qty) }}</td>
                <td class="align-right">
                  <MoneyText
                    :value="document.total_amount"
                    :resource="amountResource"
                    field="total_amount"
                  />
                </td>
                <td class="muted-cell">
                  {{ document.updated_at ? formatDateTime(document.updated_at) : '—' }}
                </td>
                <td>
                  <div class="row-actions">
                    <RouterLink :to="detailRoute(document)" class="row-link">
                      查看
                    </RouterLink>
                    <RouterLink
                      v-if="canEdit && document.status === 'DRAFT'"
                      :to="detailRoute(document)"
                      class="row-link row-link--accent"
                    >
                      编辑
                    </RouterLink>
                  </div>
                </td>
              </tr>
            </template>
            <tr v-if="!loading && documents.length === 0">
              <td colspan="9" class="table-empty">
                <div class="empty-copy">
                  <span class="empty-copy__mark">∅</span>
                  <strong>{{ hasFilters ? '没有符合条件的单据' : '还没有采购入库单据' }}</strong>
                  <p>
                    {{
                      hasFilters
                        ? '调整筛选条件，或清除筛选查看全部。'
                        : '点击右上角“新建采购入库”开始第一张单据。'
                    }}
                  </p>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <footer class="data-foot">
        <span>第 {{ page }} / {{ totalPages }} 页 · 每页 {{ PAGE_SIZE }} 条</span>
        <div class="pager">
          <button type="button" :disabled="page <= 1 || loading" @click="goToPage(page - 1)">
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
.create-hint {
  color: var(--ink-faint);
  font-size: 0.72rem;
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

.row-actions {
  display: flex;
  gap: 10px;
}

.row-link {
  color: var(--ink-muted);
  font-size: 0.71rem;
  font-weight: 620;
}

.row-link:hover {
  color: var(--ink-strong);
}

.row-link--accent {
  color: var(--forge-orange);
}

code {
  padding: 1px 5px;
  border-radius: 3px;
  background: rgba(179, 50, 50, 0.08);
  font-family: var(--font-mono);
  font-size: 0.68rem;
}
</style>
